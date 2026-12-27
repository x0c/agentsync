package agentsync

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
)

// Devin Local 3.6 migrated MCP declarations from config.json into a dedicated
// file. Respect an existing old layout until the runtime performs migration.
func resolveDevinTarget(target MCPTarget) MCPTarget {
	if pathExists(target.Path) || filepath.Base(target.Path) != "mcp_config.json" {
		return target
	}
	oldPath := filepath.Join(filepath.Dir(target.Path), "config.json")
	data, _, err := readExistingMCP(oldPath)
	if err != nil || len(data) == 0 {
		return target
	}
	obj, err := unmarshalJSONObject(data)
	if _, exists := obj["mcpServers"]; err == nil && exists {
		target.Path = oldPath
	}
	return target
}

func renderDevin(servers []mcpServer) map[string]any {
	out := make(map[string]any, len(servers))
	for _, srv := range sortedMCPServers(servers) {
		entry := canonicalEntry(srv)
		delete(entry, "type")
		delete(entry, "cwd")
		// Devin does not document a working-directory option. Do not launch
		// an explicitly directory-scoped command from an unrelated directory.
		if !srv.isRemote() && srv.Cwd != "" {
			entry["disabled"] = true
		}
		if srv.isRemote() {
			entry["transport"] = srv.inferredType()
		}
		out[srv.Name] = entry
	}
	return out
}

func extractDevin(root map[string]any) []mcpServer {
	raw, _ := root["mcpServers"].(map[string]any)
	active := make(map[string]any, len(raw))
	for name, v := range raw {
		entry, ok := v.(map[string]any)
		if !ok || entry["disabled"] == true {
			continue
		}
		active[name] = entry
	}
	return serversFromMap(active, "devin")
}

func preserveDevinOptions(existing []byte, next map[string]any) (map[string]any, error) {
	obj, err := decodeDevinConfig(existing)
	if err != nil {
		return nil, err
	}
	value, exists := obj["mcpServers"]
	if !exists {
		return next, nil
	}
	old, ok := value.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("devin mcpServers must be an object")
	}
	byName := make(map[string]string, len(next))
	for name := range next {
		byName[strings.ToLower(name)] = name
	}
	seen := make(map[string]bool, len(old))
	for oldName, v := range old {
		entry, ok := v.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("devin MCP entry %q must be an object", oldName)
		}
		key := strings.ToLower(oldName)
		if seen[key] {
			return nil, fmt.Errorf("devin has duplicate case-insensitive MCP name %q", oldName)
		}
		seen[key] = true
		name, managed := byName[key]
		if !managed {
			if entry["disabled"] == true {
				next[oldName] = entry
			}
			continue
		}
		current := next[name].(map[string]any)
		if entry["disabled"] == true {
			delete(next, name)
			next[oldName] = entry
			continue
		}
		for k, value := range entry {
			switch k {
			case "command", "args", "env", "url", "transport", "headers", "disabled":
				// Canonical fields are regenerated when the server changes.
				continue
			}
			// Local credentials must not silently follow a server to another URL.
			if strings.HasPrefix(k, "oauth") && stringField(entry, "url") != stringField(current, "url") {
				return nil, fmt.Errorf("devin MCP entry %q has local OAuth options and a changed URL; update it in Devin first", oldName)
			}
			current[k] = value
		}
		if name != oldName {
			delete(next, name)
			next[oldName] = current
		}
	}
	return next, nil
}

// UseNumber avoids silently rounding unknown runtime metadata on a merge.
func decodeDevinConfig(data []byte) (map[string]any, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, nil
	}
	if !json.Valid(data) {
		return nil, fmt.Errorf("invalid Devin MCP JSON")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var config map[string]any
	if err := dec.Decode(&config); err != nil {
		return nil, err
	}
	if config == nil {
		return nil, fmt.Errorf("expected Devin MCP config to be an object")
	}
	return config, nil
}

func sameDevinConfig(a, b []byte) bool {
	left, err := decodeDevinConfig(a)
	if err != nil {
		return false
	}
	right, err := decodeDevinConfig(b)
	return err == nil && reflect.DeepEqual(left, right)
}
