package main

import (
	"io"
	"os"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"avisador/internal/importer"
)

const maxConfigBytes = 5 << 20

// ImportLegacy pide el config.json del bot Node y lo importa; cancelar devuelve un Result vacío.
func (a *App) ImportLegacy() (importer.Result, error) {
	<-a.ready
	if a.st == nil {
		return importer.Result{}, errNotStarted
	}
	p, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title:   "Elegir config.json del bot anterior",
		Filters: []runtime.FileFilter{{DisplayName: "config.json", Pattern: "config.json"}},
	})
	if err != nil || p == "" {
		return importer.Result{}, err
	}
	f, err := os.Open(p)
	if err != nil {
		return importer.Result{}, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxConfigBytes))
	if err != nil {
		return importer.Result{}, err
	}
	r, err := importer.Import(a.st, b)
	return r, friendlyErr(err)
}
