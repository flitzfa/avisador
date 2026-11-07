package main

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"log/slog"
	"os/exec"
	"path/filepath"
	"sync"

	"github.com/skip2/go-qrcode"
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"avisador/internal/actions"
	"avisador/internal/bot"
	"avisador/internal/paths"
	"avisador/internal/store"
	"avisador/internal/wa"
)

type StateDTO struct {
	WA         string
	QR         string // data:image/png;base64,... o ""
	Phone      string
	Power      bool
	LastError  string
	NeedsSetup bool
	FatalError string
}

type App struct {
	ctx  context.Context
	root string
	log  *slog.Logger
	logw io.Closer
	st   *store.Store
	svc  *wa.Service
	bot  *bot.Bot

	mu    sync.Mutex
	state StateDTO
}

var errNotStarted = errors.New("la app no pudo arrancar; revisá el error en Inicio")

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	a.root = paths.Root()
	a.log = slog.New(slog.DiscardHandler)
	a.state.WA = string(wa.StateStarting)
	if err := a.init(ctx); err != nil {
		a.log.Error("arranque", "err", err)
		a.mu.Lock()
		a.state.FatalError = err.Error()
		a.mu.Unlock()
		a.emit()
	}
}

func (a *App) init(ctx context.Context) error {
	data := paths.DataDir(a.root)
	for _, d := range []string{data, paths.FilesDir(a.root)} {
		if err := paths.EnsureWritable(d); err != nil {
			return err
		}
	}
	w, err := paths.OpenLog(filepath.Join(data, "avisador.log"), 5<<20, 3)
	if err != nil {
		return err
	}
	a.logw = w
	a.log = slog.New(slog.NewTextHandler(w, nil))
	a.log.Info("arrancando", "root", a.root)

	st, err := store.Open(filepath.Join(data, "avisador.db"))
	if err != nil {
		return err
	}
	a.st = st
	owner, err := st.Owner()
	if err != nil {
		return err
	}
	svc, err := wa.NewService(st.DB(), a.onEvent)
	if err != nil {
		return err
	}
	a.svc = svc
	a.bot = bot.New(st, svc, actions.NewRunner(paths.FilesDir(a.root)), nil, a.log) // StickerMaker: Task 7
	a.mu.Lock()
	a.state.NeedsSetup = owner == nil
	a.mu.Unlock()
	if err := svc.Start(ctx); err != nil {
		a.log.Error("whatsapp: start", "err", err)
		a.mu.Lock()
		a.state.WA = string(wa.StateDisconnected)
		a.state.LastError = "No se pudo conectar a WhatsApp: " + err.Error()
		a.mu.Unlock()
	}
	a.emit()
	return nil
}

func (a *App) shutdown(ctx context.Context) {
	if a.svc != nil {
		a.svc.Stop()
	}
	if a.st != nil {
		a.st.Close()
	}
	if a.logw != nil {
		a.log.Info("cerrando")
		a.logw.Close()
	}
}

// onEvent corre en el dispatcher de whatsmeow: no bloquear.
func (a *App) onEvent(e wa.Event) {
	if e.Message != nil {
		go a.bot.Handle(a.ctx, e.Message)
		return
	}
	qr := ""
	if e.State == wa.StateQR && e.QR != "" {
		png, err := qrcode.Encode(e.QR, qrcode.Medium, 256)
		if err != nil {
			a.log.Error("qr", "err", err)
		} else {
			qr = "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)
		}
	}
	a.mu.Lock()
	a.state.WA, a.state.QR, a.state.Phone = string(e.State), qr, e.Phone
	a.mu.Unlock()
	a.emit()
}

func (a *App) snapshot() StateDTO {
	a.mu.Lock()
	s := a.state
	a.mu.Unlock()
	if a.bot != nil {
		s.Power = a.bot.Power()
		if e := a.bot.LastError(); e != "" {
			s.LastError = e
		}
	}
	return s
}

func (a *App) emit() { runtime.EventsEmit(a.ctx, "state", a.snapshot()) }

func (a *App) GetState() StateDTO { return a.snapshot() }

func (a *App) CompleteSetup(name, phone string) error {
	if a.st == nil {
		return errNotStarted
	}
	if o, err := a.st.Owner(); err != nil {
		return err
	} else if o != nil {
		return errors.New("ya hay un dueño configurado")
	}
	if _, err := saveUser(a.st, store.User{Name: name, Phone: phone, IsOwner: true}); err != nil {
		return err
	}
	a.mu.Lock()
	a.state.NeedsSetup = false
	a.mu.Unlock()
	a.emit()
	return nil
}

func (a *App) SetPower(on bool) error {
	if a.bot == nil {
		return errNotStarted
	}
	if err := a.bot.SetPower(on); err != nil {
		return err
	}
	a.log.Info("power", "on", on)
	a.emit()
	return nil
}

func (a *App) Logout() error {
	if a.svc == nil {
		return errNotStarted
	}
	return a.svc.Logout(a.ctx)
}

func (a *App) ListUsers() ([]store.User, error) {
	if a.st == nil {
		return nil, errNotStarted
	}
	return a.st.ListUsers()
}

// SaveUser crea o edita un usuario; desde la UI no se puede cambiar quién es el dueño.
func (a *App) SaveUser(u store.User) (store.User, error) {
	if a.st == nil {
		return u, errNotStarted
	}
	u.IsOwner = false
	return saveUser(a.st, u)
}

func (a *App) DeleteUser(id int64) error {
	if a.st == nil {
		return errNotStarted
	}
	return deleteUser(a.st, id)
}

func (a *App) OpenDataDir() error {
	return exec.Command("explorer.exe", paths.DataDir(a.root)).Start()
}
