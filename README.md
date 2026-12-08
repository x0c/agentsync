**Languages:** English | [简体中文](README.zh-CN.md)

<p>
  <img src="docs/images/icon.png" alt="AgentSync icon" width="72" height="72" />
</p>

# agentsync

**One command to share rules, skills, and MCP configs across your AI tools.**

Keep one copy across Claude Code, Codex, OpenCode, Gemini CLI, Antigravity, Qwen Code, Copilot CLI, Kimi Code, Grok CLI, Amp, Crush, Goose, Factory Droid, iFlow, Kilo, Pi, dsh, Cursor, Windsurf, Zed, CodeBuddy, Qoder, Junie, Kiro, JoyCode, and Aider Desk, plus the shared `~/.agents` entry. A lightweight standalone binary.

[![CI](https://github.com/x0c/agentsync/actions/workflows/ci.yml/badge.svg)](https://github.com/x0c/agentsync/actions/workflows/ci.yml) [![Release](https://img.shields.io/github/v/release/x0c/agentsync)](https://github.com/x0c/agentsync/releases/latest) [![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

![Run agentsync once to sync rules, skills, and MCP](docs/images/demo.gif)

*A real Claude Code + Codex run; output excerpted for readability.*

> **Local-first by design:** 100% local execution · zero telemetry · dry-run preview (`agentsync --check`) · automatic backup snapshots with `agentsync --rollback latest`.

## Install

**Windows — PowerShell:**

```powershell
irm https://raw.githubusercontent.com/x0c/agentsync/main/install.ps1 | iex
```

**macOS / Linux — shell:**

```sh
curl -fsSL https://raw.githubusercontent.com/x0c/agentsync/main/install.sh | sh
```

The installers download the matching release archive (`agentsync_windows_<arch>.zip` on Windows, `agentsync_<os>_<arch>.tar.gz` on macOS/Linux) and verify its SHA-256 checksum before installing. `AGENTSYNC_INSTALL_DIR` overrides the default (`%LOCALAPPDATA%\Programs\agentsync\bin` on Windows, `~/.local/bin` on macOS/Linux); the Windows installer adds it to the user PATH.

**macOS / Linux — Homebrew:**

```sh
brew install --cask x0c/tap/agentsync
```

**Any OS — Go 1.25.8+:**

```sh
go install github.com/x0c/agentsync@latest
```

Add Go's bin directory to PATH if needed (usually `~/go/bin`; `%USERPROFILE%\go\bin` on Windows).

**Without an installer or Go:** download and extract a [release binary](https://github.com/x0c/agentsync/releases/latest), then put it on PATH. Available for macOS and Linux (arm64 / amd64), and Windows (arm64 / amd64). Checksums are included.

## Run

First preview, then apply:

```sh
agentsync --check
agentsync
```

That's it. `agentsync` merges your existing instructions, collects your skill folders, and imports your MCP servers into one shared source — then links or writes them back to each installed tool in its native format. Files replaced during sync are backed up automatically; tools you haven't installed are skipped.

From then on, maintain these files in `~/.config/agentsync/` (`%USERPROFILE%\.config\agentsync\` on Windows):

| File | What you manage once |
|---|---|
| `AGENTS.md` | Global instructions |
| `skills/` | Complete skill folders, including scripts and references |
| `mcp.json` | MCP servers |
| `instructions/` | Optional per-tool fragments such as `pi.md` |

Run `agentsync` again after changes, or use the optional watcher below.

## Web UI

Inspect what each AI tool actually loads at startup, browse and edit your knowledge base, toggle skills and MCP servers per tool, and preview or roll back syncs locally in your browser:

```sh
agentsync ui
```

Opens locally on `http://127.0.0.1:3847` (`--addr` to customize, `--no-open` to skip auto-opening the browser). Runs 100% locally with live file updates, `⌘K` / `Ctrl+K` quick search, and light/dark themes.

![AgentSync Web UI Overview — startup context token budget across installed AI tools](docs/images/ui-overview.png)
*Overview — switch between installed AI tools to inspect the exact startup context budget (global rules, per-tool overlays, skill index descriptions, and MCP tool schemas).*

<table>
  <tr>
    <td width="50%" valign="top">
      <img src="docs/images/ui-docs.png" alt="Docs reader and live Markdown editor" />
      <br />
      <strong>Docs Reader &amp; Editor</strong> — browse <code>AGENTS.md</code>, per-tool overlays, and linked knowledge docs with Read, Edit, and Split modes plus live outline and backlinks.
    </td>
    <td width="50%" valign="top">
      <img src="docs/images/ui-docs-graph.png" alt="Document Knowledge Graph and link health diagnostics" />
      <br />
      <strong>Knowledge Graph &amp; Diagnostics</strong> — explore your docs hierarchy from <code>AGENTS.md</code> through index hubs, walk 1-hop links, and catch orphan or broken links.
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <img src="docs/images/ui-skills.png" alt="Skills list with per-tool toggle drawer" />
      <br />
      <strong>Per-Tool Skills Control</strong> — inspect startup index token cost for each skill and toggle availability per runtime (writes directly to <code>sync-policy.json</code>).
    </td>
    <td width="50%" valign="top">
      <img src="docs/images/ui-mcp.png" alt="MCP Servers matrix with per-tool exclusions" />
      <br />
      <strong>MCP Servers Matrix</strong> — view transports, startup token overhead, and per-tool exclusions at a glance without ever exposing secret env or header values.
    </td>
  </tr>
</table>

![AgentSync Web UI Sync and History in dark mode — dry-run preview, background watch, and snapshot rollback](docs/images/ui-sync-dark.png)
*Sync &amp; History (Dark Mode) — run dry-run previews, toggle the background watcher, inspect changed files in each backup snapshot, and roll back in one click.*

## Optional commands

| Need | Command |
|---|---|
| Preview without writing | `agentsync --check` |
| Manage default background watcher | `agentsync watch <enable\|disable\|status>` |
| Run watcher in the foreground | `agentsync --watch` |
| Sync once without registering watcher | `agentsync --no-watch` |
| Restore the latest backup | `agentsync --rollback latest` |
| Link a project's `CLAUDE.md` to its `AGENTS.md` | `agentsync --repo` |
| Read or write canonical skills (list, get, set, delete) | `agentsync skill <list\|get\|set\|delete>` |
| Read or write canonical MCP servers (list, get, set, delete) | `agentsync mcp <list\|get\|set\|delete>` |
| Install or remove owner-scoped skills (used by tool plugins) | `agentsync skill <install\|remove\|status>` |
| Open the local Web UI (docs, skills, MCP, sync history) | `agentsync ui` |
| Start the local web UI | `agentsync ui [--addr 127.0.0.1:3847] [--no-open]` |
| Inspect effective runtime context & tokens | `agentsync inspect [--runtime <name>] [--json]` |
| Print the version | `agentsync --version` |

See the [workflow guide](docs/AGENTSYNC_GUIDE.md) for background services, batch repository sync, filters, and backup details.

## Good to know

- Default sync manages **global configuration on this machine**. Project files are handled by the separate repository mode.
- Support varies by tool. See [instruction and skill support](docs/agent_runtime_global_paths.md) and [MCP support](docs/agent_runtime_mcp_paths.md).
- Instructions and skills use links where possible. Cursor gets a managed `.mdc` rule; Antigravity stays linked up to `22,000` bytes and automatically splits larger canonical `AGENTS.md` files into managed `~/.gemini/AGENTS.md` + `~/.gemini/config/rules/agentsync-part-*.md` parts (`trigger: always_on`) to avoid Antigravity's `24,000`-byte per-file truncation limit. On Windows, skill directories link as a symbolic link first, then an NTFS directory junction, otherwise agentsync reports an error naming Windows Developer Mode. See [Cursor loading limits](docs/AGENTSYNC_GUIDE.md#cursor-rules-visible-in-settings-but-absent-from-the-prompt).
- Exclude servers, skills, or instructions per tool with a `sync-policy.json` beside the canonical sources; see [filtering](docs/AGENTSYNC_GUIDE.md#global-synchronization). Filtering never removes content from the canonical source.
- Add rules for one tool only with `instructions/<runtime>.md` (for example `instructions/pi.md`): `agentsync` appends the fragment under a marked block and writes that runtime a managed copy instead of a link, so an extra restriction reaches only the tool that needs it. Tools without a fragment stay linked. Cursor keeps its `alwaysApply` frontmatter, and Windsurf reports a warning above its 6,000-character `global_rules.md` limit. See [per-tool instructions](docs/AGENTSYNC_GUIDE.md#per-tool-instruction-fragments).
- Edit either the canonical `AGENTS.md` or a managed instruction copy (such as an overlay target like `~/.pi/agent/AGENTS.md`, Cursor `.mdc`, or split Antigravity parts): `agentsync` and `agentsync --watch` reconcile direct edits via three-way merge against the last synced baseline, keeping per-tool overlays isolated from the shared file and writing a merge draft on overlapping conflicts instead of overwriting. MCP configuration remains outward-only from `mcp.json`; keep `mcp.json` local because it may contain tokens and machine-specific paths. `.gitignore` / `.stignore` entries protecting `mcp.json` are written only when the configuration directory is already a Git repository (`.git`) or a Syncthing folder (`.stfolder`).
- Safety checks reject unsupported arguments, invalid MCP entries, and unsafe skill-directory overlaps. Your own rules are merged in before copies are generated; Codex servers that share a name keep their local restrictions and authentication options. Rollbacks use collision-resistant backup snapshots, and `latest` skips backups with no file changes. See the [preservation boundaries](docs/AGENTSYNC_KNOWLEDGE_BASE.md).

Questions or a missing tool? [Open an issue](https://github.com/x0c/agentsync/issues) with the tool name, OS, and redacted output. Contributor instructions: [AGENTS.md](AGENTS.md).

## FAQ

### How do I keep `CLAUDE.md`, `AGENTS.md`, skills, and MCP configs in sync across Claude Code, Cursor, Codex, and Windsurf?

Maintain one canonical source in `~/.config/agentsync/` (`AGENTS.md`, `skills/`, `mcp.json`, and optional `instructions/<runtime>.md`), preview changes with `agentsync --check`, and apply with `agentsync` or `agentsync --watch`. Inside a project repository, run `agentsync --repo` to link `CLAUDE.md` to `AGENTS.md`.

### Is `agentsync` safe to run on existing configs? Does it upload my `mcp.json` secrets?

Yes. `agentsync` executes 100% locally with zero telemetry and never uploads your configurations, rules, or MCP tokens. Every replaced file is saved to a collision-resistant backup snapshot that you can restore via `agentsync --rollback latest`, and `agentsync --check` previews changes without writing.

### How is `x0c/agentsync` different from manual symlinks?

Plain symlinks break when tools expect different file formats or enforce size limits. `agentsync` automatically generates Cursor `.mdc` rules with `alwaysApply`, splits Antigravity instructions above its 24 KB limit, handles Windows symbolic links or directory junctions, supports per-tool `instructions/<runtime>.md` fragments, and filters tools via `sync-policy.json`.

## 🧩 Related Tools in the AI Coding Suite

If you run multiple AI coding agents daily, check out the rest of the local-first toolkit:

| Repository | Description |
| :--- | :--- |
| **[corral](https://github.com/corral-dev/corral)** | Run Claude Code, Codex, OpenCode, Cursor & Pi side-by-side in a terminal session manager, then continue from iPhone or Mac. |
| **[subswap](https://github.com/x0c/subswap)** | Check remaining quota and switch Claude Code, Codex, Cursor, Kimi Code & OpenCode accounts without logging out. |
| **[agent-doc-skills](https://github.com/x0c/agent-doc-skills)** | Navigable project knowledge base skills (`doc-init`, `doc-update`, `doc-compact`) so coding agents don't rediscover your repo every session. |
| **[seshkit](https://github.com/x0c/seshkit)** | Parse and export local Claude Code, Codex CLI, and Cursor session transcript files from disk. |

## License

[MIT](LICENSE)
