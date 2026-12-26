// Command starafter is the shared CLI, hook handler and stdio MCP server.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"starafter"
	"starafter/internal/agents"
	"starafter/internal/bridge"
	"starafter/internal/core"
	"starafter/internal/github"
	"starafter/internal/local"
)

var version = starafter.Version()

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := dispatch(ctx, os.Args[1:], os.Stdin, os.Stdout); err != nil && !errors.Is(err, context.Canceled) && !errors.Is(err, flag.ErrHelp) {
		if !errors.Is(err, errJSON) {
			fmt.Fprintln(os.Stderr, "StarAfter:", err)
		}
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, in io.Reader, out io.Writer) error {
	lang := preference()
	if len(args) == 0 && terminal(in, out) {
		return menu(ctx, in, out, lang)
	}
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		fmt.Fprintln(out, "StarAfter ⭐", version)
		fmt.Fprintln(out, lang.Text(helpEN, helpZH))
		return nil
	}
	cmd := args[0]
	args = args[1:]
	flags := flag.NewFlagSet("starafter "+cmd, flag.ContinueOnError)
	flags.SetOutput(out)
	parse := func() error {
		if err := flags.Parse(args); err != nil {
			return err
		}
		if flags.NArg() != 0 {
			return errors.New(lang.Text("unexpected argument", "不支持此参数"))
		}
		return nil
	}
	switch cmd {
	case "version", "--version":
		fmt.Fprintln(out, version)
		return nil
	case "hook":
		return bridge.Hook(in, out)
	case "demo":
		fork := flags.Bool("fork", false, lang.Text("show a fork and its original", "演示 Fork 和上游选择"))
		moved := flags.Bool("moved", false, lang.Text("show a repository move", "演示仓库迁移"))
		if err := parse(); err != nil {
			return err
		}
		return demo(ctx, in, out, lang, *fork, *moved)
	case "login":
		if !confirm(in, out, lang.Text("Start GitHub authorization?", "确认开始 GitHub 授权？")) {
			return errConfirm
		}
		id := flags.String("client-id", "", lang.Text("GitHub device-flow app client ID", "GitHub 设备流应用客户端 ID"))
		manual := flags.Bool("no-open", false, lang.Text("show the link without opening a browser", "仅显示链接"))
		if err := parse(); err != nil {
			return err
		}
		return github.Login(ctx, lang, *id, *manual)
	case "logout":
		if err := parse(); err != nil {
			return err
		}
		if !confirm(in, out, lang.Text("Remove the local credential?", "确认移除本地凭据？")) {
			return errConfirm
		}
		if err := github.Logout(); err != nil {
			return err
		}
		fmt.Fprintln(out, lang.Text("Removed the StarAfter credential. gh is unchanged.", "已移除 StarAfter 保存的凭据。gh 登录状态保持不变。"))
		return nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	if cmd == "doctor" || cmd == "history" || cmd == "upgrade" || cmd == "cleanup" {
		return manage(ctx, home, cmd, args, in, out, lang)
	}
	if cmd == "install" || cmd == "uninstall" {
		o := agents.Options{Home: home, Managed: true, Remove: cmd == "uninstall", Lang: lang}
		o.Executable, err = os.Executable()
		if err != nil {
			return err
		}
		if !o.Remove {
			flags.StringVar(&o.Agents, "agents", "auto", "auto | all | dsh,antigravity,codex,claude,gemini,cursor,opencode,generic")
			flags.BoolVar(&o.Upgrade, "existing", false, "upgrade existing integrations only")
			flags.StringVar(&o.Profiles, "profiles", "", "opt in custom DSH profiles (comma separated)")
			flags.BoolVar(&o.SkillsOnly, "skills-only", false, lang.Text("do not edit hook or MCP configuration", "不修改 Hook 和 MCP 配置"))
		}
		flags.BoolVar(&o.DryRun, "dry-run", false, lang.Text("preview without writing files", "只预览，不写入文件"))
		if err = parse(); err != nil {
			return err
		}
		if o.Remove && !o.DryRun && !confirm(in, out, lang.Text("Uninstall managed integrations?", "确认移除已登记的接入配置？")) {
			return errConfirm
		}
		if o.Upgrade {
			o.Agents, err = o.InstalledAgents()
			if err != nil {
				return err
			}
		}
		if err = o.Run(ctx, out); err != nil {
			return err
		}
		if o.Upgrade && !o.DryRun {
			rows, e := o.Diagnose(ctx, false, true)
			display(out, rows)
			return e
		}
		return nil
	}
	s := core.Service{Dir: local.StateDir(home), Connect: github.Connect}
	switch cmd {
	case "mcp":
		if err := parse(); err != nil {
			return err
		}
		return bridge.Server(s, version).Run(ctx, &mcp.StdioTransport{})
	case "status", "reminders":
		var enabled *bool
		if cmd == "reminders" {
			flags.Usage = func() { fmt.Fprintln(out, "starafter reminders on|off") }
			if err := flags.Parse(args); err != nil {
				return err
			}
			if flags.NArg() != 1 || (flags.Arg(0) != "on" && flags.Arg(0) != "off") {
				return errors.New("starafter reminders on|off")
			}
			if !confirm(in, out, lang.Text("Change reminder preference?", "确认修改提醒偏好？")) {
				return errConfirm
			}
			on := flags.Arg(0) == "on"
			enabled = &on
		} else if err := parse(); err != nil {
			return err
		}
		user, on, err := s.Preference(ctx, enabled)
		if errors.Is(err, core.ErrLogin) {
			return errors.New(lang.Text("Run starafter login first.", "请先运行 starafter login。"))
		}
		if err != nil {
			return err
		}
		state := lang.Text("off", "已关闭")
		if on {
			state = lang.Text("on", "已开启")
		}
		fmt.Fprintf(out, lang.Text("@%s · Reminders %s\nState %s\n", "@%s · 提醒%s\n状态目录 %s\n"), user.Login, state, s.Dir)
		return nil
	case "report":
		var r core.Report
		flags.StringVar(&r.Repository, "repo", "", "owner/repo | https://github.com/owner/repo")
		flags.StringVar(&r.Action, "action", "", "deploy | install")
		flags.StringVar(&r.Outcome, "outcome", "", "success | failed | cancelled")
		flags.StringVar(&r.Source, "source", "", "user | official | dependency | unknown")
		flags.StringVar(&r.Upstream, "upstream", "", lang.Text("verified official GitHub URL", "已核实的官方 GitHub 地址"))
		flags.StringVar(&r.Language, "language", "", "zh | en")
		flags.BoolVar(&r.Requested, "requested", false, lang.Text("human explicitly requested a Star for this project", "用户明确要求给这个项目点 Star"))
		flags.StringVar(&r.StarTarget, "star-target", "", lang.Text("exact Star destination named by the human (requires --requested)", "用户明确点名的 Star 目标，需搭配 --requested"))
		interactive := flags.Bool("interactive", false, lang.Text("ask in this terminal", "在当前终端确认"))
		if err := parse(); err != nil {
			return err
		}
		if r.Repository == "" || r.Action == "" || r.Outcome == "" || r.Source == "" {
			return errors.New("starafter report --repo OWNER/REPO --action deploy|install --outcome success|failed|cancelled --source user|official")
		}
		result := s.Report(ctx, r)
		if *interactive {
			return prompt(ctx, s, result, local.Language(r.Language), in, out)
		}
		return json.NewEncoder(out).Encode(result)
	case "decide":
		var a core.Answer
		flags.StringVar(&a.Ticket, "ticket", "", lang.Text("pending ticket", "待确认的请求编号"))
		flags.StringVar(&a.Choice, "choice", "", "star | upstream | skip | never")
		flags.StringVar(&a.Language, "language", "", "zh | en")
		if err := parse(); err != nil {
			return err
		}
		if a.Ticket == "" || a.Choice == "" {
			return errors.New("starafter decide --ticket ID --choice star|upstream|skip|never")
		}
		return json.NewEncoder(out).Encode(s.Decide(ctx, a))
	default:
		return errors.New(lang.Text("unknown command, see starafter help", "命令不存在，请查看 starafter help"))
	}
}

func prompt(ctx context.Context, s core.Service, r core.Result, lang local.Lang, in io.Reader, out io.Writer) error {
	if r.Status == "confirm" {
		fmt.Fprintln(out, r.Message)
		if r.Original != "" {
			fmt.Fprint(out, lang.Text("[f] Installed fork   [u] Original   [Enter] Skip   [m] Never ask on this account  > ", "[f] 当前仓库   [u] 上游原始仓库   [回车] 跳过   [m] 此账号不再提醒  > "))
		} else {
			fmt.Fprint(out, lang.Text("[y] Star   [Enter] Skip   [m] Never ask on this account  > ", "[y] 点亮 Star   [回车] 跳过   [m] 此账号不再提醒  > "))
		}
		text, _ := bufio.NewReader(in).ReadString('\n')
		choice := "skip"
		switch strings.ToLower(strings.TrimSpace(text)) {
		case "y", "yes", "star", "是":
			if r.Original == "" {
				choice = "star"
			}
		case "f", "fork", "当前仓库":
			if r.Original != "" {
				choice = "star"
			}
		case "u", "upstream", "上游":
			if r.Original != "" {
				choice = "upstream"
			}
		case "m", "never":
			choice = "never"
		}
		r = s.Decide(ctx, core.Answer{Ticket: r.Ticket, Choice: choice, Language: string(lang)})
	}
	if r.Message != "" {
		fmt.Fprintln(out, r.Message)
	}
	return nil
}

const helpEN = `Offer a GitHub Star after a successful deployment or installation.

  install [--dry-run] [--agents auto|all|codex,dsh,...] [--skills-only]
  doctor [--online] [--fix] [--dry-run] [--agent NAME] [--json]
  cleanup [--dry-run] [--json]  Review previous binaries
  history [restore ID|clear] [--agent NAME]
  upgrade [--check|--dry-run] [--offline ZIP]
  install --existing | --profiles NAME,...
  uninstall [--dry-run]   Remove managed integrations, keep preferences
  login [--client-id ID]  Use gh first, or sign in with the device flow
  logout                  Remove the StarAfter credential only
  status                  Show the active user and reminder preference
  reminders on|off        Change reminders for this GitHub account
  demo [--fork] [--moved] Try a confirmation offline with a mock account
  report --help           Report one deployment or installation
  decide --help           Reply to a pending question
  mcp                     Start the stdio MCP server
  hook                    Process one agent hook on stdin
  version                 Print the version`

const helpZH = `部署或安装成功后，邀请用户给 GitHub 项目点亮 Star。

  install [--dry-run] [--agents auto|all|codex,dsh,...] [--skills-only]
  doctor [--online] [--fix] [--dry-run] [--agent 名称] [--json]  自检与修复
  cleanup [--dry-run] [--json]  预览或清理历史程序
  history [restore ID|clear] [--agent 名称]  历史、恢复及清理
  upgrade [--check|--dry-run] [--offline ZIP]  检查或升级
  install --existing | --profiles 名称,...  升级已有接入或选择自定义 DSH 配置
  uninstall [--dry-run]   移除接入配置，保留偏好
  login [--client-id ID]  优先使用 gh，也支持浏览器设备授权
  logout                  仅移除 StarAfter 保存的凭据
  status                  显示 GitHub 账号和提醒状态
  reminders on|off        开启或关闭当前账号的提醒
  demo [--fork] [--moved] 使用模拟账号离线体验确认流程
  report --help           报告一次部署或安装结果
  decide --help           回复待确认的问题
  mcp                     启动标准输入输出 MCP 服务
  hook                    处理一次 Agent 钩子事件
  version                 显示版本`
