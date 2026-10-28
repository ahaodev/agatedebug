// Package serialio lists serial ports and writes signals to them.
package serialio

import "context"

// Port describes a serial port that can be opened.
type Port struct {
	Name        string // COM3, /dev/ttyUSB0
	Description string // product name when the OS knows it
}

// Label is a human readable description for selection lists.
func (p Port) Label() string {
	if p.Description == "" {
		return p.Name
	}
	return p.Name + " · " + p.Description
}

// Config is how a port is opened for one write. Framing is fixed to 8N1,
// which is what virtually all embedded debug consoles use.
type Config struct {
	Port     string
	BaudRate int
}

// Lister enumerates the serial ports currently present.
type Lister interface {
	List() ([]Port, error)
}

// Writer sends bytes to a serial port.
type Writer interface {
	Write(ctx context.Context, cfg Config, data []byte) error
}
