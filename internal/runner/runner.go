// Package runner hosts harness turns in Herdr panes. The orchestrate loop still
// decides what to run; this package changes only where a turn runs.
package runner

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/kalverra/good-vibes/internal/harness"
)

// Options configures a Herdr runner for one run.
type Options struct {
	// Worktree is the run worktree. Agent panes start in this directory.
	Worktree string
	// RunID names the agents, so a resumed process finds its panes.
	RunID string
	// ParentPane is the pane to split. Empty reads HERDR_PANE_ID.
	ParentPane string
	// Split is "right" or "down" for new agent panes.
	Split string
	// Environ supplies HERDR_ENV and HERDR_PANE_ID. Nil reads os.Environ.
	Environ []string
	// Command runs one herdr invocation and returns its stdout. Nil execs the
	// herdr binary. Tests inject a fake.
	Command func(args ...string) ([]byte, error)
	// Stderr receives warnings that do not fail a turn. Nil is silent.
	Stderr io.Writer
}

// Runner owns the Herdr calls for one run. Each wrapped adapter is one role.
type Runner struct {
	opts      Options
	client    *client
	parent    string
	split     string
	worktree  string
	warned    bool
	warnMutex sync.Mutex
}

// New checks that the process is inside Herdr, that the CLI works, and that the
// run has the identifiers an agent name needs.
func New(opts Options) (*Runner, error) {
	if opts.RunID == "" {
		return nil, errors.New("herdr runner needs a run id")
	}
	if opts.Worktree == "" {
		return nil, errors.New("herdr runner needs a worktree")
	}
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

	client := &client{command: execCommand}
	if opts.Command != nil {
		command := opts.Command
		client.command = func(_ context.Context, args ...string) ([]byte, []byte, error) {
			stdout, err := command(args...)
			return stdout, nil, err
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), probeTimeout)
	defer cancel()
	if _, err := client.call(ctx, "agent", "list"); err != nil {
		return nil, fmt.Errorf("herdr runner: the herdr CLI is not usable: %w", err)
	}
	return &Runner{
		opts:     opts,
		client:   client,
		parent:   parent,
		split:    split,
		worktree: opts.Worktree,
	}, nil
}

// Wrap returns an adapter that runs the role's turns in one Herdr agent.
func (r *Runner) Wrap(inner harness.Adapter, role string) (harness.Adapter, error) {
	return r.WrapWith(inner, role, "")
}

// WrapWith is Wrap with a signature that distinguishes a harness or model
// change from the same role. A new phase that swaps agents gets a new agent
// name instead of colliding with the old pane.
func (r *Runner) WrapWith(inner harness.Adapter, role, signature string) (harness.Adapter, error) {
	starter, ok := inner.(harness.Starter)
	if !ok {
		return nil, fmt.Errorf(
			"harness %q cannot run in a Herdr pane; supported kinds are agy, claude, opencode",
			inner.Name(),
		)
	}
	if role == "" {
		return nil, errors.New("herdr runner needs a role")
	}
	return &roleAdapter{
		runner:  r,
		inner:   inner,
		starter: starter,
		role:    role,
		name:    agentNameWith(role, r.opts.RunID, signature),
	}, nil
}

// roleAdapter is one role's harness adapter, backed by one Herdr agent.
type roleAdapter struct {
	runner  *Runner
	inner   harness.Adapter
	starter harness.Starter
	role    string
	name    string
	pane    string
}

// Name renders the role for logs.
func (a *roleAdapter) Name() string {
	return fmt.Sprintf("%s (%s)", a.inner.Name(), a.name)
}

// Run sends one turn to the role's agent.
func (a *roleAdapter) Run(ctx context.Context, req harness.Request) (harness.Result, error) {
	req.Role = a.role
	info, started, err := a.ensure(ctx, req)
	if err != nil {
		return harness.Result{}, err
	}

	if req.ResumePending && !started {
		return a.resume(ctx, req, info)
	}
	switch info.Status {
	case statusBlocked:
		if started {
			// Startup showed a dialog before any prompt reached the agent. The
			// resume will send the prompt once a person answers.
			return a.blocked(false), nil
		}
		// A turn from before this one is blocked. Let a person settle it, then
		// submit the new turn.
		if err := a.settleBeforePrompt(ctx); err != nil {
			return harness.Result{}, err
		}
	case statusWorking:
		if err := a.settleBeforePrompt(ctx); err != nil {
			return harness.Result{}, err
		}
	}

	if err := a.prompt(ctx, req); err != nil {
		return harness.Result{}, err
	}
	return a.finish(ctx, req)
}

// settleBeforePrompt waits out an earlier turn so a new prompt can be sent.
func (a *roleAdapter) settleBeforePrompt(ctx context.Context) error {
	settled, err := a.settle(ctx)
	if err != nil {
		return err
	}
	if settled.Status == statusBlocked {
		return fmt.Errorf(
			"%s is still blocked in %s; answer it, then resume",
			a.role,
			a.name,
		)
	}
	return nil
}

// ensure finds the role's agent or creates a pane and starts one. It reports
// whether the agent was started by this call.
func (a *roleAdapter) ensure(ctx context.Context, req harness.Request) (agentInfo, bool, error) {
	info, ok, err := a.runner.client.getAgent(ctx, a.name)
	if err != nil {
		return agentInfo{}, false, err
	}
	if ok {
		if err := a.checkAgent(info); err != nil {
			return agentInfo{}, false, err
		}
		a.pane = info.Pane
		return info, false, nil
	}

	pane, err := a.runner.client.splitPane(ctx, a.runner.parent, a.runner.split, a.runner.worktree)
	if err != nil {
		return agentInfo{}, false, fmt.Errorf("create a pane for %s: %w", a.role, err)
	}
	a.pane = pane
	start, err := a.starter.Start(harness.Request{
		Dir:         req.Dir,
		Model:       req.Model,
		Session:     req.Session,
		Permissions: req.Permissions,
		Role:        a.role,
	})
	if err != nil {
		a.closePane(ctx)
		return agentInfo{}, false, err
	}
	info, err = a.runner.client.startAgent(ctx, a.name, a.inner.Name(), pane, start.Args)
	if err != nil {
		var apiErr *callError
		if errors.As(err, &apiErr) && apiErr.Code == "agent_not_ready" {
			// Herdr keeps the agent and its pane. It is showing a startup
			// dialog, which a person answers like any other blocked turn.
			return agentInfo{
				Name:   a.name,
				Kind:   a.inner.Name(),
				Pane:   pane,
				Status: statusBlocked,
			}, true, nil
		}
		a.closePane(ctx)
		return agentInfo{}, false, fmt.Errorf("start %s in %s: %w", a.inner.Name(), pane, err)
	}
	if info.Pane == "" {
		info.Pane = pane
	}
	if err := a.checkAgent(info); err != nil {
		return agentInfo{}, false, err
	}
	return info, true, nil
}

// checkAgent rejects a live agent that belongs to something else.
func (a *roleAdapter) checkAgent(info agentInfo) error {
	if info.Kind != "" && !strings.EqualFold(info.Kind, a.inner.Name()) {
		return fmt.Errorf(
			"agent %s runs %s, not %s; close its pane or start a new run",
			a.name,
			info.Kind,
			a.inner.Name(),
		)
	}
	if info.Cwd != "" && !samePath(info.Cwd, a.runner.worktree) {
		return fmt.Errorf(
			"agent %s works in %s, not %s; close its pane or start a new run",
			a.name,
			info.Cwd,
			a.runner.worktree,
		)
	}
	return nil
}

// resume settles a turn that was already submitted before the run stopped.
func (a *roleAdapter) resume(
	ctx context.Context,
	req harness.Request,
	info agentInfo,
) (harness.Result, error) {
	if info.Status == statusBlocked {
		return a.blocked(true), nil
	}
	if info.Status == statusIdle || info.Status == statusDone {
		a.transcript(ctx, req)
		return harness.Result{Agent: a.name}, nil
	}
	info, err := a.settle(ctx)
	if err != nil {
		return harness.Result{}, err
	}
	if info.Status == statusBlocked {
		return a.blocked(true), nil
	}
	a.transcript(ctx, req)
	return harness.Result{Agent: a.name}, nil
}

// settle waits for a working agent to reach a state that needs no input.
func (a *roleAdapter) settle(ctx context.Context) (agentInfo, error) {
	info, err := a.runner.client.waitAgent(ctx, a.name)
	if err != nil {
		return agentInfo{}, fmt.Errorf("wait for %s: %w", a.role, err)
	}
	if info.Status == statusWorking || info.Status == statusUnknown {
		return agentInfo{}, fmt.Errorf(
			"%s is still %s in %s; inspect the pane and resume",
			a.role,
			info.Status,
			a.name,
		)
	}
	return info, nil
}

// prompt submits the turn and reports whether it settled or blocked.
func (a *roleAdapter) prompt(ctx context.Context, req harness.Request) error {
	info, err := a.runner.client.prompt(ctx, a.name, req.Prompt)
	if err != nil {
		return fmt.Errorf("prompt %s in %s: %w", a.role, a.name, err)
	}
	if info.Status == "" {
		info, _, err = a.runner.client.getAgent(ctx, a.name)
		if err != nil {
			return err
		}
	}
	switch info.Status {
	case statusIdle, statusDone:
		return nil
	case statusBlocked:
		return nil
	default:
		return fmt.Errorf(
			"%s is %s after the prompt in %s; inspect the pane and resume",
			a.role,
			info.Status,
			a.name,
		)
	}
}

// finish reads the agent state after a prompt and copies its output.
func (a *roleAdapter) finish(ctx context.Context, req harness.Request) (harness.Result, error) {
	info, ok, err := a.runner.client.getAgent(ctx, a.name)
	if err != nil {
		return harness.Result{}, err
	}
	if !ok {
		return harness.Result{}, fmt.Errorf("agent %s disappeared after the prompt", a.name)
	}
	a.transcript(ctx, req)
	if info.Status == statusBlocked {
		return a.blocked(true), nil
	}
	if info.Status != statusIdle && info.Status != statusDone {
		return harness.Result{}, fmt.Errorf(
			"%s is %s after the prompt in %s; inspect the pane and resume",
			a.role,
			info.Status,
			a.name,
		)
	}
	return harness.Result{Agent: a.name}, nil
}

// blocked reports a turn that is waiting for a person.
func (a *roleAdapter) blocked(prompted bool) harness.Result {
	return harness.Result{Blocked: true, Prompted: prompted, Agent: a.name}
}

// transcript appends the pane's recent output to the turn's stream.
func (a *roleAdapter) transcript(ctx context.Context, req harness.Request) {
	if req.Stdout == nil {
		return
	}
	text, err := a.runner.client.readAgent(ctx, a.name, transcriptLines)
	if err != nil {
		a.runner.warnOnce("read transcript for %s: %v", a.name, err)
		return
	}
	if strings.TrimSpace(text) == "" {
		return
	}
	_, _ = fmt.Fprintf(req.Stdout, "\n--- herdr agent %s ---\n%s\n", a.name, text)
}

// closePane is a best-effort cleanup after a failed start.
func (a *roleAdapter) closePane(ctx context.Context) {
	if a.pane == "" {
		return
	}
	_, _ = a.runner.client.call(ctx, "pane", "close", a.pane)
	a.pane = ""
}

// warnOnce writes one warning per runner.
func (r *Runner) warnOnce(format string, args ...any) {
	r.warnMutex.Lock()
	defer r.warnMutex.Unlock()
	if r.warned || r.opts.Stderr == nil {
		return
	}
	r.warned = true
	_, _ = fmt.Fprintf(r.opts.Stderr, "warning: "+format+"\n", args...)
}

// agentName is a stable, Herdr-legal name for one role in one run. The run hash
// keeps a new run from reusing an old pane's conversation.
func agentName(role, runID string) string {
	return agentNameWith(role, runID, "")
}

// agentNameWith includes an optional signature, so a phase that swaps harness
// or model does not collide with the old agent.
func agentNameWith(role, runID, signature string) string {
	seed := runID
	if signature != "" {
		seed += "\x00" + signature
	}
	sum := sha256.Sum256([]byte(seed))
	hash := hex.EncodeToString(sum[:3])
	prefix := rolePrefix(role)
	return fmt.Sprintf("gv-%s-%s", prefix, hash)
}

// rolePrefix shortens worker and reviewer roles for an agent name.
func rolePrefix(role string) string {
	if role == "worker" {
		return "w"
	}
	if rest, ok := strings.CutPrefix(role, "reviewer-"); ok && rest != "" {
		return "r" + rest
	}
	var b strings.Builder
	for _, r := range strings.ToLower(role) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			b.WriteRune(r)
		}
		if b.Len() == 8 {
			break
		}
	}
	if b.Len() == 0 {
		return "a"
	}
	return b.String()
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

// samePath compares two paths after resolving symlinks when possible.
func samePath(a, b string) bool {
	if resolved, err := filepath.EvalSymlinks(a); err == nil {
		a = resolved
	}
	if resolved, err := filepath.EvalSymlinks(b); err == nil {
		b = resolved
	}
	return filepath.Clean(a) == filepath.Clean(b)
}
