package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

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
	if err := bot.ValidateTrigger(c.Trigger, existing, c.ID); err != nil {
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

func listSystemCommands(st *store.Store) ([]store.SystemCommand, error) {
	out := make([]store.SystemCommand, 0, len(bot.SystemOrder))
	for _, id := range bot.SystemOrder {
		c, err := st.GetSystemCommand(id)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, nil
}

func saveSystemCommand(st *store.Store, c store.SystemCommand) error {
	if !slices.Contains(bot.SystemOrder, c.ID) {
		return fmt.Errorf("comando del sistema desconocido: %s", c.ID)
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
