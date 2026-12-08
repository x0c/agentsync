//go:build !windows

package webui

import (
	"context"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
)

func terminateLegacyUIProcess(ctx context.Context, addr string, knownPID int) bool {
	pid := knownPID
	if pid <= 0 {
		pid = findListeningAgentSyncPID(ctx, addr)
	}
	if pid <= 0 || pid == os.Getpid() {
		return false
	}
	proc, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	return proc.Signal(syscall.SIGTERM) == nil
}

func findListeningAgentSyncPID(ctx context.Context, addr string) int {
	_, port, err := net.SplitHostPort(strings.TrimSpace(addr))
	if err != nil || port == "" {
		return 0
	}
	out, err := exec.CommandContext(ctx, "lsof", "-nP", "-t", "-iTCP:"+port, "-sTCP:LISTEN").Output()
	if err != nil {
		return 0
	}
	for _, field := range strings.Fields(string(out)) {
		pid, err := strconv.Atoi(strings.TrimSpace(field))
		if err != nil || pid <= 0 || pid == os.Getpid() {
			continue
		}
		commOut, err := exec.CommandContext(ctx, "ps", "-p", strconv.Itoa(pid), "-o", "comm=").Output()
		if err != nil {
			continue
		}
		comm := strings.ToLower(strings.TrimSpace(string(commOut)))
		if strings.Contains(comm, "agentsync") {
			return pid
		}
	}
	return 0
}
