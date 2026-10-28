package harness

import (
	"context"
	"errors"
)

// opencodeAdapter runs OpenCode. Interactive sessions take a prompt flag;
// batch sessions use the `run` subcommand.
type opencodeAdapter struct{ opts Options }

// Name returns the configured harness name.
func (opencodeAdapter) Name() string {
	return "opencode"
}

// Run starts an OpenCode session and waits for it to end.
func (a opencodeAdapter) Run(ctx context.Context, req Request) (Result, error) {
	args := make([]string, 0, 10)
	if req.Mode == Batch {
		args = append(args, "run", "--format", "json")
	}
	if req.Model != "" {
		args = append(args, "--model", req.Model)
	}
	if req.Session != "" {
		args = append(args, "--session", req.Session)
	}
	switch req.Permissions {
	case ReadOnly:
		// OpenCode has no read-only flag. A reviewer needs an agent
		// configured without write tools, or the run would let it edit.
		if a.opts.ReadOnlyAgent == "" {
			return Result{}, errors.New(
				"opencode needs harness.opencode.readonly_agent for a read-only reviewer; " +
					"name an agent without write tools",
			)
		}
		args = append(args, "--agent", a.opts.ReadOnlyAgent)
	case Yolo:
		args = append(args, "--auto")
	}
	args = append(args, req.Prompt)
	return run(ctx, invocation{bin: "opencode", args: args, capture: req.Mode == Batch}, req)
}
