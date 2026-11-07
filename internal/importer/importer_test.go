package importer_test

import (
	_ "embed"
	"encoding/json"
	"path/filepath"
	"slices"
	"testing"

	"avisador/internal/importer"
	"avisador/internal/store"
)

//go:embed testdata/config.json
var data []byte

func open(t *testing.T) *store.Store {
	st, err := store.Open(filepath.Join(t.TempDir(), "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func TestImport(t *testing.T) {
	st := open(t)
	r, err := importer.Import(st, data)
	if err != nil || r.Users != 2 || r.Commands != 1 || r.Skipped != 1 {
		t.Fatalf("%+v %v", r, err)
	}
	us, _ := st.ListUsers()
	var u1, u2 int64
	for _, u := range us {
		switch u.Name {
		case "Ana Prueba":
			u1 = u.ID
		case "Beto Prueba":
			u2 = u.ID
		}
	}
	e, _ := st.GetSystemCommand("echo")
	if e.AllowAll || !slices.Equal(e.AllowUserIDs, []int64{u2}) {
		t.Fatalf("echo %+v", e)
	}
	if s, _ := st.GetSystemCommand("sticker"); !s.AllowAll {
		t.Fatal("sticker")
	}
	if h, _ := st.GetSystemCommand("help"); h.Enabled {
		t.Fatal("help")
	}
	cs, _ := st.ListCommands()
	if len(cs) != 1 || cs[0].Trigger != "!hola" || cs[0].Enabled || cs[0].Name != "!hola" ||
		cs[0].AllowAll || !slices.Equal(cs[0].AllowUserIDs, []int64{u1}) || len(cs[0].Steps) != 1 {
		t.Fatalf("%+v", cs)
	}
	var tc struct{ Options []string }
	json.Unmarshal(cs[0].Steps[0].Config, &tc)
	if !slices.Equal(tc.Options, []string{"awoo"}) {
		t.Fatal(tc)
	}
	if len(r.Notes) < 2 { // sin teléfono + usuario desconocido
		t.Fatalf("notes %v", r.Notes)
	}
}

func TestImportTwiceNoDuplicates(t *testing.T) {
	st := open(t)
	st.SaveUser(&store.User{Name: "Dueño", Phone: "+54 9 11 9999 9999", IsOwner: true})
	importer.Import(st, data)
	r, err := importer.Import(st, data)
	if err != nil || r.Users != 0 || r.Commands != 0 {
		t.Fatalf("%+v %v", r, err)
	}
	if us, _ := st.ListUsers(); len(us) != 3 {
		t.Fatalf("users %d", len(us))
	}
}

func TestImportBadJSON(t *testing.T) {
	_, err := importer.Import(open(t), []byte("{"))
	if err == nil || err.Error() != "no es un config.json válido" {
		t.Fatal(err)
	}
}
