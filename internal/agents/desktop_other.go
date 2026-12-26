//go:build !windows

package agents

import (
	"context"
	"os/exec"
)

func cmdHook(ctx context.Context, line string) *exec.Cmd {
	return exec.CommandContext(ctx, "/bin/sh", "-c", line)
}
func desktopDSH() string                     { return "" }
func desktopInfo(id string) (string, string) { return "", "" }
