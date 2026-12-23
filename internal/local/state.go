package local

import (
	"context"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode/utf16"
)

// WSL and Windows can share consent state without sharing credentials.
// Use only the current user's actual Windows profile, never guess a username.
func StateDir(home string) string {
	if dir := os.Getenv("STARAFTER_STATE_DIR"); filepath.IsAbs(dir) {
		return filepath.Clean(dir)
	}
	if runtime.GOOS == "linux" && os.Getenv("WSL_DISTRO_NAME") != "" {
		if host := windowsHome(); host != "" {
			home = host
		}
	}
	return filepath.Join(home, ".starafter", "state")
}
func windowsHome() string {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	b, err := exec.CommandContext(ctx, "/mnt/c/Windows/System32/cmd.exe", "/d", "/u", "/c", "echo %USERPROFILE%").Output()
	if err != nil || len(b)%2 != 0 {
		return ""
	}
	u := make([]uint16, len(b)/2)
	for i := range u {
		u[i] = binary.LittleEndian.Uint16(b[2*i:])
	}
	win := strings.TrimSpace(string(utf16.Decode(u)))
	b, err = exec.CommandContext(ctx, "/usr/bin/wslpath", "-u", win).Output()
	dir := strings.TrimSpace(string(b))
	if err != nil || !filepath.IsAbs(dir) || dir == "/" {
		return ""
	}
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return ""
	}
	return dir
}
