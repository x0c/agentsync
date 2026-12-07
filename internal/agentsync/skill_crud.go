package agentsync

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// ErrNotFound indicates a requested canonical skill or MCP server does not exist.
var ErrNotFound = errors.New("not found")

// SkillListOptions filters canonical skills returned by ListSkills.
type SkillListOptions struct {
	Runtime string
	Owner   string
	Query   string
}

// SkillListReport is the structured result returned by ListSkills.
type SkillListReport struct {
	ConfigRoot string         `json:"configRoot"`
	SkillsDir  string         `json:"skillsDir"`
	Total      int            `json:"total"`
	Skills     []SkillInspect `json:"skills"`
}

// SkillDetail is the full inspection payload for a single canonical skill.
type SkillDetail struct {
	SkillInspect
	Files   []string `json:"files"`
	Content string   `json:"content"`
}

// SkillPutOptions configures creating or updating a canonical skill.
type SkillPutOptions struct {
	Name      string
	SourceDir string
	Content   []byte
	HasInline bool
	Check     bool
	Sync      bool
}

// SkillWriteReport is the structured result returned by PutSkill.
type SkillWriteReport struct {
	OK          bool     `json:"ok"`
	Action      string   `json:"action"` // "create" or "update"
	Name        string   `json:"name"`
	DirPath     string   `json:"dirPath"`
	Check       bool     `json:"check"`
	BackupStamp string   `json:"backupStamp,omitempty"`
	Files       []string `json:"files,omitempty"`
	Synced      bool     `json:"synced"`
}

// SkillDeleteOptions configures deleting a canonical skill.
type SkillDeleteOptions struct {
	Check bool
	Sync  bool
}

// SkillDeleteReport is the structured result returned by DeleteSkill.
type SkillDeleteReport struct {
	OK            bool   `json:"ok"`
	Action        string `json:"action"`
	Name          string `json:"name"`
	DirPath       string `json:"dirPath"`
	ManagedOwner  string `json:"managedOwner,omitempty"`
	Check         bool   `json:"check"`
	BackupStamp   string `json:"backupStamp,omitempty"`
	PolicyUpdated bool   `json:"policyUpdated"`
	Synced        bool   `json:"synced"`
}

// ValidateSkillName validates a canonical skill folder name.
func ValidateSkillName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return "", fmt.Errorf("skill name is required")
	}
	if name == "." || name == ".." || strings.HasPrefix(name, ".") {
		return "", fmt.Errorf("invalid skill name %q: must not start with '.'", raw)
	}
	if strings.ContainsAny(name, `/\`) || strings.Contains(name, "..") {
		return "", fmt.Errorf("invalid skill name %q: must not contain path separators", raw)
	}
	for _, r := range name {
		if r <= 0x1f || r == 0x7f || r == ' ' || r == '\t' {
			return "", fmt.Errorf("invalid skill name %q: must not contain whitespace or control characters", raw)
		}
	}
	return name, nil
}

func collectCanonicalSkills(cfg Config, policy SyncPolicy) ([]SkillInspect, error) {
	managedOwners := map[string]string{}
	if manifest, _, err := loadManagedSkillsManifest(); err == nil {
		for _, rec := range manifest.Entries {
			managedOwners[strings.ToLower(rec.Skill)] = rec.Owner
		}
	}
	canonicalSkills, err := discoverSkills(cfg.SkillSource, true)
	if err != nil {
		return nil, err
	}
	skillNames := sortedSkillNames(canonicalSkills)
	installedSkillRuntimes := []string{}
	for _, st := range cfg.SkillTargets {
		if st.Detect == "" || pathExists(st.Detect) {
			installedSkillRuntimes = append(installedSkillRuntimes, st.Name)
		}
	}
	out := make([]SkillInspect, 0, len(skillNames))
	for _, name := range skillNames {
		dir := canonicalSkills[name]
		skillFile := filepath.Join(dir, "SKILL.md")
		fmName, desc, totalBytes := inspectSkillFile(skillFile)
		var denied []string
		for _, rtName := range installedSkillRuntimes {
			if !nameAllowed(name, policy.Skills, rtName) {
				denied = append(denied, rtName)
			}
		}
		out = append(out, SkillInspect{
			Name:              name,
			DirPath:           dir,
			SkillFilePath:     skillFile,
			FrontmatterName:   fmName,
			Description:       desc,
			DescriptionBytes:  len(desc),
			DescriptionTokens: estimateTokens(name + " " + desc),
			TotalBytes:        totalBytes,
			HasReferences:     pathExists(filepath.Join(dir, "references")),
			HasScripts:        pathExists(filepath.Join(dir, "scripts")),
			HasAssets:         pathExists(filepath.Join(dir, "assets")),
			ManagedOwner:      managedOwners[strings.ToLower(name)],
			DeniedRuntimes:    denied,
		})
	}
	return out, nil
}

// ListSkills reads canonical skills from ~/.config/agentsync/skills and applies optional filters.
func ListSkills(opts SkillListOptions) (SkillListReport, error) {
	root, err := configRoot()
	if err != nil {
		return SkillListReport{}, err
	}
	cfg, err := defaultGlobalConfig()
	if err != nil {
		return SkillListReport{}, err
	}
	policy, err := loadSyncPolicy(cfg.PolicyPath)
	if err != nil {
		return SkillListReport{}, err
	}
	all, err := collectCanonicalSkills(cfg, policy)
	if err != nil {
		return SkillListReport{}, err
	}

	rtFilter := strings.TrimSpace(opts.Runtime)
	ownerFilter := strings.TrimSpace(opts.Owner)
	qFilter := strings.ToLower(strings.TrimSpace(opts.Query))

	filtered := make([]SkillInspect, 0, len(all))
	for _, sk := range all {
		if rtFilter != "" && !nameAllowed(sk.Name, policy.Skills, rtFilter) {
			continue
		}
		if ownerFilter != "" && !strings.EqualFold(sk.ManagedOwner, ownerFilter) {
			continue
		}
		if qFilter != "" {
			if !strings.Contains(strings.ToLower(sk.Name), qFilter) &&
				!strings.Contains(strings.ToLower(sk.Description), qFilter) &&
				!strings.Contains(strings.ToLower(sk.ManagedOwner), qFilter) {
				continue
			}
		}
		filtered = append(filtered, sk)
	}

	return SkillListReport{
		ConfigRoot: root,
		SkillsDir:  cfg.SkillSource,
		Total:      len(filtered),
		Skills:     filtered,
	}, nil
}

func listRelativeFiles(dir string) []string {
	var files []string
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if p != dir && (strings.HasPrefix(d.Name(), ".") || d.Name() == "__pycache__" || d.Name() == "node_modules") {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasPrefix(d.Name(), ".") {
			return nil
		}
		if rel, err := filepath.Rel(dir, p); err == nil {
			files = append(files, filepath.ToSlash(rel))
		}
		return nil
	})
	sort.Strings(files)
	return files
}

// GetSkill returns metadata, file inventory, and SKILL.md content for one canonical skill.
func GetSkill(rawName string) (SkillDetail, error) {
	name, err := ValidateSkillName(rawName)
	if err != nil {
		return SkillDetail{}, err
	}
	cfg, err := defaultGlobalConfig()
	if err != nil {
		return SkillDetail{}, err
	}
	policy, err := loadSyncPolicy(cfg.PolicyPath)
	if err != nil {
		return SkillDetail{}, err
	}
	all, err := collectCanonicalSkills(cfg, policy)
	if err != nil {
		return SkillDetail{}, err
	}
	var matched *SkillInspect
	for i := range all {
		if all[i].Name == name {
			matched = &all[i]
			break
		}
	}
	if matched == nil {
		return SkillDetail{}, fmt.Errorf("skill %q %w in %s", name, ErrNotFound, cfg.SkillSource)
	}
	data, err := os.ReadFile(matched.SkillFilePath)
	if err != nil {
		return SkillDetail{}, fmt.Errorf("read %s: %w", matched.SkillFilePath, err)
	}
	return SkillDetail{
		SkillInspect: *matched,
		Files:        listRelativeFiles(matched.DirPath),
		Content:      string(data),
	}, nil
}

// PutSkill creates or updates a canonical skill from a source directory or SKILL.md content.
func PutSkill(opts SkillPutOptions) (report SkillWriteReport, runErr error) {
	name, err := ValidateSkillName(opts.Name)
	if err != nil {
		return SkillWriteReport{}, err
	}
	srcDir := strings.TrimSpace(opts.SourceDir)
	if srcDir == "" && !opts.HasInline {
		return SkillWriteReport{}, fmt.Errorf("specify either a source directory (--from) or SKILL.md content (--file/--stdin)")
	}
	if srcDir != "" && opts.HasInline {
		return SkillWriteReport{}, fmt.Errorf("specify either --from or --file/--stdin, not both")
	}

	var expandedSrc string
	if srcDir != "" {
		expandedSrc, err = expandPath(srcDir)
		if err != nil {
			return SkillWriteReport{}, err
		}
		info, err := os.Stat(expandedSrc)
		if err != nil {
			return SkillWriteReport{}, fmt.Errorf("source directory %s: %w", expandedSrc, err)
		}
		if !info.IsDir() {
			return SkillWriteReport{}, fmt.Errorf("source %s is not a directory", expandedSrc)
		}
		skillDoc := filepath.Join(expandedSrc, "SKILL.md")
		if _, err := os.Stat(skillDoc); err != nil {
			return SkillWriteReport{}, fmt.Errorf("source directory %s must contain SKILL.md", expandedSrc)
		}
	} else {
		if len(strings.TrimSpace(string(opts.Content))) == 0 {
			return SkillWriteReport{}, fmt.Errorf("SKILL.md content must not be empty")
		}
	}

	cfg, err := defaultGlobalConfig()
	if err != nil {
		return SkillWriteReport{}, err
	}
	destDir := filepath.Join(cfg.SkillSource, name)
	exists := pathExists(destDir)
	action := "create"
	if exists {
		action = "update"
	}

	if expandedSrc != "" && samePath(expandedSrc, destDir) {
		return SkillWriteReport{}, fmt.Errorf("source directory %s is already the canonical skill directory", expandedSrc)
	}

	report = SkillWriteReport{
		OK:      true,
		Action:  action,
		Name:    name,
		DirPath: destDir,
		Check:   opts.Check,
	}
	if expandedSrc != "" {
		report.Files = listRelativeFiles(expandedSrc)
	} else {
		report.Files = []string{"SKILL.md"}
	}
	if opts.Check {
		return report, nil
	}

	if err := os.MkdirAll(cfg.SkillSource, 0o755); err != nil {
		return SkillWriteReport{}, err
	}

	if exists {
		stamp, err := beginBackupSession()
		if err != nil {
			return SkillWriteReport{}, err
		}
		backupErr := func() error {
			_, bErr := backupAny(destDir)
			return bErr
		}()
		endErr := endBackupSession()
		if backupErr != nil {
			return SkillWriteReport{}, fmt.Errorf("backup existing skill %q: %w", name, errors.Join(backupErr, endErr))
		}
		if endErr != nil {
			return SkillWriteReport{}, endErr
		}
		report.BackupStamp = stamp
	}

	if expandedSrc != "" {
		if exists {
			if err := os.RemoveAll(destDir); err != nil {
				return SkillWriteReport{}, fmt.Errorf("replace skill %q: %w", name, err)
			}
		}
		if err := copyDir(expandedSrc, destDir); err != nil {
			return SkillWriteReport{}, fmt.Errorf("copy skill %q: %w", name, err)
		}
	} else {
		if err := os.MkdirAll(destDir, 0o755); err != nil {
			return SkillWriteReport{}, err
		}
		if err := writeFileAtomic(filepath.Join(destDir, "SKILL.md"), opts.Content, 0o644); err != nil {
			return SkillWriteReport{}, fmt.Errorf("write SKILL.md for %q: %w", name, err)
		}
	}
	report.Files = listRelativeFiles(destDir)

	if opts.Sync {
		if _, err := RunSyncReport(Options{NoWatch: true}); err != nil {
			return report, fmt.Errorf("skill saved, but sync failed: %w", err)
		}
		report.Synced = true
	}
	return report, nil
}

// DeleteSkill backs up and deletes a canonical skill, pruning stale policy and manifest entries.
func DeleteSkill(rawName string, opts SkillDeleteOptions) (SkillDeleteReport, error) {
	name, err := ValidateSkillName(rawName)
	if err != nil {
		return SkillDeleteReport{}, err
	}
	cfg, err := defaultGlobalConfig()
	if err != nil {
		return SkillDeleteReport{}, err
	}
	canonicalSkills, err := discoverSkills(cfg.SkillSource, true)
	if err != nil {
		return SkillDeleteReport{}, err
	}
	skillDir, ok := canonicalSkills[name]
	if !ok {
		return SkillDeleteReport{}, fmt.Errorf("skill %q %w in %s", name, ErrNotFound, cfg.SkillSource)
	}
	// Always target the canonical entry under cfg.SkillSource (even if symlinked).
	canonicalEntry := filepath.Join(cfg.SkillSource, name)

	var managedOwner string
	manifest, manifestPath, manifestErr := loadManagedSkillsManifest()
	if manifestErr == nil {
		for _, rec := range manifest.Entries {
			if strings.EqualFold(rec.Skill, name) {
				managedOwner = rec.Owner
				break
			}
		}
	}

	policy, err := loadSyncPolicy(cfg.PolicyPath)
	if err != nil {
		return SkillDeleteReport{}, err
	}
	policyCopy := cloneSyncPolicy(policy)
	policyWillChange := removeNameFromResourcePolicy(&policyCopy.Skills, name)

	report := SkillDeleteReport{
		OK:            true,
		Action:        "delete",
		Name:          name,
		DirPath:       skillDir,
		ManagedOwner:  managedOwner,
		Check:         opts.Check,
		PolicyUpdated: policyWillChange,
	}
	if opts.Check {
		return report, nil
	}

	stamp, err := beginBackupSession()
	if err != nil {
		return SkillDeleteReport{}, err
	}
	var backupErr error
	if _, bErr := backupAny(canonicalEntry); bErr != nil {
		backupErr = bErr
	}
	if backupErr == nil && policyWillChange && pathExists(cfg.PolicyPath) {
		if _, bErr := backupFile(cfg.PolicyPath); bErr != nil {
			backupErr = bErr
		}
	}
	endErr := endBackupSession()
	if backupErr != nil {
		return SkillDeleteReport{}, fmt.Errorf("backup skill %q before delete: %w", name, errors.Join(backupErr, endErr))
	}
	if endErr != nil {
		return SkillDeleteReport{}, endErr
	}
	report.BackupStamp = stamp

	if info, lerr := os.Lstat(canonicalEntry); lerr == nil && info.Mode()&os.ModeSymlink != 0 {
		if err := os.Remove(canonicalEntry); err != nil {
			return SkillDeleteReport{}, fmt.Errorf("delete skill %q: %w", name, err)
		}
	} else if err := os.RemoveAll(canonicalEntry); err != nil {
		return SkillDeleteReport{}, fmt.Errorf("delete skill %q: %w", name, err)
	}

	if policyWillChange {
		if err := SaveSyncPolicy(policyCopy); err != nil {
			return SkillDeleteReport{}, fmt.Errorf("prune sync-policy.json for skill %q: %w", name, err)
		}
	}

	if manifestErr == nil && len(manifest.Entries) > 0 {
		removedManifest := false
		for k, rec := range manifest.Entries {
			if strings.EqualFold(rec.Skill, name) && (samePath(k, canonicalEntry) || samePath(k, skillDir)) {
				delete(manifest.Entries, k)
				removedManifest = true
			}
		}
		if removedManifest {
			_ = saveManagedSkillsManifest(manifestPath, manifest)
		}
	}

	if opts.Sync {
		if _, err := RunSyncReport(Options{NoWatch: true}); err != nil {
			return report, fmt.Errorf("skill deleted (backup %s), but sync failed: %w", stamp, err)
		}
		report.Synced = true
	}
	return report, nil
}

func cloneSyncPolicy(pol SyncPolicy) SyncPolicy {
	out := SyncPolicy{
		Version: pol.Version,
		PiMCP:   pol.PiMCP,
		MCP:     cloneResourcePolicy(pol.MCP),
		Skills:  cloneResourcePolicy(pol.Skills),
	}
	return out
}

func cloneResourcePolicy(rp ResourcePolicy) ResourcePolicy {
	out := ResourcePolicy{
		Default: rp.Default,
	}
	if len(rp.Targets) > 0 {
		out.Targets = make(policyTargets, len(rp.Targets))
		for k, v := range rp.Targets {
			out.Targets[k] = TargetPolicy{
				Allow: append([]string(nil), v.Allow...),
				Deny:  append([]string(nil), v.Deny...),
			}
		}
	}
	return out
}

func removeNameFromResourcePolicy(rp *ResourcePolicy, name string) bool {
	if rp == nil || len(rp.Targets) == 0 {
		return false
	}
	changed := false
	for target, tp := range rp.Targets {
		newAllow := filterOutCaseInsensitive(tp.Allow, name)
		newDeny := filterOutCaseInsensitive(tp.Deny, name)
		if len(newAllow) != len(tp.Allow) || len(newDeny) != len(tp.Deny) {
			changed = true
			if len(newAllow) == 0 && len(newDeny) == 0 {
				delete(rp.Targets, target)
			} else {
				rp.Targets[target] = TargetPolicy{Allow: newAllow, Deny: newDeny}
			}
		}
	}
	return changed
}

func filterOutCaseInsensitive(items []string, target string) []string {
	if len(items) == 0 {
		return items
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		if strings.EqualFold(strings.TrimSpace(item), target) {
			continue
		}
		out = append(out, item)
	}
	return out
}
