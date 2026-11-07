package main

import (
	"path/filepath"
	"testing"
	"time"

	"avisador/internal/store"
)

func newStore(t *testing.T) *store.Store {
	st, err := store.Open(filepath.Join(t.TempDir(), "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func TestSaveUserRejectsDuplicatePhone(t *testing.T) {
	st := newStore(t)
	a, err := saveUser(st, store.User{Name: "Ana", Phone: "+54 9 11 1234 5678", IsOwner: true})
	if err != nil {
		t.Fatal(err)
	}
	// mismo número sin el 9 móvil → PhonesMatch
	if _, err := saveUser(st, store.User{Name: "Beto", Phone: "+54 11 1234 5678"}); err == nil || err.Error() != "ya existe un usuario con ese número" {
		t.Fatalf("got %v", err)
	}
	// editar al mismo usuario con su propio número está bien
	a.Name = "Ana María"
	if _, err := saveUser(st, a); err != nil {
		t.Fatal(err)
	}
	b, err := saveUser(st, store.User{Name: "Beto", Phone: "+54 9 11 9999 0000"})
	if err != nil {
		t.Fatal(err)
	}
	b.Phone = a.Phone
	if _, err := saveUser(st, b); err == nil || err.Error() != "ya existe un usuario con ese número" {
		t.Fatalf("edición duplicada: got %v", err)
	}
	if _, err := saveUser(st, store.User{Name: "  ", Phone: "+54 9 11 5555 0000"}); err == nil {
		t.Fatal("nombre vacío aceptado")
	}
}

func TestSaveUserKeepsOwnerFlag(t *testing.T) {
	st := newStore(t)
	a, _ := saveUser(st, store.User{Name: "Ana", Phone: "+5491112345678", IsOwner: true})
	a.IsOwner = false
	if _, err := saveUser(st, a); err != nil {
		t.Fatal(err)
	}
	if o, _ := st.Owner(); o == nil || o.ID != a.ID {
		t.Fatal("editar al dueño le sacó el rol")
	}
}

func TestDeleteUserRefusesOwner(t *testing.T) {
	st := newStore(t)
	a, _ := saveUser(st, store.User{Name: "Ana", Phone: "+5491112345678", IsOwner: true})
	b, _ := saveUser(st, store.User{Name: "Beto", Phone: "+5491199990000"})
	if err := deleteUser(st, a.ID); err == nil {
		t.Fatal("borró al dueño")
	}
	if err := deleteUser(st, b.ID); err != nil {
		t.Fatal(err)
	}
	if us, _ := st.ListUsers(); len(us) != 1 {
		t.Fatalf("quedaron %d", len(us))
	}
}

func TestFriendlyUniqueError(t *testing.T) {
	st := newStore(t)
	// insertar directo para forzar la colisión en la base sin pasar por PhonesMatch
	if _, err := st.DB().Exec(`INSERT INTO users(name,phone,is_owner,created_at) VALUES('x','5491112345678',0,'')`); err != nil {
		t.Fatal(err)
	}
	err := friendlyErr(st.SaveUser(&store.User{Name: "y", Phone: "5491112345678"}))
	if err == nil || err.Error() != "ya existe un usuario con ese número" {
		t.Fatalf("got %v", err)
	}
}

func TestBoundMethodsWaitForStartup(t *testing.T) {
	a := NewApp()
	got := make(chan StateDTO)
	go func() { got <- a.GetState() }()
	select {
	case <-got:
		t.Fatal("GetState respondió antes de que terminara startup")
	case <-time.After(50 * time.Millisecond):
	}
	a.mu.Lock()
	a.state.FatalError = "x"
	a.mu.Unlock()
	close(a.ready)
	if s := <-got; s.FatalError != "x" || s.WA != "starting" {
		t.Fatalf("got %+v", s)
	}
}
