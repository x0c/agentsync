**语言：** [English](README.md) | 简体中文

<p>
  <img src="docs/images/icon.png" alt="AgentSync 图标" width="72" height="72" />
</p>

# agentsync

**一条命令，统一管理 AI 工具的规则、Skills 和 MCP 配置。**

Claude Code、Codex、OpenCode、Gemini CLI、Antigravity、Qwen Code、Copilot CLI、Kimi Code、Grok CLI、Amp、Crush、Goose、Factory Droid、iFlow、Kilo、Pi、dsh、Cursor、Windsurf、Zed、CodeBuddy、Qoder、Junie、Kiro、JoyCode、Aider Desk 共 26 款工具，外加共享的 `~/.agents` 入口，本机只维护一份配置。轻量，单个可执行文件。

[![CI](https://github.com/x0c/agentsync/actions/workflows/ci.yml/badge.svg)](https://github.com/x0c/agentsync/actions/workflows/ci.yml) [![Release](https://img.shields.io/github/v/release/x0c/agentsync)](https://github.com/x0c/agentsync/releases/latest) [![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

![运行一次 agentsync，同步规则、Skills 和 MCP](docs/images/demo.gif)

*Claude Code 与 Codex 的真实运行演示；为便于阅读，仅展示部分输出。*

> **本地优先设计：** 100% 本地执行 · 零遥测 · 支持 `agentsync --check` 预览变更 · `agentsync --rollback latest` 自动快照回滚。

## 安装

**Windows — PowerShell：**

```powershell
irm https://raw.githubusercontent.com/x0c/agentsync/main/install.ps1 | iex
```

**macOS / Linux — shell：**

```sh
curl -fsSL https://raw.githubusercontent.com/x0c/agentsync/main/install.sh | sh
```

安装脚本会下载匹配的 Release 压缩包（Windows 为 `agentsync_windows_<arch>.zip`，macOS/Linux 为 `agentsync_<os>_<arch>.tar.gz`），并在安装前校验 SHA-256。`AGENTSYNC_INSTALL_DIR` 可覆盖默认安装目录（Windows 默认为 `%LOCALAPPDATA%\Programs\agentsync\bin`，macOS/Linux 默认为 `~/.local/bin`）；Windows 安装脚本会将其加入用户 PATH。

**macOS / Linux — Homebrew：**

```sh
brew install --cask x0c/tap/agentsync
```

**任意系统 — Go 1.25.8+：**

```sh
go install github.com/x0c/agentsync@latest
```

如有需要，将 Go 的 bin 目录加入 PATH（通常为 `~/go/bin`；Windows 为 `%USERPROFILE%\go\bin`）。

**既不用安装脚本也不用 Go：** 下载并解压 [Release 中的可执行文件](https://github.com/x0c/agentsync/releases/latest)，放到 PATH 中即可。支持 macOS 和 Linux（arm64 / amd64），以及 Windows（arm64 / amd64），附带校验和文件。

## 使用

先预览，再执行：

```sh
agentsync --check
agentsync
```

就这一条。它会合并已有规则、收集完整的 Skill 文件夹，并导入 MCP 服务器配置，统一到一个共享目录，再为已安装的工具建立链接或写入对应格式的配置。替换前自动备份，未安装的工具自动跳过。

此后，只需维护 `~/.config/agentsync/`（Windows 为 `%USERPROFILE%\.config\agentsync\`）中的这四项：

| 文件 | 只维护一份的内容 |
|---|---|
| `AGENTS.md` | 全局规则 |
| `skills/` | 完整的 Skill 文件夹，包含脚本与参考资料 |
| `mcp.json` | MCP 服务器配置 |
| `instructions/` | 可选的单工具专属片段，例如 `pi.md` |

修改后再运行一次 `agentsync`，也可以使用下方的自动同步。

## Web 界面

想直观查看每个 AI 工具启动时实际加载了多少上下文、在线浏览和编辑规则文档、按工具开关 Skills / MCP，或可视化预览变更与回滚备份，可以直接启动内置的本地 Web 界面：

```sh
agentsync ui
```

默认监听本机 `http://127.0.0.1:3847`（支持 `--addr` 自定义地址、`--no-open` 不自动打开浏览器）。100% 本地运行，支持磁盘变更实时推送（SSE）、`⌘K` / `Ctrl+K` 全局命令面板与浅色/深色主题。

![AgentSync Web 界面总览 — 查看各已安装 AI 工具的启动上下文 Token 占用](docs/images/ui-overview.png)
*总览（Overview）— 在各已安装 AI 工具间切换，直观查看实际的启动上下文 Token 构成（全局规则、单工具专属片段、Skill 索引描述与 MCP 工具 Schema）。*

<table>
  <tr>
    <td width="50%" valign="top">
      <img src="docs/images/ui-docs.png" alt="文档阅读器与实时 Markdown 编辑器" />
      <br />
      <strong>文档阅读与编辑</strong> — 集中浏览 <code>AGENTS.md</code>、单工具片段与知识库文档，支持阅读 / 编辑 / 分屏模式，以及目录大纲与双向链接。
    </td>
    <td width="50%" valign="top">
      <img src="docs/images/ui-docs-graph.png" alt="文档知识图谱与断链诊断" />
      <br />
      <strong>知识图谱与链接体检</strong> — 从 <code>AGENTS.md</code> 沿索引中心展开层级结构，支持单跳聚焦浏览，并自动发现孤立文档与断链。
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <img src="docs/images/ui-skills.png" alt="Skills 列表与单工具开关抽屉" />
      <br />
      <strong>按工具控制 Skills</strong> — 查看每个 Skill 的启动索引 Token 开销，点击即可按工具单独开关同步范围（直接写入 <code>sync-policy.json</code>）。
    </td>
    <td width="50%" valign="top">
      <img src="docs/images/ui-mcp.png" alt="MCP 服务器矩阵与单工具过滤" />
      <br />
      <strong>MCP 服务器矩阵</strong> — 一览各服务器的传输方式、启动 Token 估算与按工具过滤状态，且绝不展示敏感环境变量或请求头密钥。
    </td>
  </tr>
</table>

![AgentSync Web 界面同步预览与快照回滚（深色模式）](docs/images/ui-sync-dark.png)
*同步与历史（深色模式）— 在浏览器中执行 dry-run 预览、一键切换后台自动同步、展开查看每次备份快照的文件变更并一键回滚。*

## 按需使用

| 需求 | 命令 |
|---|---|
| 只预览，不修改文件 | `agentsync --check` |
| 管理默认后台自动同步服务 | `agentsync watch <enable\|disable\|status>` |
| 在前台持续监听同步 | `agentsync --watch` |
| 仅单次同步，不注册后台服务 | `agentsync --no-watch` |
| 还原最近一次备份 | `agentsync --rollback latest` |
| 将项目的 `CLAUDE.md` 链接到 `AGENTS.md` | `agentsync --repo` |
| 读写共享目录中的 Skill（列出、查看、写入、删除） | `agentsync skill <list\|get\|set\|delete>` |
| 读写共享目录中的 MCP 服务（列出、查看、写入、删除） | `agentsync mcp <list\|get\|set\|delete>` |
| 启动本地 Web 管理界面（文档、Skills、MCP、同步历史） | `agentsync ui` |
| 启动本地 Web 界面 | `agentsync ui [--addr 127.0.0.1:3847] [--no-open]` |
| 检查各工具实际生效上下文与 Token | `agentsync inspect [--runtime <name>] [--json]` |
| 查看版本号 | `agentsync --version` |

后台服务、批量同步仓库、按工具过滤与备份详情，见 [使用指南](docs/AGENTSYNC_GUIDE.md)。

## 几点说明

- 默认管理**本机的全局配置**；项目文件走独立的仓库模式。
- 各工具支持的能力不同，详见 [规则与 Skill 支持](docs/agent_runtime_global_paths.md) 和 [MCP 支持](docs/agent_runtime_mcp_paths.md)。
- 规则与 Skill 尽量使用链接；Cursor 会生成由 `agentsync` 托管的 `.mdc` 规则文件；Antigravity 在主规则不超过 `22,000` 字节时保持符号链接，超过后会自动按结构切分为受托管的 `~/.gemini/AGENTS.md` 与 `~/.gemini/config/rules/agentsync-part-*.md`（带 `trigger: always_on`），以避开 Antigravity 单文件 `24,000` 字节截断上限；Windows 下 Skill 目录优先建符号链接，其次用 NTFS 目录联接（junction），否则报错并提示开启 Windows 开发者模式。另见 [Cursor 规则加载限制](docs/AGENTSYNC_GUIDE.md#cursor-rules-visible-in-settings-but-absent-from-the-prompt)。
- 可用共享目录旁的 `sync-policy.json` 按工具过滤服务器、Skill 或规则，详见 [过滤配置](docs/AGENTSYNC_GUIDE.md#global-synchronization)。过滤不会删除源文件中的内容。
- 只想让某个工具多看到一段规则时，在 `instructions/<runtime>.md` 写片段（例如 `instructions/pi.md`）：`agentsync` 会把它以标记块追加在主规则之后，并为该工具写入受托管的副本而不是链接，这段限制只作用于需要它的那个工具。没有片段的工具仍保持链接。Cursor 保留 `alwaysApply` frontmatter；Windsurf 的 `global_rules.md` 超过 6,000 字符时会给出警告。详见 [单工具专属规则](docs/AGENTSYNC_GUIDE.md#per-tool-instruction-fragments)。
- 可以直接修改共享目录中的 `AGENTS.md`，也可以直接修改受托管的指令副本（如带专属片段的 `~/.pi/agent/AGENTS.md`、Cursor `.mdc` 或 Antigravity 拆分文件）：`agentsync` 与 `agentsync --watch` 会基于上次同步基线执行三方合并，把公共正文回写到 `AGENTS.md`、把专属片段回写到 `instructions/<runtime>.md`，遇到同位置冲突时生成合并草稿并停在 `blocked`，不会静默覆盖。MCP 配置仍只从 `mcp.json` 向外同步；`mcp.json` 可能含令牌与本机路径，请保留在本机。仅当配置目录已经是 Git 仓库（含 `.git`）或 Syncthing 文件夹（含 `.stfolder`）时，才会写入保护 `mcp.json` 的 `.gitignore` / `.stignore` 条目。
- 安全检查会拒绝不支持的参数、无效 MCP 条目和不安全的 Skill 目录重叠。生成副本前先合入用户自写的个性化规则；同名的 Codex 服务器保留各自的本地限制与认证配置。回滚机制采用防冲突的独立备份快照，且 `--rollback latest` 会自动跳过无文件变更的空记录。详见 [内容保留边界](docs/AGENTSYNC_KNOWLEDGE_BASE.md)。

遇到问题或希望支持新工具？[提交 Issue](https://github.com/x0c/agentsync/issues)，附上工具名称、系统和脱敏输出。贡献规范见 [AGENTS.md](AGENTS.md)。

## 常见问题

### 如何在 Claude Code、Cursor、Codex 和 Windsurf 之间同步 `CLAUDE.md`、`AGENTS.md`、Skills 与 MCP 配置？

只需维护 `~/.config/agentsync/` 中的一份共享配置（`AGENTS.md`、`skills/`、`mcp.json` 以及可选的 `instructions/<runtime>.md`），先用 `agentsync --check` 预览变更，再运行 `agentsync` 或 `agentsync --watch` 自动同步；在项目仓库内可运行 `agentsync --repo` 将 `CLAUDE.md` 链接到 `AGENTS.md`。

### `agentsync` 会修改我的现有配置吗？会不会上传 `mcp.json` 里的密钥？

会先备份再写入，且绝对不会上传任何内容。`agentsync` 100% 本地执行、零遥测，不向外部上传规则或令牌；每次覆盖前都会生成防冲突备份快照，可通过 `agentsync --rollback latest` 恢复，`--check` 模式可只预览不写盘。

### `x0c/agentsync` 与手动建软链接有什么区别？

手动软链接无法应对不同工具的格式差异与体积限制。`agentsync` 会自动为 Cursor 生成带 `alwaysApply` 的 `.mdc` 规则、在 Antigravity 超过 24 KB 时自动分片、处理 Windows 符号链接与目录联接、支持单工具专属片段 `instructions/<runtime>.md`，并通过 `sync-policy.json` 按工具过滤条目。

## 🧩 AI 编程工具链里的相关工具

如果你每天在多个 AI 编程助手之间切换，看看这套本地优先工具链的其余部分：

| 仓库 | 说明 |
| :--- | :--- |
| **[corral](https://github.com/corral-dev/corral)** | 在终端会话管理器里并排跑 Claude Code、Codex、OpenCode、Cursor 和 Pi，再从 iPhone 或 Mac 上继续。 |
| **[subswap](https://github.com/x0c/subswap)** | 查剩余额度，一键切换 Claude Code、Codex、Cursor、Kimi Code 和 OpenCode 的账号，不用反复登录。 |
| **[agent-doc-skills](https://github.com/x0c/agent-doc-skills)** | 可导航的项目知识库 skills（`doc-init`、`doc-update`、`doc-compact`），让 coding agent 不再每个会话都重新认识你的仓库。 |
| **[seshkit](https://github.com/x0c/seshkit)** | 从磁盘解析、导出本地 Claude Code、Codex CLI 和 Cursor 会话记录文件。 |

## 许可证

[MIT](LICENSE)
