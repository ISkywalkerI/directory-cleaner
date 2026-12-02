//go:build desktopgui

package main

import (
	"embed"
	"os"
	"runtime"

	"dircleaner/internal/buildinfo"
	"dircleaner/internal/cli"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	os.Exit(cli.Main(os.Args[1:], cli.VariantDesktop, runDesktop))
}

func runDesktop(flags cli.Options) error {
	application := NewApp(flags.Config)
	frameless := runtime.GOOS == "windows"
	windowOptions := &options.App{
		Title:            "Directory Cleaner",
		Width:            1180,
		Height:           760,
		MinWidth:         960,
		MinHeight:        640,
		Frameless:        frameless,
		BackgroundColour: &options.RGBA{R: 28, G: 28, B: 30, A: 255},
		AssetServer:      &assetserver.Options{Assets: assets},
		OnStartup:        application.startup,
		OnDomReady:       application.domReady,
		OnShutdown:       application.shutdown,
		Bind:             []interface{}{application},
		Windows: &windows.Options{
			Theme:                             windows.SystemDefault,
			BackdropType:                      windows.Auto,
			DisableFramelessWindowDecorations: false,
			WebviewUserDataPath:               "",
			DisableWindowIcon:                 false,
		},
		Mac: &mac.Options{
			TitleBar:   mac.TitleBarHiddenInset(),
			Appearance: mac.DefaultAppearance,
			About: &mac.AboutInfo{
				Title:   "Directory Cleaner",
				Message: buildinfo.String(""),
			},
		},
	}
	if runtime.GOOS != "darwin" {
		windowOptions.SingleInstanceLock = &options.SingleInstanceLock{UniqueId: "com.baosight.dircleaner.gui"}
	}
	return wails.Run(windowOptions)
}
