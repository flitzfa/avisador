package bot

import (
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"avisador/internal/store"
)

var SystemAliases = map[string][]string{
	"echo":    {"!mensaje", "!decir"},
	"sticker": {"!sticker", "!stk"},
	"help":    {"!ayuda", "!help"},
}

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

func ValidateTrigger(trigger string, existing []store.Command, selfID int64) error {
	nt := Normalize(trigger)
	if nt == "" {
		return errors.New("el disparador no puede estar vacío")
	}
	for _, as := range SystemAliases {
		for _, a := range as {
			if Normalize(a) == nt {
				return errors.New("ese disparador lo usa un comando del sistema")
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
