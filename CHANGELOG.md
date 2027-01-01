# Changelog

Release notes are bilingual: English first, then complete Simplified Chinese.
Development adds entries under `## Unreleased`; at release time they become the
next version's section. A `Release: minor` or `Release: major` line requests a
larger version step; `Release: hold <reason>` keeps the changes unreleased until
the named acceptance is done.

## Unreleased

### English

### 简体中文

## 1.9.0

### English

- Support OpenCode's new nested `mcp.servers` configuration schema (alongside legacy flat `mcp.<name>` backward compatibility) in both `opencode.json` and `opencode.jsonc`, preserving comments, `mcp.timeout`, `pool`, `oauth`, and other target-only fields while keeping `kilo` on its flat format (fixes #3).
- Add Devin MCP configuration sync and runtime-local MCP sync support with full round-trip tests.
- Sync Antigravity custom agents with per-definition ownership and read-only inspection previews.
- Fix missed instruction overlay edits in `--watch` mode when changes land within the same filesystem timestamp granularity.
- Harden WebUI mobile layout and upgrade `@x0c/ui` to `v0.6.0` (Latin-only fonts, lazy `CommandPalette`, and refreshed bilingual READMEs with Light/Dark WebUI demos).
- Adopt the MITNC-1.0 license (`LicenseRef-MITNC-1.0`).

### 简体中文

- 支持 OpenCode 新版嵌套 `mcp.servers` 配置格式（同时向后兼容旧版扁平 `mcp.<name>` 写法），覆盖 `opencode.json` 与 `opencode.jsonc`，完整保留注释、`mcp.timeout`、`pool`、`oauth` 等工具专属字段，同时保持 `kilo` 使用原有扁平格式（修复 #3）。
- 新增 Devin MCP 配置同步与按运行时隔离的本地 MCP 同步能力，并补齐端到端往返测试。
- 支持 Antigravity 自定义 Agent 同步，按单条定义管理归属并提供只读预览。
- 修复 `--watch` 模式下同一文件系统时间戳粒度内的指令片段编辑被漏检的问题。
- 优化 WebUI 移动端适配并升级 `@x0c/ui` 至 `v0.6.0`（优化字体体积、按需加载命令面板，并补充浅/深色 WebUI 演示图）。
- 切换开源协议至 MITNC-1.0（`LicenseRef-MITNC-1.0`）。

## 1.8.1

### English

- Stop keeping `agentsync ui` resident in the background: the local WebUI server now tracks active SSE browser tabs and automatically exits 30 seconds after all tabs close, freeing memory when not in use.
- Fix stale WebUI after upgrading `agentsync`: launching `agentsync ui` now checks the running server's version and automatically replaces an outdated instance (via graceful `POST /api/shutdown` or legacy PID termination) instead of reusing it.
- Serve non-hashed WebUI entry assets (`index.html`, favicons) with `Cache-Control: no-store, no-cache, must-revalidate` and automatically reload open browser tabs if the SSE `ready` event reports a new server version.

### 简体中文

- 移除 `agentsync ui` 后台常驻行为：本地 WebUI 服务实时追踪活跃的 SSE 浏览器标签页，所有标签页关闭且空闲 30 秒后自动退出并释放内存。
- 根治升级 `agentsync` 后打开 WebUI 仍显示旧版的问题：再次运行 `agentsync ui` 时会校验已运行服务的版本号，版本不一致时自动优雅关闭旧实例（优先调用 `POST /api/shutdown`，兼容旧版本则按 PID 终止）并启动新版。
- 为非哈希入口资源（`index.html`、网站图标）增加 `Cache-Control: no-store, no-cache, must-revalidate` 响应头，并在 SSE `ready` 事件检测到服务端版本变更时自动刷新已打开的浏览器标签页。

## 1.8.0

### English

- Add live MCP tool schema probing (`POST /api/mcp/probe` and local probe cache) across stdio, Streamable HTTP, and SSE MCP servers, distinguishing deferred vs. eager startup token budgets in Overview and displaying exposed tools and per-tool token counts in the Skills & MCP inspector.
- Adopt the unified AgentSync squircle brand icon across the WebUI topbar, favicons, and READMEs.
- Harden WebUI security by blocking case-insensitive and symlink file escapes, DNS rebinding, and `null` Origin requests, and upgrade `@x0c/ui` to `v0.5.2`.
- Keep the recognized LLM domain term `Skill` in English across the Chinese WebUI localization (`web/src/i18n/zh.ts`) instead of translating it into Chinese.
- Fix WebUI interaction, accessibility, and localization issues uncovered by full-surface E2E testing:
  - Fix global `Cmd+K` / `Ctrl+K` shortcut double-toggling `CommandPalette`, and expose a compact mobile topbar search button.
  - Guard top-level tab switches when `DocsView` has unsaved changes, add collapsible mobile file tree and Outline/Links drawers, prevent broken link truncation, preserve distinct `DocGraphView` titles, and strip internal `<!-- agentsync:... -->` overlay comments in `MarkdownPreview`.
  - Fix Skills & MCP table overflow on `768px–1024px` viewports, eliminate stale-closure races in consecutive Toast `Undo` actions, keep keyboard access to Inspector Sheets in single-runtime mode, pin Sheet headers/footers on short viewports, and prevent touch-tablet delete button hiding.
  - Activate the `Resolve & Apply` confirmation gate for `mergeable` and `replaceable` sync targets, map pending statuses to warning tones, normalize `~/` paths in Adopt dialogs/toasts, align group badges, and complete Chinese translations for confirmation dialogs and sync details.

### 简体中文

- 新增实时 MCP 工具 Schema 探测（`POST /api/mcp/probe` 与本地探测缓存），支持 stdio、Streamable HTTP 与 SSE 协议的 MCP 服务；在总览页区分延迟加载与即时加载的启动 Token 预算，并在 Skill 与 MCP 详情抽屉中展示暴露工具及单工具 Token 占比。
- 在 WebUI 顶栏、网站图标与中英文 README 中统一启用新版 AgentSync 品牌图标。
- 加固 WebUI 本地服务安全边界，拦截大小写/符号链接越界读取、DNS 重绑定与 `null` Origin 请求，并将 `@x0c/ui` 升级至 `v0.5.2`。
- 修正中文 WebUI 文案中的术语翻译：统一保留大模型领域通用英文术语 `Skill`，不再翻译为“技能”。
- 全面修复端到端测试发现的 WebUI 交互、无障碍与本地化问题：
  - 修复全局 `Cmd+K` / `Ctrl+K` 快捷键双触发导致命令面板无法打开的问题，并为移动端顶栏补充命令面板入口按钮。
  - 为 Docs 顶层 Tab 切换补齐未保存编辑守卫，为移动端提供可折叠文件树与大纲/链接抽屉，修复断链截断与图谱卡片标题撞名，并在指令预览中过滤内部 `<!-- agentsync:... -->` 注释标记。
  - 修复 `768px–1024px` 视口下 Skill 与 MCP 表格溢出裁切，修复连续切换策略后 Toast 撤销的闭包陈旧竞态，保障单 Agent 筛选下的键盘可访问性、矮视口 Sheet 头尾固定以及触控平板删除按钮可见性。
  - 将 `mergeable` 与 `replaceable` 待同步项纳入「解决并应用」二次确认门禁，修复待同步状态点配色，统一采纳弹窗与提示中的 `~/` 脱敏路径、对齐分组徽标，并补齐中文确认弹窗与同步详情翻译。

## 1.7.0

### English

- Add bilingual Chinese and English localization (`zh` / `en`) across the entire WebUI, with a topbar language switcher, `Cmd+K` / `Ctrl+K` quick toggle, browser locale detection, and `localStorage` persistence.
- Fix `WatchServiceStatus` JSON serialization by adding camelCase struct tags so `/api/inspect` and `/api/watch` accurately report live background watcher state instead of always rendering as off in the WebUI.
- Redesign the sidebar background watcher indicator into a direct one-click auto-sync switch card with live status subtitles, in-flight loading state, double-click protection, and synchronized state with Sync & History.
- Add `agentsync skill <list|get|set|delete>` and `agentsync mcp <list|get|set|delete>` CLI subcommands for managing canonical skills and MCP servers, along with WebUI delete actions backed by confirmation dialogs and automatic backup snapshots.
- Fix the Docs reader and Knowledge Graph white screen when documents have no local links: the graph API now always returns an empty edge array, and the WebUI also normalizes legacy null responses.
- Make repeated `agentsync ui` launches reuse and open an existing healthy local UI instead of failing with `address already in use`; unrelated listeners retain the original listen error.
- Add WebUI screenshots and `skill` / `mcp` command documentation to both `README.md` and `README.zh-CN.md`.

### 简体中文

- 为 WebUI 全量新增中英双语支持（`中文` / `English`），支持顶栏语言切换器、`Cmd+K` / `Ctrl+K` 命令面板快速切换、浏览器语言自动识别与 `localStorage` 持久化。
- 修复 `WatchServiceStatus` 结构体缺少小驼峰 JSON tag 导致 `/api/inspect` 与 `/api/watch` 返回大驼峰字段、WebUI 始终显示后台监听关闭的问题。
- 重设计侧边栏底部后台监听状态区为可一键点击切换的「后台自动同步」开关卡片，展示实时运行状态副文、切换中加载态与防连点保护，并与「同步与历史」页保持状态联动。
- 新增 `agentsync skill <list|get|set|delete>` 与 `agentsync mcp <list|get|set|delete>` CLI 子命令用于管理规范技能与 MCP 服务，并在 WebUI 中提供带二次确认弹窗与自动备份快照的删除功能。
- 修复文档之间没有本地链接时 Docs 阅读器与知识图谱白屏的问题：文档关系接口始终返回空链接列表，WebUI 同时兼容旧版本返回的空值。
- 重复执行 `agentsync ui` 时复用并打开已运行的健康本地界面，不再因 `address already in use` 启动失败；端口被无关程序占用时仍返回原始监听错误。
- 在中英文 README 中补充 WebUI 界面截图及 `skill` / `mcp` 命令说明。

## 1.6.1

These notes ship the `v1.6.0` release (never published because `TestInspectSnapshotAndEffectiveContext` missed `USERPROFILE` isolation on Windows).

### English

- Add embedded local WebUI (`agentsync ui [--addr 127.0.0.1:3847] [--no-open]`): launches a loopback-only web interface bundled directly into the single Go binary via `go:embed` with zero external runtime dependencies.
  - **Overview**: inspect effective startup instructions, color-coded startup context token budgets (explicitly distinguishing startup index tokens for skill descriptions and MCP schemas from full `SKILL.md` bodies), active skills, and active MCP tools for any installed runtime or project repository.
  - **Docs & Knowledge Graph**: browse and edit `AGENTS.md`, per-runtime overlays, and linked `docs/` Markdown trees with YAML frontmatter cards, CodeMirror 6 editing, heading outline, local backlinks/outlinks, and a 3-mode Document Knowledge Graph (Hierarchy, 3-column Focus Walk, and Broken Link / Orphan diagnostics).
  - **Skills & MCP**: manage per-runtime skill and MCP distribution policies visually with instant saves and Undo Toasts, without hand-editing `sync-policy.json`, while keeping MCP secret values redacted.
  - **Sync & History**: preview dry-run sync status, apply changes, toggle background `watch`, adopt pending `merge-drafts/`, and roll back `backups/` snapshots.
- Add `agentsync inspect [--runtime <name>] [--repo <path>] [--json]` for read-only inspection of canonical sources, installed runtimes, startup token budgets, skills, MCP servers, backups, and merge drafts.
- Unify `antigravity` runtime handling so both Antigravity App/IDE (`~/.gemini/config/skills`) and CLI (`~/.gemini/antigravity-cli/skills`) share the `antigravity` runtime key cleanly (retaining `antigravity-cli` as an inspect alias).
- Reduce idle CPU usage in `agentsync --watch`: cache per-file SHA-256 digests keyed by `(mtime, size)`, back off idle polling adaptively from 2s up to 10s (snapping back immediately on changes), and skip `node_modules`, `__pycache__`, and `.venv` trees.
- Update ecosystem link from `sesskit` to `seshkit` in both READMEs.
- Fix Windows test isolation in `TestInspectSnapshotAndEffectiveContext` by setting `USERPROFILE` alongside `HOME`.

### 简体中文

本次发布包含先以 `v1.6.0` 打标签、但因 Windows 上 `TestInspectSnapshotAndEffectiveContext` 缺少 `USERPROFILE` 隔离而未发布的全部内容：

- 新增内置本地 WebUI（`agentsync ui [--addr 127.0.0.1:3847] [--no-open]`）：通过 `go:embed` 直接打进单一 Go 二进制，默认仅监听本地回环地址，100% 离线运行、零额外运行时依赖。
  - **Overview（总览）**：按已安装工具与可选项目仓库查看实际生效的启动规则、分类配色的启动上下文 Token 预算（明确区分 Skill/MCP 启动索引 Token 与 `SKILL.md` 正文大小），以及当前启用的 Skills 与 MCP 工具。
  - **Docs 与文档知识图谱**：浏览并编辑 `AGENTS.md`、各工具专属片段和 `docs/` 知识文档，支持 YAML frontmatter 卡片渲染、CodeMirror 6 编辑、右侧大纲与局部双向链，以及「分层架构 / 三栏焦点漫游 / 死链与孤儿诊断」三视图文档知识图谱。
  - **Skills & MCP**：可视化管理各工具的 Skill 与 MCP 分发策略，改完即生效并支持底部 Undo 撤销，无需手写 `sync-policy.json`，且全程脱敏不展示 MCP 密钥值。
  - **Sync & History**：预览只读同步状态、一键应用同步、开关后台 `watch`、采纳 `merge-drafts/` 合并草稿，以及按快照回滚 `backups/`。
- 新增只读检查命令 `agentsync inspect [--runtime <name>] [--repo <path>] [--json]`，输出规范源、已安装运行时、启动上下文 Token 预算、Skills、MCP、快照和合并草稿的结构化信息。
- 统一 `antigravity` 运行时标识，使 Antigravity App/IDE（`~/.gemini/config/skills`）与 CLI（`~/.gemini/antigravity-cli/skills`）共用同一个 `antigravity` 策略与检查视图（同时保留 `antigravity-cli` 检查别名兼容）。
- 优化 `agentsync --watch` 后台空载 CPU 占用：按 `(mtime, size)` 缓存文件 SHA-256 摘要、空载轮询自适应退避（2s → 10s，检测到变更立即恢复）并跳过 `node_modules`、`__pycache__` 与 `.venv` 目录。
- 同步更新中英文 README 中的生态项目链接（`sesskit` → `seshkit`）。
- 修复 Windows 上 `TestInspectSnapshotAndEffectiveContext` 缺少 `USERPROFILE` 环境变量隔离的问题。

## 1.5.2

### English

- Enable background `agentsync --watch` by default: installing via `install.sh` / `install.ps1` or running `agentsync` in global mode automatically registers and starts the per-user background watcher (macOS `launchd` LaunchAgent `top.x0c.agentsync`, Linux `systemd --user` `agentsync.service`, Windows Scheduled Task `agentsync-watch`) while the CLI still exits after syncing once so scripts never hang.
- Add `agentsync watch enable`, `disable`, and `status` subcommands to manage the background watcher service, plus `--no-watch` and `AGENTSYNC_NO_WATCH=1` to skip background registration. Disabling records `~/.config/agentsync/state/watch-disabled` so later `agentsync` runs respect the opt-out until re-enabled.
- Keep isolated tests, CI runners, and headless hosts safe: automatic background registration never touches host service managers in `--check`, `--repo`, `--all`, `--rollback`, `--force`, CI (`CI=true`), or temporary-home/binary test runs (including macOS `/var/folders` when `TMPDIR` is unset), and unavailable service managers emit a non-fatal warning rather than failing synchronization.

### 简体中文

- 默认开启后台 `agentsync --watch` 服务：通过 `install.sh` / `install.ps1` 安装或在全局模式运行 `agentsync` 时，会自动注册并启动当前用户的后台监听服务（macOS `launchd` `top.x0c.agentsync`、Linux `systemd --user` `agentsync.service`、Windows 计划任务 `agentsync-watch`），同时命令行在单次同步完成后仍正常退出，不阻塞脚本。
- 新增 `agentsync watch enable`、`disable` 和 `status` 子命令用于管理后台服务，并提供 `--no-watch` 参数与 `AGENTSYNC_NO_WATCH=1` 环境变量按需跳过；执行 `disable` 后会记录 `~/.config/agentsync/state/watch-disabled`，后续运行 `agentsync` 不会重新拉起，直到再次 `enable`。
- 保持测试隔离、CI 与无头环境安全：`--check`、`--repo`、`--all`、`--rollback`、`--force`、CI 环境（`CI=true`）及临时目录测试（含 macOS 未设置 `TMPDIR` 时的 `/var/folders`）不会触碰宿主机服务管理器；服务管理器不可用时仅输出非致命警告，不影响正常同步。

## 1.4.0

### English

- Reconcile direct edits to managed instruction copies bidirectionally: when a runtime receives a managed copy instead of a symlink (such as `~/.pi/agent/AGENTS.md` with an overlay, Cursor `.mdc`, or split Antigravity parts), `agentsync` tracks the last delivered logical body in `~/.config/agentsync/state/instructions/` and runs a line-based three-way merge before rendering outputs.
- Keep shared and per-runtime sections isolated during reverse sync: edits to the common body merge back into `~/.config/agentsync/AGENTS.md` and propagate to other runtimes, while edits inside an `agentsync:begin overlay` block merge only into `instructions/<runtime>.md`.
- Preserve concurrent conflicts safely: non-overlapping edits on both sides combine automatically; overlapping incompatible edits or diverged copies without a baseline write a merge draft, report `blocked`, and leave canonical, overlay, and target files untouched until resolved with `agentsync --adopt <draft>`.
- Monitor installed instruction targets in `agentsync --watch`: direct edits to managed copies and split Antigravity parts trigger a rules-only sync (skipping MCP writes) so changes made by an agent or editor in a runtime copy propagate automatically without write loops.

### 简体中文

- 新增受管指令副本的双向同步：当某个运行时使用受管副本而非软链接（例如带专属片段的 `~/.pi/agent/AGENTS.md`、Cursor `.mdc` 或 Antigravity 拆分文件）时，`agentsync` 会在 `~/.config/agentsync/state/instructions/` 记录上次下发的逻辑基线，并在每次渲染前执行基于行的三方合并。
- 反向同步时保持公共正文与专属片段隔离：公共正文的改动会合并回 `~/.config/agentsync/AGENTS.md` 并同步给其他运行时，`agentsync:begin overlay` 块内的改动只会合并回 `instructions/<runtime>.md`，不会污染其他工具。
- 安全处理并发冲突：双边不重叠的改动自动合并；同一位置冲突或缺少基线且内容已分歧时，会生成合并草稿、报告 `blocked` 并保持权威源、专属片段与目标文件不被覆盖，待审核后通过 `agentsync --adopt <draft>` 采纳。
- `agentsync --watch` 纳入已安装指令目标监控：直接修改受管副本或 Antigravity 拆分文件时，会自动触发仅限规则的同步（跳过 MCP 写入），把单个工具或编辑器里的修改实时同步回权威源与其他运行时，且不会产生写入死循环。

## 1.3.1

### English

- Add `agentsync skill install`, `remove`, and `status` to manage externally owned skills for selected tools.
- Clarify per-tool instruction fragment behavior in the command-line help.

### 简体中文

- 新增 `agentsync skill install`、`remove` 和 `status`，可为选定工具管理外部技能。
- 在命令行帮助中说明各工具专属规则片段的使用方式。

## 1.3.0

### English

- Add per-runtime instruction fragments: `~/.config/agentsync/instructions/<runtime>.md` appends a fragment to the canonical `AGENTS.md` for one installed tool, which then receives a managed copy (header `overlay="<runtime>"`) instead of a symlink. Removing or blanking the fragment backs up the copy and restores the alias. Unknown fragment names warn, case-insensitive duplicates and unreadable fragments fail before any write, and a whitespace-only fragment counts as absent.
- Keep runtime format rules for merged bodies: Cursor keeps `alwaysApply: true`, Antigravity stays plain Markdown without frontmatter and still splits above `22,000` bytes (split files also record `overlay=`), and Windsurf reports a warning above its 6,000-character `global_rules.md` limit, counting the generated marker.
- Limit fragments to global mode: repository and batch runs ignore `instructions/`, and the watcher treats a fragment-only change as a rules change so MCP files are not rewritten. A linked `instructions/` directory is followed when fingerprinting.
- Never treat generated copies as instruction input: initializing a missing canonical source skips `managed-by: agentsync` files, and imports strip generated overlay sections, so a copied or marker-less generated body cannot seed or duplicate fragment text into `AGENTS.md`. Managed copies and Cursor rules are written atomically.
- Reduce fixed Agent context: managed headers omit source paths and hashes, retained imports use minimal delimiters without origin metadata, and MCP guidance is a compact generic `agentsync:begin/end` block. Synchronization migrates legacy verbose notices and compares bodies rather than header hashes.

### 简体中文

- 新增单工具专属规则：在 `~/.config/agentsync/instructions/<runtime>.md` 写片段后，该工具会在 canonical `AGENTS.md` 之后追加这段内容，并获得带 `overlay="<runtime>"` 头部标记的托管副本，而不是符号链接。删除或清空片段会备份该副本并恢复别名链接。未知文件名只告警；大小写重名与不可读片段在任何写入前直接报错；仅含空白的片段视为不存在。
- 合并后的正文仍遵守各工具格式：Cursor 保留 `alwaysApply: true`；Antigravity 保持无 frontmatter 的纯 Markdown，超过 `22,000` 字节仍会自动切分（切分文件同样记录 `overlay=`）；Windsurf 超过 `global_rules.md` 的 6,000 字符上限时给出告警，并计入生成头部的字符。
- 片段只在全局模式生效：仓库模式与批量模式忽略 `instructions/`，watch 仅把片段改动当作规则变更，不重写 MCP 配置；`instructions/` 为符号链接时也能正确监控。
- 生成副本不再作为规则来源：canonical 源缺失需要重建时跳过 `managed-by: agentsync` 文件，导入时会剥离生成的 overlay 段，避免复制来的或去掉了标记的生成内容把专属片段重复写回 `AGENTS.md`；托管副本与 Cursor 规则改为原子写入。
- 减少固定 Agent 上下文：托管头部不再写源路径和哈希；保留的导入内容只用简短分隔符，不写来源元数据；MCP 提示压缩为通用的 `agentsync:begin/end` 块。同步会迁移旧版冗长提示，并通过正文比较而不是头部哈希刷新副本。

## 1.2.1

These notes ship the Antigravity work first tagged `v1.2.0`, which was never published: that tag's release run failed the Windows test fixed below.

### English

- Add Antigravity (App, IDE and CLI) as a supported target: instructions at `~/.gemini/AGENTS.md`, skills at `~/.gemini/config/skills` (App/IDE) and `~/.gemini/antigravity-cli/skills` (CLI), and MCP servers at `~/.gemini/config/mcp_config.json` using the `serverUrl` dialect, created with `0600` permissions.
- Split a canonical `AGENTS.md` larger than 22,000 bytes into managed parts so Antigravity never truncates it: `~/.gemini/AGENTS.md` (no frontmatter) plus `~/.gemini/config/rules/agentsync-part-NN.md` with `trigger: always_on`. Chunks break at structural boundaries, stay at or below 22,000 bytes each, and leftover part files are backed up and pruned when the source shrinks; a source at or below 22,000 bytes stays a direct alias.
- Gate Gemini CLI targets on Gemini-specific markers when `~/.gemini` also contains Antigravity data, so an Antigravity-only machine gets no `~/.gemini/GEMINI.md` or `~/.gemini/settings.json` and no duplicate instruction loading.
- Accept `AGENTSYNC_VERSION=latest` in `install.ps1`, matching `install.sh`.
- Make the `Installers` workflow install the Homebrew cask on Linux (using Homebrew's Linux prefix when it is not on `PATH`) and fail instead of skipping when Homebrew is missing; the repository check no longer treats `/home/linuxbrew` as a personal home path.
- Document the Antigravity rule limit and split behavior, the Windows hardlink re-import defect and the Windows acceptance procedure, and verified Linux Homebrew support.
- Fix the Windows-only failure in the Antigravity MCP test: the `0600` new-file assertion now runs only on platforms that honor POSIX permission bits, matching the other MCP permission tests. Product behavior is unchanged; Windows ignores those bits and reports a synthetic `0666`.

### 简体中文

本次发布包含先以 `v1.2.0` 打标签、但从未发布的 Antigravity 功能：该标签的发布流程被下面修复的 Windows 测试拦住。

- 新增 Antigravity（App、IDE 与 CLI）支持：规则写入 `~/.gemini/AGENTS.md`，Skill 写入 `~/.gemini/config/skills`（App/IDE）与 `~/.gemini/antigravity-cli/skills`（CLI），MCP 服务器写入 `~/.gemini/config/mcp_config.json`（`serverUrl` 方言，新建文件权限 `0600`）。
- canonical `AGENTS.md` 超过 22,000 字节时自动切分，避免 Antigravity 截断：生成不带 frontmatter 的 `~/.gemini/AGENTS.md`，以及带 `trigger: always_on` 的 `~/.gemini/config/rules/agentsync-part-NN.md`。切分点落在结构边界，每片不超过 22,000 字节；源文件变短时旧分片会被备份并清理；源文件不超过 22,000 字节时仍保持直接链接。
- 当 `~/.gemini` 同时存在 Antigravity 数据时，Gemini CLI 目标改为按 Gemini 专有标记判断，仅使用 Antigravity 的机器不再生成 `~/.gemini/GEMINI.md` 或 `~/.gemini/settings.json`，也不会重复加载规则。
- `install.ps1` 支持 `AGENTSYNC_VERSION=latest`，与 `install.sh` 一致。
- `Installers` 工作流在 Linux 上真正安装 Homebrew cask（Homebrew 不在 `PATH` 时使用其 Linux 安装前缀），缺少 Homebrew 时报错而不是跳过；仓库检查不再把 `/home/linuxbrew` 当作个人主目录路径。
- 补充文档：Antigravity 规则上限与切分方式、Windows 硬链接重新导入缺陷与 Windows 验收流程，以及已验证的 Linux Homebrew 支持。
- 修复 Antigravity MCP 测试在 Windows 上的失败：`0600` 新建文件断言改为只在支持 POSIX 权限位的平台上运行，与其他 MCP 权限测试一致。产品行为不变；Windows 忽略这些权限位，会返回合成的 `0666`。

## 1.1.0

### English

- Fix Windows skill-directory sync without symbolic-link permission (Developer Mode off, not elevated): skill folders now link through an NTFS directory junction instead of failing, and the CLI reports `junction`. Directories never fall back to a static copy; when a junction is impossible too (for example on a non-NTFS volume), agentsync stops with Developer Mode guidance. Backup, rollback, replacement and overlap checks recognize junctions and never touch their targets.
- Add `agentsync --version`.
- Add one-line installers: `install.ps1` for Windows (amd64/arm64, checksum-verified `agentsync_windows_<arch>.zip`) and `install.sh` for macOS/Linux (amd64/arm64, checksum-verified tarballs), with a manual installer verification workflow. Release archives now include Windows arm64.
- Add Windows watcher templates (`contrib/windows/install-watcher.ps1`, `uninstall-watcher.ps1`): a per-user scheduled task runs `agentsync --watch` at sign-in with no console window; the uninstaller removes exactly what install created.
- Document the full supported-tool list, per-tool skill/MCP filtering, `.gitignore`/`.stignore` gating for `mcp.json`, and Windows symlink-then-junction skill linking.

### 简体中文

- 修复 Windows 在没有符号链接权限时（未开开发者模式、非管理员）无法同步 Skill 目录的问题：Skill 文件夹改用 NTFS 目录联接（junction）链接，不再报错，命令输出显示 `junction`。目录绝不退回为静态副本；连联接也无法创建时（例如非 NTFS 卷），agentsync 会停止并提示开启开发者模式。备份、回滚、替换与重叠检查都能识别联接，且绝不改动其指向的内容。
- 新增 `agentsync --version`。
- 新增一键安装脚本：Windows 用 `install.ps1`（amd64/arm64，校验 `agentsync_windows_<arch>.zip` 的 SHA-256），macOS/Linux 用 `install.sh`（amd64/arm64，校验对应 tarball），并配有手动安装验证工作流。Release 归档新增 Windows arm64。
- 新增 Windows 后台任务模板（`contrib/windows/install-watcher.ps1`、`uninstall-watcher.ps1`）：以按用户的计划任务在登录时运行 `agentsync --watch`，无控制台窗口；卸载脚本只移除安装时创建的内容。
- 补齐文档：完整的支持工具列表、按工具的 Skill/MCP 过滤、`mcp.json` 的 `.gitignore`/`.stignore` 写入条件，以及 Windows 下先符号链接后目录联接（junction）的 Skill 链接方式。

## 1.0.0

### English

- First stable release, with no functional changes since 0.16.5. The 0.16.x series resolved all 17 confirmed review defects and migrated the Homebrew Cask hook to the supported declarative format.

### 简体中文

- 首个稳定版本，自 0.16.5 起无功能变化。0.16.x 系列已修复审查确认的全部 17 项缺陷，并将 Homebrew Cask 钩子迁移至受支持的声明式写法。

## 0.16.5

### English

- Migrate the Homebrew Cask post-install hook to GoReleaser's declarative `install_steps` DSL, following the `homebrew_casks.hooks.post.install` deprecation. The quarantine-bit removal behavior on macOS is unchanged.

### 简体中文

- 将 Homebrew Cask 安装后钩子迁移至 GoReleaser 声明式 `install_steps` 写法，跟进 `homebrew_casks.hooks.post.install` 弃用说明；macOS 去隔离位行为不变。

## 0.16.4

### English

- Fix all 17 confirmed review defects, including destructive skill staging, backup-name collisions, unrelated TOML configuration deletion, and malformed MCP entries being treated as server removals.
- Preserve Codex server-local restrictions and authentication, unmanaged Cursor rules, Gemini/Qwen SSE transport, and quoted dotted server names. Reject Crush shell command substitution and ambiguous policy targets.
- Reject unexpected arguments before writes, report blocked targets and batch-scan failures correctly, reconcile watcher inputs, and make skill materialization and latest-backup rollback safe and reversible.
- Add 18 isolated real-CLI safety scenarios and expanded regression coverage. Require Go 1.25.8 or newer and recommend the patched Go 1.26.10 toolchain. Previously overwritten backup contents cannot be recovered; ambiguous legacy manifests are rejected instead of restoring incorrect data.

### 简体中文

- 修复本次审查确认的全部 17 项缺陷，包括 Skill 临时目录误删、备份重名覆盖、非 MCP 的 TOML 配置被删除，以及无效 MCP 条目被误当作删除服务器。
- 保留 Codex 服务器的本地限制与认证、用户自写的 Cursor 规则、Gemini/Qwen 的 SSE 传输方式，以及名称中带点的服务器。拒绝 Crush shell 命令替换和有歧义的策略目标。
- 写入前拒绝多余参数，正确报告被阻止的目标与批量扫描错误，修复 watcher 同步收敛，并确保 Skill 实体化与最近备份回滚安全可逆。
- 新增 18 组隔离的真实 CLI 安全验收场景并扩充回归测试。最低要求 Go 1.25.8，推荐已修补的 Go 1.26.10 工具链。旧版本已覆盖的备份内容无法恢复；有歧义的旧清单会被拒绝，而不会恢复错误数据。
