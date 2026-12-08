package agentsync

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestProbeMCPStreamableHTTPJSONAndSSE(t *testing.T) {
	// Mock Streamable HTTP MCP server returning JSON for initialize and SSE for tools/list with pagination.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Test-Key") != "secret-123" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		var req struct {
			ID     int            `json:"id"`
			Method string         `json:"method"`
			Params map[string]any `json:"params"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		switch req.Method {
		case "initialize":
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Mcp-Session-Id", "sess-42")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"jsonrpc": "2.0",
				"id":      req.ID,
				"result":  map[string]any{"protocolVersion": mcpProtocolVersion},
			})
		case "notifications/initialized":
			w.WriteHeader(http.StatusAccepted)
		case "tools/list":
			if r.Header.Get("Mcp-Session-Id") != "sess-42" {
				http.Error(w, "missing session id", http.StatusBadRequest)
				return
			}
			w.Header().Set("Content-Type", "text/event-stream")
			cursor, _ := req.Params["cursor"].(string)
			var payload map[string]any
			if cursor == "" {
				payload = map[string]any{
					"jsonrpc": "2.0",
					"id":      req.ID,
					"result": map[string]any{
						"tools": []map[string]any{
							{
								"name":        "search_docs",
								"description": "Search documentation records by query string.",
								"inputSchema": map[string]any{
									"type": "object",
									"properties": map[string]any{
										"query": map[string]any{"type": "string"},
									},
									"required": []string{"query"},
								},
							},
						},
						"nextCursor": "page2",
					},
				}
			} else {
				payload = map[string]any{
					"jsonrpc": "2.0",
					"id":      req.ID,
					"result": map[string]any{
						"tools": []map[string]any{
							{
								"name":        "ping",
								"description": "Health check.",
								"inputSchema": map[string]any{"type": "object"},
							},
						},
					},
				}
			}
			b, _ := json.Marshal(payload)
			_, _ = w.Write([]byte("event: message\ndata: " + string(b) + "\n\n"))
		default:
			http.Error(w, "unknown method", http.StatusBadRequest)
		}
	}))
	defer srv.Close()

	home := hardeningHome(t)
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	cfgDir := filepath.Join(home, ".config", "agentsync")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "AGENTS.md"), []byte("# Rules\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mcpJSON := map[string]any{
		"mcpServers": map[string]any{
			"demo": map[string]any{
				"type": "http",
				"url":  srv.URL,
				"headers": map[string]string{
					"X-Test-Key": "secret-123",
				},
			},
		},
	}
	raw, _ := json.Marshal(mcpJSON)
	if err := os.WriteFile(filepath.Join(cfgDir, "mcp.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}

	probed, err := ProbeMCPServers(context.Background(), "")
	if err != nil {
		t.Fatalf("ProbeMCPServers error = %v", err)
	}
	if len(probed) != 1 {
		t.Fatalf("expected 1 probed server, got %d", len(probed))
	}
	if probed[0].TokensSource != "measured" || probed[0].ToolCount != 2 || probed[0].SchemaTokens <= 0 {
		t.Fatalf("unexpected probe result: %+v", probed[0])
	}

	// Subsequent Inspect() should read cached measured tokens offline without network.
	srv.Close()
	rep, err := Inspect(InspectOptions{Runtime: "claude"})
	if err != nil {
		t.Fatalf("Inspect error = %v", err)
	}
	if len(rep.MCPServers) != 1 || rep.MCPServers[0].TokensSource != "measured" || rep.MCPServers[0].SchemaTokens != probed[0].SchemaTokens {
		t.Fatalf("expected cached measured MCP tokens in Inspect, got %+v", rep.MCPServers)
	}
	if rep.EffectiveContext == nil || rep.EffectiveContext.MCPLoadMode != "deferred" || rep.EffectiveContext.EstimatedMCPTokens != probed[0].DeferredTokens || rep.EffectiveContext.FullMCPSchemaTokens != probed[0].SchemaTokens || rep.EffectiveContext.MeasuredMCPCount != 1 {
		t.Fatalf("expected claude deferred effective context (deferred=%d, full=%d), got %+v", probed[0].DeferredTokens, probed[0].SchemaTokens, rep.EffectiveContext)
	}

	repEager, err := Inspect(InspectOptions{Runtime: "opencode"})
	if err != nil {
		t.Fatalf("Inspect(opencode) error = %v", err)
	}
	if repEager.EffectiveContext == nil || repEager.EffectiveContext.MCPLoadMode != "eager" || repEager.EffectiveContext.EstimatedMCPTokens != probed[0].SchemaTokens || repEager.EffectiveContext.FullMCPSchemaTokens != probed[0].SchemaTokens {
		t.Fatalf("expected opencode eager effective context (schema=%d), got %+v", probed[0].SchemaTokens, repEager.EffectiveContext)
	}
}
