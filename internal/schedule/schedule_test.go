package schedule_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"avisador/internal/actions"
	"avisador/internal/schedule"
	"avisador/internal/store"
	"avisador/internal/wa"
)

func TestNextRun(t *testing.T) {
	loc := time.Local
	base := time.Date(2026, 11, 7, 10, 0, 0, 0, loc) // sábado
	n, _ := schedule.NextRun(store.ScheduleSpec{Kind: "daily", At: "09:00"}, base)
	if !n.Equal(time.Date(2026, 11, 8, 9, 0, 0, 0, loc)) {
		t.Fatal(n)
	}
	n, _ = schedule.NextRun(store.ScheduleSpec{Kind: "daily", At: "11:00"}, base)
	if !n.Equal(time.Date(2026, 11, 7, 11, 0, 0, 0, loc)) {
		t.Fatal(n)
	}
	// estrictamente mayor: a la hora exacta pasa al día siguiente
	n, _ = schedule.NextRun(store.ScheduleSpec{Kind: "daily", At: "10:00"}, base)
	if !n.Equal(time.Date(2026, 11, 8, 10, 0, 0, 0, loc)) {
		t.Fatal(n)
	}
	n, _ = schedule.NextRun(store.ScheduleSpec{Kind: "weekly", At: "08:30", Days: []int{1}}, base) // lunes
	if !n.Equal(time.Date(2026, 11, 9, 8, 30, 0, 0, loc)) {
		t.Fatal(n)
	}
	// mismo día de la semana pero la hora ya pasó: la semana siguiente
	n, _ = schedule.NextRun(store.ScheduleSpec{Kind: "weekly", At: "09:00", Days: []int{6}}, base)
	if !n.Equal(time.Date(2026, 11, 14, 9, 0, 0, 0, loc)) {
		t.Fatal(n)
	}
	if _, ok := schedule.NextRun(store.ScheduleSpec{Kind: "once", Date: "2026-11-06", At: "09:00"}, base); ok {
		t.Fatal("once en el pasado")
	}
	n, ok := schedule.NextRun(store.ScheduleSpec{Kind: "once", Date: "2026-11-07", At: "12:00"}, base)
	if !ok || !n.Equal(time.Date(2026, 11, 7, 12, 0, 0, 0, loc)) {
		t.Fatal(n, ok)
	}
	n, _ = schedule.NextRun(store.ScheduleSpec{Kind: "every", EveryMinutes: 15}, base)
	if !n.Equal(base.Add(15 * time.Minute)) {
		t.Fatal(n)
	}
	// every se redondea al minuto
	n, _ = schedule.NextRun(store.ScheduleSpec{Kind: "every", EveryMinutes: 1}, base.Add(30*time.Second))
	if !n.Equal(base.Add(time.Minute)) {
		t.Fatal(n)
	}
}

func TestValidate(t *testing.T) {
	bad := []store.ScheduleSpec{
		{Kind: "daily", At: "25:00"},
		{Kind: "daily", At: "9:00"},
		{Kind: "weekly", At: "09:00"},
		{Kind: "weekly", At: "09:00", Days: []int{7}},
		{Kind: "every", EveryMinutes: 0},
		{Kind: "once", Date: "2026-13-01", At: "09:00"},
		{Kind: "otro"},
	}
	for _, s := range bad {
		if schedule.Validate(s) == nil {
			t.Errorf("debía fallar: %+v", s)
		}
	}
	good := []store.ScheduleSpec{
		{Kind: "daily", At: "00:00"},
		{Kind: "weekly", At: "23:59", Days: []int{0, 6}},
		{Kind: "every", EveryMinutes: 1},
		{Kind: "once", Date: "2026-11-07", At: "09:00"},
	}
	for _, s := range good {
		if err := schedule.Validate(s); err != nil {
			t.Errorf("%+v: %v", s, err)
		}
	}
}

type env struct {
	st                 *store.Store
	fake               *wa.Fake
	r                  *schedule.Runner
	powered, connected bool
	errs               []string
}

func newEnv(t *testing.T) *env {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	e := &env{st: st, fake: &wa.Fake{}, powered: true, connected: true}
	e.r = schedule.NewRunner(st, e.fake, actions.NewRunner(t.TempDir()), func() bool { return e.powered }, func() bool { return e.connected }, slog.New(slog.DiscardHandler))
	e.r.OnError = func(s string) { e.errs = append(e.errs, s) }
	return e
}

var now = time.Date(2026, 11, 7, 10, 0, 0, 0, time.Local)

func (e *env) add(t *testing.T, spec store.ScheduleSpec, due time.Time, steps ...store.Step) store.Schedule {
	t.Helper()
	if len(steps) == 0 {
		steps = []store.Step{{Kind: "text", Config: json.RawMessage(`{"options":["hola {nombre} {hora}"]}`)}}
	}
	sc := store.Schedule{Name: "p", Enabled: true, Spec: spec, TargetJID: "g@g.us", TargetName: "Grupo", Steps: steps, NextRunAt: &due}
	if err := e.st.SaveSchedule(&sc); err != nil {
		t.Fatal(err)
	}
	return sc
}

func (e *env) get(t *testing.T) store.Schedule {
	t.Helper()
	l, err := e.st.ListSchedules()
	if err != nil || len(l) != 1 {
		t.Fatal(l, err)
	}
	return l[0]
}

var daily = store.ScheduleSpec{Kind: "daily", At: "10:00"}

func TestTickSendsAndAdvances(t *testing.T) {
	e := newEnv(t)
	e.add(t, daily, now.Add(-time.Minute))
	e.r.Tick(context.Background(), now)
	sent := e.fake.SentSnapshot()
	if len(sent) != 1 || sent[0].ChatJID != "g@g.us" || sent[0].QuoteID != "" || sent[0].Text != "hola Grupo 10:00" {
		t.Fatalf("%+v", sent)
	}
	got := e.get(t)
	if want := time.Date(2026, 11, 8, 10, 0, 0, 0, time.Local); got.NextRunAt == nil || !got.NextRunAt.Equal(want) || !got.Enabled {
		t.Fatalf("%+v", got.NextRunAt)
	}
	e.r.Tick(context.Background(), now.Add(time.Minute)) // no vuelve a enviar
	if len(e.fake.SentSnapshot()) != 1 {
		t.Fatal("doble envío")
	}
}

func TestTickSkipsMissedRuns(t *testing.T) {
	e := newEnv(t)
	e.add(t, daily, now.Add(-3*time.Hour))
	e.r.Tick(context.Background(), now)
	if len(e.fake.SentSnapshot()) != 0 {
		t.Fatal("no debía enviar")
	}
	if got := e.get(t); got.NextRunAt == nil || !got.NextRunAt.After(now) {
		t.Fatal(got.NextRunAt)
	}
}

func TestTickPoweredOff(t *testing.T) {
	e := newEnv(t)
	e.powered = false
	e.add(t, daily, now.Add(-time.Minute))
	e.r.Tick(context.Background(), now)
	if len(e.fake.SentSnapshot()) != 0 {
		t.Fatal("no debía enviar")
	}
	if got := e.get(t); got.NextRunAt == nil || !got.NextRunAt.After(now) {
		t.Fatal(got.NextRunAt)
	}
}

func TestTickWaitsWhileDisconnected(t *testing.T) {
	e := newEnv(t)
	e.connected = false
	due := now.Add(-time.Minute)
	e.add(t, daily, due)
	e.r.Tick(context.Background(), now)
	if len(e.fake.SentSnapshot()) != 0 {
		t.Fatal("no debía enviar")
	}
	if got := e.get(t); got.NextRunAt == nil || !got.NextRunAt.Equal(due) {
		t.Fatalf("debía quedar vencido: %v", got.NextRunAt)
	}
	e.connected = true
	e.r.Tick(context.Background(), now.Add(2*time.Minute))
	if len(e.fake.SentSnapshot()) != 1 {
		t.Fatal("debía enviar al reconectar")
	}
	if got := e.get(t); got.NextRunAt == nil || !got.NextRunAt.After(now) {
		t.Fatal(got.NextRunAt)
	}
}

func TestOnceDisablesAfterRun(t *testing.T) {
	e := newEnv(t)
	e.add(t, store.ScheduleSpec{Kind: "once", Date: "2026-11-07", At: "09:59"}, now.Add(-time.Minute))
	e.r.Tick(context.Background(), now)
	if len(e.fake.SentSnapshot()) != 1 {
		t.Fatal("debía enviar")
	}
	if got := e.get(t); got.Enabled || got.NextRunAt != nil {
		t.Fatalf("%+v", got)
	}
}

func TestTickSkipsDisabledAndFuture(t *testing.T) {
	e := newEnv(t)
	sc := e.add(t, daily, now.Add(time.Hour))
	e.r.Tick(context.Background(), now)
	sc.Enabled = false
	past := now.Add(-time.Minute)
	sc.NextRunAt = &past
	if err := e.st.SaveSchedule(&sc); err != nil {
		t.Fatal(err)
	}
	e.r.Tick(context.Background(), now)
	if len(e.fake.SentSnapshot()) != 0 {
		t.Fatal("no debía enviar")
	}
}

func TestTickStepFailureSendsPartialAndReports(t *testing.T) {
	e := newEnv(t)
	bad := store.Step{Kind: "file", Config: json.RawMessage(`{"path":"no-existe.png"}`)}
	ok := store.Step{Kind: "text", Config: json.RawMessage(`{"options":["antes"]}`)}
	e.add(t, daily, now.Add(-time.Minute), ok, bad)
	e.r.Tick(context.Background(), now)
	sent := e.fake.SentSnapshot()
	if len(sent) != 1 || sent[0].Text != "antes" {
		t.Fatalf("%+v", sent)
	}
	if len(e.errs) != 1 || !strings.HasPrefix(e.errs[0], `programado "p": `) {
		t.Fatal(e.errs)
	}
}

func TestTickRecoversPanic(t *testing.T) {
	e := newEnv(t)
	e.add(t, daily, now.Add(-time.Minute))
	e.r = schedule.NewRunner(e.st, e.fake, nil, func() bool { return true }, func() bool { return true }, slog.New(slog.DiscardHandler)) // runner nil → pánico
	e.r.Tick(context.Background(), now)
	if got := e.get(t); got.NextRunAt == nil || !got.NextRunAt.After(now) {
		t.Fatal("debía avanzar igual")
	}
}
