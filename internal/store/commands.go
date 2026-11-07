package store

import (
	"database/sql"
	"encoding/json"
	"time"
)

type Step struct {
	ID     int64
	Kind   string // "text"|"file"|"http"
	Config json.RawMessage
}

type Command struct {
	ID           int64
	Name         string
	Trigger      string
	Match        string // "exact"|"prefix"|"contains"
	Enabled      bool
	Scope        string // "private"|"groups"|"both"
	AllowAll     bool
	AllowUserIDs []int64
	Steps        []Step
}

func saveSteps(tx *sql.Tx, kind string, id int64, steps []Step) error {
	if _, err := tx.Exec(`DELETE FROM steps WHERE owner_kind=? AND owner_id=?`, kind, id); err != nil {
		return err
	}
	for i := range steps {
		r, err := tx.Exec(`INSERT INTO steps(owner_kind,owner_id,position,kind,config) VALUES(?,?,?,?,?)`, kind, id, i, steps[i].Kind, string(steps[i].Config))
		if err != nil {
			return err
		}
		if steps[i].ID, err = r.LastInsertId(); err != nil {
			return err
		}
	}
	return nil
}

// loadSteps devuelve los pasos de todos los dueños de un tipo, indexados por owner_id.
func (s *Store) loadSteps(kind string) (map[int64][]Step, error) {
	rows, err := s.db.Query(`SELECT id,owner_id,kind,config FROM steps WHERE owner_kind=? ORDER BY owner_id,position`, kind)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	m := map[int64][]Step{}
	for rows.Next() {
		var st Step
		var owner int64
		var cfg string
		if err := rows.Scan(&st.ID, &owner, &st.Kind, &cfg); err != nil {
			return nil, err
		}
		st.Config = json.RawMessage(cfg)
		m[owner] = append(m[owner], st)
	}
	return m, rows.Err()
}

func (s *Store) ListCommands() ([]Command, error) {
	steps, err := s.loadSteps("command")
	if err != nil {
		return nil, err
	}
	allow := map[int64][]int64{}
	ar, err := s.db.Query(`SELECT command_id,user_id FROM command_allow ORDER BY user_id`)
	if err != nil {
		return nil, err
	}
	for ar.Next() {
		var c, u int64
		if err := ar.Scan(&c, &u); err != nil {
			ar.Close()
			return nil, err
		}
		allow[c] = append(allow[c], u)
	}
	ar.Close()
	rows, err := s.db.Query(`SELECT id,name,trigger,match,enabled,scope,allow_all FROM commands ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Command
	for rows.Next() {
		var c Command
		if err := rows.Scan(&c.ID, &c.Name, &c.Trigger, &c.Match, &c.Enabled, &c.Scope, &c.AllowAll); err != nil {
			return nil, err
		}
		c.AllowUserIDs, c.Steps = allow[c.ID], steps[c.ID]
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) SaveCommand(c *Command) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if c.ID == 0 {
		r, err := tx.Exec(`INSERT INTO commands(name,trigger,match,enabled,scope,allow_all,created_at) VALUES(?,?,?,?,?,?,?)`,
			c.Name, c.Trigger, c.Match, c.Enabled, c.Scope, c.AllowAll, time.Now().UTC().Format(time.RFC3339))
		if err != nil {
			return err
		}
		if c.ID, err = r.LastInsertId(); err != nil {
			return err
		}
	} else if _, err := tx.Exec(`UPDATE commands SET name=?,trigger=?,match=?,enabled=?,scope=?,allow_all=? WHERE id=?`,
		c.Name, c.Trigger, c.Match, c.Enabled, c.Scope, c.AllowAll, c.ID); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM command_allow WHERE command_id=?`, c.ID); err != nil {
		return err
	}
	for _, u := range c.AllowUserIDs {
		if _, err := tx.Exec(`INSERT INTO command_allow(command_id,user_id) VALUES(?,?)`, c.ID, u); err != nil {
			return err
		}
	}
	if err := saveSteps(tx, "command", c.ID, c.Steps); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) DeleteCommand(id int64) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM steps WHERE owner_kind='command' AND owner_id=?`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM commands WHERE id=?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

// SystemCommand guarda un comando integrado. Los campos de texto vacíos/ausentes usan el
// valor por defecto (ver bot.SystemDefs), así un JSON viejo sin ellos sigue valiendo.
type SystemCommand struct {
	ID           string
	Enabled      bool
	AllowAll     bool
	AllowUserIDs []int64
	Name         string            `json:",omitempty"`
	Description  string            `json:",omitempty"`
	Aliases      []string          `json:",omitempty"`
	Scope        string            `json:",omitempty"` // "" = "both"
	Texts        map[string]string `json:",omitempty"`
}

func (s *Store) GetSystemCommand(id string) (SystemCommand, error) {
	v, ok, err := s.GetSetting("syscmd." + id)
	if err != nil {
		return SystemCommand{}, err
	}
	c := SystemCommand{ID: id, Enabled: true, AllowAll: id != "echo"}
	if ok {
		if err := json.Unmarshal([]byte(v), &c); err != nil {
			return SystemCommand{}, err
		}
		c.ID = id
	}
	return c, nil
}

func (s *Store) SaveSystemCommand(c SystemCommand) error {
	b, err := json.Marshal(c)
	if err != nil {
		return err
	}
	return s.SetSetting("syscmd."+c.ID, string(b))
}
