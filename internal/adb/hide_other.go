//go:build !windows

package adb

import "os/exec"

func hideConsole(*exec.Cmd) {}
