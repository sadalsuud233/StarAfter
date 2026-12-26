package agents

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"starafter/internal/local"
	"strings"
)

func hookFor(a string) string {
	if a == "claude" {
		return "prompt"
	}
	return a
}
func (o Options) checkBinary(before, next []byte) error {
	if o.Managed && o.Repair && before != nil && !bytes.Equal(before, next) {
		return errors.New("different binary: use upgrade / 程序版本不同，请使用升级命令")
	}
	return nil
}
func (o Options) register(log io.Writer, path string, raw []byte, kind, exe string, owned bool, old record) ([]byte, error) {
	if !o.Managed || !hookKind(kind) {
		return editJSON(raw, kind, exe, o.Remove, owned)
	}
	options := candidates(kind, exe)
	prev := old.Hook
	if old.Disabled && kind != "gemini" && o.Remove {
		return raw, nil
	}
	if old.Disabled && kind == "gemini" && o.Remove {
		return editJSON(raw, "mcp", exe, true, owned)
	}
	if owned && !old.Disabled && prev >= 0 && prev < len(options) {
		next, e := editWithHook(raw, kind, exe, true, true, options[prev])
		if e != nil && kind == "gemini" && runtime.GOOS == "windows" && old.Digest == digest(raw) && len(options) > 2 {
			next, e = editWithHook(raw, kind, exe, true, true, options[2])
		}
		if e != nil {
			if !o.Repair || o.Confirm == nil {
				return nil, e
			}
			next, e = o.manualEntry(raw, path, kind)
			if e != nil {
				return nil, e
			}
		}
		if o.Remove {
			return next, nil
		}
		raw = next
	}
	if o.Remove {
		return editJSON(raw, kind, exe, true, owned)
	}
	for i, cmd := range options {
		if i > 1 && (kind == "gemini" || kind == "codex") {
			break
		}
		if !o.DryRun && !hookOK(kind, o.Executable, i) {
			continue
		}
		o.probes[kind] = i
		return editWithHook(raw, kind, exe, false, owned, cmd)
	}
	o.degraded[kind] = true
	fmt.Fprintln(log, kind, o.Lang.Text("Hook probe failed. Using Skill and MCP. Check the shell and run doctor --fix.", "Hook 自检失败，保留 Skill 和 MCP。请检查 Shell 并运行 doctor --fix。"))
	if kind == "gemini" {
		return editJSON(raw, "mcp", exe, false, owned)
	}
	return raw, nil
}

func (o Options) manualEntry(raw []byte, path, kind string) ([]byte, error) {
	m, e := readJSON(raw)
	if e != nil {
		return nil, e
	}
	field := "starafter"
	if kind == "antigravity" {
		delete(m, "starafter")
	} else if kind == "mcp" {
		servers, e := nested(m, "mcpServers")
		if e != nil {
			return nil, e
		}
		delete(servers, "starafter")
		field = "mcpServers.starafter"
	} else {
		event := "UserPromptSubmit"
		if kind == "gemini" {
			event = "BeforeAgent"
		}
		h, e := nested(m, "hooks")
		if e != nil {
			return nil, e
		}
		rows, _ := h[event].([]any)
		var keep []any
		removed := 0
		for _, r := range rows {
			group, _ := r.(object)
			cmds, _ := group["hooks"].([]any)
			if len(cmds) == 1 {
				hook, _ := cmds[0].(object)
				s, _ := hook["command"].(string)
				if strings.Contains(strings.ToLower(s), "starafter") {
					removed++
					continue
				}
			}
			keep = append(keep, r)
		}
		if removed != 1 {
			return nil, conflict
		}
		if len(keep) == 0 {
			delete(h, event)
		} else {
			h[event] = keep
		}
		field = "hooks." + event + ".starafter"
	}
	if !o.Confirm(fmt.Sprintf("%s\n- %s (%s)\n+ %s %s", path, field, o.Lang.Text("edited, values hidden", "已编辑，原值已隐藏"), binary(o.Home), o.Lang.Text("managed entry, replace?", "受管条目，确认替换？"))) {
		return nil, conflict
	}
	return json.Marshal(m)
}

func (o Options) repairTOML(raw []byte, exe, path string) ([]byte, error) {
	text := string(raw)
	const start = "# >>> StarAfter MCP"
	const end = "# <<< StarAfter MCP"
	if strings.Count(text, start) != 1 || strings.Count(text, end) != 1 {
		return nil, conflict
	}
	i, j := strings.Index(text, start), strings.Index(text, end)
	if i >= j || strings.Count(text[i:j], "[mcp_servers.starafter]") != 1 {
		return nil, conflict
	}
	for _, line := range strings.Split(text[i:j], "\n") {
		line = strings.TrimSpace(line)
		if line != "" && line != start && line != "[mcp_servers.starafter]" && !strings.HasPrefix(line, "command = ") && !strings.HasPrefix(line, "args = ") {
			return nil, conflict
		}
	}
	if !o.Confirm(path + "\n- mcp_servers.starafter (edited)\n+ " + exe + " mcp " + o.Lang.Text("Replace this block?", "确认替换此配置块？")) {
		return nil, conflict
	}
	return editTOML([]byte(text[:i]+text[j+len(end):]), exe, false, false)
}

func undoAll(changes []change, reason error) error {
	for i := len(changes) - 1; i >= 0; i-- {
		c := changes[i]
		c.before, c.after = c.after, c.before
		reason = errors.Join(reason, apply(c))
	}
	return reason
}
func (o Options) validateChanges(changes []change) error {
	for _, c := range changes {
		actual, e := local.Read(c.path)
		if e != nil || !local.Same(actual, c.after) {
			return errors.New("post-write verification failed")
		}
	}
	exe := binary(o.Home)
	if !mcpOK(exe) {
		return errors.New("MCP self-test failed, rolling back / MCP 自检失败，正在回滚")
	}
	for kind, i := range o.probes {
		if !hookOK(kind, exe, i) {
			return fmt.Errorf("%s hook verification failed, rolling back / Hook 复检失败，正在回滚", kind)
		}
	}
	return nil
}
func (o Options) InstalledAgents() (string, error) {
	m, e := installed(o.Home)
	if e != nil {
		return "", e
	}
	var names []string
	for _, t := range targets(o.Home) {
		if m.Files[filepath.Join(t.skillDir, "starafter", "SKILL.md")].Kind == "skill" {
			if t.id == "generic" && len(names) > 0 && strings.Contains(","+strings.Join(names, ",")+",", ",codex,") {
				continue
			}
			if t.id == "codex" && m.Files[t.extra[0].path].Kind == "" {
				continue
			}
			names = append(names, t.id)
		}
	}
	if len(names) == 0 {
		return "", errors.New("no registered agent / 没有已登记的 Agent")
	}
	return strings.Join(names, ","), nil
}

func replace(c change) error {
	e := local.Atomic(c.path, c.after, c.mode)
	if e == nil || runtime.GOOS != "windows" || c.mode != 0755 || c.before == nil {
		return e
	}
	// Windows can deny overwriting a mapped image but permit renaming it.
	backup := c.path + "." + digest(c.before)[:16] + ".previous"
	if _, stat := os.Lstat(backup); !os.IsNotExist(stat) {
		return errors.New("previous executable in use / 请关闭占用程序后再试")
	}
	if os.Rename(c.path, backup) != nil {
		return errors.New("Windows executable busy. Close running agents and retry / 请关闭占用程序的 Agent 后重试")
	}
	if e = local.Atomic(c.path, c.after, c.mode); e != nil {
		return errors.Join(e, os.Rename(backup, c.path))
	}
	_ = os.Remove(backup)
	return nil
}
