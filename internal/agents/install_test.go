package agents

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"starafter/internal/testkit"
	"strings"
	"testing"
)

func sandbox(t *testing.T) Options {
	t.Helper()
	for _, env := range []string{"CODEX_HOME", "DSH_HOME", "CLAUDE_CONFIG_DIR"} {
		t.Setenv(env, "")
	}
	dir := testkit.Dir(t)
	exe := filepath.Join(dir, "original")
	if err := os.WriteFile(exe, []byte("test executable"), 0700); err != nil {
		t.Fatal(err)
	}
	return Options{Home: filepath.Join(dir, "test home 中文"), Executable: exe, Agents: "all"}
}
func put(t *testing.T, o Options, path, body string) {
	t.Helper()
	path = filepath.Join(o.Home, path)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
}
func get(t *testing.T, o Options, path string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(o.Home, path))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}
func applyOK(t *testing.T, o Options) string {
	t.Helper()
	var b bytes.Buffer
	if err := o.Run(t.Context(), &b); err != nil {
		t.Fatal(err)
	}
	return b.String()
}
func missing(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unexpected %s (%v)", path, err)
	}
}

func TestPreviewAndRoundTrip(t *testing.T) {
	o := sandbox(t)
	o.DryRun = true
	if v := applyOK(t, o); !strings.Contains(v, "dsh, antigravity, codex") || !strings.Contains(v, "Preview") {
		t.Fatal(v)
	}
	missing(t, o.Home)
	o.DryRun = false
	const toml = "# important comment\n[features]\nfoo = true\n"
	put(t, o, ".codex/config.toml", toml)
	put(t, o, ".gemini/config/mcp_config.json", "")
	put(t, o, ".claude/settings.json", `{"hooks":{"UserPromptSubmit":[{"hooks":[{"command":"keep","type":"command"}]}]},"n":9007199254740995}`)
	put(t, o, ".cursor/mcp.json", `{"mcpServers":{"thirdParty":{"command":"untouched"}}}`)
	applyOK(t, o)
	for _, dir := range []string{".agents", ".dsh", ".gemini/config", ".claude", ".gemini", ".cursor", ".config/opencode"} {
		raw := get(t, o, filepath.Join(dir, "skills", "starafter", "SKILL.md"))
		if !strings.Contains(raw, binary(o.Home)) || !strings.HasPrefix(raw, "---\nname: starafter") {
			t.Fatal(dir)
		}
	}
	if v := get(t, o, ".codex/config.toml"); !strings.HasPrefix(v, toml) || strings.Count(v, "[mcp_servers.starafter]") != 1 {
		t.Fatal(v)
	}
	for path, key := range map[string]string{".codex/hooks.json": "UserPromptSubmit", ".gemini/config/hooks.json": "PreInvocation", ".gemini/settings.json": "BeforeAgent", ".claude.json": "mcpServers", ".starafter/examples/dsh.cordis.yml": "@deepseek-ai/dsh-mcp-client"} {
		if raw := get(t, o, path); !strings.Contains(raw, key) {
			t.Fatal(path, raw)
		}
	}
	if v := applyOK(t, o); !strings.Contains(v, "up to date") {
		t.Fatal("not idempotent", v)
	}
	// An unrelated edit after installation must survive removal.
	path := ".cursor/mcp.json"
	put(t, o, path, strings.ReplaceAll(get(t, o, path), "untouched", "changed"))
	o.Remove = true
	applyOK(t, o)
	if raw := get(t, o, path); strings.Contains(raw, "starafter") || !strings.Contains(raw, "changed") {
		t.Fatal(raw)
	}
	if raw := get(t, o, ".claude/settings.json"); strings.Contains(raw, "starafter") || !strings.Contains(raw, "keep") || !strings.Contains(raw, "9007199254740995") {
		t.Fatal(raw)
	}
	if v := get(t, o, ".codex/config.toml"); v != toml {
		t.Fatal(v)
	}
	if v := get(t, o, ".gemini/config/mcp_config.json"); v != "" {
		t.Fatal(v)
	}
	missing(t, binary(o.Home))
	missing(t, filepath.Join(o.Home, ".dsh", "skills", "starafter", "SKILL.md"))
	applyOK(t, o)
}

func TestRejectConflictsBeforeAnyWrite(t *testing.T) {
	for path, body := range map[string]string{
		".cursor/mcp.json":                  `{"mcpServers":{"starafter":{"command":"not mine"}}}`,
		".claude/settings.json":             `{"n":2,"n":3}`,
		".codex/config.toml":                "[mcp_servers.starafter]\ncommand='mine'\n",
		".gemini/settings.json":             "{not json}",
		".agents/skills/starafter/SKILL.md": "custom skill",
	} {
		t.Run(path, func(t *testing.T) {
			o := sandbox(t)
			put(t, o, path, body)
			if err := o.Run(t.Context(), io.Discard); err == nil {
				t.Fatal("overwrote existing setup")
			}
			missing(t, binary(o.Home))
			missing(t, filepath.Join(o.Home, ".dsh", "skills", "starafter", "SKILL.md"))
			if get(t, o, path) != body {
				t.Fatal("changed original file")
			}
		})
	}
}
func TestSafeUpdate(t *testing.T) {
	o := sandbox(t)
	o.Agents = "codex,dsh"
	o.SkillsOnly = true
	put(t, o, ".codex/config.toml", "malformed!")
	applyOK(t, o)
	missing(t, filepath.Join(o.Home, ".codex", "hooks.json"))
	if get(t, o, ".codex/config.toml") != "malformed!" {
		t.Fatal("modified settings")
	}
	if err := os.WriteFile(o.Executable, []byte("version 2"), 0700); err != nil {
		t.Fatal(err)
	}
	applyOK(t, o)
	if b, _ := os.ReadFile(binary(o.Home)); string(b) != "version 2" {
		t.Fatal("old binary")
	}
	put(t, o, ".dsh/skills/starafter/SKILL.md", "my edits")
	o.Remove = true
	if err := o.Run(t.Context(), io.Discard); !errors.Is(err, conflict) {
		t.Fatal(err)
	}
	if raw := get(t, o, ".dsh/skills/starafter/SKILL.md"); raw != "my edits" {
		t.Fatal(raw)
	}
}
func TestDetect(t *testing.T) {
	o := sandbox(t)
	o.Agents = "auto"
	t.Setenv("PATH", testkit.Dir(t))
	put(t, o, ".dsh/settings.json", "{}")
	put(t, o, ".gemini/antigravity/config.json", "{}")
	if v := applyOK(t, o); !strings.Contains(v, "dsh, antigravity") {
		t.Fatal(v)
	}
	missing(t, filepath.Join(o.Home, ".codex", "config.toml"))
}
