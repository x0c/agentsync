package agentsync

import (
	"strings"
	"testing"
)

func TestMCPRuntimeNativeRestrictions(t *testing.T) {
	for _, tc := range []struct {
		runtime, format, original, want, keep string
	}{
		{"grok", "json", `{"theme":"dark","mcp":{"future":true,"servers":[{"id":"keep","label":"Display","enabled":false,"transport":"stdio","command":"old","args":[]}]}}`, `"enabled":false`, `"future":true`},
		{"crush", "json", `{"theme":"dark","mcp":{"keep":{"command":"old","disabled":true,"enabled_tools":["read"],"disabled_tools":["delete"]}}}`, `"disabled":true`, `"enabled_tools":["read"]`},
		{"goose", "yaml", "theme: dark\nextensions:\n  keep:\n    type: stdio\n    cmd: old\n    enabled: false\n    available_tools: [read]\n  developer:\n    type: builtin\n    enabled: false\n", "enabled: false", "available_tools:"},
	} {
		t.Run(tc.runtime, func(t *testing.T) {
			source := `{"mcpServers":{"keep":{"command":"new"}}}`
			cfg := hardeningMCPConfig(t, tc.runtime, tc.format, "key", tc.original, source)
			server, err := parseCanonical([]byte(source))
			if err != nil {
				t.Fatal(err)
			}
			target := cfg.MCPTargets[0]
			for i, status := range []string{"replaceable", "replaced", "ok"} {
				got, _, err := syncMCPTarget(target, server, Options{Check: i != 1}, nil)
				if err != nil || got.Status != status {
					t.Fatalf("%+v, %v", got, err)
				}
			}
			data := string(readMCPFixture(t, target.Path))
			for _, token := range []string{tc.want, tc.keep, "dark", "new"} {
				if !strings.Contains(data, token) {
					t.Fatalf("lost %q in %s", token, data)
				}
			}
			if tc.runtime == "grok" && !strings.Contains(data, `"label":"Display"`) {
				t.Fatal(data)
			}
			if tc.runtime == "goose" && !strings.Contains(data, "developer:") {
				t.Fatal(data)
			}
		})
	}
}

func TestMCPRuntimeAmbiguitiesBlockRewrite(t *testing.T) {
	for _, tc := range []struct{ runtime, format, existing, canonical, reason string }{
		{"grok", "json", `{"mcp":{"servers":[{"id":"x","command":"old"},{"id":"x","command":"old"}]}}`, `{"mcpServers":{"x":{"command":"new"}}}`, "duplicate"},
		{"crush", "json", `{"mcp":{"x":{"type":"http","url":"https://old.test","oauth_client_secret":"dummy"}}}`, `{"mcpServers":{"x":{"url":"https://new.test"}}}`, "before changing"},
		{"crush", "json", `{"mcp":{}}`, `{"mcpServers":{"x":{"command":"new","cwd":"/fixture"}}}`, "cannot set cwd"},
		{"goose", "yaml", "extensions:\n  x:\n    type: builtin\n    enabled: false\n", `{"mcpServers":{"x":{"command":"new"}}}`, "non-MCP"},
	} {
		t.Run(tc.runtime, func(t *testing.T) {
			cfg := hardeningMCPConfig(t, tc.runtime, tc.format, "key", tc.existing, tc.canonical)
			srv, err := parseCanonical([]byte(tc.canonical))
			if err != nil {
				t.Fatal(err)
			}
			target := cfg.MCPTargets[0]
			res, backup, err := syncMCPTarget(target, srv, Options{}, nil)
			if err != nil || backup != "" || res.Status != "blocked" || !strings.Contains(res.Detail, tc.reason) || string(readMCPFixture(t, target.Path)) != tc.existing {
				t.Fatalf("%+v, %q, %v", res, backup, err)
			}
		})
	}
}
