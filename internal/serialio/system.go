package serialio

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"

	"go.bug.st/serial"
	"go.bug.st/serial/enumerator"
)

// System implements Lister and Writer on top of the operating system's
// serial drivers.
type System struct{}

var (
	_ Lister = System{}
	_ Writer = System{}
)

// List implements Lister. Descriptions are best effort: when detailed
// enumeration is unavailable the plain port names are still returned.
func (System) List() ([]Port, error) {
	names, err := serial.GetPortsList()
	if err != nil {
		return nil, fmt.Errorf("枚举串口失败: %w", err)
	}

	descriptions := map[string]string{}
	if details, err := enumerator.GetDetailedPortsList(); err == nil {
		for _, d := range details {
			descriptions[d.Name] = d.Product
		}
	}

	ports := make([]Port, 0, len(names))
	for _, name := range names {
		ports = append(ports, Port{Name: name, Description: descriptions[name]})
	}
	sort.Slice(ports, func(i, j int) bool { return naturalLess(ports[i].Name, ports[j].Name) })
	return ports, nil
}

// Write implements Writer. The port is opened per call so a cable that was
// unplugged in between never leaves a stale handle behind.
func (System) Write(ctx context.Context, cfg Config, data []byte) error {
	if cfg.Port == "" {
		return errors.New("未选择串口")
	}
	if cfg.BaudRate <= 0 {
		return fmt.Errorf("无效的波特率: %d", cfg.BaudRate)
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	port, err := serial.Open(cfg.Port, &serial.Mode{
		BaudRate: cfg.BaudRate,
		DataBits: 8,
		Parity:   serial.NoParity,
		StopBits: serial.OneStopBit,
	})
	if err != nil {
		return fmt.Errorf("打开串口 %s 失败: %w", cfg.Port, err)
	}
	defer port.Close()

	if _, err := port.Write(data); err != nil {
		return fmt.Errorf("写入串口 %s 失败: %w", cfg.Port, err)
	}
	// Drain so Close does not discard bytes still queued in the driver.
	if err := port.Drain(); err != nil {
		return fmt.Errorf("等待串口 %s 发送完成失败: %w", cfg.Port, err)
	}
	return nil
}

// naturalLess orders COM2 before COM10: names are compared by their text
// prefix first and by their trailing number second.
func naturalLess(a, b string) bool {
	prefixA, numA := splitTrailingNumber(a)
	prefixB, numB := splitTrailingNumber(b)
	if prefixA != prefixB {
		return prefixA < prefixB
	}
	return numA < numB
}

func splitTrailingNumber(s string) (prefix string, n int) {
	i := len(s)
	for i > 0 && s[i-1] >= '0' && s[i-1] <= '9' {
		i--
	}
	n, _ = strconv.Atoi(s[i:])
	return s[:i], n
}
