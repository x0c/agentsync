package agentsync

import (
	"encoding/json"
	"fmt"
	"strings"
)

// A runtime's settings can restrict tool access or supply credentials. Keep
// them local; do not copy connection-bound options across endpoint changes.
func preserveRuntimeEntry(runtime, name string, previous, next map[string]any) error {
	old := serverFromEntry(name, previous, runtime)
	new := serverFromEntry(name, next, runtime)
	moved := old.inferredType() != new.inferredType() || old.URL != new.URL || old.Command != new.Command || old.Cwd != new.Cwd ||
		!equalStringSlice(old.Args, new.Args)
	for key, v := range previous {
		switch key {
		case "id", "type", "transport", "url", "uri", "command", "cmd", "args", "env", "envs", "headers", "cwd":
			continue
		case "enabled", "disabled", "available_tools", "disabled_tools", "enabled_tools", "name", "label", "description", "timeout":
			// Local restrictions and display metadata survive a connection update.
		default:
			if moved {
				return fmt.Errorf("%w: review local %s options for %q before changing its connection", errUnsafeMCPUpdate, runtime, name)
			}
		}
		next[key] = v
	}
	return nil
}

func preserveCrushSettings(existing []byte, payload map[string]any) error {
	root, err := unmarshalJSONObject(existing)
	if err != nil {
		return err
	}
	old, ok := root["mcp"].(map[string]any)
	if _, found := root["mcp"]; found && !ok {
		return fmt.Errorf("%w: repair invalid Crush mcp before syncing", errUnsafeMCPUpdate)
	}
	for name, next := range payload {
		if entry, found := old[name]; found {
			previous, ok := entry.(map[string]any)
			if !ok {
				return fmt.Errorf("%w: repair invalid Crush server %q before syncing", errUnsafeMCPUpdate, name)
			}
			if err := preserveRuntimeEntry("crush", name, previous, next.(map[string]any)); err != nil {
				return err
			}
		}
	}
	return nil
}

func renderGrokSettings(existing []byte, payload []any) ([]byte, error) {
	root, err := unmarshalJSONObject(existing)
	if err != nil {
		return nil, err
	}
	old, ok := root["mcp"].(map[string]any)
	if _, found := root["mcp"]; found && !ok {
		return nil, fmt.Errorf("%w: repair invalid Grok mcp before syncing", errUnsafeMCPUpdate)
	}
	if old == nil {
		old = map[string]any{}
	}
	if raw, found := old["servers"]; found {
		entries, ok := raw.([]any)
		if !ok {
			return nil, fmt.Errorf("%w: repair invalid Grok mcp.servers before syncing", errUnsafeMCPUpdate)
		}
		byName := map[string]map[string]any{}
		for _, entry := range entries {
			server, ok := entry.(map[string]any)
			name := stringField(server, "id")
			if !ok || strings.TrimSpace(name) == "" || byName[name] != nil {
				return nil, fmt.Errorf("%w: repair missing or duplicate Grok MCP server IDs before syncing", errUnsafeMCPUpdate)
			}
			byName[name] = server
		}
		for _, next := range payload {
			server := next.(map[string]any)
			name := stringField(server, "id")
			if err := preserveRuntimeEntry("grok", name, byName[name], server); err != nil {
				return nil, err
			}
		}
	}
	old["servers"] = payload
	return json.MarshalIndent(old, "", "  ")
}

func preserveGooseSettings(root, kept, payload map[string]any) error {
	old, ok := root["extensions"].(map[string]any)
	if _, found := root["extensions"]; found && !ok {
		return fmt.Errorf("%w: repair invalid Goose extensions before syncing", errUnsafeMCPUpdate)
	}
	for name, next := range payload {
		if _, conflict := kept[name]; conflict {
			return fmt.Errorf("%w: Goose extension %q already has a non-MCP definition", errUnsafeMCPUpdate, name)
		}
		previous, _ := old[name].(map[string]any)
		if err := preserveRuntimeEntry("goose", name, previous, next.(map[string]any)); err != nil {
			return err
		}
	}
	return nil
}
