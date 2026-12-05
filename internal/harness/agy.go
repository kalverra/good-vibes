package harness

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
)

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

// Models asks Antigravity for its model slugs. Each row pairs a slug with a
// display name, separated by a tab; progress and diagnostics go to stderr.
func (agyAdapter) Models(ctx context.Context) ([]string, error) {
	out, err := exec.CommandContext(ctx, "agy", "models").Output()
	if err != nil {
		return nil, fmt.Errorf("list agy models: %w", err)
	}
	return parseAgyModels(string(out)), nil
}

// parseAgyModels keeps the slug from each `agy models` row. A row without a
// tab is progress text or a header, not a model, so it is skipped.
func parseAgyModels(output string) []string {
	var models []string
	seen := map[string]bool{}
	for line := range strings.SplitSeq(output, "\n") {
		slug, _, ok := strings.Cut(line, "\t")
		slug = strings.TrimSpace(slug)
		if !ok || slug == "" || seen[slug] {
			continue
		}
		seen[slug] = true
		models = append(models, slug)
	}
	return models
}

// agyArgs builds the argv for a session. An empty interactive prompt starts
// the UI without submitting a turn.
func agyArgs(req Request, prompt string) []string {
	args := make([]string, 0, 12)
	if req.Mode == Batch {
		// --print takes the next argument as its prompt, so the output format
		// must come first and the prompt must be attached with "=".
		args = append(args, "--output-format", "stream-json")
	}
	if settings := agySettings(req.Dir); settings != "" {
		args = append(args, "--settings", settings)
	}
	if req.Model != "" {
		args = append(args, "--model", req.Model)
	}
	if req.Session != "" {
		args = append(args, "--conversation", req.Session)
	}
	args = append(args, agyPermissionArgs(req.Permissions)...)
	if req.System != "" && req.Session == "" && prompt != "" {
		// Antigravity has no system-prompt flag, so a fresh conversation reads
		// the system text as the first part of its prompt. A resumed
		// conversation already holds it.
		prompt = req.System + "\n\n" + prompt
	}
	if prompt != "" {
		if req.Mode == Batch {
			args = append(args, "-p="+prompt)
		} else {
			// --prompt-interactive takes a value, so attach the prompt with "=".
			args = append(args, "--prompt-interactive="+prompt)
		}
	}
	return args
}

// agySettings builds a JSON payload for Antigravity's --settings flag.
// Pre-trusting the requested working directory avoids interactive startup
// dialogs in new or temporary git worktrees. A session in a linked worktree
// also gets a read_file rule for the main tree, where the run record and change
// folder live, without gaining edits there.
func agySettings(dir string) string {
	if dir == "" {
		return ""
	}
	settings := map[string]any{
		"trustedWorkspaces": pathForms(dir),
	}
	if paths := mainTree(dir); len(paths) > 0 {
		allow := make([]string, 0, len(paths))
		for _, path := range paths {
			// agy's read rule names a folder, with no wildcard.
			allow = append(allow, "read_file("+path+")")
		}
		settings["permissions"] = map[string]any{"allow": allow}
	}
	payload, err := json.Marshal(settings)
	if err != nil {
		return ""
	}
	return string(payload)
}

// agyPermissionArgs maps permissions onto Antigravity's flags.
func agyPermissionArgs(permissions Permissions) []string {
	switch permissions {
	case ReadOnly:
		return []string{"--mode", "plan"}
	case Yolo:
		return []string{"--dangerously-skip-permissions"}
	default:
		return []string{"--mode", "accept-edits"}
	}
}
