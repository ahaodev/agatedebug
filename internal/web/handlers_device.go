package web

import (
	"context"
	"errors"
	"net/http"

	"ugate-dev-desktop/internal/adb"
)

// deviceView feeds the device picker fragment.
type deviceView struct {
	Devices  []adb.Device
	Selected string
	Error    string
}

// handleDevices renders the device <select>. The current choice arrives as
// ?serial= so a refresh does not reset it.
func (s *Server) handleDevices(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), adbTimeout)
	defer cancel()

	devices, err := s.devices.Devices(ctx)
	if err != nil {
		s.log.Warn("list devices", "err", err)
		s.render(w, http.StatusBadGateway, "devices", deviceView{Error: err.Error()}, nil)
		return
	}
	s.render(w, http.StatusOK, "devices", deviceView{
		Devices:  devices,
		Selected: pickDevice(devices, r.URL.Query().Get("serial")),
	}, nil)
}

// pickDevice keeps the current selection while that device is still usable,
// and otherwise auto-selects the only usable device, if there is exactly one.
func pickDevice(devices []adb.Device, current string) string {
	var ready []string
	for _, d := range devices {
		if !d.Ready() {
			continue
		}
		if d.Serial == current {
			return current
		}
		ready = append(ready, d.Serial)
	}
	if len(ready) == 1 {
		return ready[0]
	}
	return ""
}

// sendToDevice types text on the selected device, finishing with Enter.
func (s *Server) sendToDevice(ctx context.Context, serial, text string) (int, status) {
	if serial == "" {
		return http.StatusUnprocessableEntity, errStatus(errors.New("请先选择设备"))
	}
	if text == "" {
		return http.StatusUnprocessableEntity, errStatus(errors.New("没有可发送的内容"))
	}

	ctx, cancel := context.WithTimeout(ctx, adbTimeout)
	defer cancel()

	if err := s.devices.SendLine(ctx, serial, text); err != nil {
		s.log.Warn("send to device", "serial", serial, "err", err)
		code := http.StatusBadGateway
		if errors.Is(err, adb.ErrUnsupportedText) {
			code = http.StatusUnprocessableEntity
		}
		return code, errStatus(err)
	}
	return http.StatusOK, okStatus("已发送到 %s: %s ⏎", serial, text)
}
