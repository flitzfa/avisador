package main

import (
	"errors"
	"strings"

	"avisador/internal/store"
)

var (
	errDupPhone   = errors.New("ya existe un usuario con ese número")
	errDupTrigger = errors.New("ya existe un comando con ese disparador")
)

// friendlyErr traduce la violación UNIQUE del driver (en inglés) al mensaje de la UI.
func friendlyErr(err error) error {
	switch {
	case err == nil:
		return nil
	case strings.Contains(err.Error(), "UNIQUE constraint failed: commands.trigger"):
		return errDupTrigger
	case strings.Contains(err.Error(), "UNIQUE constraint failed"):
		return errDupPhone
	}
	return err
}

// saveUser valida nombre y número, rechaza números que coinciden con otro usuario
// y conserva el rol de dueño de un usuario existente.
func saveUser(st *store.Store, u store.User) (store.User, error) {
	u.Name = strings.TrimSpace(u.Name)
	if u.Name == "" {
		return u, errors.New("escribí un nombre")
	}
	p, err := store.NormalizePhone(u.Phone)
	if err != nil {
		return u, err
	}
	users, err := st.ListUsers()
	if err != nil {
		return u, err
	}
	for _, o := range users {
		if o.ID == u.ID {
			u.IsOwner = u.IsOwner || o.IsOwner
		} else if store.PhonesMatch(o.Phone, p) {
			return u, errDupPhone
		}
	}
	u.Phone = p
	if err := st.SaveUser(&u); err != nil {
		return u, friendlyErr(err)
	}
	return u, nil
}

func deleteUser(st *store.Store, id int64) error {
	if o, err := st.Owner(); err != nil {
		return err
	} else if o != nil && o.ID == id {
		return errors.New("no se puede borrar al dueño")
	}
	return st.DeleteUser(id)
}
