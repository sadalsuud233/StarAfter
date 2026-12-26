# StarAfter⭐

*Deploy with AI. Give back with a Star.*

English · [简体中文](README.zh-CN.md) · [Download v0.1.3](https://github.com/sadalsuud233/StarAfter/releases/tag/v0.1.3) · [Agent installation guide](INSTALL.md) · [MIT](LICENSE)

StarAfter asks if you'd like to star a public GitHub project after your AI agent successfully installs or deploys it. It runs locally with Codex, DeepSeek Harness, Antigravity, Claude Code and other agents. No hosted service or telemetry.

> **You**　Deploy this project.
>
> **Agent**　✅ Deployment succeeded. Star example/hello on GitHub as @alice?
>
> **Skip**　·　**⭐ Star**　·　**Never ask on this account**

Ask for a Star in your original request or choose after the work is done. Codex asks in chat. Other hosts can show an MCP form. Silence never counts as approval. A failed Star leaves your deployment intact.

## What changed in v0.1.3

Hooks filter quoted content, deployment reports and negated requests in English and Chinese. The agent checks the context of each request. After a verified update, StarAfter keeps one previous build for rollback. Preview redundant copies with `starafter cleanup --dry-run`. Locked files are deferred and unverified files require individual approval.

Windows Gemini CLI hooks now use PowerShell. The installer probes hooks and registers compatible DSH profiles. Run `starafter` in a terminal for the menu or `doctor --json` for offline checks. See [management](docs/management.md) and [signing](docs/signing.md) for encrypted backups and updates.

[Downloads by platform](DOWNLOADS.md) · [Maintainer handbook](docs/maintainer.md)

The standard installer installs only StarAfter. Separate Key Manager and Release Assistant downloads are for maintainers. Their optional desktop views require local Python 3 with Tk.

Key Manager supports an opt-in single USB mode with a separate recovery drill. Losing that disk can mean losing the root key permanently. See the [backup options](docs/maintainer.md).

## Install with your agent

Copy this into your agent's chat.

```text
Install https://github.com/sadalsuud233/StarAfter for my existing agents.
Follow INSTALL.md, preview the changes first and verify with the offline demo.
```

[v0.1.3 ZIP](https://github.com/sadalsuud233/StarAfter/releases/tag/v0.1.3) · Platforms ship independently for x64 and ARM64. WSL uses Linux.

<!-- availability -->

| Program | Windows | Linux / WSL | macOS |
| --- | --- | --- | --- |
| StarAfter | [ZIP ✓](https://github.com/sadalsuud233/StarAfter/releases/download/v0.1.3/StarAfter-v0.1.3-windows.zip) · [SIG](https://github.com/sadalsuud233/StarAfter/releases/download/v0.1.3/StarAfter-v0.1.3-windows.zip.sig.json) · [SHA](https://github.com/sadalsuud233/StarAfter/releases/download/v0.1.3/SHA256SUMS-windows) | [ZIP ✓](https://github.com/sadalsuud233/StarAfter/releases/download/v0.1.3/StarAfter-v0.1.3-linux.zip) · [SIG](https://github.com/sadalsuud233/StarAfter/releases/download/v0.1.3/StarAfter-v0.1.3-linux.zip.sig.json) · [SHA](https://github.com/sadalsuud233/StarAfter/releases/download/v0.1.3/SHA256SUMS-linux) | Pending |
| Key Manager | [ZIP ✓](https://github.com/sadalsuud233/StarAfter/releases/download/v0.1.3/StarAfter-key-manager-v0.1.3-windows.zip) · [SIG](https://github.com/sadalsuud233/StarAfter/releases/download/v0.1.3/StarAfter-key-manager-v0.1.3-windows.zip.sig.json) · [SHA](https://github.com/sadalsuud233/StarAfter/releases/download/v0.1.3/SHA256SUMS-key-manager-windows) | [ZIP ✓](https://github.com/sadalsuud233/StarAfter/releases/download/v0.1.3/StarAfter-key-manager-v0.1.3-linux.zip) · [SIG](https://github.com/sadalsuud233/StarAfter/releases/download/v0.1.3/StarAfter-key-manager-v0.1.3-linux.zip.sig.json) · [SHA](https://github.com/sadalsuud233/StarAfter/releases/download/v0.1.3/SHA256SUMS-key-manager-linux) | Pending |
| Release Assistant | [ZIP ✓](https://github.com/sadalsuud233/StarAfter/releases/download/v0.1.3/StarAfter-release-assistant-v0.1.3-windows.zip) · [SIG](https://github.com/sadalsuud233/StarAfter/releases/download/v0.1.3/StarAfter-release-assistant-v0.1.3-windows.zip.sig.json) · [SHA](https://github.com/sadalsuud233/StarAfter/releases/download/v0.1.3/SHA256SUMS-release-assistant-windows) | [ZIP ✓](https://github.com/sadalsuud233/StarAfter/releases/download/v0.1.3/StarAfter-release-assistant-v0.1.3-linux.zip) · [SIG](https://github.com/sadalsuud233/StarAfter/releases/download/v0.1.3/StarAfter-release-assistant-v0.1.3-linux.zip.sig.json) · [SHA](https://github.com/sadalsuud233/StarAfter/releases/download/v0.1.3/SHA256SUMS-release-assistant-linux) | Pending |

<!-- /availability -->

## Try it offline

From an extracted bundle with a `dist` directory, run the demo with a temporary simulated account. It makes no network request or agent configuration change.

```powershell
.\dist\starafter-windows-amd64.exe demo
.\dist\starafter-windows-amd64.exe demo --fork --moved
```

On Linux and WSL use the matching Linux binary. Restore its execute bit with `chmod u+x` if necessary. Pick `amd64` for x64 computers and `arm64` for ARM64 systems.

## Install in one command

| Environment | Run from the project root |
| --- | --- |
| Windows x64 bundle | `.\dist\starafter-windows-amd64.exe install` |
| Windows ARM64 bundle | `.\dist\starafter-windows-arm64.exe install` |
| Windows PowerShell script | `.\install.ps1` |
| Linux, WSL, macOS | `sh ./install.sh` |
| Source checkout with Go 1.27 or newer | `go run ./cmd/starafter install` |

The scripts verify bundled binaries with SHA-256. In a source checkout or GitHub source ZIP they build with Go if available, otherwise they download and verify the matching StarAfter release. If Windows restricts scripts, use the EXE directly. A single downloaded release binary can run `install` on its own.

The installer detects configuration directories and commands on PATH. It runs as the current user and leaves PATH unchanged. Restart your agents, then review any hook or MCP trust prompts.

```sh
sh ./install.sh --dry-run
sh ./install.sh --agents dsh,antigravity,codex
sh ./install.sh --agents codex --skills-only
```

Use `--dry-run` to preview and `--skills-only` to leave hook and MCP settings alone. Conflicting registrations, invalid configuration or modified managed files stop installation. JSON merges normalize formatting and key order. The Codex TOML edit preserves existing comments.

| Agent | Default integration |
| --- | --- |
| DeepSeek Harness (dsh) | Skill and managed MCP on compatible profiles |
| Antigravity | Skill, PreInvocation hook, MCP |
| Codex | Skill, UserPromptSubmit hook, MCP |
| Claude Code | Skill, UserPromptSubmit hook, MCP |
| Gemini CLI | Skill, BeforeAgent hook, MCP |
| Cursor | Skill, MCP |
| OpenCode | Skill calling the CLI |
| Other compatible clients | `--agents generic` installs a shared skill and generates Rules and stdio MCP examples |

## Sign in and manage reminders

```sh
~/.starafter/bin/starafter login
~/.starafter/bin/starafter status
~/.starafter/bin/starafter reminders off
~/.starafter/bin/starafter reminders on
~/.starafter/bin/starafter uninstall --dry-run
```

On Windows use `& "$HOME\.starafter\bin\starafter.exe" status` and the same subcommands.

- A signed-in GitHub CLI account for github.com takes precedence. Start with `status` if you already use `gh`. The tool ignores automation credentials from `GH_TOKEN` and `GITHUB_TOKEN`.
- With no active CLI session, sign in with `gh auth login --web`. The v0.1.3 release has no preset app ID. Without `gh`, use `starafter login --client-id <client-id>` with your own GitHub App. See [device login](docs/integrations.md#device-login).
- Agents under one OS user share preferences per GitHub account. **Never ask** persists until `reminders on`. A new explicit instruction to star a particular project still works.
- `logout` removes the StarAfter credential from the OS keyring. `uninstall` removes managed integrations and keeps preferences and credentials. On Windows, uninstalling from the running installed executable leaves that file in place. Delete it after exit or uninstall from a separate release binary.
- The conversation language and system locale choose English or Chinese. Use `STARAFTER_LANG=en` or `zh` to set the CLI language.

## What triggers a Star

| Situation | Behavior |
| --- | --- |
| “Deploy this and star it if successful” | Star an unambiguous project after success. Ask for a choice on a fork or after a move |
| “Install bob/tool and star alice/tool” | Act directly only if GitHub confirms alice/tool is the original of bob/tool and the install address has not moved |
| “Install this CLI” | Show the repository and account and wait for a choice |
| Project name only | Verify upstream from the publisher’s website or authoritative package metadata. Skip if ambiguous |
| Read, download, clone, failure, cancellation or indirect dependency | Skip |
| Private, internal, already starred or previously observed and later unstarred | No unsolicited prompt |

Local, Docker, server and cloud deployments are supported, as are installations of CLIs, desktop apps, plugins, MCP servers and skills. The host agent is responsible for recognizing success and explicit user intent. Hooks send reminders only. The exit code of an individual shell command never triggers a Star. Use trusted local agents.

GitHub lists automated starring as an example of rank abuse in its [Acceptable Use Policies, section 4](https://docs.github.com/en/site-policy/acceptable-use-policies/github-acceptable-use-policies#4-spam-and-inauthentic-activity-on-github). StarAfter has no blanket approval mode.

## Local data

No hosted service or telemetry. The runtime connects directly to GitHub. Credentials come from `gh` or the OS keyring. The local state contains a reminder preference and known starred repository IDs per numeric GitHub account ID. Temporary confirmation records include the repository name and a random ticket. Tickets expire in ten minutes and are pruned on the next access for that account. Prompts and deployment logs are never saved.

Stars removed before StarAfter observed them cannot be detected. See the [integration guide](docs/integrations.md) for WSL sharing, client paths and troubleshooting, and [development notes](docs/development.md) for builds, tests and releases.
