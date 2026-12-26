# 管理与恢复 · Management and recovery

## 快速检查

在终端直接运行已安装的程序进入菜单。Windows 可用 `& "$HOME\.starafter\bin\starafter.exe"`，Linux、WSL 和 macOS 用 `~/.starafter/bin/starafter`。下文用 `starafter` 代表该程序。默认跟随系统语言，菜单第 8 项可保存语言偏好。环境变量 `STARAFTER_LANG=zh` 或 `en` 优先。

| 命令 | 作用 |
| --- | --- |
| `starafter doctor` | 离线检查本机安装、客户端、注册、Hook、MCP 握手和提醒状态 |
| `starafter doctor --online` | 额外联网检查 GitHub 身份和可用的客户端版本。不会点 Star |
| `starafter doctor --agent gemini --fix --dry-run` | 预览指定 Agent 的修复计划 |
| `starafter doctor --agent gemini --fix` | 备份改动涉及的文件，执行修复并复检 |
| `starafter history --agent gemini` | 查看该 Agent 的诊断和备份编号 |
| `starafter history restore ID` | 经本人确认，恢复整次改动，可能涉及共享程序和多个 Agent |
| `starafter cleanup --dry-run --json` | 查看当前的回滚程序、占用状态、待确认文件与可释放字节数 |
| `starafter cleanup` | 清理经核实的冗余程序，终端中逐份询问来源不明的备份 |
| `starafter history clear` | 经本人确认，清理所有备份和诊断。保留 GitHub 授权与 Star 偏好 |
| `starafter upgrade --check` | 主动联网查询正式版及签名清单 |
| `starafter upgrade --dry-run` | 下载、核验并预览，不安装 |
| `starafter upgrade` | 下载安装新的签名正式版，保留已登记的接入范围 |
| `starafter upgrade --offline PATH.zip` | 从本地签名平台包升级，支持检查和预览 |

**首次升级**　旧版没有升级命令。请先用[可信公钥验证新版压缩包](signing.md)，解压后用其中的平台程序执行 `install --existing --dry-run`，确认后去掉 `--dry-run`。使用和上次安装相同的环境变量。若程序被占用，退出相关 Agent 和旧的 MCP 进程后重试。如有占用，稍后可运行 `cleanup --dry-run` 再运行 `cleanup`。

**历史程序**　程序更新通过自检后，在 `~/.starafter/bin` 保留最近一份可核验的不同程序，按安装顺序和完整 SHA-256 识别，不依赖修改时间。升级时生成的同版本不同构建也可以用于回滚。旧版遗留的副本只有能与本机已加密备份匹配时才导入管理记录。保留的副本只含程序，恢复配置请使用 `history restore`。

自动清理和 `doctor --fix` 只处理已核实的冗余副本。占用中的程序等下一次清理，无法核实的备份原样保留。交互式 `cleanup` 逐份询问，非交互模式与 `--json` 不批准删除未知备份。预览中的可释放空间不计入未确认项目。

**DSH**　安装器识别 0.3 系列 CLI，优先使用 `$DSH_HOME/cordis.patch.yml`。存在自定义档案时，先只处理兼容的官方档案。可用 `install --agents dsh --profiles work,personal --dry-run` 主动选择自定义档案。已经存在的全局配置会被所有新档案继承。遇到未知版本、冲突或不能安全合并的 YAML 时保留原配置。检查 `~/.starafter/examples/dsh.patch.yml`，用 `dsh headless --patch PATH --dump-config` 在未注册该服务的测试档案验证。确认输出中只出现一个 StarAfter 服务。不要把 `dsh.cordis.yml` 直接当作补丁，也不要重复导入。

**备份**　只保存事务涉及的文件。为完整恢复格式、注释和原权限设置中的可执行标记，配置文件按改动前的内容加密保存。Windows 使用当前用户的 DPAPI，macOS 和 Linux 使用系统钥匙串中的密钥和 AES-GCM。缺少安全存储时停止需要备份的改动。备份不能跨账户通用。每个 Agent 分别保留最近五次诊断及五次备份，多 Agent 共用的事务在所有相关 Agent 都超出保留窗口后清理。恢复前检查当前文件摘要并备份，后续编辑会阻止覆盖。诊断历史只记录检查项、结果、版本和建议。预览输出可能包含本地路径，分享前请自行检查。

**权限与限制**　配置注册和命令自检不保证客户端已信任 Hook，也不能保证模型会调用工具。Windows 的 Gemini CLI 和 Codex 用 PowerShell 测试，Claude Code 和 Antigravity 优先测试 cmd。Unix 使用 sh。未知环境仍需在对应客户端复核。离线检查只判断本地凭据是否存在。在线检查能验证账号连接，不执行写权限探测。非交互环境无法确认时，停止需要人工同意的操作。手动编辑的内容有歧义时需先自行合并。没有任何诊断操作会真实点 Star。

## English

Run the installed binary without arguments in a terminal for the menu. Set `STARAFTER_LANG=en` or `zh` to override the saved or system language. For automation use explicit commands and `--json`. Read each check's status. A successful command can report warnings. Login, credential removal, reminder changes, uninstall, edited configuration replacement, history restore and history clearing require a human terminal. No input means no consent. Use `STARAFTER_NONINTERACTIVE=1` to disable interactive prompts.

- Start with `doctor --dry-run` for a local check without saved history. Only `doctor --online` checks GitHub connectivity. A successful handshake does not establish host trust or model behavior.
- Preview repairs with `doctor --fix --agent gemini --dry-run`. Drop the preview flag to repair and retest. Close old MCP sessions if Windows reports a locked file.
- DSH 0.3 profiles use a global Cordis patch when possible. Use `install --agents dsh --profiles work` to include a custom profile. A global patch also applies to future profiles. If merging is unsafe, use the Skill and review the generated `dsh.patch.yml` template.
- Use `history`, `history restore ID` or `history clear`. Backups encrypt changed files with Windows DPAPI or AES-GCM and an OS keyring. Restoration covers the whole transaction and refuses subsequent edits. Shared records remain until every affected agent has five newer entries of that kind.
- For older installations, verify the platform ZIP first, then run the new executable with `install --existing --dry-run` followed by `install --existing`. Later, use `upgrade --check`, `upgrade --dry-run`, `upgrade` or `upgrade --offline PATH.zip`. A local development build without a root key refuses signed upgrades.
