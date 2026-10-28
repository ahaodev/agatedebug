package main

import (
	"fmt"
	"image"
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"ugate-dev-desktop/internal/overlay"
)

// mainWindow adapts a Wails window to scan.Concealer. The window is looked up
// on every call because it only exists after the application was built, which
// is later than the services that need to hide it.
type mainWindow struct {
	name string
}

func (m mainWindow) Hide() {
	if w, ok := m.window(); ok {
		w.Hide()
	}
}

func (m mainWindow) Show() {
	if w, ok := m.window(); ok {
		w.Show()
		w.Focus()
	}
}

func (m mainWindow) window() (application.Window, bool) {
	app := application.Get()
	if app == nil {
		return nil, false
	}
	return app.Window.GetByName(m.name)
}

// wailsOverlays opens the selection overlays as borderless, always-on-top
// Wails windows. It implements overlay.Opener.
type wailsOverlays struct{}

var _ overlay.Opener = wailsOverlays{}

// overlaySeq keeps window names unique; Wails refuses duplicate names and a
// closed window may linger briefly.
var overlaySeq atomic.Uint64

func (wailsOverlays) Open(monitor int, url string, bounds image.Rectangle, onClosed func()) func() {
	app := application.Get()
	win := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:             fmt.Sprintf("region-%d-%d", monitor, overlaySeq.Add(1)),
		Title:            "框选区域",
		URL:              url,
		Frameless:        true,
		AlwaysOnTop:      true,
		DisableResize:    true,
		Hidden:           true, // positioned first, shown below, to avoid a flash at the wrong place
		BackgroundColour: application.NewRGB(0, 0, 0),
		Windows:          application.WindowsWindow{HiddenOnTaskbar: true},
	})
	win.RegisterHook(events.Common.WindowClosing, func(*application.WindowEvent) { onClosed() })

	// Physical pixels: the screenshot bounds are physical, and this keeps the
	// overlay exactly on its monitor whatever the display scaling is.
	win.SetPhysicalBounds(application.Rect{
		X: bounds.Min.X, Y: bounds.Min.Y, Width: bounds.Dx(), Height: bounds.Dy(),
	})
	win.Show()
	win.Focus()
	return win.Close
}
