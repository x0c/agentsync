package agentsync

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWatchServiceDarwinEnableIdempotentDisableAndOptOut(t *testing.T) {
	t.Setenv("CI", "")
	home := hardeningHome(t)
	cfg, err := defaultGlobalConfig()
	if err != nil {
		t.Fatal(err)
	}
	oldExec, oldExe, oldOS, oldUID := watchServiceExec, watchServiceExecutable, watchServiceGOOS, watchServiceUID
	t.Cleanup(func() {
		watchServiceExec, watchServiceExecutable, watchServiceGOOS, watchServiceUID = oldExec, oldExe, oldOS, oldUID
	})
	watchServiceGOOS = "darwin"
	watchServiceUID = func() int { return 501 }
	exePath := filepath.Join(home, "bin", "agentsync")
	watchServiceExecutable = func() (string, error) { return exePath, nil }

	loaded := false
	var calls []string
	watchServiceExec = func(name string, args ...string) ([]byte, error) {
		cmd := name + " " + strings.Join(args, " ")
		calls = append(calls, cmd)
		if name == "launchctl" && len(args) > 0 {
			switch args[0] {
			case "print":
				if !loaded {
					return []byte("not loaded"), errors.New("exit 113")
				}
				return []byte("state = running"), nil
			case "bootstrap":
				loaded = true
				return nil, nil
			case "bootout":
				loaded = false
				return nil, nil
			case "kickstart":
				return nil, nil
			}
		}
		return nil, nil
	}

	status, err := EnableWatchService()
	if err != nil {
		t.Fatalf("EnableWatchService failed: %v", err)
	}
	if !status.Installed || !status.Running || status.Detail != "enabled and started" {
		t.Fatalf("unexpected enable status: %+v", status)
	}
	plistPath := filepath.Join(home, "Library", "LaunchAgents", macosWatchLabel+".plist")
	plist := hardeningRead(t, plistPath)
	if !strings.Contains(plist, "<string>"+exePath+"</string>") || !strings.Contains(plist, "<string>--watch</string>") {
		t.Fatalf("unexpected plist contents:\n%s", plist)
	}

	// Second enable with unchanged plist and running service is a no-op.
	calls = nil
	status, err = EnableWatchService()
	if err != nil {
		t.Fatalf("second EnableWatchService failed: %v", err)
	}
	if status.Detail != "already running" {
		t.Fatalf("expected already running, got %+v", status)
	}
	if len(calls) != 1 || !strings.HasPrefix(calls[0], "launchctl print ") {
		t.Fatalf("idempotent enable should only inspect launchctl: %+v", calls)
	}

	// Status reports running.
	status, err = GetWatchServiceStatus()
	if err != nil || !status.Installed || !status.Running || status.Disabled {
		t.Fatalf("unexpected status while running: %+v, err=%v", status, err)
	}

	// Disable removes plist, stops service, and writes opt-out marker.
	status, err = DisableWatchService()
	if err != nil {
		t.Fatalf("DisableWatchService failed: %v", err)
	}
	if !status.Disabled || pathExists(plistPath) {
		t.Fatalf("disable did not clean up plist or mark disabled: %+v", status)
	}
	if !pathExists(watchDisabledMarkerPath(cfg)) {
		t.Fatalf("disable did not write opt-out marker")
	}

	// EnsureWatchService respects the opt-out marker.
	calls = nil
	status, err = EnsureWatchService(cfg)
	if err != nil || !status.Disabled || status.Detail != "disabled by user" {
		t.Fatalf("EnsureWatchService ignored disable marker: %+v, err=%v", status, err)
	}
	if len(calls) != 0 {
		t.Fatalf("EnsureWatchService should not invoke launchctl when disabled: %+v", calls)
	}
}

func TestWatchServiceLinuxEnableUpgradeAndDisable(t *testing.T) {
	home := hardeningHome(t)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	oldExec, oldExe, oldOS := watchServiceExec, watchServiceExecutable, watchServiceGOOS
	t.Cleanup(func() {
		watchServiceExec, watchServiceExecutable, watchServiceGOOS = oldExec, oldExe, oldOS
	})
	watchServiceGOOS = "linux"
	exe := filepath.Join(home, "bin", "agentsync")
	watchServiceExecutable = func() (string, error) { return exe, nil }

	active := false
	var calls []string
	watchServiceExec = func(name string, args ...string) ([]byte, error) {
		calls = append(calls, name+" "+strings.Join(args, " "))
		if name == "systemctl" && len(args) >= 2 {
			switch args[1] {
			case "is-active":
				if !active {
					return nil, errors.New("inactive")
				}
				return nil, nil
			case "enable":
				active = true
				return nil, nil
			case "disable":
				active = false
				return nil, nil
			}
		}
		return nil, nil
	}

	status, err := EnableWatchService()
	if err != nil || !status.Installed || !status.Running {
		t.Fatalf("linux enable failed: %+v, err=%v", status, err)
	}
	unitPath := filepath.Join(home, ".config", "systemd", "user", linuxWatchUnitName)
	if got := hardeningRead(t, unitPath); !strings.Contains(got, `ExecStart="`+exe+`" --watch`) {
		t.Fatalf("unexpected systemd unit:\n%s", got)
	}

	// Binary path change restarts the already-active service.
	exe = filepath.Join(home, "bin2", "agentsync")
	calls = nil
	if _, err := EnableWatchService(); err != nil {
		t.Fatalf("linux upgrade enable failed: %v", err)
	}
	restarted := false
	for _, c := range calls {
		if strings.Contains(c, "systemctl --user restart ") {
			restarted = true
		}
	}
	if !restarted {
		t.Fatalf("expected systemctl restart after binary path change, got %+v", calls)
	}

	if _, err := DisableWatchService(); err != nil {
		t.Fatalf("linux disable failed: %v", err)
	}
	if pathExists(unitPath) {
		t.Fatalf("systemd unit was not removed on disable")
	}
}

func TestWatchServiceWindowsEnableInspectDisable(t *testing.T) {
	_ = hardeningHome(t)
	oldExec, oldExe, oldOS := watchServiceExec, watchServiceExecutable, watchServiceGOOS
	t.Cleanup(func() {
		watchServiceExec, watchServiceExecutable, watchServiceGOOS = oldExec, oldExe, oldOS
	})
	watchServiceGOOS = "windows"
	watchServiceExecutable = func() (string, error) { return `C:\Tools\agentsync.exe`, nil }

	exists := false
	watchServiceExec = func(name string, args ...string) ([]byte, error) {
		if name == "schtasks" && len(args) > 0 {
			switch args[0] {
			case "/Create":
				exists = true
				return []byte("SUCCESS"), nil
			case "/Run":
				return []byte("SUCCESS"), nil
			case "/Query":
				if !exists {
					return nil, errors.New("not found")
				}
				return []byte("Status: Running\n"), nil
			case "/Delete":
				exists = false
				return []byte("SUCCESS"), nil
			}
		}
		return nil, nil
	}

	status, err := EnableWatchService()
	if err != nil || !status.Installed || !status.Running {
		t.Fatalf("windows enable failed: %+v, err=%v", status, err)
	}
	status, err = GetWatchServiceStatus()
	if err != nil || !status.Installed || !status.Running {
		t.Fatalf("windows status failed: %+v, err=%v", status, err)
	}
	if _, err := DisableWatchService(); err != nil {
		t.Fatalf("windows disable failed: %v", err)
	}
	status, err = GetWatchServiceStatus()
	if err != nil || status.Installed {
		t.Fatalf("windows status after disable should not be installed: %+v, err=%v", status, err)
	}
}

func TestEnsureWatchServiceSkipsIsolatedTempAndEnvOptOut(t *testing.T) {
	_ = hardeningHome(t)
	cfg, err := defaultGlobalConfig()
	if err != nil {
		t.Fatal(err)
	}
	oldExec := watchServiceExec
	t.Cleanup(func() { watchServiceExec = oldExec })
	called := false
	watchServiceExec = func(name string, args ...string) ([]byte, error) {
		called = true
		return nil, nil
	}

	// Temporary home from hardeningHome must never invoke host service managers.
	t.Setenv("CI", "")
	status, err := EnsureWatchService(cfg)
	if err != nil || status.Detail != "skipped (isolated temporary environment)" {
		t.Fatalf("isolated temp env should be skipped: %+v, err=%v", status, err)
	}
	if called {
		t.Fatalf("host service manager was called in isolated temp env")
	}

	// AGENTSYNC_NO_WATCH=1 also skips without calling service managers.
	t.Setenv("AGENTSYNC_NO_WATCH", "1")
	status, err = EnsureWatchService(cfg)
	if err != nil || !status.Disabled || status.Detail != "skipped (AGENTSYNC_NO_WATCH)" {
		t.Fatalf("AGENTSYNC_NO_WATCH should skip: %+v, err=%v", status, err)
	}
	if called {
		t.Fatalf("host service manager was called when AGENTSYNC_NO_WATCH=1")
	}
}

func TestWatchOptionsRejectNoWatchWithWatch(t *testing.T) {
	if err := (Options{Watch: true, NoWatch: true}).Validate(); err == nil {
		t.Fatal("expected error combining --watch and --no-watch")
	}
	if os.Getenv("AGENTSYNC_NO_WATCH") != "" {
		t.Fatalf("unexpected leaked env")
	}
}

func TestWatchServiceStatusJSONKeys(t *testing.T) {
	raw, err := json.Marshal(WatchServiceStatus{
		Platform:    "darwin",
		ServicePath: "/tmp/top.x0c.agentsync.plist",
		Installed:   true,
		Running:     true,
		Disabled:    false,
		Detail:      "running",
	})
	if err != nil {
		t.Fatalf("marshal WatchServiceStatus: %v", err)
	}
	var got map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("unmarshal WatchServiceStatus: %v", err)
	}
	for _, key := range []string{"platform", "servicePath", "installed", "running", "disabled", "detail"} {
		if _, ok := got[key]; !ok {
			t.Fatalf("expected camelCase JSON key %q in %s", key, string(raw))
		}
	}
	if got["running"] != true {
		t.Fatalf("expected running=true, got %#v", got["running"])
	}
}
