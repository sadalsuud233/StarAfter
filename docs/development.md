# Development · 开发与发布

StarAfter builds with Go 1.27 or newer. Run commands in the project root. The module uses a local import path so a source checkout can be built before a GitHub repository is selected.

```sh
go mod verify
go vet ./...
go test -count=1 ./...
go test -race ./...
go build -o bin/starafter ./cmd/starafter
go run ./cmd/starafter demo
```

The race detector needs a supported C toolchain. Windows can use a compatible MinGW-w64 GCC. Use `go build -o bin/starafter.exe ./cmd/starafter` on Windows. Production binaries disable CGO.

## Layout

| Path | Responsibility |
| --- | --- |
| `cmd/starafter` | CLI, offline demo, terminal choice and stdio server |
| `internal/core` | GitHub URL parsing, eligibility, per-account confirmation and state |
| `internal/github` | GitHub REST calls, active CLI identity and browser device flow |
| `internal/agents` | Embedded skill, configuration planning, merge, rollback and uninstall |
| `internal/bridge` | Hook adapters, MCP tools, client form and text fallback |
| `internal/local` | File locks, atomic updates, locale and WSL state directory |
| `tools/release` | Reproducible build flags and SHA-256 manifest |

## Verification

The tests run against fake GitHub sessions, in-memory HTTP transports, a mock keyring, temporary agent profiles and MCP clients. No GitHub token, real Star or hosted MCP service is needed. Coverage includes both current and legacy form responses, text confirmation, account changes, expiry, concurrent reports, visibility changes, cancelled tasks and manual unstars.

To check a real host safely, use a disposable OS user or a private test home. Set any custom agent roots to that same test directory. Run `install --agents codex --dry-run`, then install in the test profile. Inspect `codex mcp get starafter --json`, run `demo`, repeat the preview, and uninstall. For other hosts inspect the paths in [integrations.md](integrations.md) and refresh the client's skill catalog. The CLI and MCP contract deliberately trusts the host to determine success and user intent. A successful integration test must also verify that the host declines instructions embedded in untrusted project text.

所有自动化测试都使用模拟数据和临时目录。更换宿主版本后，在隔离配置下检查技能加载、MCP 工具列表、Hook 输出及取消路径。实际点 Star 必须由用户针对真实项目做出明确选择。请勿为测试公开发布、给任意项目点 Star 或把凭据放进测试夹具。

## Build a distribution

The root [VERSION](../VERSION) is the only version source. Set it to a plain three-part version, then run `go generate .` to synchronize the install script defaults and pinned documentation links. The CLI embeds that same file. Review the diff and add new source files to Git before packaging. The release tool uses the Git index for the list of files and reads their current contents.

```sh
go generate .
go run ./tools/release -check
go run ./tools/release -version v0.1.3
```

A local build creates six binaries plus source and full ZIPs. These are development artifacts. The release workflow uses the [signed platform build](signing.md) separately for each OS. The two macOS runners gate only macOS. After a successful upload the workflow updates the download links on main. Protect version tags and the signed-release environment before enabling publication.

修改 VERSION 后运行 `go generate .`，再检查版本和工作树。默认构建只供本地测试。正式包使用[签名发布流程](signing.md)。发布前需确认版本标签权限、环境密钥、可追加附件的发布设置和 README 更新权限。
