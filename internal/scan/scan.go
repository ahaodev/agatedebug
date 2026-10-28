// Package scan lets the user mark an area on the computer's screen and decodes
// the QR code inside it.
package scan

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"sync"
	"time"
)

// ErrCancelled is returned when the user dismisses the selection.
var ErrCancelled = errors.New("已取消框选")

// Displays captures the monitors of this computer.
type Displays interface {
	Count() int
	// Bounds is the monitor's rectangle on the virtual desktop, in pixels.
	Bounds(index int) image.Rectangle
	Capture(index int) (image.Image, error)
}

// Decoder extracts the QR code text from an image.
type Decoder interface {
	Decode(img image.Image) (string, error)
}

// Concealer hides the application window so it does not end up in a
// screenshot of the desktop.
type Concealer interface {
	Hide()
	Show()
}

// Shot is a frozen capture of one monitor.
type Shot struct {
	Image  image.Image
	Bounds image.Rectangle // where the monitor sits on the virtual desktop
}

// Selection is the area the user marked.
type Selection struct {
	Monitor int             // index into the shots passed to Select
	Area    image.Rectangle // in pixels of that shot's image
}

// Selector shows frozen screenshots to the user and returns the area they
// mark on one of them. It returns ErrCancelled when the user backs out.
type Selector interface {
	Select(ctx context.Context, shots []Shot) (Selection, error)
}

// Result is the outcome of a scan.
type Result struct {
	Text   string
	Source string // where the QR code was found
	Image  image.Image
}

// Service captures the screens, lets the user mark an area and decodes the QR
// code in it. It remembers the marked area so the UI can show what was
// looked at.
type Service struct {
	displays  Displays
	selector  Selector
	decoder   Decoder
	concealer Concealer

	// settle is how long to wait after hiding the window for the desktop to
	// repaint before capturing.
	settle time.Duration

	mu   sync.Mutex
	last image.Image
}

// NewService wires a Service. concealer may be nil, in which case the window
// is left alone.
func NewService(displays Displays, selector Selector, decoder Decoder, concealer Concealer) *Service {
	return &Service{
		displays:  displays,
		selector:  selector,
		decoder:   decoder,
		concealer: concealer,
		settle:    300 * time.Millisecond,
	}
}

// Scan freezes every monitor, lets the user mark an area and decodes the QR
// code in it. The application window stays hidden until the user is done, so
// it neither appears in the screenshots nor covers the screen being marked.
func (s *Service) Scan(ctx context.Context) (Result, error) {
	restore := s.conceal()
	defer restore()

	shots, err := s.captureAll(ctx)
	if err != nil {
		return Result{}, err
	}
	sel, err := s.selector.Select(ctx, shots)
	if err != nil {
		return Result{}, err
	}
	restore() // bring the window back before the (quick) decoding

	if sel.Monitor < 0 || sel.Monitor >= len(shots) {
		return Result{}, fmt.Errorf("选区所在的显示器 %d 不存在", sel.Monitor+1)
	}
	area, err := cropWithMargin(shots[sel.Monitor].Image, sel.Area)
	if err != nil {
		return Result{}, err
	}
	s.setLast(area)

	text, err := s.decoder.Decode(area)
	if err != nil {
		return Result{}, err
	}
	return Result{
		Text:   text,
		Source: fmt.Sprintf("显示器 %d 选区", sel.Monitor+1),
		Image:  area,
	}, nil
}

// LastImage returns the area of the most recent scan, if any.
func (s *Service) LastImage() (image.Image, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.last, s.last != nil
}

func (s *Service) setLast(img image.Image) {
	s.mu.Lock()
	s.last = img
	s.mu.Unlock()
}

// conceal hides the window and returns a function that shows it again. The
// function is safe to call more than once.
func (s *Service) conceal() (restore func()) {
	if s.concealer == nil {
		return func() {}
	}
	s.concealer.Hide()
	var once sync.Once
	return func() { once.Do(s.concealer.Show) }
}

func (s *Service) captureAll(ctx context.Context) ([]Shot, error) {
	if s.concealer != nil {
		select {
		case <-time.After(s.settle):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}

	n := s.displays.Count()
	if n == 0 {
		return nil, errors.New("没有可截图的显示器")
	}
	shots := make([]Shot, 0, n)
	for i := range n {
		img, err := s.displays.Capture(i)
		if err != nil {
			return nil, err
		}
		shots = append(shots, Shot{Image: img, Bounds: s.displays.Bounds(i)})
	}
	return shots, nil
}

// cropWithMargin copies area out of img and surrounds it with a margin in the
// area's own background colour. A QR code needs a quiet zone around it, and a
// selection that hugs the code tightly would otherwise cut it off.
func cropWithMargin(img image.Image, area image.Rectangle) (image.Image, error) {
	area = area.Canon().Intersect(img.Bounds())
	if area.Empty() {
		return nil, errors.New("选区超出了屏幕范围")
	}
	margin := max(area.Dx(), area.Dy()) / 8
	margin = max(margin, 12)

	out := image.NewRGBA(image.Rect(0, 0, area.Dx()+2*margin, area.Dy()+2*margin))
	draw.Draw(out, out.Bounds(), image.NewUniform(img.At(area.Min.X, area.Min.Y)), image.Point{}, draw.Src)
	draw.Draw(out, area.Sub(area.Min).Add(image.Pt(margin, margin)), img, area.Min, draw.Src)
	return out, nil
}
