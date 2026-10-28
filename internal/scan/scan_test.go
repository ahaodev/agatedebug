package scan

import (
	"context"
	"errors"
	"image"
	"image/color"
	"testing"
)

// fakeDisplays has n monitors; monitor i is (i+1)*10 pixels square and filled
// with a distinct grey so a crop can be traced back to its monitor.
type fakeDisplays struct {
	n     int
	order *[]string
}

func grey(i int) color.Gray { return color.Gray{Y: uint8(50 * (i + 1))} }

func (f *fakeDisplays) Count() int { return f.n }
func (f *fakeDisplays) Bounds(i int) image.Rectangle {
	return image.Rect(i*1000, 0, i*1000+(i+1)*10, (i+1)*10)
}
func (f *fakeDisplays) Capture(i int) (image.Image, error) {
	if f.order != nil {
		*f.order = append(*f.order, "capture")
	}
	size := (i + 1) * 10
	img := image.NewGray(image.Rect(0, 0, size, size))
	for p := range img.Pix {
		img.Pix[p] = grey(i).Y
	}
	return img, nil
}

type fakeSelector struct {
	sel    Selection
	err    error
	shots  []Shot
	order  *[]string
	called bool
}

func (f *fakeSelector) Select(_ context.Context, shots []Shot) (Selection, error) {
	f.called, f.shots = true, shots
	if f.order != nil {
		*f.order = append(*f.order, "select")
	}
	return f.sel, f.err
}

// fakeDecoder reports what it was given.
type fakeDecoder struct {
	text string
	err  error
	got  image.Image
}

func (f *fakeDecoder) Decode(img image.Image) (string, error) {
	f.got = img
	return f.text, f.err
}

type fakeConcealer struct{ order *[]string }

func (f fakeConcealer) Hide() { *f.order = append(*f.order, "hide") }
func (f fakeConcealer) Show() { *f.order = append(*f.order, "show") }

func TestScanHidesWindowUntilSelectionIsDone(t *testing.T) {
	var order []string
	sel := &fakeSelector{sel: Selection{Monitor: 1, Area: image.Rect(2, 3, 12, 13)}, order: &order}
	dec := &fakeDecoder{text: "QR-TEXT"}
	s := NewService(&fakeDisplays{n: 2, order: &order}, sel, dec, fakeConcealer{order: &order})
	s.settle = 0

	res, err := s.Scan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if res.Text != "QR-TEXT" || res.Source != "显示器 2 选区" {
		t.Errorf("Result = %+v", res)
	}
	// Every monitor is frozen while the window is hidden, and the window only
	// comes back once the user has chosen.
	want := []string{"hide", "capture", "capture", "select", "show"}
	if !equal(order, want) {
		t.Errorf("order = %v, want %v", order, want)
	}
	if len(sel.shots) != 2 || sel.shots[1].Bounds != (image.Rect(1000, 0, 1020, 20)) {
		t.Errorf("selector got shots %+v", sel.shots)
	}
}

func TestScanDecodesOnlyTheSelectedArea(t *testing.T) {
	sel := &fakeSelector{sel: Selection{Monitor: 1, Area: image.Rect(4, 4, 14, 14)}}
	dec := &fakeDecoder{text: "X"}
	s := NewService(&fakeDisplays{n: 2}, sel, dec, nil)

	if _, err := s.Scan(context.Background()); err != nil {
		t.Fatal(err)
	}
	b := dec.got.Bounds()
	margin := 12
	if b.Dx() != 10+2*margin || b.Dy() != 10+2*margin {
		t.Fatalf("decoded image is %v, want the 10x10 area plus a %dpx margin", b, margin)
	}
	// The area comes from monitor 2 (grey 100) and the margin takes its colour.
	for _, p := range []image.Point{{0, 0}, {margin, margin}, {margin + 9, margin + 9}} {
		if got := color.GrayModel.Convert(dec.got.At(p.X, p.Y)).(color.Gray); got != grey(1) {
			t.Errorf("pixel %v = %v, want %v", p, got, grey(1))
		}
	}
	if img, ok := s.LastImage(); !ok || img.Bounds() != b {
		t.Error("the preview should be the decoded area")
	}
}

func TestScanKeepsAreaWhenNoQRCode(t *testing.T) {
	notFound := errors.New("none")
	sel := &fakeSelector{sel: Selection{Monitor: 0, Area: image.Rect(0, 0, 10, 10)}}
	s := NewService(&fakeDisplays{n: 1}, sel, &fakeDecoder{err: notFound}, nil)

	if _, err := s.Scan(context.Background()); !errors.Is(err, notFound) {
		t.Fatalf("error = %v, want %v", err, notFound)
	}
	if _, ok := s.LastImage(); !ok {
		t.Error("the marked area should be kept for the preview")
	}
}

func TestScanCancelled(t *testing.T) {
	var order []string
	dec := &fakeDecoder{}
	s := NewService(&fakeDisplays{n: 1}, &fakeSelector{err: ErrCancelled}, dec, fakeConcealer{order: &order})
	s.settle = 0

	if _, err := s.Scan(context.Background()); !errors.Is(err, ErrCancelled) {
		t.Fatalf("error = %v, want ErrCancelled", err)
	}
	if dec.got != nil {
		t.Error("nothing should be decoded after a cancel")
	}
	if want := []string{"hide", "show"}; !equal(order, want) {
		t.Errorf("window calls = %v, want %v (it must always come back)", order, want)
	}
}

func TestScanRejectsBadSelections(t *testing.T) {
	tests := []struct {
		name string
		sel  Selection
	}{
		{"unknown monitor", Selection{Monitor: 5, Area: image.Rect(0, 0, 5, 5)}},
		{"negative monitor", Selection{Monitor: -1, Area: image.Rect(0, 0, 5, 5)}},
		{"outside the screen", Selection{Monitor: 0, Area: image.Rect(500, 500, 600, 600)}},
		{"empty", Selection{Monitor: 0, Area: image.Rect(3, 3, 3, 3)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := NewService(&fakeDisplays{n: 1}, &fakeSelector{sel: tt.sel}, &fakeDecoder{}, nil)
			if _, err := s.Scan(context.Background()); err == nil {
				t.Error("expected an error")
			}
		})
	}
}

func TestScanWithoutDisplays(t *testing.T) {
	sel := &fakeSelector{}
	s := NewService(&fakeDisplays{n: 0}, sel, &fakeDecoder{}, nil)
	if _, err := s.Scan(context.Background()); err == nil {
		t.Error("expected an error when there is no monitor")
	}
	if sel.called {
		t.Error("there is nothing to select on")
	}
}

func TestCropWithMarginClampsToImage(t *testing.T) {
	img := image.NewGray(image.Rect(0, 0, 20, 20))
	// Area hangs over the right edge; only the 5 visible columns are copied.
	out, err := cropWithMargin(img, image.Rect(15, 0, 40, 10))
	if err != nil {
		t.Fatal(err)
	}
	margin := 12
	if got := out.Bounds(); got.Dx() != 5+2*margin || got.Dy() != 10+2*margin {
		t.Errorf("bounds = %v", got)
	}
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
