package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"avisador/internal/actions"
	"avisador/internal/bot"
	"avisador/internal/store"
)

const maxFileBytes = 64 << 20

// saveCommand valida nombre, pasos y disparador (sistema / duplicado) antes de guardar.
func saveCommand(st *store.Store, c store.Command) (store.Command, error) {
	c.Name, c.Trigger = strings.TrimSpace(c.Name), strings.TrimSpace(c.Trigger)
	existing, err := st.ListCommands()
	if err != nil {
		return c, err
	}
	systems, err := bot.LoadSystems(st)
	if err != nil {
		return c, err
	}
	if err := bot.ValidateTrigger(c.Trigger, systems, existing, c.ID); err != nil {
		return c, err
	}
	if c.Name == "" {
		return c, errors.New("escribí un nombre")
	}
	if len(c.Steps) == 0 {
		return c, errors.New("agregá al menos un paso")
	}
	if !slices.Contains([]string{"exact", "prefix", "contains"}, c.Match) {
		c.Match = "exact"
	}
	if !slices.Contains([]string{"private", "groups", "both"}, c.Scope) {
		c.Scope = "both"
	}
	if err := st.SaveCommand(&c); err != nil {
		return c, friendlyErr(err)
	}
	return c, nil
}

type SystemTextDTO struct{ Key, Label, Default, Value string }

// SystemCommandDTO es lo que ve la UI de un integrado: los valores efectivos más los defaults.
type SystemCommandDTO struct {
	ID                              string
	Enabled, AllowAll               bool
	AllowUserIDs                    []int64
	Name, Description               string
	Aliases                         []string
	Scope                           string
	Texts                           []SystemTextDTO
	DefaultName, DefaultDescription string
	DefaultAliases                  []string
}

func listSystemCommands(st *store.Store) ([]SystemCommandDTO, error) {
	systems, err := bot.LoadSystems(st)
	if err != nil {
		return nil, err
	}
	out := make([]SystemCommandDTO, 0, len(systems))
	for i, e := range systems {
		d := bot.SystemDefs[i]
		dto := SystemCommandDTO{ID: e.ID, Enabled: e.Enabled, AllowAll: e.AllowAll, AllowUserIDs: e.AllowUserIDs,
			Name: e.Name, Description: e.Description, Aliases: e.Aliases, Scope: e.Scope,
			DefaultName: d.Name, DefaultDescription: d.Description, DefaultAliases: d.Aliases}
		for _, t := range d.Texts {
			dto.Texts = append(dto.Texts, SystemTextDTO{t.Key, t.Label, t.Default, e.Texts[t.Key]})
		}
		out = append(out, dto)
	}
	return out, nil
}

// saveSystemCommand guarda lo que manda la UI: exige al menos un disparador.
func saveSystemCommand(st *store.Store, c store.SystemCommand) error {
	if _, ok := bot.SystemDefFor(c.ID); !ok {
		return fmt.Errorf("comando integrado desconocido: %s", c.ID)
	}
	var aliases []string
	for _, a := range c.Aliases {
		if a = strings.TrimSpace(a); a != "" {
			aliases = append(aliases, a)
		}
	}
	if len(aliases) == 0 {
		return errors.New("agregá al menos un disparador")
	}
	c.Aliases = aliases
	return storeSystemCommand(st, c)
}

// resetSystemCommand vuelve todo al default salvo Enabled y permisos.
func resetSystemCommand(st *store.Store, id string) error {
	if _, ok := bot.SystemDefFor(id); !ok {
		return fmt.Errorf("comando integrado desconocido: %s", id)
	}
	c, err := st.GetSystemCommand(id)
	if err != nil {
		return err
	}
	return storeSystemCommand(st, store.SystemCommand{ID: id, Enabled: c.Enabled, AllowAll: c.AllowAll, AllowUserIDs: c.AllowUserIDs})
}

// storeSystemCommand valida los valores efectivos y guarda vacío lo que coincide con el default,
// así "Restaurar" y "no tocado" quedan iguales.
func storeSystemCommand(st *store.Store, c store.SystemCommand) error {
	d, _ := bot.SystemDefFor(c.ID)
	c.Name, c.Description = strings.TrimSpace(c.Name), strings.TrimSpace(c.Description)
	if utf8.RuneCountInString(c.Name) > 60 {
		return errors.New("el nombre es muy largo (máx. 60 caracteres)")
	}
	if c.Scope == "" {
		c.Scope = "both"
	}
	if !slices.Contains([]string{"private", "groups", "both"}, c.Scope) {
		return errors.New("elegí dónde responde")
	}
	texts := map[string]string{} // solo las claves conocidas; las demás se descartan
	for _, t := range d.Texts {
		v := strings.TrimSpace(c.Texts[t.Key])
		if utf8.RuneCountInString(v) > 1000 {
			return errors.New("el texto es muy largo (máx. 1000 caracteres)")
		}
		if v != "" && v != t.Default {
			texts[t.Key] = v
		}
	}
	seen := map[string]bool{}
	for _, a := range bot.Effective(c).Aliases {
		if strings.ContainsFunc(a, unicode.IsSpace) {
			return fmt.Errorf("el disparador no puede tener espacios: %s", a)
		}
		if utf8.RuneCountInString(a) > 30 {
			return errors.New("el disparador es muy largo (máx. 30 caracteres)")
		}
		n := bot.Normalize(a)
		if seen[n] {
			return fmt.Errorf("el disparador %s está repetido", n)
		}
		seen[n] = true
	}
	systems, err := bot.LoadSystems(st)
	if err != nil {
		return err
	}
	for _, o := range systems {
		if o.ID == c.ID {
			continue
		}
		for _, a := range o.Aliases {
			if seen[bot.Normalize(a)] {
				return fmt.Errorf(`ese disparador ya lo usa el comando integrado "%s"`, o.Name)
			}
		}
	}
	cmds, err := st.ListCommands()
	if err != nil {
		return err
	}
	for _, cm := range cmds {
		if seen[bot.Normalize(cm.Trigger)] {
			return errors.New("ya existe un comando con ese disparador")
		}
	}
	if c.Name == d.Name {
		c.Name = ""
	}
	if c.Description == d.Description {
		c.Description = ""
	}
	if slices.Equal(c.Aliases, d.Aliases) {
		c.Aliases = nil
	}
	if c.Scope == "both" {
		c.Scope = ""
	}
	c.Texts = nil
	if len(texts) > 0 {
		c.Texts = texts
	}
	return st.SaveSystemCommand(c)
}

// sanitizeFileName deja solo el nombre (sin carpetas) y saca los caracteres que Windows no acepta.
func sanitizeFileName(name string) string {
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		name = name[i+1:]
	}
	name = strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune(`<>:"/\|?*`, r) {
			return -1
		}
		return r
	}, name)
	name = strings.TrimRight(strings.TrimSpace(name), ". ")
	if name == "" {
		return "archivo"
	}
	return name
}

// importFile copia src a dir con nombre saneado (sufijo -2, -3… si ya existe) y devuelve el nombre relativo.
func importFile(src, dir string) (string, error) {
	in, err := os.Open(src)
	if err != nil {
		return "", err
	}
	defer in.Close()
	if fi, err := in.Stat(); err != nil {
		return "", err
	} else if fi.Size() > maxFileBytes {
		return "", errors.New("el archivo es muy grande (máx. 64 MB)")
	}
	base := sanitizeFileName(filepath.Base(src))
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	for n := 1; ; n++ {
		name := base
		if n > 1 {
			name = fmt.Sprintf("%s-%d%s", stem, n, ext)
		}
		dst := filepath.Join(dir, name)
		out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		_, err = io.Copy(out, in)
		if cerr := out.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			os.Remove(dst)
			return "", err
		}
		return name, nil
	}
}

// TestResult es lo que vería el chat: las salidas parciales y, si un paso falló, el aviso del bot;
// Error lleva el motivo técnico para mostrarlo aparte.
type TestResult struct {
	Outputs []actions.Output
	Error   string
}

func testResult(outs []actions.Output, err error) TestResult {
	r := TestResult{Outputs: append([]actions.Output{}, outs...)}
	if err != nil {
		r.Outputs = append(r.Outputs, actions.Output{Kind: "text", Text: bot.FailText})
		r.Error = err.Error()
	}
	return r
}
