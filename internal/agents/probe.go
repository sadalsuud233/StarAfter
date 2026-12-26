package agents

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

func hookKind(kind string) bool {
	return kind == "gemini" || kind == "codex" || kind == "prompt" || kind == "antigravity"
}

func candidates(kind, path string) []string {
	plain, e := hookCommand(path)
	if e != nil {
		return nil
	}
	if runtime.GOOS != "windows" {
		return []string{plain}
	}
	if kind == "gemini" || kind == "codex" {
		return []string{"& " + plain, "& '" + strings.ReplaceAll(filepath.ToSlash(path), "'", "''") + "' hook", plain}
	}
	return []string{plain, "& " + plain}
}

// Only execute commands synthesized from the trusted executable path.
// Never copy commands from a user's config into a shell.
func hookOK(kind, path string, idx int) bool {
	opts := candidates(kind, path)
	if idx < 0 || idx >= len(opts) {
		return false
	}
	line := opts[idx]
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	var cmd *exec.Cmd
	if runtime.GOOS != "windows" {
		cmd = exec.CommandContext(ctx, "/bin/sh", "-c", line)
	} else if strings.HasPrefix(line, "& ") {
		shell, e := exec.LookPath("pwsh.exe")
		if e != nil {
			shell = "powershell.exe"
		}
		cmd = exec.CommandContext(ctx, shell, "-NoLogo", "-NoProfile", "-NonInteractive", "-Command", line)
	} else {
		cmd = cmdHook(ctx, line)
	}
	event := "UserPromptSubmit"
	if kind == "gemini" {
		event = "BeforeAgent"
	}
	payload := map[string]any{"hook_event_name": event, "prompt": "example/hello"}
	if kind == "antigravity" {
		payload = map[string]any{"hookEventName": "PreInvocation", "lastUserInput": "example/hello", "invocationNum": 0}
	}
	b, _ := json.Marshal(payload)
	cmd.Stdin = bytes.NewReader(b)
	cmd.WaitDelay = time.Second
	raw, e := cmd.Output()
	if e != nil || !json.Valid(raw) || !bytes.Contains(raw, []byte("StarAfter")) {
		return false
	}
	if kind == "antigravity" {
		return bytes.Contains(raw, []byte("injectSteps"))
	}
	return bytes.Contains(raw, []byte(event))
}

func mcpOK(exe string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "mcp")
	cmd.WaitDelay = time.Second
	in, e := cmd.StdinPipe()
	if e != nil {
		return false
	}
	out, e := cmd.StdoutPipe()
	if e != nil {
		return false
	}
	if cmd.Start() != nil {
		return false
	}
	defer func() { in.Close(); cmd.Wait() }()
	dec := json.NewDecoder(out)
	for i, line := range []string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"starafter-doctor","version":"1"}}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized","params":{}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}`} {
		if _, e = in.Write([]byte(line + "\n")); e != nil {
			return false
		}
		if i == 1 {
			continue
		}
		var r struct {
			ID     int
			Result json.RawMessage
		}
		if dec.Decode(&r) != nil || len(r.Result) == 0 {
			return false
		}
		if i == 2 {
			return r.ID == 2 && bytes.Contains(r.Result, []byte("starafter_report")) && bytes.Contains(r.Result, []byte("starafter_decide"))
		}
	}
	return false
}
func installed(home string) (manifest, error) {
	var m manifest
	b, e := localReadIndex(home)
	if e == nil {
		e = json.Unmarshal(b, &m)
	}
	if e == nil && (m.Version != 1 || m.Files == nil) {
		e = conflict
	}
	return m, e
}
func localReadIndex(home string) ([]byte, error) {
	return os.ReadFile(filepath.Join(home, ".starafter", "install.json"))
}
