// Package web is the htmx front end: HTML templates plus the HTTP handlers
// that render them. It knows nothing about adb, serial ports or screenshots
// beyond the small interfaces declared here.
package web

import (
	"bytes"
	"context"
	"embed"
	"fmt"
	"html/template"
	"image"
	"log/slog"
	"net/http"
	"time"

	"ugate-dev-desktop/internal/adb"
	"ugate-dev-desktop/internal/scan"
	"ugate-dev-desktop/internal/serialio"
)

//go:embed templates/*.html
var templateFS embed.FS

//go:embed static
var staticFS embed.FS

// DeviceService is the Android side of the application.
type DeviceService interface {
	Devices(ctx context.Context) ([]adb.Device, error)
	SendLine(ctx context.Context, serial, text string) error
}

// Scanner captures an image and decodes the QR code in it.
type Scanner interface {
	Scan(ctx context.Context) (scan.Result, error)
	LastImage() (image.Image, bool)
}

// RegionPicker backs the full-screen overlay on which the user marks the area
// to scan.
type RegionPicker interface {
	// Shot is the frozen screenshot shown on a monitor's overlay.
	Shot(monitor int) (image.Image, bool)
	// Submit reports the marked area, in pixels of that screenshot.
	Submit(monitor int, area image.Rectangle) error
	// Cancel dismisses the selection.
	Cancel()
}

// SerialService is the serial port side of the application.
type SerialService interface {
	serialio.Lister
	serialio.Writer
}

// Deps are the collaborators a Server needs.
type Deps struct {
	Devices DeviceService
	Scanner Scanner
	Regions RegionPicker
	Serial  SerialService
	Logger  *slog.Logger // optional
}

// Server renders the UI and serves htmx requests.
type Server struct {
	devices DeviceService
	scanner Scanner
	regions RegionPicker
	serial  SerialService
	log     *slog.Logger
	tmpl    *template.Template
}

// Time budgets for the slow operations behind a request.
const (
	adbTimeout    = 10 * time.Second
	scanTimeout   = 2 * time.Minute // includes the time the user takes to mark the area
	serialTimeout = 5 * time.Second
)

// New builds a Server and parses its templates.
func New(d Deps) (*Server, error) {
	tmpl, err := template.ParseFS(templateFS, "templates/*.html")
	if err != nil {
		return nil, fmt.Errorf("parse templates: %w", err)
	}
	logger := d.Logger
	if logger == nil {
		logger = slog.Default()
	}
	return &Server{
		devices: d.Devices,
		scanner: d.Scanner,
		regions: d.Regions,
		serial:  d.Serial,
		log:     logger,
		tmpl:    tmpl,
	}, nil
}

// Handler returns the routes of the application.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /static/", http.FileServerFS(staticFS))

	mux.HandleFunc("GET /{$}", s.handlePage)

	mux.HandleFunc("GET /devices", s.handleDevices)

	mux.HandleFunc("POST /scan", s.handleScan)
	mux.HandleFunc("POST /scan/send", s.handleScanSend)
	mux.HandleFunc("GET /scan/preview", s.handleScanPreview)

	mux.HandleFunc("GET /region", s.handleRegion)
	mux.HandleFunc("GET /region/shot", s.handleRegionShot)
	mux.HandleFunc("POST /region/submit", s.handleRegionSubmit)
	mux.HandleFunc("POST /region/cancel", s.handleRegionCancel)

	mux.HandleFunc("GET /serial/ports", s.handleSerialPorts)
	mux.HandleFunc("POST /serial/send", s.handleSerialSend)
	return mux
}

// status is the result line shown under an action.
type status struct {
	OK      bool
	Message string
}

func okStatus(format string, args ...any) status {
	return status{OK: true, Message: fmt.Sprintf(format, args...)}
}

func errStatus(err error) status { return status{Message: err.Error()} }

// logEntry is one line of the activity log at the bottom of the page.
type logEntry struct {
	Time    string
	Scope   string
	OK      bool
	Message string
}

// render executes the named template and, when entry is not nil, appends an
// out-of-band swap that prepends it to the activity log. The page is rendered
// into a buffer first so a template failure yields a clean 500 instead of a
// half written response.
func (s *Server) render(w http.ResponseWriter, code int, name string, data any, entry *logEntry) {
	var buf bytes.Buffer
	if err := s.tmpl.ExecuteTemplate(&buf, name, data); err != nil {
		s.log.Error("render template", "template", name, "err", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	if entry != nil {
		entry.Time = time.Now().Format("15:04:05")
		if err := s.tmpl.ExecuteTemplate(&buf, "log-entry", entry); err != nil {
			s.log.Error("render log entry", "err", err)
		}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_, _ = buf.WriteTo(w)
}

// renderStatus answers an action with just its status line and a log entry.
func (s *Server) renderStatus(w http.ResponseWriter, code int, scope string, st status) {
	s.render(w, code, "status", st, &logEntry{Scope: scope, OK: st.OK, Message: st.Message})
}

func (s *Server) handlePage(w http.ResponseWriter, _ *http.Request) {
	s.render(w, http.StatusOK, "page", pageView{
		DefaultSignal: serialio.DefaultSignal,
		BaudRate:      defaultBaudRate,
		BaudRates:     commonBaudRates,
	}, nil)
}

// pageView feeds the full page.
type pageView struct {
	DefaultSignal string
	BaudRate      int
	BaudRates     []int
}

var commonBaudRates = []int{9600, 19200, 38400, 57600, 115200, 230400, 460800, 921600}

const defaultBaudRate = 115200
