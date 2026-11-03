package harness

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// opencodeAdapter runs OpenCode. Interactive sessions use the full-screen
// command, which takes a prompt, a session, and the auto-approve flag; batch
// sessions use the `run` subcommand, which also takes a model and an agent.
// OpenCode v2 has no interactive flag for a model or an agent.
type opencodeAdapter struct{ opts Options }

// Name returns the configured harness name.
func (opencodeAdapter) Name() string {
	return "opencode"
}

// Run starts an OpenCode session and waits for it to end.
func (a opencodeAdapter) Run(ctx context.Context, req Request) (Result, error) {
	args, warning, err := a.args(req, req.Prompt)
	if err != nil {
		return Result{}, err
	}
	if warning != "" && req.Stderr != nil {
		_, _ = fmt.Fprintf(req.Stderr, "warning: %s\n", warning)
	}
	return run(ctx, invocation{bin: "opencode", args: args, capture: req.Mode == Batch}, req)
}

// Start builds the command for an interactive OpenCode session without a
// prompt.
func (a opencodeAdapter) Start(req Request) (Command, error) {
	req.Mode = Interactive
	args, warning, err := a.args(req, "")
	if err != nil {
		return Command{}, err
	}
	return Command{Bin: "opencode", Args: args, Warning: warning}, nil
}

// Models asks OpenCode for its model list. The output is one provider/model id
// per line; anything that is not a model id is skipped.
func (a opencodeAdapter) Models(ctx context.Context) ([]string, error) {
	out, err := exec.CommandContext(ctx, "opencode", "models").Output()
	if err != nil {
		return nil, fmt.Errorf("list opencode models: %w", err)
	}
	return parseModelLines(string(out)), nil
}

// parseModelLines keeps model ids from command output. A model id has no
// whitespace and names a provider, so blank lines, headers, and log lines are
// dropped instead of failing the whole list.
func parseModelLines(output string) []string {
	var models []string
	seen := map[string]bool{}
	for line := range strings.SplitSeq(output, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.ContainsAny(line, " \t") || !strings.Contains(line, "/") {
			continue
		}
		if seen[line] {
			continue
		}
		seen[line] = true
		models = append(models, line)
	}
	return models
}

// args builds the argv for a session and reports a request setting the
// interactive command cannot carry. An empty prompt opens the interactive UI
// without submitting a turn.
func (a opencodeAdapter) args(req Request, prompt string) ([]string, string, error) {
	args := make([]string, 0, 10)
	if req.Mode == Batch {
		args = append(args, "run", "--format", "json")
	}
	warning := ""
	if req.Model != "" {
		if req.Mode == Batch {
			args = append(args, "--model", req.Model)
		} else {
			// The full-screen command has no --model flag in v2; it ends with
			// "Unrecognized flag" before the first turn. The session takes the
			// model from opencode's config or the /models picker instead.
			warning = fmt.Sprintf(
				"opencode's interactive command cannot select a model; it uses opencode's "+
					"configured model, so set \"model\": %q in opencode.jsonc to use this one",
				req.Model,
			)
		}
	}
	if req.Session != "" {
		args = append(args, "--session", req.Session)
	}
	switch req.Permissions {
	case ReadOnly:
		// OpenCode has no read-only flag. A reviewer needs an agent
		// configured without write tools, or the run would let it edit.
		if a.opts.ReadOnlyAgent == "" {
			return nil, "", errors.New(
				"opencode needs harness.opencode.readonly_agent for a read-only reviewer; " +
					"name an agent without write tools",
			)
		}
		if req.Mode != Batch {
			return nil, "", fmt.Errorf(
				"opencode's interactive command cannot select the read-only agent %q; "+
					"run this role headless (implement.runner = \"headless\") or give it claude or agy",
				a.opts.ReadOnlyAgent,
			)
		}
		args = append(args, "--agent", a.opts.ReadOnlyAgent)
	case Yolo:
		args = append(args, "--auto")
	}
	switch {
	case prompt == "":
	case req.Mode == Batch:
		// `opencode run` takes the message as positional arguments.
		args = append(args, prompt)
	default:
		// The interactive command reads a positional argument as the directory
		// to start in, so the prompt must go through --prompt.
		args = append(args, "--prompt", prompt)
	}
	return args, warning, nil
}
