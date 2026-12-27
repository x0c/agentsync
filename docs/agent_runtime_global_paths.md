# Instruction and skill paths

This table describes agentsync's implemented targets in `defaultGlobalConfig()` in `internal/agentsync/paths.go`. It is a filesystem compatibility reference, not a claim that every version of every runtime loads these files in every surface. The original survey was recorded in July 2026; implementation changes require checking current upstream documentation and the installed runtime.

`~` means the user's home directory (`HOME` on Unix-like systems, `USERPROFILE` on Windows). Each target is gated on its runtime home directory; missing runtimes are skipped without creating files. MCP output paths and Windows-specific MCP locations are documented separately in the [MCP guide](agent_runtime_mcp_paths.md).

## Implemented targets

For instructions and MCP, AgentSync reads absolute `CODEX_HOME` and `COPILOT_HOME` overrides from its own environment. Empty values use the default paths. Relative paths or missing override directories skip those targets without writing to the default profile. Skill paths are unchanged.

A dash means agentsync does not create a dedicated target for that feature. A runtime may still discover shared skills itself. Paths are defaults; Pi and dsh have explicit root handling described below.

| Runtime | Global instruction target | Dedicated skill target |
|---|---|---|
| Claude Code | `~/.claude/CLAUDE.md` | `~/.claude/skills/` |
| Codex | `~/.codex/AGENTS.md` | `~/.codex/skills/` |
| OpenCode | `~/.config/opencode/AGENTS.md` | `~/.config/opencode/skills/` |
| Gemini CLI | `~/.gemini/GEMINI.md` | - |
| Antigravity | `~/.gemini/AGENTS.md` (splits `>22,000` B sources into `~/.gemini/config/rules/agentsync-part-*.md`) | `~/.gemini/config/skills/` |
| Antigravity CLI | `~/.gemini/AGENTS.md` (same Antigravity rule split) | `~/.gemini/antigravity-cli/skills/` |
| Qwen Code | `~/.qwen/QWEN.md` | `~/.qwen/skills/` |
| GitHub Copilot CLI | `~/.copilot/copilot-instructions.md` | `~/.copilot/skills/` |
| Kimi Code | `~/.kimi-code/AGENTS.md` | `~/.kimi-code/skills/` |
| Grok CLI (superagent-ai) | `~/.grok/AGENTS.md` | `~/.grok/skills/` |
| Amp | `~/.config/amp/AGENTS.md` | `~/.config/amp/skills/` |
| Crush | `~/.config/crush/CRUSH.md` | `~/.config/crush/skills/` |
| Goose | `~/.config/goose/AGENTS.md` | - |
| Factory Droid | `~/.factory/AGENTS.md` | `~/.factory/skills/` |
| iFlow | `~/.iflow/IFLOW.md` | `~/.iflow/skills/` |
| Kilo | `~/.config/kilo/AGENTS.md` | - |
| Pi | `<Pi agent dir>/AGENTS.md` | Shared `~/.agents/skills/` entry |
| dsh (DeepSeek Harness) | `~/.dsh/AGENTS.md` | `~/.dsh/skills/` |
| Cursor | `~/.cursor/rules/AGENTS.mdc` | `~/.cursor/skills/` |
| Windsurf (legacy Cascade) | `~/.codeium/windsurf/memories/global_rules.md` | `~/.codeium/windsurf/skills/` |
| Devin Local | `~/.devin/global_rules.md` | `~/.config/devin/skills/` (also discovers shared `~/.agents/skills/`) |
| Zed | `~/.config/zed/AGENTS.md`; Windows: `%APPDATA%\Zed\AGENTS.md` | Shared `~/.agents/skills/` entry |
| CodeBuddy | `~/.codebuddy/CODEBUDDY.md` | `~/.codebuddy/skills/` |
| Qoder | `~/.qoder/AGENTS.md` | `~/.qoder/skills/` |
| Junie | `~/.junie/AGENTS.md` | - |
| Kiro | `~/.kiro/steering/AGENTS.md` | `~/.kiro/skills/` |
| JoyCode | `~/.joycode/AGENTS.md` | `~/.joycode/skills/` |
| Aider Desk | - | `~/.aider-desk/skills/` |
| Shared entry | `~/.agents/AGENTS.md` | `~/.agents/skills/` |

`PI_CODING_AGENT_DIR` overrides Pi's agent directory; the default is `~/.pi/agent`. Pi needs no additional skill alias because it can read the shared entry. `DSH_HOME` controls dsh MCP patch output; the instruction and skill entries above are the defaults currently defined in the target list. Do not infer that every runtime's configuration-root override applies to all agentsync features.

## Antigravity custom agents

With `~/.gemini/config/` or `~/.gemini/antigravity-cli/` present, global sync links `antigravity/agents/` definitions from the configuration root into `~/.gemini/config/agents/`. It follows [Antigravity CLI discovery](https://antigravity.google/docs/cli/commands/agents): `<name>.md` and `<name>/agent.md`. Workspace agents and registration files are outside this mapping.

## Per-runtime instruction fragments

Every instruction target has a runtime key used by `instructions/<key>.md` and by `sync-policy.json`: `claude`, `codex`, `opencode`, `gemini`, `antigravity`, `qwen`, `copilot`, `kimi-code`, `grok`, `amp`, `crush`, `goose`, `factory`, `iflow`, `kilo`, `pi`, `dsh`, `cursor`, `windsurf`, `zed`, `codebuddy`, `qoder`, `junie`, `kiro`, `joycode`, and `agents`. Aider Desk and Antigravity CLI have no separate instruction target, so a fragment for them is reported as an unknown runtime.

A fragment changes only how that target is materialized: source plus fragment becomes a managed copy instead of a link. It also inherits each runtime's own constraints.

| Runtime | Constraint that still applies to a merged body |
|---|---|
| `cursor` | Managed `.mdc` with `alwaysApply: true`; plain `.md` is ignored by Cursor's rule system |
| `antigravity` | Plain Markdown, no YAML frontmatter; above `22,000` bytes the merged body splits into `AGENTS.md` plus `config/rules/agentsync-part-*.md` |
| `windsurf` | `memories/global_rules.md` is capped at 6,000 characters; agentsync reports a `warning` when the rendered body exceeds it |
| `copilot` | Copilot CLI rejects `~/` and external absolute paths in `@` references, so only the merged file body is authoritative |
| `agents` | Shared entry also read by Kimi Code and Factory Droid; a fragment here reaches all of them |
| `kimi-code`, `factory` | Their own entries are independent, but both runtimes also read the shared `agents` entry |

`codex` reads `AGENTS.override.md` instead of `AGENTS.md` when that file exists; Pi exposes `APPEND_SYSTEM.md` for system-prompt text, but agentsync merges fragments into `AGENTS.md` so one mechanism covers every runtime. The [workflow guide](AGENTSYNC_GUIDE.md#per-tool-instruction-fragments) owns the directory layout and report behavior.

## Windows linking

Where the filesystem allows, instruction and skill targets use symbolic links. On Windows, skill directories fall back in this order: symbolic link, then NTFS directory junction, then a clear error that names Windows Developer Mode and `start ms-settings:developers`. There is no silent static copy for directories. The report detail for a junction target is `junction`.

## Loading and confidence limits

- **Project and global scope differ.** agentsync repository mode manages `CLAUDE.md -> AGENTS.md`; it does not convert every vendor's project rule format or generate team rules.
- **Claude instructions.** Current [official documentation](https://code.claude.com/docs/en/memory#agentsmd) includes native project `AGENTS.md` discovery, subject to instruction-file selection and existing Claude files. The explicit `@AGENTS.md` import remains supported. Keep this repository's one-line entry for compatibility rather than duplicating instructions. The earlier blanket claim that Claude never reads `AGENTS.md` natively is obsolete.
- **Codex skill discovery.** Both the Codex root and shared `~/.agents/skills/` can be discovered. Older survey wording calling the Codex root merely obsolete was incomplete. Per-target filtering is not a global disable; see the [known filtering limitations](AGENTSYNC_KNOWLEDGE_BASE.md#known-filtering-limitations).
- **Cursor injection.** agentsync writes a managed `.mdc` with `alwaysApply: true`, not a bare symlink. Historical reports describe Settings listing global file rules while an Agent session in Agents Window or a home-directory workspace omits their body. Skills use a separate path and can still load. Open a concrete project workspace and verify a fresh session can quote a distinctive rule; User Rules text or an explicit chat reference can serve as a workaround. A historical report of requestable-only handling being fixed in Cursor 3.2 is not a guarantee about every installed client.
- **Kimi generations.** Legacy `kimi-cli` used `~/.kimi/`; this implementation targets Kimi Code under `~/.kimi-code/`. Do not create both generations' entries as a precaution.
- **JoyCode confidence.** Public rule-path documentation was incomplete in the original survey. The MCP path has extension-source evidence; that does not establish the same confidence for instruction or skill loading. Do not confuse a maintained compatibility target with a verified injection contract.
- **Grok identity.** The Grok target refers to the community `superagent-ai/grok-cli` implementation. Do not imply that the path is an official xAI CLI standard.
- **Antigravity shares `~/.gemini` cleanly and splits rules above 22,000 B.** Antigravity App/CLI/IDE read `~/.gemini/AGENTS.md` / `~/.gemini/GEMINI.md` and `~/.gemini/config/rules/*.md` (`always_on`), truncating any single rule file at `24,000` UTF-8 bytes ([Antigravity rules](https://antigravity.google/docs/rules)). When canonical `AGENTS.md` fits within `22,000` bytes, `~/.gemini/AGENTS.md` stays a symlink to it and any prior `agentsync-part-*.md` files in `~/.gemini/config/rules/` are pruned. Above `22,000` bytes, `Mode: "antigravity"` splits the source at structural/paragraph boundaries into `<= 22,000`-byte chunks: a plain managed `~/.gemini/AGENTS.md` (`<!-- managed-by: agentsync ... -->`, no YAML frontmatter because Antigravity rejects frontmatter on standalone `~/.gemini/AGENTS.md`) plus `~/.gemini/config/rules/agentsync-part-02.md` ... with `trigger: always_on` frontmatter so Antigravity loads every part without truncation. When `~/.gemini/config` or `~/.gemini/antigravity-cli` exists, Gemini CLI targets (`~/.gemini/GEMINI.md` and `~/.gemini/settings.json`) require Gemini-specific markers (`oauth_creds.json`, `google_accounts.json`, `trustedFolders.json`, `state.json`, `projects.json`, `tmp/`, `extensions/`, `commands/`, `policies/`, an unmanaged `GEMINI.md`, or non-`mcpServers` keys in `settings.json`), preventing duplicate instruction loading or unnecessary `settings.json` creation on Antigravity-only hosts. All Antigravity targets gate on `~/.gemini/config` (or `~/.gemini/antigravity-cli` for CLI skills). Only the CLI skills split (`config/skills` vs `antigravity-cli/skills`) is per-surface; see [skills](https://antigravity.google/docs/skills) and [MCP](https://antigravity.google/docs/mcp). Runtime-specific switches (`disabled`, `disabledTools`, `oauth`, `authProviderType`) are not synced, consistent with other dialects. Skill policy uses two independent keys, `antigravity` (App/IDE) and `antigravity-cli`; denying one does not deny the other. Only global scope is managed — workspace `.agents/mcp_config.json` is untouched. Run `agentsync --check` before the first takeover of an existing `mcp_config.json` and keep the printed backup stamp until `agy mcp list` looks right.
- **Unsupported survey entries.** Broader historical research included tools with cloud-only rules, unpublished paths, or no matching agentsync target. Their presence in an ecosystem survey is not feature support. Add a runtime only with a validated path, installation gate, tests, and aligned public documentation.

Runtime discovery, precedence, enterprise controls, trust, and prompt-size limits belong to the runtime. Do not generalize one client's ordering or memory behavior to all others. Filesystem synchronization does not establish prompt injection.

## Upstream references

Use the appropriate runtime's current documentation when changing a contract. Preserve version-specific evidence when it explains a compatibility constraint; inaccessible research scratch files are not contributor documentation.

- [Claude Code memory and instructions](https://code.claude.com/docs/en/memory)
- [Codex AGENTS.md guide](https://developers.openai.com/codex/guides/agents-md) and [skills](https://developers.openai.com/codex/skills)
- [OpenCode rules](https://opencode.ai/docs/rules/) and [skills](https://opencode.ai/docs/skills/)
- [Cursor rules](https://cursor.com/docs/context/rules)
- [Devin Local customization paths](https://docs.devin.ai/desktop/devin-local/customizations)
- [Pi coding-agent documentation](https://github.com/earendil-works/pi/tree/main/packages/coding-agent/docs)
- [Zed personal instructions](https://zed.dev/docs/ai/instructions)
- [Grok CLI implementation](https://github.com/superagent-ai/grok-cli)

The [MCP guide](agent_runtime_mcp_paths.md#sources) retains configuration-specific upstream references and source evidence for paths that differ from instruction locations.
