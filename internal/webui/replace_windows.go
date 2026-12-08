//go:build windows

package webui

import (
	"context"
	"os"
)

func terminateLegacyUIProcess(_ context.Context, _ string, knownPID int) bool {
	if knownPID <= 0 || knownPID == os.Getpid() {
		return false
	}
	proc, err := os.FindProcess(knownPID)
	if err != nil {
		return false
	}
	return proc.Kill() == nil
}
