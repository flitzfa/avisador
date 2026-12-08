package main

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"

	"github.com/energye/systray"
	"github.com/skip2/go-qrcode"
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"avisador/internal/actions"
	"avisador/internal/autostart"
	"avisador/internal/bot"
	"avisador/internal/bridge"
	"avisador/internal/paths"
	"avisador/internal/schedule"
	"avisador/internal/sticker"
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

	bridge    *bridge.Server // puente con el userscript de X/Twitter (app_bridge.go)
	bridgeErr string         // último error al arrancar el puente; protegido por mu

	schCancel context.CancelFunc
	schDone   <-chan struct{}

	// ready se cierra al terminar startup (éxito o error fatal); OnStartup corre en su
	// propia goroutine, así que todo método llamado desde JS espera primero <-a.ready.
	ready chan struct{}

	mu    sync.Mutex
	state StateDTO
}

func NewApp() *App {
	return &App{ready: make(chan struct{}), state: StateDTO{WA: string(wa.StateStarting)}}
}

var errNotStarted = errors.New("la app no pudo arrancar; revisá el error en Inicio")

func (a *App) startup(ctx context.Context) {
	defer close(a.ready)
	a.ctx = ctx
	go a.runTray()
	a.root = paths.Root()
	a.log = slog.New(slog.DiscardHandler)
	if err := a.init(ctx); err != nil {
		a.log.Error("arranque", "err", err)
		a.mu.Lock()
		a.state.FatalError = err.Error()
		a.mu.Unlock()
		a.emit()
		return
	}
	// Carpeta movida o pendrive en otra letra: la entrada de inicio automático sigue al .exe.
	if as, err := autostartFor(); err != nil {
		a.log.Error("autostart: ruta del exe", "err", err)
	} else if changed, err := as.FixPath(); err != nil {
		a.log.Error("autostart: corregir ruta", "err", err)
	} else if changed {
		a.log.Info("autostart: ruta corregida", "exe", as.ExePath)
	}
}

func autostartFor() (autostart.Autostart, error) {
	exe, err := os.Executable()
	if err != nil {
		return autostart.Autostart{}, err
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	return autostart.Autostart{ExePath: exe}, nil
}

func (a *App) init(ctx context.Context) error {
	data := paths.DataDir(a.root)
	for _, d := range []string{data, paths.FilesDir(a.root), paths.BinDir(a.root)} {
		if err := paths.EnsureWritable(d); err != nil {
			return err
		}
	}
	w, err := paths.OpenLog(filepath.Join(data, "avisador.log"), 5<<20, 2) // avisador.log + .1 + .2 = máx. 5 MB × 3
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
	stk := sticker.New(paths.BinDir(a.root))
	a.bot = bot.New(st, svc, actions.NewRunner(paths.FilesDir(a.root)), stk, a.log)
	a.bridge = a.newBridge(stk)
	a.startBridge()
	sch := schedule.NewRunner(st, svc, actions.NewRunner(paths.FilesDir(a.root)), func() bool { return a.bot.Power() }, a.waConnected, a.log)
	sch.OnError = a.bot.ReportError
	schCtx, cancel := context.WithCancel(ctx)
	a.schCancel, a.schDone = cancel, sch.Start(schCtx) // shutdown lo corta y espera antes de cerrar la base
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

func (a *App) waConnected() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.state.WA == string(wa.StateConnected)
}

func (a *App) shutdown(ctx context.Context) {
	<-a.ready
	systray.Quit() // idempotente; saca el ícono también si se cierra por otra vía (cierre de sesión)
	if a.bridge != nil {
		a.bridge.Stop() // antes que WhatsApp y la base: no entran pedidos nuevos
	}
	if a.svc != nil {
		a.svc.Stop()
	}
	if a.schCancel != nil {
		a.schCancel()
		<-a.schDone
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
	if e.State == wa.StateConnected {
		// Solo el error de conexión vive en a.state.LastError; los de comandos/programados
		// están en bot.LastError y no se tocan.
		a.state.LastError = ""
	}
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

func (a *App) emit() {
	s := a.snapshot()
	updateTray(s.Power)
	runtime.EventsEmit(a.ctx, "state", s)
}

func (a *App) GetState() StateDTO {
	<-a.ready
	return a.snapshot()
}

func (a *App) CompleteSetup(name, phone string) error {
	<-a.ready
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
	<-a.ready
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
	<-a.ready
	if a.svc == nil {
		return errNotStarted
	}
	return a.svc.Logout(a.ctx)
}

func (a *App) ListUsers() ([]store.User, error) {
	<-a.ready
	if a.st == nil {
		return nil, errNotStarted
	}
	return a.st.ListUsers()
}

// SaveUser crea o edita un usuario; desde la UI no se puede cambiar quién es el dueño.
func (a *App) SaveUser(u store.User) (store.User, error) {
	<-a.ready
	if a.st == nil {
		return u, errNotStarted
	}
	u.IsOwner = false
	return saveUser(a.st, u)
}

func (a *App) DeleteUser(id int64) error {
	<-a.ready
	if a.st == nil {
		return errNotStarted
	}
	return deleteUser(a.st, id)
}

func (a *App) OpenDataDir() error {
	<-a.ready
	return exec.Command("explorer.exe", paths.DataDir(a.root)).Start()
}

func (a *App) ListCommands() ([]store.Command, error) {
	<-a.ready
	if a.st == nil {
		return nil, errNotStarted
	}
	return a.st.ListCommands()
}

func (a *App) SaveCommand(c store.Command) (store.Command, error) {
	<-a.ready
	if a.st == nil {
		return c, errNotStarted
	}
	return saveCommand(a.st, c)
}

func (a *App) DeleteCommand(id int64) error {
	<-a.ready
	if a.st == nil {
		return errNotStarted
	}
	return a.st.DeleteCommand(id)
}

// TestCommand corre el borrador (sin guardarlo) como si lo mandara el dueño. Un paso que falla
// no rechaza la promesa: va en TestResult junto con lo que ya se habría enviado.
func (a *App) TestCommand(c store.Command, text string) (TestResult, error) {
	<-a.ready
	if a.bot == nil {
		return TestResult{}, errNotStarted
	}
	name := "Vos"
	if o, err := a.st.Owner(); err == nil && o != nil {
		name = o.Name
	}
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	return testResult(a.bot.Simulate(ctx, c, text, name)), nil
}

// PickFile copia el archivo elegido a datos\archivos y devuelve su nombre relativo ("" si se cancela).
func (a *App) PickFile() (string, error) {
	<-a.ready
	if a.st == nil {
		return "", errNotStarted
	}
	src, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{Title: "Elegir archivo para el comando"})
	if err != nil || src == "" {
		return "", err
	}
	return importFile(src, paths.FilesDir(a.root))
}

func (a *App) ListSystemCommands() ([]SystemCommandDTO, error) {
	<-a.ready
	if a.st == nil {
		return nil, errNotStarted
	}
	return listSystemCommands(a.st)
}

func (a *App) SaveSystemCommand(c store.SystemCommand) error {
	<-a.ready
	if a.st == nil {
		return errNotStarted
	}
	return saveSystemCommand(a.st, c)
}

// ResetSystemCommand vuelve un integrado a sus valores por defecto (conserva activado y permisos).
func (a *App) ResetSystemCommand(id string) error {
	<-a.ready
	if a.st == nil {
		return errNotStarted
	}
	return resetSystemCommand(a.st, id)
}

func (a *App) ListSchedules() ([]store.Schedule, error) {
	<-a.ready
	if a.st == nil {
		return nil, errNotStarted
	}
	return a.st.ListSchedules()
}

func (a *App) SaveSchedule(s store.Schedule) (store.Schedule, error) {
	<-a.ready
	if a.st == nil {
		return s, errNotStarted
	}
	return saveSchedule(a.st, s, time.Now())
}

func (a *App) DeleteSchedule(id int64) error {
	<-a.ready
	if a.st == nil {
		return errNotStarted
	}
	return a.st.DeleteSchedule(id)
}

// ListChats devuelve grupos y contactos para elegir el destino de un programado.
func (a *App) ListChats() ([]wa.Chat, error) {
	<-a.ready
	if a.svc == nil {
		return nil, errNotStarted
	}
	a.mu.Lock()
	connected := a.state.WA == string(wa.StateConnected)
	a.mu.Unlock()
	if !connected {
		return nil, errors.New("WhatsApp no está conectado")
	}
	ctx, cancel := context.WithTimeout(a.ctx, 20*time.Second)
	defer cancel()
	return a.svc.ListChats(ctx)
}

func (a *App) GetAutostart() (bool, error) {
	<-a.ready
	as, err := autostartFor()
	if err != nil {
		return false, err
	}
	return as.Enabled()
}

func (a *App) SetAutostart(on bool) error {
	<-a.ready
	as, err := autostartFor()
	if err != nil {
		return err
	}
	if on {
		err = as.Enable()
	} else {
		err = as.Disable()
	}
	if err != nil {
		return errors.New("no se pudo cambiar el inicio con Windows: " + err.Error())
	}
	a.log.Info("autostart", "on", on)
	return nil
}
