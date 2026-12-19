package agentsync

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestDevinAndWindsurfInstallations(t *testing.T) {
	for _, tc := range []struct {
		name          string
		devin, legacy bool
	}{
		{"neither", false, false},
		{"devin only", true, false},
		{"windsurf only", false, true},
		{"both", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home, _ := newStorageTestHome(t)
			devin, err := expandPath(nativeUserConfigPath("devin", runtime.GOOS, os.Getenv("APPDATA")))
			if err != nil {
				t.Fatal(err)
			}
			windsurf := filepath.Join(home, ".codeium", "windsurf")
			for path, exists := range map[string]bool{devin: tc.devin, windsurf: tc.legacy} {
				if exists {
					if err := os.MkdirAll(path, 0700); err != nil {
						t.Fatal(err)
					}
				}
			}
			cfg, err := defaultGlobalConfig()
			if err != nil {
				t.Fatal(err)
			}
			seen := 0
			for _, target := range cfg.MCPTargets {
				if target.Name != "devin" && target.Name != "windsurf" {
					continue
				}
				seen++
				want, field := tc.devin, `"url"`
				if target.Name == "windsurf" {
					want, field = tc.legacy, `"serverUrl"`
				}
				remote := []mcpServer{{Name: "remote", Type: "sse", URL: "https://example.invalid/mcp"}}
				r, _, err := syncMCPTarget(target, remote, Options{Check: true}, nil)
				if err != nil || pathExists(target.Path) || (r.Status != "skipped") != want {
					t.Fatalf("preview for %s: %+v %v", target.Name, r, err)
				}
				r, _, err = syncMCPTarget(target, remote, Options{}, nil)
				if err != nil || pathExists(target.Path) != want {
					t.Fatalf("apply for %s: %+v %v", target.Name, r, err)
				}
				if !want {
					continue
				}
				mcp, perm, err := readExistingMCP(target.Path)
				if err != nil || !bytes.Contains(mcp, []byte(field)) {
					t.Fatalf("payload for %s: %s %v", target.Name, mcp, err)
				}
				if target.Name == "devin" && !bytes.Contains(mcp, []byte(`"transport":"sse"`)) && !bytes.Contains(mcp, []byte(`"transport": "sse"`)) {
					t.Fatalf("missing Devin SSE transport: %s", mcp)
				}
				if target.Name == "devin" && perm&0077 != 0 && runtime.GOOS != "windows" {
					t.Fatalf("Devin credentials exposed by mode %v", perm)
				}
				r, _, err = syncMCPTarget(target, remote, Options{Check: true}, nil)
				if err != nil || r.Status != "ok" {
					t.Fatalf("recheck for %s: %+v %v", target.Name, r, err)
				}
			}
			if seen != 2 {
				t.Fatalf("expected both registered targets, got %d", seen)
			}
		})
	}
}

func TestDevinLegacyMCPPreservesSettingsAndDisabled(t *testing.T) {
	home, _ := newStorageTestHome(t)
	root := filepath.Join(home, "devin")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	oldPath := filepath.Join(root, "config.json")
	target := MCPTarget{Name: "devin", Dialect: "devin", Format: "json", Mode: "key", Path: filepath.Join(root, "mcp_config.json"), Detect: root}
	const config = `{"theme": "dark","mcpServers":{"never":{"command":"safe-test-command","disabled":true},"Remote":{"url":"https://example.invalid/mcp","oauthClientId":"example","disabledTools":["writes"],"unknown":9007199254740993}}}`
	if err := os.WriteFile(oldPath, []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	servers, err := loadTargetServers(resolveDevinTarget(target))
	if err != nil || len(servers) != 1 || servers[0].Name != "Remote" {
		t.Fatalf("only enabled entries should import: %+v %v", servers, err)
	}
	desired := []mcpServer{{Name: "remote", Type: "sse", URL: "https://example.invalid/mcp"}}
	result, backup, err := syncMCPTarget(target, desired, Options{}, nil)
	if err != nil || result.Status != "replaced" || result.Path != oldPath || pathExists(target.Path) || !pathExists(backup) {
		t.Fatalf("apply existing Devin config: %+v %s %v", result, backup, err)
	}
	data, err := os.ReadFile(oldPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, sentinel := range []string{`"theme": "dark"`, `"disabled":true`, `"never"`, `"Remote"`, `"disabledTools"`, `"oauthClientId"`, `9007199254740993`} {
		if !strings.Contains(string(data), sentinel) {
			t.Fatalf("lost %s in %s", sentinel, data)
		}
	}
	check, _, err := syncMCPTarget(target, desired, Options{Check: true}, nil)
	if err != nil || check.Status != "ok" {
		t.Fatalf("legacy apply not idempotent: %+v %v", check, err)
	}
	desired[0].URL = "https://another.example.invalid/mcp"
	if _, _, err = syncMCPTarget(target, desired, Options{}, nil); err == nil {
		t.Fatal("would carry OAuth options over to a changed MCP URL")
	}
	unchanged, err := os.ReadFile(oldPath)
	if err != nil || !bytes.Equal(data, unchanged) {
		t.Fatalf("changed legacy config after refusing unsafe retarget: %v", err)
	}
}

func TestDevinDoesNotLaunchStdioWithUnsupportedWorkingDirectory(t *testing.T) {
	target := MCPTarget{Name: "devin", Dialect: "devin", Format: "json", Mode: "key"}
	out, err := applyMCPToFile(target, nil, []mcpServer{{Name: "pinned", Command: "fixture", Cwd: "/some/project"}})
	if err != nil {
		t.Fatal(err)
	}
	obj, err := decodeDevinConfig(out)
	if err != nil {
		t.Fatal(err)
	}
	server := obj["mcpServers"].(map[string]any)["pinned"].(map[string]any)
	if server["disabled"] != true || server["cwd"] != nil || len(extractDevin(obj)) != 0 {
		t.Fatalf("unsupported working directory must not activate the command: %+v", server)
	}
}
