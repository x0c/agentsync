package agentsync

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
)

// OpenCode accepts legacy mcp.<name> and v2 mcp.servers.<name> in the
// same document. Keep target-only settings out of the portable server set.
type openCodeLayout struct {
	entries  map[string]any
	nested   map[string]bool
	settings map[string]any
	v2       bool
}

func parseOpenCodeMCP(doc map[string]any) (openCodeLayout, error) {
	l := openCodeLayout{entries: map[string]any{}, nested: map[string]bool{}, settings: map[string]any{}}
	value, exists := doc["mcp"]
	if !exists {
		l.v2 = true
		return l, nil
	}
	raw, ok := value.(map[string]any)
	if !ok {
		return l, fmt.Errorf("OpenCode mcp must be an object")
	}
	if v, ok := raw["servers"]; ok {
		servers, ok := v.(map[string]any)
		if !ok {
			return l, fmt.Errorf("OpenCode mcp.servers must be an object")
		}
		l.v2 = true
		for name, entry := range servers {
			l.entries[name] = entry
			l.nested[name] = true
		}
	}
	for name, v := range raw {
		switch name {
		case "servers":
			continue
		case "timeout":
			settings, ok := v.(map[string]any)
			if !ok || settings["type"] != nil || settings["command"] != nil || settings["url"] != nil {
				return l, fmt.Errorf("ambiguous OpenCode mcp.timeout")
			}
			l.settings[name] = v
			l.v2 = true
			continue
		}
		if _, exists := l.entries[name]; exists {
			return l, fmt.Errorf("ambiguous OpenCode MCP server %q in legacy and nested settings", name)
		}
		entry, ok := v.(map[string]any)
		if ok && len(entry) == 1 {
			if _, stub := entry["enabled"].(bool); stub {
				// A legacy override without a connection is not a portable server.
				l.settings[name] = entry
				continue
			}
		}
		l.entries[name] = v
	}
	seen := map[string]bool{}
	for name, v := range l.entries {
		lower := strings.ToLower(name)
		if seen[lower] {
			return l, fmt.Errorf("ambiguous OpenCode MCP server case for %q", name)
		}
		seen[lower] = true
		entry, ok := v.(map[string]any)
		if !ok {
			return l, fmt.Errorf("OpenCode MCP server %q must be an object", name)
		}
		if err := validateOpenCodeEntry(name, entry, l.nested[name]); err != nil {
			return l, err
		}
	}
	return l, nil
}

func validateOpenCodeEntry(name string, entry map[string]any, nested bool) error {
	for _, key := range []string{"enabled", "disabled"} {
		if v, present := entry[key]; present {
			if _, ok := v.(bool); !ok || (key == "enabled") == nested {
				return fmt.Errorf("invalid OpenCode MCP %s for %q", key, name)
			}
		}
	}
	if v, exists := entry["command"]; exists {
		args, ok := v.([]any)
		if !ok || len(args) == 0 {
			return fmt.Errorf("OpenCode MCP command for %q must be a nonempty array", name)
		}
		for _, arg := range args {
			if _, ok := arg.(string); !ok {
				return fmt.Errorf("invalid OpenCode MCP command for %q", name)
			}
		}
	}
	for _, key := range []string{"environment", "headers"} {
		if v, present := entry[key]; present {
			if err := validateMCPStringMap(key, v); err != nil {
				return fmt.Errorf("OpenCode MCP %q: %w", name, err)
			}
		}
	}
	if err := validateMCPConnection(serverFromEntry(name, entry, "opencode")); err != nil {
		return fmt.Errorf("OpenCode MCP %q: %w", name, err)
	}
	return nil
}

func (l openCodeLayout) render(payload map[string]any) (map[string]any, error) {
	out := l.settings
	nested := map[string]any{}
	if l.v2 {
		out["servers"] = nested
	}
	for name, v := range payload {
		next := v.(map[string]any)
		old, exists := l.entries[name].(map[string]any)
		useV2 := l.nested[name] || (!exists && l.v2) || name == "servers" || name == "timeout"
		if !exists {
			for prior := range l.entries {
				if strings.EqualFold(name, prior) {
					return nil, fmt.Errorf("ambiguous OpenCode MCP rename %q to %q", prior, name)
				}
			}
		}
		if name != "servers" && name != "timeout" && out[name] != nil {
			return nil, fmt.Errorf("conflicting OpenCode MCP override %q", name)
		}
		if useV2 {
			delete(next, "enabled")
			out["servers"] = nested
			nested[name] = next
		} else {
			out[name] = next
		}
		for key, value := range old {
			switch key {
			case "type", "command", "environment", "cwd", "url", "headers":
				continue
			case "oauth", "identity":
				if old["url"] != next["url"] && value != false {
					return nil, fmt.Errorf("review OpenCode MCP %q authentication before changing its endpoint", name)
				}
				if next["type"] != "remote" {
					continue
				}
			}
			next[key] = value
		}
	}
	return out, nil
}

// If only JSONC owns the MCP section, update it in place. Any read or
// parse failure falls back to the guarded JSON path for error reporting.
func openCodeOnlyJSONC(primary, secondary string) bool {
	for _, path := range []string{primary, secondary} {
		data, _, err := readExistingMCP(path)
		if err != nil {
			return false
		}
		_, obj, err := openCodeDocument(data)
		if err != nil {
			return false
		}
		if _, exists := obj["mcp"]; exists {
			return path == secondary
		}
	}
	return false
}

// A second config may override disabled flags or authentication. Never clear
// the overlay, or import a partial union and then silently overwrite it.
func checkOpenCodeOverlay(path string) error {
	if filepath.Base(path) != "opencode.json" {
		return nil
	}
	data, _, err := readExistingMCP(filepath.Join(filepath.Dir(path), "opencode.jsonc"))
	if err != nil {
		return err
	}
	_, obj, err := openCodeDocument(data)
	if err != nil {
		return err
	}
	if v, present := obj["mcp"]; present {
		if raw, ok := v.(map[string]any); !ok || len(raw) > 0 {
			return fmt.Errorf("OpenCode MCP overlay in opencode.jsonc: consolidate MCP settings into one file before syncing")
		}
	}
	return nil
}

// Mask comments and trailing commas without moving byte offsets. Preserve the
// user's original text outside mcp, even in a commented opencode.json file.
func openCodeDocument(data []byte) ([]byte, map[string]any, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, map[string]any{}, nil
	}
	clean := bytes.Clone(data)
	prev := -1
	for i := 0; i < len(clean); i++ {
		switch clean[i] {
		case ' ', '\t', '\r', '\n':
			continue
		case '"':
			_, end, err := parseJSONString(clean, i)
			if err != nil {
				return nil, nil, err
			}
			i = end - 1
		case '/':
			if i+1 >= len(clean) {
				break
			}
			end := i + 2
			switch clean[i+1] {
			case '/':
				for end < len(clean) && clean[end] != '\n' {
					end++
				}
			case '*':
				n := bytes.Index(clean[end:], []byte("*/"))
				if n < 0 {
					return nil, nil, fmt.Errorf("unterminated OpenCode JSON comment")
				}
				end += n + 2
			default:
				return nil, nil, fmt.Errorf("invalid OpenCode JSON comment")
			}
			for ; i < end; i++ {
				clean[i] = ' '
			}
			i--
			continue
		case '}', ']':
			if prev >= 0 && clean[prev] == ',' {
				clean[prev] = ' '
			}
		}
		prev = i
	}
	var obj map[string]any
	if !json.Valid(clean) {
		return nil, nil, fmt.Errorf("invalid OpenCode JSON")
	}
	dec := json.NewDecoder(bytes.NewReader(clean))
	dec.UseNumber()
	if err := dec.Decode(&obj); err != nil {
		return nil, nil, err
	}
	if obj == nil {
		return nil, nil, fmt.Errorf("OpenCode config must be an object")
	}
	if err := checkOpenCodeKeys(json.NewDecoder(bytes.NewReader(clean))); err != nil {
		return nil, nil, err
	}
	return clean, obj, nil
}

// Valid JSON can still contain duplicate keys. Last-value-wins decoding would
// make disabled states ambiguous, while a span edit replaces the first key.
func checkOpenCodeKeys(dec *json.Decoder) error {
	token, err := dec.Token()
	if err != nil {
		return err
	}
	if token != json.Delim('{') && token != json.Delim('[') {
		return nil
	}
	seen := map[string]bool{}
	for dec.More() {
		if token == json.Delim('{') {
			k, err := dec.Token()
			if err != nil {
				return err
			}
			key := k.(string)
			if seen[key] {
				return fmt.Errorf("duplicate key in OpenCode configuration")
			}
			seen[key] = true
		}
		if err := checkOpenCodeKeys(dec); err != nil {
			return err
		}
	}
	_, err = dec.Token()
	return err
}

func applyOpenCodeJSON(existing []byte, payload map[string]any) ([]byte, error) {
	clean, obj, err := openCodeDocument(existing)
	if err != nil {
		return nil, err
	}
	layout, err := parseOpenCodeMCP(obj)
	if err != nil {
		return nil, err
	}
	next, err := layout.render(payload)
	if err != nil {
		return nil, err
	}
	if len(clean) == 0 {
		raw, err := json.MarshalIndent(map[string]any{"$schema": "https://opencode.ai/config.json", "mcp": next}, "", "  ")
		if err != nil {
			return nil, err
		}
		return appendNewline(raw), nil
	}
	raw, err := json.MarshalIndent(next, "  ", "  ")
	if err != nil {
		return nil, err
	}
	span, err := findTopLevelJSONKey(clean, "mcp")
	if err != nil {
		return nil, err
	}
	if span.start < 0 {
		span.start = bytes.IndexByte(clean, '{') + 1
		span.end = span.start
		raw = append([]byte("\n  \"mcp\": "), raw...)
		if len(obj) > 0 {
			raw = append(raw, ',')
		}
		raw = append(raw, '\n')
	}
	out := append(bytes.Clone(existing[:span.start]), raw...)
	return append(out, existing[span.end:]...), nil
}
