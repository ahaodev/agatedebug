package adb

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// Runner executes the adb binary with the given arguments and returns its
// standard output. It is the only place that touches the operating system,
// which keeps Client testable with a fake.
type Runner interface {
	Run(ctx context.Context, args ...string) ([]byte, error)
}

// ExecRunner is the Runner backed by a real adb executable.
type ExecRunner struct {
	// Path is the adb executable; "adb" is resolved through PATH.
	Path string
}

// NewExecRunner returns a Runner that invokes the adb found at path.
// An empty path means "adb" from PATH.
func NewExecRunner(path string) ExecRunner {
	if path == "" {
		path = "adb"
	}
	return ExecRunner{Path: path}
}

// Run implements Runner. A non-zero exit status is reported as an error that
// carries adb's stderr, because that is where adb explains what went wrong.
func (r ExecRunner) Run(ctx context.Context, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, r.Path, args...)
	hideConsole(cmd)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return nil, fmt.Errorf("找不到 adb (%s),请安装 Android platform-tools 并加入 PATH: %w", r.Path, err)
		}
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, fmt.Errorf("adb %s: %w", args[0], ctxErr)
		}
		detail := strings.TrimSpace(stderr.String())
		if detail == "" {
			detail = strings.TrimSpace(stdout.String())
		}
		return nil, fmt.Errorf("adb %s: %w: %s", strings.Join(args, " "), err, detail)
	}
	return stdout.Bytes(), nil
}
