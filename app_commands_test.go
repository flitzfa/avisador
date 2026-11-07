package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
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
		`ese disparador lo usa el comando integrado "Hacer sticker"`: {Name: "x", Trigger: "!STK", Steps: []store.Step{textStep("a")}},
		"ya existe un comando con ese disparador":                    {Name: "x", Trigger: "!Hola", Steps: []store.Step{textStep("a")}},
		"escribí un nombre":       {Name: " ", Trigger: "!x", Steps: []store.Step{textStep("a")}},
		"agregá al menos un paso": {Name: "x", Trigger: "!x"},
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
	if err := saveSystemCommand(st, store.SystemCommand{ID: "help", Enabled: false, AllowAll: true, Aliases: []string{"!ayuda"}}); err != nil {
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

func TestSaveSystemValidation(t *testing.T) {
	st := newStore(t)
	if err := st.SaveCommand(&store.Command{Name: "mio", Trigger: "!mio", Match: "exact", Scope: "both"}); err != nil {
		t.Fatal(err)
	}
	cases := map[string]store.SystemCommand{
		"agregá al menos un disparador":                                   {ID: "sticker", Aliases: []string{" "}},
		"el disparador no puede tener espacios: !mi sticker":              {ID: "sticker", Aliases: []string{"!mi sticker"}},
		"el disparador es muy largo (máx. 30 caracteres)":                 {ID: "sticker", Aliases: []string{"!" + strings.Repeat("a", 30)}},
		"el disparador !s está repetido":                                  {ID: "sticker", Aliases: []string{"!s", "!S"}},
		`ese disparador ya lo usa el comando integrado "Repetir mensaje"`: {ID: "sticker", Aliases: []string{"!decir"}},
		"ya existe un comando con ese disparador":                         {ID: "sticker", Aliases: []string{"!MIO"}},
		"elegí dónde responde":                                            {ID: "sticker", Aliases: []string{"!s"}, Scope: "todos"},
		"el nombre es muy largo (máx. 60 caracteres)":                     {ID: "sticker", Aliases: []string{"!s"}, Name: strings.Repeat("a", 61)},
		"el texto es muy largo (máx. 1000 caracteres)":                    {ID: "sticker", Aliases: []string{"!s"}, Texts: map[string]string{"failed": strings.Repeat("a", 1001)}},
	}
	for want, c := range cases {
		if err := saveSystemCommand(st, c); err == nil || err.Error() != want {
			t.Errorf("%s: got %v", want, err)
		}
	}
	// Valores iguales al default se guardan vacíos; claves desconocidas se descartan.
	err := saveSystemCommand(st, store.SystemCommand{ID: "sticker", Enabled: true, AllowAll: true, Name: " Hacer sticker ", Scope: "both",
		Aliases: []string{"!sticker", "!stk"}, Texts: map[string]string{"failed": "⚠️ No pude hacer el sticker.", "nope": "x", "too_big": " Muy grande "}})
	if err != nil {
		t.Fatal(err)
	}
	sc, _ := st.GetSystemCommand("sticker")
	if sc.Name != "" || sc.Aliases != nil || sc.Scope != "" || len(sc.Texts) != 1 || sc.Texts["too_big"] != "Muy grande" {
		t.Fatalf("%+v", sc)
	}
	// un alias propio se puede volver a guardar sin chocar consigo mismo
	if err := saveSystemCommand(st, store.SystemCommand{ID: "sticker", Aliases: []string{"!s", "!stk"}}); err != nil {
		t.Fatal(err)
	}
	if err := saveSystemCommand(st, store.SystemCommand{ID: "echo", Aliases: []string{"!s"}}); err == nil || err.Error() != `ese disparador ya lo usa el comando integrado "Hacer sticker"` {
		t.Fatal(err)
	}
}

func TestCustomTriggerCollidesWithEditedAlias(t *testing.T) {
	st := newStore(t)
	if err := saveSystemCommand(st, store.SystemCommand{ID: "sticker", Enabled: true, AllowAll: true, Name: "Stickers", Aliases: []string{"!s", "!sticker"}}); err != nil {
		t.Fatal(err)
	}
	_, err := saveCommand(st, store.Command{Name: "x", Trigger: "!S", Steps: []store.Step{textStep("a")}})
	if err == nil || err.Error() != `ese disparador lo usa el comando integrado "Stickers"` {
		t.Fatalf("got %v", err)
	}
	if _, err := saveCommand(st, store.Command{Name: "x", Trigger: "!stk", Steps: []store.Step{textStep("a")}}); err != nil {
		t.Fatalf("!stk debía quedar libre: %v", err)
	}
}

func TestResetSystemCommand(t *testing.T) {
	st := newStore(t)
	if err := saveSystemCommand(st, store.SystemCommand{ID: "echo", Enabled: false, AllowAll: false, AllowUserIDs: []int64{7},
		Name: "Eco", Description: "d", Aliases: []string{"!eco"}, Scope: "groups", Texts: map[string]string{"empty": "x"}}); err != nil {
		t.Fatal(err)
	}
	if err := resetSystemCommand(st, "echo"); err != nil {
		t.Fatal(err)
	}
	sc, _ := st.GetSystemCommand("echo")
	if sc.Enabled || sc.AllowAll || !slices.Equal(sc.AllowUserIDs, []int64{7}) || sc.Name != "" || sc.Description != "" || sc.Aliases != nil || sc.Scope != "" || sc.Texts != nil {
		t.Fatalf("%+v", sc)
	}
	if err := resetSystemCommand(st, "nope"); err == nil {
		t.Fatal("aceptó id desconocido")
	}
}

func TestListSystemCommandsDTO(t *testing.T) {
	st := newStore(t)
	saveSystemCommand(st, store.SystemCommand{ID: "sticker", Enabled: true, AllowAll: true, Aliases: []string{"!s"}, Texts: map[string]string{"failed": "uy"}})
	cs, err := listSystemCommands(st)
	if err != nil || len(cs) != 3 {
		t.Fatal(cs, err)
	}
	s := cs[1]
	if s.ID != "sticker" || s.Name != "Hacer sticker" || s.DefaultName != "Hacer sticker" || !slices.Equal(s.Aliases, []string{"!s"}) ||
		!slices.Equal(s.DefaultAliases, []string{"!sticker", "!stk"}) || s.Scope != "both" || len(s.Texts) != 6 {
		t.Fatalf("%+v", s)
	}
	if s.Texts[0].Key != "no_media" || s.Texts[0].Label != "Cuando no mandan imagen ni video" || s.Texts[0].Value != s.Texts[0].Default || s.Texts[4].Key != "failed" || s.Texts[4].Value != "uy" {
		t.Fatalf("%+v", s.Texts)
	}
}
