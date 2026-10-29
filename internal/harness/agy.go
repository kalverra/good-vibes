package harness

import "context"

// agyAdapter runs Antigravity. Interactive sessions use `-i`; batch sessions
// use `-p` and print JSON.
type agyAdapter struct{ opts Options }

// Name returns the configured harness name.
func (agyAdapter) Name() string {
	return "agy"
}

// Run starts an Antigravity session and waits for it to end.
func (agyAdapter) Run(ctx context.Context, req Request) (Result, error) {
	return run(ctx, invocation{
		bin:     "agy",
		args:    agyArgs(req, req.Prompt),
		capture: req.Mode == Batch,
	}, req)
}

// Start builds the command for the interactive Antigravity UI without a
// prompt.
func (agyAdapter) Start(req Request) (Command, error) {
	req.Mode = Interactive
	return Command{Bin: "agy", Args: agyArgs(req, "")}, nil
}

// agyArgs builds the argv for a session. An empty interactive prompt starts
// the UI without submitting a turn.
func agyArgs(req Request, prompt string) []string {
	args := make([]string, 0, 10)
	if req.Mode == Batch {
		args = append(args, "-p", "--output-format", "json")
	} else if prompt != "" {
		args = append(args, "--prompt-interactive")
	}
	if req.Model != "" {
		args = append(args, "--model", req.Model)
	}
	if req.Session != "" {
		args = append(args, "--conversation", req.Session)
	}
	args = append(args, agyPermissionArgs(req.Permissions)...)
	if prompt != "" {
		args = append(args, prompt)
	}
	return args
}

// agyPermissionArgs maps permissions onto Antigravity's flags.
func agyPermissionArgs(permissions Permissions) []string {
	switch permissions {
	case ReadOnly:
		return []string{"--mode", "plan"}
	case Yolo:
		return []string{"--dangerously-skip-permissions"}
	default:
		return nil
	}
}
