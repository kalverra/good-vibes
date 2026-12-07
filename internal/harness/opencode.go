package harness

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// OpencodeInteractiveModelIssueURL tracks OpenCode v2 rejecting --model on the
// root interactive command.
const OpencodeInteractiveModelIssueURL = "https://github.com/anomalyco/opencode/issues/56218"

// OpencodeInteractiveModelWarning explains that OpenCode's interactive command
// ignores --model, names the configured default when known, and links to the
// upstream issue.
func OpencodeInteractiveModelWarning(model, defaultModel string) string {
	if defaultModel != "" {
		return fmt.Sprintf(
			"opencode interactive ignores model selection (using default %q); "+
				"set \"model\": %q in opencode.jsonc to use this one — %s",
			defaultModel,
			model,
			OpencodeInteractiveModelIssueURL,
		)
	}
	return fmt.Sprintf(
		"opencode interactive ignores model selection and uses opencode's configured default; "+
			"set \"model\": %q in opencode.jsonc to use this one — %s",
		model,
		OpencodeInteractiveModelIssueURL,
	)
}

// OpencodeInteractiveEffortWarning explains that OpenCode's interactive command
// has no flag for a reasoning effort variant, so the selected model's own
// default applies.
func OpencodeInteractiveEffortWarning(effort string) string {
	return fmt.Sprintf(
		"opencode interactive ignores effort %q (using the model's default variant) — %s",
		effort,
		OpencodeInteractiveModelIssueURL,
	)
}

// OpencodeEffortNeedsModelWarning explains that OpenCode attaches an effort
// variant to a model, so a batch turn with no model has nothing to attach it
// to.
func OpencodeEffortNeedsModelWarning(effort string) string {
	return fmt.Sprintf(
		"opencode needs a model to apply effort %q; set a model on the role or "+
			"\"model\" in opencode.jsonc",
		effort,
	)
}

// opencodeModelWithEffort attaches an effort variant to a model id. An id that
// already names a variant wins, and an empty effort leaves the id alone.
func opencodeModelWithEffort(model, effort string) string {
	if effort == "" || model == "" || strings.Contains(model, "#") {
		return model
	}
	return model + "#" + effort
}

// opencodeAdapter runs OpenCode. Interactive sessions use the full-screen
// command, which takes a prompt, a session, and the auto-approve flag; batch
// sessions use the `run` subcommand, which also takes a model and an agent.
// OpenCode v2 has no interactive flag for a model or an agent.
type opencodeAdapter struct {
	opts Options
	// pending is the export SessionUsage just read, held so SessionCommands can
	// read the same document instead of running export twice in one turn. One
	// role adapter reads one turn at a time.
	pending *opencodeExport
}

// Name returns the configured harness name.
func (*opencodeAdapter) Name() string {
	return "opencode"
}

// Run starts an OpenCode session and waits for it to end.
func (a *opencodeAdapter) Run(ctx context.Context, req Request) (Result, error) {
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
func (a *opencodeAdapter) Start(req Request) (Command, error) {
	req.Mode = Interactive
	args, env, warning, err := a.args(req, "")
	if err != nil {
		return Command{}, err
	}
	return Command{Bin: "opencode", Args: args, Env: env, Warning: warning}, nil
}

// Models asks OpenCode for its model list. The output is one provider/model id
// per line; anything that is not a model id is skipped.
func (a *opencodeAdapter) Models(ctx context.Context) ([]string, error) {
	out, err := exec.CommandContext(ctx, "opencode", "models").Output()
	if err != nil {
		return nil, fmt.Errorf("list opencode models: %w", err)
	}
	return parseModelLines(string(out)), nil
}

// Resumes reports that --session restores a conversation in a new process.
func (*opencodeAdapter) Resumes(session string) bool {
	return session != ""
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
func (a *opencodeAdapter) args(req Request, prompt string) ([]string, []string, string, error) {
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
	model := req.Model
	if req.Mode == Batch && req.Effort != "" && model == "" {
		// An effort is a model variant, so it needs a model to ride on. A
		// configured default supplies one; otherwise the warning says why the
		// effort cannot apply.
		if defaultModel := OpencodeDefaultModel(req.Dir, nil); defaultModel != "" {
			model = defaultModel
		} else {
			warning = OpencodeEffortNeedsModelWarning(req.Effort)
		}
	}
	if model != "" {
		if req.Mode == Batch {
			args = append(args, "--model", opencodeModelWithEffort(model, req.Effort))
		} else {
			// The full-screen command has no --model flag in v2; it ends with
			// "Unrecognized flag" before the first turn. The session takes the
			// model from opencode's config or the /models picker instead, and
			// it has no variant flag either.
			defaultModel := OpencodeDefaultModel(req.Dir, nil)
			var warnings []string
			if defaultModel == "" || model != defaultModel {
				warnings = append(warnings, OpencodeInteractiveModelWarning(model, defaultModel))
			}
			if req.Effort != "" {
				warnings = append(warnings, OpencodeInteractiveEffortWarning(req.Effort))
			}
			warning = strings.Join(warnings, " ")
		}
	} else if req.Mode != Batch && req.Effort != "" {
		warning = OpencodeInteractiveEffortWarning(req.Effort)
	}
	if req.Session != "" {
		args = append(args, "--session", req.Session)
	}
	if req.System != "" && req.Session == "" && prompt != "" {
		// OpenCode has no system-prompt flag, so a fresh conversation reads the
		// system text as the first part of its prompt. A resumed conversation
		// already holds it.
		prompt = req.System + "\n\n" + prompt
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
	for _, path := range pathForms(dir) {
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

// OpencodeDefaultModel returns OpenCode's configured default model from
// OPENCODE_CONFIG_CONTENT, OPENCODE_CONFIG, project-local config files in dir,
// or user global config files. Returns "" when none is configured.
func OpencodeDefaultModel(dir string, environ []string) string {
	if environ == nil {
		environ = os.Environ()
	}
	if raw := envLookup(environ, "OPENCODE_CONFIG_CONTENT"); raw != "" {
		if model := opencodeModelFromJSONC([]byte(raw)); model != "" {
			return model
		}
	}
	if path := envLookup(environ, "OPENCODE_CONFIG"); path != "" {
		if model := opencodeModelFromFile(path); model != "" {
			return model
		}
	}
	var candidates []string
	if dir != "" {
		candidates = append(candidates,
			filepath.Join(dir, "opencode.jsonc"),
			filepath.Join(dir, "opencode.json"),
			filepath.Join(dir, ".opencode", "opencode.jsonc"),
			filepath.Join(dir, ".opencode", "opencode.json"),
		)
	}
	configHome := envLookup(environ, "XDG_CONFIG_HOME")
	if configHome == "" {
		if home := envLookup(environ, "HOME"); home != "" {
			configHome = filepath.Join(home, ".config")
		}
	}
	if configHome != "" {
		candidates = append(candidates,
			filepath.Join(configHome, "opencode", "opencode.jsonc"),
			filepath.Join(configHome, "opencode", "opencode.json"),
		)
	}
	for _, path := range candidates {
		if model := opencodeModelFromFile(path); model != "" {
			return model
		}
	}
	return ""
}

func envLookup(environ []string, key string) string {
	prefix := key + "="
	for _, e := range slices.Backward(environ) {
		if val, ok := strings.CutPrefix(e, prefix); ok {
			return val
		}
	}
	return ""
}

func opencodeModelFromFile(path string) string {
	data, err := os.ReadFile(path) //nolint:gosec // path is an opencode config file path
	if err != nil {
		return ""
	}
	return opencodeModelFromJSONC(data)
}

func opencodeModelFromJSONC(data []byte) string {
	cleaned := stripJSONC(data)
	var cfg struct {
		Model string `json:"model"`
	}
	if err := json.Unmarshal(cleaned, &cfg); err != nil {
		return ""
	}
	return strings.TrimSpace(cfg.Model)
}

// stripJSONC removes // line comments, /* */ block comments, and trailing
// commas outside string literals so JSONC parses with encoding/json.
func stripJSONC(src []byte) []byte {
	return stripTrailingCommas(stripJSONCComments(src))
}

func advanceJSONString(c byte, escaped bool) (inString, nextEscaped bool) {
	switch {
	case escaped:
		return true, false
	case c == '\\':
		return true, true
	case c == '"':
		return false, false
	default:
		return true, false
	}
}

func stripJSONCComments(src []byte) []byte {
	out := make([]byte, 0, len(src))
	inString := false
	escaped := false
	for i := 0; i < len(src); i++ {
		c := src[i]
		if inString {
			out = append(out, c)
			inString, escaped = advanceJSONString(c, escaped)
			continue
		}
		if c == '"' {
			inString = true
			out = append(out, c)
			continue
		}
		if c == '/' && i+1 < len(src) {
			if src[i+1] == '/' {
				i += 2
				for i < len(src) && src[i] != '\n' {
					i++
				}
				if i < len(src) {
					out = append(out, '\n')
				}
				continue
			}
			if src[i+1] == '*' {
				i += 2
				for i+1 < len(src) && (src[i] != '*' || src[i+1] != '/') {
					i++
				}
				i++
				continue
			}
		}
		out = append(out, c)
	}
	return out
}

func stripTrailingCommas(src []byte) []byte {
	out := make([]byte, 0, len(src))
	inString := false
	escaped := false
	for i := range src {
		c := src[i]
		if inString {
			out = append(out, c)
			inString, escaped = advanceJSONString(c, escaped)
			continue
		}
		if c == '"' {
			inString = true
			out = append(out, c)
			continue
		}
		if c == ',' {
			j := i + 1
			for j < len(src) && (src[j] == ' ' || src[j] == '\t' || src[j] == '\r' || src[j] == '\n') {
				j++
			}
			if j < len(src) && (src[j] == '}' || src[j] == ']') {
				continue
			}
		}
		out = append(out, c)
	}
	return out
}
