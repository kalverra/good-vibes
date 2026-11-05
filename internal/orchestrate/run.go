package orchestrate

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/gitx"
	"github.com/kalverra/good-vibes/internal/harness"
	"github.com/kalverra/good-vibes/internal/herdr"
	"github.com/kalverra/good-vibes/internal/implement"
	herdrrunner "github.com/kalverra/good-vibes/internal/runner"
)

// ErrStopped reports a run that stopped and can resume.
var ErrStopped = errors.New("run stopped")

// Options configures one orchestrated run.
type Options struct {
	ProjectDir string
	Config     config.Config
	Slug       string
	// Mode is the run label. Empty leaves the run unlabeled.
	Mode string
	// Roles overrides the config's worker and reviewers for a new run.
	Roles *Roles
	// Roster is the per-phase lineup for a new run, or an edited roster on a
	// resume. Nil keeps the saved roster on a resume and the config's lineup on
	// a new run.
	Roster []PhaseLineup
	// Final is the edited final gate lineup from the start screen. Nil keeps
	// the config's lineup on a new run and the saved lineup on a resume.
	Final *FinalLineup
	// SelectRoles asks for a new lineup at a phase boundary. Nil keeps the
	// current roles.
	SelectRoles RolePicker
	// Observer receives live events. Nil discards them.
	Observer Observer
	// Teams caps how many phases of a parallel group run at once. Zero uses
	// config for a new run and the saved setting for a resume. Above zero it
	// wins over both.
	Teams int
	// Resume continues the newest run for the slug instead of starting one.
	Resume bool
	// RunID resumes a named run instead of the newest one. It implies Resume.
	RunID string
	// Harness resolves adapters. Nil uses harness.Lookup.
	Harness func(string, harness.Options) (harness.Adapter, error)
	// Now is the clock. Nil uses time.Now.
	Now func() time.Time
	// Environ tells the display which Herdr this run sits in: HC_TERMINAL_ID
	// for the desktop app, HERDR_ENV and HERDR_PANE_ID for the multiplexer.
	// Nil means no Herdr, so tests never report to the terminal they run in.
	Environ []string
	// Display overrides the Herdr reporter. Nil builds one from Environ.
	Display herdr.Display
	// Stdout and Stderr receive streamed harness output. Nil discards it.
	Stdout io.Writer
	Stderr io.Writer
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
	if opts.RunID != "" {
		opts.Resume = true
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
	if !opts.Resume && opts.Teams > 0 {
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
	if opts.Resume {
		applyRunSettings(&opts.Config, run.Settings)
		// A resume may pick a new count. It wins over the saved setting and is
		// saved for the next resume.
		if opts.Teams > 0 {
			opts.Config.Implement.Teams = opts.Teams
			run.Settings.Teams = opts.Teams
		}
	}

	r := &runner{opts: opts, roles: roles, run: run, runs: runs, display: newDisplay(opts)}
	stopReason := ""
	if err := r.setup(repo, opts.Resume); err != nil {
		stopReason = err.Error()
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
			return r.run, nil
		}
		if errors.Is(err, ErrStopped) {
			return r.run, err
		}
		stopReason = err.Error()
	}

	if err := r.stop(stopReason); err != nil {
		return r.run, err
	}
	return r.run, fmt.Errorf("%w: %s", ErrStopped, stopReason)
}

// claimRun loads the run a start or resume will drive, along with its roles.
func claimRun(runs *Store, opts Options) (*Run, Roles, error) {
	if opts.Resume {
		return resumeRun(runs, opts)
	}
	return newRun(runs, opts)
}

// resumeRun loads a saved run and the roles it was started with.
func resumeRun(runs *Store, opts Options) (*Run, Roles, error) {
	var loaded *Run
	var err error
	if opts.RunID != "" {
		loaded, err = runs.Find(opts.Slug, opts.RunID)
	} else {
		loaded, err = runs.Latest(opts.Slug)
	}
	if err != nil {
		if errors.Is(err, ErrNoRun) {
			return nil, Roles{}, fmt.Errorf("change %q has no run to resume", opts.Slug)
		}
		return nil, Roles{}, err
	}
	if loaded.Status == Done {
		return nil, Roles{}, fmt.Errorf("run %s for %q is done", loaded.ID, opts.Slug)
	}
	if opts.Final != nil {
		final := opts.Final.Clone()
		if err := validateFinalLineup(final); err != nil {
			return nil, Roles{}, err
		}
		loaded.Final = &final
	}
	var roles Roles
	if loaded.Roles != nil && loaded.Roles.Worker.Harness != "" {
		roles = *loaded.Roles
		roles.Reviewers = append([]Role(nil), loaded.Roles.Reviewers...)
	}
	if roles.MaxRounds < 1 {
		resolved, err := ResolveRoles(opts.Config)
		if err != nil {
			return nil, Roles{}, err
		}
		if loaded.Roles == nil || loaded.Roles.Worker.Harness == "" {
			roles = resolved
		} else {
			roles.MaxRounds = resolved.MaxRounds
		}
	}
	if opts.Roster != nil {
		if err := ValidateLineups(roles.MaxRounds, opts.Roster); err != nil {
			return nil, Roles{}, fmt.Errorf("roster: %w", err)
		}
		loaded.Roster = CloneLineups(opts.Roster)
	} else if err := ValidateLineups(roles.MaxRounds, loaded.Roster); err != nil {
		return nil, Roles{}, fmt.Errorf("saved roster: %w", err)
	}
	return loaded, roles, nil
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
	opts  Options
	roles Roles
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
	// eventMu serializes events, reporting, and display calls. Lanes run in
	// parallel and share one observer and display.
	eventMu sync.Mutex

	// changes and worktree are the sequential lane's change folder and tree.
	// A lane keeps its own pointers so a parallel run can give each team a
	// different tree.
	changes   *change.Store
	worktree  *gitx.Worktree
	worker    harness.Adapter
	reviewers []harness.Adapter
	turns     *herdrrunner.Runner

	callTimeout time.Duration
	maxDuration time.Duration
	display     herdr.Display
	prompts     promptSet

	// phaseNames maps each design phase to its display name for Herdr events.
	// The run view owns the progress and spend a dashboard renders.
	phaseNames map[int]string

	// seq is the sequential run's lane. A parallel run creates one lane per
	// phase at the point where the design marks a group.
	seq *lane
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

// setup creates or reattaches the worktree and resolves the adapters.
func (r *runner) setup(repo *gitx.Repo, resume bool) error {
	cfg := r.opts.Config
	r.warnStaleBinary(repo)
	r.callTimeout = parseDuration(cfg.Implement.CallTimeout)
	r.maxDuration = parseDuration(cfg.Implement.MaxRunDuration)
	prompts, err := loadReviewPrompts(cfg, r.opts.ProjectDir)
	if err != nil {
		return err
	}
	r.prompts = prompts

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
		r.run.Branch = branch
		r.run.Worktree = dir
		r.run.Base = base
	}
	worktree, err := repo.EnsureWorktree(r.run.Worktree, r.run.Branch, r.run.Base)
	if err != nil {
		return err
	}
	r.repo = repo
	r.worktree = worktree
	r.changes = change.NewStore(filepath.Join(worktree.Dir, cfg.Change.Dir))
	r.seq = &lane{r: r, groupIndex: -1, worktree: worktree, changes: r.changes}
	if err := fsx.MkdirAll(filepath.Join(worktree.Dir, ".good-vibes", "runs", r.run.ID)); err != nil {
		return fmt.Errorf("create worktree run folder: %w", err)
	}

	if !resume {
		// Reusing an existing run branch means the branch head, not the main
		// tree, is the base replay builds from.
		head, err := worktree.Head()
		if err != nil {
			return err
		}
		r.run.Base = head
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

	ch, proposal, _, todo, err := implement.Validate(r.changes, cfg, r.opts.Slug)
	if err != nil {
		return err
	}
	_ = ch
	r.setPhaseNames(todo)
	if !resume {
		phase, index, ok := firstOpen(todo)
		if !ok {
			return fmt.Errorf("all tasks in %q are done; run `good-vibes done %s`", r.opts.Slug, r.opts.Slug)
		}
		r.run.Phase = phase.Number
		r.run.Task = index
		r.run.TaskText = change.NormalizeTaskText(phase.Tasks[index-1].Text)
		if proposal.Meta.Status != change.StatusImplementing {
			proposal.Meta.Status = change.StatusImplementing
			if err := proposal.Save(); err != nil {
				return err
			}
		}
	} else if r.run.Group == nil && r.run.TaskText == "" {
		task, ok := locate(todo, r.run.Phase, r.run.Task)
		if ok {
			r.run.TaskText = change.NormalizeTaskText(task.Text)
		}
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

	if err := r.applyRunRoles(resume); err != nil {
		return err
	}
	if err := r.resolveAdapters(cfg); err != nil {
		return err
	}
	if err := r.resolveFinalLineup(todo); err != nil {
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
	if phase, ok := phaseByNumber(todo, r.run.Phase); ok {
		r.observePhase(EventPhaseStarted, phase)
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

// resolveFinalLineup saves the final gate's worker and round budget. A new run
// resolves them from config and the last phase's lineup; a resume keeps what
// it saved. An empty final worker inherits the last phase's worker.
func (r *runner) resolveFinalLineup(todo *change.Todo) error {
	if r.run.Final != nil && r.run.Final.Worker.Harness != "" {
		return nil
	}
	last := r.roles
	if phase, ok := lastPhaseWithTasks(todo); ok {
		if planned, ok := FindLineup(r.run.Roster, phase.Number); ok {
			last = planned.Roles(r.roles.MaxRounds)
		}
	}
	final, err := ResolveFinalRoles(r.opts.Config, last)
	if err != nil {
		return err
	}
	r.run.Final = &FinalLineup{
		Worker:    final.Worker,
		Reviewers: final.Reviewers,
		MaxRounds: final.MaxRounds,
	}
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
	var last change.Phase
	found := false
	for _, phase := range todo.Phases {
		if len(phase.Tasks) > 0 {
			last = phase
			found = true
		}
	}
	return last, found
}

// applyRunRoles chooses the lineup for the run. A resumed run keeps its saved
// roles unless the caller supplies an edited lineup or the roster plans a
// different one; a new run uses the starting phase's roster entry, the picked
// roles, or the config's defaults.
func (r *runner) applyRunRoles(resume bool) error {
	if resume {
		saved := r.savedRoles()
		if r.opts.Roles != nil {
			roles := *r.opts.Roles
			roles.Reviewers = append([]Role(nil), r.opts.Roles.Reviewers...)
			if sameAgents(roles, saved) {
				// An unchanged lineup keeps the saved budget and conversations.
				if err := saved.Validate(); err != nil {
					return fmt.Errorf("saved run roles: %w", err)
				}
				r.roles = saved
				return nil
			}
			roles.MaxRounds = r.roles.MaxRounds
			if err := roles.Validate(); err != nil {
				return fmt.Errorf("resume roles: %w", err)
			}
			r.clearRoleSessions()
			r.roles = roles
			r.run.Roles = &roles
			r.storeLineup(r.run.Phase, roles)
			return nil
		}
		if planned, ok := FindLineup(r.run.Roster, r.run.Phase); ok {
			roles := planned.Roles(r.roles.MaxRounds)
			if !sameAgents(roles, saved) {
				if err := roles.Validate(); err != nil {
					return fmt.Errorf("resume roster: %w", err)
				}
				r.clearRoleSessions()
				r.roles = roles
				r.run.Roles = &roles
				return nil
			}
		}
		if err := saved.Validate(); err != nil {
			return fmt.Errorf("saved run roles: %w", err)
		}
		r.roles = saved
		return nil
	}
	roles := r.roles
	if r.opts.Roles != nil {
		roles = *r.opts.Roles
	}
	if planned, ok := FindLineup(r.run.Roster, r.run.Phase); ok {
		roles = planned.Roles(r.roles.MaxRounds)
	}
	// The run settings own the round budget. A picker changes agents, not the
	// limit.
	roles.MaxRounds = r.roles.MaxRounds
	if err := roles.Validate(); err != nil {
		return err
	}
	r.roles = roles
	r.run.Roles = &roles
	return nil
}

// savedRoles returns the lineup a resume starts from.
func (r *runner) savedRoles() Roles {
	roles := r.roles
	if r.run.Roles == nil {
		return roles
	}
	roles = *r.run.Roles
	roles.Reviewers = append([]Role(nil), r.run.Roles.Reviewers...)
	if roles.MaxRounds < 1 {
		roles.MaxRounds = r.roles.MaxRounds
	}
	return roles
}

// sameAgents compares the roles without the run-owned round budget.
func sameAgents(a, b Roles) bool {
	if a.Worker != b.Worker || len(a.Reviewers) != len(b.Reviewers) {
		return false
	}
	for i := range a.Reviewers {
		if a.Reviewers[i] != b.Reviewers[i] {
			return false
		}
	}
	return true
}

// clearRoleSessions drops the conversations a changed lineup cannot reuse.
func (r *runner) clearRoleSessions() {
	for key := range r.run.Sessions {
		if strings.HasPrefix(key, "worker") || strings.HasPrefix(key, "reviewer") {
			delete(r.run.Sessions, key)
		}
	}
}

// currentRoles returns a copy of the lineup in force.
func (r *runner) currentRoles() Roles {
	roles := r.roles
	roles.Reviewers = append([]Role(nil), r.roles.Reviewers...)
	return roles
}

// applyRoles switches the lineup for a phase and rebuilds the adapters.
// Sessions belong to the role that made them, so a change starts fresh
// conversations. The chosen lineup is written back to the roster when one is
// saved.
func (r *runner) applyRoles(phase int, roles Roles) error {
	roles.MaxRounds = r.roles.MaxRounds
	if err := roles.Validate(); err != nil {
		return err
	}
	changed := r.storeLineup(phase, roles)
	if roles.Equal(r.roles) {
		if changed {
			return r.save()
		}
		return nil
	}
	r.clearRoleSessions()
	r.roles = roles
	r.run.Roles = &roles
	if err := r.resolveAdapters(r.opts.Config); err != nil {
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
	if current, ok := FindLineup(r.run.Roster, phase); ok {
		if sameAgents(current.Roles(r.roles.MaxRounds), roles) {
			return false
		}
	}
	r.run.Roster = SetLineup(r.run.Roster, roles.ForPhase(phase, ""))
	return true
}

// resolveAdapters looks up the worker and reviewer adapters for the current
// phase.
func (r *runner) resolveAdapters(cfg config.Config) error {
	return r.resolveAdaptersWith(cfg, r.agentRole)
}

// resolveFinalAdapters looks up the final gate's adapters. Final roles carry no
// phase suffix and read as "final-worker" and "final-reviewer".
func (r *runner) resolveFinalAdapters(cfg config.Config) error {
	return r.resolveAdaptersWith(cfg, finalAgentRole)
}

// resolveAdaptersWith looks up the worker and reviewer adapters and wraps each
// under the name the role namer returns.
func (r *runner) resolveAdaptersWith(cfg config.Config, namer func(string) string) error {
	if cfg.Implement.Runner == config.RunnerHerdr {
		if r.turns == nil {
			turns, err := herdrrunner.New(herdrrunner.Options{
				Worktree:  r.worktree.Dir,
				RunID:     r.run.ID,
				Change:    r.opts.Slug,
				Reviewers: len(r.roles.Reviewers),
				Split:     cfg.Implement.HerdrSplit,
				Environ:   r.opts.Environ,
				Stderr:    r.opts.Stderr,
			})
			if err != nil {
				return err
			}
			r.turns = turns
			r.report("%s", runnerReport(r.opts.Environ, cfg.Implement.HerdrSplit))
		}
		r.turns.SetReviewers(len(r.roles.Reviewers))
	}

	worker, err := r.opts.Harness(r.roles.Worker.Harness, harnessOptions(cfg, r.roles.Worker.Harness))
	if err != nil {
		return err
	}
	worker, err = r.wrapAdapter(worker, namer("worker"), roleSignature(cfg, r.roles.Worker))
	if err != nil {
		return err
	}
	r.worker = worker
	r.reportRole("worker", r.roles.Worker)
	reviewers := make([]harness.Adapter, 0, len(r.roles.Reviewers))
	for i, role := range r.roles.Reviewers {
		adapter, err := r.opts.Harness(role.Harness, harnessOptions(cfg, role.Harness))
		if err != nil {
			return err
		}
		adapter, err = r.wrapAdapter(
			adapter,
			namer(fmt.Sprintf("reviewer-%d", i+1)),
			roleSignature(cfg, role),
		)
		if err != nil {
			return err
		}
		r.reportRole("reviewer", role)
		reviewers = append(reviewers, adapter)
	}
	r.reviewers = reviewers
	if cfg.Implement.Permissions == "yolo" {
		r.report("warning: permissions = yolo; the worker and reviewers skip harness permission checks")
	}
	return nil
}

// agentRole qualifies a sequential role with the run's phase so each phase's
// agents get their own Herdr name.
func (r *runner) agentRole(role string) string {
	return phaseAgentRole(r.run.Phase, role)
}

// phaseAgentRole qualifies a role with a phase number.
func phaseAgentRole(phase int, role string) string {
	return fmt.Sprintf("%s-p%d", role, phase)
}

// finalAgentRole names a final gate role without a phase suffix.
func finalAgentRole(role string) string {
	return "final-" + role
}

// wrapAdapter sends an adapter's turns to a Herdr pane when the run uses the
// Herdr runner.
func (r *runner) wrapAdapter(adapter harness.Adapter, role, signature string) (harness.Adapter, error) {
	if r.turns == nil {
		return adapter, nil
	}
	return r.turns.WrapWith(adapter, role, signature)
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
			return r.stopContext(ctx)
		}
		// A saved gate resumes at its stage instead of repeating the last
		// handoff or any phase.
		if r.run.Gate != nil {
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
				return r.stop(fmt.Sprintf("parallel group %q is no longer in the design", r.run.Group.Name))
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
		for _, blocker := range verdict.Blockers {
			fmt.Fprintf(&b, "  - blocker: %s\n", blocker)
		}
		for _, nit := range verdict.Nits {
			fmt.Fprintf(&b, "  - nit: %s\n", nit)
		}
	}
	return b.String()
}

// complete runs the final gate, writes the run summary, then closes the run.
func (r *runner) complete(ctx context.Context) error {
	if err := r.beginFinalGate(); err != nil {
		return err
	}
	if err := r.finalGate(ctx); err != nil {
		return err
	}
	if err := r.writeRunSummary(); err != nil {
		return err
	}
	return r.finish()
}

// beginFinalGate records the gate's starting position as soon as the last
// handoff is written, so a crash resumes into the gate. A run with no final
// verify commands and no final reviewers keeps today's behavior.
func (r *runner) beginFinalGate() error {
	if r.run.Gate != nil {
		return nil
	}
	if r.opts.Config.Implement.Final.Verify.Empty() &&
		(r.run.Final == nil || len(r.run.Final.Reviewers) == 0) {
		return nil
	}
	r.run.Gate = &GateState{Stage: GateStageVerify, Budgets: newBudgets(1)}
	return r.save()
}

// finish closes the run.
func (r *runner) finish() error {
	r.run.Status = Done
	r.run.StopReason = ""
	if err := r.save(); err != nil {
		return err
	}
	done, total := 0, 0
	if _, todo, err := r.lane().readDesign(); err == nil {
		done, total = todo.Counts()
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
			return r.stopContext(ctx)
		}
		return err
	}
	r.beginPhase(phase)
	// Resolve again after the phase moves so the adapters carry the new phase's
	// agent names even when the lineup itself did not change.
	return r.resolveAdapters(r.opts.Config)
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
	r.run.Pending = ""
	r.run.PhaseReview = false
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
		current = planned.Roles(r.roles.MaxRounds)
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
		MaxRounds: r.roles.MaxRounds,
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

// stop marks the run stopped and returns a resumable error. The first lane to
// stop wins; the others keep that reason when they halt.
func (r *runner) stop(reason string) error {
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
	r.run.Status = Stopped
	r.run.StopReason = reason
	if r.seq != nil {
		r.seq.snapshotInFlight()
	}
	saveErr := r.runs.Save(r.run)
	r.mu.Unlock()
	if saveErr != nil {
		return fmt.Errorf("%s (and save failed: %w)", reason, saveErr)
	}
	r.writeStoppedSummary()
	r.report("run %s stopped: %s", r.run.ID, reason)
	r.observe(EventStopped, func(event *Event) {
		event.Detail = reason
	})
	r.eventMu.Lock()
	r.display.Stopped(r.event(), reason)
	r.eventMu.Unlock()
	return fmt.Errorf("%w: %s", ErrStopped, reason)
}

// stopContext reports why the run context ended.
func (r *runner) stopContext(ctx context.Context) error {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return r.stop("max_run_duration reached")
	}
	return r.stop("canceled")
}

// save persists the run. A display reloads the run view after a successful
// save, so the trigger is sent once r.mu is released.
func (r *runner) save() error {
	r.mu.Lock()
	if r.seq != nil {
		r.seq.snapshotInFlight()
	}
	err := r.runs.Save(r.run)
	r.mu.Unlock()
	if err == nil {
		r.observe(EventState, nil)
	}
	return err
}

// saveLane copies a group lane's state into the run record and saves it. It
// sends the state trigger after releasing r.mu, like save.
func (r *runner) saveLane(l *lane) error {
	l.snapshotInFlight()
	r.mu.Lock()
	if r.run.Group == nil || l.groupIndex < 0 || l.groupIndex >= len(r.run.Group.Lanes) {
		r.mu.Unlock()
		return errors.New("save lane: run has no group lane to save")
	}
	r.run.Group.Lanes[l.groupIndex] = cloneLaneState(*l.state)
	err := r.runs.Save(r.run)
	r.mu.Unlock()
	if err == nil {
		r.observe(EventState, nil)
	}
	return err
}

// halted reports whether any lane asked the run to stop.
func (r *runner) isHalted() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.halted
}

// report writes a progress line to the plain stream, or to the live observer.
func (r *runner) report(format string, args ...any) {
	line := fmt.Sprintf(format, args...)
	if r.opts.Observer != nil {
		r.observe(EventLog, func(event *Event) {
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

// progress sends the current position to the display.
func (r *runner) progress() {
	r.eventMu.Lock()
	r.display.Progress(r.event())
	r.eventMu.Unlock()
	r.observe(EventProgress, nil)
}

// observe sends one event with the run's common fields filled in.
func (r *runner) observe(kind EventKind, mutate func(*Event)) {
	r.eventMu.Lock()
	defer r.eventMu.Unlock()
	if r.opts.Observer == nil {
		return
	}
	event := Event{
		Kind:      kind,
		At:        r.opts.Now(),
		RunID:     r.run.ID,
		Change:    r.opts.Slug,
		Mode:      r.run.Profile,
		Phase:     r.run.Phase,
		Task:      r.run.Task,
		TaskText:  r.run.TaskText,
		Round:     r.run.Round,
		MaxRounds: r.roles.MaxRounds,
	}
	if mutate != nil {
		mutate(&event)
	}
	r.opts.Observer.Observe(event)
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
	return herdr.Event{
		Change:    r.opts.Slug,
		Run:       r.run.ID,
		Mode:      r.run.Profile,
		Phase:     r.run.Phase,
		PhaseName: r.phaseName(r.run.Phase),
		Task:      r.run.Task,
		TaskText:  r.run.TaskText,
		Round:     r.run.Round,
		MaxRounds: r.roles.MaxRounds,
	}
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
// refuse to overwrite a person's later edits.
func recordChangeCopy(repo *gitx.Repo, root, dir string) (map[string]string, error) {
	copied := map[string]string{}
	resolvedRoot := root
	if resolved, err := filepath.EvalSymlinks(root); err == nil {
		resolvedRoot = resolved
	}
	err := filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		hash, err := repo.HashObject(path)
		if err != nil {
			return fmt.Errorf("hash %s: %w", path, err)
		}
		resolved := path
		if resolvedPath, err := filepath.EvalSymlinks(path); err == nil {
			resolved = resolvedPath
		}
		rel, err := filepath.Rel(resolvedRoot, resolved)
		if err != nil {
			return fmt.Errorf("make %s relative to %s: %w", path, root, err)
		}
		copied[filepath.ToSlash(rel)] = hash
		return nil
	})
	if err != nil {
		return nil, err
	}
	return copied, nil
}
