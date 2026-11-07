package bot_test

import (
	"testing"

	"avisador/internal/bot"
	"avisador/internal/store"
)

func TestMatchTrigger(t *testing.T) {
	c := store.Command{Trigger: "!hola", Match: "exact"}
	if r, ok := bot.MatchTrigger("!HOLA  mundo", c); !ok || r != "mundo" {
		t.Fatal(r, ok)
	}
	if _, ok := bot.MatchTrigger("!holaa", c); ok {
		t.Fatal()
	}
	if _, ok := bot.MatchTrigger("che hola ¿todo bien?", store.Command{Trigger: "hola", Match: "contains"}); !ok {
		t.Fatal()
	}
	if r, ok := bot.MatchTrigger("Precio  Café", store.Command{Trigger: "precio", Match: "prefix"}); !ok || r != "Café" {
		t.Fatal(r, ok)
	}
	if r, ok := bot.MatchTrigger("  !hola", c); !ok || r != "" {
		t.Fatal(r, ok)
	}
}

func TestValidateTrigger(t *testing.T) {
	ex := []store.Command{{ID: 1, Trigger: "!Hola"}}
	sys := []bot.EffectiveSystem{
		bot.Effective(store.SystemCommand{ID: "sticker"}),
		bot.Effective(store.SystemCommand{ID: "help", Name: "Stickers", Aliases: []string{"!s"}}),
	}
	cases := []struct {
		trig string
		self int64
		want string
	}{
		{"  ", 0, "el disparador no puede estar vacío"},
		{"!STK", 0, `ese disparador lo usa el comando integrado "Hacer sticker"`},
		{"!s", 0, `ese disparador lo usa el comando integrado "Stickers"`},
		{"!hola", 0, "ya existe un comando con ese disparador"},
		{"!hola", 1, ""},
		{"!nuevo", 0, ""},
	}
	for _, c := range cases {
		err := bot.ValidateTrigger(c.trig, sys, ex, c.self)
		got := ""
		if err != nil {
			got = err.Error()
		}
		if got != c.want {
			t.Errorf("%q: %q != %q", c.trig, got, c.want)
		}
	}
}
