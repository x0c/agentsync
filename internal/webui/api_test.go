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
