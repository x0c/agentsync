package agentsync

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const antigravityAgentsStateVersion = 1

type antigravityAgentsState struct {
	Version     int               `json:"version"`
	Destination string            `json:"destination"`
	Links       map[string]string `json:"links"`
}

// antigravityAgentSource resolves the custom agent directory as an absolute path.
func antigravityAgentSource(cfg Config) string {
	source := cfg.AntigravityAgentSource
	if source == "" && cfg.Source != "" {
		source = filepath.Join(filepath.Dir(cfg.Source), "antigravity", "agents")
	}
	if source == "" {
		return ""
	}
	if abs, err := filepath.Abs(source); err == nil {
		return abs
	}
	return filepath.Clean(source)
}

func validAntigravityAgentComponent(name string) bool {
	return name != "" && !strings.HasPrefix(name, ".") && !strings.ContainsAny(name, `/\`) && !strings.Contains(name, ".sync-conflict")
}

func validAntigravityAgentKey(key string) bool {
	if key == "" || !filepath.IsLocal(filepath.FromSlash(key)) {
		return false
	}
	if name, ok := strings.CutSuffix(key, "/agent.md"); ok {
		return validAntigravityAgentComponent(name)
	}
	base, ok := strings.CutSuffix(key, ".md")
	return ok && validAntigravityAgentComponent(base)
}

// Malformed or mismatched ledger state is preserved without authorizing deletion.
func loadAntigravityAgentsState(path, destination string) (map[string]string, bool, error) {
	links := map[string]string{}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return links, true, nil
	}
	if err != nil {
		return links, false, err
	}
	var state antigravityAgentsState
	if json.Unmarshal(data, &state) != nil || state.Version != antigravityAgentsStateVersion || !samePath(state.Destination, destination) {
		return links, false, nil
	}
	if state.Links != nil {
		links = state.Links
	}
	return links, true, nil
}

func saveAntigravityAgentsState(path, destination string, links map[string]string) error {
	if len(links) == 0 {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	state := antigravityAgentsState{Version: antigravityAgentsStateVersion, Destination: destination, Links: links}
	data, err := json.Marshal(state)
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return writeFileAtomic(path, data, 0o600)
}

// prepareAntigravityDirs validates destination components and optionally
// creates missing ones without traversing symlinks.
func prepareAntigravityDirs(anchor string, create bool, parts ...string) error {
	paths := []string{anchor}
	for _, part := range parts {
		paths = append(paths, filepath.Join(paths[len(paths)-1], part))
	}
	for i, path := range paths {
		info, err := os.Lstat(path)
		if os.IsNotExist(err) {
			if !create {
				return nil
			}
			mkdir := os.Mkdir
			if i == 0 {
				mkdir = os.MkdirAll
			}
			if err := mkdir(path, 0o755); err != nil {
				return err
			}
			continue
		}
		if err != nil {
			return err
		}
		if isManagedLink(info) {
			return fmt.Errorf("destination directory is a symlink: %s", path)
		}
		if !info.IsDir() {
			return fmt.Errorf("destination directory component is not a directory: %s", path)
		}
	}
	return nil
}

func discoverAntigravityAgentDefs(root string) ([]string, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var keys []string
	for _, entry := range entries {
		name := entry.Name()
		if !validAntigravityAgentComponent(name) {
			continue
		}
		path := filepath.Join(root, name)
		info, err := os.Lstat(path)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, err
		}
		if info.Mode().IsRegular() {
			if base, ok := strings.CutSuffix(name, ".md"); ok && validAntigravityAgentComponent(base) {
				keys = append(keys, name)
			}
			continue
		}
		if !info.IsDir() || isManagedLink(info) {
			continue
		}
		agent, err := os.Lstat(filepath.Join(path, "agent.md"))
		if err == nil && agent.Mode().IsRegular() {
			keys = append(keys, name+"/agent.md")
		} else if err != nil && !os.IsNotExist(err) {
			return nil, err
		}
	}
	sort.Strings(keys)
	return keys, nil
}

func syncAntigravityAgents(cfg Config, opts Options) ([]TargetResult, error) {
	sourceRoot := antigravityAgentSource(cfg)
	if sourceRoot == "" {
		return nil, nil
	}
	var defs []string
	var results []TargetResult
	seen := map[string]bool{}
	for _, target := range cfg.Targets {
		if (target.Mode != "antigravity" && target.Name != "antigravity") ||
			(target.Detect != "" && !pathExists(target.Detect) && !pathExists(filepath.Join(filepath.Dir(target.Path), "antigravity-cli"))) {
			continue
		}
		destRoot := filepath.Join(filepath.Dir(target.Path), "config", "agents")
		if seen[destRoot] {
			continue
		}
		seen[destRoot] = true
		if defs == nil {
			found, err := discoverAntigravityAgentDefs(sourceRoot)
			if err != nil {
				return nil, err
			}
			if found == nil {
				found = []string{}
			}
			defs = found
		}
		destinationResults, err := syncAntigravityDestination(target, sourceRoot, destRoot, defs, opts)
		if err != nil {
			return results, err
		}
		results = append(results, destinationResults...)
	}
	return results, nil
}

func syncAntigravityDestination(target Target, sourceRoot, destRoot string, defs []string, opts Options) ([]TargetResult, error) {
	var results []TargetResult
	sum := sha256.Sum256([]byte(destRoot))
	statePath := filepath.Join(filepath.Dir(filepath.Dir(sourceRoot)), "state", "antigravity-agents", hex.EncodeToString(sum[:])+".json")
	oldLinks, ledgerOK, err := loadAntigravityAgentsState(statePath, destRoot)
	if err != nil {
		return results, err
	}
	if len(defs) == 0 && len(oldLinks) == 0 {
		return results, nil
	}
	anchor := filepath.Dir(target.Path)
	rootParts := []string{"config", "agents"}
	if err := prepareAntigravityDirs(anchor, false, rootParts...); err != nil {
		for _, key := range defs {
			results = append(results, TargetResult{Path: filepath.Join(destRoot, filepath.FromSlash(key)), Status: "blocked", Detail: err.Error()})
		}
		if len(defs) == 0 && len(oldLinks) > 0 {
			results = append(results, TargetResult{Path: destRoot, Status: "blocked", Detail: err.Error()})
		}
		return results, nil
	}
	newLinks := map[string]string{}
	current := map[string]struct{}{}
	for _, key := range defs {
		current[key] = struct{}{}
		destPath := filepath.Join(destRoot, filepath.FromSlash(key))
		parts := rootParts
		if name, ok := strings.CutSuffix(key, "/agent.md"); ok {
			parts = append(append([]string{}, rootParts...), name)
			if err := prepareAntigravityDirs(anchor, false, parts...); err != nil {
				results = append(results, TargetResult{Path: destPath, Status: "blocked", Detail: err.Error()})
				continue
			}
		}
		expectedSource := filepath.Join(sourceRoot, filepath.FromSlash(key))
		info, err := os.Lstat(destPath)
		switch {
		case os.IsNotExist(err):
			if opts.Check {
				results = append(results, TargetResult{Path: destPath, Status: "missing", Detail: "would link"})
				continue
			}
			if err := prepareAntigravityDirs(anchor, true, parts...); err != nil {
				results = append(results, TargetResult{Path: destPath, Status: "blocked", Detail: err.Error()})
				continue
			}
			if err := symlinkCreateFunc(expectedSource, destPath); err != nil {
				return results, err
			}
			results = append(results, TargetResult{Path: destPath, Status: "linked", Detail: "symlink"})
			newLinks[key] = expectedSource
		case err != nil:
			return results, err
		case info.Mode()&os.ModeSymlink != 0 && linkPointsTo(destPath, expectedSource):
			results = append(results, TargetResult{Path: destPath, Status: "ok", Detail: "symlink"})
			if oldLinks[key] == expectedSource {
				newLinks[key] = expectedSource
			}
		default:
			detail := "destination exists and is not the expected symlink; preserved"
			if info.Mode()&os.ModeSymlink != 0 {
				detail = "destination symlink points elsewhere; preserved"
			} else if info.IsDir() {
				detail = "destination is a directory; preserved"
			}
			results = append(results, TargetResult{Path: destPath, Status: "blocked", Detail: detail})
		}
	}
	var stale []string
	for key := range oldLinks {
		if _, ok := current[key]; !ok {
			stale = append(stale, key)
		}
	}
	sort.Strings(stale)
	if len(stale) > 0 {
		if err := pruneAntigravityStaleLinks(&results, anchor, destRoot, sourceRoot, oldLinks, stale, opts); err != nil {
			return results, err
		}
	}
	if !opts.Check && ledgerOK && !maps.Equal(oldLinks, newLinks) {
		if err := saveAntigravityAgentsState(statePath, destRoot, newLinks); err != nil {
			return results, err
		}
	}
	return results, nil
}

func pruneAntigravityStaleLinks(results *[]TargetResult, anchor, destRoot, sourceRoot string, oldLinks map[string]string, staleKeys []string, opts Options) error {
	for _, key := range staleKeys {
		if !validAntigravityAgentKey(key) {
			continue
		}
		destPath := filepath.Join(destRoot, filepath.FromSlash(key))
		expectedSource := filepath.Join(sourceRoot, filepath.FromSlash(key))
		if oldLinks[key] != expectedSource {
			*results = append(*results, TargetResult{Path: destPath, Status: "drift", Detail: "ownership evidence does not match the expected source; preserved"})
			continue
		}
		parts := []string{"config", "agents"}
		if name, ok := strings.CutSuffix(key, "/agent.md"); ok {
			parts = append(parts, name)
		}
		if err := prepareAntigravityDirs(anchor, false, parts...); err != nil {
			*results = append(*results, TargetResult{Path: destPath, Status: "drift", Detail: "recorded symlink is missing or not safely inspectable; ownership dropped"})
			continue
		}
		info, err := os.Lstat(destPath)
		if err != nil {
			if os.IsNotExist(err) {
				*results = append(*results, TargetResult{Path: destPath, Status: "drift", Detail: "recorded symlink is missing; ownership dropped"})
				continue
			}
			return err
		}
		if info.Mode()&os.ModeSymlink == 0 || !linkPointsTo(destPath, expectedSource) {
			*results = append(*results, TargetResult{Path: destPath, Status: "drift", Detail: "recorded symlink no longer matches the expected source; preserved"})
			continue
		}
		if opts.Check {
			*results = append(*results, TargetResult{Path: destPath, Status: "stale", Detail: "would remove stale symlink"})
			continue
		}
		if err := os.Remove(destPath); err != nil {
			return err
		}
		*results = append(*results, TargetResult{Path: destPath, Status: "removed", Detail: "stale symlink removed"})
	}
	return nil
}
