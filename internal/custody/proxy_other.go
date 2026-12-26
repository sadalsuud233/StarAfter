//go:build !windows

package custody

import (
	"os"
	"runtime"
	"strings"
)

// On Unix the caller has checked both IFF_UP and IFF_RUNNING.
func confirmedDown(_ int) bool { return true }

func systemProxy() proxyState {
	if runtime.GOOS == "darwin" {
		b, e := run("/usr/sbin/scutil", "--proxy")
		if e != nil || !strings.Contains(string(b), "<dictionary>") {
			return proxyUnknown
		}
		if strings.Contains(string(b), "Enable : 1") {
			return proxyEnabled
		}
		return proxyClear
	}
	if strings.Contains(strings.ToLower(os.Getenv("XDG_CURRENT_DESKTOP")), "gnome") {
		out, e := run("/usr/bin/gsettings", "get", "org.gnome.system.proxy", "mode")
		if e != nil {
			return proxyUnknown
		}
		switch strings.TrimSpace(string(out)) {
		case "'none'":
			return proxyClear
		case "'manual'":
			return proxyEnabled
		case "'auto'":
			return proxyScript
		default:
			return proxyUnknown
		}
	}
	if runtime.GOOS == "linux" {
		return proxyNotApplicable
	}
	return proxyUnknown
}
