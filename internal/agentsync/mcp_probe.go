package agentsync

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	mcpProbeTimeout        = 8 * time.Second
	mcpProbeMaxPages       = 10
	mcpProbeMaxResponseLen = 4 << 20 // 4 MiB
	mcpProtocolVersion     = "2025-03-26"
)

// MCPToolInspect describes one tool exposed by an MCP server and its estimated schema token cost.
type MCPToolInspect struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Tokens      int    `json:"tokens"`
}

// mcpProbeCacheFile is persisted under ~/.config/agentsync/state/mcp-schema-cache.json.
type mcpProbeCacheFile struct {
	Version int                          `json:"version"`
	Entries map[string]mcpProbeCacheItem `json:"entries"`
}

type mcpProbeCacheItem struct {
	ConfigHash     string           `json:"configHash"`
	ToolCount      int              `json:"toolCount"`
	SchemaTokens   int              `json:"schemaTokens"`
	DeferredTokens int              `json:"deferredTokens,omitempty"`
	Tools          []MCPToolInspect `json:"tools,omitempty"`
	ProbedAt       string           `json:"probedAt"`
	Error          string           `json:"error,omitempty"`
}

func estimateMCPDeferredTokens(serverName string, tools []MCPToolInspect) int {
	var stub strings.Builder
	stub.WriteString(serverName)
	stub.WriteByte('\n')
	for _, tool := range tools {
		stub.WriteString(serverName)
		stub.WriteByte(':')
		stub.WriteString(tool.Name)
		stub.WriteByte('\n')
	}
	return estimateTokens(stub.String())
}

// runtimeMCPLoadMode returns "deferred" for coding agents that defer full MCP JSON
// schemas behind tool search / lazy loading by default, or "eager" for runtimes
// that inject full MCP tool schemas upfront at session start.
func runtimeMCPLoadMode(runtimeName string) string {
	switch strings.ToLower(strings.TrimSpace(runtimeName)) {
	case "claude", "codex", "cursor", "kimi-code", "factory", "antigravity", "antigravity-cli", "pi":
		return "deferred"
	case "opencode", "windsurf", "amp":
		return "eager"
	default:
		return "eager"
	}
}

func mcpProbeCachePath(configRoot string) string {
	return filepath.Join(configRoot, "state", "mcp-schema-cache.json")
}

func mcpServerConfigHash(srv mcpServer) string {
	h := sha256.New()
	writeKV := func(k, v string) {
		_, _ = io.WriteString(h, k)
		_, _ = io.WriteString(h, "=")
		_, _ = io.WriteString(h, v)
		_, _ = io.WriteString(h, "\n")
	}
	writeKV("type", srv.inferredType())
	writeKV("url", srv.URL)
	writeKV("command", srv.Command)
	writeKV("cwd", srv.Cwd)
	for i, arg := range srv.Args {
		writeKV(fmt.Sprintf("arg[%d]", i), arg)
	}
	for _, k := range sortedMapKeys(srv.Env) {
		writeKV("env:"+k, srv.Env[k])
	}
	for _, k := range sortedMapKeys(srv.Headers) {
		writeKV("hdr:"+k, srv.Headers[k])
	}
	return hex.EncodeToString(h.Sum(nil))
}

func loadMCPProbeCache(configRoot string) mcpProbeCacheFile {
	cache := mcpProbeCacheFile{Version: 1, Entries: map[string]mcpProbeCacheItem{}}
	data, err := os.ReadFile(mcpProbeCachePath(configRoot))
	if err != nil {
		return cache
	}
	var parsed mcpProbeCacheFile
	if err := json.Unmarshal(data, &parsed); err != nil || parsed.Entries == nil {
		return cache
	}
	return parsed
}

func saveMCPProbeCache(configRoot string, cache mcpProbeCacheFile) error {
	cache.Version = 1
	if cache.Entries == nil {
		cache.Entries = map[string]mcpProbeCacheItem{}
	}
	p := mcpProbeCachePath(configRoot)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(cache, "", "  ")
	if err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, append(raw, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

func applyMCPProbeCache(item *MCPServerInspect, srv mcpServer, cache mcpProbeCacheFile) {
	entry, ok := cache.Entries[strings.ToLower(srv.Name)]
	if !ok || entry.ConfigHash != mcpServerConfigHash(srv) {
		item.TokensSource = "estimated"
		return
	}
	item.ProbedAt = entry.ProbedAt
	if entry.Error != "" {
		item.TokensSource = "error"
		item.ProbeError = entry.Error
		return
	}
	item.ToolCount = entry.ToolCount
	item.SchemaTokens = entry.SchemaTokens
	deferred := entry.DeferredTokens
	if deferred == 0 && len(entry.Tools) > 0 {
		deferred = estimateMCPDeferredTokens(srv.Name, entry.Tools)
	}
	item.DeferredTokens = deferred
	item.Tools = entry.Tools
	item.TokensSource = "measured"
}

// ProbeMCPServers connects to one (when serverName is non-empty) or all canonical MCP servers
// using the standard MCP initialize + tools/list handshake, caches the measured schema tokens
// under ~/.config/agentsync/state/mcp-schema-cache.json, and returns the updated inspect records.
func ProbeMCPServers(ctx context.Context, serverName string) ([]MCPServerInspect, error) {
	cfg, err := defaultGlobalConfig()
	if err != nil {
		return nil, err
	}
	root := filepath.Dir(cfg.Source)
	servers, _, err := loadCanonicalMCPServers(cfg.MCPSource)
	if err != nil {
		return nil, err
	}
	policy, err := loadSyncPolicy(cfg.PolicyPath)
	if err != nil {
		return nil, err
	}

	targetName := strings.TrimSpace(serverName)
	var targets []mcpServer
	for _, srv := range servers {
		if targetName == "" || strings.EqualFold(srv.Name, targetName) {
			targets = append(targets, srv)
		}
	}
	if targetName != "" && len(targets) == 0 {
		return nil, fmt.Errorf("MCP server %q not found", targetName)
	}

	cache := loadMCPProbeCache(root)
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, 4)

	for _, srv := range targets {
		srv := srv
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			probeCtx, cancel := context.WithTimeout(ctx, mcpProbeTimeout)
			defer cancel()

			tools, totalTokens, probeErr := probeMCPServer(probeCtx, srv)
			entry := mcpProbeCacheItem{
				ConfigHash: mcpServerConfigHash(srv),
				ProbedAt:   time.Now().UTC().Format(time.RFC3339),
			}
			if probeErr != nil {
				entry.Error = sanitizeProbeError(probeErr.Error())
			} else {
				entry.ToolCount = len(tools)
				entry.SchemaTokens = totalTokens
				entry.DeferredTokens = estimateMCPDeferredTokens(srv.Name, tools)
				entry.Tools = tools
			}

			mu.Lock()
			cache.Entries[strings.ToLower(srv.Name)] = entry
			mu.Unlock()
		}()
	}
	wg.Wait()

	// Prune stale entries for deleted servers when probing all.
	if targetName == "" {
		valid := make(map[string]bool, len(servers))
		for _, srv := range servers {
			valid[strings.ToLower(srv.Name)] = true
		}
		for k := range cache.Entries {
			if !valid[k] {
				delete(cache.Entries, k)
			}
		}
	}

	_ = saveMCPProbeCache(root, cache)

	installedMCPRuntimes := installedMCPRuntimeNames(cfg)
	out := make([]MCPServerInspect, 0, len(targets))
	for _, srv := range targets {
		rec := mcpServerToInspect(srv, policy, installedMCPRuntimes)
		applyMCPProbeCache(&rec, srv, cache)
		out = append(out, rec)
	}
	return out, nil
}

func sanitizeProbeError(msg string) string {
	msg = strings.TrimSpace(msg)
	if len(msg) > 200 {
		msg = msg[:200] + "..."
	}
	return msg
}

type jsonRPCRequest struct {
	JSONRPC string `json:"jsonrpc"`
	ID      int    `json:"id,omitempty"`
	Method  string `json:"method"`
	Params  any    `json:"params,omitempty"`
}

type jsonRPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type jsonRPCResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *jsonRPCError   `json:"error,omitempty"`
}

type mcpToolsListResult struct {
	Tools      []json.RawMessage `json:"tools"`
	NextCursor string            `json:"nextCursor,omitempty"`
}

type mcpToolSummary struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

func measureRawTools(rawTools []json.RawMessage) ([]MCPToolInspect, int) {
	tools := make([]MCPToolInspect, 0, len(rawTools))
	total := 0
	for _, raw := range rawTools {
		var meta mcpToolSummary
		_ = json.Unmarshal(raw, &meta)
		var compact bytes.Buffer
		if err := json.Compact(&compact, raw); err != nil {
			compact.Write(raw)
		}
		toks := estimateTokens(compact.String())
		total += toks
		desc := strings.TrimSpace(meta.Description)
		if len(desc) > 140 {
			desc = desc[:137] + "..."
		}
		tools = append(tools, MCPToolInspect{
			Name:        meta.Name,
			Description: desc,
			Tokens:      toks,
		})
	}
	sort.Slice(tools, func(i, j int) bool {
		if tools[i].Tokens != tools[j].Tokens {
			return tools[i].Tokens > tools[j].Tokens
		}
		return tools[i].Name < tools[j].Name
	})
	return tools, total
}

func probeMCPServer(ctx context.Context, srv mcpServer) ([]MCPToolInspect, int, error) {
	transport := srv.inferredType()
	if transport == "stdio" || (srv.URL == "" && srv.Command != "") {
		return probeMCPStdio(ctx, srv)
	}
	if srv.URL == "" {
		return nil, 0, errors.New("missing MCP server URL or command")
	}
	if transport == "sse" {
		tools, total, err := probeMCPLegacySSE(ctx, srv)
		if err == nil {
			return tools, total, nil
		}
		// Fallback to Streamable HTTP in case server upgraded.
		return probeMCPStreamableHTTP(ctx, srv)
	}
	tools, total, err := probeMCPStreamableHTTP(ctx, srv)
	if err != nil {
		// Fallback to legacy HTTP+SSE when server rejects direct POST initialize.
		var statusErr *httpStatusError
		if errors.As(err, &statusErr) && (statusErr.Code == http.StatusMethodNotAllowed || statusErr.Code == http.StatusNotFound) {
			if sseTools, sseTotal, sseErr := probeMCPLegacySSE(ctx, srv); sseErr == nil {
				return sseTools, sseTotal, nil
			}
		}
		return nil, 0, err
	}
	return tools, total, nil
}

type httpStatusError struct {
	Code int
	Body string
}

func (e *httpStatusError) Error() string {
	if e.Body != "" {
		return fmt.Sprintf("HTTP %d: %s", e.Code, e.Body)
	}
	return fmt.Sprintf("HTTP %d", e.Code)
}

func mcpInitializeParams() map[string]any {
	return map[string]any{
		"protocolVersion": mcpProtocolVersion,
		"capabilities":    map[string]any{},
		"clientInfo": map[string]string{
			"name":    "agentsync",
			"version": "1.7.0",
		},
	}
}

func probeMCPStreamableHTTP(ctx context.Context, srv mcpServer) ([]MCPToolInspect, int, error) {
	client := &http.Client{Timeout: mcpProbeTimeout}
	var sessionID string

	postRPC := func(reqObj jsonRPCRequest) (jsonRPCResponse, error) {
		body, err := json.Marshal(reqObj)
		if err != nil {
			return jsonRPCResponse{}, err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, srv.URL, bytes.NewReader(body))
		if err != nil {
			return jsonRPCResponse{}, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		for k, v := range srv.Headers {
			req.Header.Set(k, v)
		}
		if sessionID != "" {
			req.Header.Set("Mcp-Session-Id", sessionID)
		}

		resp, err := client.Do(req)
		if err != nil {
			return jsonRPCResponse{}, err
		}
		defer func() { _ = resp.Body.Close() }()

		if sid := strings.TrimSpace(resp.Header.Get("Mcp-Session-Id")); sid != "" {
			sessionID = sid
		}
		raw, err := io.ReadAll(io.LimitReader(resp.Body, mcpProbeMaxResponseLen))
		if err != nil {
			return jsonRPCResponse{}, err
		}
		if resp.StatusCode >= 400 {
			snippet := strings.TrimSpace(string(raw))
			if len(snippet) > 120 {
				snippet = snippet[:120]
			}
			return jsonRPCResponse{}, &httpStatusError{Code: resp.StatusCode, Body: snippet}
		}
		if reqObj.ID == 0 || len(bytes.TrimSpace(raw)) == 0 {
			return jsonRPCResponse{}, nil
		}
		ct := strings.ToLower(resp.Header.Get("Content-Type"))
		if strings.Contains(ct, "text/event-stream") {
			return parseJSONRPCFromSSE(raw, reqObj.ID)
		}
		var rpcResp jsonRPCResponse
		if err := json.Unmarshal(raw, &rpcResp); err != nil {
			// Some servers return SSE framing without setting text/event-stream.
			if sseResp, sseErr := parseJSONRPCFromSSE(raw, reqObj.ID); sseErr == nil {
				return sseResp, nil
			}
			return jsonRPCResponse{}, fmt.Errorf("invalid JSON-RPC response: %w", err)
		}
		if rpcResp.Error != nil {
			return rpcResp, fmt.Errorf("MCP error %d: %s", rpcResp.Error.Code, rpcResp.Error.Message)
		}
		return rpcResp, nil
	}

	if _, err := postRPC(jsonRPCRequest{
		JSONRPC: "2.0",
		ID:      1,
		Method:  "initialize",
		Params:  mcpInitializeParams(),
	}); err != nil {
		return nil, 0, err
	}

	// Best-effort initialized notification.
	_, _ = postRPC(jsonRPCRequest{
		JSONRPC: "2.0",
		Method:  "notifications/initialized",
	})

	var allRaw []json.RawMessage
	cursor := ""
	for page := 0; page < mcpProbeMaxPages; page++ {
		params := map[string]any{}
		if cursor != "" {
			params["cursor"] = cursor
		}
		rpcResp, err := postRPC(jsonRPCRequest{
			JSONRPC: "2.0",
			ID:      2 + page,
			Method:  "tools/list",
			Params:  params,
		})
		if err != nil {
			return nil, 0, err
		}
		var listRes mcpToolsListResult
		if err := json.Unmarshal(rpcResp.Result, &listRes); err != nil {
			return nil, 0, fmt.Errorf("decode tools/list: %w", err)
		}
		allRaw = append(allRaw, listRes.Tools...)
		if listRes.NextCursor == "" {
			break
		}
		cursor = listRes.NextCursor
	}

	tools, total := measureRawTools(allRaw)
	return tools, total, nil
}

func parseJSONRPCFromSSE(raw []byte, expectedID int) (jsonRPCResponse, error) {
	scanner := bufio.NewScanner(bytes.NewReader(raw))
	scanner.Buffer(make([]byte, 0, 64*1024), mcpProbeMaxResponseLen)
	var dataLines []string
	var lastResp *jsonRPCResponse

	flush := func() (*jsonRPCResponse, error) {
		if len(dataLines) == 0 {
			return nil, nil
		}
		payload := strings.TrimSpace(strings.Join(dataLines, "\n"))
		dataLines = dataLines[:0]
		if payload == "" || payload == "[DONE]" {
			return nil, nil
		}
		var resp jsonRPCResponse
		if err := json.Unmarshal([]byte(payload), &resp); err != nil {
			return nil, nil
		}
		if resp.Error != nil {
			return &resp, fmt.Errorf("MCP error %d: %s", resp.Error.Code, resp.Error.Message)
		}
		if matchRPCID(resp.ID, expectedID) {
			return &resp, nil
		}
		if len(resp.Result) > 0 {
			lastResp = &resp
		}
		return nil, nil
	}

	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			resp, err := flush()
			if err != nil {
				return jsonRPCResponse{}, err
			}
			if resp != nil {
				return *resp, nil
			}
			continue
		}
		if strings.HasPrefix(line, "data:") {
			dataLines = append(dataLines, strings.TrimSpace(strings.TrimPrefix(line, "data:")))
		}
	}
	if resp, err := flush(); err != nil {
		return jsonRPCResponse{}, err
	} else if resp != nil {
		return *resp, nil
	}
	if lastResp != nil {
		return *lastResp, nil
	}
	return jsonRPCResponse{}, errors.New("no JSON-RPC message in SSE stream")
}

func matchRPCID(raw json.RawMessage, expected int) bool {
	if len(raw) == 0 {
		return false
	}
	var n int
	if err := json.Unmarshal(raw, &n); err == nil && n == expected {
		return true
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil && s == fmt.Sprintf("%d", expected) {
		return true
	}
	return false
}

func probeMCPLegacySSE(ctx context.Context, srv mcpServer) ([]MCPToolInspect, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL, nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Accept", "text/event-stream")
	for k, v := range srv.Headers {
		req.Header.Set(k, v)
	}
	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 400 {
		return nil, 0, &httpStatusError{Code: resp.StatusCode}
	}

	endpointCh := make(chan string, 1)
	msgCh := make(chan jsonRPCResponse, 16)
	errCh := make(chan error, 1)

	go func() {
		scanner := bufio.NewScanner(resp.Body)
		scanner.Buffer(make([]byte, 0, 64*1024), mcpProbeMaxResponseLen)
		var eventName string
		var dataLines []string
		dispatch := func() {
			if len(dataLines) == 0 {
				eventName = ""
				return
			}
			payload := strings.TrimSpace(strings.Join(dataLines, "\n"))
			ev := strings.TrimSpace(eventName)
			dataLines = dataLines[:0]
			eventName = ""
			if ev == "endpoint" && payload != "" {
				select {
				case endpointCh <- payload:
				default:
				}
				return
			}
			var rpc jsonRPCResponse
			if err := json.Unmarshal([]byte(payload), &rpc); err == nil && len(rpc.ID) > 0 {
				select {
				case msgCh <- rpc:
				case <-ctx.Done():
				}
			}
		}
		for scanner.Scan() {
			line := scanner.Text()
			if line == "" {
				dispatch()
				continue
			}
			if strings.HasPrefix(line, "event:") {
				eventName = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
			} else if strings.HasPrefix(line, "data:") {
				dataLines = append(dataLines, strings.TrimSpace(strings.TrimPrefix(line, "data:")))
			}
		}
		dispatch()
		if err := scanner.Err(); err != nil {
			select {
			case errCh <- err:
			default:
			}
		}
	}()

	var postURL string
	select {
	case ep := <-endpointCh:
		base, err := url.Parse(srv.URL)
		if err != nil {
			return nil, 0, err
		}
		rel, err := url.Parse(ep)
		if err != nil {
			return nil, 0, err
		}
		postURL = base.ResolveReference(rel).String()
	case err := <-errCh:
		return nil, 0, err
	case <-ctx.Done():
		return nil, 0, ctx.Err()
	}

	sendPost := func(reqObj jsonRPCRequest) error {
		body, err := json.Marshal(reqObj)
		if err != nil {
			return err
		}
		r, err := http.NewRequestWithContext(ctx, http.MethodPost, postURL, bytes.NewReader(body))
		if err != nil {
			return err
		}
		r.Header.Set("Content-Type", "application/json")
		for k, v := range srv.Headers {
			r.Header.Set(k, v)
		}
		pResp, err := client.Do(r)
		if err != nil {
			return err
		}
		defer func() { _ = pResp.Body.Close() }()
		_, _ = io.Copy(io.Discard, io.LimitReader(pResp.Body, 64*1024))
		if pResp.StatusCode >= 400 {
			return &httpStatusError{Code: pResp.StatusCode}
		}
		return nil
	}

	waitID := func(id int) (jsonRPCResponse, error) {
		for {
			select {
			case m := <-msgCh:
				if matchRPCID(m.ID, id) {
					if m.Error != nil {
						return m, fmt.Errorf("MCP error %d: %s", m.Error.Code, m.Error.Message)
					}
					return m, nil
				}
			case err := <-errCh:
				return jsonRPCResponse{}, err
			case <-ctx.Done():
				return jsonRPCResponse{}, ctx.Err()
			}
		}
	}

	if err := sendPost(jsonRPCRequest{JSONRPC: "2.0", ID: 1, Method: "initialize", Params: mcpInitializeParams()}); err != nil {
		return nil, 0, err
	}
	if _, err := waitID(1); err != nil {
		return nil, 0, err
	}
	_ = sendPost(jsonRPCRequest{JSONRPC: "2.0", Method: "notifications/initialized"})

	var allRaw []json.RawMessage
	cursor := ""
	for page := 0; page < mcpProbeMaxPages; page++ {
		params := map[string]any{}
		if cursor != "" {
			params["cursor"] = cursor
		}
		id := 2 + page
		if err := sendPost(jsonRPCRequest{JSONRPC: "2.0", ID: id, Method: "tools/list", Params: params}); err != nil {
			return nil, 0, err
		}
		m, err := waitID(id)
		if err != nil {
			return nil, 0, err
		}
		var listRes mcpToolsListResult
		if err := json.Unmarshal(m.Result, &listRes); err != nil {
			return nil, 0, err
		}
		allRaw = append(allRaw, listRes.Tools...)
		if listRes.NextCursor == "" {
			break
		}
		cursor = listRes.NextCursor
	}
	tools, total := measureRawTools(allRaw)
	return tools, total, nil
}

func probeMCPStdio(ctx context.Context, srv mcpServer) ([]MCPToolInspect, int, error) {
	if srv.Command == "" {
		return nil, 0, errors.New("missing stdio command")
	}
	cmd := exec.CommandContext(ctx, srv.Command, srv.Args...)
	if srv.Cwd != "" {
		cmd.Dir = srv.Cwd
	}
	env := os.Environ()
	for k, v := range srv.Env {
		env = append(env, k+"="+v)
	}
	cmd.Env = env

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, 0, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, 0, err
	}
	var stderrBuf bytes.Buffer
	cmd.Stderr = &stderrBuf

	if err := cmd.Start(); err != nil {
		return nil, 0, err
	}
	defer func() {
		_ = stdin.Close()
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		_ = cmd.Wait()
	}()

	msgCh := make(chan jsonRPCResponse, 16)
	readErrCh := make(chan error, 1)
	go func() {
		scanner := bufio.NewScanner(stdout)
		scanner.Buffer(make([]byte, 0, 64*1024), mcpProbeMaxResponseLen)
		for scanner.Scan() {
			line := bytes.TrimSpace(scanner.Bytes())
			if len(line) == 0 || line[0] != '{' {
				continue
			}
			var rpc jsonRPCResponse
			if err := json.Unmarshal(line, &rpc); err == nil && len(rpc.ID) > 0 {
				select {
				case msgCh <- rpc:
				case <-ctx.Done():
					return
				}
			}
		}
		if err := scanner.Err(); err != nil {
			select {
			case readErrCh <- err:
			default:
			}
		} else {
			select {
			case readErrCh <- io.EOF:
			default:
			}
		}
	}()

	writeLine := func(reqObj jsonRPCRequest) error {
		b, err := json.Marshal(reqObj)
		if err != nil {
			return err
		}
		_, err = stdin.Write(append(b, '\n'))
		return err
	}

	waitID := func(id int) (jsonRPCResponse, error) {
		for {
			select {
			case m := <-msgCh:
				if matchRPCID(m.ID, id) {
					if m.Error != nil {
						return m, fmt.Errorf("MCP error %d: %s", m.Error.Code, m.Error.Message)
					}
					return m, nil
				}
			case err := <-readErrCh:
				stderrMsg := strings.TrimSpace(stderrBuf.String())
				if stderrMsg != "" {
					return jsonRPCResponse{}, fmt.Errorf("stdio closed: %s", stderrMsg)
				}
				return jsonRPCResponse{}, err
			case <-ctx.Done():
				return jsonRPCResponse{}, ctx.Err()
			}
		}
	}

	if err := writeLine(jsonRPCRequest{JSONRPC: "2.0", ID: 1, Method: "initialize", Params: mcpInitializeParams()}); err != nil {
		return nil, 0, err
	}
	if _, err := waitID(1); err != nil {
		return nil, 0, err
	}
	_ = writeLine(jsonRPCRequest{JSONRPC: "2.0", Method: "notifications/initialized"})

	var allRaw []json.RawMessage
	cursor := ""
	for page := 0; page < mcpProbeMaxPages; page++ {
		params := map[string]any{}
		if cursor != "" {
			params["cursor"] = cursor
		}
		id := 2 + page
		if err := writeLine(jsonRPCRequest{JSONRPC: "2.0", ID: id, Method: "tools/list", Params: params}); err != nil {
			return nil, 0, err
		}
		m, err := waitID(id)
		if err != nil {
			return nil, 0, err
		}
		var listRes mcpToolsListResult
		if err := json.Unmarshal(m.Result, &listRes); err != nil {
			return nil, 0, err
		}
		allRaw = append(allRaw, listRes.Tools...)
		if listRes.NextCursor == "" {
			break
		}
		cursor = listRes.NextCursor
	}
	tools, total := measureRawTools(allRaw)
	return tools, total, nil
}
