package store_test

import (
	"testing"

	"avisador/internal/store"
)

func TestNormalizePhone(t *testing.T) {
	got, err := store.NormalizePhone("+54 9 11 1234-5678")
	if err != nil || got != "5491112345678" {
		t.Fatal(got, err)
	}
	if _, err := store.NormalizePhone("123"); err == nil {
		t.Fatal("corto")
	}
	if _, err := store.NormalizePhone("1234567890123456"); err == nil {
		t.Fatal("largo")
	}
}

func TestPhonesMatch(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"5491112345678", "5491112345678", true},
		{"541112345678", "5491112345678", true},
		{"5215512345678", "525512345678", true},
		{"5491112345678", "5491112345679", false},
		{"14155550100", "14155550100", true},
	}
	for _, c := range cases {
		if store.PhonesMatch(c.a, c.b) != c.want {
			t.Errorf("%v", c)
		}
	}
}
