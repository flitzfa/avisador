// Package autostart maneja la entrada de inicio automático de Windows (HKCU\...\Run).
package autostart

import (
	"errors"

	"golang.org/x/sys/windows/registry"
)

const (
	ValueName = "Avisador"
	RunKey    = `Software\Microsoft\Windows\CurrentVersion\Run`
)

// Autostart opera bajo HKCU. KeyPath vacío = RunKey (los tests usan otra clave).
type Autostart struct {
	KeyPath string
	ExePath string
}

func (a Autostart) key() string {
	if a.KeyPath == "" {
		return RunKey
	}
	return a.KeyPath
}

func (a Autostart) value() string { return `"` + a.ExePath + `" --minimized` }

// current devuelve el valor guardado ("" si no hay).
func (a Autostart) current() (string, error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, a.key(), registry.QUERY_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	defer k.Close()
	v, _, err := k.GetStringValue(ValueName)
	if errors.Is(err, registry.ErrNotExist) {
		return "", nil
	}
	return v, err
}

func (a Autostart) Enabled() (bool, error) {
	v, err := a.current()
	return v != "", err
}

func (a Autostart) Enable() error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, a.key(), registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	return k.SetStringValue(ValueName, a.value())
}

func (a Autostart) Disable() error {
	k, err := registry.OpenKey(registry.CURRENT_USER, a.key(), registry.SET_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer k.Close()
	if err := k.DeleteValue(ValueName); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	return nil
}

// FixPath reescribe la entrada si está habilitada pero apunta a otro .exe (carpeta movida, otra letra de pendrive).
func (a Autostart) FixPath() (bool, error) {
	v, err := a.current()
	if err != nil || v == "" || v == a.value() {
		return false, err
	}
	return true, a.Enable()
}
