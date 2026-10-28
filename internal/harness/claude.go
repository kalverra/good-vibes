package harness

import "context"

// claudeAdapter runs Claude Code. The prompt is a positional argument; in
// interactive mode that opens a session, and in batch mode `-p` prints and
// exits.
type claudeAdapter struct{ opts Options }

// Name returns the configured harness name.
func (claudeAdapter) Name() string {
	return "claude"
}

// Run starts a Claude Code session and waits for it to end.
func (claudeAdapter) Run(ctx context.Context, req Request) (Result, error) {
	args := make([]string, 0, 10)
	if req.Mode == Batch {
		args = append(args, "-p", "--output-format", "json")
	}
	if req.Model != "" {
		args = append(args, "--model", req.Model)
	}
	if req.Session != "" {
		args = append(args, "--resume", req.Session)
	}
	args = append(args, claudePermissionArgs(req.Permissions, req.Mode)...)
	args = append(args, req.Prompt)
	return run(ctx, invocation{bin: "claude", args: args, capture: req.Mode == Batch}, req)
}

// claudePermissionArgs maps permissions onto Claude Code's flags. Print mode
// always needs an explicit mode; an interactive edit session uses the default.
func claudePermissionArgs(permissions Permissions, mode Mode) []string {
	switch permissions {
	case ReadOnly:
		return []string{"--permission-mode", "plan"}
	case Yolo:
		return []string{"--dangerously-skip-permissions"}
	default:
		if mode == Batch {
			return []string{"--permission-mode", "acceptEdits"}
		}
		return nil
	}
}
