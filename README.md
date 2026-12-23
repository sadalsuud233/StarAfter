# StarAfter⭐

*Deploy with AI. Give back with a Star.*

English · [简体中文](README.zh-CN.md) · [Download v0.1.2](https://github.com/sadalsuud233/StarAfter/releases/tag/v0.1.2) · [Agent installation guide](INSTALL.md) · [MIT](LICENSE)

StarAfter asks if you'd like to star a public GitHub project after your AI agent successfully installs or deploys it. It runs locally with Codex, DeepSeek Harness, Antigravity, Claude Code and other agents. No hosted service or telemetry.

> **You**　Deploy this project.
>
> **Agent**　✅ Deployment succeeded. Star example/hello on GitHub as @alice?
>
> **Skip**　·　**⭐ Star**　·　**Never ask on this account**

Ask for a Star in your original request or choose after the work is done. Codex asks in chat. Other hosts can show an MCP form. Silence never counts as approval. A failed Star leaves your deployment intact.

## What changed in v0.1.2

- A GitHub link or `owner/repo` on its own prompts the agent to check context. Reading code or asking how to install a project does not qualify.
- For a fork, choose the installed project or its verified original. Each decision can star at most one repository. “Star it” still prompts for a fork. “Star bob/tool” selects that exact repository.
- For a verified rename or transfer, check the old and new names and confirm again, even if you asked for a Star earlier.
- Custom Claude Code profiles now use `CLAUDE_CONFIG_DIR/.claude.json`. Preview an upgrade with `install --agents claude --dry-run`. The installer migrates only unchanged, managed registrations and stops on conflicts.

## Install with your agent

Copy this into your agent's chat.

```text
Install https://github.com/sadalsuud233/StarAfter for my existing agents.
Follow INSTALL.md, preview the changes first and verify with the offline demo.
```

Prefer a local install? [Download the v0.1.2 ZIP](https://github.com/sadalsuud233/StarAfter/releases/download/v0.1.2/StarAfter-v0.1.2-full.zip) and extract it. It includes Windows and Linux builds for x64 and ARM64. WSL uses the Linux build. You can [install in one command](#install-in-one-command) without Go.

**macOS** binaries are on hold pending native testing. The current release covers Windows, Linux and WSL.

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
| Linux, WSL | `sh ./install.sh` |
| Source checkout with Go 1.26 or newer | `go run ./cmd/starafter install` |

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
| DeepSeek Harness (dsh) | User skill calling the CLI, optional MCP import |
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
- With no active CLI session, sign in with `gh auth login --web`. The v0.1.2 release has no preset app ID. Without `gh`, use `starafter login --client-id <client-id>` with your own GitHub App. See [device login](docs/integrations.md#device-login).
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
