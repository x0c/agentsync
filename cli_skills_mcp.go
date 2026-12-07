package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"text/tabwriter"

	"github.com/x0c/agentsync/internal/agentsync"
)

const skillUsageExtended = `Manage canonical skills and externally owned skill packages.

Usage:
  agentsync skill list [--runtime <name>] [--owner <id>] [--query <text>] [--json]
  agentsync skill get <name> [--raw] [--json]
  agentsync skill set <name> (--from <dir> | --file <path> | --stdin) [--check] [--sync] [--json]
  agentsync skill delete <name> [--check] [--sync] [--yes] [--json]

Externally owned skill packages:
  agentsync skill install <source> --owner <id> [--skill <name>] [--check] [--json]
  agentsync skill remove --owner <id> [--skill <name>] [--check] [--json]
  agentsync skill status [--owner <id>] [--skill <name>] [--json]

Aliases: ls (list), show/read (get), write/put/add (set), rm (delete).
Flags may appear before or after positional arguments.
`

const mcpUsage = `Read and manage canonical MCP servers in ~/.config/agentsync/mcp.json.

Usage:
  agentsync mcp list [--runtime <name>] [--transport <stdio|http|sse>] [--query <text>] [--json]
  agentsync mcp get <name> [--reveal-secrets] [--json]
  agentsync mcp set <name> [--transport <stdio|http|sse>] [--command <cmd>] [--arg <val>...]
                           [--cwd <dir>] [--url <url>] [--env K=V...] [--header K=V...]
                           [--from-json <path|->] [--check] [--sync] [--json]
  agentsync mcp delete <name> [--check] [--sync] [--yes] [--json]

Aliases: ls (list), show/read (get), write/put/add (set), rm/remove (delete).
Secrets (env values, header values, URL credentials/query) are redacted by default.
Flags may appear before or after positional arguments.
`

func emitJSON(stdout io.Writer, v any) int {
	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return 1
	}
	return 0
}

func isInteractiveStdin() bool {
	info, err := os.Stdin.Stat()
	if err != nil {
		return false
	}
	if (info.Mode() & os.ModeCharDevice) == 0 {
		return false
	}
	if devNull, err := os.Stat(os.DevNull); err == nil && os.SameFile(info, devNull) {
		return false
	}
	return true
}

func confirmDeletePrompt(kind, name string, jsonMode bool, stderr io.Writer) (bool, error) {
	if jsonMode || !isInteractiveStdin() {
		return false, fmt.Errorf("confirmation required in non-interactive mode; pass --yes to confirm or --check to preview")
	}
	_, _ = fmt.Fprintf(stderr, "Delete canonical %s %q? A backup will be saved first. [y/N]: ", kind, name)
	reader := bufio.NewReader(os.Stdin)
	line, err := reader.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return false, err
	}
	ans := strings.ToLower(strings.TrimSpace(line))
	return ans == "y" || ans == "yes", nil
}

func truncateText(s string, max int) string {
	s = strings.Join(strings.Fields(s), " ")
	runes := []rune(s)
	if len(runes) <= max || max <= 3 {
		return s
	}
	return string(runes[:max-3]) + "..."
}

func formatDeniedSummary(denied []string) string {
	if len(denied) == 0 {
		return "all"
	}
	return "off:" + strings.Join(denied, ",")
}

func runSkillListCLI(args []string, stderr, stdout io.Writer) int {
	rest, _ := partitionSkillArgs(args, map[string]bool{
		"runtime": true,
		"owner":   true,
		"query":   true,
	})
	var opts agentsync.SkillListOptions
	var jsonMode bool
	fs := flag.NewFlagSet("agentsync skill list", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&opts.Runtime, "runtime", "", "show skills allowed for a specific runtime")
	fs.StringVar(&opts.Owner, "owner", "", "filter by managed owner")
	fs.StringVar(&opts.Query, "query", "", "filter by name, description, or owner substring")
	fs.BoolVar(&jsonMode, "json", false, "emit structured JSON to stdout")
	fs.Usage = func() { _, _ = fmt.Fprint(stderr, skillUsageExtended) }
	if err := fs.Parse(rest); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if fs.NArg() != 0 {
		return cliDiagnostic(stderr, 2, "unexpected positional arguments %q for skill list", fs.Args())
	}
	report, err := agentsync.ListSkills(opts)
	if err != nil {
		return cliDiagnostic(stderr, 1, "%s", err)
	}
	if jsonMode {
		return emitJSON(stdout, report)
	}
	if len(report.Skills) == 0 {
		_, _ = fmt.Fprintf(stdout, "No skills found in %s\n", report.SkillsDir)
		return 0
	}
	tw := tabwriter.NewWriter(stdout, 0, 2, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "NAME\tTOKENS\tOWNER\tAVAILABILITY\tDESCRIPTION")
	for _, sk := range report.Skills {
		owner := sk.ManagedOwner
		if owner == "" {
			owner = "-"
		}
		_, _ = fmt.Fprintf(tw, "%s\t%d\t%s\t%s\t%s\n",
			sk.Name,
			sk.DescriptionTokens,
			owner,
			formatDeniedSummary(sk.DeniedRuntimes),
			truncateText(sk.Description, 60),
		)
	}
	_ = tw.Flush()
	_, _ = fmt.Fprintf(stdout, "\nTotal: %d skill(s) in %s\n", report.Total, report.SkillsDir)
	return 0
}

func runSkillGetCLI(args []string, stderr, stdout io.Writer) int {
	rest, _ := partitionSkillArgs(args, map[string]bool{})
	var rawMode, jsonMode bool
	fs := flag.NewFlagSet("agentsync skill get", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.BoolVar(&rawMode, "raw", false, "print raw SKILL.md content only")
	fs.BoolVar(&jsonMode, "json", false, "emit structured JSON to stdout")
	fs.Usage = func() { _, _ = fmt.Fprint(stderr, skillUsageExtended) }
	if err := fs.Parse(rest); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if fs.NArg() != 1 {
		return cliDiagnostic(stderr, 2, "skill get expects exactly one skill name")
	}
	detail, err := agentsync.GetSkill(fs.Arg(0))
	if err != nil {
		return cliDiagnostic(stderr, 1, "%s", err)
	}
	if jsonMode {
		return emitJSON(stdout, detail)
	}
	if rawMode {
		_, _ = fmt.Fprint(stdout, detail.Content)
		return 0
	}
	_, _ = fmt.Fprintf(stdout, "Name:         %s\n", detail.Name)
	_, _ = fmt.Fprintf(stdout, "Path:         %s\n", detail.DirPath)
	_, _ = fmt.Fprintf(stdout, "Tokens:       %d (startup index)\n", detail.DescriptionTokens)
	if detail.ManagedOwner != "" {
		_, _ = fmt.Fprintf(stdout, "Owner:        %s\n", detail.ManagedOwner)
	}
	_, _ = fmt.Fprintf(stdout, "Availability: %s\n", formatDeniedSummary(detail.DeniedRuntimes))
	_, _ = fmt.Fprintf(stdout, "Files:        %s\n", strings.Join(detail.Files, ", "))
	_, _ = fmt.Fprintf(stdout, "\n--- SKILL.md ---\n%s", detail.Content)
	if !strings.HasSuffix(detail.Content, "\n") {
		_, _ = fmt.Fprintln(stdout)
	}
	return 0
}

func runSkillSetCLI(args []string, stderr, stdout io.Writer) int {
	rest, _ := partitionSkillArgs(args, map[string]bool{
		"from": true,
		"file": true,
	})
	var fromDir, filePath string
	var useStdin, checkMode, syncMode, jsonMode bool
	fs := flag.NewFlagSet("agentsync skill set", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&fromDir, "from", "", "source skill directory containing SKILL.md")
	fs.StringVar(&filePath, "file", "", "path to a SKILL.md file to write")
	fs.BoolVar(&useStdin, "stdin", false, "read SKILL.md content from stdin")
	fs.BoolVar(&checkMode, "check", false, "preview without writing")
	fs.BoolVar(&syncMode, "sync", false, "sync installed runtimes after saving")
	fs.BoolVar(&jsonMode, "json", false, "emit structured JSON to stdout")
	fs.Usage = func() { _, _ = fmt.Fprint(stderr, skillUsageExtended) }
	if err := fs.Parse(rest); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if fs.NArg() != 1 {
		return cliDiagnostic(stderr, 2, "skill set expects exactly one skill name")
	}
	sources := 0
	if strings.TrimSpace(fromDir) != "" {
		sources++
	}
	if strings.TrimSpace(filePath) != "" {
		sources++
	}
	if useStdin {
		sources++
	}
	if sources != 1 {
		return cliDiagnostic(stderr, 2, "skill set requires exactly one of --from <dir>, --file <path>, or --stdin")
	}

	opts := agentsync.SkillPutOptions{
		Name:      fs.Arg(0),
		SourceDir: fromDir,
		Check:     checkMode,
		Sync:      syncMode,
	}
	if filePath != "" {
		data, err := os.ReadFile(filePath)
		if err != nil {
			return cliDiagnostic(stderr, 1, "read %s: %s", filePath, err)
		}
		opts.Content = data
		opts.HasInline = true
	} else if useStdin {
		data, err := io.ReadAll(os.Stdin)
		if err != nil {
			return cliDiagnostic(stderr, 1, "read stdin: %s", err)
		}
		opts.Content = data
		opts.HasInline = true
	}

	report, err := agentsync.PutSkill(opts)
	if err != nil {
		return cliDiagnostic(stderr, 1, "%s", err)
	}
	if jsonMode {
		return emitJSON(stdout, report)
	}
	verb := report.Action
	if report.Check {
		verb = "would " + verb
	}
	_, _ = fmt.Fprintf(stdout, "skill %s: %s (%s)\n", verb, report.Name, report.DirPath)
	if report.BackupStamp != "" {
		_, _ = fmt.Fprintf(stdout, "  backup: %s\n", report.BackupStamp)
	}
	if report.Synced {
		_, _ = fmt.Fprintln(stdout, "  synced: installed runtimes updated")
	}
	return 0
}

func runSkillDeleteCLI(args []string, stderr, stdout io.Writer) int {
	rest, _ := partitionSkillArgs(args, map[string]bool{})
	var checkMode, syncMode, yesMode, jsonMode bool
	fs := flag.NewFlagSet("agentsync skill delete", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.BoolVar(&checkMode, "check", false, "preview without deleting")
	fs.BoolVar(&syncMode, "sync", false, "sync installed runtimes after deleting")
	fs.BoolVar(&yesMode, "yes", false, "skip confirmation prompt")
	fs.BoolVar(&yesMode, "y", false, "shorthand for --yes")
	fs.BoolVar(&jsonMode, "json", false, "emit structured JSON to stdout")
	fs.Usage = func() { _, _ = fmt.Fprint(stderr, skillUsageExtended) }
	if err := fs.Parse(rest); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if fs.NArg() != 1 {
		return cliDiagnostic(stderr, 2, "skill delete expects exactly one skill name")
	}
	name := fs.Arg(0)

	if !checkMode && !yesMode {
		ok, err := confirmDeletePrompt("skill", name, jsonMode, stderr)
		if err != nil {
			return cliDiagnostic(stderr, 2, "%s", err)
		}
		if !ok {
			return cliDiagnostic(stderr, 1, "aborted deleting skill %q", name)
		}
	}

	report, err := agentsync.DeleteSkill(name, agentsync.SkillDeleteOptions{
		Check: checkMode,
		Sync:  syncMode,
	})
	if err != nil {
		return cliDiagnostic(stderr, 1, "%s", err)
	}
	if jsonMode {
		return emitJSON(stdout, report)
	}
	verb := "deleted"
	if report.Check {
		verb = "would delete"
	}
	_, _ = fmt.Fprintf(stdout, "skill %s: %s (%s)\n", verb, report.Name, report.DirPath)
	if report.BackupStamp != "" {
		_, _ = fmt.Fprintf(stdout, "  backup: %s (restore via `agentsync --rollback %s`)\n", report.BackupStamp, report.BackupStamp)
	}
	if report.PolicyUpdated {
		_, _ = fmt.Fprintln(stdout, "  policy: removed stale sync-policy.json references")
	}
	if report.Synced {
		_, _ = fmt.Fprintln(stdout, "  synced: installed runtimes updated")
	}
	return 0
}

func runMCPCLI(args []string, stderr, stdout io.Writer) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		_, _ = fmt.Fprint(stderr, mcpUsage)
		return 0
	}
	switch args[0] {
	case "list", "ls":
		return runMCPListCLI(args[1:], stderr, stdout)
	case "get", "show", "read":
		return runMCPGetCLI(args[1:], stderr, stdout)
	case "set", "write", "put", "add":
		return runMCPSetCLI(args[1:], stderr, stdout)
	case "delete", "rm", "remove":
		return runMCPDeleteCLI(args[1:], stderr, stdout)
	default:
		return cliDiagnostic(stderr, 2, "unknown mcp subcommand %q (expected list, get, set, or delete)", args[0])
	}
}

func runMCPListCLI(args []string, stderr, stdout io.Writer) int {
	rest, _ := partitionSkillArgs(args, map[string]bool{
		"runtime":   true,
		"transport": true,
		"query":     true,
	})
	var opts agentsync.MCPListOptions
	var jsonMode bool
	fs := flag.NewFlagSet("agentsync mcp list", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&opts.Runtime, "runtime", "", "show MCP servers allowed for a specific runtime")
	fs.StringVar(&opts.Transport, "transport", "", "filter by transport (stdio, http, sse)")
	fs.StringVar(&opts.Query, "query", "", "filter by name, command, or URL substring")
	fs.BoolVar(&jsonMode, "json", false, "emit structured JSON to stdout")
	fs.Usage = func() { _, _ = fmt.Fprint(stderr, mcpUsage) }
	if err := fs.Parse(rest); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if fs.NArg() != 0 {
		return cliDiagnostic(stderr, 2, "unexpected positional arguments %q for mcp list", fs.Args())
	}
	report, err := agentsync.ListMCPServers(opts)
	if err != nil {
		return cliDiagnostic(stderr, 1, "%s", err)
	}
	if jsonMode {
		return emitJSON(stdout, report)
	}
	if len(report.Servers) == 0 {
		_, _ = fmt.Fprintf(stdout, "No MCP servers found in %s\n", report.MCPSource)
		return 0
	}
	tw := tabwriter.NewWriter(stdout, 0, 2, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "NAME\tTRANSPORT\tTARGET\tAVAILABILITY")
	for _, srv := range report.Servers {
		target := srv.URL
		if target == "" {
			parts := append([]string{srv.Command}, srv.Args...)
			target = strings.TrimSpace(strings.Join(parts, " "))
		}
		if target == "" {
			target = "-"
		}
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n",
			srv.Name,
			srv.Transport,
			truncateText(target, 64),
			formatDeniedSummary(srv.DeniedRuntimes),
		)
	}
	_ = tw.Flush()
	_, _ = fmt.Fprintf(stdout, "\nTotal: %d MCP server(s) in %s\n", report.Total, report.MCPSource)
	return 0
}

func runMCPGetCLI(args []string, stderr, stdout io.Writer) int {
	rest, _ := partitionSkillArgs(args, map[string]bool{})
	var revealSecrets, jsonMode bool
	fs := flag.NewFlagSet("agentsync mcp get", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.BoolVar(&revealSecrets, "reveal-secrets", false, "include raw env, header, and URL values")
	fs.BoolVar(&jsonMode, "json", false, "emit structured JSON to stdout")
	fs.Usage = func() { _, _ = fmt.Fprint(stderr, mcpUsage) }
	if err := fs.Parse(rest); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if fs.NArg() != 1 {
		return cliDiagnostic(stderr, 2, "mcp get expects exactly one server name")
	}
	detail, err := agentsync.GetMCPServer(fs.Arg(0), agentsync.MCPGetOptions{
		RevealSecrets: revealSecrets,
	})
	if err != nil {
		return cliDiagnostic(stderr, 1, "%s", err)
	}
	if jsonMode {
		return emitJSON(stdout, detail)
	}
	_, _ = fmt.Fprintf(stdout, "Name:         %s\n", detail.Name)
	_, _ = fmt.Fprintf(stdout, "Transport:    %s\n", detail.Transport)
	if detail.Command != "" {
		_, _ = fmt.Fprintf(stdout, "Command:      %s\n", detail.Command)
	}
	if len(detail.Args) > 0 {
		_, _ = fmt.Fprintf(stdout, "Args:         %s\n", strings.Join(detail.Args, " "))
	}
	if detail.Cwd != "" {
		_, _ = fmt.Fprintf(stdout, "Cwd:          %s\n", detail.Cwd)
	}
	if detail.URL != "" {
		_, _ = fmt.Fprintf(stdout, "URL:          %s\n", detail.URL)
	}
	if len(detail.Env) > 0 {
		keys := make([]string, 0, len(detail.Env))
		for k := range detail.Env {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		_, _ = fmt.Fprintln(stdout, "Env:")
		for _, k := range keys {
			_, _ = fmt.Fprintf(stdout, "  %s=%s\n", k, detail.Env[k])
		}
	}
	if len(detail.Headers) > 0 {
		keys := make([]string, 0, len(detail.Headers))
		for k := range detail.Headers {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		_, _ = fmt.Fprintln(stdout, "Headers:")
		for _, k := range keys {
			_, _ = fmt.Fprintf(stdout, "  %s: %s\n", k, detail.Headers[k])
		}
	}
	_, _ = fmt.Fprintf(stdout, "Availability: %s\n", formatDeniedSummary(detail.DeniedRuntimes))
	return 0
}

func parseKeyValueFlags(items []string, flagName string) (map[string]string, error) {
	if len(items) == 0 {
		return nil, nil
	}
	out := make(map[string]string, len(items))
	for _, raw := range items {
		k, v, ok := strings.Cut(raw, "=")
		if !ok || strings.TrimSpace(k) == "" {
			return nil, fmt.Errorf("invalid --%s %q (expected KEY=VALUE)", flagName, raw)
		}
		out[strings.TrimSpace(k)] = v
	}
	return out, nil
}

func runMCPSetCLI(args []string, stderr, stdout io.Writer) int {
	rest, _ := partitionSkillArgs(args, map[string]bool{
		"transport": true,
		"command":   true,
		"arg":       true,
		"cwd":       true,
		"url":       true,
		"env":       true,
		"header":    true,
		"from-json": true,
	})
	var transport, command, cwd, serverURL, fromJSONPath string
	var argFlags, envFlags, headerFlags multiStringFlag
	var checkMode, syncMode, jsonMode bool
	fs := flag.NewFlagSet("agentsync mcp set", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&transport, "transport", "", "transport type (stdio, http, sse)")
	fs.StringVar(&command, "command", "", "executable for stdio server")
	fs.Var(&argFlags, "arg", "command argument (repeatable)")
	fs.StringVar(&cwd, "cwd", "", "working directory for stdio server")
	fs.StringVar(&serverURL, "url", "", "endpoint URL for remote server")
	fs.Var(&envFlags, "env", "environment variable KEY=VALUE (repeatable)")
	fs.Var(&headerFlags, "header", "HTTP header KEY=VALUE (repeatable)")
	fs.StringVar(&fromJSONPath, "from-json", "", "read server JSON object from file path or '-' for stdin")
	fs.BoolVar(&checkMode, "check", false, "preview without writing")
	fs.BoolVar(&syncMode, "sync", false, "sync installed runtimes after saving")
	fs.BoolVar(&jsonMode, "json", false, "emit structured JSON to stdout")
	fs.Usage = func() { _, _ = fmt.Fprint(stderr, mcpUsage) }
	if err := fs.Parse(rest); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if fs.NArg() != 1 {
		return cliDiagnostic(stderr, 2, "mcp set expects exactly one server name")
	}

	opts := agentsync.MCPUpsertOptions{
		Name:      fs.Arg(0),
		Transport: transport,
		Command:   command,
		Args:      append([]string(nil), argFlags...),
		Cwd:       cwd,
		URL:       serverURL,
		Check:     checkMode,
		Sync:      syncMode,
	}

	if strings.TrimSpace(fromJSONPath) != "" {
		var data []byte
		var err error
		if fromJSONPath == "-" {
			data, err = io.ReadAll(os.Stdin)
		} else {
			data, err = os.ReadFile(fromJSONPath)
		}
		if err != nil {
			return cliDiagnostic(stderr, 1, "read --from-json %s: %s", fromJSONPath, err)
		}
		opts.FromJSON = data
	} else {
		envMap, err := parseKeyValueFlags(envFlags, "env")
		if err != nil {
			return cliDiagnostic(stderr, 2, "%s", err)
		}
		headerMap, err := parseKeyValueFlags(headerFlags, "header")
		if err != nil {
			return cliDiagnostic(stderr, 2, "%s", err)
		}
		opts.Env = envMap
		opts.Headers = headerMap
	}

	report, err := agentsync.UpsertMCPServer(opts)
	if err != nil {
		return cliDiagnostic(stderr, 1, "%s", err)
	}
	if jsonMode {
		return emitJSON(stdout, report)
	}
	verb := report.Action
	if report.Check {
		verb = "would " + verb
	}
	_, _ = fmt.Fprintf(stdout, "mcp %s: %s (%s)\n", verb, report.Name, report.Server.Transport)
	if report.BackupStamp != "" {
		_, _ = fmt.Fprintf(stdout, "  backup: %s\n", report.BackupStamp)
	}
	if report.Synced {
		_, _ = fmt.Fprintln(stdout, "  synced: installed runtimes updated")
	}
	return 0
}

func runMCPDeleteCLI(args []string, stderr, stdout io.Writer) int {
	rest, _ := partitionSkillArgs(args, map[string]bool{})
	var checkMode, syncMode, yesMode, jsonMode bool
	fs := flag.NewFlagSet("agentsync mcp delete", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.BoolVar(&checkMode, "check", false, "preview without deleting")
	fs.BoolVar(&syncMode, "sync", false, "sync installed runtimes after deleting")
	fs.BoolVar(&yesMode, "yes", false, "skip confirmation prompt")
	fs.BoolVar(&yesMode, "y", false, "shorthand for --yes")
	fs.BoolVar(&jsonMode, "json", false, "emit structured JSON to stdout")
	fs.Usage = func() { _, _ = fmt.Fprint(stderr, mcpUsage) }
	if err := fs.Parse(rest); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if fs.NArg() != 1 {
		return cliDiagnostic(stderr, 2, "mcp delete expects exactly one server name")
	}
	name := fs.Arg(0)

	if !checkMode && !yesMode {
		ok, err := confirmDeletePrompt("MCP server", name, jsonMode, stderr)
		if err != nil {
			return cliDiagnostic(stderr, 2, "%s", err)
		}
		if !ok {
			return cliDiagnostic(stderr, 1, "aborted deleting MCP server %q", name)
		}
	}

	report, err := agentsync.DeleteMCPServer(name, agentsync.MCPDeleteOptions{
		Check: checkMode,
		Sync:  syncMode,
	})
	if err != nil {
		return cliDiagnostic(stderr, 1, "%s", err)
	}
	if jsonMode {
		return emitJSON(stdout, report)
	}
	verb := "deleted"
	if report.Check {
		verb = "would delete"
	}
	_, _ = fmt.Fprintf(stdout, "mcp %s: %s (%s)\n", verb, report.Name, report.MCPSource)
	if report.BackupStamp != "" {
		_, _ = fmt.Fprintf(stdout, "  backup: %s (restore via `agentsync --rollback %s`)\n", report.BackupStamp, report.BackupStamp)
	}
	if report.PolicyUpdated {
		_, _ = fmt.Fprintln(stdout, "  policy: removed stale sync-policy.json references")
	}
	if report.Synced {
		_, _ = fmt.Fprintln(stdout, "  synced: installed runtimes updated")
	}
	return 0
}
