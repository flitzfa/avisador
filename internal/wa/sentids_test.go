package wa_test

import (
	"path/filepath"

	"avisador/internal/store"
	"testing"

	"avisador/internal/wa"
)

func TestSentIDsEvictsOldest(t *testing.T) {
	s := wa.NewSentIDs(2)
	s.Add("a")
	s.Add("b")
	s.Add("c")
	if s.Has("a") || !s.Has("b") || !s.Has("c") {
		t.Fatal()
	}
}

var _ wa.Client = (*wa.Service)(nil)
var _ wa.Client = (*wa.Fake)(nil)

// Humo offline: el almacén de whatsmeow migra sobre la BD modernc y NewService no conecta.
func TestNewServiceDoesNotConnect(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	s, err := wa.NewService(st.DB(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if state, phone := s.State(); state != wa.StateStarting || phone != "" {
		t.Fatal(state, phone)
	}
}
