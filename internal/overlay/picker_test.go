package overlay

import (
	"context"
	"errors"
	"image"
	"sync"
	"testing"
	"time"

	"ugate-dev-desktop/internal/scan"
)

// fakeOpener records the overlays that were opened and closed, and lets a test
// simulate the user closing one.
type fakeOpener struct {
	mu       sync.Mutex
	opened   []string
	bounds   []image.Rectangle
	closed   int
	onClosed []func()
}

func (f *fakeOpener) Open(_ int, url string, bounds image.Rectangle, onClosed func()) func() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.opened = append(f.opened, url)
	f.bounds = append(f.bounds, bounds)
	f.onClosed = append(f.onClosed, onClosed)
	return func() {
		f.mu.Lock()
		f.closed++
		f.mu.Unlock()
	}
}

func (f *fakeOpener) closedCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.closed
}

func shots() []scan.Shot {
	return []scan.Shot{
		{Image: image.NewRGBA(image.Rect(0, 0, 100, 80)), Bounds: image.Rect(0, 0, 100, 80)},
		{Image: image.NewRGBA(image.Rect(0, 0, 200, 160)), Bounds: image.Rect(100, 0, 300, 160)},
	}
}

// selectAsync starts Select and returns a channel with its outcome, after the
// overlays are open (Shot starts answering).
func selectAsync(t *testing.T, p *Picker, ctx context.Context) <-chan outcome {
	t.Helper()
	out := make(chan outcome, 1)
	go func() {
		sel, err := p.Select(ctx, shots())
		out <- outcome{sel, err}
	}()
	deadline := time.Now().Add(2 * time.Second)
	for {
		if _, ok := p.Shot(0); ok {
			return out
		}
		if time.Now().After(deadline) {
			t.Fatal("Select never started")
		}
		time.Sleep(time.Millisecond)
	}
}

func wait(t *testing.T, out <-chan outcome) outcome {
	t.Helper()
	select {
	case o := <-out:
		return o
	case <-time.After(2 * time.Second):
		t.Fatal("Select did not return")
		return outcome{}
	}
}

func TestSelectOpensOneOverlayPerMonitorAndReturnsTheSubmittedArea(t *testing.T) {
	op := &fakeOpener{}
	p := NewPicker(op)
	out := selectAsync(t, p, context.Background())

	if len(op.opened) != 2 || op.opened[0] != "/region?monitor=0" || op.opened[1] != "/region?monitor=1" {
		t.Errorf("opened = %v", op.opened)
	}
	if op.bounds[1] != image.Rect(100, 0, 300, 160) {
		t.Errorf("overlay 2 bounds = %v", op.bounds[1])
	}
	if img, ok := p.Shot(1); !ok || img.Bounds().Dx() != 200 {
		t.Errorf("Shot(1) = %v, %v", img, ok)
	}

	if err := p.Submit(1, image.Rect(150, 100, 20, 10)); err != nil { // given in "wrong" order on purpose
		t.Fatal(err)
	}
	o := wait(t, out)
	if o.err != nil {
		t.Fatal(o.err)
	}
	if want := (scan.Selection{Monitor: 1, Area: image.Rect(20, 10, 150, 100)}); o.sel != want {
		t.Errorf("selection = %+v, want %+v", o.sel, want)
	}
	if op.closedCount() != 2 {
		t.Errorf("closed overlays = %d, want 2", op.closedCount())
	}
	if _, ok := p.Shot(0); ok {
		t.Error("the screenshots must be released once the selection is over")
	}
}

func TestSubmitValidation(t *testing.T) {
	p := NewPicker(&fakeOpener{})
	if err := p.Submit(0, image.Rect(0, 0, 50, 50)); !errors.Is(err, ErrNoSession) {
		t.Errorf("without a session: error = %v, want ErrNoSession", err)
	}

	out := selectAsync(t, p, context.Background())
	if err := p.Submit(0, image.Rect(10, 10, 12, 60)); !errors.Is(err, ErrTooSmall) {
		t.Errorf("thin area: error = %v, want ErrTooSmall", err)
	}
	if err := p.Submit(0, image.Rect(500, 500, 600, 600)); !errors.Is(err, ErrTooSmall) {
		t.Errorf("area outside the screenshot: error = %v, want ErrTooSmall", err)
	}
	if err := p.Submit(7, image.Rect(0, 0, 50, 50)); err == nil {
		t.Error("unknown monitor should be rejected")
	}

	// Rejected submissions leave the selection open for another try.
	select {
	case <-out:
		t.Fatal("Select returned after invalid submissions")
	case <-time.After(30 * time.Millisecond):
	}
	// A box hanging over the edge is clamped to the screenshot.
	if err := p.Submit(0, image.Rect(60, 40, 400, 400)); err != nil {
		t.Fatal(err)
	}
	if o := wait(t, out); o.sel.Area != image.Rect(60, 40, 100, 80) {
		t.Errorf("area = %v", o.sel.Area)
	}
}

func TestCancelAndWindowClose(t *testing.T) {
	t.Run("cancel", func(t *testing.T) {
		p := NewPicker(&fakeOpener{})
		out := selectAsync(t, p, context.Background())
		p.Cancel()
		if o := wait(t, out); !errors.Is(o.err, scan.ErrCancelled) {
			t.Errorf("error = %v, want ErrCancelled", o.err)
		}
	})

	t.Run("user closes an overlay window", func(t *testing.T) {
		op := &fakeOpener{}
		p := NewPicker(op)
		out := selectAsync(t, p, context.Background())
		op.onClosed[1]()
		if o := wait(t, out); !errors.Is(o.err, scan.ErrCancelled) {
			t.Errorf("error = %v, want ErrCancelled", o.err)
		}
	})

	t.Run("cancel without a session is harmless", func(t *testing.T) {
		NewPicker(&fakeOpener{}).Cancel()
	})
}

func TestContextEndsSelection(t *testing.T) {
	op := &fakeOpener{}
	p := NewPicker(op)
	ctx, cancel := context.WithCancel(context.Background())
	out := selectAsync(t, p, ctx)
	cancel()
	if o := wait(t, out); !errors.Is(o.err, context.Canceled) {
		t.Errorf("error = %v, want context.Canceled", o.err)
	}
	if op.closedCount() != 2 {
		t.Errorf("closed overlays = %d, want 2", op.closedCount())
	}
}

func TestOnlyOneSelectionAtATime(t *testing.T) {
	p := NewPicker(&fakeOpener{})
	out := selectAsync(t, p, context.Background())

	if _, err := p.Select(context.Background(), shots()); err == nil {
		t.Error("a second concurrent Select must be refused")
	}
	p.Cancel()
	wait(t, out)

	// And the picker is reusable afterwards.
	out = selectAsync(t, p, context.Background())
	p.Cancel()
	wait(t, out)
}
