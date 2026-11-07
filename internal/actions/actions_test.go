package actions_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"avisador/internal/actions"
	"avisador/internal/store"
)

func step(kind string, cfg any) store.Step {
	b, _ := json.Marshal(cfg)
	return store.Step{Kind: kind, Config: b}
}

func TestExpand(t *testing.T) {
	v := actions.Vars{"nombre": "Ana", "texto": "hola"}
	if got := actions.Expand("Hola {nombre}, dijiste {texto} {otro}", v); got != "Hola Ana, dijiste hola {otro}" {
		t.Fatal(got)
	}
}

func TestBaseVars(t *testing.T) {
	v := actions.BaseVars("Ana", "hi", time.Date(2026, 11, 7, 9, 5, 0, 0, time.UTC))
	if v["nombre"] != "Ana" || v["texto"] != "hi" || v["fecha"] != "07/11/2026" || v["hora"] != "09:05" {
		t.Fatal(v)
	}
}

func TestJSONPath(t *testing.T) {
	b := []byte(`{"main":{"temp":21.5},"list":[{"n":"x"}],"big":12345678901234567890}`)
	for path, want := range map[string]string{"main.temp": "21.5", "list.0.n": "x", "big": "12345678901234567890"} {
		if s, err := actions.JSONPath(b, path); err != nil || s != want {
			t.Fatal(path, s, err)
		}
	}
	for _, p := range []string{"main.nada", "list.5", "list.x"} {
		if _, err := actions.JSONPath(b, p); err == nil {
			t.Fatal(p)
		}
	}
}

func TestRunTextRandomOption(t *testing.T) {
	r := actions.NewRunner(t.TempDir())
	r.Rand = func(n int) int { return 1 }
	out, err := r.Run(context.Background(), []store.Step{step("text", actions.TextConfig{Options: []string{"a", "hola {nombre}"}})}, actions.Vars{"nombre": "Ana"})
	if err != nil || len(out) != 1 || out[0].Kind != "text" || out[0].Text != "hola Ana" {
		t.Fatal(out, err)
	}
	if _, err := r.Run(context.Background(), []store.Step{step("text", actions.TextConfig{})}, nil); err == nil {
		t.Fatal("sin opciones")
	}
	if _, err := r.Run(context.Background(), []store.Step{{Kind: "zzz"}}, nil); err == nil || !strings.Contains(err.Error(), "tipo de paso desconocido: zzz") {
		t.Fatal(err)
	}
}

func TestRunHTTPThenText(t *testing.T) {
	var q string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		q = req.URL.RawQuery
		w.Write([]byte(`{"v":"42"}`))
	}))
	defer srv.Close()
	r := actions.NewRunner(t.TempDir())
	r.Rand = func(int) int { return 0 }
	out, err := r.Run(context.Background(), []store.Step{
		step("http", actions.HTTPConfig{Method: "GET", URL: srv.URL + "/x?q={texto}", JSONPath: "v"}),
		step("text", actions.TextConfig{Options: []string{"es {resultado}"}}),
	}, actions.Vars{"texto": "a b"})
	if err != nil || len(out) != 1 || out[0].Text != "es 42" || q != "q=a+b" {
		t.Fatal(out, err, q)
	}
}

func TestRunHTTPPost(t *testing.T) {
	var ct, body, ua string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		b := make([]byte, 100)
		n, _ := req.Body.Read(b)
		ct, body, ua = req.Header.Get("Content-Type"), string(b[:n]), req.Header.Get("User-Agent")
		w.Write([]byte("ok"))
	}))
	defer srv.Close()
	r := actions.NewRunner(t.TempDir())
	v := actions.Vars{"texto": "a b"}
	if _, err := r.Run(context.Background(), []store.Step{step("http", actions.HTTPConfig{Method: "POST", URL: srv.URL, Body: `{"t":"{texto}"}`})}, v); err != nil {
		t.Fatal(err)
	}
	if ct != "application/json" || body != `{"t":"a b"}` || ua != "Avisador/1.0" || v["resultado"] != "ok" {
		t.Fatal(ct, body, ua, v)
	}
	if _, err := r.Run(context.Background(), []store.Step{step("http", actions.HTTPConfig{Method: "POST", URL: srv.URL, Body: "plano"})}, v); err != nil || ct != "text/plain; charset=utf-8" {
		t.Fatal(ct, err)
	}
	if _, err := r.Run(context.Background(), []store.Step{step("http", actions.HTTPConfig{Method: "DELETE", URL: srv.URL})}, v); err == nil {
		t.Fatal("método")
	}
}

func TestRunHTTPErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		switch req.URL.Path {
		case "/500":
			w.WriteHeader(500)
		case "/big":
			w.Write([]byte(strings.Repeat("a", 1<<20+1)))
		case "/long":
			w.Write([]byte(strings.Repeat("é", 3000)))
		case "/longjson":
			w.Write([]byte(`{"a":"` + strings.Repeat("é", 3000) + `"}`))
		}
	}))
	defer srv.Close()
	r := actions.NewRunner(t.TempDir())
	r.Rand = func(int) int { return 0 }
	txt := step("text", actions.TextConfig{Options: []string{"antes"}})
	for _, u := range []string{srv.URL + "/500", srv.URL + "/big", "file:///c:/x"} {
		out, err := r.Run(context.Background(), []store.Step{txt, step("http", actions.HTTPConfig{URL: u})}, actions.Vars{})
		if err == nil || len(out) != 1 || out[0].Text != "antes" {
			t.Fatal(u, out, err)
		}
	}
	v := actions.Vars{}
	if _, err := r.Run(context.Background(), []store.Step{step("http", actions.HTTPConfig{URL: srv.URL + "/long"})}, v); err != nil || len([]rune(v["resultado"])) != 2000 {
		t.Fatal(err, len([]rune(v["resultado"])))
	}
	v = actions.Vars{}
	if _, err := r.Run(context.Background(), []store.Step{step("http", actions.HTTPConfig{URL: srv.URL + "/longjson", JSONPath: "a"})}, v); err != nil || len([]rune(v["resultado"])) != 2000 {
		t.Fatal(err, len([]rune(v["resultado"])))
	}
}

func TestRunHTTPTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) { time.Sleep(200 * time.Millisecond) }))
	defer srv.Close()
	r := actions.NewRunner(t.TempDir())
	r.HTTP.Timeout = 50 * time.Millisecond
	if _, err := r.Run(context.Background(), []store.Step{step("http", actions.HTTPConfig{URL: srv.URL})}, actions.Vars{}); err == nil {
		t.Fatal("esperaba timeout")
	}
}

func TestRunFile(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("x"), 0o644)
	r := actions.NewRunner(dir)
	for _, p := range []string{`..\x.txt`, `../x.txt`, `C:\x.txt`, "/x.txt", "nope.txt"} {
		if _, err := r.Run(context.Background(), []store.Step{step("file", actions.FileConfig{Path: p})}, nil); err == nil {
			t.Fatal(p)
		}
	}
	out, err := r.Run(context.Background(), []store.Step{step("file", actions.FileConfig{Path: "a.txt", Caption: "hola {nombre}"})}, actions.Vars{"nombre": "Ana"})
	if err != nil || len(out) != 1 || out[0].Kind != "file" || out[0].FilePath != filepath.Join(dir, "a.txt") || out[0].Caption != "hola Ana" {
		t.Fatal(out, err)
	}
}
