package qr

import (
	"errors"
	"image"
	"image/color"
	"image/draw"
	"testing"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
)

// render draws a QR code for text on a larger canvas, like a code shown in a
// window on a desktop screenshot.
func render(t *testing.T, text string, size int, fg, bg color.Color) image.Image {
	t.Helper()
	matrix, err := qrcode.NewQRCodeWriter().EncodeWithoutHint(text, gozxing.BarcodeFormat_QR_CODE, size, size)
	if err != nil {
		t.Fatal(err)
	}
	canvas := image.NewRGBA(image.Rect(0, 0, size*3, size*2))
	draw.Draw(canvas, canvas.Bounds(), image.NewUniform(bg), image.Point{}, draw.Src)
	for y := 0; y < matrix.GetHeight(); y++ {
		for x := 0; x < matrix.GetWidth(); x++ {
			if matrix.Get(x, y) {
				canvas.Set(size+x, size/2+y, fg)
			}
		}
	}
	return canvas
}

func TestZXingDecoder(t *testing.T) {
	var d Decoder = ZXingDecoder{}
	black, white := color.Black, color.White

	tests := []struct {
		name string
		img  image.Image
		want string
	}{
		{"plain ascii", render(t, "SN20240601-0042", 300, black, white), "SN20240601-0042"},
		{"url with symbols", render(t, "https://x.io/a?b=1&c=2", 300, black, white), "https://x.io/a?b=1&c=2"},
		{"light on dark", render(t, "INVERTED", 300, white, black), "INVERTED"},
		{"utf-8", render(t, "设备-001", 300, black, white), "设备-001"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := d.Decode(tt.img)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("Decode() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestZXingDecoderNotFound(t *testing.T) {
	blank := image.NewRGBA(image.Rect(0, 0, 200, 200))
	draw.Draw(blank, blank.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)

	_, err := ZXingDecoder{}.Decode(blank)
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("error = %v, want ErrNotFound", err)
	}
}
