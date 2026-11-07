package store_test

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"avisador/internal/store"
)

func open(t *testing.T) *store.Store {
	t.Helper()
	s, err := store.Open(filepath.Join(t.TempDir(), "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestCommandRoundTripWithStepsAndAllow(t *testing.T) {
	s := open(t)
	u := &store.User{Name: "Ana", Phone: "+54 9 11 1234-5678"}
	if err := s.SaveUser(u); err != nil || u.ID == 0 || u.Phone != "5491112345678" {
		t.Fatal(u, err)
	}
	c := &store.Command{Name: "Hola", Trigger: "!hola", Match: "exact", Enabled: true, Scope: "both",
		AllowUserIDs: []int64{u.ID},
		Steps: []store.Step{
			{Kind: "text", Config: json.RawMessage(`{"text":"hola"}`)},
			{Kind: "http", Config: json.RawMessage(`{"url":"http://x"}`)},
		}}
	if err := s.SaveCommand(c); err != nil || c.ID == 0 {
		t.Fatal(err)
	}
	list, err := s.ListCommands()
	if err != nil || len(list) != 1 {
		t.Fatal(list, err)
	}
	got := list[0]
	if got.Name != "Hola" || got.Trigger != "!hola" || got.Match != "exact" || !got.Enabled || got.Scope != "both" || got.AllowAll ||
		!reflect.DeepEqual(got.AllowUserIDs, []int64{u.ID}) || len(got.Steps) != 2 ||
		got.Steps[0].Kind != "text" || string(got.Steps[0].Config) != `{"text":"hola"}` || got.Steps[1].Kind != "http" {
		t.Fatalf("%+v", got)
	}
	c.Steps = c.Steps[:1]
	if err := s.SaveCommand(c); err != nil {
		t.Fatal(err)
	}
	list, _ = s.ListCommands()
	if len(list) != 1 || len(list[0].Steps) != 1 {
		t.Fatalf("%+v", list)
	}
	if err := s.DeleteUser(u.ID); err != nil {
		t.Fatal(err)
	}
	list, _ = s.ListCommands()
	if len(list[0].AllowUserIDs) != 0 {
		t.Fatal(list[0].AllowUserIDs)
	}
	if err := s.DeleteCommand(c.ID); err != nil {
		t.Fatal(err)
	}
	var n int
	s.DB().QueryRow(`SELECT COUNT(*) FROM steps`).Scan(&n)
	if n != 0 {
		t.Fatal("pasos huérfanos", n)
	}
}

func TestSingleOwner(t *testing.T) {
	s := open(t)
	if o, err := s.Owner(); o != nil || err != nil {
		t.Fatal(o, err)
	}
	a := &store.User{Name: "A", Phone: "5491111111111", IsOwner: true}
	b := &store.User{Name: "B", Phone: "5491122222222", IsOwner: true}
	if err := s.SaveUser(a); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveUser(b); err != nil {
		t.Fatal(err)
	}
	o, err := s.Owner()
	if err != nil || o == nil || o.ID != b.ID {
		t.Fatal(o, err)
	}
	us, _ := s.ListUsers()
	for _, u := range us {
		if u.ID == a.ID && u.IsOwner {
			t.Fatal("a sigue dueño")
		}
	}
}

func TestDuplicateTriggerFails(t *testing.T) {
	s := open(t)
	mk := func() *store.Command {
		return &store.Command{Name: "x", Trigger: "!hola", Match: "exact", Scope: "both"}
	}
	if err := s.SaveCommand(mk()); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveCommand(mk()); err == nil {
		t.Fatal("esperaba error")
	}
}

func TestSystemCommandDefaults(t *testing.T) {
	s := open(t)
	e, err := s.GetSystemCommand("echo")
	if err != nil || !e.Enabled || e.AllowAll {
		t.Fatal(e, err)
	}
	if st, _ := s.GetSystemCommand("sticker"); !st.Enabled || !st.AllowAll {
		t.Fatal(st)
	}
	if err := s.SaveSystemCommand(store.SystemCommand{ID: "echo", Enabled: false, AllowAll: true, AllowUserIDs: []int64{3}}); err != nil {
		t.Fatal(err)
	}
	e, _ = s.GetSystemCommand("echo")
	if e.ID != "echo" || e.Enabled || !e.AllowAll || !reflect.DeepEqual(e.AllowUserIDs, []int64{3}) {
		t.Fatal(e)
	}
}

func TestScheduleSpecRoundTrip(t *testing.T) {
	s := open(t)
	sc := &store.Schedule{Name: "S", Enabled: true, TargetJID: "1@s.whatsapp.net", TargetName: "Ana",
		Spec:  store.ScheduleSpec{Kind: "weekly", At: "09:00", Days: []int{1, 3, 5}},
		Steps: []store.Step{{Kind: "text", Config: json.RawMessage(`{"text":"x"}`)}}}
	if err := s.SaveSchedule(sc); err != nil || sc.ID == 0 {
		t.Fatal(err)
	}
	list, err := s.ListSchedules()
	if err != nil || len(list) != 1 {
		t.Fatal(list, err)
	}
	g := list[0]
	if !reflect.DeepEqual(g.Spec, sc.Spec) || g.TargetName != "Ana" || len(g.Steps) != 1 || g.NextRunAt != nil || !g.Enabled {
		t.Fatalf("%+v", g)
	}
	tm := time.Date(2026, 11, 9, 9, 0, 0, 0, time.UTC)
	if err := s.SetNextRun(sc.ID, &tm); err != nil {
		t.Fatal(err)
	}
	list, _ = s.ListSchedules()
	if list[0].NextRunAt == nil || !list[0].NextRunAt.Equal(tm) {
		t.Fatal(list[0].NextRunAt)
	}
	if err := s.SetNextRun(sc.ID, nil); err != nil {
		t.Fatal(err)
	}
	list, _ = s.ListSchedules()
	if list[0].NextRunAt != nil {
		t.Fatal("esperaba nil")
	}
	s.SetNextRun(sc.ID, &tm)
	if err := s.DisableSchedule(sc.ID); err != nil {
		t.Fatal(err)
	}
	list, _ = s.ListSchedules()
	if list[0].Enabled || list[0].NextRunAt != nil || len(list[0].Steps) != 1 || list[0].Name != "S" {
		t.Fatalf("%+v", list[0])
	}
	if err := s.DeleteSchedule(sc.ID); err != nil {
		t.Fatal(err)
	}
	var n int
	s.DB().QueryRow(`SELECT COUNT(*) FROM steps`).Scan(&n)
	if n != 0 {
		t.Fatal("pasos huérfanos")
	}
}
