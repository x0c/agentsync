package agentsync

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func openCodeFixture(t *testing.T, filename, content string) (Config, string) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("AGENTSYNC_CONFIG_HOME", filepath.Join(dir, "config"))
	path := filepath.Join(dir, filename)
	if content != "" {
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	target := MCPTarget{Name: "opencode", Dialect: "opencode", Mode: "key", Detect: dir, Path: filepath.Join(dir, "opencode.json"), Format: "json"}
	return Config{MCPSource: filepath.Join(dir, "config", "mcp.json"), MCPTargets: []MCPTarget{target}}, path
}

func readOpenCodeFixture(t *testing.T, path string) []byte {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestOpenCodeRoundTrip(t *testing.T) {
	const initial = `{
 "model":"test",
 "mcp":{
 "timeout":{"catalog":1000},
 "legacy":{"type":"local","command":["old"],"enabled":false,"timeout":5000},
 "stub":{"enabled":false},
 "servers":{
 "demo":{"type":"local","command":["node","a.js"],"disabled":true,"pool":false,"codemode":true,"timeout":{"startup":900},"protocol":"auto","future":{"keep":true}},
 "net":{"type":"remote","url":"https://example.invalid/mcp","oauth":{"client_id":"private"},"identity":"local","disabled":true},
 "remove":{"type":"local","command":["obsolete"]}
 }}}`
	for _, file := range []string{"opencode.json", "opencode.jsonc"} {
		t.Run(file, func(t *testing.T) {
			cfg, path := openCodeFixture(t, file, initial)
			if _, _, err := syncMCP(cfg, Options{Check: true}); err != nil {
				t.Fatal(err)
			}
			if pathExists(cfg.MCPSource) || string(readOpenCodeFixture(t, path)) != initial {
				t.Fatal("check mutated fixture")
			}
			if _, _, err := syncMCP(cfg, Options{}); err != nil {
				t.Fatal(err)
			}
			source := readOpenCodeFixture(t, cfg.MCPSource)
			imported, err := parseCanonical(source)
			if err != nil || len(imported) != 4 || bytes.Contains(source, []byte("private")) || bytes.Contains(source, []byte("timeout")) {
				t.Fatalf("bad import %s: %v", source, err)
			}
			if string(readOpenCodeFixture(t, path)) != initial {
				t.Fatal("initial import changed target")
			}
			const update = `{"mcpServers":{"legacy":{"command":"new"},"demo":{"command":"node","args":["b.js"],"env":{"A":"b"}},"net":{"type":"http","url":"https://example.invalid/mcp","headers":{"X":"test"}},"add":{"command":"new"}}}`
			if err := os.WriteFile(cfg.MCPSource, []byte(update), 0600); err != nil {
				t.Fatal(err)
			}
			if _, _, err := syncMCP(cfg, Options{Check: true}); err != nil {
				t.Fatal(err)
			}
			if string(readOpenCodeFixture(t, path)) != initial {
				t.Fatal("update check changed target")
			}
			if _, _, err := syncMCP(cfg, Options{}); err != nil {
				t.Fatal(err)
			}
			raw := readOpenCodeFixture(t, path)
			obj, err := unmarshalJSONObject(raw)
			if err != nil {
				t.Fatal(err)
			}
			m := obj["mcp"].(map[string]any)
			nested := m["servers"].(map[string]any)
			demo := nested["demo"].(map[string]any)
			remote := nested["net"].(map[string]any)
			legacy := m["legacy"].(map[string]any)
			if obj["model"] != "test" || m["timeout"].(map[string]any)["catalog"] != float64(1000) || m["stub"].(map[string]any)["enabled"] != false || legacy["enabled"] != false || legacy["timeout"] != float64(5000) || legacy["command"].([]any)[0] != "new" || nested["remove"] != nil || nested["add"] == nil {
				t.Fatalf("wrong layout: %s", raw)
			}
			if demo["disabled"] != true || demo["enabled"] != nil || demo["pool"] != false || demo["codemode"] != true || demo["timeout"] == nil || demo["protocol"] != "auto" || demo["future"] == nil || demo["command"].([]any)[1] != "b.js" || demo["environment"].(map[string]any)["A"] != "b" {
				t.Fatalf("local settings lost: %s", raw)
			}
			if remote["oauth"].(map[string]any)["client_id"] != "private" || remote["identity"] != "local" || remote["disabled"] != true || remote["headers"].(map[string]any)["X"] != "test" {
				t.Fatalf("remote settings lost: %s", raw)
			}
			for _, opts := range []Options{{}, {Check: true}} {
				results, backups, err := syncMCP(cfg, opts)
				if err != nil || len(backups) != 0 || results[len(results)-1].Status != "ok" || !bytes.Equal(raw, readOpenCodeFixture(t, path)) {
					t.Fatalf("not idempotent: %v %v", results, err)
				}
			}
		})
	}
}

func TestOpenCodeProtectAmbiguousConfigurations(t *testing.T) {
	for _, raw := range []string{
		`{"mcp":{"servers":[]}}`,
		`{"mcp":{"servers":{"a":{"type":"local","command":["x"],"disabled":"yes"}}}}`,
		`{"mcp":{"servers":{"a":{"type":"local","command":["x"],"disabled":true}},"a":{"type":"local","command":["y"]}}}`,
		`{"mcp":{"servers":{"a":{"type":"local","command":[42]}}}}`,
		`{"mcp":{"servers":{"a":{"type":"remote","url":"https://original.invalid","oauth":{"client_id":"private"}}}}}`,
	} {
		cfg, path := openCodeFixture(t, "opencode.json", raw)
		for _, opts := range []Options{{Check: true}, {}} {
			if _, _, err := syncMCPTarget(cfg.MCPTargets[0], []mcpServer{{Name: "a", URL: "https://new.invalid"}}, opts, nil); err == nil {
				t.Errorf("accepted unsafe update: %s", raw)
			}
			if string(readOpenCodeFixture(t, path)) != raw {
				t.Fatal("changed unsafe config")
			}
		}
	}
}

func TestOpenCodeDualFileConflict(t *testing.T) {
	const base = `{"mcp":{"demo":{"type":"local","command":["node"]}}}`
	const overlay = `{"mcp":{"servers":{"demo":{"type":"local","command":["node"],"disabled":true}}}}`
	cfg, path := openCodeFixture(t, "opencode.json", base)
	other := path + "c"
	if err := os.WriteFile(other, []byte(overlay), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := syncMCP(cfg, Options{}); err == nil || pathExists(cfg.MCPSource) {
		t.Fatal("imported overlay conflict")
	}
	if _, _, err := syncMCPTarget(cfg.MCPTargets[0], []mcpServer{{Name: "test", Command: "node"}}, Options{}, nil); err == nil {
		t.Fatal("overwrote overlay conflict")
	}
	if string(readOpenCodeFixture(t, path)) != base || string(readOpenCodeFixture(t, other)) != overlay {
		t.Fatal("overlay files changed")
	}
}

func TestOpenCodeFreshTargetUsesV2(t *testing.T) {
	cfg, path := openCodeFixture(t, "opencode.json", "")
	if _, _, err := syncMCPTarget(cfg.MCPTargets[0], []mcpServer{{Name: "demo", Command: "node"}}, Options{}, nil); err != nil {
		t.Fatal(err)
	}
	doc, err := unmarshalJSONObject(readOpenCodeFixture(t, path))
	if err != nil {
		t.Fatal(err)
	}
	demo := doc["mcp"].(map[string]any)["servers"].(map[string]any)["demo"].(map[string]any)
	if demo["enabled"] != nil || demo["type"] != "local" {
		t.Fatal("unexpected v2 payload")
	}
}

func TestOpenCodeJSONCTextOutsideMCP(t *testing.T) {
	for _, input := range []string{
		"{ // keep this\n \"model\": \"//not a comment\", /*keep*/\n \"mcp\":{\"servers\":{},},\n}\n",
		"{ // keep this\n \"model\": \"//not a comment\", /*keep*/\n}\n",
	} {
		cfg, path := openCodeFixture(t, "opencode.jsonc", input)
		if _, _, err := syncMCPTarget(cfg.MCPTargets[0], []mcpServer{{Name: "demo", Command: "node"}}, Options{}, nil); err != nil {
			t.Fatal(err)
		}
		raw := readOpenCodeFixture(t, path)
		if !bytes.Contains(raw, []byte("// keep this\n \"model\": \"//not a comment\", /*keep*/")) {
			t.Fatalf("lost original text: %s", raw)
		}
	}
	for _, input := range []string{`{"mcp":{},"mcp":{}}`, `{"mcp":{"servers":{"demo":{"disabled":true,"disabled":false}}}}`} {
		if _, _, err := openCodeDocument([]byte(input)); err == nil {
			t.Fatal("accepted duplicate keys")
		}
	}
}

func TestOpenCodeOnlyJSONCOwnsMCP(t *testing.T) {
	const primary = `{"model":"example"}`
	cfg, path := openCodeFixture(t, "opencode.json", primary)
	if err := os.WriteFile(path+"c", []byte(`{"mcp":{"servers":{"demo":{"type":"local","command":["x"],"disabled":true,"future":9007199254740993}}}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := syncMCP(cfg, Options{}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := syncMCPTarget(cfg.MCPTargets[0], []mcpServer{{Name: "demo", Command: "new"}}, Options{}, nil); err != nil {
		t.Fatal(err)
	}
	if string(readOpenCodeFixture(t, path)) != primary {
		t.Fatal("primary modified")
	}
	raw := readOpenCodeFixture(t, path+"c")
	if !bytes.Contains(raw, []byte("9007199254740993")) || !bytes.Contains(raw, []byte(`"disabled": true`)) || !bytes.Contains(raw, []byte(`"new"`)) {
		t.Fatalf("JSONC setting lost: %s", raw)
	}
}
