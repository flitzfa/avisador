package autostart_test

import (
	"testing"

	"golang.org/x/sys/windows/registry"

	"avisador/internal/autostart"
)

// testKey usa una clave propia por test (nunca la Run real) y la borra al terminar.
func testKey(t *testing.T) string {
	k := `Software\AvisadorTest\` + t.Name()
	t.Cleanup(func() {
		registry.DeleteKey(registry.CURRENT_USER, k)
		registry.DeleteKey(registry.CURRENT_USER, `Software\AvisadorTest`) // falla si quedan otras: ok
	})
	return k
}

func raw(t *testing.T, key string) string {
	k, err := registry.OpenKey(registry.CURRENT_USER, key, registry.QUERY_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	defer k.Close()
	v, _, err := k.GetStringValue(autostart.ValueName)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestEnableDisable(t *testing.T) {
	a := autostart.Autostart{KeyPath: testKey(t), ExePath: `E:\Avisador\Avisador.exe`}
	if on, err := a.Enabled(); err != nil || on {
		t.Fatal(on, err)
	}
	if err := a.Enable(); err != nil {
		t.Fatal(err)
	}
	if on, err := a.Enabled(); err != nil || !on {
		t.Fatal(on, err)
	}
	if v := raw(t, a.KeyPath); v != `"E:\Avisador\Avisador.exe" --minimized` {
		t.Fatalf("valor %q", v)
	}
	if err := a.Disable(); err != nil {
		t.Fatal(err)
	}
	if on, _ := a.Enabled(); on {
		t.Fatal("sigue habilitado")
	}
	if err := a.Disable(); err != nil {
		t.Fatal(err)
	}
}

func TestFixPathAfterMove(t *testing.T) {
	old := autostart.Autostart{KeyPath: testKey(t), ExePath: `E:\Avisador.exe`}
	if err := old.Enable(); err != nil {
		t.Fatal(err)
	}
	moved := autostart.Autostart{KeyPath: old.KeyPath, ExePath: `F:\Avisador.exe`}
	if ch, err := moved.FixPath(); err != nil || !ch {
		t.Fatal(ch, err)
	}
	if v := raw(t, old.KeyPath); v != `"F:\Avisador.exe" --minimized` {
		t.Fatalf("valor %q", v)
	}
	if ch, err := moved.FixPath(); err != nil || ch {
		t.Fatal("segunda vez no cambia", ch, err)
	}
}

func TestFixPathWhenDisabled(t *testing.T) {
	a := autostart.Autostart{KeyPath: testKey(t), ExePath: `F:\Avisador.exe`}
	if ch, err := a.FixPath(); err != nil || ch {
		t.Fatal(ch, err)
	}
	if on, _ := a.Enabled(); on {
		t.Fatal("se habilitó solo")
	}
}

func TestDefaultKeyPath(t *testing.T) {
	if autostart.RunKey != `Software\Microsoft\Windows\CurrentVersion\Run` {
		t.Fatal(autostart.RunKey)
	}
}
