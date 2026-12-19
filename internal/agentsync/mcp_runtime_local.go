package agentsync

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
)

var errUnsafeMCPUpdate = errors.New("MCP update blocked")

// Keep policy and authentication options on the runtime that owns them.
// The canonical source still owns membership and connection data.
func renderRuntimeFile(runtime string, existing []byte, servers map[string]any) ([]byte, error) {
	root := map[string]json.RawMessage{}
	var previous map[string]map[string]json.RawMessage
	if len(bytes.TrimSpace(existing)) != 0 {
		if err := json.Unmarshal(existing, &root); err != nil || root == nil {
			return nil, fmt.Errorf("%w: repair invalid %s JSON before syncing", errUnsafeMCPUpdate, runtime)
		}
		if raw, ok := root["mcpServers"]; ok {
			if err := json.Unmarshal(raw, &previous); err != nil || previous == nil {
				return nil, fmt.Errorf("%w: repair invalid %s mcpServers before syncing", errUnsafeMCPUpdate, runtime)
			}
		}
	}
	for name, server := range servers {
		entry := server.(map[string]any)
		if runtime == "kimi-code" {
			// Kimi infers HTTP from url unless transport is explicitly SSE.
			entry["transport"] = entry["type"]
			delete(entry, "type")
		}
		old, found := previous[name]
		if !found {
			continue
		}
		if old == nil {
			return nil, fmt.Errorf("%w: repair invalid %s server %q before syncing", errUnsafeMCPUpdate, runtime, name)
		}
		var oldURL string
		if raw, ok := old["url"]; ok {
			if err := json.Unmarshal(raw, &oldURL); err != nil {
				return nil, fmt.Errorf("%w: invalid %s URL for server %q", errUnsafeMCPUpdate, runtime, name)
			}
		}
		newURL, _ := entry["url"].(string)
		for key, value := range old {
			switch key {
			case "command", "args", "env", "cwd", "url", "headers", "type", "transport":
				continue
			case "enabled", "disabled", "tools", "enabledTools", "disabledTools", "deferred", "timeout":
				// Local restrictions remain in effect even when a server moves.
			default:
				// Unknown runtime-specific fields can carry credentials.
				if oldURL != newURL {
					return nil, fmt.Errorf("%w: review local %s options for %q before changing its endpoint", errUnsafeMCPUpdate, runtime, name)
				}
			}
			entry[key] = value
		}
	}
	raw, err := json.Marshal(servers)
	if err != nil {
		return nil, err
	}
	root["mcpServers"] = raw
	out, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(out, '\n'), nil
}

// Old AgentSync releases emitted type:sse, which Kimi interprets as HTTP.
// Compare native transport as well as the generic, normalized server fields.
func needsKimiTransportRepair(existing []byte, servers []mcpServer) bool {
	var doc struct {
		Servers map[string]map[string]any `json:"mcpServers"`
	}
	if json.Unmarshal(existing, &doc) != nil {
		return false
	}
	for _, srv := range servers {
		if srv.inferredType() == "sse" && doc.Servers[srv.Name]["transport"] != "sse" {
			return true
		}
	}
	return false
}
