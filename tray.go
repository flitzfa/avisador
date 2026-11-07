package main

import (
	_ "embed"
	goruntime "runtime"
	"sync"

	"github.com/energye/systray"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

//go:embed build/windows/icon.ico
var trayIcon []byte

var (
	trayMu    sync.Mutex
	trayPower *systray.MenuItem // nil hasta que la bandeja está lista
)

// runTray corre la bandeja en su propio hilo: el ícono, su ventana oculta y su bucle de
// mensajes viven ahí, separados del bucle de Wails. Bloquea hasta systray.Quit().
func (a *App) runTray() {
	goruntime.LockOSThread()
	systray.Run(func() {
		systray.SetIcon(trayIcon)
		systray.SetTooltip("Avisador")
		systray.SetOnClick(func(systray.IMenu) { go a.showWindow() })
		systray.AddMenuItem("Abrir", "").Click(func() { go a.showWindow() })
		p := systray.AddMenuItem(powerLabel(false), "")
		p.Click(func() {
			go func() {
				<-a.ready
				if a.bot != nil {
					a.SetPower(!a.bot.Power())
				}
			}()
		})
		systray.AddSeparator()
		systray.AddMenuItem("Salir", "").Click(func() { go a.quit() })
		trayMu.Lock()
		trayPower = p
		trayMu.Unlock()
		<-a.ready // onReady corre en su propia goroutine: esperar no traba la bandeja
		updateTray(a.snapshot().Power)
	}, nil)
}

func powerLabel(on bool) string {
	if on {
		return "Apagar bot"
	}
	return "Encender bot"
}

func updateTray(power bool) {
	trayMu.Lock()
	defer trayMu.Unlock()
	if trayPower != nil {
		trayPower.SetTitle(powerLabel(power))
	}
}

// showWindow trae la ventana al frente aunque esté oculta en la bandeja o minimizada.
// El AlwaysOnTop momentáneo evita que Windows la deje detrás de la app activa.
func (a *App) showWindow() {
	<-a.ready // a.ctx ya está puesto; los llamadores lo invocan con go
	runtime.WindowUnminimise(a.ctx)
	runtime.Show(a.ctx)
	runtime.WindowSetAlwaysOnTop(a.ctx, true)
	runtime.WindowSetAlwaysOnTop(a.ctx, false)
}

func (a *App) quit() {
	systray.Quit()
	runtime.Quit(a.ctx)
}
