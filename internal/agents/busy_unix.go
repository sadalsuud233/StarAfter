//go:build !windows

package agents

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"time"
)

func inUse(path string) bool {
	if runtime.GOOS == "darwin" {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		out, e := exec.CommandContext(ctx, "/usr/sbin/lsof", "-nP", "-t", "--", path).CombinedOutput()
		x, ok := e.(*exec.ExitError)
		return !ok || x.ExitCode() != 1 || len(out) != 0
	}
	// Linux returns ETXTBSY for a running executable. Never truncate or write.
	f, e := os.OpenFile(path, os.O_WRONLY, 0)
	if e != nil {
		return true
	}
	return f.Close() != nil
}
