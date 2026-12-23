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

```sh
go run ./tools/release -version v0.1.1
```

Six executables and `SHA256SUMS` appear in `dist/`. Set `STARAFTER_CLIENT_ID` before building to embed a public client ID if you maintain a GitHub App. The device flow needs no client secret. Avoid putting any secret in build flags. An unconfigured build can use `gh` or the user's client ID at login.

The CI workflow runs unit tests and installation previews on Linux and Windows. During the macOS release pause, use **Build and test → Run workflow** with the macOS option enabled to test on an Intel Mac and cross-compile for Apple silicon. A matching Git tag creates a draft for manual review. Bump the version string and script defaults together before tagging.

The project uses the [MIT license](../LICENSE). Review the [third-party notices](../THIRD_PARTY_NOTICES.txt) before publishing. The draft includes all build targets. For v0.1.1, publish only the four Windows and Linux binaries. Exclude both Darwin files from individual downloads and the ZIP. The internal checksum file covers the four programs. The external file also covers the ZIP. For a fork, set `STARAFTER_REPO` or pass `-Repository` to download from your own releases.

本项目采用 [MIT 许可证](../LICENSE)。推送版本标签后会生成包含所有构建目标的草稿。v0.1.1 暂缓发布 macOS 程序，发布前从单独下载项和 ZIP 内移除两个 Darwin 文件，重新生成校验清单。ZIP 内覆盖四个程序，发布页额外覆盖 ZIP 本身。可在 GitHub Actions 手动运行 Build and test，勾选 macOS 选项恢复实机验证。
