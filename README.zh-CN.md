**语言：** [English](README.md) | 简体中文

<p>
  <img src="docs/images/icon.png" alt="AgentSync 图标" width="72" height="72" />
</p>

# agentsync

**告别在多个 AI 编程助手之间反复复制粘贴规则、Skill 和 MCP 配置。**

只需在本机 `~/.config/agentsync/` 维护一份配置，就能自动同步到 **27 款 AI 编程助手**（包括 Claude Code、Cursor、Codex、OpenCode、Gemini CLI、Devin Local、Zed 等）以及共享的 `~/.agents` 入口。单个轻量可执行文件，内置本地 Web 界面。

[![CI](https://github.com/x0c/agentsync/actions/workflows/ci.yml/badge.svg)](https://github.com/x0c/agentsync/actions/workflows/ci.yml) [![Release](https://img.shields.io/github/v/release/x0c/agentsync)](https://github.com/x0c/agentsync/releases/latest) [![License: MITNC-1.0](https://img.shields.io/badge/License-MITNC--1.0-red.svg)](LICENSE)

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/ui-demo-dark.gif" />
  <img src="docs/images/ui-demo-light.gif" alt="AgentSync Web 界面演示 — 查看各 AI 编程助手的启动上下文 Token 构成、浏览文档与知识图谱、按助手开关 Skill 与实测 MCP 工具开销、以及一键回滚同步快照" />
</picture>

*内置本地 Web 界面（`agentsync ui`）— 自动适配浅色/深色主题，支持中英双语切换，关闭所有标签页 30 秒后自动退出释放内存。*

> **本地优先设计：** 100% 本地执行 · 零遥测 · 只读预览变更（`agentsync --check`） · 自动备份快照一键回滚（`agentsync --rollback latest`）。

## 核心能力

- **一处维护，全端同步：** 只需维护一份全局 `AGENTS.md`、一个 `skills/` 目录（含脚本与参考资料）和一份 `mcp.json`。`agentsync` 会按各已安装 AI 编程助手的原生格式建立链接或转换配置，未安装的自动跳过。
- **默认后台自动同步：** 运行一次 `agentsync` 即可完成同步并自动注册轻量后台监听服务（macOS `launchd`、Linux `systemd --user`、Windows 计划任务），后续修改配置自动实时同步。
- **内置本地 Web 界面与 Token 预算体检：** 运行 `agentsync ui` 即可直观查看每个助手启动时实际加载了多少 Token，支持**实时探测 MCP 工具 Schema**（区分即时加载与延迟加载）、在线编辑 `AGENTS.md` 与文档**知识图谱**，以及按助手可视化开关 Skill 和 MCP。
- **单助手专属规则与双向同步：** 想只给某一款助手加额外规则，直接放进 `instructions/<runtime>.md`（如 `instructions/cursor.md`）。直接编辑托管副本（如 Cursor `.mdc` 或 Antigravity 分片文件）时，会通过三方合并安全回写，遇到冲突生成草稿，绝不静默覆盖。
- **安全不丢配置：** 写入前自动合入已有规则、Skill 与 MCP；每次替换前保存带时间戳的独立备份快照；MCP 密钥始终留在本地，Web 界面全程脱敏展示。

<details>
<summary><strong>支持的 27 款 AI 编程助手（外加共享 <code>~/.agents</code> 入口）</strong></summary>

Claude Code、Codex、OpenCode、Gemini CLI、Antigravity、Qwen Code、Copilot CLI、Kimi Code、Grok CLI、Amp、Crush、Goose、Factory Droid、iFlow、Kilo、Pi、dsh、Cursor、Windsurf（旧版 Cascade）、Devin Local、Zed、CodeBuddy、Qoder、Junie、Kiro、JoyCode、Aider Desk，外加共享的 `~/.agents` 入口。

各助手支持范围略有差异，详见 [规则与 Skill 路径](docs/agent_runtime_global_paths.md) 和 [MCP 路径与格式](docs/agent_runtime_mcp_paths.md)。

</details>

## 安装

**支持的平台：** macOS、Linux、Windows（`arm64` / `amd64`）。

**macOS / Linux — Homebrew：**

```sh
brew install --cask x0c/tap/agentsync
```

**macOS / Linux — shell：**

```sh
curl -fsSL https://raw.githubusercontent.com/x0c/agentsync/main/install.sh | sh
```

**Windows — PowerShell：**

```powershell
irm https://raw.githubusercontent.com/x0c/agentsync/main/install.ps1 | iex
```

<details>
<summary>其他安装方式（Go 安装、手动下载二进制、自定义安装目录）</summary>

- **Go 1.25.8+（任意系统）：**
  ```sh
  go install github.com/x0c/agentsync@latest
  ```
  如有需要，将 Go 的 bin 目录加入 `PATH`（macOS/Linux 通常为 `~/go/bin`；Windows 为 `%USERPROFILE%\go\bin`）。
- **手动下载预编译二进制：** 前往 [Release 页面](https://github.com/x0c/agentsync/releases/latest) 下载对应系统的压缩包（附带 SHA-256 校验和），解压后放入 `PATH` 即可。
- **自定义安装路径：** shell 与 PowerShell 安装脚本均会在安装前校验 SHA-256。可通过 `AGENTSYNC_INSTALL_DIR` 覆盖默认目录（macOS/Linux 默认为 `~/.local/bin`；Windows 默认为 `%LOCALAPPDATA%\Programs\agentsync\bin`，脚本会自动加入用户 `PATH`）。

</details>

## 快速上手

### 1. 预览并同步现有配置

```sh
agentsync --check   # 只预览变更，不修改任何文件
agentsync           # 执行同步，并开启后台自动同步
```

![运行一次 agentsync，同步规则、Skills 和 MCP](docs/images/demo.gif)

*Claude Code 与 Codex 的真实隔离运行演示；为便于阅读，仅展示部分输出。*

首次运行时，`agentsync` 会自动合入你已有的规则、收集完整的 Skill 目录并导入 MCP 服务器配置到 `~/.config/agentsync/`（Windows 为 `%USERPROFILE%\.config\agentsync\`），再按各自原生格式写回或链接到所有已安装的 AI 编程助手。

此后，你只需维护这四项：

| `~/.config/agentsync/` 中的路径 | 只维护一份的内容 |
|---|---|
| `AGENTS.md` | 所有助手共享的全局规则 |
| `skills/` | 完整的 Skill 文件夹（包含脚本与参考资料） |
| `mcp.json` | MCP 服务器配置（自动转换为各助手对应格式） |
| `instructions/<runtime>.md` | 可选的单助手专属规则片段（例如 `instructions/cursor.md`） |

### 2. 打开本地 Web 界面

```sh
agentsync ui
```

默认监听本机 `http://127.0.0.1:3847`（支持 `--addr` 自定义地址、`--no-open` 不自动打开浏览器），包含四个核心视图：

- **总览（Overview）：** 在各已安装助手（或指定项目仓库）之间切换，直观查看启动上下文 Token 构成——包括全局规则、单助手专属片段、Skill 索引描述与实测 MCP 工具 Schema。
- **文档与知识图谱（Docs）：** 浏览与编辑 `AGENTS.md`、单助手片段及关联 `docs/` 文档，提供目录大纲、双向链接、分层知识图谱、单跳聚焦浏览以及断链/孤立文档体检。
- **Skills 与 MCP：** 点击即可按助手开关单个 Skill 或 MCP（即时保存且支持撤销），支持实时探测 stdio / Streamable HTTP / SSE 协议的 MCP 工具列表与单工具 Token 占比，且绝不暴露环境变量或请求头中的密钥。
- **同步与历史（Sync & History）：** 执行只读预览、一键切换后台自动同步、处理合并草稿，以及展开查看每次备份快照的文件变更并一键回滚。

## 常用命令

| 需求 | 命令 |
|---|---|
| 同步一次并确保后台自动同步运行 | `agentsync` |
| 只预览变更，不修改文件 | `agentsync --check` |
| 启动本地 Web 界面 | `agentsync ui [--addr 127.0.0.1:3847] [--no-open]` |
| 在终端检查各助手生效上下文与 Token | `agentsync inspect [--runtime <name>] [--repo <path>] [--json]` |
| 管理后台自动同步服务 | `agentsync watch <enable\|disable\|status>` |
| 在前台持续监听同步 | `agentsync --watch` |
| 仅单次同步，不注册后台服务 | `agentsync --no-watch` |
| 还原最近一次备份快照 | `agentsync --rollback latest` |
| 将项目的 `CLAUDE.md` 链接到 `AGENTS.md` | `agentsync --repo` |
| 在终端读写共享目录中的 Skill | `agentsync skill <list\|get\|set\|delete>` |
| 安装或移除插件托管的 Skill | `agentsync skill <install\|remove\|status>` |
| 在终端读写共享目录中的 MCP 服务 | `agentsync mcp <list\|get\|set\|delete>` |
| 查看版本号 | `agentsync --version` |

批量同步仓库（`--all`）、过滤策略、后台服务配置与排错指南，见 [使用指南](docs/AGENTSYNC_GUIDE.md)。

## 同步机制与安全保障

- **默认管理全局配置：** `agentsync` 默认管理本机全局配置；项目级 `CLAUDE.md` / `AGENTS.md` 同步通过独立的 `agentsync --repo` 完成。
- **Antigravity 自定义智能体：** 把 `<name>.md` 或 `<name>/agent.md` 放入 `~/.config/agentsync/antigravity/agents/`。全局同步时会逐个创建指向这些文件的软链接，保留 `~/.gemini/config/agents/` 中的自有文件。
- **自动适配格式与体积限制：** 能用软链接的地方尽量用软链接；遇到格式或长度限制自动适配——例如为 Cursor 生成带 `alwaysApply` 的 `.mdc` 规则，在 Antigravity 主规则超过 22 KB 时自动分片以避开其 24 KB 单文件截断上限。
- **独立备份与本地隐私：** 每次覆盖前都会生成防冲突的独立备份快照（`--rollback latest` 自动跳过无变更的空记录）。`mcp.json` 仅由本机向外单向同步，防止令牌或本机路径外泄。

<details>
<summary><strong>深入了解底层细节（三方合并、按助手过滤、Windows 链接、边界限制）</strong></summary>

- **按助手过滤（`sync-policy.json`）：** 可按助手单独排除指定的 MCP 服务、Skill 或规则，且不会删除源文件中的任何内容。详见 [过滤配置](docs/AGENTSYNC_GUIDE.md#global-synchronization)。
- **单助手专属规则片段（`instructions/<runtime>.md`）：** 会以标记块追加在主规则之后，并为该助手写入托管副本，其他无片段的助手仍保持链接。Cursor 保留 `alwaysApply` frontmatter；Windsurf 超过 6,000 字符上限时会给出警告。详见 [单助手专属规则](docs/AGENTSYNC_GUIDE.md#per-tool-instruction-fragments)。
- **双向三方合并：** 直接修改托管副本（如带专属片段的目标文件、Cursor `.mdc` 或 Antigravity 拆分文件）时，会基于上次同步基线执行三方合并：公共正文回写到 `AGENTS.md`，专属片段回写到 `instructions/<runtime>.md`；同位置冲突时生成可审核的合并草稿（`agentsync --adopt <draft>`），不会静默覆盖。
- **Windows 链接策略：** Skill 目录优先创建符号链接，其次回退为 NTFS 目录联接（junction）；若两者均不可用，会明确报错并提示开启 Windows 开发者模式。
- **Git / Syncthing 忽略保护：** 仅当 `~/.config/agentsync/` 本身已是 Git 仓库（含 `.git`）或 Syncthing 文件夹（含 `.stfolder`）时，才会写入保护 `mcp.json` 的 `.gitignore` / `.stignore` 条目。
- **MCP 兼容性：** OpenCode 保留已有的 v1、v2 服务布局与禁用状态；Kimi Code 使用原生传输配置；Goose 遇到不支持的 SSE 会明确提示，不会当作 HTTP 写入。详见[各助手的本地限制](docs/agent_runtime_mcp_paths.md#runtime-local-restrictions)。
- **内容保留边界：** 混合配置文件中的无关设置（如 Codex 同名服务器的本地限制与认证项）会被完整保留。详见 [内容保留边界](docs/AGENTSYNC_KNOWLEDGE_BASE.md) 与 [Cursor 规则加载限制](docs/AGENTSYNC_GUIDE.md#cursor-rules-visible-in-settings-but-absent-from-the-prompt)。

</details>

遇到问题或希望支持新的 AI 编程助手？欢迎 [提交 Issue](https://github.com/x0c/agentsync/issues)，附上助手名称、操作系统和脱敏输出。贡献规范见 [AGENTS.md](AGENTS.md)。

## 常见问题

### 如何在 Claude Code、Cursor、Codex 和 Windsurf 之间同步 `CLAUDE.md`、`AGENTS.md`、Skill 与 MCP 配置？

只需在 `~/.config/agentsync/` 维护一份配置（`AGENTS.md`、`skills/`、`mcp.json` 以及可选的 `instructions/<runtime>.md`），先用 `agentsync --check` 预览变更，再运行 `agentsync` 完成同步并开启后台自动同步；在单个项目仓库内可运行 `agentsync --repo` 将 `CLAUDE.md` 链接到 `AGENTS.md`。

### `agentsync` 会破坏我的现有配置吗？会不会上传 `mcp.json` 里的密钥？

不会。`agentsync` 100% 本地执行、零遥测，绝不上传规则、Skill 或 MCP 令牌；写入前会合入已有内容，覆盖前自动保存独立备份快照（随时可用 `agentsync --rollback latest` 恢复），也可先用 `agentsync --check` 只读预览。

### `agentsync` 与手动建软链接有什么区别？

手动软链接无法应对不同 AI 编程助手的格式差异与体积限制。`agentsync` 会自动为 Cursor 生成带 `alwaysApply` 的 `.mdc` 规则、在 Antigravity 超过 24 KB 时自动分片、处理 Windows 符号链接与目录联接、自动在 JSON/TOML/YAML 之间转换 MCP 配置、支持单助手规则片段与策略过滤，并内置本地 Web 界面直观检查启动上下文 Token 占用。

## 🧩 AI 编程工具链里的相关工具

如果你每天在多个 AI 编程助手之间切换，看看这套本地优先工具链的其余部分：

| 仓库 | 说明 |
| :--- | :--- |
| **[corral](https://github.com/corral-dev/corral)** | 在终端会话管理器里并排跑 Claude Code、Codex、OpenCode、Cursor 和 Pi，再从 iPhone 或 Mac 上继续。 |
| **[subswap](https://github.com/x0c/subswap)** | 查剩余额度，一键切换 Claude Code、Codex、Cursor、Kimi Code 和 OpenCode 的账号，不用反复登录。 |
| **[repomem](https://github.com/x0c/repomem)** | 可导航的项目记忆工具套件（`repomem-xray`、`repomem-sync`、`repomem-compact`），让 coding agent 不再每个会话都重新认识你的仓库。 |
| **[seshkit](https://github.com/x0c/seshkit)** | 从磁盘解析、导出本地 Claude Code、Codex CLI 和 Cursor 会话记录文件。 |

## 许可证

[MITNC-1.0](LICENSE)
