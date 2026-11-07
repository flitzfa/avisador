package wa_test

import (
	"errors"
	"testing"

	"avisador/internal/wa"
	"go.mau.fi/whatsmeow/types"
)

func TestResolvePhone(t *testing.T) {
	pn := types.NewJID("5491112345678", types.DefaultUserServer)
	lid := types.NewJID("123456789", types.HiddenUserServer)
	noLookup := func(types.JID) (types.JID, error) { return types.EmptyJID, errors.New("x") }
	if got := wa.ResolvePhone(pn, types.EmptyJID, noLookup); got != "5491112345678" {
		t.Fatal(got)
	}
	if got := wa.ResolvePhone(lid, pn, noLookup); got != "5491112345678" {
		t.Fatal(got)
	}
	found := func(types.JID) (types.JID, error) { return pn, nil }
	if got := wa.ResolvePhone(lid, types.EmptyJID, found); got != "5491112345678" {
		t.Fatal(got)
	}
	if got := wa.ResolvePhone(lid, types.EmptyJID, noLookup); got != "" {
		t.Fatal(got)
	}
	dev := types.JID{User: "5491112345678", Server: types.DefaultUserServer, Device: 3}
	if got := wa.ResolvePhone(dev, types.EmptyJID, noLookup); got != "5491112345678" {
		t.Fatal(got)
	}
}
