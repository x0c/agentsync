package webui

import (
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/x0c/agentsync/internal/agentsync"
)

type graphNode struct {
	ID        string `json:"id"`
	Label     string `json:"label"`
	Kind      string `json:"kind"` // "root", "overlay", "index", "doc", "missing"
	Size      int64  `json:"size"`
	InDegree  int    `json:"inDegree"`
	OutDegree int    `json:"outDegree"`
	Orphan    bool   `json:"orphan"`
}

type graphEdge struct {
	Source string `json:"source"`
	Target string `json:"target"`
	Broken bool   `json:"broken"`
}

type graphStats struct {
	TotalDocs   int `json:"totalDocs"`
	TotalEdges  int `json:"totalEdges"`
	OrphanCount int `json:"orphanCount"`
	BrokenCount int `json:"brokenCount"`
}

type docGraphResponse struct {
	Nodes []graphNode `json:"nodes"`
	Edges []graphEdge `json:"edges"`
	Stats graphStats  `json:"stats"`
}

var mdLinkPattern = regexp.MustCompile(`!?\[[^\]]*\]\(([^)\s]+)(?:\s+"[^"]*")?\)`)

func (a *apiHandler) handleDocGraph(w http.ResponseWriter, _ *http.Request) {
	root, err := agentsync.ConfigRoot()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	resp, err := buildDocGraph(root)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func buildDocGraph(root string) (docGraphResponse, error) {
	cleanRoot, err := filepath.Abs(root)
	if err != nil {
		return docGraphResponse{}, err
	}

	var entries []docEntry
	if info, err := os.Stat(filepath.Join(cleanRoot, "AGENTS.md")); err == nil && !info.IsDir() {
		entries = append(entries, docEntry{
			Path:     "AGENTS.md",
			Name:     "AGENTS.md",
			Category: "global",
			Size:     info.Size(),
		})
	}
	entries = append(entries, collectFiles(cleanRoot, filepath.Join(cleanRoot, "instructions"), "overlay", true)...)
	entries = append(entries, collectFiles(cleanRoot, filepath.Join(cleanRoot, "docs"), "docs", true)...)

	nodeMap := make(map[string]*graphNode, len(entries))
	for _, e := range entries {
		nodeMap[e.Path] = &graphNode{
			ID:    e.Path,
			Label: shortDocLabel(e.Path),
			Kind:  classifyDocKind(e.Path, e.Category),
			Size:  e.Size,
		}
	}

	seenEdge := make(map[string]bool)
	edges := make([]graphEdge, 0)

	for _, e := range entries {
		absPath := filepath.Join(cleanRoot, filepath.FromSlash(e.Path))
		raw, err := os.ReadFile(absPath)
		if err != nil {
			continue
		}
		targets := extractMarkdownLinks(string(raw))
		for _, rawTarget := range targets {
			resolved, ok := resolveGraphLink(cleanRoot, e.Path, rawTarget)
			if !ok || resolved == e.Path {
				continue
			}
			edgeKey := e.Path + "->" + resolved
			if seenEdge[edgeKey] {
				continue
			}
			seenEdge[edgeKey] = true

			targetNode, exists := nodeMap[resolved]
			broken := !exists
			if broken {
				// Double-check if the resolved file actually exists on disk (e.g., outside docs/ or non-md asset)
				if info, statErr := os.Stat(filepath.Join(cleanRoot, filepath.FromSlash(resolved))); statErr == nil && !info.IsDir() {
					// Exists inside configRoot (e.g. a skill or script); skip broken flag
					continue
				}
				targetNode = &graphNode{
					ID:    resolved,
					Label: shortDocLabel(resolved),
					Kind:  "missing",
				}
				nodeMap[resolved] = targetNode
			}

			edges = append(edges, graphEdge{
				Source: e.Path,
				Target: resolved,
				Broken: broken,
			})
			nodeMap[e.Path].OutDegree++
			targetNode.InDegree++
		}
	}

	nodes := make([]graphNode, 0, len(nodeMap))
	stats := graphStats{}
	for _, n := range nodeMap {
		if n.Kind == "missing" {
			stats.BrokenCount++
		} else {
			stats.TotalDocs++
			if n.InDegree == 0 && n.Kind != "root" && n.Kind != "overlay" {
				n.Orphan = true
				stats.OrphanCount++
			}
		}
		nodes = append(nodes, *n)
	}
	stats.TotalEdges = len(edges)

	sort.Slice(nodes, func(i, j int) bool {
		return nodes[i].ID < nodes[j].ID
	})
	sort.Slice(edges, func(i, j int) bool {
		if edges[i].Source != edges[j].Source {
			return edges[i].Source < edges[j].Source
		}
		return edges[i].Target < edges[j].Target
	})

	return docGraphResponse{
		Nodes: nodes,
		Edges: edges,
		Stats: stats,
	}, nil
}

func classifyDocKind(relPath, category string) string {
	if relPath == "AGENTS.md" {
		return "root"
	}
	if category == "overlay" {
		return "overlay"
	}
	upper := strings.ToUpper(path.Base(relPath))
	if strings.HasSuffix(upper, "_INDEX.MD") || upper == "INDEX.MD" || upper == "README.MD" {
		return "index"
	}
	return "doc"
}

func shortDocLabel(relPath string) string {
	base := path.Base(relPath)
	return strings.TrimSuffix(base, ".md")
}

func extractMarkdownLinks(raw string) []string {
	text := strings.ReplaceAll(raw, "\r\n", "\n")
	// Strip leading YAML frontmatter
	if strings.HasPrefix(text, "---\n") {
		if idx := strings.Index(text[4:], "\n---"); idx >= 0 {
			text = text[4+idx+4:]
		}
	}

	var out []string
	inFence := false
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		matches := mdLinkPattern.FindAllStringSubmatch(line, -1)
		for _, m := range matches {
			if len(m) < 2 {
				continue
			}
			// Skip images ![alt](...)
			if strings.HasPrefix(m[0], "!") {
				continue
			}
			out = append(out, strings.Trim(m[1], "<>"))
		}
	}
	return out
}

func resolveGraphLink(cleanRoot, sourceRel, rawTarget string) (string, bool) {
	t := strings.TrimSpace(rawTarget)
	if t == "" || strings.HasPrefix(t, "#") {
		return "", false
	}
	// Strip fragment and query
	if idx := strings.IndexAny(t, "#?"); idx >= 0 {
		t = t[:idx]
	}
	if t == "" {
		return "", false
	}
	// Skip URLs with scheme (http:, https:, mailto:, etc.)
	if idx := strings.Index(t, ":"); idx > 0 && !strings.Contains(t[:idx], "/") {
		return "", false
	}
	// Handle ~/.config/agentsync/... links pointing back into configRoot
	if strings.HasPrefix(t, "~/") {
		home, err := os.UserHomeDir()
		if err != nil || home == "" {
			return "", false
		}
		abs := filepath.Clean(filepath.Join(home, t[2:]))
		prefix := cleanRoot + string(filepath.Separator)
		if !strings.HasPrefix(abs, prefix) {
			return "", false
		}
		rel, err := filepath.Rel(cleanRoot, abs)
		if err != nil {
			return "", false
		}
		norm := filepath.ToSlash(rel)
		if !strings.HasSuffix(strings.ToLower(norm), ".md") {
			return "", false
		}
		return norm, true
	}
	if strings.HasPrefix(t, "/") {
		prefix := cleanRoot + string(filepath.Separator)
		cleanAbs := filepath.Clean(t)
		if !strings.HasPrefix(cleanAbs, prefix) {
			return "", false
		}
		rel, err := filepath.Rel(cleanRoot, cleanAbs)
		if err != nil {
			return "", false
		}
		norm := filepath.ToSlash(rel)
		if !strings.HasSuffix(strings.ToLower(norm), ".md") {
			return "", false
		}
		return norm, true
	}

	// Relative path from sourceRel's directory
	baseDir := path.Dir(sourceRel)
	if baseDir == "." {
		baseDir = ""
	}
	joined := path.Clean(path.Join(baseDir, t))
	if joined == "." || strings.HasPrefix(joined, "../") || joined == ".." {
		return "", false
	}
	if !strings.HasSuffix(strings.ToLower(joined), ".md") {
		return "", false
	}
	return joined, true
}
