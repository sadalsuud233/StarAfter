package agents

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"starafter/internal/local"
)

// Old installers used <profile>.json instead of <profile>/.claude.json.
// A sibling file without provenance is never ours to edit.
func legacyClaude(home, exe string, routes map[string]string, files map[string]record) (*change, error) {
	dir := os.Getenv("CLAUDE_CONFIG_DIR")
	if !filepath.IsAbs(dir) {
		return nil, nil
	}
	dir = filepath.Clean(dir)
	def := filepath.Join(home, ".claude")
	if dir == def || (runtime.GOOS == "windows" && strings.EqualFold(dir, def)) ||
		routes[filepath.Join(dir, ".claude.json")] != "mcp" {
		return nil, nil
	}
	path := dir + ".json"
	old, owned := files[path]
	if !owned || old.Kind != "mcp" || files[filepath.Join(dir, "settings.json")].Kind != "prompt" {
		return nil, nil
	}
	raw, err := local.Read(path)
	if err != nil {
		return nil, err
	}
	c := &change{path: path, before: raw, mode: 0600}
	if raw == nil {
		return c, nil
	}
	if digest(raw) != old.Digest {
		return nil, fmt.Errorf("%s: %w", path, conflict)
	}
	next, err := editJSON(raw, "mcp", exe, true, true)
	if err != nil || bytes.Equal(raw, next) {
		return nil, fmt.Errorf("%s: %w", path, conflict)
	}
	if strings.TrimSpace(string(next)) == "{}" {
		if old.Created {
			next = nil
		} else if old.Empty {
			next = []byte{}
		}
	}
	c.after = next
	return c, nil
}
