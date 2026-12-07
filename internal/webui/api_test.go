package webui

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestAPIHealthAndSecurity(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("AGENTSYNC_CONFIG_HOME", tmp)
	if err := os.WriteFile(filepath.Join(tmp, "AGENTS.md"), []byte("# Global Rules\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	h := NewHandler("test-dev")

	// 1. Health endpoint
	req := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /api/health, got %d", rec.Code)
	}

	// 2. Read allowed doc
	req = httptest.NewRequest(http.MethodGet, "/api/docs/file?path=AGENTS.md", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 reading AGENTS.md, got %d: %s", rec.Code, rec.Body.String())
	}

	// 3. Reject path traversal & mcp.json direct read
	for _, bad := range []string{"../secret.txt", "mcp.json", "backups/foo"} {
		req = httptest.NewRequest(http.MethodGet, "/api/docs/file?path="+bad, nil)
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for %q, got %d", bad, rec.Code)
		}
	}

	// 4. Reject cross-origin mutation
	body, _ := json.Marshal(map[string]string{"path": "AGENTS.md", "content": "# Hacked"})
	req = httptest.NewRequest(http.MethodPut, "http://127.0.0.1:3847/api/docs/file", bytes.NewReader(body))
	req.Header.Set("Origin", "https://evil.example")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for cross-origin PUT, got %d", rec.Code)
	}

	// 5. Accept same-origin mutation
	req = httptest.NewRequest(http.MethodPut, "http://127.0.0.1:3847/api/docs/file", bytes.NewReader(body))
	req.Header.Set("Origin", "http://127.0.0.1:3847")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for same-origin PUT, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestDocGraphWithoutEdgesReturnsEmptyArray(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("AGENTSYNC_CONFIG_HOME", tmp)
	if err := os.WriteFile(filepath.Join(tmp, "AGENTS.md"), []byte("# Root without local links\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	h := NewHandler("test-dev")
	req := httptest.NewRequest(http.MethodGet, "/api/docs/graph", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /api/docs/graph, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp docGraphResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode graph response: %v", err)
	}
	if resp.Edges == nil {
		t.Fatalf("expected an empty edge array rather than null: %s", rec.Body.String())
	}
	if len(resp.Edges) != 0 {
		t.Fatalf("expected no edges, got %d", len(resp.Edges))
	}
}

func TestDocGraph(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("AGENTSYNC_CONFIG_HOME", tmp)
	if err := os.MkdirAll(filepath.Join(tmp, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmp, "AGENTS.md"), []byte("# Root\nSee [UI](docs/UI_INDEX.md) and [Dead](docs/MISSING.md)\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmp, "docs", "UI_INDEX.md"), []byte("# UI Index\nSee [Guide](GUIDE.md)\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmp, "docs", "GUIDE.md"), []byte("# Guide\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmp, "docs", "ORPHAN.md"), []byte("# Orphan\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	h := NewHandler("test-dev")
	req := httptest.NewRequest(http.MethodGet, "/api/docs/graph", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /api/docs/graph, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp docGraphResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode graph response: %v", err)
	}
	if resp.Stats.TotalDocs != 4 {
		t.Fatalf("expected 4 docs, got %d", resp.Stats.TotalDocs)
	}
	if resp.Stats.OrphanCount != 1 {
		t.Fatalf("expected 1 orphan, got %d", resp.Stats.OrphanCount)
	}
	if resp.Stats.BrokenCount != 1 {
		t.Fatalf("expected 1 broken link, got %d", resp.Stats.BrokenCount)
	}
}

func TestDeleteSkillAndMCPAPI(t *testing.T) {
	home := t.TempDir()
	cfgDir := filepath.Join(home, ".config", "agentsync")
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("AGENTSYNC_CONFIG_HOME", cfgDir)

	if err := os.MkdirAll(filepath.Join(cfgDir, "skills", "demo"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "skills", "demo", "SKILL.md"), []byte("---\nname: demo\ndescription: demo skill\n---\n# Demo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "mcp.json"), []byte(`{"mcpServers":{"srv1":{"type":"stdio","command":"npx","args":["-y","demo"]}}}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	h := NewHandler("test-dev")

	// Cross-origin DELETE must be rejected.
	badReq := httptest.NewRequest(http.MethodDelete, "http://127.0.0.1:3847/api/skills/demo", nil)
	badReq.Header.Set("Origin", "https://evil.example")
	badRec := httptest.NewRecorder()
	h.ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for cross-origin DELETE, got %d", badRec.Code)
	}

	// Same-origin DELETE skill succeeds.
	delSkillReq := httptest.NewRequest(http.MethodDelete, "http://127.0.0.1:3847/api/skills/demo", nil)
	delSkillReq.Header.Set("Origin", "http://127.0.0.1:3847")
	delSkillRec := httptest.NewRecorder()
	h.ServeHTTP(delSkillRec, delSkillReq)
	if delSkillRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for DELETE /api/skills/demo, got %d: %s", delSkillRec.Code, delSkillRec.Body.String())
	}
	if _, err := os.Stat(filepath.Join(cfgDir, "skills", "demo")); !os.IsNotExist(err) {
		t.Fatalf("expected demo skill removed, stat err = %v", err)
	}

	// Deleting missing skill returns 404.
	missingRec := httptest.NewRecorder()
	h.ServeHTTP(missingRec, delSkillReq)
	if missingRec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for missing skill, got %d", missingRec.Code)
	}

	// Same-origin DELETE MCP server succeeds.
	delMCPReq := httptest.NewRequest(http.MethodDelete, "http://127.0.0.1:3847/api/mcp/srv1", nil)
	delMCPReq.Header.Set("Origin", "http://127.0.0.1:3847")
	delMCPRec := httptest.NewRecorder()
	h.ServeHTTP(delMCPRec, delMCPReq)
	if delMCPRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for DELETE /api/mcp/srv1, got %d: %s", delMCPRec.Code, delMCPRec.Body.String())
	}

	// Deleting missing MCP server returns 404.
	missingMCPRec := httptest.NewRecorder()
	h.ServeHTTP(missingMCPRec, delMCPReq)
	if missingMCPRec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for missing mcp server, got %d", missingMCPRec.Code)
	}
}
