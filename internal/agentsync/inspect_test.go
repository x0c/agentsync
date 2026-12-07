package agentsync

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInspectSnapshotAndEffectiveContext(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	cfgRoot := filepath.Join(home, ".config", "agentsync")
	t.Setenv("AGENTSYNC_CONFIG_HOME", cfgRoot)

	if err := os.MkdirAll(filepath.Join(cfgRoot, "instructions"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(cfgRoot, "skills", "demo-skill", "references"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(home, ".codex"), 0o755); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(cfgRoot, "AGENTS.md"), []byte("# Global Rules\nUse tests.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfgRoot, "instructions", "codex.md"), []byte("Codex overlay rule."), 0o644); err != nil {
		t.Fatal(err)
	}
	skillMD := "---\nname: demo-skill\ndescription: Helps test inspect output.\n---\n# Demo Skill\nBody\n"
	if err := os.WriteFile(filepath.Join(cfgRoot, "skills", "demo-skill", "SKILL.md"), []byte(skillMD), 0o644); err != nil {
		t.Fatal(err)
	}
	mcpJSON := `{
  "mcpServers": {
    "secret-api": {
      "type": "http",
      "url": "https://user:pass@example.com/mcp?token=supersecret",
      "headers": {
        "Authorization": "Bearer secret-token"
      }
    }
  }
}`
	if err := os.WriteFile(filepath.Join(cfgRoot, "mcp.json"), []byte(mcpJSON), 0o600); err != nil {
		t.Fatal(err)
	}

	repo := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, "AGENTS.md"), []byte("# Repo Rules\nRun go test.\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	report, err := Inspect(InspectOptions{Runtime: "codex", Repo: repo, JSON: true})
	if err != nil {
		t.Fatalf("Inspect failed: %v", err)
	}
	if !report.SourceExists || report.SourceBytes == 0 {
		t.Fatalf("expected canonical source to be reported, got %+v", report)
	}
	if len(report.Skills) != 1 || report.Skills[0].FrontmatterName != "demo-skill" || !report.Skills[0].HasReferences {
		t.Fatalf("unexpected skills inspect: %+v", report.Skills)
	}
	if len(report.MCPServers) != 1 {
		t.Fatalf("expected 1 MCP server, got %d", len(report.MCPServers))
	}
	srv := report.MCPServers[0]
	if strings.Contains(srv.URL, "supersecret") || strings.Contains(srv.URL, "pass") {
		t.Fatalf("MCP URL was not redacted: %q", srv.URL)
	}
	if len(srv.HeaderKeys) != 1 || srv.HeaderKeys[0] != "Authorization" {
		t.Fatalf("expected Authorization header key, got %+v", srv.HeaderKeys)
	}
	if report.EffectiveContext == nil {
		t.Fatalf("expected EffectiveContext to be populated")
	}
	eff := report.EffectiveContext
	if eff.Runtime != "codex" || eff.OverlayBytes == 0 || eff.RepoBytes == 0 {
		t.Fatalf("unexpected effective context: %+v", eff)
	}
	if !strings.Contains(eff.AssembledInstructions, "Codex overlay rule.") || !strings.Contains(eff.AssembledInstructions, "Run go test.") {
		t.Fatalf("assembled instructions missing overlay or repo content: %q", eff.AssembledInstructions)
	}
	if len(eff.EffectiveSkills) != 1 || len(eff.EffectiveMCP) != 1 {
		t.Fatalf("expected 1 effective skill and 1 effective MCP, got %+v", eff)
	}
}
