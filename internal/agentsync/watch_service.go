package agentsync

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

const (
	macosWatchLabel    = "top.x0c.agentsync"
	linuxWatchUnitName = "agentsync.service"
	windowsWatchTask   = "agentsync-watch"
)

// WatchServiceStatus describes the per-user background watcher service state.
type WatchServiceStatus struct {
	Platform    string `json:"platform"`
	ServicePath string `json:"servicePath,omitempty"`
	Executable  string `json:"executable,omitempty"`
	Installed   bool   `json:"installed"`
	Running     bool   `json:"running"`
	Disabled    bool   `json:"disabled"`
	Detail      string `json:"detail"`
}

var (
	watchServiceExec = func(name string, args ...string) ([]byte, error) {
		return exec.Command(name, args...).CombinedOutput()
	}
	watchServiceExecutable = os.Executable
	watchServiceGOOS       = runtime.GOOS
	watchServiceUID        = os.Getuid
)

func watchDisabledMarkerPath(cfg Config) string {
	if cfg.Source == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(cfg.Source), "state", "watch-disabled")
}

func watchEnvDisabled() bool {
	v := strings.TrimSpace(strings.ToLower(os.Getenv("AGENTSYNC_NO_WATCH")))
	if v == "1" || v == "true" || v == "yes" {
		return true
	}
	ci := strings.TrimSpace(strings.ToLower(os.Getenv("CI")))
	return ci == "1" || ci == "true" || ci == "yes"
}

func isUnderTempDir(p string) bool {
	if p == "" {
		return false
	}
	absPath, err := filepath.Abs(p)
	if err != nil {
		return false
	}
	if resolved, err := filepath.EvalSymlinks(absPath); err == nil {
		absPath = resolved
	}
	candidates := []string{os.TempDir()}
	if runtime.GOOS == "darwin" {
		candidates = append(candidates, "/tmp", "/private/tmp", "/var/folders", "/private/var/folders")
	}
	for _, tmp := range candidates {
		if tmp == "" {
			continue
		}
		absTmp, err := filepath.Abs(tmp)
		if err != nil {
			continue
		}
		if resolved, err := filepath.EvalSymlinks(absTmp); err == nil {
			absTmp = resolved
		}
		rel, err := filepath.Rel(absTmp, absPath)
		if err != nil {
			continue
		}
		if rel == "." || (!strings.HasPrefix(rel, ".."+string(filepath.Separator)) && rel != "..") {
			return true
		}
	}
	return false
}

func isIsolatedWatchEnv(cfg Config, exe string) bool {
	if isUnderTempDir(exe) || isUnderTempDir(filepath.Dir(cfg.Source)) {
		return true
	}
	if home, err := os.UserHomeDir(); err == nil && isUnderTempDir(home) {
		return true
	}
	return false
}

func resolveWatchExecutable() (string, error) {
	exe, err := watchServiceExecutable()
	if err != nil {
		return "", err
	}
	if abs, err := filepath.Abs(exe); err == nil {
		exe = abs
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return exe, nil
}

// EnsureWatchService registers and starts the per-user background watcher if
// not disabled by environment, user opt-out marker, or an isolated test home.
func EnsureWatchService(cfg Config) (WatchServiceStatus, error) {
	status := WatchServiceStatus{Platform: watchServiceGOOS}
	if watchEnvDisabled() {
		status.Disabled = true
		status.Detail = "skipped (AGENTSYNC_NO_WATCH)"
		return status, nil
	}
	if marker := watchDisabledMarkerPath(cfg); marker != "" && pathExists(marker) {
		status.Disabled = true
		status.Detail = "disabled by user"
		return status, nil
	}
	exe, err := resolveWatchExecutable()
	if err != nil {
		return status, err
	}
	status.Executable = exe
	if isIsolatedWatchEnv(cfg, exe) {
		status.Detail = "skipped (isolated temporary environment)"
		return status, nil
	}
	return enableWatchServiceFor(cfg, exe)
}

// EnableWatchService explicitly enables, registers, and starts the per-user
// background watcher, clearing any previous disable marker.
func EnableWatchService() (WatchServiceStatus, error) {
	cfg, err := defaultGlobalConfig()
	if err != nil {
		return WatchServiceStatus{Platform: watchServiceGOOS}, err
	}
	if marker := watchDisabledMarkerPath(cfg); marker != "" {
		if err := os.Remove(marker); err != nil && !os.IsNotExist(err) {
			return WatchServiceStatus{Platform: watchServiceGOOS}, err
		}
	}
	exe, err := resolveWatchExecutable()
	if err != nil {
		return WatchServiceStatus{Platform: watchServiceGOOS}, err
	}
	return enableWatchServiceFor(cfg, exe)
}

// DisableWatchService stops and removes the per-user background watcher and
// records an opt-out marker so future global syncs do not re-enable it.
func DisableWatchService() (WatchServiceStatus, error) {
	cfg, err := defaultGlobalConfig()
	if err != nil {
		return WatchServiceStatus{Platform: watchServiceGOOS}, err
	}
	status, err := disableWatchServiceFor(cfg)
	if err != nil {
		return status, err
	}
	if marker := watchDisabledMarkerPath(cfg); marker != "" {
		if err := os.MkdirAll(filepath.Dir(marker), 0o700); err != nil {
			return status, err
		}
		if err := writeFileAtomic(marker, []byte("disabled\n"), 0o600); err != nil {
			return status, err
		}
	}
	status.Disabled = true
	status.Detail = "disabled and stopped"
	return status, nil
}

// GetWatchServiceStatus inspects the per-user background watcher without
// modifying any system or user files.
func GetWatchServiceStatus() (WatchServiceStatus, error) {
	cfg, err := defaultGlobalConfig()
	if err != nil {
		return WatchServiceStatus{Platform: watchServiceGOOS}, err
	}
	return inspectWatchServiceFor(cfg)
}

func enableWatchServiceFor(cfg Config, exe string) (WatchServiceStatus, error) {
	switch watchServiceGOOS {
	case "darwin":
		return enableDarwinWatchService(cfg, exe)
	case "linux":
		return enableLinuxWatchService(cfg, exe)
	case "windows":
		return enableWindowsWatchService(exe)
	default:
		return WatchServiceStatus{
			Platform:   watchServiceGOOS,
			Executable: exe,
			Detail:     "unsupported platform",
		}, fmt.Errorf("automatic background watch service is unsupported on %s", watchServiceGOOS)
	}
}

func disableWatchServiceFor(cfg Config) (WatchServiceStatus, error) {
	switch watchServiceGOOS {
	case "darwin":
		return disableDarwinWatchService()
	case "linux":
		return disableLinuxWatchService()
	case "windows":
		return disableWindowsWatchService()
	default:
		return WatchServiceStatus{Platform: watchServiceGOOS, Detail: "unsupported platform"}, nil
	}
}

func inspectWatchServiceFor(cfg Config) (WatchServiceStatus, error) {
	disabled := false
	if marker := watchDisabledMarkerPath(cfg); marker != "" && pathExists(marker) {
		disabled = true
	}
	var status WatchServiceStatus
	var err error
	switch watchServiceGOOS {
	case "darwin":
		status, err = inspectDarwinWatchService()
	case "linux":
		status, err = inspectLinuxWatchService()
	case "windows":
		status, err = inspectWindowsWatchService()
	default:
		status = WatchServiceStatus{Platform: watchServiceGOOS, Detail: "unsupported platform"}
	}
	if err != nil {
		return status, err
	}
	status.Disabled = disabled
	if disabled && !status.Running {
		status.Detail = "disabled"
	}
	return status, nil
}

func darwinPlistPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Library", "LaunchAgents", macosWatchLabel+".plist"), nil
}

func darwinLaunchDomain() string {
	return "gui/" + strconv.Itoa(watchServiceUID())
}

func xmlEscapeString(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

func renderDarwinPlist(exe, outLog, errLog string) []byte {
	return []byte(fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>%s</string>
	<key>ProgramArguments</key>
	<array>
		<string>%s</string>
		<string>--watch</string>
	</array>
	<key>RunAtLoad</key>
	<true/>
	<key>KeepAlive</key>
	<true/>
	<key>StandardOutPath</key>
	<string>%s</string>
	<key>StandardErrorPath</key>
	<string>%s</string>
</dict>
</plist>
`, macosWatchLabel, xmlEscapeString(exe), xmlEscapeString(outLog), xmlEscapeString(errLog)))
}

func enableDarwinWatchService(cfg Config, exe string) (WatchServiceStatus, error) {
	plistPath, err := darwinPlistPath()
	if err != nil {
		return WatchServiceStatus{Platform: "darwin", Executable: exe}, err
	}
	logDir := filepath.Join(filepath.Dir(cfg.Source), "logs")
	if err := os.MkdirAll(logDir, 0o700); err != nil {
		return WatchServiceStatus{Platform: "darwin", ServicePath: plistPath, Executable: exe}, err
	}
	desired := renderDarwinPlist(exe, filepath.Join(logDir, "watch.out.log"), filepath.Join(logDir, "watch.err.log"))
	existing, readErr := os.ReadFile(plistPath)
	unchanged := readErr == nil && bytes.Equal(existing, desired)

	domain := darwinLaunchDomain()
	target := domain + "/" + macosWatchLabel
	_, printErr := watchServiceExec("launchctl", "print", target)
	if unchanged && printErr == nil {
		return WatchServiceStatus{
			Platform:    "darwin",
			ServicePath: plistPath,
			Executable:  exe,
			Installed:   true,
			Running:     true,
			Detail:      "already running",
		}, nil
	}
	if err := os.MkdirAll(filepath.Dir(plistPath), 0o755); err != nil {
		return WatchServiceStatus{Platform: "darwin", ServicePath: plistPath, Executable: exe}, err
	}
	if err := writeFileAtomic(plistPath, desired, 0o644); err != nil {
		return WatchServiceStatus{Platform: "darwin", ServicePath: plistPath, Executable: exe}, err
	}
	_, _ = watchServiceExec("launchctl", "bootout", target)
	if out, err := watchServiceExec("launchctl", "bootstrap", domain, plistPath); err != nil {
		return WatchServiceStatus{Platform: "darwin", ServicePath: plistPath, Executable: exe, Installed: true}, fmt.Errorf("launchctl bootstrap failed: %s (%w)", strings.TrimSpace(string(out)), err)
	}
	if out, err := watchServiceExec("launchctl", "kickstart", "-k", target); err != nil {
		return WatchServiceStatus{Platform: "darwin", ServicePath: plistPath, Executable: exe, Installed: true}, fmt.Errorf("launchctl kickstart failed: %s (%w)", strings.TrimSpace(string(out)), err)
	}
	return WatchServiceStatus{
		Platform:    "darwin",
		ServicePath: plistPath,
		Executable:  exe,
		Installed:   true,
		Running:     true,
		Detail:      "enabled and started",
	}, nil
}

func disableDarwinWatchService() (WatchServiceStatus, error) {
	plistPath, err := darwinPlistPath()
	if err != nil {
		return WatchServiceStatus{Platform: "darwin"}, err
	}
	target := darwinLaunchDomain() + "/" + macosWatchLabel
	_, _ = watchServiceExec("launchctl", "bootout", target)
	if err := os.Remove(plistPath); err != nil && !os.IsNotExist(err) {
		return WatchServiceStatus{Platform: "darwin", ServicePath: plistPath}, err
	}
	return WatchServiceStatus{Platform: "darwin", ServicePath: plistPath}, nil
}

func inspectDarwinWatchService() (WatchServiceStatus, error) {
	plistPath, err := darwinPlistPath()
	if err != nil {
		return WatchServiceStatus{Platform: "darwin"}, err
	}
	installed := pathExists(plistPath)
	_, printErr := watchServiceExec("launchctl", "print", darwinLaunchDomain()+"/"+macosWatchLabel)
	running := printErr == nil
	detail := "not installed"
	if installed && running {
		detail = "running"
	} else if installed {
		detail = "installed (not running)"
	}
	return WatchServiceStatus{
		Platform:    "darwin",
		ServicePath: plistPath,
		Installed:   installed,
		Running:     running,
		Detail:      detail,
	}, nil
}

func linuxSystemdUnitPath() (string, error) {
	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
		return filepath.Join(xdg, "systemd", "user", linuxWatchUnitName), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "systemd", "user", linuxWatchUnitName), nil
}

func renderLinuxSystemdUnit(exe, home string) []byte {
	return []byte(fmt.Sprintf(`[Unit]
Description=agentsync watch (global instructions, skills, MCP)
Documentation=https://github.com/x0c/agentsync

[Service]
Type=simple
ExecStart="%s" --watch
Restart=on-failure
RestartSec=5
Environment=HOME=%s

[Install]
WantedBy=default.target
`, exe, home))
}

func enableLinuxWatchService(_ Config, exe string) (WatchServiceStatus, error) {
	unitPath, err := linuxSystemdUnitPath()
	if err != nil {
		return WatchServiceStatus{Platform: "linux", Executable: exe}, err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return WatchServiceStatus{Platform: "linux", ServicePath: unitPath, Executable: exe}, err
	}
	desired := renderLinuxSystemdUnit(exe, home)
	existing, readErr := os.ReadFile(unitPath)
	unchanged := readErr == nil && bytes.Equal(existing, desired)
	_, activeErr := watchServiceExec("systemctl", "--user", "is-active", "--quiet", linuxWatchUnitName)
	if unchanged && activeErr == nil {
		return WatchServiceStatus{
			Platform:    "linux",
			ServicePath: unitPath,
			Executable:  exe,
			Installed:   true,
			Running:     true,
			Detail:      "already running",
		}, nil
	}
	if err := os.MkdirAll(filepath.Dir(unitPath), 0o755); err != nil {
		return WatchServiceStatus{Platform: "linux", ServicePath: unitPath, Executable: exe}, err
	}
	if err := writeFileAtomic(unitPath, desired, 0o644); err != nil {
		return WatchServiceStatus{Platform: "linux", ServicePath: unitPath, Executable: exe}, err
	}
	if out, err := watchServiceExec("systemctl", "--user", "daemon-reload"); err != nil {
		return WatchServiceStatus{Platform: "linux", ServicePath: unitPath, Executable: exe, Installed: true}, fmt.Errorf("systemctl daemon-reload failed: %s (%w)", strings.TrimSpace(string(out)), err)
	}
	if out, err := watchServiceExec("systemctl", "--user", "enable", "--now", linuxWatchUnitName); err != nil {
		return WatchServiceStatus{Platform: "linux", ServicePath: unitPath, Executable: exe, Installed: true}, fmt.Errorf("systemctl enable --now failed: %s (%w)", strings.TrimSpace(string(out)), err)
	}
	if !unchanged && activeErr == nil {
		if out, err := watchServiceExec("systemctl", "--user", "restart", linuxWatchUnitName); err != nil {
			return WatchServiceStatus{Platform: "linux", ServicePath: unitPath, Executable: exe, Installed: true}, fmt.Errorf("systemctl restart failed: %s (%w)", strings.TrimSpace(string(out)), err)
		}
	}
	return WatchServiceStatus{
		Platform:    "linux",
		ServicePath: unitPath,
		Executable:  exe,
		Installed:   true,
		Running:     true,
		Detail:      "enabled and started",
	}, nil
}

func disableLinuxWatchService() (WatchServiceStatus, error) {
	unitPath, err := linuxSystemdUnitPath()
	if err != nil {
		return WatchServiceStatus{Platform: "linux"}, err
	}
	_, _ = watchServiceExec("systemctl", "--user", "disable", "--now", linuxWatchUnitName)
	if err := os.Remove(unitPath); err != nil && !os.IsNotExist(err) {
		return WatchServiceStatus{Platform: "linux", ServicePath: unitPath}, err
	}
	_, _ = watchServiceExec("systemctl", "--user", "daemon-reload")
	return WatchServiceStatus{Platform: "linux", ServicePath: unitPath}, nil
}

func inspectLinuxWatchService() (WatchServiceStatus, error) {
	unitPath, err := linuxSystemdUnitPath()
	if err != nil {
		return WatchServiceStatus{Platform: "linux"}, err
	}
	installed := pathExists(unitPath)
	_, activeErr := watchServiceExec("systemctl", "--user", "is-active", "--quiet", linuxWatchUnitName)
	running := activeErr == nil
	detail := "not installed"
	if installed && running {
		detail = "running"
	} else if installed {
		detail = "installed (not running)"
	}
	return WatchServiceStatus{
		Platform:    "linux",
		ServicePath: unitPath,
		Installed:   installed,
		Running:     running,
		Detail:      detail,
	}, nil
}

func enableWindowsWatchService(exe string) (WatchServiceStatus, error) {
	status := WatchServiceStatus{Platform: "windows", ServicePath: windowsWatchTask, Executable: exe}
	cmd := fmt.Sprintf(`"%s" --watch`, exe)
	if out, err := watchServiceExec("schtasks", "/Create", "/F", "/SC", "ONLOGON", "/RL", "LIMITED", "/TN", windowsWatchTask, "/TR", cmd); err != nil {
		return status, fmt.Errorf("schtasks /Create failed: %s (%w)", strings.TrimSpace(string(out)), err)
	}
	status.Installed = true
	if _, err := watchServiceExec("schtasks", "/Run", "/TN", windowsWatchTask); err == nil {
		status.Running = true
	}
	status.Detail = "enabled and started"
	return status, nil
}

func disableWindowsWatchService() (WatchServiceStatus, error) {
	_, _ = watchServiceExec("schtasks", "/End", "/TN", windowsWatchTask)
	_, _ = watchServiceExec("schtasks", "/Delete", "/F", "/TN", windowsWatchTask)
	return WatchServiceStatus{Platform: "windows", ServicePath: windowsWatchTask}, nil
}

func inspectWindowsWatchService() (WatchServiceStatus, error) {
	out, err := watchServiceExec("schtasks", "/Query", "/TN", windowsWatchTask, "/FO", "LIST")
	if err != nil {
		return WatchServiceStatus{Platform: "windows", ServicePath: windowsWatchTask, Detail: "not installed"}, nil
	}
	running := strings.Contains(string(out), "Running")
	detail := "installed"
	if running {
		detail = "running"
	}
	return WatchServiceStatus{
		Platform:    "windows",
		ServicePath: windowsWatchTask,
		Installed:   true,
		Running:     running,
		Detail:      detail,
	}, nil
}
