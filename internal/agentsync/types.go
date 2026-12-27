package agentsync

import "fmt"

type Options struct {
	Check    bool
	Repo     bool
	All      string
	Adopt    string
	Rollback string // "latest", YYYYMMDD-HHMMSS, or path under backups/; empty = unused
	Force    bool
	Watch    bool
	NoWatch  bool
	JSON     bool
	SkipMCP  bool // Internal: watch sets this for instruction/skill-only changes to preserve runtime MCP.
}

// Validate rejects mode combinations whose flags would otherwise be ignored.
func (opts Options) Validate() error {
	if opts.Watch && (opts.Check || opts.Repo || opts.All != "" || opts.Adopt != "" || opts.Rollback != "" || opts.Force || opts.NoWatch || opts.JSON) {
		return fmt.Errorf("--watch cannot be combined with --check, --repo, --all, --adopt, --rollback, --force, --no-watch, or --json")
	}
	if opts.Rollback != "" && (opts.Repo || opts.All != "" || opts.Adopt != "" || opts.Force) {
		return fmt.Errorf("--rollback cannot be combined with --repo, --all, --adopt, or --force")
	}
	if opts.All != "" && (opts.Repo || opts.Adopt != "") {
		return fmt.Errorf("--all cannot be combined with --repo or --adopt")
	}
	return nil
}

type Target struct {
	// Name is the stable runtime key shared with skill and MCP targets (e.g.
	// "pi"). It also selects an optional instruction overlay fragment.
	Name string
	Path string
	Mode string
	// Detect is the runtime installation directory; an empty value disables gating.
	// If a nonempty Detect path is absent, skip synchronization without creating files.
	Detect string
}

type Config struct {
	Source       string
	Targets      []Target
	SkillSource  string
	SkillTargets []SkillTarget
	// AntigravityAgentSource holds optional custom agent definitions
	// (<name>.md or <name>/agent.md). Empty falls back to antigravity/agents
	// beside the canonical source.
	AntigravityAgentSource string
	MCPSource              string
	MCPTargets             []MCPTarget
	// PolicyPath is ~/.config/agentsync/sync-policy.json (optional; missing = allow-all).
	PolicyPath string
	// InstructionOverlayDir holds optional <runtime>.md fragments that extend the
	// canonical source for one runtime only. Empty outside global mode so
	// repository and batch runs never pick up global overlays.
	InstructionOverlayDir string
	// InstructionStateDir stores last-delivered managed bodies for three-way
	// reconciliation. It is empty in repository and batch modes.
	InstructionStateDir string
}

type MCPTarget struct {
	Name    string
	Path    string
	Detect  string
	Dialect string
	Format  string
	Mode    string
}

type SkillTarget struct {
	// Name is the stable runtime key used in sync-policy.json (e.g. "codex").
	Name string
	Path string
	// Detect follows Target.Detect: skip absent runtimes without creating skill roots.
	Detect string
}

type TargetResult struct {
	Path   string `json:"path"`
	Status string `json:"status"`
	Detail string `json:"detail,omitempty"`
}

type RunReport struct {
	Source       string         `json:"source"`
	Results      []TargetResult `json:"results,omitempty"`
	SkillResults []TargetResult `json:"skillResults,omitempty"`
	MCPResults   []TargetResult `json:"mcpResults,omitempty"`
	MergeDraft   string         `json:"mergeDraft,omitempty"`
	Backups      []string       `json:"backups,omitempty"`
	Repositories int            `json:"repositories,omitempty"`
}
