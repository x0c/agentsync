package agentsync

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
)

// MCPListOptions filters canonical MCP servers returned by ListMCPServers.
type MCPListOptions struct {
	Runtime   string
	Transport string
	Query     string
}

// MCPListReport is the structured result returned by ListMCPServers.
type MCPListReport struct {
	ConfigRoot string             `json:"configRoot"`
	MCPSource  string             `json:"mcpSource"`
	Total      int                `json:"total"`
	Servers    []MCPServerInspect `json:"servers"`
}

// MCPGetOptions configures GetMCPServer redaction behavior.
type MCPGetOptions struct {
	RevealSecrets bool
}

// MCPServerDetail is the inspection payload for a single canonical MCP server.
type MCPServerDetail struct {
	MCPServerInspect
	Cwd     string            `json:"cwd,omitempty"`
	Env     map[string]string `json:"env,omitempty"`
	Headers map[string]string `json:"headers,omitempty"`
	Redacted bool             `json:"redacted"`
}

// MCPUpsertOptions configures creating or updating a canonical MCP server.
type MCPUpsertOptions struct {
	Name      string
	Transport string
	Command   string
	Args      []string
	Cwd       string
	URL       string
	Env       map[string]string
	Headers   map[string]string
	FromJSON  []byte
	Check     bool
	Sync      bool
}

// MCPWriteReport is the structured result returned by UpsertMCPServer.
type MCPWriteReport struct {
	OK          bool             `json:"ok"`
	Action      string           `json:"action"` // "create" or "update"
	Name        string           `json:"name"`
	MCPSource   string           `json:"mcpSource"`
	Check       bool             `json:"check"`
	BackupStamp string           `json:"backupStamp,omitempty"`
	Server      MCPServerInspect `json:"server"`
	Synced      bool             `json:"synced"`
}

// MCPDeleteOptions configures deleting a canonical MCP server.
type MCPDeleteOptions struct {
	Check bool
	Sync  bool
}

// MCPDeleteReport is the structured result returned by DeleteMCPServer.
type MCPDeleteReport struct {
	OK            bool   `json:"ok"`
	Action        string `json:"action"`
	Name          string `json:"name"`
	MCPSource     string `json:"mcpSource"`
	Check         bool   `json:"check"`
	BackupStamp   string `json:"backupStamp,omitempty"`
	PolicyUpdated bool   `json:"policyUpdated"`
	Synced        bool   `json:"synced"`
}

// ValidateMCPServerName validates a canonical MCP server key.
func ValidateMCPServerName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return "", fmt.Errorf("MCP server name is required")
	}
	if strings.ContainsAny(name, `/\`) {
		return "", fmt.Errorf("invalid MCP server name %q: must not contain path separators", raw)
	}
	for _, r := range name {
		if r <= 0x1f || r == 0x7f {
			return "", fmt.Errorf("invalid MCP server name %q: must not contain control characters", raw)
		}
	}
	return name, nil
}

func loadCanonicalMCPServers(mcpSource string) ([]mcpServer, bool, error) {
	data, err := os.ReadFile(mcpSource)
	if err != nil {
		if os.IsNotExist(err) {
			return []mcpServer{}, false, nil
		}
		return nil, false, err
	}
	servers, err := parseCanonical(data)
	if err != nil {
		return nil, true, err
	}
	return sortedMCPServers(servers), true, nil
}

func mcpServerToInspect(srv mcpServer, policy SyncPolicy, installedMCPRuntimes []string) MCPServerInspect {
	var denied []string
	for _, rtName := range installedMCPRuntimes {
		if !nameAllowed(srv.Name, policy.MCP, rtName) {
			denied = append(denied, rtName)
		}
	}
	return MCPServerInspect{
		Name:           srv.Name,
		Transport:      srv.inferredType(),
		Command:        srv.Command,
		Args:           append([]string(nil), srv.Args...),
		URL:            redactURL(srv.URL),
		EnvKeys:        sortedMapKeys(srv.Env),
		HeaderKeys:     sortedMapKeys(srv.Headers),
		DeniedRuntimes: denied,
	}
}

func installedMCPRuntimeNames(cfg Config) []string {
	var out []string
	for _, mt := range cfg.MCPTargets {
		if mt.Detect == "" || pathExists(mt.Detect) {
			out = append(out, mt.Name)
		}
	}
	return out
}

// ListMCPServers reads canonical MCP servers from ~/.config/agentsync/mcp.json with optional filters.
func ListMCPServers(opts MCPListOptions) (MCPListReport, error) {
	root, err := configRoot()
	if err != nil {
		return MCPListReport{}, err
	}
	cfg, err := defaultGlobalConfig()
	if err != nil {
		return MCPListReport{}, err
	}
	policy, err := loadSyncPolicy(cfg.PolicyPath)
	if err != nil {
		return MCPListReport{}, err
	}
	servers, _, err := loadCanonicalMCPServers(cfg.MCPSource)
	if err != nil {
		return MCPListReport{}, err
	}

	installed := installedMCPRuntimeNames(cfg)
	rtFilter := strings.TrimSpace(opts.Runtime)
	transportFilter := strings.ToLower(strings.TrimSpace(opts.Transport))
	qFilter := strings.ToLower(strings.TrimSpace(opts.Query))

	filtered := make([]MCPServerInspect, 0, len(servers))
	for _, srv := range servers {
		if rtFilter != "" && !nameAllowed(srv.Name, policy.MCP, rtFilter) {
			continue
		}
		if transportFilter != "" && strings.ToLower(srv.inferredType()) != transportFilter {
			continue
		}
		insp := mcpServerToInspect(srv, policy, installed)
		if qFilter != "" {
			if !strings.Contains(strings.ToLower(insp.Name), qFilter) &&
				!strings.Contains(strings.ToLower(insp.Command), qFilter) &&
				!strings.Contains(strings.ToLower(insp.URL), qFilter) {
				continue
			}
		}
		filtered = append(filtered, insp)
	}

	return MCPListReport{
		ConfigRoot: root,
		MCPSource:  cfg.MCPSource,
		Total:      len(filtered),
		Servers:    filtered,
	}, nil
}

// GetMCPServer returns details for one canonical MCP server, redacting secret values by default.
func GetMCPServer(rawName string, opts MCPGetOptions) (MCPServerDetail, error) {
	name, err := ValidateMCPServerName(rawName)
	if err != nil {
		return MCPServerDetail{}, err
	}
	cfg, err := defaultGlobalConfig()
	if err != nil {
		return MCPServerDetail{}, err
	}
	policy, err := loadSyncPolicy(cfg.PolicyPath)
	if err != nil {
		return MCPServerDetail{}, err
	}
	servers, _, err := loadCanonicalMCPServers(cfg.MCPSource)
	if err != nil {
		return MCPServerDetail{}, err
	}
	var matched *mcpServer
	for i := range servers {
		if servers[i].Name == name {
			matched = &servers[i]
			break
		}
	}
	if matched == nil {
		return MCPServerDetail{}, fmt.Errorf("MCP server %q %w in %s", name, ErrNotFound, cfg.MCPSource)
	}

	installed := installedMCPRuntimeNames(cfg)
	insp := mcpServerToInspect(*matched, policy, installed)
	detail := MCPServerDetail{
		MCPServerInspect: insp,
		Cwd:              matched.Cwd,
		Redacted:         !opts.RevealSecrets,
	}
	if opts.RevealSecrets {
		detail.URL = matched.URL
		if len(matched.Env) > 0 {
			detail.Env = make(map[string]string, len(matched.Env))
			for k, v := range matched.Env {
				detail.Env[k] = v
			}
		}
		if len(matched.Headers) > 0 {
			detail.Headers = make(map[string]string, len(matched.Headers))
			for k, v := range matched.Headers {
				detail.Headers[k] = v
			}
		}
	} else {
		if len(matched.Env) > 0 {
			detail.Env = make(map[string]string, len(matched.Env))
			for k := range matched.Env {
				detail.Env[k] = "***"
			}
		}
		if len(matched.Headers) > 0 {
			detail.Headers = make(map[string]string, len(matched.Headers))
			for k := range matched.Headers {
				detail.Headers[k] = "***"
			}
		}
	}
	return detail, nil
}

// UpsertMCPServer creates or updates a canonical MCP server in ~/.config/agentsync/mcp.json.
func UpsertMCPServer(opts MCPUpsertOptions) (MCPWriteReport, error) {
	name, err := ValidateMCPServerName(opts.Name)
	if err != nil {
		return MCPWriteReport{}, err
	}

	var srv mcpServer
	if len(opts.FromJSON) > 0 {
		var entry map[string]any
		if err := json.Unmarshal(opts.FromJSON, &entry); err != nil {
			return MCPWriteReport{}, fmt.Errorf("parse server JSON: %w", err)
		}
		if entry == nil {
			return MCPWriteReport{}, fmt.Errorf("server JSON must be an object")
		}
		if err := validateCanonicalFields(entry); err != nil {
			return MCPWriteReport{}, fmt.Errorf("invalid server JSON: %w", err)
		}
		srv = serverFromEntry(name, entry, "cursor")
	} else {
		srv = mcpServer{
			Name:    name,
			Type:    strings.TrimSpace(opts.Transport),
			Command: strings.TrimSpace(opts.Command),
			Args:    append([]string(nil), opts.Args...),
			Cwd:     strings.TrimSpace(opts.Cwd),
			URL:     strings.TrimSpace(opts.URL),
		}
		if len(opts.Env) > 0 {
			srv.Env = make(map[string]string, len(opts.Env))
			for k, v := range opts.Env {
				srv.Env[k] = v
			}
		}
		if len(opts.Headers) > 0 {
			srv.Headers = make(map[string]string, len(opts.Headers))
			for k, v := range opts.Headers {
				srv.Headers[k] = v
			}
		}
		if srv.Type == "" {
			srv.Type = srv.inferredType()
		}
	}

	if err := validateMCPConnection(srv); err != nil {
		return MCPWriteReport{}, err
	}

	cfg, err := defaultGlobalConfig()
	if err != nil {
		return MCPWriteReport{}, err
	}
	policy, err := loadSyncPolicy(cfg.PolicyPath)
	if err != nil {
		return MCPWriteReport{}, err
	}
	servers, fileExists, err := loadCanonicalMCPServers(cfg.MCPSource)
	if err != nil {
		return MCPWriteReport{}, err
	}

	action := "create"
	replaced := false
	next := make([]mcpServer, 0, len(servers)+1)
	for _, existing := range servers {
		if existing.Name == name {
			next = append(next, srv)
			action = "update"
			replaced = true
		} else {
			next = append(next, existing)
		}
	}
	if !replaced {
		next = append(next, srv)
	}
	sort.Slice(next, func(i, j int) bool { return next[i].Name < next[j].Name })

	installed := installedMCPRuntimeNames(cfg)
	report := MCPWriteReport{
		OK:        true,
		Action:    action,
		Name:      name,
		MCPSource: cfg.MCPSource,
		Check:     opts.Check,
		Server:    mcpServerToInspect(srv, policy, installed),
	}
	if opts.Check {
		return report, nil
	}

	data, err := marshalCanonical(next)
	if err != nil {
		return MCPWriteReport{}, fmt.Errorf("encode mcp.json: %w", err)
	}
	data = append(data, '\n')

	if fileExists {
		stamp, err := beginBackupSession()
		if err != nil {
			return MCPWriteReport{}, err
		}
		_, bErr := backupFile(cfg.MCPSource)
		endErr := endBackupSession()
		if bErr != nil {
			return MCPWriteReport{}, fmt.Errorf("backup mcp.json: %w", errors.Join(bErr, endErr))
		}
		if endErr != nil {
			return MCPWriteReport{}, endErr
		}
		report.BackupStamp = stamp
	}

	if err := ensureParent(cfg.MCPSource); err != nil {
		return MCPWriteReport{}, err
	}
	if err := writeFileAtomic(cfg.MCPSource, data, 0o600); err != nil {
		return MCPWriteReport{}, fmt.Errorf("write %s: %w", cfg.MCPSource, err)
	}

	if opts.Sync {
		if _, err := RunSyncReport(Options{NoWatch: true}); err != nil {
			return report, fmt.Errorf("MCP server saved, but sync failed: %w", err)
		}
		report.Synced = true
	}
	return report, nil
}

// DeleteMCPServer backs up mcp.json and deletes a canonical MCP server, pruning stale policy entries.
func DeleteMCPServer(rawName string, opts MCPDeleteOptions) (MCPDeleteReport, error) {
	name, err := ValidateMCPServerName(rawName)
	if err != nil {
		return MCPDeleteReport{}, err
	}
	cfg, err := defaultGlobalConfig()
	if err != nil {
		return MCPDeleteReport{}, err
	}
	servers, fileExists, err := loadCanonicalMCPServers(cfg.MCPSource)
	if err != nil {
		return MCPDeleteReport{}, err
	}
	if !fileExists {
		return MCPDeleteReport{}, fmt.Errorf("MCP server %q %w in %s", name, ErrNotFound, cfg.MCPSource)
	}

	found := false
	remaining := make([]mcpServer, 0, len(servers))
	for _, srv := range servers {
		if srv.Name == name {
			found = true
			continue
		}
		remaining = append(remaining, srv)
	}
	if !found {
		return MCPDeleteReport{}, fmt.Errorf("MCP server %q %w in %s", name, ErrNotFound, cfg.MCPSource)
	}

	policy, err := loadSyncPolicy(cfg.PolicyPath)
	if err != nil {
		return MCPDeleteReport{}, err
	}
	policyCopy := cloneSyncPolicy(policy)
	policyWillChange := removeNameFromResourcePolicy(&policyCopy.MCP, name)

	report := MCPDeleteReport{
		OK:            true,
		Action:        "delete",
		Name:          name,
		MCPSource:     cfg.MCPSource,
		Check:         opts.Check,
		PolicyUpdated: policyWillChange,
	}
	if opts.Check {
		return report, nil
	}

	data, err := marshalCanonical(remaining)
	if err != nil {
		return MCPDeleteReport{}, fmt.Errorf("encode mcp.json: %w", err)
	}
	data = append(data, '\n')

	stamp, err := beginBackupSession()
	if err != nil {
		return MCPDeleteReport{}, err
	}
	var backupErr error
	if _, bErr := backupFile(cfg.MCPSource); bErr != nil {
		backupErr = bErr
	}
	if backupErr == nil && policyWillChange && pathExists(cfg.PolicyPath) {
		if _, bErr := backupFile(cfg.PolicyPath); bErr != nil {
			backupErr = bErr
		}
	}
	endErr := endBackupSession()
	if backupErr != nil {
		return MCPDeleteReport{}, fmt.Errorf("backup before deleting MCP server %q: %w", name, errors.Join(backupErr, endErr))
	}
	if endErr != nil {
		return MCPDeleteReport{}, endErr
	}
	report.BackupStamp = stamp

	if err := writeFileAtomic(cfg.MCPSource, data, 0o600); err != nil {
		return MCPDeleteReport{}, fmt.Errorf("write %s: %w", cfg.MCPSource, err)
	}

	if policyWillChange {
		if err := SaveSyncPolicy(policyCopy); err != nil {
			return MCPDeleteReport{}, fmt.Errorf("prune sync-policy.json for MCP server %q: %w", name, err)
		}
	}

	if opts.Sync {
		if _, err := RunSyncReport(Options{NoWatch: true}); err != nil {
			return report, fmt.Errorf("MCP server deleted (backup %s), but sync failed: %w", stamp, err)
		}
		report.Synced = true
	}
	return report, nil
}
