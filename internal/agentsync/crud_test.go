package agentsync

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func setupIsolatedHome(t *testing.T) (home, configDir string) {
	t.Helper()
	home = t.TempDir()
	configDir = filepath.Join(home, ".config", "agentsync")
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("AGENTSYNC_CONFIG_HOME", configDir)
	return home, configDir
}

func TestSkillCRUDAndRollback(t *testing.T) {
	_, configDir := setupIsolatedHome(t)

	// Empty list initially.
	listRep, err := ListSkills(SkillListOptions{})
	if err != nil {
		t.Fatalf("ListSkills empty: %v", err)
	}
	if listRep.Total != 0 || len(listRep.Skills) != 0 {
		t.Fatalf("expected 0 skills, got %d", listRep.Total)
	}

	// PutSkill --check must not write anything.
	contentV1 := []byte("---\nname: demo-skill\ndescription: First demo skill\n---\n# Demo v1\n")
	checkRep, err := PutSkill(SkillPutOptions{
		Name:      "demo-skill",
		Content:   contentV1,
		HasInline: true,
		Check:     true,
	})
	if err != nil {
		t.Fatalf("PutSkill check: %v", err)
	}
	if checkRep.Action != "create" || !checkRep.Check {
		t.Fatalf("unexpected check report: %+v", checkRep)
	}
	if pathExists(filepath.Join(configDir, "skills", "demo-skill")) {
		t.Fatal("PutSkill --check created directory")
	}

	// Create skill from inline content.
	createRep, err := PutSkill(SkillPutOptions{
		Name:      "demo-skill",
		Content:   contentV1,
		HasInline: true,
	})
	if err != nil {
		t.Fatalf("PutSkill create: %v", err)
	}
	if createRep.Action != "create" || createRep.BackupStamp != "" {
		t.Fatalf("unexpected create report: %+v", createRep)
	}

	// Update skill from directory source with extra reference file.
	srcDir := filepath.Join(t.TempDir(), "demo-src")
	if err := os.MkdirAll(filepath.Join(srcDir, "references"), 0o755); err != nil {
		t.Fatal(err)
	}
	contentV2 := []byte("---\nname: demo-skill\ndescription: Updated demo skill\n---\n# Demo v2\n")
	if err := os.WriteFile(filepath.Join(srcDir, "SKILL.md"), contentV2, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "references", "guide.md"), []byte("ref"), 0o644); err != nil {
		t.Fatal(err)
	}
	updateRep, err := PutSkill(SkillPutOptions{
		Name:      "demo-skill",
		SourceDir: srcDir,
	})
	if err != nil {
		t.Fatalf("PutSkill update: %v", err)
	}
	if updateRep.Action != "update" || updateRep.BackupStamp == "" {
		t.Fatalf("expected update with backup stamp, got %+v", updateRep)
	}

	// GetSkill verifies updated content and file inventory.
	detail, err := GetSkill("demo-skill")
	if err != nil {
		t.Fatalf("GetSkill: %v", err)
	}
	if detail.Description != "Updated demo skill" || !detail.HasReferences || len(detail.Files) != 2 {
		t.Fatalf("unexpected detail: %+v", detail)
	}
	if !strings.Contains(detail.Content, "# Demo v2") {
		t.Fatalf("unexpected content: %q", detail.Content)
	}

	// Add policy deny entry for demo-skill and verify ListSkills --runtime filter.
	pol := SyncPolicy{
		Version: 1,
		Skills: ResourcePolicy{
			Default: "allow",
			Targets: policyTargets{
				"claude": {Deny: []string{"demo-skill"}},
			},
		},
	}
	if err := SaveSyncPolicy(pol); err != nil {
		t.Fatalf("SaveSyncPolicy: %v", err)
	}
	claudeList, err := ListSkills(SkillListOptions{Runtime: "claude"})
	if err != nil {
		t.Fatalf("ListSkills runtime filter: %v", err)
	}
	if claudeList.Total != 0 {
		t.Fatalf("expected 0 skills for claude, got %d", claudeList.Total)
	}
	queryList, err := ListSkills(SkillListOptions{Query: "updated"})
	if err != nil {
		t.Fatalf("ListSkills query filter: %v", err)
	}
	if queryList.Total != 1 {
		t.Fatalf("expected 1 skill for query, got %d", queryList.Total)
	}

	// DeleteSkill --check must not delete.
	delCheck, err := DeleteSkill("demo-skill", SkillDeleteOptions{Check: true})
	if err != nil {
		t.Fatalf("DeleteSkill check: %v", err)
	}
	if !delCheck.Check || !delCheck.PolicyUpdated {
		t.Fatalf("unexpected delete check: %+v", delCheck)
	}
	if !pathExists(filepath.Join(configDir, "skills", "demo-skill")) {
		t.Fatal("DeleteSkill --check removed skill")
	}

	// DeleteSkill removes folder, creates backup, and prunes sync-policy.json.
	delRep, err := DeleteSkill("demo-skill", SkillDeleteOptions{})
	if err != nil {
		t.Fatalf("DeleteSkill: %v", err)
	}
	if delRep.BackupStamp == "" || !delRep.PolicyUpdated {
		t.Fatalf("expected backup stamp and policy update, got %+v", delRep)
	}
	if pathExists(filepath.Join(configDir, "skills", "demo-skill")) {
		t.Fatal("DeleteSkill did not remove canonical skill directory")
	}
	loadedPol, err := loadSyncPolicy(filepath.Join(configDir, "sync-policy.json"))
	if err != nil {
		t.Fatalf("loadSyncPolicy: %v", err)
	}
	if len(loadedPol.Skills.Targets) != 0 {
		t.Fatalf("expected pruned policy targets, got %+v", loadedPol.Skills.Targets)
	}

	// Missing skill returns ErrNotFound.
	if _, err := DeleteSkill("demo-skill", SkillDeleteOptions{}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}

	// Rollback restores deleted skill!
	if err := Run(Options{Rollback: delRep.BackupStamp, NoWatch: true}); err != nil {
		t.Fatalf("rollback deleted skill: %v", err)
	}
	if !pathExists(filepath.Join(configDir, "skills", "demo-skill", "SKILL.md")) {
		t.Fatal("rollback did not restore deleted skill")
	}
}

func TestMCPCRUDAndRedaction(t *testing.T) {
	_, configDir := setupIsolatedHome(t)

	// Create stdio server.
	stdioRep, err := UpsertMCPServer(MCPUpsertOptions{
		Name:    "github",
		Command: "npx",
		Args:    []string{"-y", "@modelcontextprotocol/server-github"},
		Env:     map[string]string{"GITHUB_TOKEN": "ghp_super_secret"},
	})
	if err != nil {
		t.Fatalf("UpsertMCPServer stdio: %v", err)
	}
	if stdioRep.Action != "create" || stdioRep.Server.Transport != "stdio" {
		t.Fatalf("unexpected stdio create: %+v", stdioRep)
	}

	// Create remote server via FromJSON.
	remoteRep, err := UpsertMCPServer(MCPUpsertOptions{
		Name:     "docs",
		FromJSON: []byte(`{"type":"http","url":"https://user:pass@mcp.example.com/v1?token=abc","headers":{"Authorization":"Bearer secret"}}`),
	})
	if err != nil {
		t.Fatalf("UpsertMCPServer remote: %v", err)
	}
	if remoteRep.Action != "create" || remoteRep.Server.Transport != "http" {
		t.Fatalf("unexpected remote create: %+v", remoteRep)
	}
	if strings.Contains(remoteRep.Server.URL, "pass") || strings.Contains(remoteRep.Server.URL, "abc") {
		t.Fatalf("expected redacted URL in report, got %q", remoteRep.Server.URL)
	}

	// ListMCPServers filters and redacts secrets.
	listRep, err := ListMCPServers(MCPListOptions{Transport: "http"})
	if err != nil {
		t.Fatalf("ListMCPServers: %v", err)
	}
	if listRep.Total != 1 || listRep.Servers[0].Name != "docs" {
		t.Fatalf("unexpected list: %+v", listRep)
	}

	// GetMCPServer redacts by default, reveals on explicit opt-in.
	redacted, err := GetMCPServer("github", MCPGetOptions{})
	if err != nil {
		t.Fatalf("GetMCPServer redacted: %v", err)
	}
	if !redacted.Redacted || redacted.Env["GITHUB_TOKEN"] != "***" {
		t.Fatalf("expected redacted env, got %+v", redacted)
	}
	revealed, err := GetMCPServer("github", MCPGetOptions{RevealSecrets: true})
	if err != nil {
		t.Fatalf("GetMCPServer revealed: %v", err)
	}
	if revealed.Redacted || revealed.Env["GITHUB_TOKEN"] != "ghp_super_secret" {
		t.Fatalf("expected revealed env, got %+v", revealed)
	}

	// Add policy deny entry and delete server.
	pol := SyncPolicy{
		Version: 1,
		MCP: ResourcePolicy{
			Default: "allow",
			Targets: policyTargets{
				"codex": {Deny: []string{"github"}},
			},
		},
	}
	if err := SaveSyncPolicy(pol); err != nil {
		t.Fatalf("SaveSyncPolicy: %v", err)
	}

	delRep, err := DeleteMCPServer("github", MCPDeleteOptions{})
	if err != nil {
		t.Fatalf("DeleteMCPServer: %v", err)
	}
	if delRep.BackupStamp == "" || !delRep.PolicyUpdated {
		t.Fatalf("expected backup and policy update, got %+v", delRep)
	}
	if _, err := GetMCPServer("github", MCPGetOptions{}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound after delete, got %v", err)
	}
	loadedPol, err := loadSyncPolicy(filepath.Join(configDir, "sync-policy.json"))
	if err != nil {
		t.Fatalf("loadSyncPolicy: %v", err)
	}
	if len(loadedPol.MCP.Targets) != 0 {
		t.Fatalf("expected pruned mcp policy targets, got %+v", loadedPol.MCP.Targets)
	}

	// Rollback restores deleted MCP server.
	if err := Run(Options{Rollback: delRep.BackupStamp, NoWatch: true}); err != nil {
		t.Fatalf("rollback deleted mcp: %v", err)
	}
	if _, err := GetMCPServer("github", MCPGetOptions{}); err != nil {
		t.Fatalf("expected github restored after rollback, got %v", err)
	}
}
