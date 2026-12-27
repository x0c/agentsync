package agentsync

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type antigravityFixture struct {
	home, config, gemini, dest string
}

func newAntigravityFixture(t *testing.T) antigravityFixture {
	t.Helper()
	if !symlinksAvailable(t) {
		t.Skip("symlink support is required")
	}
	home, config := newStorageTestHome(t)
	for _, key := range []string{"CODEX_HOME", "COPILOT_HOME", "CI"} {
		t.Setenv(key, "")
	}
	t.Setenv("AGENTSYNC_NO_WATCH", "1")
	gemini := filepath.Join(home, ".gemini")
	return antigravityFixture{home: home, config: config, gemini: gemini, dest: filepath.Join(gemini, "config", "agents")}
}

func (fx antigravityFixture) agent(t *testing.T, rel, content string) string {
	t.Helper()
	path := filepath.Join(fx.config, "antigravity", "agents", filepath.FromSlash(rel))
	hardeningWrite(t, path, content)
	return path
}

func antigravityManualConfig(t *testing.T, fx antigravityFixture, root, rel, content, detect string) (Config, string) {
	t.Helper()
	source := filepath.Join(root, "AGENTS.md")
	hardeningWrite(t, source, "# Manual\n")
	definition := filepath.Join(root, "antigravity", "agents", filepath.FromSlash(rel))
	hardeningWrite(t, definition, content)
	cfg := Config{Source: source, Targets: []Target{{
		Name: "antigravity", Mode: "antigravity",
		Path: filepath.Join(fx.gemini, "AGENTS.md"), Detect: detect,
	}}}
	return cfg, definition
}

func antigravityMkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
}

func antigravitySync(t *testing.T, cfg Config, opts Options) RunReport {
	t.Helper()
	if !opts.Check {
		if _, err := beginBackupSession(); err != nil {
			t.Fatal(err)
		}
	}
	report, err := syncConfig(cfg, opts)
	if !opts.Check {
		if endErr := endBackupSession(); endErr != nil {
			t.Error(endErr)
		}
	}
	if err != nil {
		t.Fatal(err)
	}
	return report
}

func antigravityGlobalConfig(t *testing.T) Config {
	t.Helper()
	cfg, err := defaultGlobalConfig()
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func requireAntigravityStatus(t *testing.T, results []TargetResult, path string, wants ...string) {
	t.Helper()
	got := antigravityStatusOf(results, path)
	for _, want := range wants {
		if got == want {
			return
		}
	}
	t.Fatalf("%s status = %q, want %v (%+v)", path, got, wants, results)
}

func requireAntigravityLink(t *testing.T, link, target string) {
	t.Helper()
	info, err := os.Lstat(link)
	if err != nil || !isManagedLink(info) || !linkPointsTo(link, target) {
		got, _ := os.Readlink(link)
		t.Fatalf("%s is not a link to %s (err=%v target=%q)", link, target, err, got)
	}
}

func antigravityLedgerAt(root string) bool {
	return pathExists(filepath.Join(root, "state", "antigravity-agents")) ||
		pathExists(filepath.Join(root, "state", "antigravity-agents.json"))
}

func TestAntigravityCustomAgentsSyncCheckPruneAndAtomicReplacement(t *testing.T) {
	fx := newAntigravityFixture(t)
	antigravityMkdir(t, filepath.Join(fx.gemini, "config"))
	alphaSource := fx.agent(t, "alpha.md", "ALPHA V1\n")
	reviewerSource := fx.agent(t, "reviewer/agent.md", "REVIEWER\n")
	foreignNote := filepath.Join(fx.dest, "user-note.md")
	reviewerExtra := filepath.Join(fx.dest, "reviewer", "extra.txt")
	hardeningWrite(t, foreignNote, "USER NOTE\n")
	hardeningWrite(t, reviewerExtra, "KEEP EXTRA\n")
	cfg := antigravityGlobalConfig(t)
	alphaDest := filepath.Join(fx.dest, "alpha.md")
	reviewerDest := filepath.Join(fx.dest, "reviewer", "agent.md")
	configBefore := storageTestSnapshot(t, fx.config)
	destBefore := storageTestSnapshot(t, fx.dest)
	check := antigravitySync(t, cfg, Options{Check: true})
	requireAntigravityStatus(t, check.Results, alphaDest, "missing")
	requireAntigravityStatus(t, check.Results, reviewerDest, "missing")
	assertStorageSnapshot(t, fx.config, configBefore)
	assertStorageSnapshot(t, fx.dest, destBefore)
	apply := antigravitySync(t, cfg, Options{NoWatch: true})
	requireAntigravityStatus(t, apply.Results, alphaDest, "linked")
	requireAntigravityStatus(t, apply.Results, reviewerDest, "linked")
	requireAntigravityLink(t, alphaDest, alphaSource)
	requireAntigravityLink(t, reviewerDest, reviewerSource)
	again := antigravitySync(t, cfg, Options{NoWatch: true})
	requireAntigravityStatus(t, again.Results, alphaDest, "ok")
	requireAntigravityStatus(t, again.Results, reviewerDest, "ok")
	if err := writeFileAtomic(alphaSource, []byte("ALPHA V2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(hardeningRead(t, alphaDest), "ALPHA V2") {
		t.Fatal("atomic source replacement not visible through symlink")
	}
	if err := os.RemoveAll(filepath.Dir(reviewerSource)); err != nil {
		t.Fatal(err)
	}
	betaSource := fx.agent(t, "beta.md", "BETA\n")
	betaDest := filepath.Join(fx.dest, "beta.md")
	configBefore = storageTestSnapshot(t, fx.config)
	destBefore = storageTestSnapshot(t, fx.dest)
	staleCheck := antigravitySync(t, cfg, Options{Check: true})
	requireAntigravityStatus(t, staleCheck.Results, alphaDest, "ok")
	requireAntigravityStatus(t, staleCheck.Results, betaDest, "missing")
	staleStatus := antigravityStatusOf(staleCheck.Results, reviewerDest)
	if staleStatus == "" || staleStatus == "ok" || staleStatus == "linked" {
		t.Fatalf("--check stale status = %q, expected cleanup preview", staleStatus)
	}
	requireAntigravityLink(t, reviewerDest, reviewerSource)
	assertStorageSnapshot(t, fx.config, configBefore)
	assertStorageSnapshot(t, fx.dest, destBefore)
	prune := antigravitySync(t, cfg, Options{NoWatch: true})
	requireAntigravityStatus(t, prune.Results, alphaDest, "ok")
	requireAntigravityStatus(t, prune.Results, betaDest, "linked")
	requireAntigravityLink(t, betaDest, betaSource)
	if pathExists(reviewerDest) {
		t.Fatal("stale owned link was not pruned")
	}
	assertStorageFile(t, foreignNote, "USER NOTE\n")
	assertStorageFile(t, reviewerExtra, "KEEP EXTRA\n")
}

func TestAntigravityCustomAgentsCollisionsAndOwnershipSafety(t *testing.T) {
	fx := newAntigravityFixture(t)
	antigravityMkdir(t, filepath.Join(fx.gemini, "config"))
	goodSource := fx.agent(t, "good.md", "GOOD\n")
	ownedSource := fx.agent(t, "owned.md", "OWNED\n")
	fx.agent(t, "taken.md", "TAKEN SOURCE\n")
	fx.agent(t, "wrong.md", "WRONG SOURCE\n")
	antigravityMkdir(t, fx.dest)
	goodDest := filepath.Join(fx.dest, "good.md")
	ownedDest := filepath.Join(fx.dest, "owned.md")
	takenDest := filepath.Join(fx.dest, "taken.md")
	wrongDest := filepath.Join(fx.dest, "wrong.md")
	storageTestSymlink(t, goodSource, goodDest)
	hardeningWrite(t, takenDest, "USER TAKEN\n")
	wrongTarget := filepath.Join(fx.home, "wrong-target.md")
	hardeningWrite(t, wrongTarget, "USER WRONG TARGET\n")
	storageTestSymlink(t, wrongTarget, wrongDest)
	cfg := antigravityGlobalConfig(t)
	report := antigravitySync(t, cfg, Options{NoWatch: true, Force: true})
	requireAntigravityStatus(t, report.Results, goodDest, "ok", "linked")
	requireAntigravityStatus(t, report.Results, ownedDest, "linked")
	requireAntigravityStatus(t, report.Results, takenDest, "blocked")
	requireAntigravityStatus(t, report.Results, wrongDest, "blocked")
	if err := os.Remove(ownedDest); err != nil {
		t.Fatal(err)
	}
	hardeningWrite(t, ownedDest, "USER REPLACED LINK\n")
	replaced := antigravitySync(t, cfg, Options{NoWatch: true, Force: true})
	requireAntigravityStatus(t, replaced.Results, ownedDest, "blocked")
	assertStorageFile(t, ownedDest, "USER REPLACED LINK\n")
	if err := os.Remove(goodSource); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(ownedSource); err != nil {
		t.Fatal(err)
	}
	antigravitySync(t, cfg, Options{NoWatch: true, Force: true})
	requireAntigravityLink(t, goodDest, goodSource)
	requireAntigravityLink(t, wrongDest, wrongTarget)
	assertStorageFile(t, ownedDest, "USER REPLACED LINK\n")
	assertStorageFile(t, takenDest, "USER TAKEN\n")
}

func TestAntigravityCustomAgentsLinkedDestinationDirectories(t *testing.T) {
	for _, tc := range []struct {
		name, agentRel string
		nested         bool
	}{
		{"agents root", "alpha.md", false},
		{"nested agent directory", "reviewer/agent.md", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fx := newAntigravityFixture(t)
			configDir := filepath.Join(fx.gemini, "config")
			antigravityMkdir(t, configDir)
			cfg, _ := antigravityManualConfig(t, fx, filepath.Join(fx.home, "manual"), tc.agentRel, "DEF\n", configDir)
			external := filepath.Join(fx.home, "external")
			hardeningWrite(t, filepath.Join(external, "keep.txt"), "KEEP\n")
			linkPath := filepath.Join(configDir, "agents")
			if tc.nested {
				antigravityMkdir(t, linkPath)
				linkPath = filepath.Join(linkPath, "reviewer")
			}
			storageTestSymlink(t, external, linkPath)
			before := storageTestSnapshot(t, external)
			report := antigravitySync(t, cfg, Options{NoWatch: true, Force: true})
			blocked := false
			for _, result := range report.Results {
				blocked = blocked || result.Status == "blocked"
			}
			if !blocked {
				t.Fatalf("linked directory must report blocked: %+v", report.Results)
			}
			assertStorageSnapshot(t, external, before)
			requireAntigravityLink(t, linkPath, external)
		})
	}
}

func TestAntigravityCustomAgentsRuntimeGatingAndSourceResolution(t *testing.T) {
	t.Run("absent runtime", func(t *testing.T) {
		fx := newAntigravityFixture(t)
		fx.agent(t, "ghost.md", "GHOST\n")
		antigravitySync(t, antigravityGlobalConfig(t), Options{NoWatch: true, SkipMCP: true})
		if pathExists(fx.gemini) {
			t.Fatalf("absent Antigravity runtime was created: %s", fx.gemini)
		}
	})
	t.Run("cli-only runtime", func(t *testing.T) {
		fx := newAntigravityFixture(t)
		antigravityMkdir(t, filepath.Join(fx.gemini, "antigravity-cli"))
		source := fx.agent(t, "cli.md", "CLI ONLY\n")
		dest := filepath.Join(fx.dest, "cli.md")
		report := antigravitySync(t, antigravityGlobalConfig(t), Options{NoWatch: true, SkipMCP: true})
		requireAntigravityStatus(t, report.Results, dest, "linked")
		requireAntigravityLink(t, dest, source)
	})
	for _, tc := range []struct {
		name, rel string
		detect    bool
	}{
		{"manual config with detect", "manual.md", true},
		{"manual config empty detect", "ungated.md", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fx := newAntigravityFixture(t)
			detect := ""
			if tc.detect {
				detect = filepath.Join(fx.gemini, "config")
				antigravityMkdir(t, detect)
			}
			cfg, definition := antigravityManualConfig(t, fx, filepath.Join(fx.home, "manual"), tc.rel, "MANUAL\n", detect)
			dest := filepath.Join(fx.dest, tc.rel)
			report := antigravitySync(t, cfg, Options{NoWatch: true})
			requireAntigravityStatus(t, report.Results, dest, "linked")
			requireAntigravityLink(t, dest, definition)
		})
	}
}

func TestAntigravityCustomAgentsConfigHomeOverrideAndLedger(t *testing.T) {
	fx := newAntigravityFixture(t)
	antigravityMkdir(t, filepath.Join(fx.gemini, "config"))
	rootA := filepath.Join(fx.home, "config-a")
	rootB := filepath.Join(fx.home, "config-b")
	sourceA := filepath.Join(rootA, "antigravity", "agents", "alpha.md")
	hardeningWrite(t, sourceA, "ALPHA\n")
	destLink := filepath.Join(fx.dest, "alpha.md")
	t.Setenv("AGENTSYNC_CONFIG_HOME", rootA)
	reportA := antigravitySync(t, antigravityGlobalConfig(t), Options{NoWatch: true, SkipMCP: true})
	requireAntigravityStatus(t, reportA.Results, destLink, "linked")
	requireAntigravityLink(t, destLink, sourceA)
	if !antigravityLedgerAt(rootA) || antigravityLedgerAt(fx.config) {
		t.Fatal("override ledger must live under A/state/antigravity-agents, not default")
	}
	t.Setenv("AGENTSYNC_CONFIG_HOME", rootB)
	antigravitySync(t, antigravityGlobalConfig(t), Options{NoWatch: true, SkipMCP: true})
	requireAntigravityLink(t, destLink, sourceA)
	if !antigravityLedgerAt(rootA) || antigravityLedgerAt(fx.config) {
		t.Fatal("empty root B must not move or delete A's ledger")
	}
	if err := os.Remove(sourceA); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENTSYNC_CONFIG_HOME", rootA)
	antigravitySync(t, antigravityGlobalConfig(t), Options{NoWatch: true, SkipMCP: true})
	if pathExists(destLink) || antigravityLedgerAt(fx.config) {
		t.Fatal("A's stale managed link must prune using A's ledger, never default")
	}
}

func TestAntigravityCustomAgentsWatchAddsWithoutMCPWrites(t *testing.T) {
	fx := newAntigravityFixture(t)
	configDir := filepath.Join(fx.gemini, "config")
	antigravityMkdir(t, configDir)
	baseSource := fx.agent(t, "base.md", "BASE\n")
	hardeningWrite(t, filepath.Join(fx.config, "mcp.json"), `{"mcpServers":{"probe":{"url":"https://example.com/mcp"}}}`+"\n")
	cfg := antigravityGlobalConfig(t)
	antigravitySync(t, cfg, Options{NoWatch: true})
	requireAntigravityLink(t, filepath.Join(fx.dest, "base.md"), baseSource)
	mcpTarget := filepath.Join(configDir, "mcp_config.json")
	sentinel := `{"mcpServers":{"sentinel":{"url":"https://sentinel.invalid/mcp"}}}` + "\n"
	hardeningWrite(t, mcpTarget, sentinel)
	configBefore := storageTestSnapshot(t, fx.config)
	before, err := watchSnapshotOf(cfg)
	if err != nil {
		t.Fatal(err)
	}
	assertStorageSnapshot(t, fx.config, configBefore)
	newSource := fx.agent(t, "new.md", "NEW\n")
	addedTree := storageTestSnapshot(t, fx.config)
	after, err := watchSnapshotOf(cfg)
	if err != nil {
		t.Fatal(err)
	}
	assertStorageSnapshot(t, fx.config, addedTree)
	if before.equal(after) || !watchSkipMCP(before, after) {
		t.Fatal("watch must detect custom agent addition without syncing MCP")
	}
	newDest := filepath.Join(fx.dest, "new.md")
	report := antigravitySync(t, cfg, Options{NoWatch: true, SkipMCP: watchSkipMCP(before, after)})
	requireAntigravityStatus(t, report.Results, newDest, "linked")
	requireAntigravityLink(t, newDest, newSource)
	assertStorageFile(t, mcpTarget, sentinel)
}
