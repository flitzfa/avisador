package bridge_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"avisador/internal/bridge"
)

type rtFunc func(*http.Request) (*http.Response, error)

func (f rtFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type sent struct {
	jid      string
	webp     string
	audio    string
	animated bool
}

type env struct {
	mu        sync.Mutex
	token     string
	jid       string
	connected bool
	sent      []sent
	fetched   []string
	srv       *bridge.Server
}

func newEnv(t *testing.T) *env {
	t.Helper()
	e := &env{token: "secreto", jid: "123@g.us", connected: true}
	e.srv = bridge.New(bridge.Config{
		Token:     func() string { return e.token },
		Target:    func() (string, string) { return e.jid, "Yo" },
		Connected: func() bool { return e.connected },
		Image:     func(b []byte) ([]byte, error) { return append([]byte("img:"), b...), nil },
		Video: func(_ context.Context, b []byte, withAudio bool) (bridge.Media, error) {
			if string(b) == "roto" {
				return bridge.Media{}, errors.New("ffmpeg falló")
			}
			m := bridge.Media{WebP: append([]byte("vid:"), b...)}
			if withAudio {
				m.Audio = []byte("ogg:" + string(b))
				m.AudioSeconds = 3
			}
			return m, nil
		},
		Send: func(_ context.Context, jid string, m bridge.Media, animated bool) error {
			e.mu.Lock()
			e.sent = append(e.sent, sent{jid, string(m.WebP), string(m.Audio), animated})
			e.mu.Unlock()
			return nil
		},
		HTTP: &http.Client{Transport: rtFunc(func(r *http.Request) (*http.Response, error) {
			e.mu.Lock()
			e.fetched = append(e.fetched, r.URL.String())
			e.mu.Unlock()
			body := "foto"
			if strings.Contains(r.URL.Path, ".mp4") {
				body = "video"
			}
			if strings.Contains(r.URL.Path, "roto") {
				body = "roto"
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}, Request: r}, nil
		})},
	})
	return e
}

func (e *env) post(t *testing.T, token string, body any) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/sticker", bytes.NewReader(b))
	if token != "" {
		req.Header.Set(bridge.TokenHeader, token)
	}
	rec := httptest.NewRecorder()
	e.srv.Handler().ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec, out
}

func TestImageSticker(t *testing.T) {
	e := newEnv(t)
	rec, out := e.post(t, "secreto", bridge.StickerReq{URL: "https://pbs.twimg.com/media/abc?format=jpg&name=large", Kind: "image"})
	if rec.Code != 200 || out["ok"] != true || out["sound"] != false {
		t.Fatalf("code %d, body %s", rec.Code, rec.Body)
	}
	if len(e.sent) != 1 || e.sent[0] != (sent{"123@g.us", "img:foto", "", false}) {
		t.Fatalf("enviado: %+v", e.sent)
	}
}

func TestVideoSticker(t *testing.T) {
	e := newEnv(t)
	rec, out := e.post(t, "secreto", bridge.StickerReq{URL: "https://video.twimg.com/ext_tw_video/1/pu/vid/a.mp4?tag=12", Kind: "video"})
	if rec.Code != 200 || out["sound"] != false {
		t.Fatalf("code %d, body %s", rec.Code, rec.Body)
	}
	if len(e.sent) != 1 || e.sent[0] != (sent{"123@g.us", "vid:video", "", true}) {
		t.Fatalf("enviado: %+v", e.sent)
	}
	rec, out = e.post(t, "secreto", bridge.StickerReq{URL: "https://video.twimg.com/ext_tw_video/1/pu/vid/a.mp4?tag=12", Kind: "video", Sound: true})
	if rec.Code != 200 || out["sound"] != true {
		t.Fatalf("code %d, body %s", rec.Code, rec.Body)
	}
	if len(e.sent) != 2 || e.sent[1] != (sent{"123@g.us", "vid:video", "ogg:video", true}) {
		t.Fatalf("enviado con sonido: %+v", e.sent)
	}
	// GIF nunca pide audio aunque Sound venga en true.
	rec, out = e.post(t, "secreto", bridge.StickerReq{URL: "https://video.twimg.com/tweet_video/a.mp4", Kind: "gif", Sound: true})
	if rec.Code != 200 || out["sound"] != false || e.sent[2].audio != "" {
		t.Fatalf("gif no debía llevar audio: code %d, body %s, sent %+v", rec.Code, rec.Body, e.sent[2])
	}
}

func TestBadToken(t *testing.T) {
	e := newEnv(t)
	for _, tok := range []string{"", "otro"} {
		rec, _ := e.post(t, tok, bridge.StickerReq{URL: "https://pbs.twimg.com/media/abc", Kind: "image"})
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("token %q: code %d", tok, rec.Code)
		}
	}
	e.token = "" // sin token configurado, nada pasa
	rec, _ := e.post(t, "", bridge.StickerReq{URL: "https://pbs.twimg.com/media/abc", Kind: "image"})
	if rec.Code != http.StatusUnauthorized || len(e.sent) != 0 || len(e.fetched) != 0 {
		t.Fatalf("code %d, sent %v, fetched %v", rec.Code, e.sent, e.fetched)
	}
}

func TestRejectsOtherHosts(t *testing.T) {
	e := newEnv(t)
	for _, u := range []string{
		"https://evil.com/a.jpg",
		"http://pbs.twimg.com/media/abc",
		"https://pbs.twimg.com.evil.com/a",
		"https://user@pbs.twimg.com/a",
		"https://pbs.twimg.com:8443/a",
		"file:///C:/Windows/win.ini",
		"https://127.0.0.1/a",
	} {
		rec, _ := e.post(t, "secreto", bridge.StickerReq{URL: u, Kind: "image"})
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s: code %d", u, rec.Code)
		}
	}
	if len(e.fetched) != 0 {
		t.Fatalf("no debía bajar nada: %v", e.fetched)
	}
}

func TestNoTargetOrDisconnected(t *testing.T) {
	e := newEnv(t)
	e.jid = ""
	rec, out := e.post(t, "secreto", bridge.StickerReq{URL: "https://pbs.twimg.com/media/abc", Kind: "image"})
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(out["error"].(string), "chat destino") {
		t.Fatalf("code %d, body %s", rec.Code, rec.Body)
	}
	e.jid, e.connected = "123@g.us", false
	rec, _ = e.post(t, "secreto", bridge.StickerReq{URL: "https://pbs.twimg.com/media/abc", Kind: "image"})
	if rec.Code != http.StatusServiceUnavailable || len(e.fetched) != 0 {
		t.Fatalf("code %d, fetched %v", rec.Code, e.fetched)
	}
}

func TestConversionError(t *testing.T) {
	e := newEnv(t)
	rec, out := e.post(t, "secreto", bridge.StickerReq{URL: "https://video.twimg.com/roto.mp4", Kind: "gif"})
	if rec.Code != http.StatusBadGateway || !strings.Contains(out["error"].(string), "no pude hacer el sticker") {
		t.Fatalf("code %d, body %s", rec.Code, rec.Body)
	}
	if len(e.sent) != 0 {
		t.Fatalf("no debía mandar: %v", e.sent)
	}
}

func TestUnknownKindAndMethod(t *testing.T) {
	e := newEnv(t)
	rec, _ := e.post(t, "secreto", bridge.StickerReq{URL: "https://pbs.twimg.com/media/abc", Kind: "audio"})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("code %d", rec.Code)
	}
	req := httptest.NewRequest(http.MethodGet, "/sticker", nil)
	req.Header.Set(bridge.TokenHeader, "secreto")
	r2 := httptest.NewRecorder()
	e.srv.Handler().ServeHTTP(r2, req)
	if r2.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET: code %d", r2.Code)
	}
}

func TestPing(t *testing.T) {
	e := newEnv(t)
	req := httptest.NewRequest(http.MethodGet, "/ping", nil)
	req.Header.Set(bridge.TokenHeader, "secreto")
	rec := httptest.NewRecorder()
	e.srv.Handler().ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if rec.Code != 200 || out["connected"] != true || out["target"] != "Yo" {
		t.Fatalf("code %d, body %s", rec.Code, rec.Body)
	}
}

func TestStartStop(t *testing.T) {
	e := newEnv(t)
	if err := e.srv.Start("127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	if !e.srv.Running() {
		t.Fatal("debería estar andando")
	}
	if err := e.srv.Start("127.0.0.1:0"); err != nil { // segunda vez: no-op
		t.Fatal(err)
	}
	e.srv.Stop()
	e.srv.Stop() // idempotente
	if e.srv.Running() {
		t.Fatal("debería estar parado")
	}
}

func TestNewToken(t *testing.T) {
	a, err := bridge.NewToken()
	if err != nil || len(a) != 32 {
		t.Fatalf("%q %v", a, err)
	}
	b, _ := bridge.NewToken()
	if a == b {
		t.Fatal("tokens repetidos")
	}
}
