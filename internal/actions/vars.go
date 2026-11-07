package actions

import (
	"regexp"
	"time"
)

// Vars: nombre, texto, fecha (02/01/2006), hora (15:04), resultado.
type Vars map[string]string

var varRe = regexp.MustCompile(`\{([^{}]+)\}`)

func expandWith(tpl string, v Vars, esc func(string) string) string {
	return varRe.ReplaceAllStringFunc(tpl, func(m string) string {
		if val, ok := v[m[1:len(m)-1]]; ok {
			return esc(val)
		}
		return m
	})
}

// Expand reemplaza {clave}; las claves desconocidas quedan tal cual.
func Expand(tpl string, v Vars) string {
	return expandWith(tpl, v, func(s string) string { return s })
}

func BaseVars(name, text string, now time.Time) Vars {
	return Vars{"nombre": name, "texto": text, "fecha": now.Format("02/01/2006"), "hora": now.Format("15:04")}
}
