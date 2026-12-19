package agentsync

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	mcpNoticeBegin = "<!-- agentsync:begin -->"
	mcpNoticeEnd   = "<!-- agentsync:end -->"
	legacyMCPBegin = "<!-- agentsync:begin mcp -->"
	legacyMCPEnd   = "<!-- agentsync:end mcp -->"
)

func syncMCP(cfg Config, opts Options) ([]TargetResult, []string, error) {
	if cfg.MCPSource == "" || len(cfg.MCPTargets) == 0 {
		return nil, nil, nil
	}

	var results []TargetResult
	var backups []string

	policy, err := loadSyncPolicy(cfg.PolicyPath)
	if err != nil {
		return results, backups, err
	}
	cfg, err = resolvePiMCPConfig(cfg, policy.PiMCP)
	if err != nil {
		return results, backups, err
	}
	results = append(results, policyWarningResults(cfg.PolicyPath, policy, cfg.MCPTargets, nil)...)

	servers, sourceResult, err := ensureMCPSource(cfg, opts)
	if err != nil {
		return results, backups, err
	}
	if sourceResult != nil {
		results = append(results, *sourceResult)
	}
	if shouldRefuseEmptyMCP(cfg, opts, servers) {
		return results, backups, fmt.Errorf("refusing to apply empty mcp.json while watching: installed tools still have MCP servers")
	}
	if opts.Check && !pathExists(cfg.MCPSource) {
		for _, target := range cfg.MCPTargets {
			result, _, err := syncMCPTarget(target, nil, opts, nil)
			if err != nil {
				return results, backups, err
			}
			results = append(results, result)
		}
		return results, backups, nil
	}

	ignoreResults, err := ensureSecretIgnores(filepath.Dir(cfg.MCPSource), opts)
	if err != nil {
		return results, backups, err
	}
	results = append(results, ignoreResults...)

	for _, target := range cfg.MCPTargets {
		filtered, dropped := filterServersForPolicy(servers, policy.MCP, target.Name)
		result, backup, err := syncMCPTarget(target, filtered, opts, dropped)
		if err != nil {
			return results, backups, err
		}
		results = append(results, result)
		if backup != "" {
			backups = append(backups, backup)
		}
	}
	return results, backups, nil
}

func ensureMCPSource(cfg Config, opts Options) ([]mcpServer, *TargetResult, error) {
	if pathExists(cfg.MCPSource) {
		data, err := os.ReadFile(cfg.MCPSource)
		if err != nil {
			return nil, nil, err
		}
		servers, err := parseCanonical(data)
		if err != nil {
			return nil, nil, err
		}
		return servers, nil, nil
	}

	imported, err := importMCPUnion(cfg.MCPTargets)
	if err != nil {
		return nil, nil, err
	}
	data, err := marshalCanonical(imported)
	if err != nil {
		return nil, nil, err
	}
	if _, err := parseCanonical(data); err != nil {
		return nil, nil, fmt.Errorf("validate imported mcp source: %w", err)
	}
	result := TargetResult{Path: cfg.MCPSource, Status: "created", Detail: "canonical mcp source"}
	if opts.Check {
		result.Status = "missing"
		if len(imported) > 0 {
			result.Detail = "would create canonical mcp source from existing target files"
		} else {
			result.Detail = "would create canonical mcp source"
		}
		return imported, &result, nil
	}
	if err := writeFileAtomic(cfg.MCPSource, appendNewline(data), 0o600); err != nil {
		return nil, nil, err
	}
	if len(imported) > 0 {
		result.Detail = "canonical mcp source created from existing target files"
	}
	return imported, &result, nil
}

func importMCPUnion(targets []MCPTarget) ([]mcpServer, error) {
	seen := map[string]mcpServer{}
	seenLower := map[string]string{}
	names := make([]string, 0)
	for _, target := range targets {
		target = resolveMCPTarget(target)
		if target.Detect != "" && !pathExists(target.Detect) {
			continue
		}
		servers, err := loadTargetServers(target)
		if err != nil {
			return nil, fmt.Errorf("import mcp config %s: %w", target.Path, err)
		}
		for _, srv := range servers {
			if err := validateMCPConnection(srv); err != nil {
				return nil, fmt.Errorf("import mcp config %s server %q: %w", target.Path, srv.Name, err)
			}
			if _, ok := seen[srv.Name]; ok {
				continue
			}
			lower := strings.ToLower(srv.Name)
			if _, ok := seenLower[lower]; ok {
				continue
			}
			seen[srv.Name] = srv
			seenLower[lower] = srv.Name
			names = append(names, srv.Name)
		}
	}
	out := make([]mcpServer, 0, len(names))
	for _, name := range names {
		out = append(out, seen[name])
	}
	return out, nil
}

func syncMCPTarget(target MCPTarget, servers []mcpServer, opts Options, dropped []string) (TargetResult, string, error) {
	target = resolveMCPTarget(target)
	if target.Dialect == "dsh" {
		return syncDshMCPTarget(target, servers, opts, dropped)
	}
	result := TargetResult{Path: target.Path}
	if target.Detect != "" && !pathExists(target.Detect) {
		result.Status = "skipped"
		result.Detail = "runtime not installed"
		return result, "", nil
	}
	if servers == nil && opts.Check {
		if pathExists(target.Path) {
			result.Status = "replaceable"
			result.Detail = formatFilteredDetail("would sync mcp config after creating canonical source", dropped)
			return result, "", nil
		}
		result.Status = "missing"
		result.Detail = formatFilteredDetail("would create mcp config", dropped)
		return result, "", nil
	}

	existing, existingMode, err := readExistingMCP(target.Path)
	if err != nil {
		return result, "", err
	}
	next, err := applyMCPToFile(target, existing, servers)
	if err != nil {
		if isCrushRejected(err) || errors.Is(err, errUnsafeMCPUpdate) {
			result.Status = "blocked"
			result.Detail = err.Error()
			return result, "", nil
		}
		if target.Mode == "key" && len(existing) > 0 {
			return result, "", fmt.Errorf("apply mcp to %s: %w", target.Path, err)
		}
		return result, "", fmt.Errorf("apply mcp to %s: %w", target.Path, err)
	}

	existingServers, extractErr := extractTargetServers(target, existing)
	if extractErr != nil && target.Mode == "key" && len(existing) > 0 {
		return result, "", fmt.Errorf("parse existing mcp config %s: %w", target.Path, extractErr)
	}
	nextServers, err := extractTargetServers(target, next)
	if err != nil {
		return result, "", fmt.Errorf("parse rendered mcp config %s: %w", target.Path, err)
	}

	if target.Name == "opencode" {
		if err := checkOpenCodeOverlay(target.Path); err != nil {
			return result, "", err
		}
	}
	matched := extractErr == nil && sameMCPServers(existingServers, nextServers)
	if target.Dialect == "devin" {
		matched = sameDevinConfig(existing, next)
	}
	if matched && target.Name == "kimi-code" && needsKimiTransportRepair(existing, nextServers) {
		matched = false
	}
	if matched && pathExists(target.Path) {
		result.Status = "ok"
		result.Detail = formatFilteredDetail("mcp config", dropped)
		return result, "", nil
	}

	if opts.Check {
		if pathExists(target.Path) {
			result.Status = "replaceable"
			result.Detail = formatFilteredDetail("would update mcp config", dropped)
			return result, "", nil
		}
		result.Status = "missing"
		result.Detail = formatFilteredDetail("would create mcp config", dropped)
		return result, "", nil
	}

	var backup string
	if pathExists(target.Path) {
		backup, err = backupFile(target.Path)
		if err != nil {
			return result, "", err
		}
		result.Status = "replaced"
		result.Detail = formatFilteredDetail("mcp config", dropped)
	} else {
		result.Status = "created"
		result.Detail = formatFilteredDetail("mcp config", dropped)
	}
	perm := os.FileMode(0o644)
	if target.Dialect == "pi" || target.Dialect == "devin" || target.Name == "antigravity" {
		perm = 0o600
	}
	if existingMode != 0 {
		perm = existingMode
	}
	if err := writeFileAtomic(target.Path, next, perm); err != nil {
		return result, backup, err
	}
	return result, backup, nil
}

func isCrushRejected(err error) bool {
	return err != nil && strings.Contains(err.Error(), "crush rejected")
}

func readExistingMCP(path string) ([]byte, os.FileMode, error) {
	info, err := os.Lstat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, 0, nil
		}
		return nil, 0, err
	}
	if info.IsDir() {
		return nil, 0, fmt.Errorf("mcp target is a directory: %s", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, 0, err
	}
	return data, info.Mode().Perm(), nil
}

func loadTargetServers(target MCPTarget) ([]mcpServer, error) {
	if target.Name == "opencode" {
		target = resolveOpenCodeTarget(target)
		if err := checkOpenCodeOverlay(target.Path); err != nil {
			return nil, err
		}
	}
	if target.Dialect == "dsh" {
		data, _, err := readExistingMCP(target.Path)
		if err != nil {
			return nil, err
		}
		if len(data) == 0 {
			return []mcpServer{}, nil
		}
		// Read only the managed block; custom tags in manual entries do not affect import.
		return extractDshServers(data)
	}
	data, _, err := readExistingMCP(target.Path)
	if err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return []mcpServer{}, nil
	}
	return extractTargetServers(target, data)
}

func resolveMCPTarget(target MCPTarget) MCPTarget {
	switch target.Name {
	case "claude":
		if dir := os.Getenv("CLAUDE_CONFIG_DIR"); dir != "" {
			target.Path = filepath.Join(dir, ".claude.json")
			target.Detect = dir
		}
	case "kimi-code":
		if dir := os.Getenv("KIMI_CODE_HOME"); dir != "" {
			target.Path = filepath.Join(dir, "mcp.json")
			target.Detect = dir
		}
	case "qoder":
		if dir := os.Getenv("QODER_CONFIG_DIR"); dir != "" {
			target.Path = filepath.Join(dir, "settings.json")
			target.Detect = dir
		}
	case "opencode":
		target = resolveOpenCodeTarget(target)
	case "kilo":
		target = resolveKiloTarget(target)
	case "codebuddy":
		target = resolveCodeBuddyTarget(target)
	case "devin":
		target = resolveDevinTarget(target)
	case "dsh":
		home := dshHomeDir()
		target.Path = filepath.Join(home, "cordis.patch.yml")
		target.Detect = home
	}
	return target
}

func resolveOpenCodeTarget(target MCPTarget) MCPTarget {
	dir := target.Detect
	if dir == "" {
		dir = filepath.Dir(target.Path)
	}
	jsonPath := filepath.Join(dir, "opencode.json")
	jsoncPath := filepath.Join(dir, "opencode.jsonc")
	switch {
	case pathExists(jsonPath) && pathExists(jsoncPath) && openCodeOnlyJSONC(jsonPath, jsoncPath):
		target.Path = jsoncPath
		target.Format = "jsonc"
	case pathExists(jsonPath):
		target.Path = jsonPath
		target.Format = "json"
	case pathExists(jsoncPath):
		target.Path = jsoncPath
		target.Format = "jsonc"
	default:
		target.Path = jsonPath
		target.Format = "json"
	}
	return target
}

func resolveKiloTarget(target MCPTarget) MCPTarget {
	dir := target.Detect
	if dir == "" {
		dir = filepath.Dir(target.Path)
	}
	jsoncPath := filepath.Join(dir, "kilo.jsonc")
	jsonPath := filepath.Join(dir, "kilo.json")
	switch {
	case pathExists(jsoncPath):
		target.Path = jsoncPath
		target.Format = "jsonc"
	case pathExists(jsonPath):
		target.Path = jsonPath
		target.Format = "json"
	default:
		target.Path = jsoncPath
		target.Format = "jsonc"
	}
	return target
}

func resolveCodeBuddyTarget(target MCPTarget) MCPTarget {
	home := target.Detect
	if home == "" {
		home = filepath.Dir(target.Path)
	}
	dot := filepath.Join(home, ".mcp.json")
	plain := filepath.Join(home, "mcp.json")
	legacy := filepath.Join(filepath.Dir(home), ".codebuddy.json")
	switch {
	case pathExists(dot):
		target.Path = dot
		target.Mode = "file"
	case pathExists(plain):
		target.Path = plain
		target.Mode = "file"
	case pathExists(legacy):
		target.Path = legacy
		target.Mode = "key"
	default:
		target.Path = dot
		target.Mode = "file"
	}
	return target
}

func appendNewline(data []byte) []byte {
	if len(data) == 0 || data[len(data)-1] != '\n' {
		return append(data, '\n')
	}
	return data
}

// mcpNoticeText contains only rules that change Agent behavior. Generic
// agentsync markers delimit this managed context without an MCP-specific tag.
func mcpNoticeText() string {
	return mcpNoticeBegin + "\n" +
		"Edit MCP servers only in `~/.config/agentsync/mcp.json`; per-tool exclusions go in `sync-policy.json` beside it. " +
		"`agentsync` writes outward to installed tools and never imports servers added through their UI.\n" +
		mcpNoticeEnd
}

func syncMCPNotice(source string, opts Options) (*TargetResult, error) {
	if source == "" || !pathExists(source) {
		return nil, nil
	}
	data, err := os.ReadFile(source)
	if err != nil {
		return nil, err
	}
	next, changed := upsertMCPNotice(string(data))
	if !changed {
		return nil, nil
	}
	result := TargetResult{Path: source, Status: "replaced", Detail: "injected agentsync notice"}
	if opts.Check {
		result.Status = "replaceable"
		result.Detail = "would inject agentsync notice"
		return &result, nil
	}
	info, err := os.Lstat(source)
	if err != nil {
		return nil, err
	}
	if err := writeFileAtomic(source, []byte(next), info.Mode().Perm()); err != nil {
		return nil, err
	}
	return &result, nil
}

func upsertMCPNotice(body string) (string, bool) {
	notice := mcpNoticeText()
	for _, markers := range [][2]string{{mcpNoticeBegin, mcpNoticeEnd}, {legacyMCPBegin, legacyMCPEnd}} {
		begin := strings.Index(body, markers[0])
		end := strings.Index(body, markers[1])
		if begin >= 0 && end > begin {
			end += len(markers[1])
			current := body[begin:end]
			if current == notice {
				return body, false
			}
			return body[:begin] + notice + body[end:], true
		}
	}
	trimmed := strings.TrimRight(body, "\n")
	if trimmed == "" {
		return notice + "\n", true
	}
	return trimmed + "\n\n" + notice + "\n", true
}

var secretIgnoreLines = []string{"mcp.json", "backups/", "merge-drafts/"}

func shouldRefuseEmptyMCP(cfg Config, opts Options, servers []mcpServer) bool {
	if !opts.Watch || len(servers) > 0 {
		return false
	}
	return mcpTargetsHaveServers(cfg.MCPTargets)
}

func mcpTargetsHaveServers(targets []MCPTarget) bool {
	for _, target := range targets {
		target = resolveMCPTarget(target)
		if target.Detect != "" && !pathExists(target.Detect) {
			continue
		}
		servers, err := loadTargetServers(target)
		if err != nil {
			continue
		}
		if len(servers) > 0 {
			return true
		}
	}
	return false
}

func ensureSecretIgnores(root string, opts Options) ([]TargetResult, error) {
	if root == "" {
		return nil, nil
	}
	var results []TargetResult
	if pathExists(filepath.Join(root, ".git")) {
		result, err := ensureIgnoreFile(filepath.Join(root, ".gitignore"), secretIgnoreLines, opts)
		if err != nil {
			return results, err
		}
		if result != nil {
			results = append(results, *result)
		}
	}
	if pathExists(filepath.Join(root, ".stfolder")) {
		result, err := ensureIgnoreFile(filepath.Join(root, ".stignore"), secretIgnoreLines, opts)
		if err != nil {
			return results, err
		}
		if result != nil {
			results = append(results, *result)
		}
	}
	return results, nil
}

func ensureIgnoreFile(path string, lines []string, opts Options) (*TargetResult, error) {
	existing := ""
	if data, err := os.ReadFile(path); err == nil {
		existing = string(data)
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	missing := missingIgnoreLines(existing, lines)
	if len(missing) == 0 {
		return nil, nil
	}
	result := TargetResult{Path: path, Status: "created", Detail: "ignore " + strings.Join(missing, ", ")}
	if opts.Check {
		result.Status = "missing"
		result.Detail = "would ignore " + strings.Join(missing, ", ")
		return &result, nil
	}
	next := existing
	if next != "" && !strings.HasSuffix(next, "\n") {
		next += "\n"
	}
	for _, line := range missing {
		next += line + "\n"
	}
	perm := os.FileMode(0o644)
	if info, err := os.Lstat(path); err == nil {
		perm = info.Mode().Perm()
	}
	if err := writeFileAtomic(path, []byte(next), perm); err != nil {
		return nil, err
	}
	return &result, nil
}

func missingIgnoreLines(content string, lines []string) []string {
	var missing []string
	for _, line := range lines {
		if !ignoreHasEntry(content, line) {
			missing = append(missing, line)
		}
	}
	return missing
}

func gitignoreHasMCP(content string) bool {
	return ignoreHasEntry(content, "mcp.json")
}

func ignoreHasEntry(content, name string) bool {
	wanted := ignoreAliases(name)
	for _, line := range strings.Split(content, "\n") {
		trim := strings.TrimSpace(line)
		if trim == "" || strings.HasPrefix(trim, "#") {
			continue
		}
		for _, alias := range wanted {
			if trim == alias {
				return true
			}
		}
	}
	return false
}

func ignoreAliases(name string) []string {
	switch name {
	case "mcp.json":
		return []string{"mcp.json", "/mcp.json", "./mcp.json"}
	case "backups/":
		return []string{"backups/", "/backups/", "./backups/"}
	case "merge-drafts/":
		return []string{"merge-drafts/", "/merge-drafts/", "./merge-drafts/"}
	default:
		return []string{name}
	}
}
