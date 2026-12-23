# StarAfter⭐

*让每一次成功部署，都成为对开源的支持。*

[English](README.md) · 简体中文 · [下载 v0.1.2](https://github.com/sadalsuud233/StarAfter/releases/tag/v0.1.2) · [给 AI 的安装说明](INSTALL.md) · [MIT 许可证](LICENSE)

AI 成功安装或部署一个公开 GitHub 项目后，StarAfter 会问你是否要给它点个 Star。支持 Codex、DeepSeek Harness、Antigravity、Claude Code 等 Agent。程序在本机运行，无需自建服务器，没有遥测。

> **你**　帮我部署这个项目。
>
> **Agent**　✅ 已部署成功。用 GitHub 账号 @alice 给 example/hello 点个 Star 吗？
>
> **跳过**　·　**⭐ 点亮 Star**　·　**此账号不再提醒**

你可以在原始指令中明确要求 Star，也可以等项目装好后再决定。Codex 在对话中询问，其他客户端也可以用 MCP 表单。没有明确同意就不会执行。Star 操作失败不会改变部署结果。

## v0.1.2 更新

- 单独发送 GitHub 链接或 `owner/repo` 时，Agent 会结合上下文判断。只看代码、询问安装方法或明确要求不要安装时，不会询问 Star。
- 安装 Fork 后，可在当前仓库和经核实的上游原始仓库之间二选一。说“给它点 Star”仍会询问，明确说“给 bob/tool 点 Star”才会直接选择该项目。
- 仓库改名或迁移后，即使先前明确要求了 Star，也要核实新旧地址并重新确认。
- Claude Code 自定义配置改用 `CLAUDE_CONFIG_DIR/.claude.json`。升级前可用 `install --agents claude --dry-run` 预览。只自动迁移本工具登记且未经修改的旧配置，遇到冲突会停止。

## 让 AI 帮你安装

复制下面这段话发给你的 Agent。

```text
请帮我安装 https://github.com/sadalsuud233/StarAfter ，接入这台电脑上已有的 Agent。
按照 INSTALL.md 操作，先预览配置改动，安装后用离线演示验证。
```

自己安装可以[下载 v0.1.2 安装包](https://github.com/sadalsuud233/StarAfter/releases/download/v0.1.2/StarAfter-v0.1.2-full.zip)。解压后即可[一条命令安装](#一条命令安装)，无需 Go。安装包包含 Windows 和 Linux 的 x64 与 ARM64 版本，WSL 使用 Linux 版。

**macOS** 仍待实机测试，暂缓发布。本次提供 Windows、Linux 和 WSL 版本。

## 先离线试一下

在包含 `dist` 目录的完整包中打开终端。演示使用临时模拟账号，不联网，不改 Agent 配置。

```powershell
.\dist\starafter-windows-amd64.exe demo
.\dist\starafter-windows-amd64.exe demo --fork --moved
```

Linux 和 WSL 请使用对应的 Linux 程序。解压后如果执行权限丢失，先用 `chmod u+x` 给所选文件加上执行权限。`amd64` 适用于 Intel 和 AMD 的 x64 机器，`arm64` 适用于 ARM64 设备。

## 一条命令安装

| 环境 | 在项目根目录运行 |
| --- | --- |
| Windows x64 完整包 | `.\dist\starafter-windows-amd64.exe install` |
| Windows ARM64 完整包 | `.\dist\starafter-windows-arm64.exe install` |
| Windows PowerShell 脚本 | `.\install.ps1` |
| Linux、WSL | `sh ./install.sh` |
| 已安装 Go 1.26 或更高版本的源码环境 | `go run ./cmd/starafter install` |

脚本优先使用完整包里的程序并核验 SHA-256。如果克隆了仓库或下载了 GitHub 源码 ZIP，脚本会在有 Go 时本地编译，没有 Go 时下载并核验对应版本的程序。如果 Windows 限制脚本执行，直接运行对应的 EXE 即可。单独下载的可执行文件也能独立运行 `install`。

安装器根据现有配置目录和命令自动识别 Agent。它不需要管理员权限，不改 PATH。安装后重启对应 Agent，根据客户端提示检查并信任本地 Hook 或 MCP 服务。

```powershell
.\dist\starafter-windows-amd64.exe install --dry-run
.\dist\starafter-windows-amd64.exe install --agents dsh,antigravity,codex
.\dist\starafter-windows-amd64.exe install --agents codex --skills-only
```

`--dry-run` 只预览改动。`--skills-only` 保留现有 Hook 和 MCP 设置。安装器遇到同名冲突、无法解析的配置或被修改的托管文件会先停止。合并 JSON 时会整理缩进与键顺序。Codex 的 TOML 会保留已有注释。

| Agent | 默认接入方式 |
| --- | --- |
| DeepSeek Harness（dsh） | 用户级 Skill 调用 CLI，可选导入 MCP 示例 |
| Antigravity | Skill、PreInvocation Hook、MCP |
| Codex | Skill、UserPromptSubmit Hook、MCP |
| Claude Code | Skill、UserPromptSubmit Hook、MCP |
| Gemini CLI | Skill、BeforeAgent Hook、MCP |
| Cursor | Skill、MCP |
| OpenCode | Skill 调用 CLI |
| 其他兼容客户端 | `--agents generic` 安装共享 Skill，并提供 Rules 与 stdio MCP 示例 |

底层执行程序位于 `~/.starafter/bin/`，Windows 文件名为 `starafter.exe`。下面的命令都可以用该目录下的程序运行。

## 登录与偏好

```powershell
& "$HOME\.starafter\bin\starafter.exe" login
& "$HOME\.starafter\bin\starafter.exe" status
& "$HOME\.starafter\bin\starafter.exe" reminders off
& "$HOME\.starafter\bin\starafter.exe" reminders on
& "$HOME\.starafter\bin\starafter.exe" uninstall --dry-run
```

在 Linux 或 WSL 使用 `~/.starafter/bin/starafter status` 等命令。

- 优先复用本机 `gh` 当前登录的 github.com 账号。已有登录时直接运行 `status` 即可。不会把 CI 的 `GH_TOKEN` 或 `GITHUB_TOKEN` 当成个人账号。
- 如果还没有登录，可执行 `gh auth login --web` 在浏览器中授权。v0.1.2 未预置应用 ID，没有 `gh` 时需用自己的 GitHub App 运行 `starafter login --client-id <客户端ID>`。申请权限和配置方式见[浏览器登录说明](docs/integrations.md#device-login)。
- 同一系统用户下的各 Agent 共享账号偏好。选择「此账号不再提醒」后一直生效，直到执行 `reminders on`。这项设置只控制主动询问，之后对单个仓库发出的明确 Star 指令仍然有效。
- `logout` 只删除 StarAfter 保存的本地凭据。`uninstall` 清除接入配置，保留偏好与凭据。在 Windows 从已安装程序自身执行卸载时，程序文件会保留。可退出后手动删除或从完整包运行卸载。
- 跟随对话语言和系统区域设置，也可以设置 `STARAFTER_LANG=zh` 或 `en`。

## 触发范围

| 场景 | 行为 |
| --- | --- |
| “部署这个项目，成功后帮我点 Star” | 普通仓库成功后执行一次，Fork 需选择目标，迁移过的地址需重新确认 |
| “安装 bob/tool，给 alice/tool 点 Star” | 仅在 GitHub 核实 alice/tool 是其原始上游且安装地址未迁移时直接执行 |
| “帮我装这个 CLI” | 安装成功后显示仓库和账号，等待确认 |
| 只提供项目名称 | Agent 先从发布者官网或权威包元数据核实上游，不能确定就跳过 |
| 下载、克隆、阅读、失败、取消或间接依赖 | 跳过 |
| 私有、内部、已经 Star 或曾被插件观察到 Star 后又取消的仓库 | 不主动提醒 |

适用于本地、容器、服务器和云平台部署，也包括 CLI、桌面应用、插件、MCP Server 和 Skills 的安装。插件依赖宿主 Agent 判断任务是否成功及用户是否明确要求 Star。Hook 只负责提醒 Agent，单条命令退出成功不会自动写入。请只让可信的本地 Agent 使用这个工具。

GitHub 将自动标星列为排名滥用的示例，详见[可接受使用政策第 4 节](https://docs.github.com/zh/site-policy/acceptable-use-policies/github-acceptable-use-policies)。StarAfter 不提供一次同意后为任意项目持续标星的模式。

## 本地数据

无需自建服务，没有遥测。运行时由本机连接 GitHub。凭据来自 `gh` 或系统凭据库。按 GitHub 数字账号 ID 保存提醒偏好和已知 Star 的仓库 ID。待确认请求会临时保存仓库名与随机编号，10 分钟后失效，下一次访问该账号时清理。不会保存聊天内容和部署日志。

本机启用前在别处取消的 Star 无法追溯。Windows 与 WSL 的状态共享条件、各客户端路径及故障排查见[接入说明](docs/integrations.md)。构建、测试和发布方式见[开发说明](docs/development.md)。
