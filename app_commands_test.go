package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"avisador/internal/actions"
	"avisador/internal/bot"
	"avisador/internal/store"
)

func textStep(s string) store.Step {
	return store.Step{Kind: "text", Config: json.RawMessage(`{"options":["` + s + `"]}`)}
}

func TestSaveCommandValidates(t *testing.T) {
	st := newStore(t)
	c, err := saveCommand(st, store.Command{Name: " Hola ", Trigger: " !hola ", Match: "exact", Scope: "both", Enabled: true, AllowAll: true, Steps: []store.Step{textStep("hola")}})
	if err != nil {
		t.Fatal(err)
	}
	if c.ID == 0 || c.Name != "Hola" || c.Trigger != "!hola" {
		t.Fatalf("got %+v", c)
	}
	cases := map[string]store.Command{
		"ese disparador lo usa un comando del sistema": {Name: "x", Trigger: "!STK", Steps: []store.Step{textStep("a")}},
		"ya existe un comando con ese disparador":      {Name: "x", Trigger: "!Hola", Steps: []store.Step{textStep("a")}},
		"escribí un nombre":                            {Name: " ", Trigger: "!x", Steps: []store.Step{textStep("a")}},
		"agregá al menos un paso":                      {Name: "x", Trigger: "!x"},
	}
	for want, cmd := range cases {
		if _, err := saveCommand(st, cmd); err == nil || err.Error() != want {
			t.Errorf("%s: got %v", want, err)
		}
	}
	// editar el mismo comando con su propio disparador está bien
	c.Name = "Hola 2"
	if _, err := saveCommand(st, c); err != nil {
		t.Fatal(err)
	}
	cs, _ := st.ListCommands()
	if len(cs) != 1 || cs[0].Match != "exact" || cs[0].Scope != "both" {
		t.Fatalf("got %+v", cs)
	}
}

func TestFriendlyDuplicateTrigger(t *testing.T) {
	st := newStore(t)
	if err := st.SaveCommand(&store.Command{Name: "a", Trigger: "!a", Match: "exact", Scope: "both"}); err != nil {
		t.Fatal(err)
	}
	err := friendlyErr(st.SaveCommand(&store.Command{Name: "b", Trigger: "!a", Match: "exact", Scope: "both"}))
	if err == nil || err.Error() != "ya existe un comando con ese disparador" {
		t.Fatalf("got %v", err)
	}
}

func TestStepConfigMarshalsAsObject(t *testing.T) {
	b, _ := json.Marshal(store.Command{Steps: []store.Step{textStep("hola")}})
	if !strings.Contains(string(b), `"Config":{"options":["hola"]}`) {
		t.Fatalf("got %s", b)
	}
	var c store.Command
	if err := json.Unmarshal([]byte(`{"Steps":[{"Kind":"text","Config":{"options":["x"]}}]}`), &c); err != nil || string(c.Steps[0].Config) != `{"options":["x"]}` {
		t.Fatalf("got %v %s", err, c.Steps[0].Config)
	}
}

func TestSanitizeFileName(t *testing.T) {
	for in, want := range map[string]string{
		"a<b>.png":        "ab.png",
		`..\x.txt`:        "x.txt",
		"../y.txt":        "y.txt",
		`C:\dir\foto.jpg`: "foto.jpg",
		`q"u|e?*:.txt`:    "que.txt",
		"..":              "archivo",
		"nombre. ":        "nombre",
	} {
		if got := sanitizeFileName(in); got != want {
			t.Errorf("%q: got %q want %q", in, got, want)
		}
	}
}

func TestImportFileSuffixes(t *testing.T) {
	srcDir, dst := t.TempDir(), t.TempDir()
	src := filepath.Join(srcDir, "foto.png")
	os.WriteFile(src, []byte("img"), 0o644)
	for _, want := range []string{"foto.png", "foto-2.png", "foto-3.png"} {
		got, err := importFile(src, dst)
		if err != nil || got != want {
			t.Fatalf("got %q %v want %q", got, err, want)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(dst, "foto-3.png")); string(b) != "img" {
		t.Fatalf("contenido %q", b)
	}
}

func TestImportFileTooBig(t *testing.T) {
	src := filepath.Join(t.TempDir(), "big.bin")
	f, _ := os.Create(src)
	f.Truncate(64<<20 + 1)
	f.Close()
	dst := t.TempDir()
	if _, err := importFile(src, dst); err == nil || err.Error() != "el archivo es muy grande (máx. 64 MB)" {
		t.Fatalf("got %v", err)
	}
	if es, _ := os.ReadDir(dst); len(es) != 0 {
		t.Fatal("copió el archivo grande")
	}
}

func TestSaveSystemCommandRejectsUnknown(t *testing.T) {
	st := newStore(t)
	if err := saveSystemCommand(st, store.SystemCommand{ID: "nope"}); err == nil {
		t.Fatal("aceptó un id desconocido")
	}
	if err := saveSystemCommand(st, store.SystemCommand{ID: "help", Enabled: false, AllowAll: true}); err != nil {
		t.Fatal(err)
	}
	if cs, _ := listSystemCommands(st); len(cs) != 3 || cs[2].ID != "help" || cs[2].Enabled || cs[0].ID != "echo" || cs[0].AllowAll {
		t.Fatalf("got %+v", cs)
	}
}

func TestTestResultKeepsPartialOutputs(t *testing.T) {
	outs := []actions.Output{{Kind: "text", Text: "hola"}}
	r := testResult(outs, errors.New("archivo no encontrado: x.png"))
	if len(r.Outputs) != 2 || r.Outputs[0].Text != "hola" || r.Outputs[1].Text != bot.FailText || r.Outputs[1].Kind != "text" || r.Error != "archivo no encontrado: x.png" {
		t.Fatalf("got %+v", r)
	}
	if r := testResult(outs, nil); len(r.Outputs) != 1 || r.Error != "" {
		t.Fatalf("sin error: %+v", r)
	}
	if r := testResult(nil, nil); r.Outputs == nil {
		t.Fatal("Outputs nil viaja como null a JS")
	}
}
