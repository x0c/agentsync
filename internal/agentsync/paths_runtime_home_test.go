package agentsync

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCustomRuntimeHomesOverrideOnlyRulesAndMCP(t *testing.T) {
	for _, tc := range []struct {
		runtime, env, rules, mcp string
	}{
		{"codex", "CODEX_HOME", "AGENTS.md", "config.toml"},
		{"copilot", "COPILOT_HOME", "copilot-instructions.md", "mcp-config.json"},
	} {
		t.Run(tc.runtime, func(t *testing.T) {
			home, _ := newStorageTestHome(t)
			custom := filepath.Join(home, "custom profiles", tc.runtime)
			defaultRoot := filepath.Join(home, "."+tc.runtime)
			t.Setenv(tc.env, custom)
			if err := os.Mkdir(defaultRoot, 0700); err != nil {
				t.Fatal(err)
			}
			cfg, err := defaultGlobalConfig()
			if err != nil {
				t.Fatal(err)
			}
			seen := 0
			for _, target := range cfg.Targets {
				if target.Name == tc.runtime {
					seen++
					if target.Path != filepath.Join(custom, tc.rules) || target.Detect != custom {
						t.Fatalf("rules target was not redirected: %+v", target)
					}
				}
			}
			for _, target := range cfg.MCPTargets {
				if target.Name == tc.runtime {
					seen++
					if target.Path != filepath.Join(custom, tc.mcp) || target.Detect != custom {
						t.Fatalf("MCP target was not redirected: %+v", target)
					}
					result, _, err := syncMCPTarget(target, []mcpServer{{Name: "fixture", Command: "fixture"}}, Options{}, nil)
					if err != nil || result.Status != "skipped" {
						t.Fatalf("must skip uninitialized override (no default fallback): %+v %v", result, err)
					}
				}
			}
			for _, target := range cfg.SkillTargets {
				if target.Name == tc.runtime {
					seen++
					if target.Path != filepath.Join(defaultRoot, "skills") {
						t.Fatalf("unverified skills override: %+v", target)
					}
				}
			}
			if seen != 3 || pathExists(custom) || pathExists(filepath.Join(defaultRoot, tc.mcp)) {
				t.Fatalf("unexpected target registration or write: seen=%d", seen)
			}
			t.Setenv(tc.env, filepath.Join("..", "relative"))
			cfg, err = defaultGlobalConfig()
			if err != nil {
				t.Fatal(err)
			}
			for _, target := range cfg.Targets {
				if target.Name == tc.runtime {
					t.Fatalf("relative override must not resolve to cwd or default destination: %+v", target)
				}
			}
			for _, target := range cfg.MCPTargets {
				if target.Name == tc.runtime {
					t.Fatalf("relative override must not resolve to cwd or default MCP destination: %+v", target)
				}
			}
			t.Setenv(tc.env, "")
			cfg, err = defaultGlobalConfig()
			if err != nil {
				t.Fatal(err)
			}
			for _, target := range cfg.Targets {
				if target.Name == tc.runtime && target.Path == filepath.Join(defaultRoot, tc.rules) {
					return
				}
			}
			t.Fatalf("blank override did not restore the default %s Rules target", tc.runtime)
		})
	}
}
