package store

import (
	"errors"
	"strings"
)

func NormalizePhone(s string) (string, error) {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	if n := b.Len(); n < 8 || n > 15 {
		return "", errors.New("número inválido: usá código de país, ej. +54 9 11 1234 5678")
	}
	return b.String(), nil
}

// canon quita el dígito móvil de AR (549→54) y MX (521→52) para comparar.
func canon(p string) string {
	switch {
	case strings.HasPrefix(p, "549"):
		return "54" + p[3:]
	case strings.HasPrefix(p, "521"):
		return "52" + p[3:]
	}
	return p
}

func PhonesMatch(a, b string) bool { return a == b || canon(a) == canon(b) }
