package runner

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/kalverra/good-vibes/internal/harness"
)

// client is the legacy herdr CLI surface this package uses. Every command
// returns a JSON envelope with a result, or an error. Errors may arrive on
// stderr with a non-zero exit, so the client keeps both streams.
type client struct {
	command func(ctx context.Context, args ...string) (stdout, stderr []byte, err error)
}

// paneInfo is the part of Herdr's pane view this runner uses.
type paneInfo struct {
	PaneID string `json:"pane_id"`
	Cwd    string `json:"cwd"`
}

// result is the decoded body of a successful call. Commands fill the fields
// they return.
type result struct {
	Agent *agentInfo `json:"agent"`
	Pane  *paneInfo  `json:"pane"`
}

// envelope is the shape every herdr CLI command prints.
type envelope struct {
	Result json.RawMessage `json:"result"`
	Error  *callError      `json:"error"`
}

// callError is a herdr API error. It arrives with exit code zero, so the
// envelope, not the process status, decides failure.
type callError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Error renders the code and message.
func (e *callError) Error() string {
	return e.Code + ": " + e.Message
}

// legacyHost hosts each role's agent in a pane of the `herdr` terminal
// multiplexer.
type legacyHost struct {
	client   *client
	parent   string
	split    string
	worktree string
}

// newLegacyHost checks that the process is inside the multiplexer and that the
// run has a pane to split from.
func newLegacyHost(opts Options) (*legacyHost, error) {
	env := environMap(opts.Environ)
	if env["HERDR_ENV"] != "1" {
		return nil, errors.New(
			"implement.runner = herdr needs to run inside Herdr: HERDR_ENV is not 1",
		)
	}
	parent := opts.ParentPane
	if parent == "" {
		parent = env["HERDR_PANE_ID"]
	}
	if parent == "" {
		return nil, errors.New("herdr runner needs HERDR_PANE_ID or a parent pane")
	}
	split := opts.Split
	if split == "" {
		split = "right"
	}
	if split != "right" && split != "down" {
		return nil, fmt.Errorf("herdr split must be right or down, got %q", split)
	}

	command := &client{command: execCommand}
	if opts.Command != nil {
		injected := opts.Command
		command.command = func(_ context.Context, args ...string) ([]byte, []byte, error) {
			stdout, err := injected(args...)
			return stdout, nil, err
		}
	}
	return &legacyHost{
		client:   command,
		parent:   parent,
		split:    split,
		worktree: opts.Worktree,
	}, nil
}

// probe checks that the herdr CLI answers.
func (h *legacyHost) probe(ctx context.Context) error {
	_, err := h.client.call(ctx, "agent", "list")
	return err
}

// get returns one agent by name. A missing agent is not an error.
func (h *legacyHost) get(ctx context.Context, name string) (agentInfo, bool, error) {
	return h.client.getAgent(ctx, name)
}

// start splits a pane in the run worktree and starts the harness agent in it.
// A startup dialog keeps the pane and reports the agent as blocked.
func (h *legacyHost) start(
	ctx context.Context,
	name string,
	_ string,
	cmd harness.Command,
	harnessName string,
) (agentInfo, error) {
	pane, err := h.client.splitPane(ctx, h.parent, h.split, h.worktree)
	if err != nil {
		return agentInfo{}, fmt.Errorf("create a pane for %s: %w", name, err)
	}
	info, err := h.client.startAgent(ctx, name, harnessName, pane, cmd.Args)
	if err != nil {
		var apiErr *callError
		if errors.As(err, &apiErr) && apiErr.Code == "agent_not_ready" {
			// Herdr keeps the agent and its pane. It is showing a startup
			// dialog, which a person answers like any other blocked turn.
			return agentInfo{
				Name:   name,
				Kind:   harnessName,
				Pane:   pane,
				Status: statusBlocked,
			}, nil
		}
		_, _ = h.client.call(ctx, "pane", "close", pane)
		return agentInfo{}, fmt.Errorf("start %s in %s: %w", harnessName, pane, err)
	}
	if info.Pane == "" {
		info.Pane = pane
	}
	return info, nil
}

// prompt submits a turn and waits for the agent to settle or block.
func (h *legacyHost) prompt(ctx context.Context, name, text string) (agentInfo, error) {
	return h.client.prompt(ctx, name, text)
}

// wait waits for a working agent to settle or block.
func (h *legacyHost) wait(ctx context.Context, name string) (agentInfo, error) {
	return h.client.waitAgent(ctx, name)
}

// read returns recent output from an agent's pane.
func (h *legacyHost) read(ctx context.Context, name string, lines int) (string, error) {
	return h.client.readAgent(ctx, name, lines)
}

// stop closes the agent's pane, which ends the agent with it.
func (h *legacyHost) stop(ctx context.Context, name string) error {
	info, ok, err := h.client.getAgent(ctx, name)
	if err != nil || !ok {
		return err
	}
	if info.Pane == "" {
		return fmt.Errorf("agent %s has no pane to close", name)
	}
	if _, err := h.client.call(ctx, "pane", "close", info.Pane); err != nil {
		return fmt.Errorf("close pane %s for agent %s: %w", info.Pane, name, err)
	}
	return nil
}

// call runs one herdr command and returns its decoded result. A herdr API error
// can arrive on either stream, with or without a non-zero exit.
func (c *client) call(ctx context.Context, args ...string) (result, error) {
	stdout, stderr, runErr := c.command(ctx, args...)
	for _, data := range [][]byte{stdout, stderr} {
		var env envelope
		if len(data) == 0 || json.Unmarshal(data, &env) != nil {
			continue
		}
		if env.Error != nil {
			return result{}, env.Error
		}
		if runErr == nil && len(env.Result) > 0 {
			var body result
			if err := json.Unmarshal(env.Result, &body); err != nil {
				return result{}, fmt.Errorf("herdr %s: decode result: %w", commandLabel(args), err)
			}
			return body, nil
		}
	}
	if runErr != nil {
		message := strings.TrimSpace(string(stderr))
		if message == "" {
			message = truncateOutput(stdout)
		}
		if message == "" {
			return result{}, fmt.Errorf("herdr %s: %w", commandLabel(args), runErr)
		}
		return result{}, fmt.Errorf("herdr %s: %w: %s", commandLabel(args), runErr, message)
	}
	return result{}, fmt.Errorf(
		"herdr %s: expected a JSON result, got %q",
		commandLabel(args),
		truncateOutput(stdout),
	)
}

// getAgent returns one agent by name. A missing agent is not an error.
func (c *client) getAgent(ctx context.Context, name string) (agentInfo, bool, error) {
	body, err := c.call(ctx, "agent", "get", name)
	if err != nil {
		var apiErr *callError
		if errors.As(err, &apiErr) && apiErr.Code == "agent_not_found" {
			return agentInfo{}, false, nil
		}
		return agentInfo{}, false, fmt.Errorf("look up agent %s: %w", name, err)
	}
	if body.Agent == nil {
		return agentInfo{}, false, fmt.Errorf("herdr agent get %s returned no agent", name)
	}
	return *body.Agent, true, nil
}

// splitPane creates an agent pane in the run worktree without taking focus.
func (c *client) splitPane(
	ctx context.Context,
	parent, direction, worktree string,
) (string, error) {
	body, err := c.call(
		ctx,
		"pane", "split",
		"--pane", parent,
		"--direction", direction,
		"--cwd", worktree,
		"--no-focus",
	)
	if err != nil {
		return "", err
	}
	if body.Pane == nil || body.Pane.PaneID == "" {
		return "", errors.New("herdr pane split returned no pane id")
	}
	return body.Pane.PaneID, nil
}

// startAgent starts a supported interactive agent in an existing pane.
func (c *client) startAgent(
	ctx context.Context,
	name, kind, pane string,
	args []string,
) (agentInfo, error) {
	command := []string{"agent", "start", name, "--kind", kind, "--pane", pane}
	if len(args) > 0 {
		command = append(command, "--")
		command = append(command, args...)
	}
	body, err := c.call(ctx, command...)
	if err != nil {
		return agentInfo{}, err
	}
	if body.Agent == nil {
		return agentInfo{Name: name, Kind: kind, Pane: pane, Status: statusIdle}, nil
	}
	info := *body.Agent
	if info.Name == "" {
		info.Name = name
	}
	return info, nil
}

// prompt submits a turn and waits for the agent to settle or block.
func (c *client) prompt(ctx context.Context, name, text string) (agentInfo, error) {
	command := []string{"agent", "prompt", name, text, "--wait"}
	command = appendTimeout(ctx, command)
	body, err := c.call(ctx, command...)
	if err != nil {
		return agentInfo{}, err
	}
	if body.Agent == nil {
		return agentInfo{}, nil
	}
	return *body.Agent, nil
}

// waitAgent waits for a working agent to reach idle, done, or blocked. Blocked
// is not requested, so a dialog keeps the wait open for the person answering it.
func (c *client) waitAgent(ctx context.Context, name string) (agentInfo, error) {
	command := []string{
		"agent", "wait", name,
		"--until", statusIdle,
		"--until", statusDone,
	}
	command = appendTimeout(ctx, command)
	if _, err := c.call(ctx, command...); err != nil {
		return agentInfo{}, err
	}
	info, ok, err := c.getAgent(ctx, name)
	if err != nil {
		return agentInfo{}, err
	}
	if !ok {
		return agentInfo{}, fmt.Errorf("agent %s disappeared while waiting", name)
	}
	return info, nil
}

// readAgent returns recent output from an agent's pane. The CLI renders this as
// text rather than an API envelope, so it is returned as-is.
func (c *client) readAgent(ctx context.Context, name string, lines int) (string, error) {
	stdout, stderr, err := c.command(
		ctx,
		"agent", "read", name,
		"--source", "recent-unwrapped",
		"--lines", strconv.Itoa(lines),
	)
	if apiErr := errorEnvelope(stderr); apiErr != nil {
		return "", apiErr
	}
	if err != nil {
		message := strings.TrimSpace(string(stderr))
		if message == "" {
			message = strings.TrimSpace(string(stdout))
		}
		if message == "" {
			return "", fmt.Errorf("herdr agent read: %w", err)
		}
		return "", fmt.Errorf("herdr agent read: %w: %s", err, message)
	}
	return string(stdout), nil
}

// errorEnvelope returns a herdr API error from a stream, if it holds one.
func errorEnvelope(data []byte) *callError {
	if len(data) == 0 {
		return nil
	}
	var env envelope
	_ = json.Unmarshal(data, &env)
	return env.Error
}

// appendTimeout adds herdr's --timeout when the turn has a deadline.
func appendTimeout(ctx context.Context, command []string) []string {
	deadline, ok := ctx.Deadline()
	if !ok {
		return command
	}
	remaining := max(time.Until(deadline), time.Millisecond)
	return append(command, "--timeout", strconv.FormatInt(remaining.Milliseconds(), 10))
}

// commandLabel names a command in an error without printing a whole prompt.
func commandLabel(args []string) string {
	if len(args) >= 2 {
		return args[0] + " " + args[1]
	}
	return strings.Join(args, " ")
}

// truncateOutput keeps an unexpected reply short in an error.
func truncateOutput(data []byte) string {
	text := strings.TrimSpace(string(data))
	if len(text) <= 160 {
		return text
	}
	return text[:157] + "..."
}

// environMap turns KEY=VALUE entries into a map. Later entries win.
func environMap(environ []string) map[string]string {
	if environ == nil {
		environ = os.Environ()
	}
	values := make(map[string]string, len(environ))
	for _, entry := range environ {
		key, value, ok := strings.Cut(entry, "=")
		if ok {
			values[key] = value
		}
	}
	return values
}

// execCommand runs the herdr binary. The context bounds both the CLI and the
// wait it performs. It returns both streams because a herdr API error can
// arrive as JSON on stderr with a non-zero exit.
func execCommand(ctx context.Context, args ...string) ([]byte, []byte, error) {
	cmd := exec.CommandContext(ctx, "herdr", args...) //nolint:gosec // fixed binary and constructed args
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	return stdout.Bytes(), stderr.Bytes(), err
}
