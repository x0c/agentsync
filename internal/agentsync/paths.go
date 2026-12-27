package agentsync

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

func defaultGlobalConfig() (Config, error) {
	source, err := expandPath("~/.config/agentsync/AGENTS.md")
	if err != nil {
		return Config{}, err
	}
	skillSource, err := expandPath("~/.config/agentsync/skills")
	if err != nil {
		return Config{}, err
	}
	geminiHome, err := expandPath("~/.gemini")
	if err != nil {
		return Config{}, err
	}
	geminiDetect := geminiCLIDetectPath(geminiHome, source)
	devinRoot := nativeUserConfigPath("devin", runtime.GOOS, os.Getenv("APPDATA"))
	zedRules, zedMCP := zedUserTargets(runtime.GOOS, os.Getenv("APPDATA"))
	codexHome := configuredRuntimeHome("~/.codex", os.Getenv("CODEX_HOME"))
	copilotHome := configuredRuntimeHome("~/.copilot", os.Getenv("COPILOT_HOME"))
	skipRuntime := func(name string) bool {
		return (name == "zed" && zedRules.Path == "") ||
			(name == "codex" && codexHome == "") ||
			(name == "copilot" && copilotHome == "")
	}
	devinRules := "~/.devin"
	devinDetect := devinRoot
	if rulesHome, err := expandPath(devinRules); err == nil && pathExists(rulesHome) {
		devinDetect = devinRules
	}
	// Detect uses each runtime home directory; create instruction and skill aliases
	// only when that directory already exists. Absent runtimes leave no files behind.
	targets := []Target{
		// Major CLI agents
		{Name: "codex", Path: filepath.Join(codexHome, "AGENTS.md"), Mode: "link", Detect: codexHome},
		{Name: "opencode", Path: "~/.config/opencode/AGENTS.md", Mode: "link", Detect: "~/.config/opencode"},
		{Name: "claude", Path: "~/.claude/CLAUDE.md", Mode: "claude", Detect: "~/.claude"},
		{Name: "gemini", Path: "~/.gemini/GEMINI.md", Mode: "link", Detect: geminiDetect},
		{Name: "antigravity", Path: "~/.gemini/AGENTS.md", Mode: "antigravity", Detect: "~/.gemini/config"},
		{Name: "qwen", Path: "~/.qwen/QWEN.md", Mode: "link", Detect: "~/.qwen"},
		{Name: "copilot", Path: filepath.Join(copilotHome, "copilot-instructions.md"), Mode: "link", Detect: copilotHome},
		{Name: "kimi-code", Path: "~/.kimi-code/AGENTS.md", Mode: "link", Detect: "~/.kimi-code"},
		// Open-source and independent CLI agents
		{Name: "grok", Path: "~/.grok/AGENTS.md", Mode: "link", Detect: "~/.grok"},
		{Name: "amp", Path: "~/.config/amp/AGENTS.md", Mode: "link", Detect: "~/.config/amp"},
		{Name: "crush", Path: "~/.config/crush/CRUSH.md", Mode: "link", Detect: "~/.config/crush"},
		{Name: "goose", Path: "~/.config/goose/AGENTS.md", Mode: "link", Detect: "~/.config/goose"},
		{Name: "factory", Path: "~/.factory/AGENTS.md", Mode: "link", Detect: "~/.factory"},
		{Name: "iflow", Path: "~/.iflow/IFLOW.md", Mode: "link", Detect: "~/.iflow"},
		{Name: "kilo", Path: "~/.config/kilo/AGENTS.md", Mode: "link", Detect: "~/.config/kilo"},
		{Name: "pi", Path: filepath.Join(piAgentDir(), "AGENTS.md"), Mode: "link", Detect: piAgentDir()},
		{Name: "dsh", Path: "~/.dsh/AGENTS.md", Mode: "link", Detect: "~/.dsh"},
		// IDE and editor agents
		{Name: "cursor", Path: "~/.cursor/rules/AGENTS.mdc", Mode: "cursor", Detect: "~/.cursor"},
		{Name: "windsurf", Path: "~/.codeium/windsurf/memories/global_rules.md", Mode: "link", Detect: "~/.codeium/windsurf"},
		{Name: "devin", Path: filepath.Join(devinRules, "global_rules.md"), Mode: "link", Detect: devinDetect},
		zedRules,
		// Vendor-specific agents
		{Name: "codebuddy", Path: "~/.codebuddy/CODEBUDDY.md", Mode: "link", Detect: "~/.codebuddy"},
		{Name: "qoder", Path: "~/.qoder/AGENTS.md", Mode: "link", Detect: "~/.qoder"},
		{Name: "junie", Path: "~/.junie/AGENTS.md", Mode: "link", Detect: "~/.junie"},
		{Name: "kiro", Path: "~/.kiro/steering/AGENTS.md", Mode: "link", Detect: "~/.kiro"},
		{Name: "joycode", Path: "~/.joycode/AGENTS.md", Mode: "link", Detect: "~/.joycode"},
		// Shared ~/.agents entry, synchronized only when it already exists
		{Name: "agents", Path: "~/.agents/AGENTS.md", Mode: "link", Detect: "~/.agents"},
	}
	skillTargets := []SkillTarget{
		// Major CLI agents
		{Name: "claude", Path: "~/.claude/skills", Detect: "~/.claude"},
		{Name: "codex", Path: "~/.codex/skills", Detect: "~/.codex"},
		{Name: "opencode", Path: "~/.config/opencode/skills", Detect: "~/.config/opencode"},
		{Name: "qwen", Path: "~/.qwen/skills", Detect: "~/.qwen"},
		{Name: "copilot", Path: "~/.copilot/skills", Detect: "~/.copilot"},
		{Name: "kimi-code", Path: "~/.kimi-code/skills", Detect: "~/.kimi-code"},
		{Name: "antigravity", Path: "~/.gemini/config/skills", Detect: "~/.gemini/config"},
		{Name: "antigravity", Path: "~/.gemini/antigravity-cli/skills", Detect: "~/.gemini/antigravity-cli"},
		// Open-source and independent CLI agents
		{Name: "grok", Path: "~/.grok/skills", Detect: "~/.grok"},
		{Name: "amp", Path: "~/.config/amp/skills", Detect: "~/.config/amp"},
		{Name: "crush", Path: "~/.config/crush/skills", Detect: "~/.config/crush"},
		{Name: "factory", Path: "~/.factory/skills", Detect: "~/.factory"},
		{Name: "iflow", Path: "~/.iflow/skills", Detect: "~/.iflow"},
		{Name: "aider-desk", Path: "~/.aider-desk/skills", Detect: "~/.aider-desk"},
		// IDE and editor agents
		{Name: "cursor", Path: "~/.cursor/skills", Detect: "~/.cursor"},
		{Name: "windsurf", Path: "~/.codeium/windsurf/skills", Detect: "~/.codeium/windsurf"},
		{Name: "devin", Path: filepath.Join(devinRoot, "skills"), Detect: devinDetect},
		// Vendor-specific agents
		{Name: "codebuddy", Path: "~/.codebuddy/skills", Detect: "~/.codebuddy"},
		{Name: "qoder", Path: "~/.qoder/skills", Detect: "~/.qoder"},
		{Name: "kiro", Path: "~/.kiro/skills", Detect: "~/.kiro"},
		{Name: "joycode", Path: "~/.joycode/skills", Detect: "~/.joycode"},
		{Name: "dsh", Path: "~/.dsh/skills", Detect: "~/.dsh"},
		// Shared skill entry used by Pi and other runtimes
		{Name: "agents", Path: "~/.agents/skills", Detect: "~/.agents"},
	}
	targets = slices.DeleteFunc(targets, func(target Target) bool { return skipRuntime(target.Name) })
	for i := range targets {
		p, err := expandPath(targets[i].Path)
		if err != nil {
			return Config{}, err
		}
		targets[i].Path = p
		d, err := expandPath(targets[i].Detect)
		if err != nil {
			return Config{}, err
		}
		targets[i].Detect = d
	}
	for i := range skillTargets {
		p, err := expandPath(skillTargets[i].Path)
		if err != nil {
			return Config{}, err
		}
		skillTargets[i].Path = p
		d, err := expandPath(skillTargets[i].Detect)
		if err != nil {
			return Config{}, err
		}
		skillTargets[i].Detect = d
	}
	mcpSource, err := expandPath("~/.config/agentsync/mcp.json")
	if err != nil {
		return Config{}, err
	}
	policyPath, err := expandPath("~/.config/agentsync/sync-policy.json")
	if err != nil {
		return Config{}, err
	}
	configDir, err := configRoot()
	if err != nil {
		return Config{}, err
	}
	antigravityAgentSource := filepath.Join(configDir, "antigravity", "agents")
	mcpTargets := []MCPTarget{
		{Name: "codex", Path: filepath.Join(codexHome, "config.toml"), Detect: codexHome, Dialect: "codex", Format: "toml", Mode: "key"},
		{Name: "claude", Path: "~/.claude.json", Detect: "~/.claude", Dialect: "claude", Format: "json", Mode: "key"},
		{Name: "opencode", Path: "~/.config/opencode/opencode.json", Detect: "~/.config/opencode", Dialect: "opencode", Format: "json", Mode: "key"},
		{Name: "gemini", Path: "~/.gemini/settings.json", Detect: geminiDetect, Dialect: "gemini", Format: "json", Mode: "key"},
		{Name: "qwen", Path: "~/.qwen/settings.json", Detect: "~/.qwen", Dialect: "gemini", Format: "json", Mode: "key"},
		{Name: "antigravity", Path: "~/.gemini/config/mcp_config.json", Detect: "~/.gemini/config", Dialect: "windsurf", Format: "json", Mode: "file"},
		{Name: "copilot", Path: filepath.Join(copilotHome, "mcp-config.json"), Detect: copilotHome, Dialect: "cursor", Format: "json", Mode: "file"},
		{Name: "kimi-code", Path: "~/.kimi-code/mcp.json", Detect: "~/.kimi-code", Dialect: "cursor", Format: "json", Mode: "file"},
		{Name: "grok", Path: "~/.grok/user-settings.json", Detect: "~/.grok", Dialect: "grok", Format: "json", Mode: "key"},
		{Name: "amp", Path: "~/.config/amp/settings.json", Detect: "~/.config/amp", Dialect: "amp", Format: "json", Mode: "key"},
		{Name: "crush", Path: "~/.config/crush/crush.json", Detect: "~/.config/crush", Dialect: "crush", Format: "json", Mode: "key"},
		{Name: "goose", Path: "~/.config/goose/config.yaml", Detect: "~/.config/goose", Dialect: "goose", Format: "yaml", Mode: "key"},
		{Name: "factory", Path: "~/.factory/mcp.json", Detect: "~/.factory", Dialect: "cursor", Format: "json", Mode: "file"},
		{Name: "kilo", Path: "~/.config/kilo/kilo.jsonc", Detect: "~/.config/kilo", Dialect: "opencode", Format: "jsonc", Mode: "key"},
		{Name: "cursor", Path: "~/.cursor/mcp.json", Detect: "~/.cursor", Dialect: "cursor", Format: "json", Mode: "file"},
		{Name: "windsurf", Path: "~/.codeium/windsurf/mcp_config.json", Detect: "~/.codeium/windsurf", Dialect: "windsurf", Format: "json", Mode: "file"},
		{Name: "devin", Path: filepath.Join(devinRoot, "mcp_config.json"), Detect: devinDetect, Dialect: "devin", Format: "json", Mode: "key"},
		zedMCP,
		{Name: "codebuddy", Path: "~/.codebuddy/.mcp.json", Detect: "~/.codebuddy", Dialect: "cursor", Format: "json", Mode: "file"},
		{Name: "qoder", Path: "~/.qoder/settings.json", Detect: "~/.qoder", Dialect: "claude", Format: "json", Mode: "key"},
		{Name: "junie", Path: "~/.junie/mcp/mcp.json", Detect: "~/.junie", Dialect: "cursor", Format: "json", Mode: "file"},
		{Name: "kiro", Path: "~/.kiro/settings/mcp.json", Detect: "~/.kiro", Dialect: "cursor", Format: "json", Mode: "file"},
		{Name: "joycode", Path: "~/.joycode/joycode-mcp.json", Detect: "~/.joycode", Dialect: "cursor", Format: "json", Mode: "file"},
		// Select native MCP or the adapter's shared file from Pi package selection.
		{Name: "pi", Path: filepath.Join(piAgentDir(), "mcp.json"), Detect: piAgentDir(), Dialect: "pi-auto", Format: "json", Mode: "key"},
		// dsh MCP uses plugin instances in the host-level cordis.patch.yml.
		// Preserve bytes outside the managed block; DSH_HOME can override the root.
		{Name: "dsh", Path: dshPatchPath(), Detect: dshHomeDir(), Dialect: "dsh", Format: "yaml", Mode: "patch"},
	}
	mcpTargets = slices.DeleteFunc(mcpTargets, func(target MCPTarget) bool { return skipRuntime(target.Name) })
	for i := range mcpTargets {
		p, err := expandPath(mcpTargets[i].Path)
		if err != nil {
			return Config{}, err
		}
		mcpTargets[i].Path = p
		d, err := expandPath(mcpTargets[i].Detect)
		if err != nil {
			return Config{}, err
		}
		mcpTargets[i].Detect = d
	}
	return Config{
		Source:                 source,
		Targets:                targets,
		SkillSource:            skillSource,
		SkillTargets:           skillTargets,
		AntigravityAgentSource: antigravityAgentSource,
		MCPSource:              mcpSource,
		MCPTargets:             mcpTargets,
		PolicyPath:             policyPath,
		// Overlays live beside the canonical source and apply to global runs only.
		InstructionOverlayDir: filepath.Join(filepath.Dir(source), "instructions"),
		InstructionStateDir:   filepath.Join(filepath.Dir(source), "state", "instructions"),
	}, nil
}

// Do not interpret a relative override against AgentSync's working directory:
// a foreground invocation and its background service need not use the same cwd.
func configuredRuntimeHome(defaultPath, override string) string {
	if strings.TrimSpace(override) == "" {
		return defaultPath
	}
	if !filepath.IsAbs(override) {
		return ""
	}
	return filepath.Clean(override)
}

// Windows Zed has no documented fallback to a Unix-style config directory.
func zedUserTargets(goos, appData string) (Target, MCPTarget) {
	root := filepath.Join("~/.config", "zed")
	if goos == "windows" {
		if !filepath.IsAbs(appData) {
			return Target{Name: "zed"}, MCPTarget{Name: "zed"}
		}
		root = nativeUserConfigPath("Zed", goos, appData)
	}
	return Target{Name: "zed", Path: filepath.Join(root, "AGENTS.md"), Detect: root, Mode: "link"},
		MCPTarget{Name: "zed", Path: filepath.Join(root, "settings.json"), Detect: root, Mode: "key", Dialect: "zed", Format: "json"}
}

func nativeUserConfigPath(name, goos, appData string) string {
	if goos == "windows" && filepath.IsAbs(appData) {
		return filepath.Join(appData, name)
	}
	return filepath.Join("~/.config", name)
}

func repoConfig(root string) Config {
	return Config{
		Source: filepath.Join(root, "AGENTS.md"),
		Targets: []Target{
			{Name: "project", Path: filepath.Join(root, "CLAUDE.md"), Mode: "relative-link"},
		},
	}
}

func expandPath(path string) (string, error) {
	if path == "~" || strings.HasPrefix(path, "~/") || strings.HasPrefix(path, `~\`) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		if path == "~" {
			return home, nil
		}
		return filepath.Join(home, path[2:]), nil
	}
	return filepath.Abs(path)
}

func configRoot() (string, error) {
	if override := os.Getenv("AGENTSYNC_CONFIG_HOME"); override != "" {
		return filepath.Abs(override)
	}
	if runtime.GOOS == "windows" {
		appData := os.Getenv("APPDATA")
		if appData != "" {
			return filepath.Join(appData, "agentsync"), nil
		}
	}
	p, err := expandPath("~/.config/agentsync")
	if err != nil {
		return "", err
	}
	return p, nil
}

func backupDir() (string, error) {
	root, err := configRoot()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "backups"), nil
}

func pathExists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func isRegularFile(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode().IsRegular()
}

func samePath(a, b string) bool {
	aa, errA := filepath.Abs(a)
	bb, errB := filepath.Abs(b)
	if errA == nil {
		a = aa
	}
	if errB == nil {
		b = bb
	}
	return filepath.Clean(a) == filepath.Clean(b)
}
