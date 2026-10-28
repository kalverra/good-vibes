package harness

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
)

// claudeAdapter runs Claude Code. The prompt is a positional argument, which
// opens an interactive session; `claude -p` would print and exit.
type claudeAdapter struct{}

// Name returns the configured harness name.
func (claudeAdapter) Name() string {
	return "claude"
}

// Run starts an interactive Claude Code session and waits for it to end.
func (claudeAdapter) Run(ctx context.Context, req Request) (Result, error) {
	// The prompt is one argv element, never a shell string.
	cmd := exec.CommandContext(ctx, "claude", req.Prompt) //nolint:gosec // argv, not a shell command
	cmd.Dir = req.Dir
	cmd.Stdin = req.Stdin
	cmd.Stdout = req.Stdout
	cmd.Stderr = req.Stderr

	err := cmd.Run()
	if err == nil {
		return Result{}, nil
	}
	if ctx.Err() != nil {
		return Result{}, fmt.Errorf("claude stopped: %w", ctx.Err())
	}
	if errors.Is(err, exec.ErrNotFound) {
		return Result{}, errors.New("claude is not installed; install Claude Code or pass --harness")
	}
	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		return Result{ExitCode: exit.ExitCode()}, nil
	}
	return Result{}, fmt.Errorf("start claude: %w", err)
}
