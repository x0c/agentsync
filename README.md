**Languages:** English | [简体中文](README.zh-CN.md)

<p>
  <img src="docs/images/icon.png" alt="AgentSync icon" width="72" height="72" />
</p>

# agentsync

<!-- no-claude-badge:start -->
[![Anthropic Claude: Prohibited](https://img.shields.io/badge/Anthropic_Claude-Prohibited-dc2626.svg)](./LICENSE)
<!-- no-claude-badge:end -->

**Stop copy-pasting rules, skills, and MCP configs between AI coding agents.**

Maintain one local source of truth in `~/.config/agentsync/` and sync it automatically across **27 AI coding agents** — including Claude Code, Cursor, Codex, OpenCode, Gemini CLI, Devin Local, and Zed — plus the shared `~/.agents` entry. Ships as a single lightweight binary with a built-in local Web UI.

[![CI](https://github.com/x0c/agentsync/actions/workflows/ci.yml/badge.svg)](https://github.com/x0c/agentsync/actions/workflows/ci.yml) [![Release](https://img.shields.io/github/v/release/x0c/agentsync)](https://github.com/x0c/agentsync/releases/latest) [![License: MITNC-1.0](https://img.shields.io/badge/License-MITNC--1.0-red.svg)](LICENSE)

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/ui-demo-dark.gif" />
  <img src="docs/images/ui-demo-light.gif" alt="AgentSync Web UI walkthrough — inspect startup context token budgets, browse docs and knowledge graph, control skills and probed MCP tools per agent, and roll back sync snapshots" />
</picture>

*Built-in local Web UI (`agentsync ui`) — adapts automatically to Light and Dark mode, supports English & Chinese, and exits cleanly 30 seconds after you close the tab.*

> **Local-first by design:** 100% local execution · zero telemetry · read-only preview (`agentsync --check`) · automatic backup snapshots (`agentsync --rollback latest`).

## What it does

- **Edit once, sync everywhere:** Keep one global `AGENTS.md`, one `skills/` directory (including scripts and references), and one `mcp.json`. `agentsync` links or translates them into each installed agent's native format — and skips agents you don't use.
- **Auto-sync in the background:** Running `agentsync` once syncs immediately and registers a lightweight background watcher (`launchd` on macOS, `systemd --user` on Linux, Scheduled Task on Windows), so future edits stay in sync automatically.
- **Visual Web UI & token budget inspector:** Run `agentsync ui` to see exactly how many startup tokens each agent loads — including live **MCP tool schema probing** (distinguishing eager vs. deferred loading), a Markdown docs editor with an interactive **Knowledge Graph**, and one-click per-agent Skill/MCP toggles.
- **Per-agent rules & bidirectional sync:** Need extra rules for just one agent? Drop a file in `instructions/<runtime>.md` (e.g. `instructions/cursor.md`). Direct edits to managed copies (like Cursor `.mdc` or split Antigravity files) merge back safely via three-way merge without silently overwriting conflicts.
- **Safe on existing configs:** Existing rules, skills, and MCP servers are merged before writing, every replaced file is backed up to a timestamped snapshot, and MCP secrets stay strictly local and redacted in the UI.

<details>
<summary><strong>Supported AI coding agents (27 runtimes + shared <code>~/.agents</code>)</strong></summary>

Claude Code, Codex, OpenCode, Gemini CLI, Antigravity, Qwen Code, Copilot CLI, Kimi Code, Grok CLI, Amp, Crush, Goose, Factory Droid, iFlow, Kilo, Pi, dsh, Cursor, Windsurf (legacy Cascade), Devin Local, Zed, CodeBuddy, Qoder, Junie, Kiro, JoyCode, and Aider Desk, plus the shared `~/.agents` entry.

Support varies by agent — see [instruction and skill paths](docs/agent_runtime_global_paths.md) and [MCP paths and formats](docs/agent_runtime_mcp_paths.md).

</details>

## Install

**Supported platforms:** macOS, Linux, and Windows (`arm64` / `amd64`).

**macOS / Linux — Homebrew:**

```sh
brew install --cask x0c/tap/agentsync
```

**macOS / Linux — shell:**

```sh
curl -fsSL https://raw.githubusercontent.com/x0c/agentsync/main/install.sh | sh
```

**Windows — PowerShell:**

```powershell
irm https://raw.githubusercontent.com/x0c/agentsync/main/install.ps1 | iex
```

<details>
<summary>Other install options (Go, manual download, custom install directory)</summary>

- **Go 1.25.8+ (any OS):**
  ```sh
  go install github.com/x0c/agentsync@latest
  ```
  Add Go's bin directory to `PATH` if needed (`~/go/bin` on macOS/Linux; `%USERPROFILE%\go\bin` on Windows).
- **Manual binary download:** Download and extract a [release archive](https://github.com/x0c/agentsync/releases/latest) (SHA-256 checksums included) and place `agentsync` on `PATH`.
- **Custom install path:** The shell and PowerShell installers verify SHA-256 checksums before installing. Set `AGENTSYNC_INSTALL_DIR` to override the default (`~/.local/bin` on macOS/Linux; `%LOCALAPPDATA%\Programs\agentsync\bin` on Windows, automatically added to user `PATH`).

</details>

## Quick Start

### 1. Preview and sync your existing configs

```sh
agentsync --check   # preview changes without modifying any files
agentsync           # sync once and enable background auto-sync
```

![Run agentsync once to sync rules, skills, and MCP](docs/images/demo.gif)

*A real isolated Claude Code + Codex run; output excerpted for readability.*

On the first run, `agentsync` merges your existing instructions, gathers your skill folders, and imports your MCP servers into `~/.config/agentsync/` (`%USERPROFILE%\.config\agentsync\` on Windows), then writes or links them back to every installed agent.

From then on, edit only these four locations:

| Path in `~/.config/agentsync/` | What you manage once |
|---|---|
| `AGENTS.md` | Shared global rules for every agent |
| `skills/` | Complete skill folders (including scripts and references) |
| `mcp.json` | MCP servers (translated into each agent's format) |
| `instructions/<runtime>.md` | Optional extra rules for a single agent (e.g. `instructions/cursor.md`) |

### 2. Open the local Web UI

```sh
agentsync ui
```

Opens locally at `http://127.0.0.1:3847` (`--addr` to customize, `--no-open` to skip opening the browser). Features include:

- **Overview:** Switch between installed agents (or a project repo) to see the exact startup context token breakdown across global rules, per-agent overlays, skill index descriptions, and probed MCP tool schemas.
- **Docs & Knowledge Graph:** Read or edit `AGENTS.md`, per-agent overlays, and linked `docs/` with live outline, backlinks, hierarchy view, 1-hop focus walk, and broken-link/orphan diagnostics.
- **Skills & MCP:** Toggle individual skills and MCP servers per agent with instant save and Undo, probe live MCP tool schemas (stdio, Streamable HTTP, SSE), and inspect per-tool token counts without exposing secret env/header values.
- **Sync & History:** Run dry-run previews, toggle the background watcher, adopt merge drafts, and roll back any backup snapshot in one click.

## Command Reference

| Need | Command |
|---|---|
| Sync once and ensure background auto-sync is running | `agentsync` |
| Preview changes without writing | `agentsync --check` |
| Open the local Web UI | `agentsync ui [--addr 127.0.0.1:3847] [--no-open]` |
| Inspect effective runtime context & tokens in CLI | `agentsync inspect [--runtime <name>] [--repo <path>] [--json]` |
| Manage background watcher service | `agentsync watch <enable\|disable\|status>` |
| Run watcher in the foreground | `agentsync --watch` |
| Sync once without registering background watcher | `agentsync --no-watch` |
| Restore the latest backup snapshot | `agentsync --rollback latest` |
| Link a project's `CLAUDE.md` to its `AGENTS.md` | `agentsync --repo` |
| Manage canonical skills from the CLI | `agentsync skill <list\|get\|set\|delete>` |
| Install or remove owner-scoped skills (for plugins) | `agentsync skill <install\|remove\|status>` |
| Manage canonical MCP servers from the CLI | `agentsync mcp <list\|get\|set\|delete>` |
| Print the version | `agentsync --version` |

See the [workflow guide](docs/AGENTSYNC_GUIDE.md) for batch repository sync (`--all`), filtering rules, background service details, and troubleshooting.

## How Sync & Safety Work

- **Global by default:** `agentsync` manages global machine-local configs; project repositories are handled separately via `agentsync --repo`.
- **Antigravity custom agents:** Put `<name>.md` or `<name>/agent.md` in `~/.config/agentsync/antigravity/agents/`. Global sync links each definition into `~/.gemini/config/agents/` and leaves your own files intact.
- **Smart format handling:** Uses symlinks where possible, and automatically adapts when an agent needs a special format — Cursor receives a managed `.mdc` rule with `alwaysApply`, and large Antigravity rules (> 22 KB) split automatically to avoid its 24 KB per-file truncation limit.
- **Safe backups & privacy:** Every overwritten file is saved to a collision-resistant snapshot (`--rollback latest` skips no-op backups). `mcp.json` stays local and outward-only so tokens never leak between machines.

<details>
<summary><strong>Under-the-hood details (three-way merge, filtering, Windows links, limits)</strong></summary>

- **Per-agent filtering (`sync-policy.json`):** Exclude specific MCP servers, skills, or instructions for any agent without removing them from the canonical source. See [filtering](docs/AGENTSYNC_GUIDE.md#global-synchronization).
- **Per-agent instruction fragments (`instructions/<runtime>.md`):** Appends a marked overlay block and writes a managed copy for that agent while keeping other agents symlinked. Cursor preserves `alwaysApply` frontmatter; Windsurf warns above its 6,000-character `global_rules.md` limit. See [per-tool instructions](docs/AGENTSYNC_GUIDE.md#per-tool-instruction-fragments).
- **Bidirectional three-way merge:** Direct edits to managed copies (such as overlay targets, Cursor `.mdc`, or split Antigravity parts) reconcile cleanly against the last synced baseline. Shared edits flow back to `AGENTS.md`, overlay edits stay in `instructions/<runtime>.md`, and overlapping conflicts produce a reviewable merge draft (`agentsync --adopt <draft>`) instead of overwriting.
- **Windows links:** Skill directories link via symbolic link first, then NTFS directory junction, and report a clear message naming Windows Developer Mode if neither is available.
- **Git / Syncthing hygiene:** `.gitignore` / `.stignore` entries protecting `mcp.json` are added only when `~/.config/agentsync/` is already a Git repo (`.git`) or Syncthing folder (`.stfolder`).
- **MCP compatibility:** OpenCode keeps existing v1 and v2 server layouts and disabled states. Kimi Code uses native transport settings. Goose reports unsupported SSE instead of treating it as HTTP. See the [runtime-specific safeguards](docs/agent_runtime_mcp_paths.md#runtime-local-restrictions).
- **Preservation guarantees:** Unrelated settings in mixed config files (including Codex per-server auth/restrictions) are preserved. See [preservation boundaries](docs/AGENTSYNC_KNOWLEDGE_BASE.md) and [Cursor loading limits](docs/AGENTSYNC_GUIDE.md#cursor-rules-visible-in-settings-but-absent-from-the-prompt).

</details>

Questions or a missing agent? [Open an issue](https://github.com/x0c/agentsync/issues) with the agent name, OS, and redacted output. Contributor instructions: [AGENTS.md](AGENTS.md).

## FAQ

### How do I keep `CLAUDE.md`, `AGENTS.md`, skills, and MCP configs in sync across Claude Code, Cursor, Codex, and Windsurf?

Maintain one canonical source in `~/.config/agentsync/` (`AGENTS.md`, `skills/`, `mcp.json`, and optional `instructions/<runtime>.md`), preview with `agentsync --check`, and run `agentsync` (which also enables background auto-sync). Inside a project repository, run `agentsync --repo` to link `CLAUDE.md` to `AGENTS.md`.

### Is `agentsync` safe to run on existing configs? Does it upload my `mcp.json` secrets?

Yes. `agentsync` runs 100% locally with zero telemetry and never uploads your rules, skills, or MCP tokens. Existing content is merged before writing, every replaced file is saved in a backup snapshot you can restore via `agentsync --rollback latest`, and `agentsync --check` previews everything read-only.

### How is `agentsync` different from manual symlinks?

Plain symlinks break when agents require different formats or enforce file-size limits. `agentsync` automatically generates Cursor `.mdc` rules with `alwaysApply`, splits Antigravity rules above its 24 KB limit, handles Windows symlinks/junctions, translates MCP schemas across JSON/TOML/YAML, supports per-agent overlays and filtering, and includes a local Web UI to inspect startup token budgets.

## 🧩 Related Tools in the AI Coding Suite

If you run multiple AI coding agents daily, check out the rest of the local-first toolkit:

| Repository | Description |
| :--- | :--- |
| **[corral](https://github.com/corral-dev/corral)** | Run Claude Code, Codex, OpenCode, Cursor & Pi side-by-side in a terminal session manager, then continue from iPhone or Mac. |
| **[subswap](https://github.com/x0c/subswap)** | Check remaining quota and switch Claude Code, Codex, Cursor, Kimi Code & OpenCode accounts without logging out. |
| **[repomem](https://github.com/x0c/repomem)** | Navigable project memory toolkit (`repomem-xray`, `repomem-sync`, `repomem-compact`) so coding agents don't rediscover your repo every session. |
| **[seshkit](https://github.com/x0c/seshkit)** | Parse and export local Claude Code, Codex CLI, and Cursor session transcript files from disk. |

## License

[MITNC-1.0](LICENSE)
