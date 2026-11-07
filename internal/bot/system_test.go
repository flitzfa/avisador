package bot_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"avisador/internal/bot"
	"avisador/internal/store"
)

func TestEffectiveDefaults(t *testing.T) {
	want := map[string]struct {
		name, desc string
		aliases    []string
		texts      map[string]string
	}{
		"echo": {"Repetir mensaje", "Responde con el texto que escribís después del comando.", []string{"!mensaje", "!decir"},
			map[string]string{"empty": "Escribí algo después del comando, ej: !mensaje Hola"}},
		"sticker": {"Hacer sticker", "Convierte la imagen o el video que mandás o citás en un sticker.", []string{"!sticker", "!stk"},
			map[string]string{
				"no_media":     "Mandá o citá una imagen o video con !sticker",
				"wrong_media":  "Solo puedo hacer stickers de imágenes o videos",
				"too_big":      "El archivo es muy grande (máx. 64 MB)",
				"working":      "⏳ Haciendo el sticker…",
				"failed":       "⚠️ No pude hacer el sticker.",
				"no_converter": "⚠️ No pude preparar el conversor de video, probá más tarde.",
			}},
		"help": {"Ver esta ayuda", "Lista los comandos que podés usar.", []string{"!ayuda", "!help"},
			map[string]string{"header": "📋 Comandos disponibles:", "empty": "No tenés comandos disponibles."}},
	}
	if len(bot.SystemDefs) != 3 || bot.SystemDefs[0].ID != "echo" || bot.SystemDefs[1].ID != "sticker" || bot.SystemDefs[2].ID != "help" {
		t.Fatalf("orden %+v", bot.SystemDefs)
	}
	for id, w := range want {
		e := bot.Effective(store.SystemCommand{ID: id, Enabled: true})
		if e.Name != w.name || e.Description != w.desc || !slices.Equal(e.Aliases, w.aliases) || e.Scope != "both" || len(e.Texts) != len(w.texts) {
			t.Errorf("%s: %+v", id, e)
		}
		for k, v := range w.texts {
			if e.Texts[k] != v {
				t.Errorf("%s.%s: %q", id, k, e.Texts[k])
			}
		}
	}
}

func TestOldSettingStillWorks(t *testing.T) {
	e := newEnv(t, nil)
	e.user(t, "Dueño", "5491100000000", true)
	e.st.SetSetting("syscmd.echo", `{"ID":"echo","Enabled":true,"AllowAll":false}`)
	sc, err := e.st.GetSystemCommand("echo")
	if err != nil {
		t.Fatal(err)
	}
	ef := bot.Effective(sc)
	if ef.Name != "Repetir mensaje" || !slices.Equal(ef.Aliases, []string{"!mensaje", "!decir"}) || ef.Scope != "both" {
		t.Fatalf("%+v", ef)
	}
	e.b.Handle(context.Background(), msg("5491100000000", "!mensaje"))
	if got := e.texts(); len(got) != 1 || got[0] != "Escribí algo después del comando, ej: !mensaje Hola" {
		t.Fatal(got)
	}
}

func TestCustomAliasMatches(t *testing.T) {
	e := newEnv(t, nil)
	e.user(t, "Dueño", "5491100000000", true)
	e.st.SaveSystemCommand(store.SystemCommand{ID: "sticker", Enabled: true, AllowAll: true, Aliases: []string{"!s"}})
	e.b.Handle(context.Background(), msg("5491100000000", "!s"))
	if got := e.texts(); len(got) != 1 || !strings.Contains(got[0], "Mandá o citá") {
		t.Fatal(got)
	}
	e.b.Handle(context.Background(), msg("5491100000000", "!stk"))
	if got := e.texts(); len(got) != 1 {
		t.Fatal("el alias quitado no debía responder", got)
	}
}

func TestSystemScope(t *testing.T) {
	e := newEnv(t, nil)
	e.st.SaveSystemCommand(store.SystemCommand{ID: "sticker", Enabled: true, AllowAll: true, Scope: "private"})
	e.cmd(t, store.Command{Name: "C", Trigger: "sticker", Match: "contains", AllowAll: true})
	m := msg("1", "!sticker")
	m.IsGroup = true
	e.b.Handle(context.Background(), m)
	if got := e.texts(); len(got) != 0 {
		t.Fatal("fuera de alcance debía callar", got)
	}
	e.b.Handle(context.Background(), msg("1", "!sticker"))
	if got := e.texts(); len(got) != 1 || !strings.Contains(got[0], "Mandá o citá") {
		t.Fatal(got)
	}
}

func TestCustomTexts(t *testing.T) {
	e := newEnv(t, nil)
	e.user(t, "Ana", "5491100000000", true)
	e.st.SaveSystemCommand(store.SystemCommand{ID: "sticker", Enabled: true, AllowAll: true,
		Texts: map[string]string{"no_media": "Hola {nombre}, mandá una foto"}})
	e.b.Handle(context.Background(), msg("5491100000000", "!stk"))
	if got := e.texts(); len(got) != 1 || got[0] != "Hola Ana, mandá una foto" {
		t.Fatal(got)
	}
}

func TestHelpUsesCustomNameAndHeader(t *testing.T) {
	e := newEnv(t, nil)
	e.st.SaveSystemCommand(store.SystemCommand{ID: "help", Enabled: true, AllowAll: true, Name: "Ayudita", Texts: map[string]string{"header": "Menú:"}})
	e.st.SaveSystemCommand(store.SystemCommand{ID: "sticker", Enabled: true, AllowAll: true, Aliases: []string{"!s", "!stk"}})
	h := e.b.HelpText("999")
	if !strings.HasPrefix(h, "Menú:\n") || !strings.Contains(h, "• !ayuda — Ayudita") || !strings.Contains(h, "• !s — Hacer sticker") {
		t.Fatal(h)
	}
	e.st.SaveSystemCommand(store.SystemCommand{ID: "help", Enabled: true, AllowAll: true, Texts: map[string]string{"empty": "Nada para vos"}})
	e.st.SaveSystemCommand(store.SystemCommand{ID: "sticker", Enabled: false, AllowAll: true})
	if h := e.b.HelpText(""); !strings.Contains(h, "!ayuda") {
		t.Fatal(h)
	}
	e.st.SaveSystemCommand(store.SystemCommand{ID: "help", Enabled: false, AllowAll: true, Texts: map[string]string{"empty": "Nada para vos"}})
	if h := e.b.HelpText(""); h != "Nada para vos" {
		t.Fatal(h)
	}
}
