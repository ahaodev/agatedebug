package web

import (
	"context"
	"errors"
	"image/png"
	"net/http"
	"time"

	"ugate-dev-desktop/internal/qr"
	"ugate-dev-desktop/internal/scan"
)

// scanView feeds the scan result fragment.
type scanView struct {
	Text     string // decoded text, empty when nothing was found
	Source   string
	HasImage bool
	Stamp    int64 // cache buster for the preview image
	Status   status
}

// handleScan lets the user mark an area on the screen, decodes the QR code in
// it and, when asked, types it on the device right away. The request stays open
// while the user is marking the area.
func (s *Server) handleScan(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		s.renderStatus(w, http.StatusBadRequest, "二维码", errStatus(err))
		return
	}
	serial := r.PostFormValue("serial")
	autoSend := r.PostFormValue("auto_send") != ""

	ctx, cancel := context.WithTimeout(r.Context(), scanTimeout)
	defer cancel()

	res, err := s.scanner.Scan(ctx)
	if err != nil {
		code := http.StatusBadGateway
		view := scanView{Status: errStatus(err)}
		switch {
		case errors.Is(err, scan.ErrCancelled):
			// Backing out is not a failure; there is nothing to show but a note.
			s.render(w, http.StatusOK, "scan-result", view, &logEntry{Scope: "二维码", Message: err.Error()})
			return
		case errors.Is(err, context.DeadlineExceeded):
			view.Status = errStatus(errors.New("框选超时,请重新操作"))
		case errors.Is(err, qr.ErrNotFound):
			// The picture is still worth showing: it tells the user what was
			// looked at.
			code = http.StatusUnprocessableEntity
			view.HasImage = true
			view.Stamp = time.Now().UnixNano()
			view.Status = errStatus(errors.New("选区内未识别到二维码,请重新框选"))
		}
		s.log.Warn("scan", "err", err)
		s.render(w, code, "scan-result", view, &logEntry{Scope: "二维码", Message: view.Status.Message})
		return
	}

	view := scanView{
		Text:     res.Text,
		Source:   res.Source,
		HasImage: true,
		Stamp:    time.Now().UnixNano(),
		Status:   okStatus("识别成功 (%s): %s", res.Source, res.Text),
	}
	code := http.StatusOK
	if autoSend {
		sendCode, sent := s.sendToDevice(ctx, serial, res.Text)
		code = sendCode
		if sent.OK {
			view.Status.Message += " → " + sent.Message
		} else {
			view.Status = status{Message: "识别成功,但发送失败: " + sent.Message}
		}
	}
	s.render(w, code, "scan-result", view, &logEntry{Scope: "二维码", OK: view.Status.OK, Message: view.Status.Message})
}

// handleScanSend types the (possibly edited) recognised text on the device.
func (s *Server) handleScanSend(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		s.renderStatus(w, http.StatusBadRequest, "二维码", errStatus(err))
		return
	}
	code, st := s.sendToDevice(r.Context(), r.PostFormValue("serial"), r.PostFormValue("text"))
	s.renderStatus(w, code, "二维码", st)
}

// handleScanPreview serves the image of the last scan.
func (s *Server) handleScanPreview(w http.ResponseWriter, r *http.Request) {
	img, ok := s.scanner.LastImage()
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store")
	if err := png.Encode(w, img); err != nil {
		s.log.Warn("encode preview", "err", err)
	}
}
