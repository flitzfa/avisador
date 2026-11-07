package main

import (
	"errors"
	"strings"
	"time"

	"avisador/internal/schedule"
	"avisador/internal/store"
)

// saveSchedule valida y calcula el próximo envío. Un programado deshabilitado se guarda sin próximo envío.
func saveSchedule(st *store.Store, s store.Schedule, now time.Time) (store.Schedule, error) {
	s.Name, s.TargetJID = strings.TrimSpace(s.Name), strings.TrimSpace(s.TargetJID)
	if s.Name == "" {
		return s, errors.New("escribí un nombre")
	}
	if s.TargetJID == "" {
		return s, errors.New("elegí a quién enviarlo")
	}
	if len(s.Steps) == 0 {
		return s, errors.New("agregá al menos un paso")
	}
	if err := schedule.Validate(s.Spec); err != nil {
		return s, err
	}
	s.NextRunAt = nil
	if next, ok := schedule.NextRun(s.Spec, now); ok {
		if s.Enabled {
			s.NextRunAt = &next
		}
	} else if s.Enabled {
		return s, errors.New("esa fecha y hora ya pasaron")
	}
	if err := st.SaveSchedule(&s); err != nil {
		return s, friendlyErr(err)
	}
	return s, nil
}
