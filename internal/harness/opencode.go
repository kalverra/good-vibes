package harness

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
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
	args, env, warning, err := a.args(req, req.Prompt)
	if err != nil {
		return Result{}, err
	}
	if warning != "" && req.Stderr != nil {
		_, _ = fmt.Fprintf(req.Stderr, "warning: %s\n", warning)
	}
	return run(ctx, invocation{
		bin:     "opencode",
		args:    args,
		env:     env,
		capture: req.Mode == Batch,
	}, req)
}

// Start builds the command for an interactive OpenCode session without a
// prompt.
func (a opencodeAdapter) Start(req Request) (Command, error) {
	req.Mode = Interactive
	args, env, warning, err := a.args(req, "")
	if err != nil {
		return Command{}, err
	}
	return Command{Bin: "opencode", Args: args, Env: env, Warning: warning}, nil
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

// args builds the argv and extra environment for a session and reports a
// request setting the interactive command cannot carry. An empty prompt opens
// the interactive UI without submitting a turn.
func (a opencodeAdapter) args(req Request, prompt string) ([]string, []string, string, error) {
	env, standalone := opencodeGrant(req.Dir)
	args := make([]string, 0, 11)
	if standalone {
		// A private server reads OPENCODE_CONFIG_CONTENT, which the shared
		// background service never sees.
		args = append(args, "--standalone")
	}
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
			return nil, nil, "", errors.New(
				"opencode needs harness.opencode.readonly_agent for a read-only reviewer; " +
					"name an agent without write tools",
			)
		}
		if req.Mode != Batch {
			return nil, nil, "", fmt.Errorf(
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
	return args, env, warning, nil
}

// opencodePermission is one entry in OpenCode's ordered permission list.
type opencodePermission struct {
	Action   string `json:"action"`
	Resource string `json:"resource"`
	Effect   string `json:"effect"`
}

// opencodeGrant builds the inline config that lets a session in a linked
// worktree read the main tree without editing it. OpenCode checks
// external_directory before read or edit, and the last matching rule wins, so
// the main-tree edit deny comes before the worktree edit allow: the worktree
// sits inside the main tree and must stay writable. A main-tree session gets no
// grant.
func opencodeGrant(dir string) ([]string, bool) {
	mainPaths := mainTree(dir)
	if len(mainPaths) == 0 {
		return nil, false
	}
	rules := make([]opencodePermission, 0, len(mainPaths)*2+2)
	for _, path := range mainPaths {
		rules = append(rules,
			opencodePermission{
				Action:   "external_directory",
				Resource: path + "/**",
				Effect:   "allow",
			},
			opencodePermission{
				Action:   "edit",
				Resource: path + "/**",
				Effect:   "deny",
			},
		)
	}
	for _, path := range opencodePathForms(dir) {
		rules = append(rules, opencodePermission{
			Action:   "edit",
			Resource: path + "/**",
			Effect:   "allow",
		})
	}
	payload, err := json.Marshal(map[string]any{"permissions": rules})
	if err != nil {
		return nil, false
	}
	return []string{"OPENCODE_CONFIG_CONTENT=" + string(payload)}, true
}

// opencodePathForms returns the requested folder as an absolute path and, when
// it differs, with symlinks resolved. macOS hides temporary folders behind
// /private, and OpenCode may see either spelling.
func opencodePathForms(dir string) []string {
	abs, err := filepath.Abs(dir)
	if err != nil {
		abs = dir
	}
	paths := []string{abs}
	if realDir, err := filepath.EvalSymlinks(abs); err == nil && realDir != abs && realDir != "" {
		paths = append(paths, realDir)
	}
	return paths
}
