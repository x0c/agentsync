package agentsync

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestRuntimeMCPPolicySurvivesRewrite(t *testing.T) {
	for _, tc := range []struct{ runtime, policy string }{
		{"copilot", `"tools":["read"]`},
		{"factory", `"disabled":true`},
		{"kimi-code", `"enabled":false,"disabledTools":["delete"],"enabledTools":["read"]`},
	} {
		t.Run(tc.runtime, func(t *testing.T) {
			t.Setenv("KIMI_CODE_HOME", "")
			original := `{"outside":true,"mcpServers":{"stale":{"command":"gone"},"db":{"command":"old","args":["obsolete"],"future":{"deny":true},` + tc.policy + `}}}`
			source := `{"mcpServers":{"db":{"command":"new"},"added":{"command":"extra"}}}`
			cfg := hardeningMCPConfig(t, "cursor", "json", "file", original, source)
			target := cfg.MCPTargets[0]
			target.Name = tc.runtime
			servers, err := parseCanonical([]byte(source))
			if err != nil {
				t.Fatal(err)
			}
			for i, status := range []string{"replaceable", "replaced", "ok"} {
				got, _, err := syncMCPTarget(target, servers, Options{Check: i != 1}, nil)
				if err != nil || got.Status != status {
					t.Fatalf("step %d: %+v, %v", i, got, err)
				}
				data := readMCPFixture(t, target.Path)
				if i == 0 && string(data) != original {
					t.Fatal("check changed file")
				}
				if i == 1 {
					var root struct {
						Outside bool
						Servers map[string]map[string]json.RawMessage `json:"mcpServers"`
					}
					if err := json.Unmarshal(data, &root); err != nil {
						t.Fatal(err)
					}
					entry := root.Servers["db"]
					if !root.Outside || len(root.Servers) != 2 || root.Servers["added"] == nil || entry["args"] != nil || string(entry["command"]) != `"new"` {
						t.Fatalf("bad membership or connection: %s", data)
					}
					var expected map[string]json.RawMessage
					if err := json.Unmarshal([]byte(`{"future":{"deny":true},`+tc.policy+`}`), &expected); err != nil {
						t.Fatal(err)
					}
					for k, want := range expected {
						actual, err := json.Marshal(entry[k])
						if err != nil || string(actual) != string(want) {
							t.Fatalf("lost %s: %s", k, data)
						}
					}
				}
			}
		})
	}
}

func TestKimiRepairsSSETransport(t *testing.T) {
	t.Setenv("KIMI_CODE_HOME", "")
	original := `{"mcpServers":{"events":{"type":"sse","url":"https://example.test/events","enabled":false}}}`
	cfg := hardeningMCPConfig(t, "cursor", "json", "file", original, original)
	target := cfg.MCPTargets[0]
	target.Name = "kimi-code"
	servers, err := parseCanonical([]byte(original))
	if err != nil {
		t.Fatal(err)
	}
	for i, status := range []string{"replaceable", "replaced", "ok"} {
		r, _, err := syncMCPTarget(target, servers, Options{Check: i != 1}, nil)
		if err != nil || r.Status != status {
			t.Fatalf("%+v: %v", r, err)
		}
	}
	got := string(readMCPFixture(t, target.Path))
	if !strings.Contains(got, `"transport": "sse"`) || strings.Contains(got, `"type"`) || !strings.Contains(got, `"enabled": false`) {
		t.Fatal(got)
	}
}

func TestRuntimeMCPUnsafeChangesBlocked(t *testing.T) {
	for _, tc := range []struct{ runtime, dialect, format, mode, original, source, reason string }{
		{"goose", "goose", "yaml", "key", "extensions: {}\n", `{"mcpServers":{"old":{"type":"sse","url":"https://example.test/events"}}}`, "Streamable HTTP"},
		{"factory", "cursor", "json", "file", `{"mcpServers":{"a":{"url":"https://old.test","oauth":{"clientSecret":"fake"}}}}`, `{"mcpServers":{"a":{"url":"https://new.test"}}}`, "endpoint"},
		{"copilot", "cursor", "json", "file", `{"mcpServers":[]}`, `{"mcpServers":{"a":{"command":"new"}}}`, "repair"},
	} {
		t.Run(tc.runtime, func(t *testing.T) {
			cfg := hardeningMCPConfig(t, tc.dialect, tc.format, tc.mode, tc.original, tc.source)
			target := cfg.MCPTargets[0]
			target.Name = tc.runtime
			servers, err := parseCanonical([]byte(tc.source))
			if err != nil {
				t.Fatal(err)
			}
			for _, check := range []bool{true, false} {
				got, backup, err := syncMCPTarget(target, servers, Options{Check: check}, nil)
				if err != nil || got.Status != "blocked" || backup != "" || !strings.Contains(got.Detail, tc.reason) || strings.Contains(got.Detail, "fake") || string(readMCPFixture(t, target.Path)) != tc.original {
					t.Fatalf("%+v, %v", got, err)
				}
			}
		})
	}
}
