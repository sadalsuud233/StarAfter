package agents

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
	"starafter/internal/local"
)

func cordis(exe string) string {
	q, _ := json.Marshal(exe)
	return fmt.Sprintf("- id: starafter\n  name: '@deepseek-ai/dsh-mcp-client'\n  config:\n    serverName: starafter\n    transport: stdio\n    command: %s\n    args: ['mcp']\n", q)
}
func patch(exe string) string {
	return "- insert:\n    " + strings.ReplaceAll(strings.TrimSuffix(cordis(exe), "\n"), "\n", "\n    ") + "\n"
}

// DSH Desktop can reformat flow lists, quotes and blank lines on startup.
// Only accept a single, explicitly owned block whose complete YAML value
// still matches the generated entry. Never reserialize adjacent user data.
var patchMarker = regexp.MustCompile(`(?m)^# (>>>|<<<) StarAfter DSH[ \t]*\r?(?:\n|$)`)

func splitPatch(raw []byte, exe string) ([]byte, bool) {
	markers := patchMarker.FindAllSubmatchIndex(raw, 3)
	if len(markers) != 2 || string(raw[markers[0][2]:markers[0][3]]) != ">>>" || string(raw[markers[1][2]:markers[1][3]]) != "<<<" {
		return nil, false
	}
	start, end := markers[0], markers[1]
	body := raw[start[1]:end[0]]
	var actual, expected any
	d := yaml.NewDecoder(bytes.NewReader(body))
	if d.Decode(&actual) != nil || d.Decode(&yaml.Node{}) != io.EOF || yaml.Unmarshal([]byte(patch(exe)), &expected) != nil || !reflect.DeepEqual(actual, expected) {
		return nil, false
	}
	// Reject aliases, anchors or custom type tags that can affect other rows.
	var doc yaml.Node
	if yaml.Unmarshal(body, &doc) != nil || !plainPatch(&doc) {
		return nil, false
	}
	return append(bytes.Clone(raw[:start[0]]), raw[end[1]:]...), true
}

func plainPatch(n *yaml.Node) bool {
	if n.Anchor != "" || n.Alias != nil || n.Style&yaml.TaggedStyle != 0 {
		return false
	}
	for _, child := range n.Content {
		if !plainPatch(child) {
			return false
		}
	}
	return true
}

func mergePatch(raw []byte, exe string, owned, remove bool) ([]byte, error) {
	block := []byte("# >>> StarAfter DSH\n" + patch(exe) + "# <<< StarAfter DSH\n")
	if rest, ok := splitPatch(raw, exe); ok {
		if !owned {
			return nil, conflict
		}
		if _, e := mergePatch(rest, exe, false, false); e != nil {
			return nil, e
		}
		if remove {
			return rest, nil
		}
		return raw, nil
	}
	if remove {
		return nil, conflict
	}
	text := strings.ToLower(string(raw))
	if strings.Contains(text, "starafter") || strings.Contains(text, "star-after") {
		return nil, conflict
	}
	var doc yaml.Node
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	if err := dec.Decode(&doc); err != nil && err != io.EOF {
		return nil, conflict
	}
	if dec.Decode(&yaml.Node{}) != io.EOF {
		return nil, conflict
	}
	if len(doc.Content) > 0 {
		list := doc.Content[0]
		if list.Kind != yaml.SequenceNode {
			return nil, conflict
		}
		for _, item := range list.Content {
			if item.Kind != yaml.MappingNode {
				return nil, conflict
			}
		}
		if list.Style&yaml.FlowStyle != 0 {
			if len(list.Content) > 0 || !bytes.HasSuffix(bytes.TrimSpace(raw), []byte("[]")) {
				return nil, conflict
			}
			raw = raw[:bytes.LastIndex(raw, []byte("[]"))]
		}
	}
	b := bytes.Clone(raw)
	if len(b) > 0 && b[len(b)-1] != '\n' {
		b = append(b, '\n')
	}
	b = append(b, block...)
	var result []yaml.Node
	if yaml.Unmarshal(b, &result) != nil {
		return nil, conflict
	}
	return b, nil
}

func dshCLI() string {
	if p, e := exec.LookPath("dsh"); e == nil {
		return p
	}
	return desktopDSH()
}
func cliVersion(path string) string {
	if path == "" {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "--version")
	cmd.WaitDelay = time.Second
	cmd.Env = append(os.Environ(), "NO_UPDATE_NOTIFIER=1", "DISABLE_AUTOUPDATER=1", "DO_NOT_TRACK=1", "GH_NO_UPDATE_NOTIFIER=1")
	raw, e := cmd.Output()
	if e != nil {
		return ""
	}
	return regexp.MustCompile(`\b[0-9]+\.[0-9]+\.[0-9]+(?:-[0-9A-Za-z.-]+)?`).FindString(string(raw))
}

func (o Options) dshRoutes(dir, ver string, files map[string]record) ([]string, error) {
	if !regexp.MustCompile(`^0\.3\.[0-9]+(-rc\.[0-9]+)?$`).MatchString(ver) {
		return nil, errors.New("unsupported DSH")
	}
	profiles := filepath.Join(dir, "profiles")
	list, e := os.ReadDir(profiles)
	if e != nil && !os.IsNotExist(e) {
		return nil, e
	}
	global := filepath.Join(dir, "cordis.patch.yml")
	hasCustom := false
	var active, eligible []string
	opted := strings.Split(o.Profiles, ",")
	for _, d := range list {
		if d.Type()&os.ModeSymlink != 0 {
			return nil, conflict
		}
		if !d.IsDir() {
			continue
		}
		name := d.Name()
		p := filepath.Join(profiles, name)
		path := filepath.Join(p, "cordis.patch.yml")
		active = append(active, path)
		meta, e := local.Read(filepath.Join(p, "package.json"))
		if e != nil {
			return nil, e
		}
		var pkg struct {
			Name string
			DSH  struct{ Profile struct{ Bundles []string } }
		}
		if json.Unmarshal(meta, &pkg) != nil || len(pkg.DSH.Profile.Bundles) == 0 {
			hasCustom = true
			continue
		}
		official := slices.Contains([]string{"tui", "headless", "web"}, name) && pkg.Name == "dsh-profile-"+name && slices.Contains(pkg.DSH.Profile.Bundles, "@deepseek-ai/dsh-base")
		if !official && !slices.Contains(opted, name) && files[path].Kind != "patch" {
			hasCustom = true
			continue
		}
		eligible = append(eligible, path)
	}
	var existing []string
	for _, p := range append(active, global) {
		b, e := local.Read(p)
		if e != nil {
			return nil, e
		}
		own := files[p].Kind == "patch"
		if _, e = mergePatch(b, binary(o.Home), own, false); e != nil {
			return nil, e
		}
		if own {
			existing = append(existing, p)
		}
	}
	if slices.Contains(existing, global) {
		if len(existing) != 1 {
			return nil, conflict
		}
		return []string{global}, nil
	}
	if !hasCustom && len(existing) == 0 && len(opted) == 1 && opted[0] == "" {
		return []string{global}, nil
	}
	if len(eligible) == 0 {
		return nil, conflict
	}
	return eligible, nil
}
