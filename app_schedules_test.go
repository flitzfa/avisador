package main

import (
	"testing"
	"time"

	"avisador/internal/store"
)

func TestSaveSchedule(t *testing.T) {
	st := newStore(t)
	now := time.Date(2026, 11, 7, 10, 0, 0, 0, time.Local)
	base := store.Schedule{Name: " Buen día ", Enabled: true, TargetJID: "g@g.us", TargetName: "G",
		Spec: store.ScheduleSpec{Kind: "daily", At: "09:00"}, Steps: []store.Step{textStep("hola")}}

	s, err := saveSchedule(st, base, now)
	if err != nil || s.ID == 0 || s.Name != "Buen día" || s.NextRunAt == nil || !s.NextRunAt.Equal(time.Date(2026, 11, 8, 9, 0, 0, 0, time.Local)) {
		t.Fatalf("%+v %v", s, err)
	}

	off := base
	off.Enabled = false
	if s, err := saveSchedule(st, off, now); err != nil || s.NextRunAt != nil {
		t.Fatalf("deshabilitado: %+v %v", s, err)
	}

	cases := map[string]func(*store.Schedule){
		"esa fecha y hora ya pasaron": func(s *store.Schedule) { s.Spec = store.ScheduleSpec{Kind: "once", Date: "2026-11-06", At: "09:00"} },
		"elegí a quién enviarlo":      func(s *store.Schedule) { s.TargetJID = "" },
		"escribí un nombre":           func(s *store.Schedule) { s.Name = " " },
		"agregá al menos un paso":     func(s *store.Schedule) { s.Steps = nil },
		"elegí al menos un día":       func(s *store.Schedule) { s.Spec = store.ScheduleSpec{Kind: "weekly", At: "09:00"} },
	}
	for want, mut := range cases {
		c := base
		mut(&c)
		if _, err := saveSchedule(st, c, now); err == nil || err.Error() != want {
			t.Errorf("%s: got %v", want, err)
		}
	}
}
