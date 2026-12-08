package wa

import (
	"reflect"
	"testing"
)

func TestContactLabel(t *testing.T) {
	cases := []struct {
		name, user string
		phone      bool
		want       string
		ok         bool
	}{
		{"Juan", "5491100000000", true, "Juan", true},
		{".", "5491100000000", true, ". (+5491100000000)", true},
		{"🔥", "5491100000000", true, "🔥 (+5491100000000)", true},
		{"", "5491100000000", true, "+5491100000000", true},
		{"Ana", "123456789", false, "Ana", true}, // LID con nombre
		{".", "123456789", false, "", false},     // LID sin nombre útil
		{"", "123456789", false, "", false},
	}
	for _, c := range cases {
		got, ok := contactLabel(c.name, c.user, c.phone)
		if got != c.want || ok != c.ok {
			t.Errorf("contactLabel(%q,%q,%v) = %q,%v; quería %q,%v", c.name, c.user, c.phone, got, ok, c.want, c.ok)
		}
	}
}

func TestSortChats(t *testing.T) {
	cs := []Chat{
		{Name: ". (+1)"},
		{Name: "zeta"},
		{Name: "Familia", IsGroup: true},
		{Name: ".", IsGroup: true},
		{Name: "ana"},
		{Name: "Alumnos", IsGroup: true},
	}
	sortChats(cs)
	var got []string
	for _, c := range cs {
		got = append(got, c.Name)
	}
	want := []string{"Alumnos", "Familia", ".", "ana", "zeta", ". (+1)"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("orden %q; quería %q", got, want)
	}
}
