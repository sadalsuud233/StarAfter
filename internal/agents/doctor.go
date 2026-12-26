package agents

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"starafter"
	"starafter/internal/github"
	"starafter/internal/local"
)

type Check struct {
	Agent  string `json:"agent"`
	Item   string `json:"item"`
	Status string `json:"status"`
	Detail string `json:"detail"`
}

func (o Options) Diagnose(ctx context.Context, online, save bool) ([]Check, error) {
	var checks []Check
	lang := o.Lang.Text
	add := func(a, k, s, v string) { checks = append(checks, Check{a, k, s, v}) }
	test := func(a, k string, ok bool, hint string) {
		if ok {
			add(a, k, "ok", lang("Passed", "通过"))
		} else {
			add(a, k, "warn", hint)
		}
	}
	selected, e := o.selectTargets()
	if e != nil {
		return nil, e
	}
	m, e := installed(o.Home)
	exe := binary(o.Home)
	source, _ := os.ReadFile(o.Executable)
	data, err := local.Read(exe)
	trusted := err == nil && e == nil && data != nil && bytes.Equal(source, data) && m.Files[exe].Digest == digest(data)
	add("core", "version", "info", starafter.Version())
	test("core", "binary", trusted, lang("Missing or different executable. Review install or upgrade.", "程序缺失或版本不同，请检查安装或升级。"))
	test("core", "mcp", trusted && mcpOK(exe), lang("Check the installed binary and stdio permissions.", "检查已安装程序和标准输入输出权限。"))
	if trusted {
		items, err := o.inventory()
		if err != nil {
			add("core", "cleanup", "warn", lang("Cannot inspect local backups", "无法检查本地备份"))
		}
		for _, f := range items.Files {
			status := "info"
			if f.Action == "remove" {
				status = "warn"
			}
			// Do not save names of user-created files in diagnostic history.
			if f.Action == "review" || f.Action == "defer" {
				f.Name = lang("[local file]", "[本地文件]")
			}
			add("core", "cleanup", status, o.DescribeCopy(f))
		}
	}
	for _, t := range selected {
		if t.id == "generic" && len(selected) > 1 && m.Files[filepath.Join(t.skillDir, "starafter", "SKILL.md")].Kind == "" {
			continue
		}
		cli, _ := exec.LookPath(t.program)
		if t.id == "dsh" {
			cli = dshCLI()
		}
		_, localVersion := desktopInfo(t.id)
		if cli != "" || localVersion != "" {
			// Only query a client executable when explicitly running online, except
			// for DSH's local profile loader. Offline mode avoids update checks.
			v := localVersion
			if cli != "" && (online || t.id == "dsh") {
				v = cliVersion(cli)
			}
			if v == "" {
				v = lang("CLI detected. Version unavailable offline.", "已发现 CLI，离线未获取版本。")
			}
			add(t.id, "client", "info", v)
		} else {
			add(t.id, "client", "info", lang("CLI absent from PATH. Check desktop configuration.", "PATH 中未发现 CLI，请查看桌面端配置。"))
		}
		path := filepath.Join(t.skillDir, "starafter", "SKILL.md")
		b, err := local.Read(path)
		test(t.id, "skill", err == nil && b != nil && m.Files[path].Digest == digest(b) && bytes.Contains(b, []byte("name: starafter")), lang("Skill missing or edited. Review doctor --fix --dry-run.", "Skill 缺失或已编辑，请用 doctor --fix --dry-run 预览。"))
		for _, r := range t.extra {
			rec, owned := m.Files[r.path]
			if !owned {
				add(t.id, r.kind, "info", lang("Not registered (Skill only or missing).", "未注册，可能仅启用了 Skill。"))
				continue
			}
			raw, err := local.Read(r.path)
			ok := err == nil && raw != nil
			if ok {
				var expected []byte
				switch r.kind {
				case "toml":
					expected, err = editTOML(raw, exe, false, true)
				default:
					cmd := ""
					if hookKind(r.kind) {
						opts := candidates(r.kind, exe)
						if rec.Hook < 0 || rec.Hook >= len(opts) {
							ok = false
						} else {
							cmd = opts[rec.Hook]
						}
					}
					expected, err = editWithHook(raw, r.kind, exe, false, true, cmd)
				}
				ok = ok && err == nil && bytes.Equal(raw, expected)
			}
			test(t.id, r.kind+".config", ok, lang("Missing, incompatible or duplicate registration. Preview doctor --fix.", "缺少注册、重复或不兼容，请预览 doctor --fix。"))
			if st, e := os.Stat(r.path); e == nil {
				test(t.id, r.kind+".permissions", st.Mode().Perm()&0200 != 0, lang("Check file write permissions.", "检查文件写入权限。"))
			}
			if hookKind(r.kind) {
				test(t.id, "hook", ok && trusted && !rec.Disabled && hookOK(r.kind, exe, rec.Hook), lang("Check host shell and trust settings. Run doctor --fix.", "检查宿主 Shell 和信任设置，运行 doctor --fix。"))
			}
		}
		if t.id == "dsh" {
			paths, err := o.dshRoutes(t.marker, cliVersion(cli), m.Files)
			ok := err == nil && len(paths) > 0
			for _, path := range paths {
				b, _ := local.Read(path)
				_, matches := splitPatch(b, exe)
				ok = ok && m.Files[path].Kind == "patch" && matches
			}
			test(t.id, "cordis", ok, lang("Check DSH profile or use examples/dsh.patch.yml. Skill fallback is available.", "请检查 DSH 配置或参考 examples/dsh.patch.yml，可使用 Skill。"))
		}
	}
	_, err = exec.LookPath("gh")
	test("core", "gh", err == nil, lang("gh not found. Install GitHub CLI or configure device login.", "未发现 gh，可安装 GitHub CLI 或配置设备登录。"))
	if online {
		_, err := github.Connect(ctx)
		test("core", "github", err == nil, lang("Check network, gh login and token validity.", "检查网络、gh 登录和凭据有效性。"))
	} else {
		available := false
		if err == nil {
			c, cancel := context.WithTimeout(ctx, 3*time.Second)
			available = github.HasLocalToken(c)
			cancel()
		}
		if available {
			add("core", "github", "info", lang("Local gh token found. Use --online to verify.", "发现本机 gh 凭据，可用 --online 核验。"))
		} else {
			add("core", "github", "info", lang("Offline. No local gh credential detected.", "离线检查未发现 gh 凭据。"))
		}
	}
	states, _ := filepath.Glob(filepath.Join(local.StateDir(o.Home), "account-*.json"))
	for _, p := range states {
		var v struct {
			Version int
			Muted   bool
		}
		b, err := local.Read(p)
		if err != nil || json.Unmarshal(b, &v) != nil || v.Version != 1 {
			add("core", "state", "warn", lang("Invalid state. Inspect local state before repair.", "状态文件异常，请检查本地状态。"))
			continue
		}
		pref := lang("On", "已开启")
		if v.Muted {
			pref = lang("Off", "已关闭")
		}
		add("core", "reminders", "info", pref)
	}
	if len(states) == 0 {
		add("core", "state", "info", lang("No saved preferences.", "暂无已保存的偏好。"))
	}
	if save {
		e = local.Locked(ctx, filepath.Join(o.Home, ".starafter", "install.lock"), func() error {
			for _, t := range selected {
				var rows []Check
				for _, c := range checks {
					if c.Agent == t.id || c.Agent == "core" {
						rows = append(rows, c)
					}
				}
				if err := o.saveHistory("diagnostic", []string{t.id}, rows, nil); err != nil {
					return err
				}
			}
			return nil
		})
		return checks, e
	}
	return checks, nil
}
