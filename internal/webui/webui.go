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
	"time"
)

//go:embed all:dist
var embeddedFS embed.FS

// ServerOptions configures the local AgentSync WebUI server.
type ServerOptions struct {
	Addr    string
	NoOpen  bool
	Version string
	Stdout  io.Writer
	Stderr  io.Writer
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
	mux := http.NewServeMux()
	api := newAPIHandler(version)
	api.register(mux)

	sub, err := fs.Sub(embeddedFS, "dist")
	assets := map[string]cachedAsset{}
	if err == nil {
		assets = buildAssetCache(sub)
	}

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
			cc := "no-cache"
			if strings.HasPrefix(clean, "assets/") {
				cc = "public, max-age=31536000, immutable"
			}
			writeCachedAsset(w, r, item, cc)
			return
		}
		// SPA fallback for client-side routes
		if index, ok := assets["index.html"]; ok {
			writeCachedAsset(w, r, index, "no-cache")
			return
		}
		http.Error(w, "AgentSync WebUI assets not built; run `npm run build` in cli/web", http.StatusServiceUnavailable)
	})

	return mux
}

// Serve runs the local WebUI server until ctx is cancelled.
func Serve(ctx context.Context, opts ServerOptions) error {
	addr := strings.TrimSpace(opts.Addr)
	if addr == "" {
		addr = "127.0.0.1:3847"
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		if existingURL, ok := existingAgentSyncUI(ctx, addr); ok {
			if opts.Stdout != nil {
				_, _ = fmt.Fprintf(opts.Stdout, "AgentSync WebUI already running at %s\n", existingURL)
			}
			if !opts.NoOpen {
				_ = openBrowser(existingURL)
			}
			return nil
		}
		return fmt.Errorf("listen %s: %w", addr, err)
	}
	url := fmt.Sprintf("http://%s", ln.Addr().String())
	if opts.Stdout != nil {
		_, _ = fmt.Fprintf(opts.Stdout, "AgentSync WebUI listening at %s\n", url)
	}
	if !opts.NoOpen {
		_ = openBrowser(url)
	}

	srv := &http.Server{
		Handler:           NewHandler(opts.Version),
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
	case <-ctx.Done():
		shutCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutCtx)
		return nil
	case err := <-errCh:
		return err
	}
}

func existingAgentSyncUI(ctx context.Context, addr string) (string, bool) {
	host, port, err := net.SplitHostPort(strings.TrimSpace(addr))
	if err != nil {
		return "", false
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	baseURL := "http://" + net.JoinHostPort(host, port)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/api/health", nil)
	if err != nil {
		return "", false
	}
	client := &http.Client{Timeout: 750 * time.Millisecond}
	resp, err := client.Do(req)
	if err != nil {
		return "", false
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", false
	}
	var health healthResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 16*1024)).Decode(&health); err != nil {
		return "", false
	}
	if !health.OK || health.Version == "" {
		return "", false
	}
	// Older releases did not identify the service explicitly; retain support
	// for their health response while rejecting explicit non-AgentSync services.
	if health.Service != "" && health.Service != agentSyncUIService {
		return "", false
	}
	return baseURL, true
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
