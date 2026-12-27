# Workflow guide

This guide covers commands, report states, service setup, validation, and releases. See the [synchronization knowledge base](AGENTSYNC_KNOWLEDGE_BASE.md) for preservation rules and implementation details.

## Commands

| Goal | Command | Writes files? |
|---|---|---|
| Preview global synchronization | `agentsync --check` | No |
| Apply global synchronization | `agentsync` | Yes |
| Keep canonical changes applied (foreground) | `agentsync --watch` | On changes |
| Manage default background watcher | `agentsync watch <enable\|disable\|status>` | Enable/disable only |
| Sync once without touching background watcher | `agentsync --no-watch` | Yes |
| Align the current repository's instruction entry | `agentsync --repo` | Yes |
| Align repositories under a directory | `agentsync --all ~/projects` | Yes |
| Adopt a reviewed merge draft | `agentsync --adopt <draft>` | Yes |
| Restore the latest backup | `agentsync --rollback latest` | Yes |
| Print the version | `agentsync --version` | No |
| Replace conflicting entries after backup | `agentsync --force` | Yes |
| List, read, write, or delete canonical skills | `agentsync skill <list\|get\|set\|delete>` | Set/delete only |
| List, read, write, or delete canonical MCP servers | `agentsync mcp <list\|get\|set\|delete>` | Set/delete only |
| Install, remove, or inspect externally owned skills | `agentsync skill <install\|remove\|status>` | Install/remove only |
| Launch the embedded local Web UI | `agentsync ui [--addr 127.0.0.1:3847] [--no-open]` | Via UI actions |

`main.go` maps flags into `Options`; `Run()` selects rollback, batch, repository, global, or watch execution. Synchronization reports instruction, skill, and MCP results separately. Positional arguments are unsupported and must be rejected before any write, even when followed by `--check`. Reject conflicting or inapplicable mode flags rather than silently ignoring them.

## External tool skill delegation (`agentsync skill`)

External tools such as `corral plugin` can delegate per-plugin skill distribution without duplicating runtime path mappings:

```sh
agentsync skill install <source-dir> --owner corral-plugin:<name> [--check] [--json]
agentsync skill remove --owner corral-plugin:<name> [--skill <name>] [--check] [--json]
agentsync skill status [--owner corral-plugin:<name>] [--json]
```

When canonical skill synchronization is active (`~/.config/agentsync/skills` linked from installed runtimes or filtered via `sync-policy.json`), `install` and `remove` operate on the canonical `skills/` tree and reconcile per-skill links inside filtered targets (such as `~/.codex/skills`). Otherwise, `agentsync skill` resolves and deduplicates physical skill roots for installed runtimes without creating directories for absent runtimes. Ownership and SHA-256 file integrity are tracked in `~/.config/agentsync/state/managed-skills.json`, so user-authored or user-modified skills are never overwritten or deleted.

## Global synchronization

| Canonical source | Purpose |
|---|---|
| `~/.config/agentsync/AGENTS.md` | User-owned global instructions |
| `~/.config/agentsync/skills/` | Complete skill directories |
| `~/.config/agentsync/mcp.json` | Machine-local MCP server definitions; may contain tokens |
| `~/.config/agentsync/sync-policy.json` | Optional per-runtime allow/deny policy; contains no tokens |
| `~/.config/agentsync/instructions/` | Optional per-runtime instruction fragments such as `pi.md` |

The target list comes from `defaultGlobalConfig()` in `internal/agentsync/paths.go`. Each target is gated by its runtime home directory (`Detect`). An absent directory produces `skipped` without creating files. The [instruction and skill path guide](agent_runtime_global_paths.md) lists implemented targets.

The first apply may report `created`, `merged`, `replaced`, or `linked`. Repeating it should converge installed targets to `ok`. Existing unique instructions are preserved before replacement. Managed copies, including Cursor `.mdc` rules and split Antigravity rule files, are derived from the source and are refreshed directly rather than imported back into it.

Global mode translates canonical MCP servers into installed runtimes' formats and upserts a compact managed block with the canonical MCP and per-tool policy paths. Generic `agentsync:begin/end` markers delimit it; older MCP-specific markers and verbose notices are replaced in place. Generated instructions contain only behavior-changing rules, not explanatory metadata. Repository and batch modes do not synchronize global instructions, skills, or MCP. Pi selects native or adapter output as described in the [MCP guide](agent_runtime_mcp_paths.md#pi-earendil-workspi).

For example, exclude a server from Codex while keeping it available to other runtimes:

```json
{
  "version": 1,
  "mcp": {
    "default": "allow",
    "targets": {
      "codex": { "deny": ["example-server"] }
    }
  }
}
```

Save the policy beside the canonical sources, then apply or let the watcher handle it. The report identifies filtered servers. Filtering never removes content from the canonical source.

## Per-tool instruction fragments

The canonical `AGENTS.md` stays shared. To give one installed tool extra rules, add `instructions/<runtime>.md` beside it and write normal Markdown:

```text
~/.config/agentsync/
├── AGENTS.md
└── instructions/
    └── pi.md      # appended only for Pi
```

The file name is the runtime key used elsewhere in agentsync: `pi`, `codex`, `claude`, `cursor`, `antigravity`, `windsurf`, `kimi-code`, `agents`, and so on. Matching is case-insensitive; on a case-sensitive volume `instructions/PI.md` and `instructions/pi.md` are rejected as one runtime defined twice (a case-insensitive volume merges them into one file). Non-Markdown files, hidden files, and Syncthing conflict copies are ignored. A missing or blank fragment counts as absent; an unreadable fragment fails the run before anything is written.

A runtime with a fragment receives a managed copy of `AGENTS.md` plus the fragment instead of a symlink, because a symlink cannot hold a per-tool difference:

```markdown
<canonical AGENTS.md>

<!-- agentsync:begin overlay target="pi" -->
<instructions/pi.md>
<!-- agentsync:end overlay -->
```

The generated header records only `overlay="pi"`; it has no source path or content hash. Synchronization compares the rendered body, so editing either input refreshes the copy on the next run. Removing or blanking the fragment backs up the copy and restores the normal alias, so later source edits apply again without a rewrite: a symlink where the platform allows it, otherwise the usual hardlink or managed-copy fallback. Tools without a fragment keep their links.

Runtime-specific formats still apply: Cursor adds its `alwaysApply: true` frontmatter, a standalone `~/.gemini/AGENTS.md` stays plain Markdown without frontmatter and splits into `agentsync-part-*.md` once the merged body exceeds `22,000` bytes, and Windsurf reports a `warning` when the rendered body exceeds its 6,000-character `memories/global_rules.md` limit.

Direct edits to a managed copy are reconciled before rendering: `agentsync` compares the copy against its last synced baseline in `~/.config/agentsync/state/instructions/`, merges shared-body edits back into `AGENTS.md`, and merges overlay-section edits back into `instructions/<runtime>.md` without leaking fragment text to other runtimes. Non-overlapping concurrent edits combine automatically; overlapping incompatible edits write a merge draft, report `blocked`, and leave both sides intact until you review and run `agentsync --adopt <draft>`. Unmarked hand-written files are still imported before replacement, and any copy whose marker line was stripped has its `agentsync:begin overlay` section removed before import. Note which runtimes also read a shared file: `agents.md` affects `~/.agents/AGENTS.md`, which Kimi Code and Factory Droid also load, and `antigravity-cli` has no separate instruction target, so use `antigravity.md`.

Unknown fragment names warn in the report instead of failing the run. Repository and batch modes ignore this directory, and the watcher treats a fragment-only change as a rules change, so MCP files are not rewritten.

## Check mode and report states

`--check` does not create sources, backups, directories, aliases, skills, ignore files, or MCP configuration. A `would ...` detail describes a future apply, not an action already performed. Unsupported arguments and mode combinations exit 2 before synchronization; operational failures, including a reported `blocked` target, exit 1. Successful previews may still report changes that an apply would make.

| State | Meaning | Next step |
|---|---|---|
| `skipped` | Runtime is not installed | No action needed |
| `ok` | Target matches the canonical source or filtered view | No action needed |
| `warning` | Unknown policy target name, unknown instruction fragment name, or content above a runtime limit | Review the policy or fragment |
| `missing` | Source or target is absent | Apply to create it |
| `mergeable` | Target contains unique content | Apply, then review the preserved content |
| `replaceable` | Target can be backed up and replaced | Apply |
| `wrong-link` | Link points to the wrong source | Apply; use `--force` only for intentional replacement |
| `broken-link` | Link destination is absent | Apply to repair it |
| `stale` | A managed custom agent link no longer has a definition | Apply to remove the link |
| `drift` | A previously tracked custom agent link is missing or no longer matches its record | Review the entry; user replacements are preserved |
| `blocked` | Target or configuration cannot be handled safely | Inspect the reported cause |

The table covers preview verdicts. Apply reports `created`, `linked`, `removed` (a stale custom agent link), `replaced`, `merged`, or `repaired` (a broken link was fixed), and batch mode reports `conflict` when a merge draft needs review; the detail names the file kind, for example `symlink`, `managed copy with the pi overlay`, or `restored symlink now that the runtime overlay is gone`.

## Watch mode and services

`--watch` is optional; a plain `agentsync` remains a one-shot command. The watcher polls canonical instructions, per-tool instruction fragments, Antigravity custom agent definitions, installed instruction targets (including managed copies and split Antigravity parts), MCP configuration, skills, policy, runtime detection, and Pi output selection. Direct edits to a managed instruction copy wake the watcher as a rules change (skipping MCP writes) and reconcile back to the canonical source and other runtimes. It does not monitor runtime MCP files or import MCP edits made through a runtime's UI.

The default polling interval is two seconds. Changes must remain stable for 1.5 seconds; newly detected runtimes receive about five additional seconds for installation to finish. Skill fingerprints ignore Syncthing conflict files, `.DS_Store`, and `.stversions`, but include hidden skill content such as `.system`. Directory modification times are excluded so ignored files cannot trigger synchronization. A linked `instructions/` or skills directory is resolved before fingerprinting, so edits inside a dotfiles-managed directory still trigger a run.

Changes confined to instructions, custom agents, or skills skip MCP writes. MCP, policy, Pi selection, and runtime installation changes can trigger MCP synchronization. Failed runs do not advance the successful fingerprint and are retried; errors go to stderr while the watcher continues.

An empty, malformed, or missing-`mcpServers` canonical file is rejected without clearing installed configurations. Watch mode also rejects an explicitly empty server map while installed runtimes still contain servers. An intentional clear requires a one-shot apply.

Watch cannot combine with `--check`, `--repo`, `--all`, `--adopt`, `--rollback`, or `--force`. Background watching is enabled by default when you install via `install.sh` / `install.ps1` or run `agentsync` in global mode (the CLI still exits after syncing once so scripts do not block). Manage the per-user background service with `agentsync watch enable`, `agentsync watch disable`, and `agentsync watch status`, or pass `--no-watch` / `AGENTSYNC_NO_WATCH=1` to skip background registration. Service templates remain available in `contrib/` for Linux (`contrib/systemd/`), macOS (`contrib/launchd/`), and Windows (`contrib/windows/`).

On Linux, after installing the binary at the template's configured path:

```sh
mkdir -p ~/.config/systemd/user
cp contrib/systemd/agentsync.service ~/.config/systemd/user/
systemctl --user daemon-reload
systemctl --user enable --now agentsync.service
```

The template defaults to `%h/.local/bin/agentsync --watch`. On macOS, copy `contrib/launchd/top.x0c.agentsync.plist`, set its executable path to the installed binary, and load it using launchd. After replacing an active watcher's binary, restart the service and verify it uses the replacement.

On Windows, register `agentsync --watch` to run at user sign-in with no console window:

```powershell
contrib\windows\install-watcher.ps1 [-AgentsyncPath <path-to-agentsync.exe>]
```

The template resolves the executable from `PATH` by default, registers a per-user scheduled task (`agentsync-watch`) with a logon trigger and `InteractiveToken`, and reruns are idempotent: an up-to-date registration is reported without changes. To remove exactly what install created:

```powershell
contrib\windows\uninstall-watcher.ps1
```

The uninstaller unregisters the task and stops any recorded running watcher processes. Starting the task on demand outside an interactive sign-in can be refused by Windows (`Last Result 267011`); real sign-in behavior is not observable over a remote session.

## Repository and batch modes

`--repo` discovers the current Git root and manages only:

```text
CLAUDE.md -> AGENTS.md
```

It uses a relative link so moving the repository does not break the entry. `--all <directory>` scans Git repositories recursively, skipping large dependency/build directories such as `node_modules`, `.venv`, `target`, and `build`. It aggregates results under `Repositories`; a repository or scan error stops the run. A missing or inaccessible scan root is an error, never a successful empty result. Batch mode applies repository behavior, not a global sync inside every checkout.

## Rollback

Every real write session groups replaced files, directories, and links under a unique timestamp in `~/.config/agentsync/backups/`. Its `manifest.json` records original paths and types.

```sh
agentsync --check --rollback latest
agentsync --rollback latest
agentsync --rollback 20260916-120412
```

Rollback backs up current entries before restoring. It does not automatically resynchronize afterward, which would immediately replace the restored state. A stamp contains only entries replaced in that session, not a full machine snapshot; `latest` selects the newest valid nonempty manifest, skipping no-op sessions. Older backups without a manifest require manual restoration.

Rollback cannot combine with `--watch`, `--repo`, `--all`, `--adopt`, or `--force`.

## Merge drafts

Unique user-written content can be appended to the canonical source. Generated copies marked `managed-by: agentsync` are refreshed directly; importing a stale generated copy would duplicate obsolete instructions.

To replace the canonical instructions with manually prepared content, write and review a Markdown file, then run:

```sh
agentsync --adopt <draft-path>
```

Adoption expands and validates the path, backs up the current source, writes the reviewed draft, then synchronizes targets. `--adopt --check` checks availability without replacing the source.

## Cursor rules visible in Settings but absent from the prompt

A Cursor target reporting `linked` or `ok` proves filesystem synchronization. Settings listing `~/.cursor/rules/AGENTS.mdc` does not prove that a particular Agent session loaded its body. Historical reports describe missing injection in Agents Window or home-directory workspaces, and skills can still load through a separate discovery path.

Open a concrete project workspace and start a fresh session. Ask it to quote a distinctive heading from the canonical instructions. If necessary, use Cursor's User Rules text setting or explicitly reference the `.mdc` file in chat. Verify the session's actual content rather than relying on the Settings list. See the [path guide](agent_runtime_global_paths.md#loading-and-confidence-limits) for scope and sources; these are compatibility observations, not a promise about every Cursor version.

## Antigravity custom agents

Put definitions in `antigravity/agents/` under the configuration root (default `~/.config/agentsync/`, override `AGENTSYNC_CONFIG_HOME`). Preview with `agentsync --check`, apply once with `agentsync --no-watch`, then recheck. On an installed Antigravity runtime, each definition appears in the main results with its path under `~/.gemini/config/agents/`. Source edits are visible through the symlinks; the watcher picks up additions and removals without rewriting MCP. Symlink support is required. Resolve a `blocked` name collision manually; even `--force` keeps your file. Only unchanged links created by agentsync are eligible for cleanup.

## Antigravity 24 KB rule limit and auto-splitting

Antigravity truncates any single global or workspace rule file above `24,000` UTF-8 bytes. When `~/.config/agentsync/AGENTS.md` fits within `22,000` bytes, `~/.gemini/AGENTS.md` uses a direct alias (`link`). Once it exceeds `22,000` bytes, `agentsync` keeps `~/.config/agentsync/AGENTS.md` intact and writes `<= 22,000`-byte managed chunks: plain Markdown `~/.gemini/AGENTS.md` (with no YAML frontmatter) plus `~/.gemini/config/rules/agentsync-part-02.md` ... with `trigger: always_on` frontmatter, backing up and removing leftover part files when the canonical file shrinks. The comparison uses the rendered body, so a merged `antigravity.md` fragment can push an otherwise small source into the split state. Because Antigravity also shares `~/.gemini`, Gemini CLI targets (`~/.gemini/GEMINI.md`, `~/.gemini/settings.json`) are skipped on Antigravity-only hosts that lack Gemini-CLI-specific markers.

## Installation

One-line installers fetch the matching release archive and verify its SHA-256 checksum against the release `checksums.txt` before installing:

```powershell
irm https://raw.githubusercontent.com/x0c/agentsync/main/install.ps1 | iex
```

```sh
curl -fsSL https://raw.githubusercontent.com/x0c/agentsync/main/install.sh | sh
```

`install.ps1` targets Windows on amd64 and arm64 (archive `agentsync_windows_<arch>.zip`) and defaults to `%LOCALAPPDATA%\Programs\agentsync\bin`, adding it to the user PATH. `install.sh` targets macOS and Linux on amd64 and arm64 (archive `agentsync_<os>_<arch>.tar.gz`) and defaults to `~/.local/bin`, printing a PATH hint when that directory is not on PATH. Both accept `AGENTSYNC_INSTALL_DIR` to override the destination and `AGENTSYNC_VERSION` to pin a release; neither uses elevated privileges. macOS and Linux users can alternatively run `brew install --cask x0c/tap/agentsync`, and any OS with Go 1.25.8+ can run `go install github.com/x0c/agentsync@latest`. Verify with `agentsync --version`.

## Development validation

Run the commands in [repository instructions](../AGENTS.md#validation-and-release). Tests must use temporary configuration roots. Review complete output, including warnings.

Build into a temporary directory and exercise the real CLI with a temporary home containing two installed-runtime directories and distinct instruction files. Verify:

1. Preview leaves all files unchanged and creates no backups.
2. Apply preserves both instruction texts and backs up replaced entries.
3. Recheck reports installed instruction targets as `ok`.
4. An absent runtime remains absent; reports and generated notices are English.
5. Repository preview reports only the checkout's instruction entry, without global skills or MCP.

Run `python3 scripts/verify_sync.py` for the repeatable real-CLI safety suite, including the 17 review regressions, watch reconciliation, and a preview/apply/recheck smoke. It builds a temporary binary and uses disposable homes only. Pass `--binary /absolute/path/to/agentsync` to test an installed or downloaded artifact; `--evidence /temporary/log-directory` retains complete CLI output. This is filesystem acceptance, not runtime sign-in, network, or prompt-loading validation. Windows rollback acceptance compares resolved link identity rather than raw `os.readlink()` strings: Python returns the Windows substitution path, which can carry a `\\\\?\\` prefix even when the restored link points to the correct directory ([Python contract](https://docs.python.org/3/library/os.html#os.readlink)).

Windows behavior needs a real Windows machine: hosted Windows runners can create symbolic links, so CI covers the no-permission path only through the test seams. Release acceptance for Windows-relevant changes ran (1.1.0) as a standard, non-administrator user with Developer Mode both off and on (`HKLM\SOFTWARE\Microsoft\Windows\CurrentVersion\AppModelUnlock` `AllowDevelopmentWithoutDevLicense`, effective immediately): `go test -count=1 ./...` (the test cache does not notice the toggle), then one PowerShell 7 scenario run unchanged on macOS and Windows with temporary `HOME`/`USERPROFILE` and `AGENTSYNC_CONFIG_HOME`, covering preview read-only, apply, recheck, a canonical skill edit visible through each runtime alias, MCP output per runtime, and rollback. Expected differences are only link kinds (Developer Mode off: skill roots `junction`, instruction files `hardlink`) and path-derived backup names. Include an editor-style atomic save of the canonical `AGENTS.md` (write a new file, rename it over the old one) followed by `--check`, which exposed the hardlink defect in the knowledge base. Probe link permission with Go or `mklink`, not Windows PowerShell 5.1 `New-Item`, which needs elevation regardless of Developer Mode. Improvement item: commit that cross-platform scenario as a repository script so the next release does not rebuild it.

Use temporary `HOME`, `XDG_CONFIG_HOME`, and any runtime-specific root overrides; never point a write-mode smoke test at real user configuration. The synchronization knowledge base records additional MCP and skill edge cases.

For installation, choose a directory on `PATH` and set `GOBIN` explicitly. Check `command -v agentsync` and the resolved binary; a Homebrew installation can precede a source installation on `PATH`. No HTTP service or database is required.

## Releases

Choose the next unused version, commit the validated workspace, tag that commit, and push the branch and tag. The tag workflow reuses CI for the same commit on Linux, macOS, and Windows before running GoReleaser. Archives cover macOS, Linux, and Windows on amd64 and arm64; Windows ships as `.zip` while macOS/Linux ship as `.tar.gz`.

The release token needs repository write permission. `HOMEBREW_TAP_GITHUB_TOKEN` needs write access to `x0c/homebrew-tap`. Confirm the published archive list, checksums, latest release, and cask version. Release notes use English first followed by a complete Simplified Chinese translation. `CHANGELOG.md` is the repository checker's designated bilingual notes source; other contributor documents remain English. The tagged release workflow extracts that exact version's section and refuses missing or incomplete bilingual notes before publishing. New backup names cannot recover payloads already overwritten by older versions; ambiguous legacy manifests are rejected rather than restored into the wrong paths.

A local release path is also available from the committed, tagged checkout:

```sh
goreleaser check
goreleaser release --clean --release-notes /path/to/reviewed-notes.md
```

Use authenticated release/tap tokens from the environment without logging them. Run this only after the same tagged commit has passed the required platform validation and when the automated publisher is not publishing the same tag. This is the same packaging configuration used by CI; do not bypass failed validation or publish from a dirty tree.

Long remote CI/publication waits may run in a traceable background process. Keep the run URL and completion log, and report pending outcomes accurately. A successful upload alone does not establish installability: validate the downloaded archive and installed command through preview, apply, and recheck.

A manual installer verification workflow (`Installers`, `.github/workflows/install.yml`) exercises `install.sh` (macOS/Linux) and `install.ps1` (Windows) against a published release and runs `agentsync --version` on the result; a Linux job also tries the Homebrew cask. It installs what is already published, so trigger it after each release (releases before 1.1.0 lack `--version`) and whenever the installers change.

### Retained Homebrew compatibility warnings

The 1.3.0 installer check on GitHub-hosted Ubuntu completed the Homebrew cask install and version readback. Homebrew 7.0.14 reported that the runner exposes Landlock ABI 8, below ABI 10 for a complete sandbox network deny. Homebrew applied the restrictions supported by the kernel; this is a runner sandbox limit, not an AgentSync runtime warning. Recheck on an ABI 10 or newer runner and do not disable the sandbox to remove the notice. See [Homebrew's Landlock documentation](https://docs.brew.sh/rubydoc/Sandbox/Landlock.html).

Homebrew 7 reports `Calling postflight is deprecated` for the generated cask. The origin is GoReleaser's `homebrew_casks.hooks.post.install` wrapper, not agentsync's executable. The hook removes quarantine from the downloaded macOS binary. The v0.16.1 release passed archive checksum verification, Homebrew upgrade, installed-binary verification, and isolated preview -> apply -> recheck despite this warning.

Retain this existing hook while its replacement is assessed; removing it can change whether an unsigned download runs. [Homebrew's cookbook](https://docs.brew.sh/Cask-Cookbook) temporarily supports legacy flight blocks in third-party taps. [GoReleaser's upstream issue](https://github.com/goreleaser/goreleaser/issues/6870) tracks its generated wrapper. Remaining risk: a future Homebrew release may remove the compatibility path. Follow up by migrating the release source to declarative steps, checking the supported Homebrew version range, Linux exclusion, sandboxed quarantine removal, and a real downloaded-binary install. A wrapper rename alone is insufficient, and editing the generated tap is overwritten by the next release.
