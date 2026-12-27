package agentsync

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"hash"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
)

var (
	watchPollInterval = 2 * time.Second
	watchDebounce     = 1500 * time.Millisecond
	watchDetectSettle = 5 * time.Second
)

type watchSnapshot struct {
	Agents string
	MCP    string
	Skills string
	Policy string
	Detect string
	Pi     string
	// Instructions fingerprints the optional per-runtime overlay directory.
	Instructions string
	// ManagedTargets fingerprints installed instruction targets (including
	// managed copies and split Antigravity parts) so direct runtime edits
	// trigger bidirectional reconciliation without touching MCP outputs.
	ManagedTargets string
	// CustomAgents fingerprints the Antigravity custom agent source tree.
	CustomAgents string
}

func (a watchSnapshot) equal(b watchSnapshot) bool {
	return a == b
}

func watchSkipMCP(prev, next watchSnapshot) bool {
	return prev.MCP == next.MCP && prev.Detect == next.Detect && prev.Policy == next.Policy && prev.Pi == next.Pi
}

func runWatch(opts Options) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return watchLoop(ctx, opts)
}

func watchLoop(ctx context.Context, opts Options) error {
	cfg, err := defaultGlobalConfig()
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "agentsync watch: polling %s every %s\n", filepath.Dir(cfg.Source), watchPollInterval)
	last := watchSnapshot{}
	if applied, err := watchApply(ctx, cfg, opts, last, "initial sync"); err != nil {
		fmt.Fprintf(os.Stderr, "agentsync watch: %v\n", err)
	} else {
		last = applied
	}
	interval := watchPollInterval
	maxInterval := watchPollInterval * 5
	if maxInterval < watchPollInterval {
		maxInterval = watchPollInterval
	}
	timer := time.NewTimer(interval)
	defer timer.Stop()
	resetTimer := func(d time.Duration) {
		if !timer.Stop() {
			select {
			case <-timer.C:
			default:
			}
		}
		timer.Reset(d)
	}
	for {
		select {
		case <-ctx.Done():
			fmt.Fprintln(os.Stderr, "agentsync watch: stopped")
			return nil
		case <-timer.C:
			next, err := watchSnapshotOf(cfg)
			if err != nil {
				fmt.Fprintf(os.Stderr, "agentsync watch: %v\n", err)
				resetTimer(interval)
				continue
			}
			if next.equal(last) {
				if interval < maxInterval {
					interval *= 2
					if interval > maxInterval {
						interval = maxInterval
					}
				}
				resetTimer(interval)
				continue
			}
			interval = watchPollInterval
			stable, err := waitUntilStable(ctx, cfg, next, watchDebounce)
			if err != nil {
				if ctx.Err() != nil {
					fmt.Fprintln(os.Stderr, "agentsync watch: stopped")
					return nil
				}
				fmt.Fprintf(os.Stderr, "agentsync watch: %v\n", err)
				resetTimer(interval)
				continue
			}
			if !stable {
				resetTimer(interval)
				continue
			}
			next, err = watchSnapshotOf(cfg)
			if err != nil {
				fmt.Fprintf(os.Stderr, "agentsync watch: %v\n", err)
				resetTimer(interval)
				continue
			}
			if next.equal(last) {
				resetTimer(interval)
				continue
			}
			if next.Detect != last.Detect {
				stable, err = waitUntilStable(ctx, cfg, next, watchDetectSettle)
				if err != nil {
					if ctx.Err() != nil {
						fmt.Fprintln(os.Stderr, "agentsync watch: stopped")
						return nil
					}
					fmt.Fprintf(os.Stderr, "agentsync watch: %v\n", err)
					resetTimer(interval)
					continue
				}
				if !stable {
					resetTimer(interval)
					continue
				}
				next, err = watchSnapshotOf(cfg)
				if err != nil {
					fmt.Fprintf(os.Stderr, "agentsync watch: %v\n", err)
					resetTimer(interval)
					continue
				}
				if next.equal(last) {
					resetTimer(interval)
					continue
				}
			}
			reason := "canonical source or installed runtime changed"
			if watchSkipMCP(last, next) {
				reason = "rules or skills changed"
			}
			applied, err := watchApply(ctx, cfg, opts, last, reason)
			if err != nil {
				fmt.Fprintf(os.Stderr, "agentsync watch: %v\n", err)
				resetTimer(interval)
				continue
			}
			last = applied
			resetTimer(interval)
		}
	}
}

func watchApply(ctx context.Context, cfg Config, opts Options, prev watchSnapshot, reason string) (watchSnapshot, error) {
	if ctx.Err() != nil {
		return watchSnapshot{}, ctx.Err()
	}
	next, err := watchSnapshotOf(cfg)
	if err != nil {
		return watchSnapshot{}, err
	}
	applyOpts := opts
	applyOpts.SkipMCP = watchSkipMCP(prev, next)
	fmt.Fprintf(os.Stderr, "agentsync watch: %s\n", reason)
	if err := runOnce(applyOpts); err != nil {
		return watchSnapshot{}, err
	}
	// Only acknowledge inputs observed before the run. Imports or concurrent
	// edits remain changes to reconcile, never an unprocessed successful version.
	return next, nil
}

func waitUntilStable(ctx context.Context, cfg Config, want watchSnapshot, d time.Duration) (bool, error) {
	select {
	case <-ctx.Done():
		return false, ctx.Err()
	case <-time.After(d):
	}
	got, err := watchSnapshotOf(cfg)
	if err != nil {
		return false, err
	}
	return got.equal(want), nil
}

func watchSnapshotOf(cfg Config) (watchSnapshot, error) {
	var snap watchSnapshot
	var err error
	snap.Agents, err = pathFingerprint(cfg.Source)
	if err != nil {
		return watchSnapshot{}, err
	}
	snap.MCP, err = pathFingerprint(cfg.MCPSource)
	if err != nil {
		return watchSnapshot{}, err
	}
	snap.Skills, err = skillsFingerprint(cfg.SkillSource)
	if err != nil {
		return watchSnapshot{}, err
	}
	snap.Policy, err = pathFingerprint(cfg.PolicyPath)
	if err != nil {
		return watchSnapshot{}, err
	}
	snap.Instructions, err = instructionOverlayFingerprint(cfg.InstructionOverlayDir)
	if err != nil {
		return watchSnapshot{}, err
	}
	snap.CustomAgents, err = skillsFingerprint(antigravityAgentSource(cfg))
	if err != nil {
		return watchSnapshot{}, err
	}
	snap.ManagedTargets, err = managedTargetsFingerprint(cfg)
	if err != nil {
		return watchSnapshot{}, err
	}
	snap.Detect = detectFingerprint(cfg)
	for _, target := range cfg.MCPTargets {
		if target.Dialect == "pi-auto" {
			settings, err := pathFingerprint(filepath.Join(target.Detect, "settings.json"))
			if err != nil {
				return watchSnapshot{}, err
			}
			extensions, err := skillsFingerprint(filepath.Join(target.Detect, "extensions"))
			if err != nil {
				return watchSnapshot{}, err
			}
			snap.Pi = settings + extensions
		}
	}
	return snap, nil
}

func managedTargetsFingerprint(cfg Config) (string, error) {
	h := sha256.New()
	for _, target := range cfg.Targets {
		if target.Detect != "" && !pathExists(target.Detect) {
			continue
		}
		info, err := os.Lstat(target.Path)
		switch {
		case os.IsNotExist(err):
			h.Write([]byte("missing:"))
			h.Write([]byte(target.Path))
			h.Write([]byte{0})
		case err != nil:
			return "", err
		case isManagedLink(info):
			dest, readErr := os.Readlink(target.Path)
			if readErr != nil {
				return "", readErr
			}
			h.Write([]byte("link:"))
			h.Write([]byte(target.Path))
			h.Write([]byte("->"))
			h.Write([]byte(dest))
			h.Write([]byte{0})
		case info.IsDir():
			h.Write([]byte("dir:"))
			h.Write([]byte(target.Path))
			h.Write([]byte{0})
		default:
			if err := addPathFingerprint(h, target.Path); err != nil {
				return "", err
			}
			h.Write([]byte{0})
		}
		if target.Mode == "antigravity" {
			parts, err := listAntigravityPartFiles(antigravityRulesDir(target.Path))
			if err != nil {
				return "", err
			}
			for _, part := range parts {
				if err := addPathFingerprint(h, part); err != nil {
					return "", err
				}
				h.Write([]byte{0})
			}
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func pathFingerprint(path string) (string, error) {
	h := sha256.New()
	if err := addPathFingerprint(h, path); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func skillsFingerprint(root string) (string, error) {
	if root == "" {
		return "", nil
	}
	if !pathExists(root) {
		return "skills-missing", nil
	}
	return watchTreeFingerprint(root)
}

func detectFingerprint(cfg Config) string {
	h := sha256.New()
	for _, detect := range watchDetectDirs(cfg) {
		h.Write([]byte(detect))
		h.Write([]byte{0})
		if pathExists(detect) {
			h.Write([]byte{1})
		} else {
			h.Write([]byte{0})
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

func watchDetectDirs(cfg Config) []string {
	seen := map[string]struct{}{}
	detects := make([]string, 0)
	add := func(dir string) {
		if dir == "" {
			return
		}
		if _, ok := seen[dir]; ok {
			return
		}
		seen[dir] = struct{}{}
		detects = append(detects, dir)
	}
	for _, t := range cfg.Targets {
		add(t.Detect)
	}
	for _, t := range cfg.SkillTargets {
		add(t.Detect)
	}
	for _, t := range cfg.MCPTargets {
		add(t.Detect)
	}
	sort.Strings(detects)
	return detects
}

type watchFileDigest struct {
	mtimeNS int64
	size    int64
	sum     [32]byte
}

var (
	watchDigestMu    sync.Mutex
	watchDigestCache = map[string]watchFileDigest{}
)

func addPathFingerprint(h hash.Hash, path string) error {
	if path == "" {
		h.Write([]byte{0})
		return nil
	}
	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			watchDigestMu.Lock()
			delete(watchDigestCache, path)
			watchDigestMu.Unlock()
			h.Write([]byte("missing:"))
			h.Write([]byte(path))
			return nil
		}
		return err
	}
	mtimeNS := info.ModTime().UnixNano()
	size := info.Size()
	watchDigestMu.Lock()
	cached, ok := watchDigestCache[path]
	watchDigestMu.Unlock()
	if ok && cached.mtimeNS == mtimeNS && cached.size == size {
		h.Write([]byte(path))
		h.Write([]byte{0})
		h.Write(cached.sum[:])
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			h.Write([]byte("missing:"))
			h.Write([]byte(path))
			return nil
		}
		return err
	}
	sum := sha256.Sum256(data)
	watchDigestMu.Lock()
	watchDigestCache[path] = watchFileDigest{mtimeNS: mtimeNS, size: size, sum: sum}
	watchDigestMu.Unlock()
	h.Write([]byte(path))
	h.Write([]byte{0})
	h.Write(sum[:])
	return nil
}

func watchTreeFingerprint(root string) (string, error) {
	// Follow a linked canonical directory (for example a dotfiles-managed
	// instructions/ or skills/ root); WalkDir alone would fingerprint the link
	// itself and miss every edit inside its target.
	if resolved, err := filepath.EvalSymlinks(root); err == nil {
		root = resolved
	}
	h := sha256.New()
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := d.Name()
		if p != root && watchShouldSkipName(name) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		// Fingerprint files only; ignored conflict files can still change directory mtimes.
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if _, err := fmt.Fprintf(h, "%s %d %d %d\n", rel, info.Mode(), info.ModTime().UnixNano(), info.Size()); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func watchShouldSkipName(name string) bool {
	if strings.Contains(name, ".sync-conflict") || strings.HasPrefix(name, ".syncthing.") {
		return true
	}
	switch name {
	case ".DS_Store", ".git", ".stfolder", ".stversions", ".gitignore", ".stignore", "node_modules", "__pycache__", ".venv":
		return true
	default:
		// Include hidden skill directories such as .system in the canonical fingerprint.
		return false
	}
}
