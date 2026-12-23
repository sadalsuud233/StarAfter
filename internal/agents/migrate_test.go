package agents

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func oldProfile(t *testing.T, input string) (Options, string, string) {
	t.Helper()
	o := sandbox(t)
	o.Agents = "claude"
	dir := filepath.Join(o.Home, "claude-work")
	t.Setenv("CLAUDE_CONFIG_DIR", dir)
	current := filepath.Join(dir, ".claude.json")
	old := dir + ".json"
	if input != "" {
		put(t, o, "claude-work/.claude.json", input)
	}
	applyOK(t, o)
	if err := os.Rename(current, old); err != nil {
		t.Fatal(err)
	}
	var m manifest
	if err := json.Unmarshal([]byte(get(t, o, ".starafter/install.json")), &m); err != nil {
		t.Fatal(err)
	}
	m.Files[old] = m.Files[current]
	delete(m.Files, current)
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	put(t, o, ".starafter/install.json", string(b))
	return o, old, current
}

func TestClaudeProfileMigration(t *testing.T) {
	for _, body := range []string{"", `{"mcpServers":{"other":{"command":"keep"}},"custom":42}`} {
		o, old, current := oldProfile(t, body)
		put(t, o, "claude-work/.claude.json", `{"projects":{"other":true}}`)
		before := get(t, o, "claude-work.json")
		o.DryRun = true
		applyOK(t, o)
		if before != get(t, o, "claude-work.json") {
			t.Fatal("preview wrote to legacy profile")
		}
		o.DryRun = false
		applyOK(t, o)
		if body == "" {
			missing(t, old)
		} else {
			actual, err := readJSON([]byte(get(t, o, "claude-work.json")))
			if err != nil || actual["custom"] == nil || actual["mcpServers"].(object)["other"] == nil || actual["mcpServers"].(object)["starafter"] != nil {
				t.Fatal(actual, err)
			}
		}
		b, err := os.ReadFile(current)
		cfg, e := readJSON(b)
		if err != nil || e != nil || cfg["projects"] == nil || cfg["mcpServers"].(object)["starafter"] == nil {
			t.Fatal(cfg, err, e)
		}
		if changes, err := o.plan(io.Discard); err != nil || len(changes) != 0 {
			t.Fatal(err, len(changes))
		}
		o.Remove = true
		applyOK(t, o)
		if get(t, o, "claude-work/.claude.json") == "" {
			t.Fatal("missing unrelated settings")
		}
	}
}

func TestClaudeMigrationOwnership(t *testing.T) {
	for _, mode := range []string{"edited", "collision", "skills", "unmanaged", "rollback"} {
		t.Run(mode, func(t *testing.T) {
			o, old, current := oldProfile(t, "")
			switch mode {
			case "edited":
				put(t, o, "claude-work.json", `{"changed":1}`)
			case "collision":
				put(t, o, "claude-work/.claude.json", `{"mcpServers":{"starafter":{"command":"other"}}}`)
			case "skills":
				o.SkillsOnly = true
			case "unmanaged":
				o = sandbox(t)
				o.Agents = "claude"
				t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(o.Home, "claude-work"))
				put(t, o, "claude-work.json", "user file untouched")
			case "rollback":
				plan, err := o.plan(io.Discard)
				if err != nil || len(plan) != 3 || plan[0].path != current || plan[1].path != old {
					t.Fatal("unexpected plan", err, len(plan))
				}
				put(t, o, "claude-work.json", "concurrent edit")
				if err = applyAll(plan); err == nil {
					t.Fatal("expected conflict")
				}
				missing(t, current)
				if get(t, o, "claude-work.json") != "concurrent edit" {
					t.Fatal("lost concurrent edit")
				}
				return
			}
			before := get(t, o, "claude-work.json")
			err := o.Run(t.Context(), io.Discard)
			if mode == "edited" || mode == "collision" {
				if !errors.Is(err, conflict) {
					t.Fatal(err)
				}
				if mode == "edited" {
					missing(t, current)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			if before != get(t, o, "claude-work.json") {
				t.Fatal("old config changed")
			}
			if mode == "skills" {
				missing(t, current)
			}
		})
	}
}
