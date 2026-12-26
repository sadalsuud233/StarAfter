// Package operator owns the bilingual desktop, TTY and structured CLI front ends.
// Neither frontend can inject a password or an approval via flags.
package operator

import (
	"bufio"
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"golang.org/x/term"
	"starafter"
	"starafter/internal/custody"
	"starafter/internal/local"
)

//go:embed desktop.py
var desktop string

type Action struct {
	ID, ZH, EN, Fields string
	High, Offline      bool
}
type App struct {
	Name    string
	Actions []Action
	Execute func(*Session) (string, error)
}
type Ask func(kind, label string) ([]byte, error)
type Session struct {
	local.Lang
	ID, Dir string
	Machine bool
	Values  map[string]string
	Prompt  Ask
	Guard   func() error
	Ctx     context.Context
}

func (s *Session) V(name string) string { return strings.TrimSpace(s.Values[name]) }
func (s *Session) Check() error {
	if s.Guard != nil {
		return s.Guard()
	}
	return nil
}

var Cancel = errors.New("No human approval. Stopped / 未获本人确认，已停止")

func (s *Session) Ask(kind, label string) ([]byte, error) {
	if s.Prompt == nil {
		return nil, Cancel
	}
	if e := s.Check(); e != nil {
		return nil, e
	}
	b, e := s.Prompt(kind, label)
	if e != nil {
		return nil, e
	}
	if e = s.Check(); e != nil {
		clear(b)
		return nil, e
	}
	return b, nil
}
func (s *Session) Confirm(q string) error {
	b, e := s.Ask("confirm", q)
	if e != nil {
		return e
	}
	if string(b) != "YES" {
		return Cancel
	}
	return nil
}
func (s *Session) File(key string) string {
	name := s.V(key)
	if name == "" {
		return ""
	}
	p, _ := filepath.Abs(name)
	return p
}
func (s *Session) Audit(result string) error {
	if e := os.MkdirAll(s.Dir, 0700); e != nil {
		return e
	}
	f, e := os.OpenFile(filepath.Join(s.Dir, "events.jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	defer f.Close()
	return json.NewEncoder(f).Encode(map[string]any{"utc": time.Now().UTC().Format(time.RFC3339), "event": s.ID, "result": result, "version": starafter.Version()})
}
func (s *Session) History() (string, error) {
	b, e := local.Read(filepath.Join(s.Dir, "events.jsonl"))
	if e != nil {
		return "", e
	}
	rows := strings.Split(strings.TrimSpace(string(b)), "\n")
	return strings.Join(rows[max(0, len(rows)-80):], "\n"), nil
}

var Fields = map[string]string{
	"mode":         "操作环境|Offline environment|choice|dedicated,temporary",
	"vault":        "加密密钥文件|Encrypted vault|file",
	"dir":          "输出目录|Output folder|dir",
	"drive":        "第一块加密移动盘的目录|Folder on first encrypted drive|dir",
	"storage":      "存储模式（双盘 / 单盘）|Storage (two drives / single USB)|choice|dual,single-usb",
	"local-backup": "内置加密盘目录（可选）|Internal encrypted folder (optional)|dir",
	"unlock":       "解锁方式|Unlock with|choice|password,recovery",
	"pub":          "发布公钥文件|Publisher public key|file",
	"policy":       "现有授权策略|Current signed policy|file",
	"days":         "授权天数|Days of validity|number|180",
	"ca":           "时间戳 CA 证书 PEM|Timestamp CA bundle (PEM)|file",
	"block":        "吊销对象（版本、摘要或公钥）|Revoke version, SHA-256 or public key|text",
	"review":       "待审核清单|Review request|file",
	"catalog":      "根签名清单|Signed catalog|file",
	"file":         "待核验文件|File to verify|file",
	"repo":         "本地源码目录|Source checkout|dir",
	"product":      "程序|Product|choice|starafter,key-manager,release-assistant",
	"platform":     "平台|Platform|choice|windows,linux,darwin",
	"version":      "版本|Version|text|" + starafter.Version(),
	"targets":      "目标（程序/系统，逗号分隔）|Targets (product/system, comma separated)|text|all",
	"plan":         "发布计划 JSON|Release plan JSON|file",
	"root":         "根公钥文件|Trusted root public key|file",
	"proof":        "签名文件|Signature file|file",
	"ref":          "已审查的版本标签|Reviewed version tag|text|v" + starafter.Version(),
	"nonce":        "测试挑战值|Probe challenge|text",
	"run":          "测试工作流编号|Probe run ID|text",
	"standby":      "密钥槽|Publisher slot|choice|A,B",
	"policyfile":   "新授权策略|New policy|file",
	"receipt":      "恢复验证凭据|Recovery drill receipt|file",
	"home":         "工作目录|Working folder|dir",
}

func label(def string, l local.Lang) string { p := strings.Split(def, "|"); return l.Text(p[1], p[0]) }
func defaultValue(def string) string {
	p := strings.Split(def, "|")
	if len(p) < 4 {
		return ""
	}
	v, _, _ := strings.Cut(p[3], ",")
	return v
}
func (a App) find(id string) (Action, bool) {
	for _, v := range a.Actions {
		if v.ID == id {
			return v, true
		}
	}
	return Action{}, false
}
func (a App) Run(id string, args map[string]string, l local.Lang, prompt Ask) (string, error) {
	return a.invoke(id, args, l, prompt, false)
}
func (a App) invoke(id string, args map[string]string, l local.Lang, prompt Ask, machine bool) (result string, err error) {
	act, ok := a.find(id)
	if !ok {
		return "", errors.New("Unknown command / 未知命令")
	}
	if act.High && prompt == nil {
		return "", Cancel
	}
	home, e := os.UserHomeDir()
	if e != nil {
		return "", e
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := &Session{Machine: machine, Lang: l, ID: id, Dir: filepath.Join(home, ".starafter-maintainer", strings.ToLower(strings.ReplaceAll(a.Name, " ", "-"))), Values: args, Prompt: prompt, Ctx: ctx}
	if id == "history" {
		return s.History()
	}
	if act.Offline {
		if e := custody.InspectIsolation(l).Err(); e != nil {
			return "", e
		}
		// No persistent unlocked session. Quit the process on network changes
		// or a five minute unattended sensitive operation, including GUI prompts.
		activity := make(chan struct{}, 1)
		s.Guard = func() error {
			select {
			case activity <- struct{}{}:
			default:
			}
			return custody.InspectIsolation(l).Err()
		}
		go func() {
			tick := time.NewTicker(2 * time.Second)
			defer tick.Stop()
			limit := time.NewTimer(5 * time.Minute)
			defer limit.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-activity:
					limit.Reset(5 * time.Minute)
					continue
				case <-limit.C:
				case <-tick.C:
					if custody.Offline() == nil {
						continue
					}
				}
				if ctx.Err() != nil {
					return
				}
				fmt.Fprintln(os.Stderr, "Locked / 会话锁定")
				os.Exit(4)
			}
		}()
	}
	if act.High {
		if e := s.Audit("started"); e != nil {
			return "", e
		}
		defer func() {
			status := "ok"
			if err != nil {
				status = "stopped"
			}
			if e := s.Audit(status); e != nil && err == nil {
				err = e
			}
		}()
		note := l.Text("Review the selected paths and parameters before continuing.", "请核对本次操作和所选路径。")
		if act.Offline {
			switch s.V("mode") {
			case "temporary":
				note += "\n" + l.Text("Temporary isolation. Eject the key media and quit before reconnecting.", "临时离线。请先弹出密钥介质并退出工具，再恢复网络。")
			case "dedicated", "":
				note += "\n" + l.Text("Use a dedicated offline machine. Only move reviewed public files to the online machine.", "请使用专用离线电脑。仅将审核过的公开文件带回联网电脑。")
			default:
				return "", Cancel
			}
		}
		if e := s.Confirm(l.Text(act.EN, act.ZH) + "\n" + note); e != nil {
			return "", e
		}
	}
	return a.Execute(s)
}
func interactive() bool {
	if !term.IsTerminal(int(os.Stdin.Fd())) || !term.IsTerminal(int(os.Stdout.Fd())) {
		return false
	}
	for _, key := range []string{"CI", "STARAFTER_NONINTERACTIVE", "CODEX_THREAD_ID", "CLAUDECODE", "CURSOR_AGENT", "GEMINI_CLI"} {
		if os.Getenv(key) != "" {
			return false
		}
	}
	return true
}
func terminal(r *bufio.Reader, l local.Lang) Ask {
	return func(kind, q string) ([]byte, error) {
		fmt.Fprintln(os.Stderr, q)
		if kind == "secret" {
			b, e := term.ReadPassword(int(os.Stdin.Fd()))
			fmt.Fprintln(os.Stderr)
			return b, e
		}
		if kind == "confirm" {
			fmt.Fprint(os.Stderr, l.Text("Type YES to confirm > ", "输入 YES 确认 > "))
		}
		if kind == "card" {
			fmt.Fprint(os.Stderr, l.Text("Keep the recovery card separate. Enter to continue.", "请单独保管恢复卡。按回车继续。"))
		}
		v, e := r.ReadString('\n')
		return []byte(strings.TrimSpace(v)), e
	}
}
func (a App) usage(l local.Lang) {
	fmt.Println(a.Name, "v"+starafter.Version(), "  --gui  |  --menu  |  COMMAND [--lang zh|en] [--json]")
	for _, v := range a.Actions {
		fmt.Printf("  %-16s %s", v.ID, l.Text(v.EN, v.ZH))
		for _, k := range strings.Fields(v.Fields) {
			fmt.Print(" --" + k)
		}
		fmt.Println()
	}
}
func (a App) main() error {
	args := os.Args[1:]
	l := local.Language("")
	for i, v := range args {
		if v == "--lang" && i+1 < len(args) {
			l = local.Language(args[i+1])
			args = slices.Delete(args, i, i+2)
			break
		}
	}
	if len(args) > 0 && args[0] == "--version" {
		fmt.Println(a.Name, starafter.Version())
		return nil
	}
	if len(args) > 0 && args[0] == "--gui" {
		single := slices.Contains(args[1:], "--single-usb")
		if single {
			if _, ok := a.find("init"); !ok {
				return Cancel
			}
		}
		return a.gui(l, slices.Contains(args[1:], "--smoke"), single)
	}
	if len(args) == 0 && runtime.GOOS == "windows" && !term.IsTerminal(0) && os.Getenv("CI") == "" && os.Getenv("CODEX_THREAD_ID") == "" {
		return a.gui(l, false, false)
	}
	reader := bufio.NewReader(os.Stdin)
	menu := len(args) == 0 || args[0] == "--menu"
	if menu {
		if !interactive() {
			a.usage(l)
			return nil
		}
		if _, ok := a.find("health"); ok {
			info, err := a.Run("health", map[string]string{}, l, nil)
			if err == nil {
				fmt.Println(info)
			} else {
				fmt.Println(err)
			}
		}
		for {
			fmt.Println("\n"+a.Name, "v"+starafter.Version())
			for i, row := range a.Actions {
				fmt.Printf("%2d  %s\n", i+1, l.Text(row.EN, row.ZH))
			}
			fmt.Print(" 0  " + l.Text("Exit", "退出") + "\n > ")
			line, e := reader.ReadString('\n')
			if e != nil {
				return nil
			}
			var i int
			if _, e := fmt.Sscan(line, &i); e != nil || i < 1 || i > len(a.Actions) {
				return nil
			}
			row := a.Actions[i-1]
			values := map[string]string{}
			for _, k := range strings.Fields(row.Fields) {
				def := Fields[k]
				fmt.Printf("%s [%s] > ", label(def, l), strings.Join(strings.Split(def, "|")[3:], ""))
				b, e := reader.ReadString('\n')
				if e != nil {
					return e
				}
				v := strings.TrimSpace(b)
				if v == "" {
					v = defaultValue(def)
				}
				values[k] = v
			}
			val, err := a.Run(row.ID, values, l, terminal(reader, l))
			if err != nil {
				fmt.Println(err)
			} else {
				fmt.Println(val)
			}
		}
	}
	row, ok := a.find(args[0])
	if !ok {
		a.usage(l)
		if args[0] == "--help" || args[0] == "help" {
			return nil
		}
		return Cancel
	}
	f := flag.NewFlagSet(row.ID, flag.ContinueOnError)
	m := map[string]*string{}
	for _, k := range strings.Fields(row.Fields) {
		m[k] = f.String(k, defaultValue(Fields[k]), label(Fields[k], l))
	}
	machine := f.Bool("json", false, "JSON")
	if e := f.Parse(args[1:]); e != nil {
		return e
	}
	if f.NArg() != 0 {
		return Cancel
	}
	values := map[string]string{}
	for k, v := range m {
		values[k] = *v
	}
	var ask Ask
	if interactive() && !*machine {
		ask = terminal(reader, l)
	}
	result, e := a.invoke(row.ID, values, l, ask, *machine)
	if *machine {
		var data any = result
		if json.Valid([]byte(result)) {
			json.Unmarshal([]byte(result), &data)
		}
		resp := map[string]any{"ok": e == nil, "result": data}
		if e != nil {
			resp["error"] = e.Error()
		}
		json.NewEncoder(os.Stdout).Encode(resp)
		if e != nil {
			return io.EOF
		}
		return nil
	}
	if result != "" {
		fmt.Println(result)
	}
	return e
}
func Main(a App) {
	a.Actions = append(a.Actions, Action{"history", "操作记录", "Activity", "", false, false})
	if e := a.main(); e != nil {
		if e != io.EOF {
			fmt.Fprintln(os.Stderr, e)
		}
		if e != flag.ErrHelp {
			os.Exit(1)
		}
	}
}

func (a App) gui(l local.Lang, smoke, single bool) error {
	folder := ""
	if single {
		path, e := os.Executable()
		if e != nil {
			return e
		}
		folder = filepath.Dir(path)
		if !smoke {
			d, e := custody.Inspect(folder)
			if e != nil || !d.Removable || d.Disk == "" {
				return custody.Storage
			}
			for _, sub := range []string{"private", "public"} {
				if custody.Safe(filepath.Join(folder, sub)) != nil {
					return custody.Storage
				}
			}
		}
	}
	// The Go parent owns all policy decisions. Only an explicitly launched
	// native desktop can receive interactive prompts through its private pipes.
	var ui *exec.Cmd
	for _, p := range []string{"python3", "python", "py"} {
		if runtime.GOOS == "windows" && p == "python3" {
			continue
		}
		if path, e := exec.LookPath(p); e == nil && filepath.IsAbs(path) {
			ui = exec.Command(path, "-I", "-X", "utf8", "-c", desktop)
			break
		}
	}
	if ui == nil {
		return errors.New("Install Python 3 with Tk or use --menu / 需要 Python 3 与 Tk，或使用 --menu")
	}
	out, e := ui.StdinPipe()
	if e != nil {
		return e
	}
	in, e := ui.StdoutPipe()
	if e != nil {
		return e
	}
	ui.Stderr = os.Stderr
	if e = ui.Start(); e != nil {
		return e
	}
	defer out.Close()
	enc := json.NewEncoder(out)
	dec := json.NewDecoder(in)
	if e = enc.Encode(map[string]any{"name": a.Name, "version": starafter.Version(), "lang": l, "actions": a.Actions, "fields": Fields, "smoke": smoke, "singleFolder": folder}); e != nil {
		return e
	}
	for {
		var req struct {
			ID, Lang string
			Values   map[string]string
		}
		if e = dec.Decode(&req); e != nil {
			break
		}
		lang := local.Language(req.Lang)
		ask := func(kind, q string) ([]byte, error) {
			if e := enc.Encode(map[string]string{"kind": kind, "text": q}); e != nil {
				return nil, e
			}
			var ans struct {
				Value string
				OK    bool
			}
			if dec.Decode(&ans) != nil || !ans.OK {
				return nil, Cancel
			}
			return bytes.Clone([]byte(ans.Value)), nil
		}
		result, err := a.invoke(req.ID, req.Values, lang, ask, req.ID == "offline")
		reply := map[string]any{"kind": "done", "ok": err == nil}
		var report *custody.IsolationReport
		if errors.As(err, &report) {
			reply["isolation"] = report
			result = report.Summary
		} else if err != nil {
			result = err.Error()
		} else if req.ID == "offline" && json.Valid([]byte(result)) {
			reply["isolation"] = json.RawMessage(result)
			result = ""
		}
		reply["text"] = result
		if enc.Encode(reply) != nil {
			break
		}
	}
	return ui.Wait()
}
