package main

import (
	"embed"
	"log"
	"os"
	"slices"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	app := NewApp()
	err := wails.Run(&options.App{
		Title:            "Avisador",
		Width:            1000,
		Height:           680,
		MinWidth:         820,
		MinHeight:        560,
		BackgroundColour: &options.RGBA{R: 243, G: 243, B: 243, A: 255},
		AssetServer:      &assetserver.Options{Assets: assets},
		OnStartup:        app.startup,
		OnShutdown:       app.shutdown,
		// Cerrar la ventana la oculta: el bot sigue en la bandeja (Salir desde su menú).
		HideWindowOnClose: true,
		// El inicio automático lanza con --minimized: arranca solo en la bandeja.
		StartHidden: slices.Contains(os.Args[1:], "--minimized"),
		// Abrir el .exe otra vez muestra la ventana existente en vez de un segundo bot.
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId:               "avisador-6f1c2e",
			OnSecondInstanceLaunch: func(options.SecondInstanceData) { go app.showWindow() },
		},
		Bind:    []interface{}{app},
		Windows: &windows.Options{Theme: windows.SystemDefault},
	})
	if err != nil {
		log.Fatal(err)
	}
}
