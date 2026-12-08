package bot_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"avisador/internal/actions"
	"avisador/internal/bot"
	"avisador/internal/sticker"
	"avisador/internal/store"
	"avisador/internal/wa"
)

type panicStk struct{}

func (panicStk) FromImage([]byte) ([]byte, error)                                       { panic("boom") }
func (panicStk) FromVideoWithAudio(context.Context, []byte, bool) (sticker.Result, error) { panic("boom") }

type env struct {
	st *store.Store
	fk *wa.Fake
	b  *bot.Bot
}

func newEnv(t *testing.T, stk bot.StickerMaker) *env {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	fk := &wa.Fake{}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	return &env{st, fk, bot.New(st, fk, actions.NewRunner(t.TempDir()), stk, log)}
}

func textStep(s string) store.Step {
	c, _ := json.Marshal(actions.TextConfig{Options: []string{s}})
	return store.Step{Kind: "text", Config: c}
}

func (e *env) user(t *testing.T, name, phone string, owner bool) int64 {
	t.Helper()
	u := &store.User{Name: name, Phone: phone, IsOwner: owner}
	if err := e.st.SaveUser(u); err != nil {
		t.Fatal(err)
	}
	return u.ID
}

func (e *env) cmd(t *testing.T, c store.Command) store.Command {
	t.Helper()
	if c.Scope == "" {
		c.Scope = "both"
	}
	c.Enabled = true
	if len(c.Steps) == 0 {
		c.Steps = []store.Step{textStep("ok:" + c.Trigger)}
	}
	if err := e.st.SaveCommand(&c); err != nil {
		t.Fatal(err)
	}
	return c
}

func (e *env) texts() []string {
	var out []string
	for _, s := range e.fk.SentSnapshot() {
		out = append(out, s.Text)
	}
	return out
}

func msg(phone, text string) *wa.Incoming {
	return &wa.Incoming{ID: "m1", ChatJID: "c@s.whatsapp.net", SenderPhone: phone, Text: text}
}

func TestPriorityExactBeatsContains(t *testing.T) {
	e := newEnv(t, nil)
	e.cmd(t, store.Command{Name: "A", Trigger: "clima", Match: "contains", AllowAll: true})
	e.cmd(t, store.Command{Name: "B", Trigger: "!clima", Match: "exact", AllowAll: true})
	e.b.Handle(context.Background(), msg("111111111", "!clima"))
	if got := e.texts(); len(got) != 1 || got[0] != "ok:!clima" {
		t.Fatal(got)
	}
}

func TestPermissions(t *testing.T) {
	e := newEnv(t, nil)
	e.user(t, "Dueño", "5491100000000", true)
	ana := e.user(t, "Ana", "5491112345678", false)
	e.cmd(t, store.Command{Name: "X", Trigger: "!x", Match: "exact", AllowUserIDs: []int64{ana}})
	ctx := context.Background()

	e.b.Handle(ctx, msg("541112345678", "!x")) // ana, otro formato
	if len(e.fk.SentSnapshot()) != 1 {
		t.Fatal("ana debía responder")
	}
	e.b.Handle(ctx, msg("999999999", "!x"))
	e.b.Handle(ctx, msg("", "!x"))
	if len(e.fk.SentSnapshot()) != 1 {
		t.Fatal("desconocido / sin teléfono no debía responder")
	}
	e.b.Handle(ctx, msg("5491100000000", "!x")) // dueño fuera de la lista
	if len(e.fk.SentSnapshot()) != 2 {
		t.Fatal("el dueño debía responder")
	}
	e.cmd(t, store.Command{Name: "Y", Trigger: "!y", Match: "exact", AllowAll: true})
	e.b.Handle(ctx, msg("", "!y"))
	if len(e.fk.SentSnapshot()) != 3 {
		t.Fatal("AllowAll con teléfono vacío debía responder")
	}
}

func TestScope(t *testing.T) {
	e := newEnv(t, nil)
	e.cmd(t, store.Command{Name: "P", Trigger: "!p", Match: "exact", Scope: "private", AllowAll: true})
	e.cmd(t, store.Command{Name: "G", Trigger: "!g", Match: "exact", Scope: "groups", AllowAll: true})
	ctx := context.Background()
	m := msg("111111111", "!p")
	m.IsGroup = true
	e.b.Handle(ctx, m)
	e.b.Handle(ctx, msg("111111111", "!g"))
	if n := len(e.fk.SentSnapshot()); n != 0 {
		t.Fatal(n)
	}
	e.b.Handle(ctx, msg("111111111", "!p"))
	m = msg("111111111", "!g")
	m.IsGroup = true
	e.b.Handle(ctx, m)
	if n := len(e.fk.SentSnapshot()); n != 2 {
		t.Fatal(n)
	}
}

func TestPowerOff(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.db")
	st, _ := store.Open(path)
	fk := &wa.Fake{}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	b := bot.New(st, fk, actions.NewRunner(t.TempDir()), nil, log)
	if !b.Power() {
		t.Fatal("debe iniciar encendido")
	}
	c := store.Command{Name: "X", Trigger: "!x", Match: "exact", Enabled: true, Scope: "both", AllowAll: true, Steps: []store.Step{textStep("hi")}}
	st.SaveCommand(&c)
	if err := b.SetPower(false); err != nil {
		t.Fatal(err)
	}
	b.Handle(context.Background(), msg("1", "!x"))
	st.Close()
	st, _ = store.Open(path)
	defer st.Close()
	b = bot.New(st, fk, actions.NewRunner(t.TempDir()), nil, log)
	if b.Power() {
		t.Fatal("debe seguir apagado")
	}
	b.Handle(context.Background(), msg("1", "!x"))
	if len(fk.SentSnapshot()) != 0 {
		t.Fatal("no debía enviar")
	}
}

func TestEchoDoesNotLoop(t *testing.T) {
	e := newEnv(t, nil)
	e.user(t, "Dueño", "5491100000000", true)
	m := msg("5491100000000", "!mensaje !mensaje hola")
	m.FromMe = true
	e.b.Handle(context.Background(), m)
	if got := e.texts(); len(got) != 1 || got[0] != "!mensaje hola" {
		t.Fatal(got)
	}
}

func TestEchoEmptyAndDisabled(t *testing.T) {
	e := newEnv(t, nil)
	e.user(t, "Dueño", "5491100000000", true)
	e.b.Handle(context.Background(), msg("5491100000000", "!mensaje"))
	if got := e.texts(); len(got) != 1 || !strings.HasPrefix(got[0], "Escribí algo") {
		t.Fatal(got)
	}
	e.st.SaveSystemCommand(store.SystemCommand{ID: "echo", Enabled: false, AllowAll: true})
	e.b.Handle(context.Background(), msg("5491100000000", "!decir x"))
	if len(e.fk.SentSnapshot()) != 1 {
		t.Fatal("deshabilitado debe callar")
	}
}

func TestStepFailureSendsPartialAndWarning(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(500) }))
	defer srv.Close()
	e := newEnv(t, nil)
	hc, _ := json.Marshal(actions.HTTPConfig{Method: "GET", URL: srv.URL})
	e.cmd(t, store.Command{Name: "F", Trigger: "!f", Match: "exact", AllowAll: true,
		Steps: []store.Step{textStep("a"), {Kind: "http", Config: hc}}})
	e.b.Handle(context.Background(), msg("1", "!f"))
	got := e.texts()
	if len(got) != 2 || got[0] != "a" || got[1] != "⚠️ No pude completar el comando." {
		t.Fatal(got)
	}
	if !strings.Contains(e.b.LastError(), "!f") {
		t.Fatal(e.b.LastError())
	}
}

func TestHelpListsOnlyAllowed(t *testing.T) {
	e := newEnv(t, nil)
	ana := e.user(t, "Ana", "5491112345678", false)
	e.cmd(t, store.Command{Name: "Secreto", Trigger: "!sec", Match: "exact", AllowUserIDs: []int64{ana}})
	e.cmd(t, store.Command{Name: "Público", Trigger: "!pub", Match: "exact", AllowAll: true})
	other := e.b.HelpText("999999999")
	if strings.Contains(other, "!sec") || !strings.Contains(other, "• !pub — Público") || !strings.HasPrefix(other, "📋 Comandos disponibles:") {
		t.Fatal(other)
	}
	if !strings.Contains(other, "• !ayuda — Ver esta ayuda") || strings.Contains(other, "!mensaje") {
		t.Fatal(other)
	}
	if !strings.Contains(e.b.HelpText("541112345678"), "!sec") {
		t.Fatal("ana debe ver !sec")
	}
}

func TestSimulateIgnoresPermissions(t *testing.T) {
	e := newEnv(t, nil)
	c := store.Command{Name: "S", Trigger: "!s", Match: "exact", Steps: []store.Step{textStep("hola")}}
	outs, err := e.b.Simulate(context.Background(), c, "!s", "Zoe")
	if err != nil || len(outs) != 1 || outs[0].Text != "hola" {
		t.Fatal(outs, err)
	}
}

func TestStickerHint(t *testing.T) {
	e := newEnv(t, nil)
	e.user(t, "Dueño", "5491100000000", true)
	e.b.Handle(context.Background(), msg("5491100000000", "!stk"))
	if got := e.texts(); len(got) != 1 || !strings.Contains(got[0], "Mandá o citá") {
		t.Fatal(got)
	}
}

func TestHandleRecoversPanic(t *testing.T) {
	e := newEnv(t, panicStk{})
	e.fk.Media = []byte("x")
	e.user(t, "Dueño", "5491100000000", true)
	m := msg("5491100000000", "!sticker")
	m.Media = wa.MediaImage
	e.b.Handle(context.Background(), m) // no debe propagar
	if e.b.LastError() == "" {
		t.Fatal("debía registrar el pánico")
	}
}

func TestRestrictedBestMatchSilencesLowerMatches(t *testing.T) {
	e := newEnv(t, nil)
	ana := e.user(t, "Ana", "5491112345678", false)
	e.cmd(t, store.Command{Name: "A", Trigger: "!clima", Match: "exact", AllowUserIDs: []int64{ana}})
	e.cmd(t, store.Command{Name: "B", Trigger: "clima", Match: "contains", AllowAll: true})
	e.b.Handle(context.Background(), msg("999999999", "!clima"))
	if got := e.texts(); len(got) != 0 {
		t.Fatal(got)
	}
}

func TestScopeBestMatchSilences(t *testing.T) {
	e := newEnv(t, nil)
	e.cmd(t, store.Command{Name: "A", Trigger: "!clima", Match: "exact", Scope: "private", AllowAll: true})
	e.cmd(t, store.Command{Name: "B", Trigger: "clima", Match: "contains", AllowAll: true})
	m := msg("999999999", "!clima")
	m.IsGroup = true
	e.b.Handle(context.Background(), m)
	if got := e.texts(); len(got) != 0 {
		t.Fatal(got)
	}
}

type okStk struct{}

func (okStk) FromImage([]byte) ([]byte, error) { return []byte("img"), nil }
func (okStk) FromVideoWithAudio(_ context.Context, _ []byte, withAudio bool) (sticker.Result, error) {
	res := sticker.Result{WebP: []byte("vid")}
	if withAudio {
		res.Audio = []byte("ogg")
		res.AudioSeconds = 2
	}
	return res, nil
}

func TestStickerReplies(t *testing.T) {
	e := newEnv(t, okStk{})
	e.user(t, "Dueño", "5491100000000", true)
	e.fk.Media = []byte("x")
	send := func(k wa.MediaKind) {
		m := msg("5491100000000", "!sticker")
		m.Media = k
		e.b.Handle(context.Background(), m)
	}
	send("other")
	if got := e.texts(); len(got) != 1 || !strings.Contains(got[0], "Solo puedo hacer stickers") {
		t.Fatal(got)
	}
	send(wa.MediaImage)
	send(wa.MediaVideo)
	var plain, anim, withAudio int
	var texts []string
	for _, s := range e.fk.SentSnapshot() {
		switch s.Kind {
		case "sticker":
			plain++
		case "sticker-animated":
			anim++
			if len(s.Audio) > 0 && s.AudioSeconds == 2 {
				withAudio++
			}
		case "text":
			texts = append(texts, s.Text)
		}
	}
	if plain != 1 || anim != 1 || withAudio != 1 || len(texts) != 2 || !strings.Contains(texts[1], "Haciendo el sticker") {
		t.Fatal(plain, anim, withAudio, texts)
	}
	e.fk.Media = make([]byte, 64<<20+1)
	send(wa.MediaImage)
	got := e.texts()
	if !strings.Contains(got[len(got)-1], "muy grande") {
		t.Fatal(got)
	}
	// Size declarado > 64 MB: se rechaza sin descargar.
	before := e.fk.Downloads
	m := msg("5491100000000", "!sticker")
	m.Media, m.Size = wa.MediaVideo, 65<<20
	e.b.Handle(context.Background(), m)
	got = e.texts()
	if !strings.Contains(got[len(got)-1], "muy grande") || e.fk.Downloads != before {
		t.Fatal(got, e.fk.Downloads, before)
	}
}
