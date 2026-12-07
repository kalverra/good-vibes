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
	"io/fs"
	"os"
	"path/filepath"
	"sort"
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

// turnFileHost is a host that ends a turn on the files the lane names. The
// multiplexer host has no such files and does not implement it.
type turnFileHost interface {
	expectTurn(name string, files harness.TurnFiles)
}

// placeHost is a host that can show a role's live agent in its grid slot.
type placeHost interface {
	place(ctx context.Context, terminal, role string) error
}

// hideHost is a host that can close the pane showing a role's settled agent.
type hideHost interface {
	hide(ctx context.Context, role string)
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
	// Grid is the run's shared slot table. When set, every non-warm agent is
	// shown in its role's slot instead of joining the tab with herdr.* labels.
	// Nil keeps the agents as sub-agents of the run terminal.
	Grid *Grid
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
	// Settle tunes how the desktop-app host settles a turn on its done file.
	// Zero values use the defaults.
	Settle SettleOptions
	// Ready tunes how the desktop-app host decides a new agent can take its
	// first prompt. Zero values use the defaults.
	Ready ReadyOptions
	// Prices prices token counts when the ledger records none. Nil means
	// tokens only.
	Prices *pricing.Catalog
	// Stderr receives warnings that do not fail a turn. Nil is silent.
	Stderr io.Writer
	// Warn receives non-blocking warning messages when set, instead of
	// writing raw lines to Stderr.
	Warn func(string)
}

// Runner owns the Herdr calls for one run. Each wrapped adapter is one role.
type Runner struct {
	opts      Options
	host      host
	worktree  string
	warned    bool
	warnMutex sync.Mutex

	// startLimit bounds a warm agent's start, matching the ready wait a fresh
	// start uses.
	startLimit time.Duration
	// warmCtx is canceled on Close so a start in flight gives up.
	warmCtx    context.Context
	warmCancel context.CancelFunc
	warmWG     sync.WaitGroup
	// warmMu guards the spare and hosted-role bookkeeping below.
	warmMu     sync.Mutex
	spares     map[string]*warmSpare
	nextSpare  map[string]string
	hosted     map[string][2]string
	stopping   map[string]chan struct{}
	warmClosed bool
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
	warmCtx, warmCancel := context.WithCancel(context.Background())
	r := &Runner{
		opts:       opts,
		host:       h,
		worktree:   opts.Worktree,
		startLimit: newReadyConfig(opts.Ready).startLimit,
		warmCtx:    warmCtx,
		warmCancel: warmCancel,
		spares:     map[string]*warmSpare{},
		nextSpare:  map[string]string{},
		hosted:     map[string][2]string{},
		stopping:   map[string]chan struct{}{},
	}
	if core, ok := h.(*coreHost); ok {
		core.warn = r.warnOnce
		core.turnEnd.warn = r.warnAlways
	}
	// A crashed process can leave a warm agent behind. Clear this run's before
	// anything else starts using its names.
	if warmer, ok := h.(warmHost); ok {
		sweepCtx, cancel := context.WithTimeout(context.Background(), warmSweepTimeout)
		err := warmer.sweepWarm(sweepCtx)
		cancel()
		if err != nil {
			warnLine(opts.Stderr, "sweep warm agents for run %s: %v", opts.RunID, err)
		}
	}
	return r, nil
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
	base := agentName(r.opts.Change, role, r.opts.Reviewers)
	alt := spareName(r.opts.Change, role, r.opts.Reviewers)
	r.initializeSpare(role, alt)
	r.warmMu.Lock()
	if r.hosted == nil {
		r.hosted = map[string][2]string{}
	}
	r.hosted[role] = [2]string{base, alt}
	r.warmMu.Unlock()
	return &roleAdapter{
		runner:  r,
		inner:   inner,
		starter: starter,
		role:    role,
		base:    base,
		alt:     alt,
		name:    base,
	}, nil
}

// roleAdapter is one role's harness adapter, backed by one Herdr agent.
//
// session is the runner's token for the live agent's conversation. It is not a
// harness session ID: a turn that passes it back reuses the conversation, and
// any other turn starts a fresh agent. The token lives only in this process.
// pin, model, ledgerID, and counted carry the harness's own session id, the
// model it launched with, and the ledger totals already billed, so each turn
// can return only its own spend.
type roleAdapter struct {
	runner  *Runner
	inner   harness.Adapter
	starter harness.Starter
	role    string
	// base and alt are the role's two agent names. A live agent keeps its
	// name; a warm spare starts under the other one. name is the live agent.
	base    string
	alt     string
	name    string
	session string
	pin     string
	model   string
	// system is the run-constant system text the live agent was started with.
	// A turn whose system text differs stops the agent and starts a new one.
	system string
	// effort is the reasoning level the live agent was started with, kept
	// beside system so a changed level restarts the agent the same way.
	effort   string
	ledgerID string
	counted  map[string]harness.Usage
	// commandsSeen is how many of the session's shell commands earlier turns
	// already returned, so each turn reports only its own tail.
	commandsSeen int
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
	if req.System != "" && started && !systemInStart(a.inner) {
		// A fresh hosted agent that has no system-prompt flag reads the system
		// text as the first part of its prompt. A kept agent already holds it.
		req.Prompt = req.System + "\n\n" + req.Prompt
	}
	switch info.Status {
	case statusBlocked:
		// The agent is already waiting on a dialog before this turn's prompt.
		// Return an unprompted block so a resume sends the prompt once a
		// person answers.
		return a.blocked(false), nil
	case statusWorking:
		blocked, err := a.settleBeforePrompt(ctx)
		if err != nil {
			return harness.Result{}, err
		}
		if blocked {
			return a.blocked(false), nil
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

// settleBeforePrompt waits out an earlier turn so a new prompt can be sent. It
// reports that the agent is still blocked, which is an unprompted block the
// lane can hold: a person answers the dialog and the prompt is sent once.
func (a *roleAdapter) settleBeforePrompt(ctx context.Context) (bool, error) {
	settled, err := a.settle(ctx)
	if err != nil {
		return false, err
	}
	return settled.Status == statusBlocked, nil
}

// Unblocked waits until the agent no longer reports blocked, or ctx ends. A
// missing agent is an error: the turn cannot settle in a pane that is gone.
func (a *roleAdapter) Unblocked(ctx context.Context) error {
	for {
		info, ok, err := a.runner.host.get(ctx, a.name)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("agent %s disappeared while blocked", a.name)
		}
		if info.Status != statusBlocked {
			return nil
		}
		if err := sleepCtx(ctx, a.runner.pollInterval()); err != nil {
			return err
		}
	}
}

// AnswerStarted waits until a person's answer starts a new turn. It records the
// agent's turn counter first, so the question turn already on screen is never
// mistaken for the answer. A host that reports no counter falls back to the
// working status.
func (a *roleAdapter) AnswerStarted(ctx context.Context) error {
	info, ok, err := a.runner.host.get(ctx, a.name)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("agent %s disappeared while waiting for an answer", a.name)
	}
	baseline := info.Turn
	for !answeredTurn(info, baseline) {
		if err := sleepCtx(ctx, a.runner.pollInterval()); err != nil {
			return err
		}
		info, ok, err = a.runner.host.get(ctx, a.name)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("agent %s disappeared while waiting for an answer", a.name)
		}
	}
	return nil
}

// Answered settles the answer turn a person started and returns its transcript
// and usage. The caller has already waited for the turn to start, so this runs
// under the run's own context.
func (a *roleAdapter) Answered(ctx context.Context, req harness.Request) (harness.Result, error) {
	info, err := a.settle(ctx)
	if err != nil {
		return harness.Result{}, err
	}
	if info, err = a.settleAfterDoneFile(ctx, req, info); err != nil {
		return harness.Result{}, err
	}
	a.transcript(ctx, req)
	if info.Status == statusBlocked {
		result := a.blocked(true)
		result.Usage, result.ByModel, result.Commands = a.usage()
		return result, nil
	}
	result := a.settled()
	result.Usage, result.ByModel, result.Commands = a.usage()
	a.hide(ctx)
	return result, nil
}

// answeredTurn reports whether info is a turn the person's answer started. A
// host without a turn counter reports only the working status, so the answer
// turn is caught while it runs.
func answeredTurn(info agentInfo, baseline int) bool {
	if info.Status == statusWorking {
		return true
	}
	return info.Turn > 0 && baseline > 0 && info.Turn > baseline
}

// pollInterval is how often a hold checks a blocked agent. Tests shorten it
// through Settle.Poll.
func (r *Runner) pollInterval() time.Duration {
	if r.opts.Settle.Poll > 0 {
		return r.opts.Settle.Poll
	}
	return defaultSettlePoll
}

// ensure finds the role's agent or starts one. It reports whether the agent
// was started by this call. A live agent is kept only when the turn continues
// its conversation: a pending turn from before a resume, or a turn that passes
// back the runner's session token. Any other turn adopts a matching warm spare,
// or stops the live agent and starts fresh.
func (a *roleAdapter) ensure(ctx context.Context, req harness.Request) (agentInfo, bool, error) {
	info, ok, err := a.findAgent(ctx, req)
	if err != nil {
		return agentInfo{}, false, err
	}
	if ok {
		if err := a.checkAgent(info); err != nil {
			return agentInfo{}, false, err
		}
		// A resume may adopt an agent the previous process started, which has
		// no pin here. Only that resumed turn may keep it: reusing it would
		// silently stop recording its usage. The next turn starts a fresh,
		// pinned agent instead.
		if a.keep(req) && (req.ResumePending || !a.needsPin()) {
			a.place(ctx, info.Pane)
			return info, false, nil
		}
		if spare, ok, err := a.takeSpare(ctx, req); err != nil {
			return agentInfo{}, false, err
		} else if ok {
			old := a.name
			a.adopt(ctx, spare, req)
			a.place(ctx, spare.info.Pane)
			// The spare carries the turn, so the old agent can go in the
			// background instead of holding up the prompt.
			a.runner.stopLater(old)
			return spare.info, true, nil
		}
		if err := a.runner.host.stop(ctx, a.name); err != nil {
			return agentInfo{}, false, fmt.Errorf("stop %s for a new session: %w", a.name, err)
		}
	} else if spare, ok, err := a.takeSpare(ctx, req); err != nil {
		return agentInfo{}, false, err
	} else if ok {
		a.adopt(ctx, spare, req)
		a.place(ctx, spare.info.Pane)
		return spare.info, true, nil
	}

	// A fresh agent always takes the role's base name. If the previous turn
	// adopted a spare, its old agent may still be stopping in the background.
	if err := a.runner.awaitStop(ctx, a.base); err != nil {
		return agentInfo{}, false, err
	}
	a.name = a.base

	// The token is never a harness session ID, so the agent always starts with
	// an empty conversation. A harness that keeps a usage ledger or command log
	// gets a pin so this process can find the session it started.
	pin := ""
	if a.readsSession() {
		pin = newSessionPin()
	}
	start, err := a.starter.Start(harness.Request{
		Dir:         req.Dir,
		Model:       req.Model,
		System:      req.System,
		Effort:      req.Effort,
		SessionPin:  pin,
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
	a.pin = pin
	a.model = req.Model
	a.system = req.System
	a.effort = req.Effort
	a.ledgerID = ""
	a.counted = nil
	a.commandsSeen = 0
	a.runner.preferSpare(a.role, a.alt)
	if err := a.checkAgent(info); err != nil {
		return agentInfo{}, false, err
	}
	return info, true, nil
}

// place shows a live terminal in the role's grid slot. A failure warns once
// and leaves the turn to run as a sub-agent.
func (a *roleAdapter) place(ctx context.Context, terminal string) {
	if terminal == "" {
		return
	}
	placer, ok := a.runner.host.(placeHost)
	if !ok {
		return
	}
	if err := placer.place(ctx, terminal, a.role); err != nil {
		a.runner.warnOnce("place %s (%s): %v", a.role, a.name, err)
	}
}

// hide closes the role's pane once a turn settles cleanly. The agent keeps
// running as a hidden sub-agent, so the next turn shows it again. A blocked turn
// never hides its pane: a person answers the dialog or question there.
func (a *roleAdapter) hide(ctx context.Context) {
	hider, ok := a.runner.host.(hideHost)
	if !ok {
		return
	}
	hider.hide(ctx, a.role)
}

// findAgent returns the role's live agent. A pending turn may belong to an
// agent this process started under the alternate name, so a resume checks
// both.
func (a *roleAdapter) findAgent(
	ctx context.Context,
	req harness.Request,
) (agentInfo, bool, error) {
	info, ok, err := a.runner.host.get(ctx, a.name)
	if err != nil || ok || !req.ResumePending {
		return info, ok, err
	}
	other := a.alt
	if a.name == a.alt {
		other = a.base
	}
	info, ok, err = a.runner.host.get(ctx, other)
	if ok {
		a.name = other
	}
	return info, ok, err
}

// Resumes reports whether this role's live agent still holds session. A fresh
// process has no token yet and may adopt the saved one, so only a different
// live token or a missing agent answers false. The probe is bounded like the
// setup check, so a slow Herdr call cannot hold up a prompt.
func (a *roleAdapter) Resumes(session string) bool {
	if session == "" || (a.session != "" && a.session != session) {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), probeTimeout)
	defer cancel()
	_, ok, err := a.runner.host.get(ctx, a.name)
	return err == nil && ok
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
		if a.system == "" {
			a.system = req.System
		}
		if a.effort == "" {
			a.effort = req.Effort
		}
		return true
	case req.Session != "" && (req.Session == a.session || a.session == ""):
		if a.session != "" && (a.system != req.System || a.effort != req.Effort) {
			// The live agent reads different system text or runs at a different
			// effort, so the conversation it holds cannot carry this turn.
			// Start a fresh agent.
			return false
		}
		a.session = req.Session
		if a.system == "" {
			// A process resume adopts an agent this process did not start. Its
			// system text is assumed to match the role the run saved.
			a.system = req.System
		}
		if a.effort == "" {
			// The same assumption covers the effort the saved role requested.
			a.effort = req.Effort
		}
		return true
	default:
		return false
	}
}

// systemInStart reports whether adapter carries Request.System in its session
// start command rather than the first prompt.
func systemInStart(adapter harness.Adapter) bool {
	provider, ok := adapter.(harness.SystemPrompt)
	return ok && provider.SystemInStart()
}

// needsPin reports whether the live agent has no session pin in this process.
// A resume can adopt an agent the previous process started; without a pin its
// ledger reads nothing. Only a resumed turn may use such an agent, and the next
// turn starts a fresh one with a pin.
func (a *roleAdapter) needsPin() bool {
	return a.readsSession() && a.pin == ""
}

// readsSession reports whether the harness keeps a session record this process
// can read back, either spend or shell commands.
func (a *roleAdapter) readsSession() bool {
	if _, ok := a.inner.(harness.Ledger); ok {
		return true
	}
	_, ok := a.inner.(harness.CommandLog)
	return ok
}

// newSessionToken returns a token no other process or session can match.
func newSessionToken(name string) string {
	return name + "-" + rand.Text()
}

// newSessionPin returns a random UUID for a harness session. Claude Code needs
// the canonical form; a failure to read randomness falls back to the runner's
// random session token.
func newSessionPin() string {
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return newSessionToken("session")
	}
	id[6] = (id[6] & 0x0f) | 0x40 // version 4
	id[8] = (id[8] & 0x3f) | 0x80 // variant 10
	return fmt.Sprintf(
		"%x-%x-%x-%x-%x",
		id[0:4],
		id[4:6],
		id[6:8],
		id[8:10],
		id[10:16],
	)
}

// usage reads the harness's own ledger for this agent and returns the spend
// since the last prompted turn, both summed and split by model. A ledger that
// records a cost is used as given; only a missing cost is priced from the
// catalog, with the launched model standing in for an empty model key. One
// model without a price leaves the rest of the turn's cost intact, so the sum
// is a lower bound rather than zero. A changed ledger id starts a fresh
// baseline. A read error warns once and leaves the turn without usage. The
// third result is the turn's new shell commands when the harness keeps a
// command log.
func (a *roleAdapter) usage() (*harness.Usage, []harness.Usage, []harness.CommandRun) {
	ledger, ok := a.inner.(harness.Ledger)
	if !ok || a.pin == "" {
		return nil, nil, a.newCommands()
	}
	totals, id, err := ledger.SessionUsage(a.runner.worktree, a.pin)
	if err != nil {
		a.runner.warnOnce("read %s usage for %s: %v", a.inner.Name(), a.name, err)
		return nil, nil, nil
	}
	if id != a.ledgerID {
		a.counted = nil
		a.commandsSeen = 0
	}
	a.ledgerID = id

	delta := make(map[string]harness.Usage, len(totals))
	next := make(map[string]harness.Usage, len(totals))
	for model, total := range totals {
		previous := a.counted[model]
		spent := harness.Usage{
			InputTokens:        total.InputTokens - previous.InputTokens,
			OutputTokens:       total.OutputTokens - previous.OutputTokens,
			CacheReadTokens:    total.CacheReadTokens - previous.CacheReadTokens,
			CacheWriteTokens:   total.CacheWriteTokens - previous.CacheWriteTokens,
			CacheWrite1hTokens: total.CacheWrite1hTokens - previous.CacheWrite1hTokens,
			ModelMS:            total.ModelMS - previous.ModelMS,
			CommandMS:          total.CommandMS - previous.CommandMS,
		}
		if total.HasCost {
			spent.CostUSD = total.CostUSD - previous.CostUSD
			spent.HasCost = true
		}
		next[model] = total
		if usageSpent(spent) {
			delta[model] = spent
		}
	}
	a.counted = next
	commands := a.newCommands()

	byModel := make([]harness.Usage, 0, len(delta))
	var sum harness.Usage
	anyCost := false
	for model, spent := range delta {
		priceModel := model
		if priceModel == "" {
			priceModel = a.model
		}
		if !spent.HasCost {
			price, ok := a.runner.opts.Prices.Price(a.inner.Name(), priceModel)
			if ok {
				spent.CostUSD = price.Estimate(pricing.Tokens{
					Input:        spent.InputTokens,
					CacheRead:    spent.CacheReadTokens,
					CacheWrite:   spent.CacheWriteTokens,
					CacheWrite1h: spent.CacheWrite1hTokens,
					Output:       spent.OutputTokens,
				})
				spent.HasCost = true
			}
		}
		// An empty ledger key, as Antigravity reports, belongs to the model the
		// agent launched with.
		spent.Model = priceModel
		byModel = append(byModel, spent)
		sum.InputTokens += spent.InputTokens
		sum.OutputTokens += spent.OutputTokens
		sum.CacheReadTokens += spent.CacheReadTokens
		sum.CacheWriteTokens += spent.CacheWriteTokens
		sum.CacheWrite1hTokens += spent.CacheWrite1hTokens
		sum.ModelMS += spent.ModelMS
		sum.CommandMS += spent.CommandMS
		sum.CostUSD += spent.CostUSD
		anyCost = anyCost || spent.HasCost
	}
	if !usageSpent(sum) {
		return nil, nil, commands
	}
	sort.Slice(byModel, func(i, j int) bool { return byModel[i].Model < byModel[j].Model })
	// A model priced while another stays unknown still contributes its cost, so
	// the sum is a lower bound rather than zero.
	sum.HasCost = anyCost
	return &sum, byModel, commands
}

// newCommands returns the shell commands the session ran since the last turn.
// A read error warns once and leaves the count alone, so the next successful
// read returns the commands this turn missed.
func (a *roleAdapter) newCommands() []harness.CommandRun {
	log, ok := a.inner.(harness.CommandLog)
	if !ok || a.pin == "" {
		return nil
	}
	all, err := log.SessionCommands(a.runner.worktree, a.pin)
	if err != nil {
		a.runner.warnOnce("read %s commands for %s: %v", a.inner.Name(), a.name, err)
		return nil
	}
	if a.commandsSeen > len(all) {
		a.commandsSeen = 0
	}
	fresh := all[a.commandsSeen:]
	a.commandsSeen = len(all)
	return append([]harness.CommandRun(nil), fresh...)
}

// usageSpent reports whether a usage delta carries any spend or recorded time.
func usageSpent(usage harness.Usage) bool {
	return usage.InputTokens != 0 ||
		usage.OutputTokens != 0 ||
		usage.CacheReadTokens != 0 ||
		usage.CacheWriteTokens != 0 ||
		usage.CacheWrite1hTokens != 0 ||
		usage.CostUSD != 0 ||
		usage.ModelMS != 0 ||
		usage.CommandMS != 0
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
		return a.handOff(a.blocked(true)), nil
	}
	if host, ok := a.runner.host.(turnFileHost); ok && req.Turn.Done != "" {
		// The agent may have written its done file before the run stopped.
		// Keep it: only a prompt clears it.
		host.expectTurn(a.name, req.Turn)
	}
	info, err := a.settle(ctx)
	if err != nil {
		return harness.Result{}, err
	}
	if info, err = a.settleAfterDoneFile(ctx, req, info); err != nil {
		return harness.Result{}, err
	}
	if info.Status == statusBlocked {
		return a.handOff(a.blocked(true)), nil
	}
	a.transcript(ctx, req)
	a.hide(ctx)
	return a.handOff(a.settled()), nil
}

// handOff prepares a resumed turn's result. A live agent this process did not
// start has no pin, so its ledger cannot be read. Reporting no session starts a
// fresh, pinned agent on the next turn with the full prompt, instead of reusing
// this one and dropping its tokens and spend for the rest of the run.
func (a *roleAdapter) handOff(result harness.Result) harness.Result {
	if a.needsPin() {
		result.Session = ""
	}
	return result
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

// prompt submits the turn and reports whether it settled or blocked. A hosted
// turn with a done file gets the done section appended, and the file is cleared
// first so a stale copy cannot end the new turn.
func (a *roleAdapter) prompt(ctx context.Context, req harness.Request) error {
	text := req.Prompt
	if host, ok := a.runner.host.(turnFileHost); ok && req.Turn.Done != "" {
		if err := os.Remove(req.Turn.Done); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("clear done file %s: %w", req.Turn.Done, err)
		}
		host.expectTurn(a.name, req.Turn)
		text = doneFilePrompt(text, req.Turn.Done)
	}
	info, err := a.runner.host.prompt(ctx, a.name, text)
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

// doneFileSection tells an agent how to end a hosted turn. It follows the block
// request section, so both files are named in one prompt.
const doneFileSection = `## When the turn is done

When everything this turn asked for is finished, write this file last, with one line saying what you did:
%s

Do not write it while a command you started is still running. You may end your turn while background work runs; you will be woken or asked to check. If you need a person, write the block request instead.
`

// doneFilePrompt adds the done-file instructions to a turn's prompt.
func doneFilePrompt(prompt, path string) string {
	return prompt + "\n\n" + fmt.Sprintf(doneFileSection, path)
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
	if info, err = a.settleAfterDoneFile(ctx, req, info); err != nil {
		return harness.Result{}, err
	}
	a.transcript(ctx, req)
	if info.Status == statusBlocked {
		result := a.blocked(true)
		result.Usage, result.ByModel, result.Commands = a.usage()
		return result, nil
	}
	if info.Status != statusIdle && info.Status != statusDone {
		return harness.Result{}, fmt.Errorf(
			"%s is %s after the prompt in %s; inspect the pane and resume",
			a.role,
			info.Status,
			a.name,
		)
	}
	result := a.settled()
	result.Usage, result.ByModel, result.Commands = a.usage()
	a.hide(ctx)
	return result, nil
}

// settleAfterDoneFile waits out an agent that works again after writing its done
// file. Some harnesses, such as OpenCode, report idle after the file and then
// working while they print their final message, so that work belongs to the
// turn rather than failing it. A working agent with no done file keeps the
// existing failure path.
func (a *roleAdapter) settleAfterDoneFile(
	ctx context.Context,
	req harness.Request,
	info agentInfo,
) (agentInfo, error) {
	for info.Status != statusIdle && info.Status != statusDone && info.Status != statusBlocked {
		if !a.doneFileWritten(req) {
			return info, nil
		}
		settled, err := a.settle(ctx)
		if err != nil {
			return agentInfo{}, err
		}
		if settled.Status == statusBlocked {
			// A block needs a person, so it wins over another look at the
			// agent.
			return settled, nil
		}
		info = settled
		latest, ok, err := a.runner.host.get(ctx, a.name)
		if err != nil {
			return agentInfo{}, err
		}
		if !ok {
			return agentInfo{}, fmt.Errorf("agent %s disappeared after the prompt", a.name)
		}
		info = latest
	}
	return info, nil
}

// doneFileWritten reports whether this host ends turns on the request's done
// file and the agent has already written it.
func (a *roleAdapter) doneFileWritten(req harness.Request) bool {
	if _, ok := a.runner.host.(turnFileHost); !ok {
		return false
	}
	return req.Turn.Done != "" && fileExists(req.Turn.Done)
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
	if r.warned {
		return
	}
	if r.opts.Warn != nil {
		r.warned = true
		r.opts.Warn(fmt.Sprintf(format, args...))
		return
	}
	if r.opts.Stderr == nil {
		return
	}
	r.warned = true
	_, _ = fmt.Fprintf(r.opts.Stderr, "warning: "+format+"\n", args...)
}

// warnAlways writes a warning that matters each time it happens.
func (r *Runner) warnAlways(format string, args ...any) {
	if r.opts.Warn != nil {
		r.opts.Warn(fmt.Sprintf(format, args...))
		return
	}
	warnLine(r.opts.Stderr, format, args...)
}

// warnLine writes one warning line when a writer is set.
func warnLine(w io.Writer, format string, args ...any) {
	if w == nil {
		return
	}
	_, _ = fmt.Fprintf(w, "warning: "+format+"\n", args...)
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
	return agentNameVariant(change, role, reviewers, "")
}

// spareSuffix marks the alternate agent name a warm spare takes.
const spareSuffix = "-b"

// spareName is the alternate name for a role's warm spare. It uses the same
// shortening rule as agentName, so both names fit Herdr's cap.
func spareName(change, role string, reviewers int) string {
	return agentNameVariant(change, role, reviewers, spareSuffix)
}

// agentNameVariant applies the agent name rule with an optional suffix on the
// role, which lets a role hold two names at once.
func agentNameVariant(change, role string, reviewers int, variant string) string {
	if change == "" {
		change = "gv"
	}
	base, team := roleBaseTeam(role)
	suffix := agentRole(base, reviewers)
	if team != "" {
		suffix += "-phase" + strings.TrimPrefix(team, "p")
	}
	suffix += variant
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
