package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"starafter/internal/agents"
	"starafter/internal/local"
	"starafter/internal/update"
	"strings"
)

var errConfirm = errors.New("human confirmation required in a terminal / 需要本人在终端确认，操作已停止")
var errJSON = errors.New("json error")

func preference() local.Lang {
	if os.Getenv("STARAFTER_LANG") == "" {
		if home, e := os.UserHomeDir(); e == nil {
			b, _ := local.Read(filepath.Join(home, ".starafter", "language"))
			return local.Language(strings.TrimSpace(string(b)))
		}
	}
	return local.Language("")
}
func terminal(in io.Reader, out io.Writer) bool {
	a, ok := in.(*os.File)
	if !ok {
		return false
	}
	b, ok := out.(*os.File)
	if !ok {
		return false
	}
	for _, k := range []string{"CI", "CODEX_THREAD_ID", "CLAUDECODE", "GEMINI_CLI", "CURSOR_AGENT", "STARAFTER_NONINTERACTIVE"} {
		if os.Getenv(k) != "" {
			return false
		}
	}
	for _, f := range []*os.File{a, b} {
		st, e := f.Stat()
		if e != nil || st.Mode()&os.ModeCharDevice == 0 {
			return false
		}
	}
	return true
}
func confirm(in io.Reader, out io.Writer, text string) bool {
	if !terminal(in, out) {
		return false
	}
	fmt.Fprint(out, text, " [y/N] ")
	line, e := bufio.NewReader(in).ReadString('\n')
	if e != nil {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "yes", "y", "是":
		return true
	}
	return false
}

func dispatch(ctx context.Context, args []string, in io.Reader, out io.Writer) error {
	idx := slices.Index(args, "--json")
	if idx < 0 {
		return run(ctx, args, in, out)
	}
	args = slices.Delete(slices.Clone(args), idx, idx+1)
	var buf bytes.Buffer
	var e error
	if len(args) > 0 && (args[0] == "mcp" || args[0] == "hook" || slices.Contains(args, "--interactive")) {
		e = errors.New("--json conflicts with stdio or --interactive")
	} else {
		e = run(context.WithValue(ctx, jsonKey{}, true), args, in, &buf)
	}
	result := strings.TrimSpace(buf.String())
	if e != nil {
		code := "operation_failed"
		if errors.Is(e, errConfirm) || strings.Contains(e.Error(), "refusing to overwrite") {
			code = "confirmation_required"
		}
		_ = json.NewEncoder(out).Encode(map[string]any{"ok": false, "code": code, "error": e.Error()})
		return errJSON
	}
	if json.Valid(buf.Bytes()) && (len(args) > 0 && (args[0] == "report" || args[0] == "decide" || args[0] == "doctor" || args[0] == "history" || args[0] == "cleanup")) {
		_, e = out.Write(buf.Bytes())
		return e
	}
	return json.NewEncoder(out).Encode(map[string]any{"ok": true, "version": version, "message": result})
}

type jsonKey struct{}

func display(out io.Writer, rows []agents.Check) {
	for _, r := range rows {
		fmt.Fprintf(out, "[%s] %s · %s  %s\n", r.Status, r.Agent, r.Item, r.Detail)
	}
}
func manage(ctx context.Context, home, cmd string, args []string, in io.Reader, out io.Writer, l local.Lang) error {
	machine := ctx.Value(jsonKey{}) == true
	exe, e := os.Executable()
	if e != nil {
		return e
	}
	o := agents.Options{Home: home, Executable: exe, Lang: l, Managed: true, Confirm: func(q string) bool { return confirm(in, out, q) }}
	f := flag.NewFlagSet(cmd, flag.ContinueOnError)
	f.SetOutput(out)
	if cmd == "cleanup" {
		f.BoolVar(&o.DryRun, "dry-run", false, l.Text("preview only", "仅预览"))
		if e = f.Parse(args); e != nil {
			return e
		}
		if f.NArg() != 0 {
			return errors.New("cleanup [--dry-run] [--json]")
		}
		if machine {
			o.Confirm = nil
		}
		res, e := o.Cleanup(ctx)
		if e != nil {
			return e
		}
		if machine {
			return json.NewEncoder(out).Encode(res)
		}
		o.DisplayCleanup(out, res)
		return nil
	}
	if cmd == "upgrade" {
		check := f.Bool("check", false, "check only")
		dry := f.Bool("dry-run", false, "preview verified upgrade")
		path := f.String("offline", "", "local signed platform ZIP")
		if e = f.Parse(args); e != nil {
			return e
		}
		if f.NArg() != 0 || *check && *dry {
			return errors.New("upgrade [--check|--dry-run] [--offline ZIP]")
		}
		return update.Upgrade(ctx, home, version, *path, *dry, *check, out, l)
	}
	f.StringVar(&o.Agents, "agent", "", "agent ID")
	if cmd == "history" {
		if e = f.Parse(args); e != nil {
			return e
		}
		if f.NArg() == 0 {
			rows, e := o.History()
			if e != nil {
				return e
			}
			if machine {
				return json.NewEncoder(out).Encode(rows)
			}
			for _, a := range rows {
				fmt.Fprintf(out, "%s  %s  %s\n", a.ID, a.Kind, strings.Join(a.Agents, ", "))
				display(out, a.Checks)
			}
			return nil
		}
		if o.Agents != "" || !(f.Arg(0) == "restore" && f.NArg() == 2 || f.Arg(0) == "clear" && f.NArg() == 1) {
			return errors.New("history [--agent NAME] | history restore ID | history clear")
		}
		q := l.Text("Clear all local backups and diagnostics?", "清理全部本地备份和诊断记录？")
		if f.Arg(0) == "restore" {
			q = l.Text("Restore the entire transaction, including shared files? ", "确认恢复整个事务，包括共享文件？ ") + f.Arg(1)
		}
		if !o.Confirm(q) {
			return errConfirm
		}
		return o.ManageHistory(ctx, f.Arg(0), f.Arg(1))
	}
	online := f.Bool("online", false, l.Text("verify GitHub access", "联网核验 GitHub"))
	f.BoolVar(&o.Repair, "fix", false, l.Text("repair managed files", "修复受管文件"))
	f.BoolVar(&o.DryRun, "dry-run", false, l.Text("preview only", "仅预览"))
	if e = f.Parse(args); e != nil {
		return e
	}
	if f.NArg() != 0 {
		return errors.New("doctor [--fix] [--dry-run] [--agent NAME] [--online]")
	}
	var plan bytes.Buffer
	installed, err := o.InstalledAgents()
	if err == nil && o.Agents == "" {
		o.Agents = installed
	}
	if o.Repair {
		if o.DryRun {
			o.Confirm = func(q string) bool {
				fmt.Fprintln(&plan, l.Text("Needs separate confirmation", "需要单独确认"), q)
				return true
			}
		}
		if err != nil {
			return err
		}
		for _, name := range strings.Split(o.Agents, ",") {
			if !slices.Contains(strings.Split(installed, ","), name) {
				return errors.New("agent not installed / 该 Agent 尚未接入")
			}
		}
		o.Upgrade = true
		if e = o.Run(ctx, &plan); e != nil {
			return e
		}
	}
	rows, e := o.Diagnose(ctx, *online, !o.DryRun)
	if e != nil {
		return e
	}
	if machine {
		return json.NewEncoder(out).Encode(map[string]any{"ok": true, "version": version, "checks": rows, "plan": strings.TrimSpace(plan.String())})
	}
	fmt.Fprint(out, plan.String())
	display(out, rows)
	return nil
}
func menu(ctx context.Context, in io.Reader, out io.Writer, l local.Lang) error {
	read := func() string {
		fmt.Fprint(out, " > ")
		v, _ := bufio.NewReader(in).ReadString('\n')
		return strings.TrimSpace(v)
	}
	for {
		fmt.Fprintf(out, "\n  StarAfter ⭐ v%s\n  %s\n\n", version, l.Text("Deploy with AI. Give back with a Star.", "让每一次成功部署，都成为对开源的支持。"))
		fmt.Fprintln(out, l.Text("  1 Local status    2 Manage agents    3 Doctor / repair\n  4 GitHub login    5 Reminders        6 History / restore\n  7 Updates         8 Language         9 Cleanup    0 Exit", "  1 本地状态    2 管理接入    3 自检与修复\n  4 GitHub 登录  5 提醒设置    6 备份与恢复\n  7 检查更新    8 语言设置    9 旧版清理    0 退出"))
		var cmd string
		switch read() {
		case "", "0":
			return nil
		case "1":
			cmd = "doctor --dry-run"
		case "2":
			fmt.Fprintln(out, l.Text("1 Preview   2 Install detected agents   3 Uninstall", "1 预览   2 安装已检测到的 Agent   3 卸载"))
			cmd = map[string]string{"1": "install --dry-run", "2": "install", "3": "uninstall"}[read()]
		case "3":
			fmt.Fprintln(out, l.Text("1 Diagnose   2 Preview repair   3 Repair   4 Online", "1 离线自检   2 预览修复   3 修复   4 联网核验"))
			cmd = map[string]string{"1": "doctor", "2": "doctor --fix --dry-run", "3": "doctor --fix", "4": "doctor --online"}[read()]
		case "4":
			fmt.Fprintln(out, l.Text("1 Login   2 Logout   3 Online status", "1 登录   2 退出授权   3 联网查看状态"))
			cmd = map[string]string{"1": "login", "2": "logout", "3": "status"}[read()]
		case "5":
			fmt.Fprintln(out, "1 On   2 Off")
			cmd = map[string]string{"1": "reminders on", "2": "reminders off"}[read()]
		case "6":
			if e := run(ctx, []string{"history"}, in, out); e != nil {
				fmt.Fprintln(out, e)
				continue
			}
			fmt.Fprintln(out, l.Text("Backup ID to restore, clear to delete all, Enter to return", "输入备份编号恢复，clear 清理全部，回车返回"))
			s := read()
			if s == "clear" {
				cmd = "history clear"
			} else if s != "" {
				cmd = "history restore " + s
			}
		case "7":
			fmt.Fprintln(out, l.Text("1 Check   2 Preview   3 Upgrade", "1 检查更新   2 预览升级   3 执行升级"))
			cmd = map[string]string{"1": "upgrade --check", "2": "upgrade --dry-run", "3": "upgrade"}[read()]
		case "9":
			if e := run(ctx, []string{"cleanup", "--dry-run"}, in, out); e != nil {
				fmt.Fprintln(out, e)
				continue
			}
			if confirm(in, out, l.Text("Start cleanup?", "开始清理？")) {
				cmd = "cleanup"
			}
		case "8":
			fmt.Fprintln(out, "1 简体中文   2 English   3 Auto")
			v := map[string]string{"1": "zh", "2": "en", "3": "auto"}[read()]
			if v != "" {
				home, e := os.UserHomeDir()
				if e != nil {
					return e
				}
				if e = local.Atomic(filepath.Join(home, ".starafter", "language"), []byte(v), 0600); e != nil {
					return e
				}
				l = local.Language(v)
			}
		}
		if cmd != "" {
			if e := run(ctx, strings.Fields(cmd), in, out); e != nil {
				fmt.Fprintln(out, e)
			}
		}
	}
}
