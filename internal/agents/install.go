package agents

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"

	"starafter"
	"starafter/internal/local"
	"starafter/internal/update"
)

//go:embed skill.md
var skill string

type Options struct {
	Home, Executable, Agents   string
	SkillsOnly, DryRun, Remove bool
	Lang                       local.Lang
	Managed, Repair, Upgrade   bool
	Profiles                   string
	Confirm                    func(string) bool
	probes                     map[string]int
	degraded                   map[string]bool
	selected                   *[]string
}
type registration struct{ path, kind string }
type target struct {
	id, marker, program, skillDir string
	extra                         []registration
}

func targets(home string) []target {
	join := func(path string) string { return filepath.Join(home, filepath.FromSlash(path)) }
	root := func(env, def string) string {
		if v := os.Getenv(env); filepath.IsAbs(v) {
			return filepath.Clean(v)
		}
		return join(def)
	}
	ds := root("DSH_HOME", ".dsh")
	cx := root("CODEX_HOME", ".codex")
	ag := join(".gemini/config")
	cc := root("CLAUDE_CONFIG_DIR", ".claude")
	ccMCP := join(".claude.json")
	if filepath.IsAbs(os.Getenv("CLAUDE_CONFIG_DIR")) {
		ccMCP = filepath.Join(cc, ".claude.json")
	}
	return []target{
		{"dsh", ds, "dsh", filepath.Join(ds, "skills"), nil},
		{"antigravity", ag, "agy", filepath.Join(ag, "skills"), []registration{{filepath.Join(ag, "hooks.json"), "antigravity"}, {filepath.Join(ag, "mcp_config.json"), "mcp"}}},
		{"codex", cx, "codex", join(".agents/skills"), []registration{{filepath.Join(cx, "hooks.json"), "codex"}, {filepath.Join(cx, "config.toml"), "toml"}}},
		{"claude", cc, "claude", filepath.Join(cc, "skills"), []registration{{filepath.Join(cc, "settings.json"), "prompt"}, {ccMCP, "mcp"}}},
		{"gemini", join(".gemini/settings.json"), "gemini", join(".gemini/skills"), []registration{{join(".gemini/settings.json"), "gemini"}}},
		{"cursor", join(".cursor"), "cursor", join(".cursor/skills"), []registration{{join(".cursor/mcp.json"), "mcp"}}},
		{"opencode", join(".config/opencode"), "opencode", join(".config/opencode/skills"), nil},
		{"generic", join(".agents"), "", join(".agents/skills"), nil},
	}
}

func detect(t target, home string) bool {
	if _, err := os.Stat(t.marker); err == nil {
		return true
	}
	if t.id == "antigravity" {
		if _, err := os.Stat(filepath.Join(home, ".gemini", "antigravity")); err == nil {
			return true
		}
		if _, err := exec.LookPath("antigravity"); err == nil {
			return true
		}
	}
	if t.program != "" {
		_, err := exec.LookPath(t.program)
		return err == nil
	}
	return false
}

func (o Options) selectTargets() ([]target, error) {
	auto := o.Agents == "" || o.Agents == "auto"
	want := strings.Split(o.Agents, ",")
	opts := targets(o.Home)
	if !auto && o.Agents != "all" {
		for _, v := range want {
			if !slices.ContainsFunc(opts, func(t target) bool { return v == t.id }) {
				return nil, fmt.Errorf("unknown agent %q", v)
			}
		}
	}
	selected := []target{}
	for _, t := range opts {
		if (auto && detect(t, o.Home)) || o.Agents == "all" || slices.Contains(want, t.id) {
			selected = append(selected, t)
		}
	}
	if len(selected) == 0 {
		selected = append(selected, opts[len(opts)-1])
	}
	return selected, nil
}

type record struct {
	Kind      string `json:"kind"`
	Created   bool   `json:"created,omitempty"`
	Empty     bool   `json:"empty,omitempty"`
	Digest    string `json:"digest"`
	Hook      int    `json:"hook,omitempty"`
	Disabled  bool   `json:"disabled,omitempty"`
	EmptyList bool   `json:"emptyList,omitempty"`
}
type manifest struct {
	Retired []retired         `json:"retired,omitempty"`
	Release string            `json:"release,omitempty"`
	Version int               `json:"version"`
	Files   map[string]record `json:"files"`
}
type change struct {
	path          string
	before, after []byte
	mode          os.FileMode
}

func digest(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }
func binary(home string) string {
	name := "starafter"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return filepath.Join(home, ".starafter", "bin", name)
}

func (o Options) plan(log io.Writer) ([]change, error) {
	exe := binary(o.Home)
	dir := filepath.Join(o.Home, ".starafter")
	index := filepath.Join(dir, "install.json")
	original, err := local.Read(index)
	if err != nil {
		return nil, err
	}
	m := manifest{Version: 1, Files: map[string]record{}}
	if original != nil && (json.Unmarshal(original, &m) != nil || m.Version != 1 || m.Files == nil) {
		return nil, errors.New("invalid install.json")
	}
	oldVersion := m.Release
	if o.Managed && !o.Remove {
		if m.Release != "" && (!update.Stable(m.Release) || update.Newer(m.Release, starafter.Version())) {
			return nil, errors.New("refusing downgrade / 拒绝版本降级")
		}
		m.Release = starafter.Version()
	}
	routes := map[string]string{}
	if o.Remove {
		if original == nil {
			return nil, nil
		}
		for path, r := range m.Files {
			routes[path] = r.Kind
		}
	} else {
		selected, err := o.selectTargets()
		if err != nil {
			return nil, err
		}
		var names []string
		for _, t := range selected {
			names = append(names, t.id)
			if o.Managed && !o.SkillsOnly && t.id == "dsh" {
				paths, problem := o.dshRoutes(t.marker, cliVersion(dshCLI()), m.Files)
				if problem != nil {
					fmt.Fprintln(log, o.Lang.Text("DSH: unsupported version or configuration conflict. Skill only. Review examples/dsh.patch.yml.", "DSH 版本未知或配置冲突，仅使用 Skill。请查看 examples/dsh.patch.yml。"))
					o.degraded["dsh"] = true
				} else {
					for _, path := range paths {
						routes[path] = "patch"
					}
				}
			}
			routes[filepath.Join(t.skillDir, "starafter", "SKILL.md")] = "skill"
			if !o.SkillsOnly {
				for _, reg := range t.extra {
					if o.Upgrade {
						if _, ok := m.Files[reg.path]; !ok {
							continue
						}
					}
					routes[reg.path] = reg.kind
				}
			}
		}
		if o.selected != nil {
			*o.selected = names
		}
		fmt.Fprintln(log, o.Lang.Text("Agents", "适配目标"), strings.Join(names, ", "))
		routes[exe] = "binary"
		routes[filepath.Join(dir, "examples", "mcp.json")] = "example"
		routes[filepath.Join(dir, "examples", "RULES.md")] = "rules"
		routes[filepath.Join(dir, "examples", "dsh.cordis.yml")] = "dsh"
		routes[filepath.Join(dir, "examples", "dsh.patch.yml")] = "sample"
	}
	var paths []string
	for path := range routes {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	var changes []change
	var legacy *change
	if !o.Remove && !o.SkillsOnly {
		legacy, err = legacyClaude(o.Home, exe, routes, m.Files)
		if err != nil {
			return nil, err
		}
	}
	var retained = map[string]record{}
	for _, path := range paths {
		kind := routes[path]
		before, err := local.Read(path)
		if err != nil {
			return nil, err
		}
		old, owned := m.Files[path]
		if owned && old.Kind != kind {
			return nil, fmt.Errorf("unexpected file type: %s", path)
		}
		if o.Remove && before == nil {
			continue
		}
		created := before == nil
		empty := before != nil && len(before) == 0
		if owned {
			created = old.Created
			empty = old.Empty
		}
		var next []byte
		mode := os.FileMode(0600)
		if kind == "binary" {
			mode = 0755
		}
		switch kind {
		case "skill", "binary", "example", "rules", "dsh", "sample":
			if before != nil && (!owned || old.Digest != digest(before)) && !(owned && kind != "binary" && o.Repair && o.Confirm != nil && o.Confirm(o.Lang.Text("Replace manually edited file with the bundled copy? ", "用内置版本替换手动编辑过的文件？ ")+path)) {
				return nil, fmt.Errorf("%s: %w", path, conflict)
			}
			if o.Remove {
				if !created {
					return nil, fmt.Errorf("unmanaged path: %s", path)
				}
				if kind == "binary" && runtime.GOOS == "windows" && strings.EqualFold(o.Executable, path) {
					retained[path] = old
					fmt.Fprintln(log, o.Lang.Text("Windows leaves the running executable in place. Delete it after exit if desired.", "Windows 会保留正在运行的程序，退出后可手动删除。"), path)
					continue
				}
			} else {
				switch kind {
				case "binary":
					next, err = os.ReadFile(o.Executable)
					if e := o.checkBinary(before, next); e != nil {
						return nil, e
					}
				case "skill":
					next = []byte(strings.ReplaceAll(skill, "{{BINARY}}", "`"+exe+"`"))
				case "example":
					next, err = editJSON(nil, "mcp", exe, false, false)
				case "rules":
					start := strings.Index(skill, "# StarAfter")
					if start < 0 {
						return nil, errors.New("missing StarAfter heading in embedded skill")
					}
					next = []byte(strings.ReplaceAll(skill[start:], "{{BINARY}}", "`"+exe+"`"))
				case "dsh":
					next = []byte(cordis(exe))
				case "sample":
					next = []byte(patch(exe))
				}
			}
		case "patch":
			next, err = mergePatch(before, exe, owned, o.Remove)
			if o.Remove && old.EmptyList && err == nil && digest(before) == old.Digest {
				next = append(next, []byte("[]\n")...)
			}
		case "toml":
			next, err = editTOML(before, exe, o.Remove, owned)
			if err != nil && owned && o.Repair && o.Confirm != nil && errors.Is(err, conflict) {
				next, err = o.repairTOML(before, exe, path)
			}
		case "mcp", "gemini", "prompt", "codex", "antigravity":
			next, err = o.register(log, path, before, kind, exe, owned, old)
		default:
			return nil, errors.New("unknown adapter type")
		}
		if err != nil && kind == "mcp" && owned && o.Repair && o.Confirm != nil && errors.Is(err, conflict) {
			var stripped []byte
			if stripped, err = o.manualEntry(before, path, kind); err == nil {
				next, err = editJSON(stripped, kind, exe, false, false)
			}
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		if o.Remove && created && (strings.TrimSpace(string(next)) == "" || strings.TrimSpace(string(next)) == "{}") {
			next = nil
		}
		if o.Remove && empty && strings.TrimSpace(string(next)) == "{}" {
			next = []byte{}
		}
		if !o.Remove {
			m.Files[path] = record{Kind: kind, Created: created, Empty: empty, Digest: digest(next), Hook: o.probes[kind], Disabled: o.degraded[kind], EmptyList: old.EmptyList || (kind == "patch" && strings.HasSuffix(strings.TrimSpace(string(before)), "[]"))}
		}
		if !local.Same(before, next) {
			changes = append(changes, change{path, before, next, mode})
		}
	}
	// Install the new registration before removing the old one. Both changes
	// and the manifest share the normal compare-before-write rollback plan.
	if legacy != nil {
		delete(m.Files, legacy.path)
		if legacy.before != nil {
			changes = append(changes, *legacy)
		}
	}
	if o.Managed && !o.Remove {
		for _, c := range changes {
			if c.path == exe && c.before != nil && c.after != nil {
				o.remember(&m, oldVersion, c)
			}
		}
	}
	var updated []byte
	if o.Remove {
		m.Files = retained
	}
	if len(m.Files) > 0 {
		updated, err = json.MarshalIndent(m, "", "  ")
		if err != nil {
			return nil, err
		}
		updated = append(updated, '\n')
	}
	if !local.Same(original, updated) {
		changes = append(changes, change{index, original, updated, 0600})
	}
	return changes, nil
}

func apply(c change) error {
	current, err := local.Read(c.path)
	if err != nil {
		return err
	}
	if !local.Same(current, c.before) {
		return fmt.Errorf("file changed during installation: %s", c.path)
	}
	if c.after == nil {
		return os.Remove(c.path)
	}
	return replace(c)
}

func (o Options) Run(ctx context.Context, log io.Writer) error {
	if !filepath.IsAbs(o.Home) {
		return errors.New("an absolute home directory is required")
	}
	var names []string
	o.selected = &names
	o.probes = map[string]int{}
	o.degraded = map[string]bool{}
	run := func() error {
		changes, err := o.plan(log)
		if err != nil {
			return err
		}
		for _, c := range changes {
			op := "~"
			if c.before == nil {
				op = "+"
			} else if c.after == nil {
				op = "-"
			}
			fmt.Fprintln(log, op, c.path)
		}
		if len(changes) == 0 {
			fmt.Fprintln(log, o.Lang.Text("Already up to date.", "无需修改。"))
			if o.Managed && o.Repair && !o.Remove {
				if !o.DryRun {
					if err := o.validateChanges(nil); err != nil {
						return err
					}
				}
				o.tidy(log)
			}
			return nil
		}
		if o.DryRun {
			if o.Managed && o.Repair {
				o.tidy(log)
			}
			fmt.Fprintln(log, o.Lang.Text("Preview only. No files changed.", "仅预览，未修改文件。"))
			return nil
		}
		if o.Managed && !o.Remove {
			needs := o.Repair || o.Upgrade
			for _, c := range changes {
				if c.path == binary(o.Home) && c.before != nil {
					needs = true
				}
			}
			if needs {
				if err := o.backup(changes, names); err != nil {
					return err
				}
			}
		}
		if err := applyAll(changes); err != nil {
			return err
		}
		if o.Managed && !o.Remove {
			if err := o.validateChanges(changes); err != nil {
				return undoAll(changes, err)
			}
			for _, c := range changes {
				if c.path == binary(o.Home) && c.before != nil {
					if err := preserve(c); err != nil {
						return undoAll(changes, err)
					}
				}
			}
			o.tidy(log)
			if len(o.degraded) > 0 {
				for _, n := range names {
					if o.degraded[n] || o.degraded[hookFor(n)] {
						_ = o.saveHistory("diagnostic", []string{n}, []Check{{n, "fallback", "warn", o.Lang.Text("Check shell or DSH profile, then run doctor --fix", "检查 Shell 或 DSH 配置后运行 doctor --fix")}}, nil)
					}
				}
			}
		}
		fmt.Fprintln(log, o.Lang.Text("Done. Restart your agents and review any trust prompts.", "完成。请重启 Agent 并检查信任提示。"))
		return nil
	}
	if o.DryRun {
		return run()
	}
	return local.Locked(ctx, filepath.Join(o.Home, ".starafter", "install.lock"), run)
}

func applyAll(changes []change) error {
	for i, c := range changes {
		if err := apply(c); err != nil {
			for j := i - 1; j >= 0; j-- {
				undo := changes[j]
				undo.before, undo.after = undo.after, undo.before
				err = errors.Join(err, apply(undo))
			}
			return err
		}
	}
	return nil
}
