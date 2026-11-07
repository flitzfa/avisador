package wa_test

import (
	"go.mau.fi/whatsmeow"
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

func TestQRTimeoutRestarts(t *testing.T) {
	run := func(items ...whatsmeow.QRChannelItem) (bool, []string) {
		ch := make(chan whatsmeow.QRChannelItem, len(items))
		for _, i := range items {
			ch <- i
		}
		close(ch)
		var codes []string
		r := wa.RunQR(ch, func(c string) { codes = append(codes, c) })
		return r, codes
	}
	code := whatsmeow.QRChannelItem{Event: "code", Code: "x"}
	if r, c := run(code, whatsmeow.QRChannelTimeout); !r || len(c) != 1 {
		t.Fatal("timeout debe reiniciar", r, c)
	}
	if r, _ := run(code); !r {
		t.Fatal("canal cerrado sin success debe reiniciar")
	}
	if r, _ := run(code, whatsmeow.QRChannelSuccess); r {
		t.Fatal("success no reinicia")
	}
}
