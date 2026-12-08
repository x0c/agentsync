package webui

import (
	"bytes"
	"compress/gzip"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net"
	"net/http"
	"os/exec"
	"path"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// DefaultIdleTimeout is how long the local WebUI server stays alive after all
// browser tabs disconnect and HTTP traffic stops, so it never lingers in RAM.
const DefaultIdleTimeout = 30 * time.Second

//go:embed all:dist
var embeddedFS embed.FS

// ServerOptions configures the local AgentSync WebUI server.
type ServerOptions struct {
	Addr        string
	NoOpen      bool
	Version     string
	IdleTimeout time.Duration // 0 uses DefaultIdleTimeout; negative disables auto-exit
	Stdout      io.Writer
	Stderr      io.Writer
}

type cachedAsset struct {
	contentType string
	raw         []byte
	gz          []byte
}

func isCompressibleExt(ext string) bool {
	switch strings.ToLower(ext) {
	case ".js", ".mjs", ".css", ".html", ".svg", ".json", ".txt", ".xml", ".map":
		return true
	default:
		return false
	}
}

func assetContentType(ext string, raw []byte) string {
	if strings.EqualFold(ext, ".ico") {
		return "image/x-icon"
	}
	if ct := mime.TypeByExtension(ext); ct != "" {
		return ct
	}
	return http.DetectContentType(raw)
}

func buildAssetCache(sub fs.FS) map[string]cachedAsset {
	out := make(map[string]cachedAsset)
	_ = fs.WalkDir(sub, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || p == ".gitkeep" {
			return nil
		}
		raw, err := fs.ReadFile(sub, p)
		if err != nil {
			return nil
		}
		ext := path.Ext(p)
		item := cachedAsset{
			contentType: assetContentType(ext, raw),
			raw:         raw,
		}
		if isCompressibleExt(ext) && len(raw) >= 256 {
			var buf bytes.Buffer
			if zw, err := gzip.NewWriterLevel(&buf, gzip.BestCompression); err == nil {
				_, wErr := zw.Write(raw)
				cErr := zw.Close()
				if wErr == nil && cErr == nil && buf.Len() < len(raw) {
					item.gz = buf.Bytes()
				}
			}
		}
		out[p] = item
		return nil
	})
	return out
}

func writeCachedAsset(w http.ResponseWriter, r *http.Request, item cachedAsset, cacheControl string) {
	w.Header().Set("Content-Type", item.contentType)
	w.Header().Set("Cache-Control", cacheControl)
	if strings.Contains(cacheControl, "no-store") {
		w.Header().Set("Pragma", "no-cache")
	}
	if len(item.gz) > 0 && strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		w.Header().Set("Content-Encoding", "gzip")
		w.Header().Set("Vary", "Accept-Encoding")
		w.Header().Set("Content-Length", strconv.Itoa(len(item.gz)))
		w.WriteHeader(http.StatusOK)
		if r.Method != http.MethodHead {
			_, _ = w.Write(item.gz)
		}
		return
	}
	if len(item.gz) > 0 {
		w.Header().Set("Vary", "Accept-Encoding")
	}
	w.Header().Set("Content-Length", strconv.Itoa(len(item.raw)))
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(item.raw)
	}
}

// NewHandler constructs the HTTP handler combining API routes and the embedded SPA.
func NewHandler(version string) http.Handler {
	return newHandlerWithHooks(version, nil, nil, nil, nil)
}

func newHandlerWithHooks(
	version string,
	onShutdown func(),
	onSSEStart func(),
	onSSEEnd func(),
	onActivity func(),
) http.Handler {
	mux := http.NewServeMux()
	api := newAPIHandler(version)
	api.onShutdown = onShutdown
	api.onSSEStart = onSSEStart
	api.onSSEEnd = onSSEEnd
	api.register(mux)

	sub, err := fs.Sub(embeddedFS, "dist")
	assets := map[string]cachedAsset{}
	if err == nil {
		assets = buildAssetCache(sub)
	}

	const noStoreCC = "no-store, no-cache, must-revalidate"
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			writeJSONError(w, http.StatusNotFound, "unknown api endpoint")
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		clean := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if clean == "" || clean == "." {
			clean = "index.html"
		}
		if item, ok := assets[clean]; ok {
			cc := noStoreCC
			if strings.HasPrefix(clean, "assets/") {
				cc = "public, max-age=31536000, immutable"
			}
			writeCachedAsset(w, r, item, cc)
			return
		}
		// SPA fallback for client-side routes
		if index, ok := assets["index.html"]; ok {
			writeCachedAsset(w, r, index, noStoreCC)
			return
		}
		http.Error(w, "AgentSync WebUI assets not built; run `npm run build` in cli/web", http.StatusServiceUnavailable)
	})

	if onActivity == nil {
		return mux
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		onActivity()
		mux.ServeHTTP(w, r)
	})
}

// Serve runs the local WebUI server until ctx is cancelled, shutdown is requested,
// or all browser tabs close and IdleTimeout elapses.
func Serve(ctx context.Context, opts ServerOptions) error {
	addr := strings.TrimSpace(opts.Addr)
	if addr == "" {
		addr = "127.0.0.1:3847"
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		if existingURL, health, ok := existingAgentSyncUI(ctx, addr); ok {
			if versionsMatch(health.Version, opts.Version) {
				if opts.Stdout != nil {
					_, _ = fmt.Fprintf(opts.Stdout, "AgentSync WebUI already running at %s\n", existingURL)
				}
				if !opts.NoOpen {
					_ = openBrowser(existingURL)
				}
				return nil
			}
			if opts.Stdout != nil {
				_, _ = fmt.Fprintf(opts.Stdout, "Replacing outdated AgentSync WebUI (%s -> %s) at %s\n", health.Version, opts.Version, existingURL)
			}
			ln, err = replaceExistingUI(ctx, addr, existingURL, health.PID)
			if err != nil {
				return fmt.Errorf("replace outdated AgentSync WebUI (%s -> %s) at %s: %w", health.Version, opts.Version, existingURL, err)
			}
		} else {
			return fmt.Errorf("listen %s: %w", addr, err)
		}
	}

	serveCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	var activeSSE atomic.Int64
	var lastActivity atomic.Int64
	lastActivity.Store(time.Now().UnixNano())
	touch := func() {
		lastActivity.Store(time.Now().UnixNano())
	}

	idleTimeout := opts.IdleTimeout
	if idleTimeout == 0 {
		idleTimeout = DefaultIdleTimeout
	}
	if idleTimeout > 0 {
		go func() {
			checkInterval := idleTimeout / 4
			if checkInterval < 25*time.Millisecond {
				checkInterval = 25 * time.Millisecond
			}
			if checkInterval > 2*time.Second {
				checkInterval = 2 * time.Second
			}
			ticker := time.NewTicker(checkInterval)
			defer ticker.Stop()
			for {
				select {
				case <-serveCtx.Done():
					return
				case <-ticker.C:
					if activeSSE.Load() > 0 {
						touch()
						continue
					}
					idleFor := time.Since(time.Unix(0, lastActivity.Load()))
					if idleFor >= idleTimeout {
						if opts.Stdout != nil {
							_, _ = fmt.Fprintf(opts.Stdout, "AgentSync WebUI idle for %s with no active tabs; exiting.\n", idleTimeout)
						}
						cancel()
						return
					}
				}
			}
		}()
	}

	url := fmt.Sprintf("http://%s", ln.Addr().String())
	if opts.Stdout != nil {
		_, _ = fmt.Fprintf(opts.Stdout, "AgentSync WebUI listening at %s\n", url)
	}
	if !opts.NoOpen {
		_ = openBrowser(url)
	}

	handler := newHandlerWithHooks(
		opts.Version,
		cancel,
		func() {
			activeSSE.Add(1)
			touch()
		},
		func() {
			activeSSE.Add(-1)
			touch()
		},
		touch,
	)

	srv := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case <-serveCtx.Done():
		shutCtx, shutCancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer shutCancel()
		_ = srv.Shutdown(shutCtx)
		return nil
	case err := <-errCh:
		return err
	}
}

func versionsMatch(running, current string) bool {
	r := strings.TrimPrefix(strings.TrimSpace(running), "v")
	c := strings.TrimPrefix(strings.TrimSpace(current), "v")
	return r != "" && c != "" && r == c
}

func replaceExistingUI(ctx context.Context, addr, baseURL string, knownPID int) (net.Listener, error) {
	if !requestRemoteShutdown(ctx, baseURL) {
		_ = terminateLegacyUIProcess(ctx, addr, knownPID)
	}
	deadline := time.Now().Add(3 * time.Second)
	var lastErr error
	for time.Now().Before(deadline) {
		ln, err := net.Listen("tcp", addr)
		if err == nil {
			return ln, nil
		}
		lastErr = err
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(75 * time.Millisecond):
		}
	}
	if lastErr == nil {
		lastErr = errors.New("timed out waiting for previous UI server to release port")
	}
	return nil, lastErr
}

func requestRemoteShutdown(ctx context.Context, baseURL string) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/api/shutdown", nil)
	if err != nil {
		return false
	}
	req.Header.Set("Origin", baseURL)
	client := &http.Client{Timeout: 750 * time.Millisecond}
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	return resp.StatusCode == http.StatusOK
}

func existingAgentSyncUI(ctx context.Context, addr string) (string, healthResponse, bool) {
	host, port, err := net.SplitHostPort(strings.TrimSpace(addr))
	if err != nil {
		return "", healthResponse{}, false
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	baseURL := "http://" + net.JoinHostPort(host, port)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/api/health", nil)
	if err != nil {
		return "", healthResponse{}, false
	}
	client := &http.Client{Timeout: 750 * time.Millisecond}
	resp, err := client.Do(req)
	if err != nil {
		return "", healthResponse{}, false
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", healthResponse{}, false
	}
	var health healthResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 16*1024)).Decode(&health); err != nil {
		return "", healthResponse{}, false
	}
	if !health.OK || health.Version == "" {
		return "", healthResponse{}, false
	}
	// Older releases did not identify the service explicitly; retain support
	// for their health response while rejecting explicit non-AgentSync services.
	if health.Service != "" && health.Service != agentSyncUIService {
		return "", healthResponse{}, false
	}
	return baseURL, health, true
}

func openBrowser(url string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	return cmd.Start()
}
