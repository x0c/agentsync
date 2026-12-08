package webui

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestServeReusesExistingAgentSyncUI(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: NewHandler("test-dev")}
	go func() {
		_ = srv.Serve(ln)
	}()
	defer func() { _ = srv.Close() }()

	var stdout bytes.Buffer
	err = Serve(context.Background(), ServerOptions{
		Addr:    ln.Addr().String(),
		NoOpen:  true,
		Version: "test-dev",
		Stdout:  &stdout,
	})
	if err != nil {
		t.Fatalf("expected repeated UI launch to reuse the existing server: %v", err)
	}
	if !strings.Contains(stdout.String(), "already running at http://"+ln.Addr().String()) {
		t.Fatalf("expected reuse diagnostic, got %q", stdout.String())
	}
}

func TestServeReplacesOutdatedAgentSyncUI(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()

	oldCtx, oldCancel := context.WithCancel(context.Background())
	defer oldCancel()
	oldDone := make(chan error, 1)
	go func() {
		oldDone <- Serve(oldCtx, ServerOptions{
			Addr:        addr,
			NoOpen:      true,
			Version:     "1.7.0",
			IdleTimeout: -1,
		})
	}()

	// Wait until old server is healthy
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if _, h, ok := existingAgentSyncUI(context.Background(), addr); ok && h.Version == "1.7.0" {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}

	newCtx, newCancel := context.WithCancel(context.Background())
	defer newCancel()
	var stdout bytes.Buffer
	newDone := make(chan error, 1)
	go func() {
		newDone <- Serve(newCtx, ServerOptions{
			Addr:        addr,
			NoOpen:      true,
			Version:     "1.8.1",
			IdleTimeout: -1,
			Stdout:      &stdout,
		})
	}()

	// Wait until new server replaces the old one and reports 1.8.1
	replaced := false
	deadline = time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		if _, h, ok := existingAgentSyncUI(context.Background(), addr); ok && h.Version == "1.8.1" {
			replaced = true
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	if !replaced {
		t.Fatalf("expected Serve to replace outdated UI 1.7.0 with 1.8.1; stdout=%q", stdout.String())
	}

	// Old server must have exited cleanly
	select {
	case err := <-oldDone:
		if err != nil {
			t.Fatalf("old server returned error on shutdown: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for old server to exit")
	}

	newCancel()
	if err := <-newDone; err != nil {
		t.Fatalf("new server returned error on shutdown: %v", err)
	}
}

func TestServeAutoExitsWhenIdle(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()

	var stdout bytes.Buffer
	done := make(chan error, 1)
	go func() {
		done <- Serve(context.Background(), ServerOptions{
			Addr:        addr,
			NoOpen:      true,
			Version:     "1.8.1",
			IdleTimeout: 120 * time.Millisecond,
			Stdout:      &stdout,
		})
	}()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("expected clean idle exit, got %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("expected Serve to auto-exit when idle with no active tabs")
	}
	if !strings.Contains(stdout.String(), "idle for") {
		t.Fatalf("expected idle exit message, got %q", stdout.String())
	}
}

func TestIndexHTMLUsesNoStoreCacheControl(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	NewHandler("1.8.1").ServeHTTP(rec, req)
	if rec.Code == http.StatusServiceUnavailable {
		t.Skip("embedded dist not built in this test context")
	}
	cc := rec.Header().Get("Cache-Control")
	if !strings.Contains(cc, "no-store") {
		t.Fatalf("expected index.html Cache-Control to include no-store, got %q", cc)
	}
}

func TestHealthIncludesPID(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	rec := httptest.NewRecorder()
	NewHandler("1.8.1").ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	var h healthResponse
	if err := json.NewDecoder(rec.Body).Decode(&h); err != nil {
		t.Fatal(err)
	}
	if h.Version != "1.8.1" || h.PID <= 0 {
		t.Fatalf("unexpected health response: %+v", h)
	}
}

func TestServeRejectsUnrelatedListener(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("unrelated service"))
	})}
	go func() {
		_ = srv.Serve(ln)
	}()
	defer func() { _ = srv.Close() }()

	err = Serve(context.Background(), ServerOptions{
		Addr:   ln.Addr().String(),
		NoOpen: true,
	})
	if err == nil {
		t.Fatal("expected an unrelated listener to keep failing")
	}
	if !strings.Contains(err.Error(), "listen") {
		t.Fatalf("expected the original listen error, got %v", err)
	}
}
