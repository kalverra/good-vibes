// Package runner hosts harness turns in Herdr panes. The orchestrate loop still
// decides what to run; this package changes only where a turn runs.
package runner

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/kalverra/good-vibes/internal/harness"
	"github.com/kalverra/good-vibes/internal/herdr"
	"github.com/kalverra/good-vibes/internal/pricing"
)

const (
	// probeTimeout bounds the check that Herdr answers at run setup.
	probeTimeout = 10 * time.Second
	// transcriptLines is how much terminal output one turn copies to its log.
	transcriptLines = 400
)

// Agent states reported by Herdr.
const (
	statusIdle    = "idle"
	statusWorking = "working"
	statusBlocked = "blocked"
	statusDone    = "done"
	statusError   = "error"
	statusUnknown = "unknown"
)

// agentInfo is the part of Herdr's agent view this runner uses.
type agentInfo struct {
	Name   string `json:"name"`
	Kind   string `json:"agent"`
	Status string `json:"agent_status"`
	Cwd    string `json:"cwd"`
	Pane   string `json:"pane_id"`
	// PID and Turn come from the desktop app only. Zero means unknown.
	PID  int `json:"-"`
	Turn int `json:"-"`
}

// errAgentBlocked reports that an agent refused a prompt because its terminal
// is blocked. The prompt never reached the agent, so a turn that sees this
// error is an unprompted block, not a turn to settle.
var errAgentBlocked = errors.New("agent is blocked")

// host is the Herdr surface a runner uses to host one agent per role. The
// desktop app and the legacy multiplexer each provide an implementation.
type host interface {
	// probe checks that the Herdr CLI answers at run setup.
	probe(ctx context.Context) error
	// get returns one agent by name. A missing agent is not an error.
	get(ctx context.Context, name string) (agentInfo, bool, error)
	// start hosts the command as the named agent and returns its first state.
	// role is the lane role, for hosts that label an agent by its run role.
	start(ctx context.Context, name, role string, cmd harness.Command, harnessName string) (agentInfo, error)
	// prompt submits a turn and waits for the agent to settle or block.
	prompt(ctx context.Context, name, text string) (agentInfo, error)
	// wait waits for a working agent to settle or block.
	wait(ctx context.Context, name string) (agentInfo, error)
	// read returns recent output from the agent's terminal.
	read(ctx context.Context, name string, lines int) (string, error)
	// stop ends the named agent and removes its terminal or pane. A missing
	// agent is not an error.
	stop(ctx context.Context, name string) error
}

// Options configures a Herdr runner for one run.
type Options struct {
	// Worktree is the run worktree. Agents start in this directory.
	Worktree string
	// RunID identifies the run in terminal labels, so a resumed process finds
	// its panes.
	RunID string
	// Change is the change slug. Agent names start with it, and the terminal
	// labels carry it so a panel can match agents to a run.
	Change string
	// Reviewers is how many reviewers the lineup has. One reviewer is named
	// "reviewer"; more than one are numbered ("reviewer-1", "reviewer-2").
	Reviewers int
	// ParentPane is the pane to split. Empty reads HERDR_PANE_ID.
	ParentPane string
	// Split is "right" or "down" for new agent panes.
	Split string
	// Environ supplies the Herdr variables that pick the target and the pane
	// to split. Nil means no Herdr.
	Environ []string
	// Command runs one herdr invocation and returns its stdout. Nil execs the
	// herdr binary. Tests inject a fake.
	Command func(args ...string) ([]byte, error)
	// CoreCommand runs one hc invocation and returns both streams, because hc
	// can report an error as JSON on stderr with a non-zero exit. Nil execs the
	// hc binary. Tests inject a fake.
	CoreCommand func(ctx context.Context, args ...string) (stdout, stderr []byte, err error)
	// Settle tunes how the desktop-app host waits out background work an
	// agent leaves running when its turn ends. Zero values use the defaults.
	Settle SettleOptions
	// Ready tunes how the desktop-app host decides a new agent can take its
	// first prompt. Zero values use the defaults.
	Ready ReadyOptions
	// Prices prices token counts when the ledger records none. Nil means
	// tokens only.
	Prices *pricing.Catalog
	// Stderr receives warnings that do not fail a turn. Nil is silent.
	Stderr io.Writer
}

// Runner owns the Herdr calls for one run. Each wrapped adapter is one role.
type Runner struct {
	opts      Options
	host      host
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
	target := herdr.Detect(opts.Environ)
	h, err := newHost(opts, target)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), probeTimeout)
	defer cancel()
	if err := h.probe(ctx); err != nil {
		return nil, fmt.Errorf("herdr runner: the %s is not usable: %w", targetCLI(target), err)
	}
	return &Runner{
		opts:     opts,
		host:     h,
		worktree: opts.Worktree,
	}, nil
}

// newHost picks the Herdr the run sits in. The desktop app hosts agents through
// herdr-core; every other target keeps the multiplexer's checks and errors.
func newHost(opts Options, target herdr.Target) (host, error) {
	if target.Kind == herdr.TargetCore {
		return newCoreHost(opts, target)
	}
	return newLegacyHost(opts)
}

// targetCLI names the CLI a target talks to in setup errors.
func targetCLI(target herdr.Target) string {
	if target.Kind == herdr.TargetCore {
		return "herdr-core CLI (hc)"
	}
	return "herdr CLI"
}

// SetReviewers updates how many reviewers the lineup has, so an adapter
// resolved after a lineup change numbers reviewer agents correctly.
func (r *Runner) SetReviewers(reviewers int) {
	r.opts.Reviewers = reviewers
}

// Wrap returns an adapter that runs the role's turns in one Herdr agent.
func (r *Runner) Wrap(inner harness.Adapter, role string) (harness.Adapter, error) {
	return r.WrapWith(inner, role, "")
}

// WrapWith is Wrap with a signature the orchestrator passes for a harness or
// model change. Agent names are now stable per change, role, and phase, so the
// signature is reserved for callers and does not change the name.
func (r *Runner) WrapWith(inner harness.Adapter, role, _ string) (harness.Adapter, error) {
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
		name:    agentName(r.opts.Change, role, r.opts.Reviewers),
	}, nil
}

// roleAdapter is one role's harness adapter, backed by one Herdr agent.
//
// session is the runner's token for the live agent's conversation. It is not a
// harness session ID: a turn that passes it back reuses the conversation, and
// any other turn starts a fresh agent. The token lives only in this process.
type roleAdapter struct {
	runner  *Runner
	inner   harness.Adapter
	starter harness.Starter
	role    string
	name    string
	session string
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
		// The agent is already waiting on a dialog before this turn's prompt.
		// Return an unprompted block so a resume sends the prompt once a
		// person answers.
		return a.blocked(false), nil
	case statusWorking:
		if err := a.settleBeforePrompt(ctx); err != nil {
			return harness.Result{}, err
		}
	}

	if err := a.prompt(ctx, req); err != nil {
		if errors.Is(err, errAgentBlocked) {
			return a.blocked(false), nil
		}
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

// ensure finds the role's agent or starts one. It reports whether the agent
// was started by this call. A live agent is kept only when the turn continues
// its conversation: a pending turn from before a resume, or a turn that passes
// back the runner's session token. Any other turn stops it and starts fresh.
func (a *roleAdapter) ensure(ctx context.Context, req harness.Request) (agentInfo, bool, error) {
	info, ok, err := a.runner.host.get(ctx, a.name)
	if err != nil {
		return agentInfo{}, false, err
	}
	if ok {
		if err := a.checkAgent(info); err != nil {
			return agentInfo{}, false, err
		}
		if a.keep(req) {
			return info, false, nil
		}
		if err := a.runner.host.stop(ctx, a.name); err != nil {
			return agentInfo{}, false, fmt.Errorf("stop %s for a new session: %w", a.name, err)
		}
	}

	// The token is never a harness session ID, so the agent always starts with
	// an empty conversation.
	start, err := a.starter.Start(harness.Request{
		Dir:         req.Dir,
		Model:       req.Model,
		Permissions: req.Permissions,
		Role:        a.role,
	})
	if err != nil {
		return agentInfo{}, false, err
	}
	if start.Warning != "" {
		a.runner.warnOnce("%s: %s", a.role, start.Warning)
	}
	a.session = ""
	info, err = a.runner.host.start(ctx, a.name, a.role, start, a.inner.Name())
	if err != nil {
		return agentInfo{}, false, err
	}
	a.session = newSessionToken(a.name)
	if err := a.checkAgent(info); err != nil {
		return agentInfo{}, false, err
	}
	return info, true, nil
}

// keep reports whether a live agent continues this turn's conversation, and
// adopts the turn's token when this process has none yet.
func (a *roleAdapter) keep(req harness.Request) bool {
	switch {
	case req.ResumePending:
		// A submitted turn settles in its live terminal, never in a new one.
		if a.session == "" {
			a.session = req.Session
		}
		if a.session == "" {
			a.session = newSessionToken(a.name)
		}
		return true
	case req.Session != "" && (req.Session == a.session || a.session == ""):
		a.session = req.Session
		return true
	default:
		return false
	}
}

// newSessionToken returns a token no other process or session can match.
func newSessionToken(name string) string {
	return name + "-" + rand.Text()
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
		return a.settled(), nil
	}
	info, err := a.settle(ctx)
	if err != nil {
		return harness.Result{}, err
	}
	if info.Status == statusBlocked {
		return a.blocked(true), nil
	}
	a.transcript(ctx, req)
	return a.settled(), nil
}

// settle waits for a working agent to reach a state that needs no input.
func (a *roleAdapter) settle(ctx context.Context) (agentInfo, error) {
	info, err := a.runner.host.wait(ctx, a.name)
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
	info, err := a.runner.host.prompt(ctx, a.name, req.Prompt)
	if err != nil {
		return fmt.Errorf("prompt %s in %s: %w", a.role, a.name, err)
	}
	if info.Status == "" {
		info, _, err = a.runner.host.get(ctx, a.name)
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
	info, ok, err := a.runner.host.get(ctx, a.name)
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
	return a.settled(), nil
}

// settled reports a finished turn and the session that holds it.
func (a *roleAdapter) settled() harness.Result {
	return harness.Result{Agent: a.name, Session: a.session}
}

// blocked reports a turn that is waiting for a person, with the session a
// resume settles it in.
func (a *roleAdapter) blocked(prompted bool) harness.Result {
	return harness.Result{Blocked: true, Prompted: prompted, Agent: a.name, Session: a.session}
}

// transcript appends the pane's recent output to the turn's stream.
func (a *roleAdapter) transcript(ctx context.Context, req harness.Request) {
	if req.Stdout == nil {
		return
	}
	text, err := a.runner.host.read(ctx, a.name, transcriptLines)
	if err != nil {
		a.runner.warnOnce("read transcript for %s: %v", a.name, err)
		return
	}
	if strings.TrimSpace(text) == "" {
		return
	}
	_, _ = fmt.Fprintf(req.Stdout, "\n--- herdr agent %s ---\n%s\n", a.name, text)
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

// agentNameLimit is Herdr's cap on agent names.
const agentNameLimit = 32

// agentName is a readable, Herdr-legal name for one role in one change:
// <change>-<role>[-phase<n>]. The change slug falls back to "gv" for ad-hoc
// runs. A single reviewer is named "reviewer"; multiple reviewers keep their
// lane number. A name over Herdr's 32-character cap shortens the slug and adds
// a short hash of it, so two long slugs sharing a prefix still name distinct
// agents and the role and phase suffix stays intact.
func agentName(change, role string, reviewers int) string {
	if change == "" {
		change = "gv"
	}
	base, team := roleBaseTeam(role)
	suffix := agentRole(base, reviewers)
	if team != "" {
		suffix += "-phase" + strings.TrimPrefix(team, "p")
	}
	name := change + "-" + suffix
	if len(name) <= agentNameLimit {
		return name
	}
	tag := fmt.Sprintf("%x", sha256.Sum256([]byte(change)))[:4]
	keep := max(agentNameLimit-len(suffix)-len(tag)-2, 1)
	slug := strings.TrimRight(change[:keep], "-")
	return slug + "-" + tag + "-" + suffix
}

// agentRole renders a base lane role for a person. One reviewer drops the lane
// number so a singular reviewer reads as "reviewer" rather than "reviewer-1".
func agentRole(base string, reviewers int) string {
	if reviewers > 1 {
		return base
	}
	if base == "reviewer" || strings.HasPrefix(base, "reviewer-") {
		return "reviewer"
	}
	if strings.HasPrefix(base, "final-reviewer-") {
		return "final-reviewer"
	}
	return base
}

// roleBaseTeam splits a lane role's trailing "-p<n>" phase marker from its base
// role. A group lane names its agents "worker-p3" and "reviewer-1-p3" so two
// teams with the same lineup get separate panes; the base role and team feed
// both the agent labels and the agent name.
func roleBaseTeam(role string) (base, team string) {
	before, after, ok := strings.Cut(role, "-p")
	if !ok || after == "" {
		return role, ""
	}
	if _, err := strconv.Atoi(after); err != nil {
		return role, ""
	}
	return before, "p" + after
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
