package web

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"ugate-dev-desktop/internal/serialio"
)

// portView feeds the serial port picker fragment.
type portView struct {
	Ports    []serialio.Port
	Selected string
	Error    string
}

// handleSerialPorts renders the port <select>. The current choice arrives as
// ?port= so a refresh does not reset it.
func (s *Server) handleSerialPorts(w http.ResponseWriter, r *http.Request) {
	ports, err := s.serial.List()
	if err != nil {
		s.log.Warn("list serial ports", "err", err)
		s.render(w, http.StatusBadGateway, "ports", portView{Error: err.Error()}, nil)
		return
	}

	selected := r.URL.Query().Get("port")
	if !hasPort(ports, selected) {
		selected = ""
		if len(ports) == 1 {
			selected = ports[0].Name
		}
	}
	s.render(w, http.StatusOK, "ports", portView{Ports: ports, Selected: selected}, nil)
}

func hasPort(ports []serialio.Port, name string) bool {
	for _, p := range ports {
		if p.Name == name {
			return true
		}
	}
	return false
}

// handleSerialSend writes the configured signal to the selected port.
func (s *Server) handleSerialSend(w http.ResponseWriter, r *http.Request) {
	const scope = "串口"
	if err := r.ParseForm(); err != nil {
		s.renderStatus(w, http.StatusBadRequest, scope, errStatus(err))
		return
	}

	cfg := serialio.Config{Port: r.PostFormValue("port")}
	if cfg.Port == "" {
		s.renderStatus(w, http.StatusUnprocessableEntity, scope, errStatus(errors.New("请先选择串口")))
		return
	}
	baud, err := strconv.Atoi(r.PostFormValue("baud"))
	if err != nil || baud <= 0 {
		s.renderStatus(w, http.StatusUnprocessableEntity, scope, errStatus(errors.New("波特率必须是正整数")))
		return
	}
	cfg.BaudRate = baud

	data, err := serialio.EncodePayload(
		r.PostFormValue("payload"),
		serialio.Encoding(r.PostFormValue("encoding")),
		serialio.LineEnding(r.PostFormValue("ending")),
	)
	if err != nil {
		s.renderStatus(w, http.StatusUnprocessableEntity, scope, errStatus(err))
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), serialTimeout)
	defer cancel()

	if err := s.serial.Write(ctx, cfg, data); err != nil {
		s.log.Warn("write serial", "port", cfg.Port, "err", err)
		s.renderStatus(w, http.StatusBadGateway, scope, errStatus(err))
		return
	}
	s.renderStatus(w, http.StatusOK, scope, okStatus("已向 %s (%d bps) 发送 %d 字节: % X", cfg.Port, cfg.BaudRate, len(data), data))
}
