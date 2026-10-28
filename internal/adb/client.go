// Package adb talks to Android devices through the adb command line tool.
package adb

import (
	"context"
	"errors"
)

// Client issues adb commands through a Runner.
type Client struct {
	runner Runner
}

// NewClient returns a Client that executes commands with r.
func NewClient(r Runner) *Client { return &Client{runner: r} }

// Devices lists every device adb currently knows about, including those that
// are offline or unauthorised.
func (c *Client) Devices(ctx context.Context) ([]Device, error) {
	out, err := c.runner.Run(ctx, "devices", "-l")
	if err != nil {
		return nil, err
	}
	return parseDevices(out), nil
}

// SendLine types text on the device like an HID keyboard would and finishes
// with Enter, which is how barcode scanners deliver a scan.
func (c *Client) SendLine(ctx context.Context, serial, text string) error {
	if serial == "" {
		return errors.New("未选择设备")
	}
	// One shell invocation keeps text and Enter together; each `input` call
	// costs a JVM start on the device.
	script := "input keyevent " + keycodeEnter
	if text != "" {
		quoted, err := quoteInputText(text)
		if err != nil {
			return err
		}
		script = "input text " + quoted + " && " + script
	}
	_, err := c.runner.Run(ctx, "-s", serial, "shell", script)
	return err
}
