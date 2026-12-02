package agentsync

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const instructionStateVersion = 1

// instructionState is the exact logical body last delivered to one managed
// target. It lives outside instruction files and therefore outside Agent context.
type instructionState struct {
	Version  int    `json:"version"`
	Target   string `json:"target"`
	Runtime  string `json:"runtime,omitempty"`
	Parts    int    `json:"parts,omitempty"`
	Rendered string `json:"rendered"`
}

type instructionObservation struct {
	target   Target
	state    *instructionState
	current  string
	expected string
	parts    int
}

type instructionSections struct {
	common  string
	overlay string
}

func instructionStateRoot(cfg Config) string {
	if cfg.InstructionStateDir != "" {
		return cfg.InstructionStateDir
	}
	// Small isolated tests historically construct Config directly. Global mode
	// always has an overlay directory; repository and batch modes do not.
	if cfg.InstructionOverlayDir != "" {
		return filepath.Join(filepath.Dir(cfg.Source), "state", "instructions")
	}
	return ""
}

func instructionStatePath(cfg Config, target Target) string {
	sum := sha256.Sum256([]byte(target.Path))
	return filepath.Join(instructionStateRoot(cfg), hex.EncodeToString(sum[:])+".json")
}

func loadInstructionState(cfg Config, target Target) (*instructionState, error) {
	if instructionStateRoot(cfg) == "" {
		return nil, nil
	}
	data, err := os.ReadFile(instructionStatePath(cfg, target))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var state instructionState
	if err := json.Unmarshal(data, &state); err != nil {
		return nil, fmt.Errorf("invalid instruction state for %s: %w", target.Path, err)
	}
	if state.Version != instructionStateVersion || state.Target != target.Path {
		return nil, fmt.Errorf("incompatible instruction state for %s", target.Path)
	}
	return &state, nil
}

func (s instructionState) logicalParts() int {
	if s.Parts > 0 {
		return s.Parts
	}
	return 1
}

// readManagedInstructionLogical strips generated envelopes and joins split
// Antigravity parts. The returned body is suitable for three-way reconciliation.
func readManagedInstructionLogical(target Target) (string, int, bool, error) {
	if target.Detect != "" && !pathExists(target.Detect) {
		return "", 0, false, nil
	}
	info, err := os.Lstat(target.Path)
	primaryExists := err == nil
	if err != nil && !os.IsNotExist(err) {
		return "", 0, false, err
	}
	partPaths := []string{}
	if target.Mode == "antigravity" {
		partPaths, err = listAntigravityPartFiles(antigravityRulesDir(target.Path))
		if err != nil {
			return "", 0, false, err
		}
		// Unmarked leftovers are user content for the normal preservation/prune
		// path, not a baseline for importing canonical instructions.
		managedParts := make([]string, 0, len(partPaths))
		for _, path := range partPaths {
			if isManagedAgentsyncFile(path) {
				managedParts = append(managedParts, path)
			}
		}
		partPaths = managedParts
	}
	if !primaryExists && len(partPaths) == 0 {
		return "", 0, false, nil
	}
	if primaryExists && isManagedLink(info) {
		if len(partPaths) != 0 {
			return "", 0, true, fmt.Errorf("linked Antigravity primary has leftover split parts")
		}
		return "", 0, false, nil
	}
	managed := primaryExists && info.Mode().IsRegular() && isManagedAgentsyncFile(target.Path)
	if len(partPaths) == 0 && !managed {
		return "", 0, false, nil
	}
	if !managed {
		return "", 0, true, fmt.Errorf("antigravity split primary is missing or unmanaged: %s", target.Path)
	}
	body, err := readPayload(target.Path)
	if err != nil {
		return "", 0, true, err
	}
	logical := string(body)
	for i, path := range partPaths {
		want := antigravityPartPath(antigravityRulesDir(target.Path), i+2)
		if path != want || !isManagedAgentsyncFile(path) {
			return "", 0, true, fmt.Errorf("antigravity split parts are missing, renumbered, or unmanaged at %s", want)
		}
		part, err := readPayload(path)
		if err != nil {
			return "", 0, true, err
		}
		logical += string(part)
	}
	return logical, len(partPaths) + 1, true, nil
}

func expectedInstructionLogical(source string, target Target, render instructionRender) (string, int, error) {
	payload, err := render.body(source)
	if err != nil {
		return "", 0, err
	}
	if target.Mode != "antigravity" || len(payload) <= antigravityMaxChunkBytes {
		return string(payload), 1, nil
	}
	chunks := splitAntigravityRules(render.Runtime, payload, antigravityMaxChunkBytes)
	var b strings.Builder
	for _, chunk := range chunks {
		b.WriteString(chunk)
		if !strings.HasSuffix(chunk, "\n") {
			b.WriteByte('\n')
		}
	}
	return b.String(), len(chunks), nil
}

func splitInstructionSections(body, runtime string) (instructionSections, error) {
	if runtime == "" {
		if strings.Contains(body, overlayBeginPrefix) {
			return instructionSections{}, fmt.Errorf("unexpected generated overlay without a runtime")
		}
		return instructionSections{common: body}, nil
	}
	beginMarker := overlayBeginPrefix + runtime + overlayBeginSuffix
	if strings.Count(body, overlayBeginPrefix) != 1 || strings.Count(body, beginMarker) != 1 {
		return instructionSections{}, fmt.Errorf("generated %s overlay begin marker is missing or ambiguous", runtime)
	}
	begin := strings.Index(body, beginMarker)
	relEnd := strings.Index(body[begin+len(beginMarker):], overlayEndTag)
	if relEnd < 0 || strings.Count(body, overlayEndTag) != 1 {
		return instructionSections{}, fmt.Errorf("generated %s overlay end marker is missing or ambiguous", runtime)
	}
	end := begin + len(beginMarker) + relEnd
	return instructionSections{
		common:  stripOverlayBlocks(body),
		overlay: body[begin+len(beginMarker) : end],
	}, nil
}

func observeManagedInstruction(cfg Config, source string, target Target, overlays map[string]string) (*instructionObservation, error) {
	if instructionStateRoot(cfg) == "" {
		return nil, nil
	}
	current, parts, managed, err := readManagedInstructionLogical(target)
	if err != nil || !managed {
		return nil, err
	}
	state, err := loadInstructionState(cfg, target)
	if err != nil {
		return nil, err
	}
	render := newInstructionRender(target, overlays)
	expected, expectedParts, err := expectedInstructionLogical(source, target, render)
	if err != nil {
		return nil, err
	}
	observation := &instructionObservation{target: target, state: state, current: current, expected: expected, parts: parts}
	if state == nil && current != expected {
		return observation, fmt.Errorf("managed instruction copy has no last-sync baseline: %s", target.Path)
	}
	if state != nil && parts != state.logicalParts() && current != expected {
		return observation, fmt.Errorf("managed instruction split structure changed from %d to %d parts: %s", state.logicalParts(), parts, target.Path)
	}
	_ = expectedParts
	return observation, nil
}

func (o instructionObservation) dirty() bool {
	if o.state == nil {
		return false
	}
	// Matching the current render means another successful sync already updated
	// the output; only its state file is stale.
	return o.current != o.state.Rendered && o.current != o.expected
}

// reconcileManagedInstructions imports direct edits from every dirty managed
// target before any target is rendered. It returns false after recording a
// conflict; no canonical or overlay content is written in that case.
func reconcileManagedInstructions(cfg Config, overlays map[string]string, report *RunReport) (bool, error) {
	if instructionStateRoot(cfg) == "" {
		return true, nil
	}
	sourceData, err := os.ReadFile(cfg.Source)
	if err != nil {
		return false, err
	}
	sourceText := string(sourceData)
	observations := []*instructionObservation{}
	var observationErr error
	var failedTarget Target
	var failedObservation *instructionObservation
	for _, target := range cfg.Targets {
		observation, err := observeManagedInstruction(cfg, cfg.Source, target, overlays)
		if err != nil {
			observationErr = err
			failedTarget = target
			failedObservation = observation
			break
		}
		if observation != nil {
			observations = append(observations, observation)
		}
	}
	if observationErr != nil {
		draft := sourceText
		if failedObservation != nil && failedObservation.current != "" {
			otherCommon := stripOverlayBlocks(failedObservation.current)
			if otherCommon != sourceText {
				merged, _ := mergeText("", sourceText, otherCommon, "canonical", failedTarget.Name)
				draft = merged
			}
		}
		return recordInstructionConflict(cfg, failedTarget, sourceText, draft, observationErr.Error(), report)
	}

	newOverlays := map[string]string{}
	for _, observation := range observations {
		if !observation.dirty() {
			continue
		}
		target := observation.target
		baseline, err := splitInstructionSections(observation.state.Rendered, observation.state.Runtime)
		if err != nil {
			return recordInstructionConflict(cfg, target, sourceText, observation.current, err.Error(), report)
		}
		current, err := splitInstructionSections(observation.current, observation.state.Runtime)
		if err != nil {
			return recordInstructionConflict(cfg, target, sourceText, observation.current, err.Error(), report)
		}
		merged, clean := mergeText(baseline.common, sourceText, current.common, "canonical", target.Name)
		if !clean {
			return recordInstructionConflict(cfg, target, merged, merged, "concurrent canonical and runtime edits overlap", report)
		}
		sourceText = merged

		if observation.state.Runtime != "" {
			key := strings.ToLower(target.Name)
			fragment := overlays[key]
			if previous, ok := newOverlays[key]; ok {
				fragment = previous
			}
			mergedOverlay, clean := mergeText(
				normalizeOverlayText(baseline.overlay),
				normalizeOverlayText(fragment),
				normalizeOverlayText(current.overlay),
				"instructions/"+key+".md",
				target.Name,
			)
			if !clean {
				return recordOverlayConflict(cfg, target, mergedOverlay, report)
			}
			newOverlays[key] = strings.TrimSpace(mergedOverlay)
		}
	}

	for key, fragment := range newOverlays {
		if fragment == overlays[key] {
			continue
		}
		path := filepath.Join(cfg.InstructionOverlayDir, key+overlayFileSuffix)
		backup, err := backupFile(path)
		if err != nil {
			return false, err
		}
		if backup != "" {
			report.Backups = append(report.Backups, backup)
		}
		if err := writeFileAtomic(path, []byte(normalizeOverlayText(fragment)), 0o644); err != nil {
			return false, err
		}
		if fragment == "" {
			delete(overlays, key)
		} else {
			overlays[key] = fragment
		}
		report.Results = append(report.Results, TargetResult{Path: path, Status: "merged", Detail: "runtime overlay edits imported"})
	}
	if sourceText != string(sourceData) {
		backup, err := backupFile(cfg.Source)
		if err != nil {
			return false, err
		}
		if backup != "" {
			report.Backups = append(report.Backups, backup)
		}
		perm := os.FileMode(0o644)
		if info, err := os.Stat(cfg.Source); err == nil {
			perm = info.Mode().Perm()
		}
		if err := writeFileAtomic(cfg.Source, []byte(sourceText), perm); err != nil {
			return false, err
		}
		report.Results = append(report.Results, TargetResult{Path: cfg.Source, Status: "merged", Detail: "managed runtime edits imported"})
	}
	return true, nil
}

func normalizeOverlayText(s string) string {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return ""
	}
	return trimmed + "\n"
}

func recordInstructionConflict(cfg Config, target Target, canonical, draft, reason string, report *RunReport) (bool, error) {
	path, err := writeInstructionConflictDraft(cfg, target, draft)
	if err != nil {
		return false, err
	}
	report.MergeDraft = path
	report.Results = append(report.Results, TargetResult{Path: target.Path, Status: "blocked", Detail: reason + "; review merge draft: " + path})
	_ = canonical
	return false, nil
}

func recordOverlayConflict(cfg Config, target Target, draft string, report *RunReport) (bool, error) {
	path, err := writeInstructionConflictDraft(cfg, target, draft)
	if err != nil {
		return false, err
	}
	report.Results = append(report.Results, TargetResult{Path: target.Path, Status: "blocked", Detail: "concurrent overlay edits overlap; resolve " + filepath.Join(cfg.InstructionOverlayDir, strings.ToLower(target.Name)+overlayFileSuffix) + " using " + path})
	return false, nil
}

func writeInstructionConflictDraft(cfg Config, target Target, body string) (string, error) {
	dir := filepath.Join(filepath.Dir(cfg.Source), "merge-drafts")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	name := fmt.Sprintf("%s-%s.md", sanitizePath(target.Name), time.Now().UTC().Format("20060102-150405.000000000"))
	path := filepath.Join(dir, name)
	if err := writeNewBackupFile(path, []byte(body), 0o600); err != nil {
		return "", err
	}
	return path, nil
}

// refreshInstructionState records only successfully delivered outputs. Aliases
// need no independent baseline and have any obsolete managed state removed.
func refreshInstructionState(cfg Config, target Target) error {
	if instructionStateRoot(cfg) == "" || (target.Detect != "" && !pathExists(target.Detect)) {
		return nil
	}
	logical, parts, managed, err := readManagedInstructionLogical(target)
	if err != nil {
		return err
	}
	path := instructionStatePath(cfg, target)
	if !managed {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	state := instructionState{
		Version:  instructionStateVersion,
		Target:   target.Path,
		Runtime:  managedCopyOverlay(target.Path),
		Parts:    parts,
		Rendered: logical,
	}
	data, err := json.Marshal(state)
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return writeFileAtomic(path, data, 0o600)
}
