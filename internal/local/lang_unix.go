//go:build !windows

package local

import (
	"os/exec"
	"runtime"
	"strings"
)

func nativeLang() string {
	if runtime.GOOS == "darwin" {
		b, _ := exec.Command("/usr/bin/defaults", "read", "-g", "AppleLocale").Output()
		return strings.TrimSpace(string(b))
	}
	return "en"
}
