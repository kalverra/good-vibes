package orchestrate

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/docs"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/gitx"
	"github.com/kalverra/good-vibes/internal/harness"
	"github.com/kalverra/good-vibes/internal/herdr"
	"github.com/kalverra/good-vibes/internal/implement"
	"github.com/kalverra/good-vibes/internal/markdown"
	"github.com/kalverra/good-vibes/internal/pricing"
	"github.com/kalverra/good-vibes/internal/publish"
	herdrrunner "github.com/kalverra/good-vibes/internal/runner"
)

// ErrStopped reports a run that stopped and can resume.
var ErrStopped = errors.New("run stopped")

// defaultWaitPoll is how often a lane re-runs a failed each_turn pre-check
// while it holds, when config leaves the interval unset.
const defaultWaitPoll = 30 * time.Second

// Options configures one orchestrated run.
type Options struct {
	ProjectDir string
	Config     config.Config
	Slug       string
	// Mode is the run label. Empty leaves the run unlabeled.
	Mode string
	// Roles overrides the config's worker and reviewers for a new run.
	Roles *Roles
	// Roster is the per-phase lineup for a new run. Nil uses the config's
	// lineup.
	Roster []PhaseLineup
	// Final is the edited final gate lineup from the start screen for a new
	// run. Nil resolves the config's lineup.
	Final *FinalLineup
	// Pair is the worker and reviewers the run started from, with its source.
	// Nil means the run used the plain implement roles.
	Pair *PairRecord
	// SelectRoles asks for a new lineup at a phase boundary. Nil keeps the
	// current roles.
	SelectRoles RolePicker
	// Observer receives live events. Nil discards them.
	Observer Observer
	// Teams caps how many phases of a parallel group run at once for a new
	// run. Zero uses config. Above zero it wins over config.
	Teams int
	// Plan continues a saved run. A non-nil plan means resume; new-run
	// options are rejected alongside it.
	Plan *ResumePlan
	// Harness resolves adapters. Nil uses harness.Lookup.
	Harness func(string, harness.Options) (harness.Adapter, error)
	// PreCheckExec runs one readiness check. Nil uses sh -c.
	PreCheckExec implement.PreCheckExec
	// Provider checks and controls pull request publishing. Nil means no
	// provider is available, so a pr ship step fails its readiness check.
	Provider publish.Provider
	// Now is the clock. Nil uses time.Now.
	Now func() time.Time
	// Environ tells the display which Herdr this run sits in: HC_TERMINAL_ID
	// for the desktop app, HERDR_ENV and HERDR_PANE_ID for the multiplexer.
	// Nil means no Herdr, so tests never report to the terminal they run in.
	Environ []string
	// Display overrides the Herdr reporter. Nil builds one from Environ.
	Display herdr.Display
	// Prices prices token counts when a harness records no cost of its own.
	// Nil means tokens only. The run path reads a cache, never the network.
	Prices *pricing.Catalog
	// Stdout and Stderr receive streamed harness output. Nil discards it.
	Stdout io.Writer
	Stderr io.Writer
	// warmer overrides the Herdr runner's warm-ahead calls. Nil uses the runner
	// each lane creates. Tests inject a fake to observe warm points.
	warmer warmer
}

// warnPreCheck reports a slow pre-check before a runner exists. It writes to
// the live observer when one is attached, otherwise to the plain stream.
func warnPreCheck(opts Options, line string) {
	if opts.Observer != nil {
		opts.Observer.Observe(Event{
			Kind:   EventLog,
			At:     opts.Now(),
			Change: opts.Slug,
			Mode:   opts.Mode,
			Detail: "gv",
			Log:    line,
		})
		return
	}
	_, _ = fmt.Fprintln(opts.Stdout, line)
}

// Start runs a change through the worker and reviewer loop. It returns the run
// record on success and when it stops; a stop wraps ErrStopped.
func Start(ctx context.Context, opts Options) (*Run, error) {
	if opts.Harness == nil {
		opts.Harness = harness.Lookup
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.Stdout == nil {
		opts.Stdout = io.Discard
	}
	if opts.Stderr == nil {
		opts.Stderr = io.Discard
	}
	if opts.Slug == "" {
		return nil, errors.New("orchestrated run needs a change slug")
	}
	if opts.Plan != nil &&
		(opts.Roles != nil || opts.Roster != nil || opts.Final != nil || opts.Pair != nil || opts.Teams != 0) {
		return nil, errors.New(
			"a resume plan cannot be combined with new-run roles, roster, final lineup, pair, or teams",
		)
	}
	repo := gitx.New(opts.ProjectDir)
	if !repo.IsRepo() {
		return nil, fmt.Errorf("not a git repository: %s", opts.ProjectDir)
	}
	if _, err := repo.Head(); err != nil {
		return nil, fmt.Errorf("%w: create a commit before an orchestrated run", gitx.ErrNoCommits)
	}
	// Read dependencies from the main tree before either branch starts, so a
	// library caller and a resume hit the same gate as the CLI.
	if err := implement.CheckDependencies(opts.ProjectDir, opts.Config, opts.Slug); err != nil {
		return nil, err
	}
	runs := NewStore(opts.ProjectDir)
	runs.Now = opts.Now
	// Readiness is checked before the run claim, the record, and the worktree,
	// so a failed start or resume changes nothing. Start and resume read the
	// current merged checks here; they are environment checks, not saved run
	// settings. The built-in checks follow the ship recipe the run will use.
	if err := implement.RunPreChecks(ctx, implement.PreCheckOptions{
		Dir:     opts.ProjectDir,
		Checks:  opts.Config.Implement.PreChecks,
		Exec:    opts.PreCheckExec,
		Warn:    func(line string) { warnPreCheck(opts, line) },
		Builtin: append(gateCheck(opts), recipeChecks(opts, savedRecipeRun(opts, runs))...),
		Now:     opts.Now,
	}); err != nil {
		return nil, err
	}

	// The claim is per change, not per run id: a resume must take the same
	// claim as the run it continues. The kernel releases it when this process
	// exits, so a crash never leaves a live claim behind.
	lock, err := runs.Lock(opts.Slug)
	if err != nil {
		return nil, err
	}
	defer func() { _ = lock.Release() }()

	// A new run records the picked team count through settingsFromConfig, so
	// set it before the claim creates the run.
	if opts.Plan == nil && opts.Teams > 0 {
		opts.Config.Implement.Teams = opts.Teams
	}
	run, roles, err := claimRun(runs, opts)
	if err != nil {
		return nil, err
	}
	// Remember the app terminal this run reports from, so a panel can resume it
	// where its agents live. A resume from another terminal keeps the newest.
	if target := herdr.Detect(opts.Environ); target.Kind == herdr.TargetCore && run.Terminal != target.Terminal {
		run.Terminal = target.Terminal
		if err := runs.Save(run); err != nil {
			return nil, err
		}
	}
	if opts.Plan != nil {
		// The plan is the final word on the team count, and a resume always
		// saves it for the next resume.
		run.Settings.Teams = opts.Plan.Teams
	}

	r := &runner{
		opts:    opts,
		run:     run,
		runs:    runs,
		display: newDisplay(opts),
		policy:  PolicyFor(run, opts.Config),
	}
	// The run lane's recorder exists before setup, so a failed start still
	// builds events from the policy's budgets.
	r.runRecorder()
	r.registerWarmer(opts.warmer)
	// A run can end at the gate, on a stop, or on a canceled context. Every
	// path stops the spare agents it started.
	defer r.closeWarmers()
	reason := ""
	if err := r.setup(ctx, repo, opts.Plan != nil, roles); err != nil {
		reason = err.Error()
	} else {
		r.report("run %s: %s on %s (%d reviewers, max %d rounds)",
			run.ID, run.Profile, run.Branch, len(roles.Reviewers), roles.MaxRounds)
		r.progress()
		runCtx := ctx
		if r.maxDuration > 0 {
			var cancel context.CancelFunc
			runCtx, cancel = context.WithTimeout(ctx, r.maxDuration)
			defer cancel()
		}
		err := r.loop(runCtx)
		if err == nil {
			r.closeWall(runCtx)
			return r.run, nil
		}
		if errors.Is(err, ErrStopped) {
			return r.run, err
		}
		reason = err.Error()
	}

	if err := r.runRecorder().Stop(reason); err != nil {
		return r.run, err
	}
	return r.run, fmt.Errorf("%w: %s", ErrStopped, reason)
}

// claimRun loads the run a start or resume will drive, along with its roles.
func claimRun(runs *Store, opts Options) (*Run, Roles, error) {
	if opts.Plan != nil {
		return resumeRun(runs, opts)
	}
	return newRun(runs, opts)
}

// resumeRun reloads a saved run under the claim and puts the plan's roster and
// final lineup on it.
func resumeRun(runs *Store, opts Options) (*Run, Roles, error) {
	plan := opts.Plan
	loaded, err := runs.Resumable(opts.Slug, plan.RunID)
	if err != nil {
		return nil, Roles{}, err
	}
	if err := plan.Roles.Validate(); err != nil {
		return nil, Roles{}, fmt.Errorf("resume roles: %w", err)
	}
	if err := ValidateLineups(plan.Roles.MaxRounds, plan.Roster); err != nil {
		return nil, Roles{}, fmt.Errorf("roster: %w", err)
	}
	loaded.Roster = CloneLineups(plan.Roster)
	loaded.Final = nil
	// A hold belongs to the live process that waited in place. A crashed run
	// keeps its saved deadline only until the resume loads it, so the next save
	// never carries a stale hold.
	loaded.Hold = nil
	if loaded.Group != nil {
		for i := range loaded.Group.Lanes {
			loaded.Group.Lanes[i].Hold = nil
		}
	}
	if plan.Final != nil {
		final := plan.Final.Clone()
		if err := validateFinalLineup(final); err != nil {
			return nil, Roles{}, err
		}
		loaded.Final = &final
	}
	return loaded, plan.Roles, nil
}

// newRun validates the change and creates a fresh run record.
func newRun(runs *Store, opts Options) (*Run, Roles, error) {
	if pending, ok, err := runs.Unfinished(opts.Slug); err != nil {
		return nil, Roles{}, err
	} else if ok {
		if pending.Status == Running {
			return nil, Roles{}, fmt.Errorf(
				"run %s for %q is still marked running; continue it with `good-vibes implement %s --run %s`",
				pending.ID,
				opts.Slug,
				opts.Slug,
				pending.ID,
			)
		}
		return nil, Roles{}, fmt.Errorf(
			"run %s for %q is stopped; continue it with `good-vibes implement %s --run %s`",
			pending.ID,
			opts.Slug,
			opts.Slug,
			pending.ID,
		)
	}
	if _, _, _, _, err := implement.Validate(
		change.NewStore(opts.Config.ChangesDir(opts.ProjectDir)),
		opts.Config,
		opts.Slug,
	); err != nil {
		return nil, Roles{}, err
	}
	roles, err := ResolveRoles(opts.Config)
	if err != nil {
		return nil, Roles{}, err
	}
	if err := ValidateLineups(roles.MaxRounds, opts.Roster); err != nil {
		return nil, Roles{}, fmt.Errorf("roster: %w", err)
	}
	run, err := runs.New(opts.Slug, opts.Mode, opts.Now())
	if err != nil {
		return nil, Roles{}, err
	}
	run.Settings = settingsFromConfig(opts.Config)
	run.Roster = CloneLineups(opts.Roster)
	if opts.Pair != nil {
		pair := opts.Pair.Clone()
		run.Pair = &pair
	}
	if opts.Final != nil {
		final := opts.Final.Clone()
		if err := validateFinalLineup(final); err != nil {
			return nil, Roles{}, err
		}
		run.Final = &final
	}
	if err := runs.Save(run); err != nil {
		return nil, Roles{}, err
	}
	return run, roles, nil
}

// runner holds one run's live state.
type runner struct {
	opts Options
	// run is the run record the sequential lane points at for its position,
	// sessions, and checkpoints.
	run  *Run
	runs *Store
	// repo is the project repository, kept so a group can create lane
	// worktrees and check git's merge support.
	repo *gitx.Repo

	// mu guards saving the run record and the first stop reason.
	mu     sync.Mutex
	halted bool
	// haltCh closes when the run halts, so a hold waiting in place can end.
	// It is created lazily because a test may build a runner literal.
	haltCh chan struct{}
	// wallTried records that this process already tried to open the run wall,
	// so a phase boundary never opens a second one.
	wallTried bool
	wallGrid  *herdrrunner.Grid
	// eventMu serializes events, reporting, and display calls. Lanes run in
	// parallel and share one observer and display.
	eventMu sync.Mutex

	// worktree is the run's tree. The run lane holds the same pointer, and a
	// parallel run gives each team its own.
	worktree *gitx.Worktree

	callTimeout time.Duration
	waitTimeout time.Duration
	waitPoll    time.Duration
	// retryMaxTries is the total attempts at one turn when its failure matches
	// a transient pattern. One turns retries off.
	retryMaxTries int
	// retryBackoff is the first pause between tries; it doubles each try.
	retryBackoff time.Duration
	// retryPatterns mark a harness failure as transient. They match the error
	// text and the turn transcript tail, case-insensitively.
	retryPatterns []string
	maxDuration   time.Duration
	display       herdr.Display
	prompts       promptSet
	// policy is the run's effective settings, built once after the resume plan
	// sets the team count. Lanes only read it.
	policy Policy

	// phaseNames maps each design phase to its display name for Herdr events.
	// The run view owns the progress and spend a dashboard renders.
	phaseNames map[int]string

	// seq is the sequential run's lane. A parallel run creates one lane per
	// phase at the point where the design marks a group.
	seq *lane
	// rec is the run lane's recorder. It exists before setup builds the lane,
	// so a failed start still emits events.
	rec *recorder
	// live holds each running group lane's recorder by lane number, so a stop
	// can refresh every open window before it saves. Guarded by mu.
	live map[int]*recorder

	// warmMu guards the warmers a finished run closes.
	warmMu  sync.Mutex
	warmers []warmer

	// finalCheckCache is the final gate's in-process pass memory and fresh
	// marks. A resume builds a new runner, so this starts empty.
	finalCheckCache *finalChecks
}

// newDisplay returns the display for the Herdr this run sits in, or the
// injected one. The desktop app takes precedence, since a run inside it may
// also see the multiplexer's variables.
func newDisplay(opts Options) herdr.Display {
	if opts.Display != nil {
		return opts.Display
	}
	target := herdr.Detect(opts.Environ)
	if target.Kind == herdr.TargetCore {
		project := opts.ProjectDir
		if project != "" {
			if abs, err := filepath.Abs(project); err == nil {
				project = abs
			}
		}
		return herdr.NewCore(herdr.CoreOptions{
			Terminal: target.Terminal,
			Project:  project,
			Stderr:   opts.Stderr,
		})
	}
	// The legacy reporter is inert without a multiplexer pane, so it also
	// serves as the display outside Herdr.
	return herdr.New(herdr.Options{Environ: opts.Environ, Stderr: opts.Stderr})
}

// warnStaleBinary tells the operator when the running binary predates the
// project's HEAD, so recent orchestrator fixes are known to be missing.
func (r *runner) warnStaleBinary(repo *gitx.Repo) {
	revision, modified, ok := buildRevision()
	if !ok {
		return
	}
	if warning := StaleBinaryWarning(repo, revision, modified); warning != "" {
		r.report("%s", warning)
	}
}

// buildRevision reads the VCS revision the running binary was built from,
// whether that build had uncommitted changes, and whether it carries VCS
// stamping at all. A plain `go run` build or a source tarball build may lack the
// stamping.
func buildRevision() (string, bool, bool) {
	info, hasInfo := debug.ReadBuildInfo()
	if !hasInfo || info == nil {
		return "", false, false
	}
	var revision string
	var modified bool
	for _, setting := range info.Settings {
		switch setting.Key {
		case "vcs.revision":
			revision = setting.Value
		case "vcs.modified":
			modified = setting.Value == "true"
		}
	}
	return revision, modified, revision != ""
}

// StaleBinaryWarning reports a binary built from a commit the repository's HEAD
// has moved past, so the binary is missing commits HEAD carries. It returns ""
// when the binary is current, already at or ahead of HEAD, or built from a
// revision this repository does not know.
func StaleBinaryWarning(repo *gitx.Repo, revision string, modified bool) string {
	if revision == "" || repo == nil || !repo.IsRepo() {
		return ""
	}
	head, err := repo.Head()
	if err != nil || head == "" {
		return ""
	}
	if revision == head {
		return ""
	}
	// A binary commit that HEAD descends from already contains every commit in
	// HEAD, so the binary is current even when it is not the same commit.
	ahead, err := repo.IsAncestor(head, revision)
	if err != nil {
		// A revision this project does not have means the binary was built
		// from another checkout, so there is nothing to compare.
		return ""
	}
	if ahead {
		return ""
	}
	binary := shortCommit(revision)
	if modified {
		binary += "-dirty"
	}
	return fmt.Sprintf(
		"warning: good-vibes binary (%s) is behind HEAD (%s); build with 'go install ./cmd/good-vibes' to pick up recent changes",
		binary,
		shortCommit(head),
	)
}

// snapshotRunMetadata copies proposal title, tickets, and ADR path onto the run
// record so commit planning stays pure after the change folder closes. Empty
// fields are backfilled on resume for runs started before these fields existed.
func (r *runner) snapshotRunMetadata(cfg config.Config, proposal *change.Proposal) {
	if proposal != nil {
		if r.run.Title == "" {
			r.run.Title = markdown.Title(proposal.Body)
		}
		if len(r.run.Tickets) == 0 && len(proposal.Meta.Tickets) > 0 {
			r.run.Tickets = slices.Clone(proposal.Meta.Tickets)
		}
	}
	if r.run.ADRPath == "" {
		if decisions, ok := docs.DecisionsFor(cfg, r.opts.ProjectDir); ok {
			area := ""
			if proposal != nil {
				area = proposal.Meta.Area
			}
			if rel, err := filepath.Rel(r.opts.ProjectDir, decisions.Place(r.opts.Slug, area, false)); err == nil {
				r.run.ADRPath = filepath.ToSlash(rel)
			}
		}
	}
}

// applyRetryConfig reads the transient-failure retry settings. A run reads them
// at start and resync, the same way it reads the call timeout.
func (r *runner) applyRetryConfig(cfg config.Config) {
	r.retryMaxTries = cfg.Implement.Retry.MaxTries
	r.retryBackoff = parseDuration(cfg.Implement.Retry.Backoff)
	r.retryPatterns = append([]string(nil), cfg.Implement.Retry.Patterns...)
}

// applyHoldConfig reads the blocked-turn wait settings. A run reads them at
// start and resync. A poll of zero or less uses the default, so a pre-check hold
// never spins.
func (r *runner) applyHoldConfig(cfg config.Config) {
	r.waitTimeout = parseDuration(cfg.Implement.Wait.Timeout)
	r.waitPoll = parseDuration(cfg.Implement.Wait.Poll)
	if r.waitPoll <= 0 {
		r.waitPoll = defaultWaitPoll
	}
}

// setup creates or reattaches the worktree, seeds the run lane's lineup, and
// resolves the adapters.
func (r *runner) setup(ctx context.Context, repo *gitx.Repo, resume bool, initial Roles) error {
	cfg := r.opts.Config
	r.warnStaleBinary(repo)
	r.callTimeout = parseDuration(cfg.Implement.CallTimeout)
	r.applyHoldConfig(cfg)
	r.applyRetryConfig(cfg)
	r.maxDuration = parseDuration(cfg.Implement.MaxRunDuration)

	if resume {
		if r.run.Worktree == "" || r.run.Branch == "" || r.run.Base == "" {
			return errors.New("run state has no worktree, branch, or base; it cannot resume")
		}
	} else {
		branch := cfg.Change.BranchPrefix + r.opts.Slug
		dir := filepath.Join(r.opts.ProjectDir, ".good-vibes", "worktrees", r.opts.Slug)
		base, err := repo.Head()
		if err != nil {
			return err
		}
		baseBranch, err := repo.CurrentBranch()
		if err != nil {
			return err
		}
		r.run.Branch = branch
		r.run.Worktree = dir
		r.run.Base = base
		if r.run.BaseBranch == "" {
			r.run.BaseBranch = baseBranch
		}
	}
	// Resolve the reviewer prompts before the worktree exists, so a bad override
	// or a tripped .Context/.Rules guard stops a fresh run before it creates a
	// branch, a worktree, or a copied change.
	if err := r.loadPrompts(repo); err != nil {
		return err
	}
	worktree, err := repo.EnsureWorktree(r.run.Worktree, r.run.Branch, r.run.Base)
	if err != nil {
		return err
	}
	r.repo = repo
	r.worktree = worktree
	changes := change.NewStore(filepath.Join(worktree.Dir, cfg.Change.Dir))
	r.seq = newRunLane(r, worktree, changes)
	// The run lane owns the lineup from here on. Role selection reads and
	// rewrites it, and the adapters are built from it. A resume seeds the
	// saved lineup, which is who the saved sessions belong to, so useRoles can
	// tell when a new lineup needs fresh conversations.
	r.seq.roles = initial
	if resume {
		r.seq.roles = r.savedRoles()
	}
	if err := r.prepareWorktree(worktree); err != nil {
		return err
	}

	if !resume {
		// Reusing an existing run branch means the branch head, not the main
		// tree, is the base replay builds from.
		head, err := worktree.Head()
		if err != nil {
			return err
		}
		if head != r.run.Base {
			// The reused branch carries its own REVIEW.md files, so reload the
			// standards before the change copy is written.
			r.run.Base = head
			if err := r.loadPrompts(repo); err != nil {
				return err
			}
		}
		mainChange := filepath.Join(cfg.ChangesDir(r.opts.ProjectDir), r.opts.Slug)
		runChange := filepath.Join(cfg.ChangesDir(worktree.Dir), r.opts.Slug)
		if err := copyTree(mainChange, runChange); err != nil {
			return fmt.Errorf("copy change into worktree: %w", err)
		}
		root, err := repo.Root()
		if err != nil {
			return fmt.Errorf("find repository root: %w", err)
		}
		copied, err := recordChangeCopy(repo, root, mainChange)
		if err != nil {
			return fmt.Errorf("record change copy: %w", err)
		}
		r.run.ChangeCopy = copied
	}

	todo, err := r.setupChange(cfg, resume)
	if err != nil {
		return err
	}
	if resume {
		// A resume gets a fresh round budget; the previous stop reason is kept
		// until the run starts so `status` can show why it stopped.
		r.run.Round = 1
		if r.run.Group != nil {
			// An integration that ran out of rounds must not block the resume.
			// A fresh invocation gets the same fresh budget as a task or lane,
			// and the saved problem and sessions still continue it.
			r.run.Group.Round = 0
			r.run.Group.resetGateFailures()
		}
		if r.run.Gate != nil {
			// Like integration, a resume gets a fresh fix budget and keeps the
			// saved stage and feedback.
			r.run.Gate.Round = 0
			r.run.Gate.resetGateFailures()
		}
		r.run.resetGateFailures()
		r.clearHerdrSessions()
	}

	// The wall is opened before any adapter resolves, so the first agent of the
	// run has a grid ready. A run outside the desktop app leaves it empty.
	r.ensureWall(ctx)

	if err := r.applyRunRoles(); err != nil {
		return err
	}
	if err := r.resolveLineups(todo, resume); err != nil {
		return err
	}

	r.run.Status = Running
	r.run.StopReason = ""
	if err := r.runs.Save(r.run); err != nil {
		return err
	}
	r.report("worktree %s on %s from %s", worktree.Dir, worktree.Branch, shortCommit(r.run.Base))
	r.observe(EventRunStarted, func(event *Event) {
		event.Roles = r.currentRoles()
		event.Detail = worktree.Dir
	})
	r.observePhaseIfPresent(todo, r.run.Phase)
	return nil
}

// loadPrompts resolves and validates the reviewer prompts for the run base and
// reports any long REVIEW.md warning. Setup calls it before the worktree side
// effects, and again when a reused branch moves the base.
func (r *runner) loadPrompts(repo *gitx.Repo) error {
	prompts, err := loadReviewPrompts(
		r.opts.Config,
		r.policy,
		r.opts.ProjectDir,
		repo,
		r.run.Base,
	)
	if err != nil {
		return err
	}
	r.prompts = prompts
	for _, warning := range prompts.stack.Warnings {
		r.report("warning: %s", warning)
	}
	return nil
}

// setupChange validates the change folder and populates run metadata and
// starting task position, skipping validation when resuming an already
// auto-closed run whose change folder was deleted.
func (r *runner) setupChange(cfg config.Config, resume bool) (*change.Todo, error) {
	if resume && r.run.Close.Closed() {
		return nil, nil
	}
	_, proposal, _, todo, err := implement.Validate(r.lane().changes, cfg, r.opts.Slug)
	if err != nil {
		return nil, err
	}
	r.snapshotRunMetadata(cfg, proposal)
	r.setPhaseNames(todo)
	if !resume {
		phase, index, ok := firstOpen(todo)
		if !ok {
			return nil, fmt.Errorf("all tasks in %q are done; run `good-vibes done %s`", r.opts.Slug, r.opts.Slug)
		}
		r.run.Phase = phase.Number
		r.run.Task = index
		r.run.TaskText = change.NormalizeTaskText(phase.Tasks[index-1].Text)
		if proposal.Meta.Status != change.StatusImplementing {
			proposal.Meta.Status = change.StatusImplementing
			if err := proposal.Save(); err != nil {
				return nil, err
			}
		}
	} else if r.run.Group == nil && r.run.TaskText == "" {
		if task, ok := locate(todo, r.run.Phase, r.run.Task); ok {
			r.run.TaskText = change.NormalizeTaskText(task.Text)
		}
	}
	return todo, nil
}

func (r *runner) observePhaseIfPresent(todo *change.Todo, number int) {
	if todo == nil {
		return
	}
	if phase, ok := phaseByNumber(todo, number); ok {
		r.observePhase(EventPhaseStarted, phase)
	}
}

func (r *Run) readyToComplete() bool {
	return r != nil && (r.Gate != nil || r.Close.Closed())
}

// prepareWorktree makes the folders the run lane needs before its first
// command: the run folder for its logs and rows, and the lane's temp folder and
// saved env profile.
func (r *runner) prepareWorktree(worktree *gitx.Worktree) error {
	if err := fsx.MkdirAll(filepath.Join(worktree.Dir, ".good-vibes", "runs", r.run.ID)); err != nil {
		return fmt.Errorf("create worktree run folder: %w", err)
	}
	if err := r.seq.ensureEnv(); err != nil {
		return fmt.Errorf("prepare run environment: %w", err)
	}
	return nil
}

// clearHerdrSessions drops a Herdr run's saved conversations on a resume.
// Herdr session tokens live in the old process's memory, so no saved token can
// match a live agent. Clearing them makes each role's next turn start a fresh
// agent with full documents. A pending turn still settles in its live
// terminal. Headless runs keep their real harness session IDs.
func (r *runner) clearHerdrSessions() {
	if r.opts.Config.Implement.Runner != config.RunnerHerdr {
		return
	}
	r.run.clearWorkerReviewerSessions()
	if r.run.Group == nil {
		return
	}
	for i := range r.run.Group.Lanes {
		r.run.Group.Lanes[i].clearWorkerReviewerSessions()
	}
}

// resolveLineups saves the lineups later steps run: the final gate's worker
// and reviewers, and the close-out turn's worker.
func (r *runner) resolveLineups(todo *change.Todo, resume bool) error {
	if err := r.resolveFinalLineup(todo, resume); err != nil {
		return err
	}
	return r.resolveCloseout(resume)
}

// resolveFinalLineup saves the final gate's worker and round budget. A new run
// plans them from config and the roster; a resume keeps what the plan already
// put on the run. An empty final worker inherits the last phase's worker.
func (r *runner) resolveFinalLineup(todo *change.Todo, resume bool) error {
	if resume {
		return nil
	}
	if r.run.Final != nil && r.run.Final.Worker.Harness != "" {
		return nil
	}
	last := r.lane().lineup()
	if phase, ok := lastPhaseWithTasks(todo); ok {
		if planned, ok := FindLineup(r.run.Roster, phase.Number); ok {
			last = planned.Roles(r.lane().maxRounds())
		}
	}
	final, err := PlanFinal(r.opts.Config, r.policy.Cadence, r.run.Roster, last)
	if err != nil {
		return err
	}
	rating := ""
	if r.run.Pair != nil {
		rating = r.run.Pair.Rating
	}
	applyFinalWorkerSuggestion(final, r.opts.Config, rating, r.run.Roster, r.lane().lineup())
	r.run.Final = final
	return nil
}

// validateFinalLineup checks a lineup the start screen edited.
func validateFinalLineup(final FinalLineup) error {
	if err := final.Roles().Validate(); err != nil {
		return fmt.Errorf("final gate lineup: %w", err)
	}
	return nil
}

// lastPhaseWithTasks returns the final phase that carries work.
func lastPhaseWithTasks(todo *change.Todo) (change.Phase, bool) {
	if todo == nil {
		return change.Phase{}, false
	}
	return lastTaskPhase(todo.Phases)
}

// lastTaskPhase returns the final phase in phases that carries work.
func lastTaskPhase(phases []change.Phase) (change.Phase, bool) {
	var last change.Phase
	found := false
	for _, phase := range phases {
		if len(phase.Tasks) > 0 {
			last = phase
			found = true
		}
	}
	return last, found
}

// applyRunRoles chooses the lineup for the run. A resumed run adopts the
// plan's roles unless they name the same agents as the saved lineup; a new run
// uses the starting phase's roster entry, the picked roles, or the config's
// defaults.
func (r *runner) applyRunRoles() error {
	l := r.lane()
	if r.opts.Plan != nil {
		planRoles := r.opts.Plan.Roles
		saved := r.savedRoles()
		if sameAgents(planRoles, saved) {
			// An unchanged lineup keeps the saved conversations and adopts any
			// updated round budget from the plan.
			if planRoles.MaxRounds > 0 && planRoles.MaxRounds != saved.MaxRounds {
				saved.MaxRounds = planRoles.MaxRounds
				r.run.Roles = &saved
			} else if saved.MaxRounds < 1 {
				saved.MaxRounds = planRoles.MaxRounds
			}
			// The roster owns each phase's cadence, so a resume uses it even
			// when the agents are unchanged.
			if planRoles.Cadence != "" {
				saved.Cadence = planRoles.Cadence
			}
			if err := saved.Validate(); err != nil {
				return fmt.Errorf("saved run roles: %w", err)
			}
			return l.useRoles(saved)
		}
		roles := planRoles
		roles.Reviewers = append([]Role(nil), planRoles.Reviewers...)
		if err := roles.Validate(); err != nil {
			return fmt.Errorf("resume roles: %w", err)
		}
		r.run.Roles = &roles
		if err := l.useRoles(roles); err != nil {
			return err
		}
		r.storeLineup(r.run.Phase, roles)
		return nil
	}
	roles := l.lineup()
	if r.opts.Roles != nil {
		roles = *r.opts.Roles
	}
	if planned, ok := FindLineup(r.run.Roster, r.run.Phase); ok {
		roles = planned.Roles(l.maxRounds())
	}
	// The run settings own the round budget. A picker changes agents, not the
	// limit.
	roles.MaxRounds = l.maxRounds()
	if err := roles.Validate(); err != nil {
		return err
	}
	r.run.Roles = &roles
	return l.useRoles(roles)
}

// savedRoles returns the lineup a resume starts from.
func (r *runner) savedRoles() Roles {
	l := r.lane()
	roles := l.lineup()
	if r.run.Roles == nil {
		return roles
	}
	roles = *r.run.Roles
	roles.Reviewers = append([]Role(nil), r.run.Roles.Reviewers...)
	if roles.MaxRounds < 1 {
		roles.MaxRounds = l.maxRounds()
	}
	return roles
}

// sameAgents compares the roles without the run-owned round budget.
func sameAgents(a, b Roles) bool {
	return a.Worker == b.Worker && sameReviewers(a.Reviewers, b.Reviewers)
}

// currentRoles returns a copy of the lineup in force.
func (r *runner) currentRoles() Roles {
	roles := r.lane().lineup()
	roles.Reviewers = append([]Role(nil), roles.Reviewers...)
	return roles
}

// applyRoles switches the lineup for a phase and rebuilds the adapters.
// Sessions belong to the role that made them, so a change starts fresh
// conversations. The chosen lineup is written back to the roster when one is
// saved.
func (r *runner) applyRoles(phase int, roles Roles) error {
	l := r.lane()
	roles.MaxRounds = l.maxRounds()
	if err := roles.Validate(); err != nil {
		return err
	}
	changed := r.storeLineup(phase, roles)
	if roles.Equal(l.lineup()) {
		return r.adoptLineup(l, roles, changed)
	}
	r.run.Roles = &roles
	if err := l.useRoles(roles); err != nil {
		return err
	}
	if err := r.save(); err != nil {
		return err
	}
	r.observe(EventRoles, func(event *Event) {
		event.Roles = r.currentRoles()
		event.Detail = "agents changed"
	})
	return nil
}

// adoptLineup applies a lineup whose agents are unchanged. It keeps the running
// adapters and saves only when the cadence or the roster changed.
func (r *runner) adoptLineup(l *lane, roles Roles, rosterChanged bool) error {
	cadenceChanged := roles.Cadence != l.lineup().Cadence
	if err := l.useRoles(roles); err != nil {
		return err
	}
	if !cadenceChanged && !rosterChanged {
		return nil
	}
	r.run.Roles = &roles
	return r.save()
}

// runnerReport describes where the Herdr runner puts the worker and reviewers.
// The desktop app hosts them as sub-agents; the multiplexer splits a pane per
// role, which is the only shape where the split direction applies.
func runnerReport(environ []string, split string) string {
	if herdr.Detect(environ).Kind == herdr.TargetCore {
		return "runner: herdr (agents as sub-agents of this terminal)"
	}
	return fmt.Sprintf("runner: herdr (agent panes split %s)", split)
}

// storeLineup writes a phase's lineup back to the saved roster. It reports
// whether the roster changed. A run with no roster stays that way.
func (r *runner) storeLineup(phase int, roles Roles) bool {
	if len(r.run.Roster) == 0 {
		return false
	}
	lineup := roles.ForPhase(phase, "")
	if current, ok := FindLineup(r.run.Roster, phase); ok {
		if lineup.Cadence == "" {
			lineup.Cadence = current.Cadence
		}
		if sameAgents(current.Roles(r.lane().maxRounds()), roles) &&
			current.Cadence == lineup.Cadence {
			return false
		}
		if current.Cadence == lineup.Cadence {
			lineup.CadenceSource = current.CadenceSource
			lineup.CadenceReason = current.CadenceReason
		} else {
			lineup.CadenceSource = "edit"
			lineup.CadenceReason = ""
		}
	}
	r.run.Roster = SetLineup(r.run.Roster, lineup)
	return true
}

// finalAgentRole names a final gate role without a phase suffix.
func finalAgentRole(role string) string {
	return "final-" + role
}

// roleSignature names the harness and model an agent runs, so a phase that
// swaps either starts a new Herdr agent.
func roleSignature(cfg config.Config, role Role) string {
	return role.Harness + "\x00" + modelFor(cfg, role)
}

// loop walks phases and tasks until it finishes or stops.
func (r *runner) loop(ctx context.Context) error {
	for {
		if err := ctx.Err(); err != nil {
			return r.runRecorder().Stop(stopReason(ctx))
		}
		// A saved gate resumes at its stage instead of repeating the last
		// handoff or any phase. An already auto-closed run jumps straight to
		// complete.
		if r.run.readyToComplete() {
			return r.complete(ctx)
		}
		l := r.lane()
		todo, _, err := l.loadTodo()
		if err != nil {
			return err
		}
		r.setPhaseNames(todo)
		phase, ok := phaseByNumber(todo, r.run.Phase)
		if !ok {
			return r.complete(ctx)
		}

		// A group in flight resumes every lane that is not done. A fresh group
		// starts when the loop reaches its first phase.
		if r.run.Group != nil {
			group, ok := findGroup(todo, r.run.Group.Name)
			if !ok {
				return r.runRecorder().
					Stop(fmt.Sprintf("parallel group %q is no longer in the design", r.run.Group.Name))
			}
			done, err := r.runGroup(ctx, todo, group)
			if err != nil {
				return err
			}
			if done {
				return nil
			}
			continue
		}
		if group, ok := groupStartingAt(todo, phase.Number); ok && r.teams() > 1 {
			done, err := r.runGroup(ctx, todo, group)
			if err != nil {
				return err
			}
			if done {
				return nil
			}
			continue
		}

		// Skip tasks the binary already ticked, which happens after a crash
		// between ticking and advancing.
		for r.run.Task <= len(phase.Tasks) && phase.Tasks[r.run.Task-1].Done {
			r.run.Task++
			r.run.Round = 1
			r.run.TaskText = ""
		}
		if r.run.Task > len(phase.Tasks) {
			if err := l.endPhase(ctx, phase); err != nil {
				return err
			}
			next, ok := nextPhase(todo, phase.Number)
			if !ok {
				if err := r.beginFinalGate(); err != nil {
					return err
				}
				if err := r.save(); err != nil {
					return err
				}
				return r.complete(ctx)
			}
			if group, ok := groupStartingAt(todo, next.Number); ok && r.teams() > 1 {
				l.retire()
				r.beginPhase(next)
				if err := r.save(); err != nil {
					return err
				}
				r.progress()
				done, err := r.runGroup(ctx, todo, group)
				if err != nil {
					return err
				}
				if done {
					return nil
				}
				continue
			}
			if err := r.startPhase(ctx, next); err != nil {
				return err
			}
			if err := r.save(); err != nil {
				return err
			}
			r.progress()
			continue
		}

		task := phase.Tasks[r.run.Task-1]
		if err := l.task(ctx, todo, phase, task); err != nil {
			return err
		}
		r.run.Task++
		r.run.Round = 1
		r.run.TaskText = ""
		if err := r.save(); err != nil {
			return err
		}
	}
}

// phaseReviewTask is the reviewer's task label for the whole phase.
func phaseReviewTask(phase change.Phase) change.Task {
	var b strings.Builder
	b.WriteString(phase.Name)
	for _, task := range phase.Tasks {
		fmt.Fprintf(&b, "\n- %s", task.Text)
	}
	return change.Task{Text: b.String()}
}

// phaseReviewLabel names a phase in feedback and run logs.
func phaseReviewLabel(phase change.Phase) string {
	return fmt.Sprintf("phase %d (%s)", phase.Number, phase.Name)
}

// renderReviewerCheck appends the handoff reviewers' findings.
func renderReviewerCheck(verdicts []Verdict) string {
	var b strings.Builder
	b.WriteString("\n## Reviewer check\n\n")
	for i, verdict := range verdicts {
		status := "approved"
		if !verdict.Approved {
			status = "requested changes"
		}
		fmt.Fprintf(&b, "- Reviewer %d (%s): %s\n", i+1, verdict.Reviewer, status)
		if intent := strings.TrimSpace(verdict.Intent); intent != "" {
			fmt.Fprintf(&b, "  - Intent: %s\n", intent)
		}
		for _, good := range verdict.Good {
			fmt.Fprintf(&b, "  - Good: %s\n", good)
		}
		for _, issue := range verdict.Issues {
			fmt.Fprintf(&b, "  - Issue: %s\n", issue)
		}
	}
	return b.String()
}

// complete runs the final gate, writes the close-out, writes the run summary,
// then closes the run. A run stopped in the ship-time resync continues that
// stage even when auto-close already finished the change folder.
func (r *runner) complete(ctx context.Context) error {
	if r.run.Gate != nil && r.run.Gate.Stage == GateStageResync {
		return r.resync(ctx)
	}
	if r.run.Close.Closed() {
		return r.finish(r.run.Close.TasksDone, r.run.Close.TasksTotal)
	}
	if err := r.beginFinalGate(); err != nil {
		return err
	}
	if err := r.selectFinalRoles(ctx); err != nil {
		return err
	}
	if err := r.finalGate(ctx); err != nil {
		return err
	}
	if err := r.writeCloseout(ctx); err != nil {
		return err
	}
	if err := r.writeRunSummary(); err != nil {
		return err
	}
	done, total := r.taskCounts()
	if err := r.autoClose(); err != nil {
		return err
	}
	return r.finish(done, total)
}

// taskCounts reads done/total task counts from the worktree design before
// auto-close deletes changes/<slug>/.
func (r *runner) taskCounts() (done, total int) {
	if _, todo, err := r.lane().readDesign(); err == nil {
		return todo.Counts()
	}
	return 0, 0
}

// beginFinalGate records the gate's starting position as soon as the last
// handoff is written, so a crash resumes into the gate. A run with no final
// verify commands and no final reviewers keeps today's behavior.
func (r *runner) beginFinalGate() error {
	if r.run.Gate != nil {
		return nil
	}
	if r.policy.FinalVerify.Empty() &&
		(r.run.Final == nil || len(r.run.Final.Reviewers) == 0) {
		return nil
	}
	r.run.Gate = &GateState{Stage: GateStageSync, Budgets: newBudgets()}
	if err := r.save(); err != nil {
		return err
	}
	return r.syncFinalReviews()
}

// selectFinalRoles asks for the final gate's lineup after the gate is saved, so
// a dismissed or crashed picker resumes into the gate and asks again. A nil or
// unchanged answer writes nothing. A changed worker or reviewer replaces the
// saved lineup, and a changed reviewer list becomes explicit, so it no longer
// follows the run. The run settings keep the round budget and verify commands.
func (r *runner) selectFinalRoles(ctx context.Context) error {
	if r.opts.SelectRoles == nil || r.run.Gate == nil ||
		r.run.Gate.Stage == GateStageApproved || r.run.Final == nil {
		return nil
	}
	current := r.run.Final.Roles()
	picked, err := r.opts.SelectRoles(ctx, RoleRequest{
		Change:      r.opts.Slug,
		Mode:        r.run.Profile,
		MaxRounds:   current.MaxRounds,
		Current:     current,
		Final:       true,
		FinalVerify: !r.policy.FinalVerify.Empty(),
	})
	if err != nil {
		return err
	}
	if picked == nil || sameAgents(current, *picked) {
		return nil
	}
	// The gate owns the round budget; a picker only changes the agents.
	picked.MaxRounds = current.MaxRounds
	if err := picked.Validate(); err != nil {
		return fmt.Errorf("final gate roles: %w", err)
	}
	r.run.Final.Worker = picked.Worker
	if !sameReviewers(current.Reviewers, picked.Reviewers) {
		r.run.Final.ReviewersFrom = FinalReviewersFromFinal
	}
	r.run.Final.Reviewers = append([]Role(nil), picked.Reviewers...)
	if err := r.save(); err != nil {
		return err
	}
	return r.syncFinalReviews()
}

// finish closes the run.
func (r *runner) finish(done, total int) error {
	r.run.Status = Done
	r.run.StopReason = ""
	r.run.Step = ""
	if err := r.save(); err != nil {
		return err
	}
	commitMode := r.opts.Config.Implement.Commit
	if (commitMode == config.CommitUnsigned || commitMode == config.CommitSign) && r.worktree != nil {
		if err := r.worktree.Remove(false); err != nil {
			return fmt.Errorf("remove worktree: %w", err)
		}
	}
	r.report("run %s done: %d/%d tasks, %d checkpoints, branch %s",
		r.run.ID, done, total, len(r.run.Checkpoints), r.run.Branch)
	r.observe(EventDone, func(event *Event) {
		event.Detail = fmt.Sprintf("%d/%d tasks", done, total)
	})
	r.eventMu.Lock()
	r.display.Done(r.event())
	r.eventMu.Unlock()
	return nil
}

// startPhase moves the run to a new phase with fresh sessions. A phase
// boundary is also where a person may swap the agents.
func (r *runner) startPhase(ctx context.Context, phase change.Phase) error {
	if err := r.selectRoles(ctx, phase); err != nil {
		if ctx.Err() != nil {
			return r.runRecorder().Stop(stopReason(ctx))
		}
		return err
	}
	r.beginPhase(phase)
	// Rebuild after the phase moves so the adapters carry the new phase's agent
	// names even when the lineup itself did not change.
	return r.lane().useRoles(r.lane().lineup())
}

// beginPhase moves the run to a phase without asking for a lineup.
func (r *runner) beginPhase(phase change.Phase) {
	r.run.Phase = phase.Number
	r.run.Task = 1
	r.run.Round = 1
	r.run.Attempt = 1
	r.run.VerifyTotal = 0
	r.run.clearGateFailures()
	r.run.TaskText = ""
	r.lane().resetMarkers()
	r.run.PhaseReview = false
	r.run.Review = nil
	r.run.Step = ""
	r.run.clearWorkerReviewerSessions()
	r.observePhase(EventPhaseStarted, phase)
}

// selectRoles chooses the lineup for a phase boundary. A saved roster entry is
// the plan; a picker may change it, and the change is written back. A nil
// picker or a nil answer applies the plan, or keeps the current roles when
// there is none.
func (r *runner) selectRoles(ctx context.Context, phase change.Phase) error {
	current := r.currentRoles()
	planned, hasPlan := FindLineup(r.run.Roster, phase.Number)
	if hasPlan {
		current = planned.Roles(r.lane().maxRounds())
	}
	if r.opts.SelectRoles == nil {
		if hasPlan {
			return r.applyRoles(phase.Number, current)
		}
		return nil
	}
	roles, err := r.opts.SelectRoles(ctx, RoleRequest{
		Change:    r.opts.Slug,
		Mode:      r.run.Profile,
		Phase:     phase.Number,
		PhaseName: phase.Name,
		MaxRounds: r.lane().maxRounds(),
		Current:   current,
	})
	if err != nil {
		return err
	}
	if roles == nil {
		if hasPlan {
			return r.applyRoles(phase.Number, current)
		}
		return nil
	}
	return r.applyRoles(phase.Number, *roles)
}

// runRecorder returns the run lane's recorder, building it before setup when
// this is the first call.
func (r *runner) runRecorder() *recorder {
	if r.rec == nil {
		r.rec = newRecorder(r, &runProgress{r: r}, 0, r.runLimits)
	}
	return r.rec
}

// runLimits reads the run lane's budgets, or the policy's before setup built
// the lane.
func (r *runner) runLimits() limits {
	if r.seq == nil {
		return limits{
			MaxRounds:      r.policy.MaxRounds,
			MaxVerifyFails: r.policy.MaxVerifyFails,
		}
	}
	return r.seq.limits()
}

// halt records the first stop reason, refreshes every live lane's window into
// the run record, saves it once, and reports the stop from the lane that asked.
// The first lane to stop wins; the others keep that reason when they halt.
func (r *runner) halt(reason string, from *recorder) error {
	r.mu.Lock()
	if r.halted {
		first := r.run.StopReason
		if first == "" {
			first = reason
		}
		r.mu.Unlock()
		return fmt.Errorf("%w: %s", ErrStopped, first)
	}
	r.halted = true
	if r.haltCh != nil {
		close(r.haltCh)
	}
	r.run.Status = Stopped
	r.run.StopReason = reason
	r.refreshWindowsLocked()
	saveErr := r.runs.Save(r.run)
	r.mu.Unlock()
	if saveErr != nil {
		return fmt.Errorf("%s (and save failed: %w)", reason, saveErr)
	}
	r.writeStoppedSummary()
	r.report("run %s stopped: %s", r.run.ID, reason)
	from.Emit(EventStopped, func(event *Event) {
		event.Detail = reason
		event.Blocker = cloneBlocker(from.sink.cursor().Blocker)
	})
	r.eventMu.Lock()
	r.display.Stopped(from.Event(), reason)
	r.eventMu.Unlock()
	return fmt.Errorf("%w: %s", ErrStopped, reason)
}

// refreshWindowsLocked refreshes every live lane's open window into the run
// record. Only the window is copied: other lanes write the rest of their cursor
// without the run lock. The caller holds r.mu.
func (r *runner) refreshWindowsLocked() {
	if r.rec != nil {
		r.rec.refreshInto(r.run)
	}
	for _, rec := range r.live {
		rec.refreshInto(r.run)
	}
}

// registerLane makes a group lane's recorder visible to a stop while its lane
// runs.
func (r *runner) registerLane(rec *recorder) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.live == nil {
		r.live = map[int]*recorder{}
	}
	r.live[rec.lane] = rec
}

// unregisterLane drops a finished lane's recorder, so a later stop does not
// refresh a window whose goroutine is gone.
func (r *runner) unregisterLane(rec *recorder) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.live, rec.lane)
}

// stopReason names why the run context ended.
func stopReason(ctx context.Context) string {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return "max_run_duration reached"
	}
	return "canceled"
}

// save persists the run through the run lane's recorder. A display reloads the
// run view after a successful save, so the trigger is sent once r.mu is
// released.
func (r *runner) save() error {
	return r.runRecorder().Save()
}

// halted reports whether any lane asked the run to stop.
func (r *runner) isHalted() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.halted
}

// haltSignal closes when the run halts, so a hold waiting on an agent ends with
// the run. The channel is created lazily because a test may build a runner
// literal; a halt before it exists returns an already-closed channel.
func (r *runner) haltSignal() <-chan struct{} {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.haltCh == nil {
		r.haltCh = make(chan struct{})
		if r.halted {
			close(r.haltCh)
		}
	}
	return r.haltCh
}

// report writes a progress line to the plain stream, or to the live observer.
func (r *runner) report(format string, args ...any) {
	line := fmt.Sprintf(format, args...)
	if r.opts.Observer != nil {
		r.runRecorder().Emit(EventLog, func(event *Event) {
			event.Detail = "gv"
			event.Log = line
		})
		return
	}
	r.eventMu.Lock()
	defer r.eventMu.Unlock()
	if r.opts.Stdout != nil {
		_, _ = fmt.Fprintln(r.opts.Stdout, line)
	}
}

// reportWarning writes a non-blocking warning to the live observer or Stderr.
func (r *runner) reportWarning(format string, args ...any) {
	line := fmt.Sprintf(format, args...)
	if r.opts.Observer != nil {
		r.runRecorder().Emit(EventLog, func(event *Event) {
			event.Detail = "gv"
			event.Note = harness.NoteWarn
			event.Log = "warning: " + line
		})
		return
	}
	r.eventMu.Lock()
	defer r.eventMu.Unlock()
	if r.opts.Stderr != nil {
		_, _ = fmt.Fprintf(r.opts.Stderr, "warning: %s\n", line)
	}
}

// progress sends the current position to the display.
func (r *runner) progress() {
	r.runRecorder().Progress()
}

// observe sends one event with the run's common fields filled in.
func (r *runner) observe(kind EventKind, mutate func(*Event)) {
	r.runRecorder().Emit(kind, mutate)
}

// observePhase sends an event that names a phase.
func (r *runner) observePhase(kind EventKind, phase change.Phase) {
	r.observe(kind, func(event *Event) {
		event.Phase = phase.Number
		event.PhaseName = phase.Name
		event.Roles = r.currentRoles()
	})
}

// event is the display view of the run.
func (r *runner) event() herdr.Event {
	return r.runRecorder().Event()
}

// reportRole reports a resolved role and warns about an unmapped tier.
func (r *runner) reportRole(role string, spec Role) {
	model := modelFor(r.opts.Config, spec)
	if model == "" && spec.Tier != "" {
		r.report("warning: no model mapped for tier %q on %s; using the harness default", spec.Tier, spec.Harness)
	}
	r.report("%s: %s", role, spec.String())
}

// firstOpen returns the first unfinished phase and task position.
func firstOpen(todo *change.Todo) (change.Phase, int, bool) {
	for _, phase := range todo.Phases {
		for i, task := range phase.Tasks {
			if !task.Done {
				return phase, i + 1, true
			}
		}
	}
	return change.Phase{}, 0, false
}

// locate returns the task at a position.
func locate(todo *change.Todo, phaseNumber, taskIndex int) (change.Task, bool) {
	phase, ok := phaseByNumber(todo, phaseNumber)
	if !ok || taskIndex < 1 || taskIndex > len(phase.Tasks) {
		return change.Task{}, false
	}
	return phase.Tasks[taskIndex-1], true
}

// phaseByNumber finds a phase by its position in the TODO.
func phaseByNumber(todo *change.Todo, number int) (change.Phase, bool) {
	for _, phase := range todo.Phases {
		if phase.Number == number {
			return phase, true
		}
	}
	return change.Phase{}, false
}

// nextPhase returns the next phase with tasks.
func nextPhase(todo *change.Todo, current int) (change.Phase, bool) {
	for _, phase := range todo.Phases {
		if phase.Number > current && len(phase.Tasks) > 0 {
			return phase, true
		}
	}
	return change.Phase{}, false
}

// globalTask numbers a task across the whole change, 1-based.
func globalTask(todo *change.Todo, phase change.Phase, index int) int {
	total := 0
	for _, candidate := range todo.Phases {
		if candidate.Number == phase.Number {
			return total + index
		}
		total += len(candidate.Tasks)
	}
	return index
}

// parseDuration reads an optional duration.
func parseDuration(value string) time.Duration {
	if value == "" {
		return 0
	}
	parsed, err := time.ParseDuration(value)
	if err != nil {
		return 0
	}
	return parsed
}

// shortCommit shortens a hash for logs.
func shortCommit(hash string) string {
	if len(hash) <= 7 {
		return hash
	}
	return hash[:7]
}

// harnessOptions maps config onto one harness's options.
func harnessOptions(cfg config.Config, name string) harness.Options {
	settings := cfg.Harness[name]
	return harness.Options{
		Tiers:         settings.Tiers,
		Command:       settings.Command,
		ReadOnlyAgent: settings.ReadOnlyAgent,
	}
}

// modelFor resolves a role's exact model or its tier.
func modelFor(cfg config.Config, role Role) string {
	return role.ModelFor(cfg.Harness[role.Harness].Tiers)
}

// copyTree copies files and folders, preserving file modes. It is how the
// change folder reaches the worktree before the branch has committed it.
func copyTree(src, dst string) error {
	info, err := os.Stat(src)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		content, err := os.ReadFile(src) //nolint:gosec // project file
		if err != nil {
			return err
		}
		return fsx.WriteFile(dst, content)
	}
	if err := os.MkdirAll(dst, info.Mode().Perm()); err != nil {
		return err
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if err := copyTree(
			filepath.Join(src, entry.Name()),
			filepath.Join(dst, entry.Name()),
		); err != nil {
			return err
		}
	}
	return nil
}

// recordChangeCopy hashes every file in the main tree's change folder, keyed
// by its repo-relative path. Landing compares those hashes with the main tree
// before a merge, so it can move the run's own start copy out of the way and
// refuse to overwrite a person's later edits. It hashes the whole folder in one
// git call.
func recordChangeCopy(repo *gitx.Repo, root, dir string) (map[string]string, error) {
	resolvedRoot := root
	if resolved, err := filepath.EvalSymlinks(root); err == nil {
		resolvedRoot = resolved
	}
	var paths []string
	var keys []string
	err := filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		resolved := path
		if resolvedPath, err := filepath.EvalSymlinks(path); err == nil {
			resolved = resolvedPath
		}
		rel, err := filepath.Rel(resolvedRoot, resolved)
		if err != nil {
			return fmt.Errorf("make %s relative to %s: %w", path, root, err)
		}
		paths = append(paths, path)
		keys = append(keys, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		return nil, err
	}
	hashes, err := repo.HashObjects(paths)
	if err != nil {
		return nil, fmt.Errorf("hash change copy: %w", err)
	}
	copied := make(map[string]string, len(paths))
	for i, key := range keys {
		copied[key] = hashes[i]
	}
	return copied, nil
}
