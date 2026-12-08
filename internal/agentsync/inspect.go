package agentsync

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

// InspectOptions configures the read-only `agentsync inspect` command.
type InspectOptions struct {
	Runtime string
	Repo    string
	JSON    bool
}

// InspectReport is a read-only snapshot of the canonical store, runtime status,
// skills, MCP servers, policy, backups, and optional effective runtime context.
type InspectReport struct {
	ConfigRoot       string                   `json:"configRoot"`
	SourcePath       string                   `json:"sourcePath"`
	SourceExists     bool                     `json:"sourceExists"`
	SourceBytes      int                      `json:"sourceBytes"`
	SourceTokens     int                      `json:"sourceTokens"`
	Watch            WatchServiceStatus       `json:"watch"`
	Runtimes         []RuntimeInspect         `json:"runtimes"`
	Skills           []SkillInspect           `json:"skills"`
	MCPServers       []MCPServerInspect       `json:"mcpServers"`
	Policy           SyncPolicy               `json:"policy"`
	Backups          []BackupSessionInspect   `json:"backups"`
	MergeDrafts      []string                 `json:"mergeDrafts"`
	EffectiveContext *EffectiveContextInspect `json:"effectiveContext,omitempty"`
}

// RuntimeInspect aggregates instruction, skill, and MCP sync status for one runtime.
type RuntimeInspect struct {
	Name              string   `json:"name"`
	Installed         bool     `json:"installed"`
	InstructionPath   string   `json:"instructionPath,omitempty"`
	InstructionMode   string   `json:"instructionMode,omitempty"`
	InstructionStatus string   `json:"instructionStatus,omitempty"`
	InstructionDetail string   `json:"instructionDetail,omitempty"`
	HasOverlay        bool     `json:"hasOverlay"`
	OverlayPath       string   `json:"overlayPath,omitempty"`
	OverlayBytes      int      `json:"overlayBytes,omitempty"`
	SkillPath         string   `json:"skillPath,omitempty"`
	SkillStatus       string   `json:"skillStatus,omitempty"`
	SkillDetail       string   `json:"skillDetail,omitempty"`
	MCPPath           string   `json:"mcpPath,omitempty"`
	MCPDialect        string   `json:"mcpDialect,omitempty"`
	MCPFormat         string   `json:"mcpFormat,omitempty"`
	MCPStatus         string   `json:"mcpStatus,omitempty"`
	MCPDetail         string   `json:"mcpDetail,omitempty"`
	Warnings          []string `json:"warnings,omitempty"`
}

// SkillInspect describes one canonical skill folder and its progressive-disclosure cost.
type SkillInspect struct {
	Name              string   `json:"name"`
	DirPath           string   `json:"dirPath"`
	SkillFilePath     string   `json:"skillFilePath"`
	FrontmatterName   string   `json:"frontmatterName,omitempty"`
	Description       string   `json:"description,omitempty"`
	DescriptionBytes  int      `json:"descriptionBytes"`
	DescriptionTokens int      `json:"descriptionTokens"`
	TotalBytes        int      `json:"totalBytes"`
	HasReferences     bool     `json:"hasReferences"`
	HasScripts        bool     `json:"hasScripts"`
	HasAssets         bool     `json:"hasAssets"`
	ManagedOwner      string   `json:"managedOwner,omitempty"`
	DeniedRuntimes    []string `json:"deniedRuntimes,omitempty"`
}

// MCPServerInspect describes one canonical MCP server without exposing secret values.
type MCPServerInspect struct {
	Name           string           `json:"name"`
	Transport      string           `json:"transport"`
	Command        string           `json:"command,omitempty"`
	Args           []string         `json:"args,omitempty"`
	URL            string           `json:"url,omitempty"`
	EnvKeys        []string         `json:"envKeys,omitempty"`
	HeaderKeys     []string         `json:"headerKeys,omitempty"`
	DeniedRuntimes []string         `json:"deniedRuntimes,omitempty"`
	ToolCount      int              `json:"toolCount,omitempty"`
	SchemaTokens   int              `json:"schemaTokens,omitempty"`
	DeferredTokens int              `json:"deferredTokens,omitempty"`
	TokensSource   string           `json:"tokensSource,omitempty"`
	ProbedAt       string           `json:"probedAt,omitempty"`
	ProbeError     string           `json:"probeError,omitempty"`
	Tools          []MCPToolInspect `json:"tools,omitempty"`
}

// BackupSessionInspect summarizes one recoverable non-empty backup snapshot.
type BackupSessionInspect struct {
	Stamp      string   `json:"stamp"`
	Path       string   `json:"path"`
	EntryCount int      `json:"entryCount"`
	Originals  []string `json:"originals,omitempty"`
}

// EffectiveContextInspect represents the assembled context a specific runtime receives.
type EffectiveContextInspect struct {
	Runtime                 string   `json:"runtime"`
	RepoPath                string   `json:"repoPath,omitempty"`
	GlobalBytes             int      `json:"globalBytes"`
	GlobalTokens            int      `json:"globalTokens"`
	OverlayBytes            int      `json:"overlayBytes"`
	OverlayTokens           int      `json:"overlayTokens"`
	RepoBytes               int      `json:"repoBytes"`
	RepoTokens              int      `json:"repoTokens"`
	SkillsDescriptionTokens int      `json:"skillsDescriptionTokens"`
	EstimatedMCPTokens      int      `json:"estimatedMcpTokens"`
	FullMCPSchemaTokens     int      `json:"fullMcpSchemaTokens"`
	MCPLoadMode             string   `json:"mcpLoadMode"`
	MeasuredMCPCount        int      `json:"measuredMcpCount"`
	EffectiveMCPToolCount   int      `json:"effectiveMcpToolCount"`
	TotalEstimatedTokens    int      `json:"totalEstimatedTokens"`
	AntigravityParts        int      `json:"antigravityParts,omitempty"`
	WindsurfChars           int      `json:"windsurfChars,omitempty"`
	Warnings                []string `json:"warnings,omitempty"`
	AssembledInstructions   string   `json:"assembledInstructions"`
	EffectiveSkills         []string `json:"effectiveSkills"`
	FilteredSkills          []string `json:"filteredSkills"`
	EffectiveMCP            []string `json:"effectiveMcp"`
	FilteredMCP             []string `json:"filteredMcp"`
}

// Inspect builds a read-only structured snapshot of the canonical store and runtimes.
func Inspect(opts InspectOptions) (InspectReport, error) {
	root, err := configRoot()
	if err != nil {
		return InspectReport{}, err
	}
	cfg, err := defaultGlobalConfig()
	if err != nil {
		return InspectReport{}, err
	}

	report := InspectReport{
		ConfigRoot:  root,
		SourcePath:  cfg.Source,
		Runtimes:    []RuntimeInspect{},
		Skills:      []SkillInspect{},
		MCPServers:  []MCPServerInspect{},
		Backups:     []BackupSessionInspect{},
		MergeDrafts: []string{},
	}

	var sourceData []byte
	if data, err := os.ReadFile(cfg.Source); err == nil {
		sourceData = data
		report.SourceExists = true
		report.SourceBytes = len(data)
		report.SourceTokens = estimateTokens(string(data))
	}

	if ws, err := GetWatchServiceStatus(); err == nil {
		report.Watch = ws
	} else {
		report.Watch = WatchServiceStatus{Detail: err.Error()}
	}

	policy, err := loadSyncPolicy(cfg.PolicyPath)
	if err != nil {
		return report, err
	}
	report.Policy = policy

	overlays, _, err := loadInstructionOverlays(cfg.InstructionOverlayDir, cfg.Targets)
	if err != nil {
		return report, err
	}

	checkReport, err := syncConfig(cfg, Options{Check: true})
	if err != nil {
		return report, err
	}

	instrByPath := map[string]TargetResult{}
	for _, r := range checkReport.Results {
		if r.Status == "warning" {
			continue
		}
		instrByPath[r.Path] = r
	}
	skillByPath := map[string]TargetResult{}
	for _, r := range checkReport.SkillResults {
		if r.Status == "warning" {
			continue
		}
		skillByPath[r.Path] = r
	}
	mcpByPath := map[string]TargetResult{}
	for _, r := range checkReport.MCPResults {
		if r.Status == "warning" {
			continue
		}
		mcpByPath[r.Path] = r
	}

	runtimeMap := map[string]*RuntimeInspect{}
	runtimeOrder := []string{}
	getOrCreateRuntime := func(name string) *RuntimeInspect {
		if rt, ok := runtimeMap[name]; ok {
			return rt
		}
		rt := &RuntimeInspect{Name: name}
		runtimeMap[name] = rt
		runtimeOrder = append(runtimeOrder, name)
		return rt
	}

	for _, t := range cfg.Targets {
		rt := getOrCreateRuntime(t.Name)
		rt.InstructionPath = t.Path
		rt.InstructionMode = t.Mode
		if t.Detect == "" || pathExists(t.Detect) {
			rt.Installed = true
		}
		if res, ok := instrByPath[t.Path]; ok {
			rt.InstructionStatus = res.Status
			rt.InstructionDetail = res.Detail
		}
		if frag, ok := overlays[strings.ToLower(t.Name)]; ok {
			rt.HasOverlay = true
			rt.OverlayPath = filepath.Join(cfg.InstructionOverlayDir, t.Name+overlayFileSuffix)
			rt.OverlayBytes = len(frag)
		}
	}
	for _, st := range cfg.SkillTargets {
		rt := getOrCreateRuntime(st.Name)
		rt.SkillPath = st.Path
		if st.Detect == "" || pathExists(st.Detect) {
			rt.Installed = true
		}
		if res, ok := skillByPath[st.Path]; ok {
			rt.SkillStatus = res.Status
			rt.SkillDetail = res.Detail
		}
	}
	for _, mt := range cfg.MCPTargets {
		rt := getOrCreateRuntime(mt.Name)
		rt.MCPPath = mt.Path
		rt.MCPDialect = mt.Dialect
		rt.MCPFormat = mt.Format
		if mt.Detect == "" || pathExists(mt.Detect) {
			rt.Installed = true
		}
		if res, ok := mcpByPath[mt.Path]; ok {
			rt.MCPStatus = res.Status
			rt.MCPDetail = res.Detail
		}
	}

	for _, name := range runtimeOrder {
		report.Runtimes = append(report.Runtimes, *runtimeMap[name])
	}

	// Skills inspection
	managedOwners := map[string]string{}
	if manifest, _, err := loadManagedSkillsManifest(); err == nil {
		for _, rec := range manifest.Entries {
			managedOwners[strings.ToLower(rec.Skill)] = rec.Owner
		}
	}

	canonicalSkills, err := discoverSkills(cfg.SkillSource, true)
	if err != nil {
		return report, err
	}
	skillNames := sortedSkillNames(canonicalSkills)
	installedSkillRuntimes := []string{}
	for _, st := range cfg.SkillTargets {
		if st.Detect == "" || pathExists(st.Detect) {
			installedSkillRuntimes = append(installedSkillRuntimes, st.Name)
		}
	}
	for _, name := range skillNames {
		dir := canonicalSkills[name]
		skillFile := filepath.Join(dir, "SKILL.md")
		fmName, desc, totalBytes := inspectSkillFile(skillFile)
		var denied []string
		for _, rtName := range installedSkillRuntimes {
			if !nameAllowed(name, policy.Skills, rtName) {
				denied = append(denied, rtName)
			}
		}
		report.Skills = append(report.Skills, SkillInspect{
			Name:              name,
			DirPath:           dir,
			SkillFilePath:     skillFile,
			FrontmatterName:   fmName,
			Description:       desc,
			DescriptionBytes:  len(desc),
			DescriptionTokens: estimateTokens(name + " " + desc),
			TotalBytes:        totalBytes,
			HasReferences:     pathExists(filepath.Join(dir, "references")),
			HasScripts:        pathExists(filepath.Join(dir, "scripts")),
			HasAssets:         pathExists(filepath.Join(dir, "assets")),
			ManagedOwner:      managedOwners[strings.ToLower(name)],
			DeniedRuntimes:    denied,
		})
	}

	// MCP servers inspection (secrets strictly omitted)
	installedMCPRuntimes := []string{}
	for _, mt := range cfg.MCPTargets {
		if mt.Detect == "" || pathExists(mt.Detect) {
			installedMCPRuntimes = append(installedMCPRuntimes, mt.Name)
		}
	}
	var canonicalServers []mcpServer
	if data, err := os.ReadFile(cfg.MCPSource); err == nil {
		if parsed, parseErr := parseCanonical(data); parseErr == nil {
			canonicalServers = sortedMCPServers(parsed)
		}
	}
	probeCache := loadMCPProbeCache(root)
	for _, srv := range canonicalServers {
		var denied []string
		for _, rtName := range installedMCPRuntimes {
			if !nameAllowed(srv.Name, policy.MCP, rtName) {
				denied = append(denied, rtName)
			}
		}
		rec := MCPServerInspect{
			Name:           srv.Name,
			Transport:      srv.inferredType(),
			Command:        srv.Command,
			Args:           srv.Args,
			URL:            redactURL(srv.URL),
			EnvKeys:        sortedMapKeys(srv.Env),
			HeaderKeys:     sortedMapKeys(srv.Headers),
			DeniedRuntimes: denied,
		}
		applyMCPProbeCache(&rec, srv, probeCache)
		report.MCPServers = append(report.MCPServers, rec)
	}

	report.Backups = listBackupSessions(root)
	report.MergeDrafts = listMergeDrafts(root)

	if strings.TrimSpace(opts.Runtime) != "" {
		eff, err := buildEffectiveContext(opts.Runtime, opts.Repo, sourceData, overlays, report.Skills, canonicalServers, report.MCPServers, policy, cfg.Targets)
		if err != nil {
			return report, err
		}
		report.EffectiveContext = eff
	}

	return report, nil
}

func buildEffectiveContext(
	runtimeName string,
	repoPath string,
	sourceData []byte,
	overlays map[string]string,
	skills []SkillInspect,
	servers []mcpServer,
	mcpInspects []MCPServerInspect,
	policy SyncPolicy,
	targets []Target,
) (*EffectiveContextInspect, error) {
	lower := strings.ToLower(strings.TrimSpace(runtimeName))
	if lower == "antigravity-cli" {
		lower = "antigravity"
	}
	var matchedTarget *Target
	for i := range targets {
		if strings.ToLower(targets[i].Name) == lower {
			matchedTarget = &targets[i]
			break
		}
	}
	if matchedTarget == nil {
		return nil, fmt.Errorf("unknown runtime %q", runtimeName)
	}

	eff := &EffectiveContextInspect{
		Runtime:         matchedTarget.Name,
		GlobalBytes:     len(sourceData),
		GlobalTokens:    estimateTokens(string(sourceData)),
		EffectiveSkills: []string{},
		FilteredSkills:  []string{},
		EffectiveMCP:    []string{},
		FilteredMCP:     []string{},
	}

	assembled := string(sourceData)
	if frag, ok := overlays[lower]; ok && strings.TrimSpace(frag) != "" {
		eff.OverlayBytes = len(frag)
		eff.OverlayTokens = estimateTokens(frag)
		assembled = string(renderInstructionOverlay(sourceData, matchedTarget.Name, frag))
	}

	if strings.TrimSpace(repoPath) != "" {
		expanded, err := expandPath(repoPath)
		if err != nil {
			return nil, err
		}
		eff.RepoPath = expanded
		repoAgents := filepath.Join(expanded, "AGENTS.md")
		if data, err := os.ReadFile(repoAgents); err == nil {
			eff.RepoBytes = len(data)
			eff.RepoTokens = estimateTokens(string(data))
			if strings.TrimSpace(assembled) != "" {
				assembled = strings.TrimRight(assembled, "\n") + "\n\n<!-- project:AGENTS.md -->\n" + string(data)
			} else {
				assembled = string(data)
			}
		} else {
			eff.Warnings = append(eff.Warnings, fmt.Sprintf("no AGENTS.md found in %s", expanded))
		}
	}

	eff.AssembledInstructions = assembled

	// Runtime-specific limits and warnings
	if matchedTarget.Mode == "antigravity" {
		parts := splitAntigravityRules(matchedTarget.Name, []byte(assembled), antigravityMaxChunkBytes)
		eff.AntigravityParts = len(parts)
		if len(assembled) > antigravityMaxChunkBytes {
			eff.Warnings = append(eff.Warnings, fmt.Sprintf("exceeds %d bytes; split into %d managed Antigravity parts", antigravityMaxChunkBytes, len(parts)))
		}
	}
	if lower == "windsurf" {
		chars := utf8.RuneCountInString(assembled)
		eff.WindsurfChars = chars
		if chars > windsurfRulesLimit {
			eff.Warnings = append(eff.Warnings, fmt.Sprintf("exceeds Windsurf %d-character global_rules.md limit (%d chars)", windsurfRulesLimit, chars))
		}
	}

	// Effective skills and description token budget
	for _, sk := range skills {
		if nameAllowed(sk.Name, policy.Skills, matchedTarget.Name) {
			eff.EffectiveSkills = append(eff.EffectiveSkills, sk.Name)
			eff.SkillsDescriptionTokens += sk.DescriptionTokens
		} else {
			eff.FilteredSkills = append(eff.FilteredSkills, sk.Name)
		}
	}
	if lower == "codex" && len(eff.FilteredSkills) > 0 {
		eff.Warnings = append(eff.Warnings, "Codex also reads ~/.agents/skills; directory filtering alone does not hide skills exposed via the shared root")
	}

	// Effective MCP servers: account for each runtime's default loading strategy
	// (deferred tool search / lazy index vs. eager upfront full schema injection).
	mcpByName := make(map[string]MCPServerInspect, len(mcpInspects))
	for _, m := range mcpInspects {
		mcpByName[strings.ToLower(m.Name)] = m
	}
	loadMode := runtimeMCPLoadMode(matchedTarget.Name)
	keptMCP, droppedMCP := filterServersForPolicy(servers, policy.MCP, matchedTarget.Name)
	startupMCPTotal := 0
	fullMCPTotal := 0
	measuredCount := 0
	totalTools := 0
	for _, srv := range keptMCP {
		eff.EffectiveMCP = append(eff.EffectiveMCP, srv.Name)
		if rec, ok := mcpByName[strings.ToLower(srv.Name)]; ok && rec.TokensSource == "measured" {
			measuredCount++
			totalTools += rec.ToolCount
			fullMCPTotal += rec.SchemaTokens
			if loadMode == "deferred" {
				startupMCPTotal += rec.DeferredTokens
			} else {
				startupMCPTotal += rec.SchemaTokens
			}
		} else {
			fullMCPTotal += 350
			if loadMode == "deferred" {
				startupMCPTotal += 40
			} else {
				startupMCPTotal += 350
			}
		}
	}
	eff.FilteredMCP = append(eff.FilteredMCP, droppedMCP...)
	eff.MCPLoadMode = loadMode
	eff.EstimatedMCPTokens = startupMCPTotal
	eff.FullMCPSchemaTokens = fullMCPTotal
	eff.MeasuredMCPCount = measuredCount
	eff.EffectiveMCPToolCount = totalTools
	if lower == "windsurf" && totalTools > 100 {
		eff.Warnings = append(eff.Warnings, fmt.Sprintf("Windsurf caps active MCP tools at 100 (%d tools across enabled servers); extra tools are truncated", totalTools))
	}

	eff.TotalEstimatedTokens = eff.GlobalTokens + eff.OverlayTokens + eff.RepoTokens + eff.SkillsDescriptionTokens + eff.EstimatedMCPTokens
	return eff, nil
}

type skillFrontmatter struct {
	Name        string `yaml:"name"`
	Description string `yaml:"description"`
}

func inspectSkillFile(path string) (fmName, desc string, totalBytes int) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", "", 0
	}
	totalBytes = len(data)
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	if !strings.HasPrefix(text, "---\n") {
		return "", "", totalBytes
	}
	rest := text[4:]
	endIdx := strings.Index(rest, "\n---")
	if endIdx < 0 {
		return "", "", totalBytes
	}
	var fm skillFrontmatter
	if err := yaml.Unmarshal([]byte(rest[:endIdx]), &fm); err != nil {
		return "", "", totalBytes
	}
	return strings.TrimSpace(fm.Name), strings.TrimSpace(fm.Description), totalBytes
}

// estimateTokens provides a lightweight local token estimate without external
// tokenizer tables: CJK runes count ~0.7 tokens each, ASCII/other ~0.25 tokens.
func estimateTokens(s string) int {
	if s == "" {
		return 0
	}
	var cjk, other int
	for _, r := range s {
		if unicode.Is(unicode.Han, r) || unicode.Is(unicode.Hiragana, r) || unicode.Is(unicode.Katakana, r) || unicode.Is(unicode.Hangul, r) {
			cjk++
		} else {
			other++
		}
	}
	tokens := (cjk*7+9)/10 + (other+3)/4
	if tokens == 0 {
		return 1
	}
	return tokens
}

func redactURL(raw string) string {
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	if u.User != nil {
		u.User = url.User("REDACTED")
	}
	if u.RawQuery != "" {
		u.RawQuery = "REDACTED"
	}
	return u.String()
}

func sortedMapKeys(m map[string]string) []string {
	if len(m) == 0 {
		return nil
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func listBackupSessions(root string) []BackupSessionInspect {
	bDir := filepath.Join(root, "backups")
	entries, err := os.ReadDir(bDir)
	if err != nil {
		return []BackupSessionInspect{}
	}
	var sessions []BackupSessionInspect
	for _, entry := range entries {
		if !entry.IsDir() || !stampDirPattern.MatchString(entry.Name()) {
			continue
		}
		stampPath := filepath.Join(bDir, entry.Name())
		manifestData, err := os.ReadFile(filepath.Join(stampPath, backupManifestName))
		if err != nil {
			continue
		}
		var m backupManifest
		if err := json.Unmarshal(manifestData, &m); err != nil || len(m.Entries) == 0 {
			continue
		}
		originals := make([]string, 0, len(m.Entries))
		for _, e := range m.Entries {
			originals = append(originals, e.Original)
		}
		sessions = append(sessions, BackupSessionInspect{
			Stamp:      entry.Name(),
			Path:       stampPath,
			EntryCount: len(m.Entries),
			Originals:  originals,
		})
	}
	sort.Slice(sessions, func(i, j int) bool {
		return sessions[i].Stamp > sessions[j].Stamp
	})
	return sessions
}

func listMergeDrafts(root string) []string {
	dDir := filepath.Join(root, "merge-drafts")
	entries, err := os.ReadDir(dDir)
	if err != nil {
		return []string{}
	}
	drafts := []string{}
	for _, entry := range entries {
		if entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		drafts = append(drafts, filepath.Join(dDir, entry.Name()))
	}
	sort.Strings(drafts)
	return drafts
}
