package store_test

import (
	"path/filepath"
	"testing"

	"avisador/internal/store"
)

func TestOpen_MigratesTwiceAndSettings(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a.db")
	s, err := store.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetSetting("power", "on"); err != nil {
		t.Fatal(err)
	}
	s.Close()
	s, err = store.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	v, ok, _ := s.GetSetting("power")
	if !ok || v != "on" {
		t.Fatal(v)
	}
	_, ok, _ = s.GetSetting("nada")
	if ok {
		t.Fatal("clave inexistente")
	}
}
