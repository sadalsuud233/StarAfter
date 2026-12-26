// Package agents installs user-scoped skills and merges only StarAfter's
// own hooks and MCP registrations into the host applications' settings.
package agents

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

type object = map[string]any

var conflict = errors.New("existing StarAfter entry differs, refusing to overwrite it")

func hookCommand(exe string) (string, error) {
	// Commands are passed through the host shell. Refuse shell expansions in
	// a path, and never interpolate a prompt or repository name into a command.
	if strings.ContainsAny(exe, "\"$\n\r`%!") {
		return "", errors.New("unsafe hook path, use --skills-only")
	}
	return `"` + filepath.ToSlash(exe) + `" hook`, nil
}

// Reject duplicate keys instead of silently losing one during normalization.
func readJSON(raw []byte) (object, error) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return object{}, nil
	}
	dec := json.NewDecoder(bytes.NewReader(bytes.TrimPrefix(raw, []byte{0xef, 0xbb, 0xbf})))
	dec.UseNumber()
	var value func(int) (any, error)
	value = func(depth int) (any, error) {
		if depth > 128 {
			return nil, errors.New("settings nested too deeply")
		}
		t, err := dec.Token()
		if err != nil {
			return nil, err
		}
		switch t {
		case json.Delim('{'):
			m := object{}
			for dec.More() {
				key, err := dec.Token()
				if err != nil {
					return nil, err
				}
				k, ok := key.(string)
				if !ok {
					return nil, errors.New("invalid JSON key")
				}
				if _, ok := m[k]; ok {
					return nil, errors.New("duplicate JSON key")
				}
				v, err := value(depth + 1)
				if err != nil {
					return nil, err
				}
				m[k] = v
			}
			_, err = dec.Token()
			return m, err
		case json.Delim('['):
			a := []any{}
			for dec.More() {
				v, err := value(depth + 1)
				if err != nil {
					return nil, err
				}
				a = append(a, v)
			}
			_, err = dec.Token()
			return a, err
		default:
			return t, nil
		}
	}
	v, err := value(0)
	if err != nil {
		return nil, err
	}
	m, ok := v.(object)
	if !ok {
		return nil, errors.New("expected a JSON object")
	}
	if _, err = dec.Token(); err != io.EOF {
		return nil, errors.New("trailing JSON content")
	}
	return m, nil
}
func nested(m object, k string) (object, error) {
	if v, ok := m[k]; ok {
		o, ok := v.(object)
		if !ok {
			return nil, fmt.Errorf("%s must be an object", k)
		}
		return o, nil
	}
	sub := object{}
	m[k] = sub
	return sub, nil
}

func ownedEntry(m object, k string, value any, remove, owned bool) error {
	if old, ok := m[k]; ok {
		if !owned || !reflect.DeepEqual(old, value) {
			return conflict
		}
	}
	if remove {
		delete(m, k)
	} else {
		m[k] = value
	}
	return nil
}

func promptHook(m object, event, command string, remove, owned bool) error {
	hooks, err := nested(m, "hooks")
	if err != nil {
		return err
	}
	rows := []any{}
	if v, ok := hooks[event]; ok {
		var valid bool
		rows, valid = v.([]any)
		if !valid {
			return errors.New("expected hook array")
		}
	}
	row := object{"hooks": []any{object{"type": "command", "command": command}}}
	kept := []any{}
	found := false
	for _, r := range rows {
		if reflect.DeepEqual(r, row) {
			if !owned {
				return conflict
			}
			if found {
				continue
			}
			found = true
			if remove {
				continue
			}
		} else if raw, _ := json.Marshal(r); bytes.Contains(raw, []byte("starafter.exe")) || (bytes.Contains(raw, []byte("/starafter")) && bytes.Contains(raw, []byte(" hook"))) {
			return conflict
		}
		kept = append(kept, r)
	}
	if !remove && !found {
		kept = append(kept, row)
	}
	if len(kept) == 0 {
		delete(hooks, event)
	} else {
		hooks[event] = kept
	}
	if len(hooks) == 0 {
		delete(m, "hooks")
	}
	return nil
}

func editJSON(raw []byte, kind, exe string, remove, owned bool) ([]byte, error) {
	return editWithHook(raw, kind, exe, remove, owned, "")
}
func editWithHook(raw []byte, kind, exe string, remove, owned bool, override string) ([]byte, error) {
	m, err := readJSON(raw)
	if err != nil {
		return nil, fmt.Errorf("strict JSON required (%w), use --skills-only to leave settings untouched", err)
	}
	initial, _ := json.Marshal(m)
	if kind == "mcp" || kind == "gemini" {
		servers, err := nested(m, "mcpServers")
		if err != nil {
			return nil, err
		}
		if err = ownedEntry(servers, "starafter", object{"command": exe, "args": []any{"mcp"}}, remove, owned); err != nil {
			return nil, err
		}
		if len(servers) == 0 {
			delete(m, "mcpServers")
		}
	}
	if kind == "prompt" || kind == "codex" || kind == "gemini" || kind == "antigravity" {
		cmd, err := hookCommand(exe)
		if err != nil {
			return nil, err
		}
		if (kind == "codex" || kind == "gemini") && runtime.GOOS == "windows" {
			// The Windows Codex session shell is PowerShell. It needs
			// the call operator in front of a quoted executable path.
			cmd = "& " + cmd
		}
		if override != "" {
			cmd = override
		}
		switch kind {
		case "antigravity":
			entry := object{"PreInvocation": []any{object{"type": "command", "command": cmd}}}
			err = ownedEntry(m, "starafter", entry, remove, owned)
		case "gemini":
			err = promptHook(m, "BeforeAgent", cmd, remove, owned)
		default:
			err = promptHook(m, "UserPromptSubmit", cmd, remove, owned)
		}
		if err != nil {
			return nil, err
		}
	}
	after, _ := json.Marshal(m)
	if bytes.Equal(initial, after) {
		return raw, nil
	}
	b, err := json.MarshalIndent(m, "", "  ")
	return append(b, '\n'), err
}

func editTOML(raw []byte, exe string, remove, owned bool) ([]byte, error) {
	config := object{}
	if err := toml.Unmarshal(raw, &config); err != nil {
		return nil, fmt.Errorf("invalid Codex TOML: %w", err)
	}
	// Parse to check ownership and validity, but preserve the original text.
	marker := "# >>> StarAfter MCP"
	body := marker + "\n[mcp_servers.starafter]\ncommand = " + fmt.Sprintf("%q", exe) + "\nargs = [\"mcp\"]\n# <<< StarAfter MCP\n"
	if bytes.Contains(raw, []byte(marker)) {
		if !owned {
			return nil, conflict
		}
		for _, block := range []string{body, strings.ReplaceAll(body, "\n", "\r\n")} {
			if bytes.Contains(raw, []byte(block)) {
				if remove {
					return bytes.Replace(raw, []byte(block), nil, 1), nil
				}
				return raw, nil
			}
		}
		return nil, conflict
	}
	if m, ok := config["mcp_servers"].(object); ok {
		if _, ok = m["starafter"]; ok {
			return nil, conflict
		}
	}
	if remove {
		return raw, nil
	}
	prefix := ""
	if len(raw) > 0 && raw[len(raw)-1] != '\n' {
		prefix = "\n"
	}
	result := append(bytes.Clone(raw), []byte(prefix+body)...)
	if err := toml.Unmarshal(result, &object{}); err != nil {
		return nil, err
	}
	return result, nil
}
