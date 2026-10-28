package main

import (
	"log"

	"github.com/wailsapp/wails/v3/pkg/application"

	"ugate-dev-desktop/internal/adb"
	"ugate-dev-desktop/internal/overlay"
	"ugate-dev-desktop/internal/qr"
	"ugate-dev-desktop/internal/scan"
	"ugate-dev-desktop/internal/screen"
	"ugate-dev-desktop/internal/serialio"
	"ugate-dev-desktop/internal/web"
)

const (
	appName    = "UGate Dev Desktop"
	windowName = "main"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

// run wires the concrete implementations to the interfaces the packages
// declare, and hands the resulting HTTP handler to Wails. The UI is plain
// server-rendered HTML driven by htmx, so Wails only provides the native
// window and asset server; no JavaScript bindings are involved.
func run() error {
	adbClient := adb.NewClient(adb.NewExecRunner(""))
	picker := overlay.NewPicker(wailsOverlays{})
	scanner := scan.NewService(screen.Grabber{}, picker, qr.ZXingDecoder{}, mainWindow{name: windowName})

	ui, err := web.New(web.Deps{
		Devices: adbClient,
		Scanner: scanner,
		Regions: picker,
		Serial:  serialio.System{},
	})
	if err != nil {
		return err
	}

	app := application.New(application.Options{
		Name:        appName,
		Description: "Android 嵌入式设备调试工具:adb 输入、二维码扫码、串口信号",
		Assets: application.AssetOptions{
			Handler: ui.Handler(),
		},
	})

	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:      windowName,
		Title:     appName,
		Width:     960,
		Height:    840,
		MinWidth:  720,
		MinHeight: 560,
		URL:       "/",
	})

	return app.Run()
}
