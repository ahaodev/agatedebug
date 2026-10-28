// Package overlay implements the screen area selection: one full-screen window
// per monitor shows a frozen screenshot, and the user drags a box on it.
//
// The windows themselves are opened through the Opener interface and the
// selection arrives through Submit / Cancel, which the web layer calls when the
// overlay page reports back. Nothing in here depends on a GUI toolkit.
package overlay

import (
	"context"
	"errors"
	"fmt"
	"image"
	"sync"

	"ugate-dev-desktop/internal/scan"
)

// minSide is the smallest selection edge, in pixels, that counts as a
// deliberate selection rather than a stray click.
const minSide = 8

var (
	// ErrNoSession means no selection is waiting for an answer.
	ErrNoSession = errors.New("当前没有进行中的框选")
	// ErrTooSmall means the marked area is too small to hold a QR code.
	ErrTooSmall = errors.New("选区太小,请重新框选")
)

// Opener opens a borderless window covering bounds (virtual desktop pixels)
// that loads url. onClosed must be called when the user closes the window
// themselves. The returned function closes the window.
type Opener interface {
	Open(monitor int, url string, bounds image.Rectangle, onClosed func()) (closeWindow func())
}

// Picker implements scan.Selector. Only one selection can be active at a time.
type Picker struct {
	opener Opener

	mu  sync.Mutex
	cur *session
}

var _ scan.Selector = (*Picker)(nil)

// NewPicker returns a Picker that shows its overlays with opener.
func NewPicker(opener Opener) *Picker { return &Picker{opener: opener} }

type outcome struct {
	sel scan.Selection
	err error
}

type session struct {
	shots  []scan.Shot
	result chan outcome // buffered: the first answer wins, later ones are dropped
}

func (s *session) finish(o outcome) {
	select {
	case s.result <- o:
	default:
	}
}

// Select implements scan.Selector. It blocks until the user marks an area,
// cancels, closes an overlay window, or ctx ends.
func (p *Picker) Select(ctx context.Context, shots []scan.Shot) (scan.Selection, error) {
	s := &session{shots: shots, result: make(chan outcome, 1)}

	p.mu.Lock()
	if p.cur != nil {
		p.mu.Unlock()
		return scan.Selection{}, errors.New("已有一个框选正在进行")
	}
	p.cur = s
	p.mu.Unlock()

	var closers []func()
	defer func() {
		for _, closeWindow := range closers {
			closeWindow()
		}
		p.mu.Lock()
		p.cur = nil
		p.mu.Unlock()
	}()

	for i, shot := range shots {
		url := fmt.Sprintf("/region?monitor=%d", i)
		closers = append(closers, p.opener.Open(i, url, shot.Bounds, func() {
			s.finish(outcome{err: scan.ErrCancelled})
		}))
	}

	select {
	case o := <-s.result:
		return o.sel, o.err
	case <-ctx.Done():
		return scan.Selection{}, ctx.Err()
	}
}

// Shot returns the frozen screenshot shown on a monitor's overlay.
func (p *Picker) Shot(monitor int) (image.Image, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.cur == nil || monitor < 0 || monitor >= len(p.cur.shots) {
		return nil, false
	}
	return p.cur.shots[monitor].Image, true
}

// Submit reports the area the user marked on a monitor's overlay, in pixels of
// that monitor's screenshot.
func (p *Picker) Submit(monitor int, area image.Rectangle) error {
	p.mu.Lock()
	s := p.cur
	p.mu.Unlock()
	if s == nil {
		return ErrNoSession
	}
	if monitor < 0 || monitor >= len(s.shots) {
		return fmt.Errorf("显示器 %d 不存在", monitor+1)
	}

	area = area.Canon().Intersect(s.shots[monitor].Image.Bounds())
	if area.Dx() < minSide || area.Dy() < minSide {
		return ErrTooSmall
	}
	s.finish(outcome{sel: scan.Selection{Monitor: monitor, Area: area}})
	return nil
}

// Cancel dismisses the selection in progress, if any.
func (p *Picker) Cancel() {
	p.mu.Lock()
	s := p.cur
	p.mu.Unlock()
	if s != nil {
		s.finish(outcome{err: scan.ErrCancelled})
	}
}
