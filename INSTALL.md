# Install StarAfter for a user

[中文](#让-agent-安装-starafter) · [English README](README.md) · [中文 README](README.zh-CN.md)

Use these steps only when the person has asked to install StarAfter itself. Installing this tool never grants consent to star any repository, including this one.

**v0.1.1 supports Windows, Linux and WSL downloads.** macOS binaries are on hold pending native tests. On a Mac, tell the user about this limitation before proceeding with any source build.

The [v0.1.1 release](https://github.com/sadalsuud233/StarAfter/releases/tag/v0.1.1) offers single binaries and a [complete ZIP](https://github.com/sadalsuud233/StarAfter/releases/download/v0.1.1/StarAfter-v0.1.1-full.zip). Verify the selected download against the release's [SHA256SUMS](https://github.com/sadalsuud233/StarAfter/releases/download/v0.1.1/SHA256SUMS) before running it. The scripts in a source ZIP default to `sadalsuud233/StarAfter` for downloads.

1. Use the repository the user supplied. Work from a trusted checkout or extracted bundle. Operate under the current OS user. Keep the person's other projects and existing settings intact.
2. Select the matching release executable in `dist/`. If using a downloaded executable, compare its SHA-256 with the exact filename in the same release's `SHA256SUMS`. An alternative from a checkout with Go 1.26+ is `go run ./cmd/starafter`. The bundled scripts select the platform, verify a release download or build locally.
3. Preview `install --dry-run`. The Windows script uses `.\install.ps1 -DryRun`. The Linux and WSL command is `sh ./install.sh --dry-run`. Honor an explicit agent selection with `--agents codex,dsh,antigravity` or equivalent. By default the installer detects known clients. It falls back to the shared skill if none are found.
4. Run the same command without the dry-run switch. On Windows with scripts disabled use the matching EXE directly. If a configuration conflict prevents the requested integration, preserve it and use `--skills-only` where supported. Report what was skipped. Never overwrite or erase the user's files to force an install.
5. Verify the installed binary with `version` and `demo` using a blank response. Confirm a second install preview is unchanged. Tell the user which integrations were installed and which clients need a restart or a trust decision.
6. If sign-in is needed, give the user the path to the local `login` command. Keep device codes and credentials in their terminal. Do not run a real Star as a test.

## 让 Agent 安装 StarAfter

只有用户要求安装 StarAfter 本身时才执行以下步骤。安装插件不代表同意给任何仓库点 Star。

**v0.1.1 提供 Windows、Linux 和 WSL 下载。** macOS 等待实机测试，暂缓发布。在 Mac 上从源码构建前，请先向用户说明这一限制。

可从 [v0.1.1 发布页](https://github.com/sadalsuud233/StarAfter/releases/tag/v0.1.1) 下载单个程序或[完整 ZIP](https://github.com/sadalsuud233/StarAfter/releases/download/v0.1.1/StarAfter-v0.1.1-full.zip)。运行前用发布页的 [SHA256SUMS](https://github.com/sadalsuud233/StarAfter/releases/download/v0.1.1/SHA256SUMS) 核对下载文件。源码 ZIP 中的脚本默认从 `sadalsuud233/StarAfter` 下载程序。

1. 使用用户给出的仓库，在可信的本地副本或已解压的完整包中操作。使用当前系统用户权限。
2. 在 `dist/` 中选择对应系统与架构的程序。从发布页单独下载时，先用同版本的 `SHA256SUMS` 验证文件。已安装 Go 1.26 及以上版本的源码环境也可以使用 `go run ./cmd/starafter`。
3. 先预览。Windows x64 使用 `.\dist\starafter-windows-amd64.exe install --dry-run` 或 `.\install.ps1 -DryRun`。Linux 和 WSL 使用 `sh ./install.sh --dry-run`。默认自动检测，用户指定范围时加 `--agents dsh,antigravity,codex` 等选项。
4. 去掉预览参数执行安装。遇到已有配置冲突时保留原文件，可使用 `--skills-only` 接入，并说明跳过了哪些配置。不要为了安装而清空原有配置或修改系统执行策略。
5. 用安装后的程序运行 `version` 和 `demo`。演示时按回车跳过。再次运行安装预览，确认无重复修改。告知用户已接入哪些客户端，以及是否需要重启或信任提示。
6. 登录由用户在自己的终端完成。不要在对话中索取凭据或设备码，不要用真实 Star 测试安装。
