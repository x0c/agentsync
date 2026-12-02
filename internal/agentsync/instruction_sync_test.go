package agentsync

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func reportHasBlocked(report RunReport) bool {
	for _, r := range report.Results {
		if r.Status == "blocked" {
			return true
		}
	}
	return false
}

func TestManagedRuntimeEditPropagatesToCanonicalAndOtherRuntimes(t *testing.T) {
	home, source, overlayDir := overlayFixture(t)
	piPath := filepath.Join(home, ".pi", "agent", "AGENTS.md")
	codexPath := filepath.Join(home, ".codex", "AGENTS.md")
	hardeningWrite(t, filepath.Join(overlayDir, "pi.md"), "PI_ONLY_RULE\n")
	cfg := Config{
		Source: source,
		Targets: []Target{
			overlayTarget(t, "pi", piPath),
			overlayTarget(t, "codex", codexPath),
		},
		InstructionOverlayDir: overlayDir,
	}
	if _, err := syncConfig(cfg, Options{}); err != nil {
		t.Fatal(err)
	}
	state, err := loadInstructionState(cfg, cfg.Targets[0])
	if err != nil || state == nil {
		t.Fatalf("missing initial baseline: %+v, %v", state, err)
	}
	body := hardeningRead(t, piPath)
	body = strings.Replace(body, "BASE_RULE", "BASE_RULE\nSHARED_FROM_PI", 1)
	hardeningWrite(t, piPath, body)

	report, err := syncConfig(cfg, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if got := hardeningRead(t, source); !strings.Contains(got, "SHARED_FROM_PI") || strings.Contains(got, "PI_ONLY_RULE") {
		t.Fatalf("Pi common edit did not reach only the canonical source: %q; report %+v", got, report.Results)
	}
	if got := hardeningRead(t, codexPath); !strings.Contains(got, "SHARED_FROM_PI") || strings.Contains(got, "PI_ONLY_RULE") {
		t.Fatalf("Pi common edit did not reach another runtime: %q", got)
	}
	if got := hardeningRead(t, piPath); !strings.Contains(got, "SHARED_FROM_PI") || !strings.Contains(got, "PI_ONLY_RULE") {
		t.Fatalf("Pi copy lost common or overlay content: %q", got)
	}
	if _, err := os.Stat(instructionStatePath(cfg, cfg.Targets[0])); err != nil {
		t.Fatalf("baseline not refreshed: %v", err)
	}
}

func TestManagedOverlayEditPropagatesOnlyToOverlayFile(t *testing.T) {
	home, source, overlayDir := overlayFixture(t)
	piPath := filepath.Join(home, ".pi", "agent", "AGENTS.md")
	codexPath := filepath.Join(home, ".codex", "AGENTS.md")
	piOverlay := filepath.Join(overlayDir, "pi.md")
	hardeningWrite(t, piOverlay, "PI_ONLY_RULE\n")
	cfg := Config{
		Source: source,
		Targets: []Target{
			overlayTarget(t, "pi", piPath),
			overlayTarget(t, "codex", codexPath),
		},
		InstructionOverlayDir: overlayDir,
	}
	if _, err := syncConfig(cfg, Options{}); err != nil {
		t.Fatal(err)
	}

	body := hardeningRead(t, piPath)
	body = strings.Replace(body, "PI_ONLY_RULE", "PI_ONLY_RULE\nPI_SECOND_RULE", 1)
	hardeningWrite(t, piPath, body)

	report, err := syncConfig(cfg, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if reportHasBlocked(report) {
		t.Fatalf("unexpected blocked report: %+v", report.Results)
	}
	if got := hardeningRead(t, piOverlay); !strings.Contains(got, "PI_SECOND_RULE") {
		t.Fatalf("overlay edit did not reach instructions/pi.md: %q", got)
	}
	if got := hardeningRead(t, source); strings.Contains(got, "PI_SECOND_RULE") || strings.Contains(got, "PI_ONLY_RULE") {
		t.Fatalf("overlay edit leaked into canonical source: %q", got)
	}
	if got := hardeningRead(t, codexPath); strings.Contains(got, "PI_SECOND_RULE") {
		t.Fatalf("overlay edit leaked into codex: %q", got)
	}
}

func TestManagedNonOverlappingConcurrentEditsMergeCleanly(t *testing.T) {
	home, source, overlayDir := overlayFixture(t)
	hardeningWrite(t, source, "LINE_1\nLINE_2\nLINE_3\nLINE_4\n")
	piPath := filepath.Join(home, ".pi", "agent", "AGENTS.md")
	hardeningWrite(t, filepath.Join(overlayDir, "pi.md"), "PI_ONLY_RULE\n")
	cfg := Config{
		Source:                source,
		Targets:               []Target{overlayTarget(t, "pi", piPath)},
		InstructionOverlayDir: overlayDir,
	}
	if _, err := syncConfig(cfg, Options{}); err != nil {
		t.Fatal(err)
	}

	// Edit top in canonical and bottom in Pi concurrently.
	hardeningWrite(t, source, "LINE_1_CANONICAL\nLINE_2\nLINE_3\nLINE_4\n")
	piBody := hardeningRead(t, piPath)
	piBody = strings.Replace(piBody, "LINE_4", "LINE_4_FROM_PI", 1)
	hardeningWrite(t, piPath, piBody)

	report, err := syncConfig(cfg, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if reportHasBlocked(report) {
		t.Fatalf("non-overlapping concurrent edits should merge cleanly: %+v", report.Results)
	}
	gotSource := hardeningRead(t, source)
	if !strings.Contains(gotSource, "LINE_1_CANONICAL") || !strings.Contains(gotSource, "LINE_4_FROM_PI") {
		t.Fatalf("merged canonical source missing one side: %q", gotSource)
	}
	gotPi := hardeningRead(t, piPath)
	if !strings.Contains(gotPi, "LINE_1_CANONICAL") || !strings.Contains(gotPi, "LINE_4_FROM_PI") || !strings.Contains(gotPi, "PI_ONLY_RULE") {
		t.Fatalf("merged Pi target missing content: %q", gotPi)
	}
}

func TestManagedOverlappingConflictBlocksWithoutOverwritingAndAdoptResolves(t *testing.T) {
	home, source, overlayDir := overlayFixture(t)
	hardeningWrite(t, source, "SHARED_LINE\n")
	piPath := filepath.Join(home, ".pi", "agent", "AGENTS.md")
	hardeningWrite(t, filepath.Join(overlayDir, "pi.md"), "PI_ONLY_RULE\n")
	cfg := Config{
		Source:                source,
		Targets:               []Target{overlayTarget(t, "pi", piPath)},
		InstructionOverlayDir: overlayDir,
	}
	if _, err := syncConfig(cfg, Options{}); err != nil {
		t.Fatal(err)
	}

	hardeningWrite(t, source, "SHARED_CANONICAL\n")
	piBody := strings.Replace(hardeningRead(t, piPath), "SHARED_LINE", "SHARED_PI", 1)
	hardeningWrite(t, piPath, piBody)

	report, err := syncConfig(cfg, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !reportHasBlocked(report) {
		t.Fatalf("overlapping edits should block: %+v", report.Results)
	}
	if report.MergeDraft == "" {
		t.Fatalf("conflict report missing merge draft path: %+v", report)
	}
	draft := hardeningRead(t, report.MergeDraft)
	if !strings.Contains(draft, "SHARED_CANONICAL") || !strings.Contains(draft, "SHARED_PI") {
		t.Fatalf("merge draft does not preserve both sides: %q", draft)
	}
	// Neither canonical nor Pi should have been overwritten.
	if got := hardeningRead(t, source); got != "SHARED_CANONICAL\n" {
		t.Fatalf("canonical was modified on conflict: %q", got)
	}
	if got := hardeningRead(t, piPath); !strings.Contains(got, "SHARED_PI") {
		t.Fatalf("Pi copy was overwritten on conflict: %q", got)
	}

	// Adopting a reviewed draft resolves the conflict and refreshes baselines.
	resolved := filepath.Join(home, "resolved.md")
	hardeningWrite(t, resolved, "SHARED_RESOLVED\n")
	if _, err := adoptDraft(cfg.Source, resolved, false); err != nil {
		t.Fatal(err)
	}
	adoptReport, err := syncConfig(cfg, Options{Adopt: resolved})
	if err != nil {
		t.Fatal(err)
	}
	if reportHasBlocked(adoptReport) {
		t.Fatalf("adopt should resolve conflict: %+v", adoptReport.Results)
	}
	if got := hardeningRead(t, piPath); !strings.Contains(got, "SHARED_RESOLVED") || !strings.Contains(got, "PI_ONLY_RULE") {
		t.Fatalf("Pi copy not updated after adopt: %q", got)
	}
}

func TestManagedMissingBaselineWithDivergenceBlocksWithBothSides(t *testing.T) {
	home, source, overlayDir := overlayFixture(t)
	piPath := filepath.Join(home, ".pi", "agent", "AGENTS.md")
	hardeningWrite(t, filepath.Join(overlayDir, "pi.md"), "PI_ONLY_RULE\n")
	cfg := Config{
		Source:                source,
		Targets:               []Target{overlayTarget(t, "pi", piPath)},
		InstructionOverlayDir: overlayDir,
	}
	if _, err := syncConfig(cfg, Options{}); err != nil {
		t.Fatal(err)
	}
	// Remove baseline to simulate upgrading with an already-diverged managed copy.
	if err := os.Remove(instructionStatePath(cfg, cfg.Targets[0])); err != nil {
		t.Fatal(err)
	}
	hardeningWrite(t, piPath, strings.Replace(hardeningRead(t, piPath), "BASE_RULE", "PI_UNTRACKED_EDIT", 1))

	report, err := syncConfig(cfg, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !reportHasBlocked(report) || report.MergeDraft == "" {
		t.Fatalf("missing baseline with diverged copy should block with merge draft: %+v", report)
	}
	draft := hardeningRead(t, report.MergeDraft)
	if !strings.Contains(draft, "BASE_RULE") || !strings.Contains(draft, "PI_UNTRACKED_EDIT") {
		t.Fatalf("missing-baseline draft should preserve both sides: %q", draft)
	}
}

func TestWatchReconcilesDirectManagedRuntimeEdit(t *testing.T) {
	home := hardeningHome(t)
	oldPoll, oldDebounce, oldSettle := watchPollInterval, watchDebounce, watchDetectSettle
	watchPollInterval, watchDebounce, watchDetectSettle = 5*time.Millisecond, 5*time.Millisecond, 5*time.Millisecond
	t.Cleanup(func() { watchPollInterval, watchDebounce, watchDetectSettle = oldPoll, oldDebounce, oldSettle })

	cfg, err := defaultGlobalConfig()
	if err != nil {
		t.Fatal(err)
	}
	hardeningWrite(t, cfg.Source, "BASE_RULE\n")
	hardeningWrite(t, cfg.MCPSource, `{"mcpServers":{}}`)
	hardeningWrite(t, filepath.Join(cfg.InstructionOverlayDir, "pi.md"), "PI_ONLY_RULE\n")
	piPath := filepath.Join(home, ".pi", "agent", "AGENTS.md")
	codexPath := filepath.Join(home, ".codex", "AGENTS.md")
	if err := os.MkdirAll(filepath.Dir(piPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(codexPath), 0o755); err != nil {
		t.Fatal(err)
	}

	watchLog := filepath.Join(home, "watch.log")
	stderr, err := os.Create(watchLog)
	if err != nil {
		t.Fatal(err)
	}
	previousStderr := os.Stderr
	os.Stderr = stderr
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- watchLoop(ctx, Options{Watch: true}) }()
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("watch loop error: %v", err)
			}
		case <-time.After(5 * time.Second):
			t.Error("watch did not stop after cancellation")
		}
		os.Stderr = previousStderr
		if err := stderr.Close(); err != nil {
			t.Error(err)
		}
	})

	waitInstruction(t, piPath, "PI_ONLY_RULE")
	waitInstruction(t, codexPath, "BASE_RULE")

	// Direct edit to Pi's managed copy should wake the watcher and propagate.
	piBody := hardeningRead(t, piPath)
	hardeningWrite(t, piPath, strings.Replace(piBody, "BASE_RULE", "BASE_RULE\nWATCH_EDITED_IN_PI", 1))
	waitInstruction(t, cfg.Source, "WATCH_EDITED_IN_PI")
	waitInstruction(t, codexPath, "WATCH_EDITED_IN_PI")
	if strings.Contains(hardeningRead(t, cfg.Source), "PI_ONLY_RULE") {
		t.Fatalf("Pi overlay leaked into canonical source during watch")
	}
}
