package agentsync

import (
	"path/filepath"
	"testing"
)

func TestZedUserTargetsUseNativeWindowsDirectoryOnly(t *testing.T) {
	appData := filepath.Join(t.TempDir(), "profile", "AppData", "Roaming")
	for _, tc := range []struct {
		goos, appData, root string
	}{
		{"darwin", appData, filepath.Join("~/.config", "zed")},
		{"linux", appData, filepath.Join("~/.config", "zed")},
		{"windows", appData, filepath.Join(appData, "Zed")},
		{"windows", "", ""},
		{"windows", filepath.Join("..", "AppData"), ""},
	} {
		rules, mcp := zedUserTargets(tc.goos, tc.appData)
		if tc.root == "" {
			if rules.Path != "" || mcp.Path != "" {
				t.Fatalf("invalid APPDATA must not redirect writes: rules=%q mcp=%q", rules.Path, mcp.Path)
			}
			continue
		}
		if rules.Path != filepath.Join(tc.root, "AGENTS.md") || mcp.Path != filepath.Join(tc.root, "settings.json") || rules.Detect != tc.root || mcp.Detect != tc.root || mcp.Mode != "key" {
			t.Fatalf("%s: wrong Zed targets: rules=%+v mcp=%+v", tc.goos, rules, mcp)
		}
	}
}
