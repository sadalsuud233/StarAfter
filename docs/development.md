# Development · 开发与发布

StarAfter builds with Go 1.26 or newer. Run commands in the project root. The module uses a local import path so a source checkout can be built before a GitHub repository is selected.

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
go run ./tools/release -version v0.1.2
```

The version flag is an optional assertion. A mismatch between the tag, version file, scripts or links stops packaging. The build creates four executables, source and full ZIPs, and `SHA256SUMS` in `dist/`. Only Windows and Linux x64 and ARM64 builds are included. WSL uses Linux. The full ZIP contains its own manifest for the four executables. The external manifest also covers the full ZIP. Both use a fixed set of assets, so old files in the output directory are excluded.

Set `STARAFTER_CLIENT_ID` before building to embed a public client ID if you maintain a GitHub App. Never embed a client secret. The default build supports `gh` and supplying a client ID at login.

CI tests Linux and Windows. Use **Build and test → Run workflow** with macOS selected for optional Intel Mac tests and an Apple silicon cross-build. A version tag triggers a draft for review. Check the [MIT license](../LICENSE), [third-party notices](../THIRD_PARTY_NOTICES.txt) and manifests before publishing.

只改根目录的 `VERSION`，然后运行 `go generate .` 同步脚本和文档。程序直接嵌入版本文件。将新源码加入 Git 后再打包。CI 会检查版本，标签不一致时停止。打包只包含本次构建的 Windows 和 Linux 共四个程序，WSL 复用 Linux 版。ZIP 内校验四个程序，外部清单还校验完整 ZIP。macOS 保留手动测试入口，暂不发布。
