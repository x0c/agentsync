package webui

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/x0c/agentsync/internal/agentsync"
)

type apiHandler struct {
	version    string
	onShutdown func()
	onSSEStart func()
	onSSEEnd   func()
}

func newAPIHandler(version string) *apiHandler {
	return &apiHandler{version: version}
}

func (a *apiHandler) register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/health", a.handleHealth)
	mux.HandleFunc("POST /api/shutdown", a.requireSameOrigin(a.handleShutdown))
	mux.HandleFunc("GET /api/inspect", a.handleInspect)
	mux.HandleFunc("GET /api/docs", a.handleListDocs)
	mux.HandleFunc("GET /api/docs/graph", a.handleDocGraph)
	mux.HandleFunc("GET /api/docs/file", a.handleReadDoc)
	mux.HandleFunc("PUT /api/docs/file", a.requireSameOrigin(a.handleWriteDoc))
	mux.HandleFunc("PUT /api/policy", a.requireSameOrigin(a.handleWritePolicy))
	mux.HandleFunc("DELETE /api/skills/{name}", a.requireSameOrigin(a.handleDeleteSkill))
	mux.HandleFunc("DELETE /api/mcp/{name}", a.requireSameOrigin(a.handleDeleteMCP))
	mux.HandleFunc("POST /api/mcp/probe", a.requireSameOrigin(a.handleProbeMCP))
	mux.HandleFunc("POST /api/sync/check", a.requireSameOrigin(a.handleSyncCheck))
	mux.HandleFunc("POST /api/sync/apply", a.requireSameOrigin(a.handleSyncApply))
	mux.HandleFunc("POST /api/sync/adopt", a.requireSameOrigin(a.handleSyncAdopt))
	mux.HandleFunc("POST /api/sync/rollback", a.requireSameOrigin(a.handleSyncRollback))
	mux.HandleFunc("POST /api/watch", a.requireSameOrigin(a.handleWatch))
	mux.HandleFunc("GET /api/events", a.handleEvents)
}

func isLoopbackHost(hostport string) bool {
	host := strings.TrimSpace(hostport)
	if host == "" {
		return false
	}
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	} else {
		host = strings.Trim(host, "[]")
	}
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func (a *apiHandler) requireSameOrigin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Guard against DNS rebinding: mutations are only accepted for loopback Host headers.
		if !isLoopbackHost(r.Host) {
			writeJSONError(w, http.StatusForbidden, "non-loopback host rejected")
			return
		}
		origin := strings.TrimSpace(r.Header.Get("Origin"))
		if strings.EqualFold(origin, "null") {
			writeJSONError(w, http.StatusForbidden, "null origin mutation rejected")
			return
		}
		if origin != "" {
			parsed, err := url.Parse(origin)
			if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || !strings.EqualFold(parsed.Host, r.Host) {
				writeJSONError(w, http.StatusForbidden, "cross-origin mutation rejected")
				return
			}
			next(w, r)
			return
		}
		// Absent Origin (e.g. non-browser local client): validate Sec-Fetch-Site / Referer when present.
		sfs := strings.TrimSpace(r.Header.Get("Sec-Fetch-Site"))
		if sfs != "" {
			if sfs != "same-origin" && sfs != "none" {
				writeJSONError(w, http.StatusForbidden, "cross-site mutation rejected")
				return
			}
			next(w, r)
			return
		}
		if ref := strings.TrimSpace(r.Header.Get("Referer")); ref != "" {
			if parsed, err := url.Parse(ref); err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || !strings.EqualFold(parsed.Host, r.Host) {
				writeJSONError(w, http.StatusForbidden, "cross-origin referer rejected")
				return
			}
		}
		next(w, r)
	}
}

const agentSyncUIService = "agentsync-ui"

type healthResponse struct {
	OK      bool   `json:"ok"`
	Service string `json:"service"`
	Version string `json:"version"`
	PID     int    `json:"pid,omitempty"`
}

func (a *apiHandler) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, healthResponse{
		OK:      true,
		Service: agentSyncUIService,
		Version: a.version,
		PID:     os.Getpid(),
	})
}

func (a *apiHandler) handleShutdown(w http.ResponseWriter, _ *http.Request) {
	if a.onShutdown == nil {
		writeJSONError(w, http.StatusNotImplemented, "shutdown not supported")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	go a.onShutdown()
}

type inspectResponse struct {
	agentsync.InspectReport
	DisplayConfigRoot       string `json:"displayConfigRoot"`
	MCPIndexTokensPerServer int    `json:"mcpIndexTokensPerServer"`
	Version                 string `json:"version"`
}

func abbreviateHome(p string) string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return p
	}
	cleanHome := filepath.Clean(home)
	cleanPath := filepath.Clean(p)
	if cleanPath == cleanHome {
		return "~"
	}
	prefix := cleanHome + string(filepath.Separator)
	if strings.HasPrefix(cleanPath, prefix) {
		return "~" + string(filepath.Separator) + strings.TrimPrefix(cleanPath, prefix)
	}
	return p
}

func (a *apiHandler) handleInspect(w http.ResponseWriter, r *http.Request) {
	runtimeName := strings.TrimSpace(r.URL.Query().Get("runtime"))
	repoPath := strings.TrimSpace(r.URL.Query().Get("repo"))

	report, err := agentsync.Inspect(agentsync.InspectOptions{
		Runtime: runtimeName,
		Repo:    repoPath,
		JSON:    true,
	})
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, inspectResponse{
		InspectReport:           report,
		DisplayConfigRoot:       abbreviateHome(report.ConfigRoot),
		MCPIndexTokensPerServer: agentsync.MCPIndexTokensPerServer,
		Version:                 a.version,
	})
}

type docEntry struct {
	Path     string `json:"path"`
	Name     string `json:"name"`
	Category string `json:"category"` // "global", "overlay", "docs", "skill"
	Size     int64  `json:"size"`
	ModTime  string `json:"modTime"`
}

func (a *apiHandler) handleListDocs(w http.ResponseWriter, r *http.Request) {
	root, err := agentsync.ConfigRoot()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	// Optional: list files inside a specific skill folder
	if skill := strings.TrimSpace(r.URL.Query().Get("skill")); skill != "" {
		if strings.Contains(skill, "/") || strings.Contains(skill, "\\") || skill == "." || skill == ".." {
			writeJSONError(w, http.StatusBadRequest, "invalid skill name")
			return
		}
		skillDir := filepath.Join(root, "skills", skill)
		entries := collectFiles(root, skillDir, "skill", false)
		writeJSON(w, http.StatusOK, map[string]any{"files": entries})
		return
	}

	var out []docEntry
	// 1. Canonical AGENTS.md
	agentsPath := filepath.Join(root, "AGENTS.md")
	if info, err := os.Stat(agentsPath); err == nil && !info.IsDir() {
		out = append(out, docEntry{
			Path:     "AGENTS.md",
			Name:     "AGENTS.md",
			Category: "global",
			Size:     info.Size(),
			ModTime:  info.ModTime().UTC().Format(time.RFC3339),
		})
	}
	// 2. Per-runtime overlays in instructions/*.md
	out = append(out, collectFiles(root, filepath.Join(root, "instructions"), "overlay", true)...)
	// 3. Linked knowledge docs in docs/**/*.md
	out = append(out, collectFiles(root, filepath.Join(root, "docs"), "docs", true)...)

	writeJSON(w, http.StatusOK, map[string]any{"files": out})
}

func collectFiles(root, dir, category string, markdownOnly bool) []docEntry {
	var out []docEntry
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		name := d.Name()
		if d.IsDir() {
			if strings.HasPrefix(name, ".") || name == "__pycache__" || name == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasPrefix(name, ".") {
			return nil
		}
		if markdownOnly && !strings.EqualFold(filepath.Ext(name), ".md") {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return nil
		}
		out = append(out, docEntry{
			Path:     filepath.ToSlash(rel),
			Name:     name,
			Category: category,
			Size:     info.Size(),
			ModTime:  info.ModTime().UTC().Format(time.RFC3339),
		})
		return nil
	})
	sort.Slice(out, func(i, j int) bool {
		return out[i].Path < out[j].Path
	})
	return out
}

func evalPathWithExistingAncestor(target string) (string, error) {
	cur := target
	var tail []string
	for {
		resolved, err := filepath.EvalSymlinks(cur)
		if err == nil {
			for i := len(tail) - 1; i >= 0; i-- {
				resolved = filepath.Join(resolved, tail[i])
			}
			return filepath.Clean(resolved), nil
		}
		if !os.IsNotExist(err) {
			return "", err
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return "", err
		}
		tail = append(tail, filepath.Base(cur))
		cur = parent
	}
}

func isBlockedConfigFirstSegment(seg string) bool {
	return strings.EqualFold(seg, "mcp.json") || strings.EqualFold(seg, "backups")
}

func resolveSafeConfigFile(rel string) (string, string, error) {
	root, err := agentsync.ConfigRoot()
	if err != nil {
		return "", "", err
	}
	cleanRoot, err := filepath.Abs(root)
	if err != nil {
		return "", "", err
	}
	trimmed := strings.TrimSpace(rel)
	if trimmed == "" || filepath.IsAbs(trimmed) {
		return "", "", fmt.Errorf("relative file path required")
	}
	joined := filepath.Clean(filepath.Join(cleanRoot, filepath.FromSlash(trimmed)))
	prefix := cleanRoot + string(filepath.Separator)
	if joined == cleanRoot || !strings.HasPrefix(joined, prefix) {
		return "", "", fmt.Errorf("path escapes config root")
	}
	normRel, err := filepath.Rel(cleanRoot, joined)
	if err != nil {
		return "", "", err
	}
	// Block reading/writing raw secrets or backups directly via docs endpoint (case-insensitive for macOS/Windows).
	firstSeg := strings.Split(filepath.ToSlash(normRel), "/")[0]
	if isBlockedConfigFirstSegment(firstSeg) {
		return "", "", fmt.Errorf("direct access to %s is not permitted via docs API", firstSeg)
	}
	// Resolve symlinks on both root and target (or its nearest existing ancestor) to prevent symlink escape.
	realRoot, err := evalPathWithExistingAncestor(cleanRoot)
	if err != nil {
		return "", "", err
	}
	realTarget, err := evalPathWithExistingAncestor(joined)
	if err != nil {
		return "", "", err
	}
	realPrefix := realRoot + string(filepath.Separator)
	if realTarget == realRoot || !strings.HasPrefix(realTarget, realPrefix) {
		return "", "", fmt.Errorf("path escapes config root via symlink")
	}
	realRel, err := filepath.Rel(realRoot, realTarget)
	if err != nil {
		return "", "", err
	}
	realFirstSeg := strings.Split(filepath.ToSlash(realRel), "/")[0]
	if isBlockedConfigFirstSegment(realFirstSeg) {
		return "", "", fmt.Errorf("direct access to %s is not permitted via docs API", realFirstSeg)
	}
	return realTarget, filepath.ToSlash(normRel), nil
}

func (a *apiHandler) handleReadDoc(w http.ResponseWriter, r *http.Request) {
	absPath, normRel, err := resolveSafeConfigFile(r.URL.Query().Get("path"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	info, err := os.Stat(absPath)
	if err != nil {
		if os.IsNotExist(err) {
			writeJSONError(w, http.StatusNotFound, "file not found")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if info.IsDir() {
		writeJSONError(w, http.StatusBadRequest, "path is a directory")
		return
	}
	if info.Size() > 2*1024*1024 {
		writeJSONError(w, http.StatusRequestEntityTooLarge, "file exceeds 2MB preview limit")
		return
	}
	data, err := os.ReadFile(absPath)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"path":    normRel,
		"content": string(data),
		"bytes":   len(data),
		"modTime": info.ModTime().UTC().Format(time.RFC3339),
	})
}

func (a *apiHandler) handleWriteDoc(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path    string `json:"path"`
		Content string `json:"content"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	absPath, normRel, err := resolveSafeConfigFile(req.Path)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := os.MkdirAll(filepath.Dir(absPath), 0o755); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	tmp := fmt.Sprintf("%s.tmp.%d", absPath, time.Now().UnixNano())
	if err := os.WriteFile(tmp, []byte(req.Content), 0o644); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := os.Rename(tmp, absPath); err != nil {
		_ = os.Remove(tmp)
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	info, _ := os.Stat(absPath)
	modTime := time.Now().UTC().Format(time.RFC3339)
	if info != nil {
		modTime = info.ModTime().UTC().Format(time.RFC3339)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"path":    normRel,
		"bytes":   len(req.Content),
		"modTime": modTime,
	})
}

func (a *apiHandler) handleWritePolicy(w http.ResponseWriter, r *http.Request) {
	var policy agentsync.SyncPolicy
	if err := decodeJSONBody(r, &policy); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := agentsync.SaveSyncPolicy(policy); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":     true,
		"policy": policy,
	})
}

func (a *apiHandler) handleDeleteSkill(w http.ResponseWriter, r *http.Request) {
	rawName := r.PathValue("name")
	name, err := agentsync.ValidateSkillName(rawName)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	report, err := agentsync.DeleteSkill(name, agentsync.SkillDeleteOptions{
		Sync: true,
	})
	if err != nil {
		if errors.Is(err, agentsync.ErrNotFound) {
			writeJSONError(w, http.StatusNotFound, err.Error())
			return
		}
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (a *apiHandler) handleDeleteMCP(w http.ResponseWriter, r *http.Request) {
	rawName := r.PathValue("name")
	name, err := agentsync.ValidateMCPServerName(rawName)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	report, err := agentsync.DeleteMCPServer(name, agentsync.MCPDeleteOptions{
		Sync: true,
	})
	if err != nil {
		if errors.Is(err, agentsync.ErrNotFound) {
			writeJSONError(w, http.StatusNotFound, err.Error())
			return
		}
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (a *apiHandler) handleSyncCheck(w http.ResponseWriter, _ *http.Request) {
	report, err := agentsync.RunSyncReport(agentsync.Options{
		Check:   true,
		NoWatch: true,
	})
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (a *apiHandler) handleSyncApply(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Force bool `json:"force"`
	}
	_ = decodeJSONBody(r, &req)
	report, err := agentsync.RunSyncReport(agentsync.Options{
		Force:   req.Force,
		NoWatch: true,
	})
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (a *apiHandler) handleSyncAdopt(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Draft string `json:"draft"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if strings.TrimSpace(req.Draft) == "" {
		writeJSONError(w, http.StatusBadRequest, "draft path required")
		return
	}
	if err := agentsync.Run(agentsync.Options{
		Adopt:   req.Draft,
		NoWatch: true,
	}); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *apiHandler) handleSyncRollback(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Stamp string `json:"stamp"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if strings.TrimSpace(req.Stamp) == "" {
		writeJSONError(w, http.StatusBadRequest, "backup stamp required")
		return
	}
	if err := agentsync.Run(agentsync.Options{
		Rollback: req.Stamp,
		NoWatch:  true,
	}); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *apiHandler) handleWatch(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Action string `json:"action"` // "enable" or "disable"
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	var (
		status agentsync.WatchServiceStatus
		err    error
	)
	switch req.Action {
	case "enable":
		status, err = agentsync.EnableWatchService()
	case "disable":
		status, err = agentsync.DisableWatchService()
	default:
		writeJSONError(w, http.StatusBadRequest, "action must be enable or disable")
		return
	}
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, status)
}

func (a *apiHandler) handleEvents(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeJSONError(w, http.StatusInternalServerError, "streaming unsupported")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	if a.onSSEStart != nil {
		a.onSSEStart()
		defer func() {
			if a.onSSEEnd != nil {
				a.onSSEEnd()
			}
		}()
	}

	root, err := agentsync.ConfigRoot()
	if err != nil {
		return
	}
	lastSig := configSignature(root)
	readyPayload, _ := json.Marshal(map[string]any{"ok": true, "version": a.version})
	_, _ = fmt.Fprintf(w, "event: ready\ndata: %s\n\n", readyPayload)
	flusher.Flush()

	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
			sig := configSignature(root)
			if sig != lastSig {
				lastSig = sig
				_, _ = fmt.Fprintf(w, "event: changed\ndata: {\"ts\":%d}\n\n", time.Now().Unix())
				flusher.Flush()
			}
		}
	}
}

func configSignature(root string) string {
	targets := []string{
		filepath.Join(root, "AGENTS.md"),
		filepath.Join(root, "sync-policy.json"),
		filepath.Join(root, "mcp.json"),
		filepath.Join(root, "instructions"),
		filepath.Join(root, "skills"),
		filepath.Join(root, "docs"),
		filepath.Join(root, "backups"),
		filepath.Join(root, "merge-drafts"),
	}
	var b strings.Builder
	for _, t := range targets {
		if info, err := os.Stat(t); err == nil {
			fmt.Fprintf(&b, "%s:%d:%d;", t, info.Size(), info.ModTime().UnixNano())
		}
	}
	return b.String()
}

func decodeJSONBody(r *http.Request, dst any) error {
	if r.Body == nil {
		return nil
	}
	dec := json.NewDecoder(io.LimitReader(r.Body, 4*1024*1024))
	if err := dec.Decode(dst); err != nil && err != io.EOF {
		return fmt.Errorf("invalid JSON body: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"error": msg})
}

func (a *apiHandler) handleProbeMCP(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	// Allow empty body to probe all servers.
	if r.Body != nil {
		_ = decodeJSONBody(r, &req)
	}
	servers, err := agentsync.ProbeMCPServers(r.Context(), req.Name)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"servers": servers,
	})
}
