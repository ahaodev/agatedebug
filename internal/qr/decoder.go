// Package qr finds and decodes QR codes in images.
package qr

import (
	"errors"
	"fmt"
	"image"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
)

// ErrNotFound is returned when the image holds no decodable QR code.
var ErrNotFound = errors.New("图像中未识别到二维码")

// Decoder extracts the text of a QR code from an image.
type Decoder interface {
	Decode(img image.Image) (string, error)
}

// ZXingDecoder is the Decoder backed by the pure Go port of ZXing.
type ZXingDecoder struct{}

var _ Decoder = ZXingDecoder{}

// Decode implements Decoder.
//
// Screenshots are not clean scans, so several attempts are made: both
// binarisers (local contrast copes with gradients, global with flat UI) and
// the inverted image for light-on-dark codes.
func (ZXingDecoder) Decode(img image.Image) (string, error) {
	hints := map[gozxing.DecodeHintType]any{
		gozxing.DecodeHintType_TRY_HARDER:    true,
		gozxing.DecodeHintType_CHARACTER_SET: "UTF-8",
	}

	normal := gozxing.NewLuminanceSourceFromImage(img)
	sources := []gozxing.LuminanceSource{normal, gozxing.NewInvertedLuminanceSource(normal)}
	binarizers := []func(gozxing.LuminanceSource) gozxing.Binarizer{
		gozxing.NewHybridBinarizer,
		gozxing.NewGlobalHistgramBinarizer,
	}

	for _, src := range sources {
		for _, binarize := range binarizers {
			bitmap, err := gozxing.NewBinaryBitmap(binarize(src))
			if err != nil {
				return "", fmt.Errorf("准备二维码识别失败: %w", err)
			}
			// A new reader per attempt: it keeps no state worth sharing.
			result, err := qrcode.NewQRCodeReader().Decode(bitmap, hints)
			if err == nil {
				return result.GetText(), nil
			}
		}
	}
	return "", ErrNotFound
}
