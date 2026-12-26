package agents

import (
	"context"
	"golang.org/x/sys/windows/registry"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
)

func cmdHook(ctx context.Context, line string) *exec.Cmd {
	c := exec.CommandContext(ctx, filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe"))
	c.SysProcAttr = &syscall.SysProcAttr{CmdLine: `cmd.exe /d /s /c "` + line + `"`, HideWindow: true}
	return c
}
func desktopDSH() string { path, _ := desktopInfo("dsh"); return path }
func desktopInfo(id string) (string, string) {
	label := map[string]string{"dsh": "DeepSeek Harness", "antigravity": "Antigravity", "cursor": "Cursor", "opencode": "OpenCode"}[id]
	if label == "" {
		return "", ""
	}
	k, e := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Uninstall`, registry.READ)
	if e != nil {
		return "", ""
	}
	defer k.Close()
	names, _ := k.ReadSubKeyNames(-1)
	for _, n := range names {
		item, e := registry.OpenKey(k, n, registry.QUERY_VALUE)
		if e != nil {
			continue
		}
		name, _, _ := item.GetStringValue("DisplayName")
		dir, _, _ := item.GetStringValue("InstallLocation")
		v, _, _ := item.GetStringValue("DisplayVersion")
		item.Close()
		if name != label && !strings.HasPrefix(name, label+" ") {
			continue
		}
		v = regexp.MustCompile(`\b[0-9]+\.[0-9]+\.[0-9]+(?:-[0-9A-Za-z.-]+)?`).FindString(v)
		if id == "dsh" && filepath.IsAbs(dir) {
			p := filepath.Join(dir, "resources", "runtime", "cli", "bin", "dsh.cmd")
			if _, e = os.Stat(p); e == nil {
				return p, v
			}
		}
		return "", v
	}
	return "", ""
}
