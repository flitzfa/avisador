// Package schedule calcula y ejecuta los mensajes programados.
package schedule

import (
	"errors"
	"slices"
	"time"

	"avisador/internal/store"
)

// parseAt devuelve hora y minuto de "HH:MM" (estricto: dos dígitos).
func parseAt(at string) (h, m int, err error) {
	t, err := time.Parse("15:04", at)
	if err != nil || len(at) != 5 {
		return 0, 0, errors.New("la hora debe tener el formato HH:MM")
	}
	return t.Hour(), t.Minute(), nil
}

func Validate(s store.ScheduleSpec) error {
	switch s.Kind {
	case "every":
		if s.EveryMinutes < 1 {
			return errors.New("los minutos tienen que ser 1 o más")
		}
		return nil
	case "once", "daily", "weekly":
	default:
		return errors.New("tipo de horario desconocido")
	}
	if _, _, err := parseAt(s.At); err != nil {
		return err
	}
	switch s.Kind {
	case "once":
		if _, err := time.ParseInLocation("2006-01-02", s.Date, time.Local); err != nil {
			return errors.New("la fecha no es válida")
		}
	case "weekly":
		if len(s.Days) == 0 {
			return errors.New("elegí al menos un día")
		}
		for _, d := range s.Days {
			if d < 0 || d > 6 {
				return errors.New("día de la semana inválido")
			}
		}
	}
	return nil
}

// NextRun devuelve el primer disparo estrictamente posterior a after, en hora local.
// Un "once" en el pasado, o un spec inválido, devuelve false.
func NextRun(s store.ScheduleSpec, after time.Time) (time.Time, bool) {
	if Validate(s) != nil {
		return time.Time{}, false
	}
	after = after.In(time.Local)
	if s.Kind == "every" {
		return after.Add(time.Duration(s.EveryMinutes) * time.Minute).Truncate(time.Minute), true
	}
	h, m, _ := parseAt(s.At)
	if s.Kind == "once" {
		d, _ := time.ParseInLocation("2006-01-02", s.Date, time.Local)
		t := time.Date(d.Year(), d.Month(), d.Day(), h, m, 0, 0, time.Local)
		return t, t.After(after)
	}
	for i := 0; i <= 7; i++ {
		t := time.Date(after.Year(), after.Month(), after.Day()+i, h, m, 0, 0, time.Local)
		if t.After(after) && (s.Kind == "daily" || slices.Contains(s.Days, int(t.Weekday()))) {
			return t, true
		}
	}
	return time.Time{}, false
}
