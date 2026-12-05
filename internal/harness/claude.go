package harness

import (
	"context"
	"encoding/json"
	"slices"
)

// claudeModels is the built-in model list. Claude Code has no list command, so
// discovery uses the current models and the config tiers and free-text entry
// cover any model it misses. Update this list when Claude Code's latest models
// change, and bump discover.CacheVersion so old caches do not keep the old list.
var claudeModels = []string{
	"claude-opus-5-5",
	"claude-sonnet-5-5",
	"claude-haiku-5-5",
}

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
	return run(ctx, invocation{
		bin:     "claude",
		args:    claudeArgs(req, req.Prompt),
		capture: req.Mode == Batch,
	}, req)
}

// Start builds the command for an interactive Claude Code session without a
// prompt. A session pin asks Claude Code to open the conversation with that id,
// so the runner can find its log.
func (claudeAdapter) Start(req Request) (Command, error) {
	req.Mode = Interactive
	args := claudeArgs(req, "")
	if req.SessionPin != "" {
		args = append(args, "--session-id", req.SessionPin)
	}
	return Command{Bin: "claude", Args: args}, nil
}

// Models returns the built-in Claude model list. It needs no CLI or network
// call, so discovery stays fast.
func (claudeAdapter) Models(context.Context) ([]string, error) {
	return slices.Clone(claudeModels), nil
}

// Resumes reports that --resume restores a conversation in a new process.
func (claudeAdapter) Resumes(session string) bool {
	return session != ""
}

// SystemInStart reports that Start carries Request.System with
// --append-system-prompt, so a hosted runner does not repeat it in the prompt.
func (claudeAdapter) SystemInStart() bool {
	return true
}

// claudeArgs builds the argv for a session. An empty prompt starts the
// interactive UI without submitting a turn.
func claudeArgs(req Request, prompt string) []string {
	args := make([]string, 0, 10)
	if req.Mode == Batch {
		// stream-json publishes tool calls and the session id while the turn
		// runs; --verbose is required with print mode.
		args = append(args, "-p", "--output-format", "stream-json", "--verbose")
	}
	if req.Model != "" {
		args = append(args, "--model", req.Model)
	}
	if req.Effort != "" {
		args = append(args, "--effort", req.Effort)
	}
	if req.Session != "" {
		args = append(args, "--resume", req.Session)
	}
	if req.System != "" {
		// The system text is run-constant, so it stays in Claude Code's cached
		// prefix. Excluding the dynamic sections keeps that prefix stable.
		args = append(args,
			"--append-system-prompt", req.System,
			"--exclude-dynamic-system-prompt-sections",
		)
	}
	args = append(args, claudePermissionArgs(req.Permissions, req.Mode)...)
	if settings := claudeSettings(req.Dir); settings != "" {
		args = append(args, "--settings", settings)
	}
	if prompt != "" {
		args = append(args, prompt)
	}
	return args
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

// claudeSettings builds a JSON payload for Claude Code's --settings flag. A
// session in a linked worktree can read the main tree, where the run record and
// change folder live, without gaining edits there: Read covers Read, Grep, and
// Glob, while --add-dir would also allow edits.
func claudeSettings(dir string) string {
	paths := mainTree(dir)
	if len(paths) == 0 {
		return ""
	}
	allow := make([]string, 0, len(paths))
	for _, path := range paths {
		// Claude's absolute form is a path with two leading slashes.
		allow = append(allow, "Read(/"+path+"/**)")
	}
	payload, err := json.Marshal(map[string]any{
		"permissions": map[string]any{"allow": allow},
	})
	if err != nil {
		return ""
	}
	return string(payload)
}
