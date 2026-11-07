package store

import (
	"database/sql"
	"encoding/json"
	"time"
)

type ScheduleSpec struct {
	Kind         string // "once"|"daily"|"weekly"|"every"
	At           string // "HH:MM"
	Date         string // "YYYY-MM-DD" (once)
	Days         []int  // 0=domingo … 6=sábado (weekly)
	EveryMinutes int    // every
}

type Schedule struct {
	ID         int64
	Name       string
	Enabled    bool
	Spec       ScheduleSpec
	TargetJID  string
	TargetName string
	Steps      []Step
	NextRunAt  *time.Time
}

func (s *Store) ListSchedules() ([]Schedule, error) {
	steps, err := s.loadSteps("schedule")
	if err != nil {
		return nil, err
	}
	rows, err := s.db.Query(`SELECT id,name,enabled,spec,target_jid,target_name,next_run_at FROM schedules ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Schedule
	for rows.Next() {
		var sc Schedule
		var spec string
		var next sql.NullString
		if err := rows.Scan(&sc.ID, &sc.Name, &sc.Enabled, &spec, &sc.TargetJID, &sc.TargetName, &next); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(spec), &sc.Spec); err != nil {
			return nil, err
		}
		if next.Valid {
			t, err := time.Parse(time.RFC3339, next.String)
			if err != nil {
				return nil, err
			}
			sc.NextRunAt = &t
		}
		sc.Steps = steps[sc.ID]
		out = append(out, sc)
	}
	return out, rows.Err()
}

func nextText(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.UTC().Format(time.RFC3339)
}

func (s *Store) SaveSchedule(sc *Schedule) error {
	spec, err := json.Marshal(sc.Spec)
	if err != nil {
		return err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if sc.ID == 0 {
		r, err := tx.Exec(`INSERT INTO schedules(name,enabled,spec,target_jid,target_name,next_run_at,created_at) VALUES(?,?,?,?,?,?,?)`,
			sc.Name, sc.Enabled, string(spec), sc.TargetJID, sc.TargetName, nextText(sc.NextRunAt), time.Now().UTC().Format(time.RFC3339))
		if err != nil {
			return err
		}
		if sc.ID, err = r.LastInsertId(); err != nil {
			return err
		}
	} else if _, err := tx.Exec(`UPDATE schedules SET name=?,enabled=?,spec=?,target_jid=?,target_name=?,next_run_at=? WHERE id=?`,
		sc.Name, sc.Enabled, string(spec), sc.TargetJID, sc.TargetName, nextText(sc.NextRunAt), sc.ID); err != nil {
		return err
	}
	if err := saveSteps(tx, "schedule", sc.ID, sc.Steps); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) DeleteSchedule(id int64) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM steps WHERE owner_kind='schedule' AND owner_id=?`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM schedules WHERE id=?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) SetNextRun(id int64, t *time.Time) error {
	_, err := s.db.Exec(`UPDATE schedules SET next_run_at=? WHERE id=?`, nextText(t), id)
	return err
}

// DisableSchedule apaga un programado ("una vez" ya ejecutado) sin reescribir sus pasos.
func (s *Store) DisableSchedule(id int64) error {
	_, err := s.db.Exec(`UPDATE schedules SET enabled=0, next_run_at=NULL WHERE id=?`, id)
	return err
}
