package webui

import (
	"bytes"
	"context"
	"net"
	"net/http"
	"strings"
	"testing"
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
