package adb

import (
	"os/exec"
	"syscall"
)

// hideConsole keeps a GUI process from flashing a console window for every
// adb invocation.
func hideConsole(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: 0x08000000, // CREATE_NO_WINDOW
	}
}
