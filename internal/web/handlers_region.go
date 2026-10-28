package web

import (
	"errors"
	"image/png"
	"net/http"
	"strconv"

	"image"

	"ugate-dev-desktop/internal/overlay"
)

// regionView feeds the full-screen selection overlay.
type regionView struct {
	Monitor int
}

// handleRegion serves the page shown in an overlay window.
func (s *Server) handleRegion(w http.ResponseWriter, r *http.Request) {
	monitor, err := strconv.Atoi(r.URL.Query().Get("monitor"))
	if err != nil {
		http.Error(w, "invalid monitor", http.StatusBadRequest)
		return
	}
	s.render(w, http.StatusOK, "region", regionView{Monitor: monitor}, nil)
}

// handleRegionShot serves the frozen screenshot of one monitor.
func (s *Server) handleRegionShot(w http.ResponseWriter, r *http.Request) {
	monitor, err := strconv.Atoi(r.URL.Query().Get("monitor"))
	if err != nil {
		http.Error(w, "invalid monitor", http.StatusBadRequest)
		return
	}
	img, ok := s.regions.Shot(monitor)
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store")
	// Speed over size: this is a local transfer of a full-screen image.
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(w, img); err != nil {
		s.log.Warn("encode region shot", "err", err)
	}
}

// handleRegionSubmit receives the marked area, in pixels of the screenshot.
func (s *Server) handleRegionSubmit(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	var v [5]int
	for i, key := range []string{"monitor", "x", "y", "w", "h"} {
		n, err := strconv.Atoi(r.PostFormValue(key))
		if err != nil {
			http.Error(w, "invalid "+key, http.StatusBadRequest)
			return
		}
		v[i] = n
	}
	area := image.Rect(v[1], v[2], v[1]+v[3], v[2]+v[4])

	switch err := s.regions.Submit(v[0], area); {
	case err == nil:
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, overlay.ErrTooSmall):
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
	case errors.Is(err, overlay.ErrNoSession):
		http.Error(w, err.Error(), http.StatusConflict)
	default:
		http.Error(w, err.Error(), http.StatusBadRequest)
	}
}

// handleRegionCancel dismisses the selection.
func (s *Server) handleRegionCancel(w http.ResponseWriter, _ *http.Request) {
	s.regions.Cancel()
	w.WriteHeader(http.StatusNoContent)
}
