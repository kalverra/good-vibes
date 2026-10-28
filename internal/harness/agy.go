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
	args := make([]string, 0, 10)
	if req.Mode == Batch {
		args = append(args, "-p", "--output-format", "json")
	} else {
		args = append(args, "--prompt-interactive")
	}
	if req.Model != "" {
		args = append(args, "--model", req.Model)
	}
	if req.Session != "" {
		args = append(args, "--conversation", req.Session)
	}
	args = append(args, agyPermissionArgs(req.Permissions)...)
	args = append(args, req.Prompt)
	return run(ctx, invocation{bin: "agy", args: args, capture: req.Mode == Batch}, req)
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
