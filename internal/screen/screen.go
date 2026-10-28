// Package screen captures the desktop.
package screen

import (
	"fmt"
	"image"

	"github.com/kbinani/screenshot"
)

// Grabber captures the monitors attached to this computer.
type Grabber struct{}

// Count returns the number of active monitors.
func (Grabber) Count() int { return screenshot.NumActiveDisplays() }

// Bounds returns the monitor's rectangle on the virtual desktop, in pixels.
func (Grabber) Bounds(index int) image.Rectangle { return screenshot.GetDisplayBounds(index) }

// Capture grabs the full contents of the monitor with the given index.
func (Grabber) Capture(index int) (image.Image, error) {
	if index < 0 || index >= screenshot.NumActiveDisplays() {
		return nil, fmt.Errorf("显示器 %d 不存在", index+1)
	}
	img, err := screenshot.CaptureDisplay(index)
	if err != nil {
		return nil, fmt.Errorf("截取显示器 %d 失败: %w", index+1, err)
	}
	return img, nil
}
