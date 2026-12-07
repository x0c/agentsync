package agentsync

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
)

// MCPIndexTokensPerServer is the startup index token heuristic per enabled MCP server
// (representing tool definition schemas exposed at startup, not runtime payloads).
const MCPIndexTokensPerServer = 350

// ConfigRoot returns the canonical AgentSync configuration directory.
func ConfigRoot() (string, error) {
	return configRoot()
}

// RunSyncReport executes a global sync or dry-run check and returns the structured
// RunReport directly without writing CLI text to stdout.
func RunSyncReport(opts Options) (report RunReport, runErr error) {
	cfg, err := defaultGlobalConfig()
	if err != nil {
		return RunReport{}, err
	}
	if !opts.Check {
		if _, err := beginBackupSession(); err != nil {
			return RunReport{}, err
		}
		defer func() {
			runErr = errors.Join(runErr, endBackupSession())
		}()
	}
	return syncConfig(cfg, opts)
}

// SaveSyncPolicy validates and atomically writes ~/.config/agentsync/sync-policy.json.
func SaveSyncPolicy(policy SyncPolicy) error {
	if policy.Version == 0 {
		policy.Version = 1
	}
	if err := normalizeResourcePolicy("mcp", &policy.MCP); err != nil {
		return err
	}
	if err := normalizeResourcePolicy("skills", &policy.Skills); err != nil {
		return err
	}
	root, err := configRoot()
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(policy, "", "  ")
	if err != nil {
		return fmt.Errorf("encode sync policy: %w", err)
	}
	data = append(data, '\n')
	policyPath := filepath.Join(root, "sync-policy.json")
	if err := ensureParent(policyPath); err != nil {
		return err
	}
	return writeFileAtomic(policyPath, data, 0o644)
}
