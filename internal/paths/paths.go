// Package paths resuelve las rutas portables de la app (todo relativo al .exe).
package paths

import (
	"fmt"
	"os"
	"path/filepath"
)

// Root es la carpeta del .exe; AVISADOR_ROOT la reemplaza (tests y wails dev).
func Root() string {
	if r := os.Getenv("AVISADOR_ROOT"); r != "" {
		return r
	}
	exe, err := os.Executable()
	if err != nil {
		return "."
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	return filepath.Dir(exe)
}

func DataDir(root string) string  { return filepath.Join(root, "datos") }
func FilesDir(root string) string { return filepath.Join(DataDir(root), "archivos") }
func BinDir(root string) string   { return filepath.Join(DataDir(root), "bin") }

// EnsureWritable crea dir y comprueba que se pueda escribir en él.
func EnsureWritable(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("no se puede escribir en %s: %w", dir, err)
	}
	probe := filepath.Join(dir, ".probe")
	if err := os.WriteFile(probe, []byte("x"), 0o600); err != nil {
		return fmt.Errorf("no se puede escribir en %s: %w", dir, err)
	}
	if err := os.Remove(probe); err != nil {
		return fmt.Errorf("no se puede escribir en %s: %w", dir, err)
	}
	return nil
}
