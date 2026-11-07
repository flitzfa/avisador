// Package importer trae usuarios y comandos del data/config.json del bot Node anterior.
package importer

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"avisador/internal/actions"
	"avisador/internal/bot"
	"avisador/internal/store"
)

type Result struct {
	Users, Commands, Skipped int
	Notes                    []string
}

type legacy struct {
	Users []struct{ ID, Name, Phone string } `json:"users"`
	// commands: echo|sticker|help
	Commands map[string]struct {
		Enabled bool     `json:"enabled"`
		Allow   []string `json:"allow"`
	} `json:"commands"`
	Custom []struct {
		Trigger, Name, Response string
		Enabled                 bool
		Allow                   []string
	} `json:"customCommands"`
}

var errBad = errors.New("no es un config.json válido")

// allow traduce una lista de ids viejos a (todos, ids nuevos); los desconocidos se anotan.
func allow(old []string, ids map[string]int64, who string, r *Result) (bool, []int64) {
	if slices.Contains(old, "*") {
		return true, nil
	}
	var out []int64
	for _, o := range old {
		if id, ok := ids[o]; ok {
			out = append(out, id)
		} else {
			r.Notes = append(r.Notes, who+": permiso para un usuario no importado ("+o+")")
		}
	}
	return false, out
}

func Import(st *store.Store, configJSON []byte) (Result, error) {
	var r Result
	var cfg legacy
	if json.Unmarshal(configJSON, &cfg) != nil {
		return r, errBad
	}
	existing, err := st.ListUsers()
	if err != nil {
		return r, err
	}
	ids := map[string]int64{}
	for _, u := range cfg.Users {
		if strings.TrimSpace(u.Phone) == "" {
			r.Skipped++
			r.Notes = append(r.Notes, u.Name+": sin teléfono, agregalo a mano")
			continue
		}
		if i := slices.IndexFunc(existing, func(e store.User) bool { return store.PhonesMatch(e.Phone, normOrRaw(u.Phone)) }); i >= 0 {
			ids[u.ID] = existing[i].ID
			r.Skipped++
			r.Notes = append(r.Notes, u.Name+": ya existía")
			continue
		}
		nu := store.User{Name: strings.TrimSpace(u.Name), Phone: u.Phone}
		if nu.Name == "" {
			nu.Name = u.Phone
		}
		if err := st.SaveUser(&nu); err != nil {
			r.Skipped++
			r.Notes = append(r.Notes, u.Name+": "+err.Error())
			continue
		}
		existing = append(existing, nu)
		ids[u.ID] = nu.ID
		r.Users++
	}
	for _, d := range bot.SystemDefs {
		id := d.ID
		c, ok := cfg.Commands[id]
		if !ok {
			continue
		}
		sc, err := st.GetSystemCommand(id) // conserva nombre, disparadores y textos ya editados
		if err != nil {
			r.Notes = append(r.Notes, id+": "+err.Error())
			continue
		}
		sc.Enabled = c.Enabled
		sc.AllowAll, sc.AllowUserIDs = allow(c.Allow, ids, id, &r)
		if err := st.SaveSystemCommand(sc); err != nil {
			r.Notes = append(r.Notes, id+": "+err.Error())
		}
	}
	cmds, err := st.ListCommands()
	if err != nil {
		return r, err
	}
	systems, err := bot.LoadSystems(st)
	if err != nil {
		return r, err
	}
	for _, c := range cfg.Custom {
		trig := strings.TrimSpace(c.Trigger)
		if err := bot.ValidateTrigger(trig, systems, cmds, 0); err != nil {
			r.Skipped++
			r.Notes = append(r.Notes, trig+": "+err.Error())
			continue
		}
		cfgJSON, _ := json.Marshal(actions.TextConfig{Options: []string{c.Response}})
		nc := store.Command{Name: strings.TrimSpace(c.Name), Trigger: trig, Match: "exact", Scope: "both", Enabled: c.Enabled,
			Steps: []store.Step{{Kind: "text", Config: cfgJSON}}}
		if nc.Name == "" {
			nc.Name = trig
		}
		nc.AllowAll, nc.AllowUserIDs = allow(c.Allow, ids, trig, &r)
		if err := st.SaveCommand(&nc); err != nil {
			r.Skipped++
			r.Notes = append(r.Notes, trig+": "+err.Error())
			continue
		}
		cmds = append(cmds, nc)
		r.Commands++
	}
	return r, nil
}

func normOrRaw(p string) string {
	if n, err := store.NormalizePhone(p); err == nil {
		return n
	}
	return p
}
