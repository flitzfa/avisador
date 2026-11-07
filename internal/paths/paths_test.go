package paths_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"avisador/internal/paths"
)

func TestEnsureWritable_CreatesDir(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "datos")
	if err := paths.EnsureWritable(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 0 {
		t.Fatal("dejó el archivo .probe")
	}
}

func TestEnsureWritable_ReadOnlyFails(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "archivo")
	os.WriteFile(f, nil, 0o600)
	err := paths.EnsureWritable(filepath.Join(f, "datos")) // padre es un archivo → no se puede crear
	if err == nil || !strings.Contains(err.Error(), "no se puede escribir") {
		t.Fatalf("got %v", err)
	}
}

func TestRoot_EnvOverride(t *testing.T) {
	t.Setenv("AVISADOR_ROOT", `C:\x`)
	if paths.Root() != `C:\x` {
		t.Fatal()
	}
}

func TestSubdirs(t *testing.T) {
	r := filepath.Join("C:", "r")
	if paths.DataDir(r) != filepath.Join(r, "datos") ||
		paths.FilesDir(r) != filepath.Join(r, "datos", "archivos") ||
		paths.BinDir(r) != filepath.Join(r, "datos", "bin") {
		t.Fatal("rutas incorrectas")
	}
}

func TestOpenLogRotates(t *testing.T) {
	p := filepath.Join(t.TempDir(), "avisador.log")
	w, err := paths.OpenLog(p, 100, 2)
	if err != nil {
		t.Fatal(err)
	}
	line := []byte(strings.Repeat("x", 49) + "\n")
	for i := 0; i < 7; i++ { // 350 bytes
		if _, err := w.Write(line); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{p, p + ".1", p + ".2"} {
		if _, err := os.Stat(f); err != nil {
			t.Fatalf("falta %s: %v", f, err)
		}
	}
	if _, err := os.Stat(p + ".3"); !os.IsNotExist(err) {
		t.Fatal("no debería existir .3")
	}
}
