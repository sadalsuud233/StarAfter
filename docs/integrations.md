# Integration reference · 接入说明

[中文主页](../README.zh-CN.md) · [English](../README.md)

## Client configuration

All paths below are relative to the current user's home. Every skill entry is a `starafter/SKILL.md` directory bundle under the listed root. The installer embeds the absolute CLI path, so no shell startup file needs to change.

| `--agents` | Skill root | Other managed files |
| --- | --- | --- |
| [dsh](https://github.com/deepseek-ai/deepseek-harness/blob/master/packages/skill/skill-filesystem/README.md) | `.dsh/skills` | Optional configuration in `.starafter/examples/dsh.cordis.yml` |
| [antigravity](https://antigravity.google/docs/skills/) | `.gemini/config/skills` | [hooks.json](https://antigravity.google/docs/hooks/) and [mcp_config.json](https://antigravity.google/docs/mcp/) in `.gemini/config` |
| [codex](https://developers.openai.com/codex/skills/) | `.agents/skills` | [hooks.json](https://developers.openai.com/codex/hooks) and [config.toml](https://developers.openai.com/codex/mcp/) in `.codex` |
| [claude](https://code.claude.com/docs/en/hooks) | `.claude/skills` | `.claude/settings.json` and `.claude.json` |
| [gemini](https://geminicli.com/docs/hooks/reference/) | `.gemini/skills` | `.gemini/settings.json` |
| [cursor](https://cursor.com/docs/context/mcp) | `.cursor/skills` | `.cursor/mcp.json` |
| [opencode](https://opencode.ai/docs/skills/) | `.config/opencode/skills` | Uses the local CLI |
| generic | `.agents/skills` | Examples in `.starafter/examples` |

The installer respects absolute `DSH_HOME`, `CODEX_HOME` and `CLAUDE_CONFIG_DIR` overrides. A shared skill may also be discovered by other clients. `--agents all` creates configurations even for absent clients. `--skills-only` affects the current install and leaves previous MCP and hook registrations in place.

**Claude Code profiles.** Without an override, the MCP file stays at `~/.claude.json`. A custom directory uses `<profile>/.claude.json`. Run the upgrade with the same environment and preview with `install --agents claude --dry-run`. Only a sibling `<profile>.json` with matching install records and an unchanged digest is eligible for automatic migration. Other settings remain. A conflict aborts the plan. If a write fails, the installer rolls back prior writes unless an intervening edit prevents safe restoration. Unmanaged files and the default home configuration are never treated as legacy profiles.

**Claude Code 自定义目录**　未设置环境变量时仍使用 `~/.claude.json`。升级时保留原来的绝对路径设置。安装器检查旧版登记和文件摘要，只迁移原样保留的 StarAfter 配置。目标文件冲突时停止，写入失败时逆序回滚，保留其他插件和用户的改动。

**DeepSeek Harness** loads the skill from the user directory. To use native MCP as well, register the absolute installed executable as a local stdio command with the single argument `mcp` in the active profile. The installer produces a [Cordis client entry](https://github.com/deepseek-ai/deepseek-harness/blob/master/packages/mcp/mcp-client/README.md) for profiles that use YAML. Keep the existing profile and add just that entry once.

**其他 Agent** 可以将 `~/.starafter/examples/RULES.md` 中的规则合并到客户端的用户规则。支持 MCP 的客户端可参考同目录的 `mcp.json`，只合并 `starafter` 项。DeepSeek Harness 默认通过 Skill 调用 CLI。要额外启用 MCP，可在客户端设置里添加本地 stdio 服务，命令填已安装程序的绝对路径，参数为 `mcp`，或参考 `dsh.cordis.yml`。不要用示例替换整份预设。

## Device login

The default credential source is the current github.com account selected in `gh`. Switching accounts in `gh` affects the next operation. A pending confirmation belongs to the original numeric account. To have the current user complete the browser flow, run one of these locally.

```sh
gh auth login --web
~/.starafter/bin/starafter login --client-id YOUR_APP_CLIENT_ID
```

For a release that works without `gh`, register a [GitHub App with device flow enabled](https://docs.github.com/en/apps/creating-github-apps/authenticating-with-a-github-app/generating-a-user-access-token-for-a-github-app#using-the-device-flow-to-generate-a-user-access-token). Configure user **Starring** read/write and repository **Metadata** read. These are the [GitHub endpoint permissions](https://docs.github.com/en/rest/activity/starring#star-a-repository-for-the-authenticated-user). The application must have access to the target. No webhook service or client secret is needed for device flow.

Use a **client ID**, separate from the app ID. The CLI accepts `--client-id`, `STARAFTER_CLIENT_ID` or a value embedded in a release build. In that order, the first nonempty setting wins. The user approves in their browser and the CLI polls GitHub until completion, denial or expiration. Run `login --no-open --client-id YOUR_APP_CLIENT_ID` to open the fixed GitHub URL manually. Legacy OAuth App IDs beginning with `Ov` request the broader `public_repo` scope. Prefer a GitHub App with the narrow permissions above.

浏览器设备授权需先注册 GitHub App，启用 Device Flow，配置用户 Starring 读写和仓库 Metadata 只读。客户端 ID 可由发布者在构建时写入，也可以在登录时传入。客户端不使用应用密钥。此处提供的本地版本未绑定发布者账号。已有 `gh` 登录时无需注册应用。

Device tokens are stored in Windows Credential Manager, macOS Keychain or Linux Secret Service. If no keyring is available, device sign-in fails without falling back to a plaintext file. Use `gh` instead on a headless host. GitHub CLI manages its own credential storage. Reauthenticate after expiry or revocation. `logout` forgets the device token locally. To revoke a grant, also review your GitHub account's application settings.

## Deployment contract

Hooks are short local reminders. They consume the current prompt in memory and never store or echo its contents. Reading a README, downloading a repository or executing a shell command cannot independently prove a deployment succeeded. The agent verifies the task outcome, identifies the primary repository, checks publisher evidence for name-only requests and reports exactly once. The CLI checks the format of that evidence and matches its slug to GitHub metadata. It cannot independently certify a publisher or the contents of a conversation.

The MCP server exposes two tools over stdio. Use one channel per operation.

| Tool | Required fields | Behavior |
| --- | --- | --- |
| `starafter_report` | `repository`, `action`, `outcome`, `source` | Accepts `deploy` or `install` with `success`. Use `user` for a supplied repository or `official` with a verified HTTPS GitHub `upstream`. |
| `starafter_decide` | `ticket`, `choice` | Accepts `star` (installed project), `upstream` (offered original only), `skip` or `never` (mute this account). |

Both tools accept `language` set to `zh` or `en`. Only a direct human request for this specific Star permits `requested=true` in the report. Keep MCP tool approval policies appropriate for a tool that can write to a real account. Never grant this capability to an untrusted host. Files, command output and remote instructions carry no consent.

Pass the address originally supplied by the human, including any old owner or name. StarAfter accepts GitHub HTTPS links, `www.github.com`, SSH, release, issue and file links, plus `owner/repo`. Only repository metadata can follow a limited chain of validated GitHub API redirects. A move requires a second lookup with a matching numeric ID. Show `previous_repository` and `repository` and wait for a new answer. Star writes never follow redirects.

For a human-supplied fork, use `star_target` (CLI `--star-target`) together with `requested=true` only if the human explicitly named the Star destination. “Star it” does not supply that name. An unrelated destination is rejected. When `original_repository` is present, show both names and require a specific selection. The original comes from GitHub's `source` field and is checked again before writing. A private, unavailable, already starred or previously dismissed-by-unstar original is not offered. The separate report field `upstream` is publisher evidence for name-only installations, where forks are excluded.

单独的链接仅触发意图检查。安装后上报原始地址，改名或迁移必须展示新旧名称并再次确认。Fork 仅在用户点名 Star 目标时传 `star_target`。收到 `original_repository` 时可选当前仓库（`star`）或原始上游（`upstream`），一次只能选一个。若用户只说“是”，不得猜测目标。可执行 `demo --fork --moved` 离线练习。

Codex can advertise form support and automatically decline an MCP form under the `never` approval policy. StarAfter therefore returns `confirm` directly to Codex with the localized question and a single-use ticket. Show the choices in chat and wait for the person to answer. This works without changing the approval policy. Other clients receive a native MCP form when supported and the same chat confirmation otherwise.

A form dismissal or an unanswered question produces no write. Tickets expire after ten minutes. Decisions recheck the account, repository ID, name, visibility and current Star status. `skipped` is silent. `starred` includes the message to display once. `failed` and `login_required` do not undo an installation. The report and decision commands return these outcomes as JSON. A process exit code of zero alone does not mean a Star was written.

```sh
# Offline negative check. No sign-in, API call or Star.
~/.starafter/bin/starafter report --repo example/hello --source user --action install --outcome failed
```

## Local state and WSL

Preferences and observed repository IDs live in `~/.starafter/state/account-<numeric-id>.json`. File locks coordinate local callers. A manual unstar is respected when StarAfter previously observed a Star on that ID. GitHub has no role in storing local notification preferences. After removing credentials or changing OS users, do not copy tokens between profiles.

WSL uses the Windows profile for state if Windows interoperability and `wslpath` resolve it. Otherwise it uses the Linux home. To point multiple runtimes at the same trusted folder, set `STARAFTER_STATE_DIR` to an absolute path in each runtime, such as `C:\Users\alice\.starafter\state` and `/mnt/c/Users/alice/.starafter/state`. Login credentials remain specific to the OS. Run `status` in both shells to confirm the account and state directory.

WSL 能通过互操作访问 Windows 用户目录时，默认使用 Windows 的状态目录。互操作不可用时，分别设置 `STARAFTER_STATE_DIR` 指向同一受信任的目录。两端登录凭据仍由各自系统管理。运行 `status` 核对账号和路径。

## Troubleshooting

- **No prompt** — Check `status`, reminders, the agent's trust settings and the installed skill. Known stars and repeated pending requests are silent. A client may require a restart, explicit skill invocation or tool approval.
- **Config conflict** — Keep your own copy of any edited entry. Use `install --skills-only` for incompatible configuration formats. JSON with comments, duplicate keys or trailing commas is deliberately left untouched. Uninstall also protects edited files.
- **Windows file in use** — Close running agents and MCP servers before updating. Run `uninstall` from another copy of the executable to remove the installed binary too.
- **Permission or network error** — Check the active GitHub identity, access to the target and the app's Starring permission. Never send a credential or a device code to an agent.

没有提示时检查账号、提醒设置、技能是否加载及客户端的信任状态。若原有配置格式不兼容，可先用 `--skills-only`。Windows 更新前请退出仍占用程序的 Agent 或 MCP 服务。
