package bot

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"avisador/internal/store"
)

func Normalize(s string) string {
	return strings.ToLower(strings.TrimSpace(norm.NFC.String(s)))
}

// cutPrefix busca el prefijo de text cuya normalización es nt y devuelve el resto sin normalizar.
func cutPrefix(text, nt string) (string, bool) {
	text = strings.TrimSpace(text)
	for i := 0; i <= len(text); {
		if Normalize(text[:i]) == nt {
			return text[i:], true
		}
		if i == len(text) {
			break
		}
		_, w := utf8.DecodeRuneInString(text[i:])
		i += w
	}
	return "", false
}

func MatchTrigger(text string, c store.Command) (string, bool) {
	nt, nx := Normalize(c.Trigger), Normalize(text)
	if nt == "" {
		return "", false
	}
	switch c.Match {
	case "exact":
		if nx == nt {
			return "", true
		}
		if !strings.HasPrefix(nx, nt) {
			return "", false
		}
		rest, ok := cutPrefix(text, nt)
		if !ok || rest == "" || !unicode.IsSpace([]rune(rest)[0]) {
			return "", false
		}
		return strings.TrimSpace(rest), true
	case "prefix":
		if !strings.HasPrefix(nx, nt) {
			return "", false
		}
		rest, ok := cutPrefix(text, nt)
		return strings.TrimSpace(rest), ok
	case "contains":
		return text, strings.Contains(nx, nt)
	}
	return "", false
}

// ValidateTrigger revisa un disparador de Mis comandos contra los alias efectivos de los integrados y los demás comandos.
func ValidateTrigger(trigger string, systems []EffectiveSystem, existing []store.Command, selfID int64) error {
	nt := Normalize(trigger)
	if nt == "" {
		return errors.New("el disparador no puede estar vacío")
	}
	for _, sc := range systems {
		for _, a := range sc.Aliases {
			if Normalize(a) == nt {
				return fmt.Errorf(`ese disparador lo usa el comando integrado "%s"`, sc.Name)
			}
		}
	}
	for _, c := range existing {
		if c.ID != selfID && Normalize(c.Trigger) == nt {
			return errors.New("ya existe un comando con ese disparador")
		}
	}
	return nil
}
