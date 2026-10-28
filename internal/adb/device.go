package adb

import (
	"bufio"
	"bytes"
	"strings"
)

// stateOnline is the state adb reports for a usable, authorised device.
const stateOnline = "device"

// Device is one entry of `adb devices -l`.
type Device struct {
	Serial  string
	State   string // device, offline, unauthorized, ...
	Model   string
	Product string
}

// Ready reports whether commands can be sent to the device.
func (d Device) Ready() bool { return d.State == stateOnline }

// Label is a human readable description for selection lists.
func (d Device) Label() string {
	name := d.Model
	if name == "" {
		name = d.Product
	}
	label := d.Serial
	if name != "" {
		label = name + " · " + d.Serial
	}
	if !d.Ready() {
		label += " (" + d.State + ")"
	}
	return label
}

// parseDevices parses the output of `adb devices -l`.
//
//	List of devices attached
//	192.168.6.141:5555     device product:F68V1_0 model:F68V1_0 transport_id:1
//	70417a1d               unauthorized transport_id:2
func parseDevices(out []byte) []Device {
	var devices []Device
	sc := bufio.NewScanner(bytes.NewReader(out))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		// Skip the header and the "* daemon ..." chatter adb prints on start.
		if line == "" || strings.HasPrefix(line, "List of devices") || strings.HasPrefix(line, "*") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		d := Device{Serial: fields[0], State: fields[1]}
		if d.State == "no" { // "no permissions; see [...]"
			d.State = "no permissions"
		}
		for _, f := range fields[2:] {
			key, value, ok := strings.Cut(f, ":")
			if !ok {
				continue
			}
			switch key {
			case "model":
				d.Model = value
			case "product":
				d.Product = value
			}
		}
		devices = append(devices, d)
	}
	return devices
}
