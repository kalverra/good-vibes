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
	// SelectRoles asks for a new lineup at a phase boundary. Nil keeps the
	// current roles.
	SelectRoles RolePicker
	// Observer receives live events. Nil discards them.
	Observer Observer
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
	// Nil reads os.Environ.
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

	run, roles, err := claimRun(runs, opts)
	if err != nil {
		return nil, err
	}
	if opts.Resume {
		applyRunSettings(&opts.Config, run.Settings)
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
	if err := runs.Save(run); err != nil {
		return nil, Roles{}, err
	}
	return run, roles, nil
}

// runner holds one run's live state.
type runner struct {
	opts  Options
	roles Roles
	run   *Run
	runs  *Store

	changes   *change.Store
	worktree  *gitx.Worktree
	worker    harness.Adapter
	reviewers []harness.Adapter
	turns     *herdrrunner.Runner

	callTimeout time.Duration
	maxDuration time.Duration
	lastVerify  VerifyResult
	display     herdr.Display
	prompts     promptSet

	// plan is the TODO as the runner last saw it, attached to every event.
	plan []PlanPhase

	// taskMu guards the active task's and handoff turn's usage, which reviewer
	// turns update in parallel.
	taskMu       sync.Mutex
	taskStarted  time.Time
	taskUsage    taskUsageTotals
	handingOff   bool
	handoffUsage taskUsageTotals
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
		return herdr.NewCore(herdr.CoreOptions{Terminal: target.Terminal, Stderr: opts.Stderr})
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
	r.worktree = worktree
	r.changes = change.NewStore(filepath.Join(worktree.Dir, cfg.Change.Dir))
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
	}

	ch, proposal, _, todo, err := implement.Validate(r.changes, cfg, r.opts.Slug)
	if err != nil {
		return err
	}
	_ = ch
	r.setPlan(todo)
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
	} else if r.run.TaskText == "" {
		task, ok := locate(todo, r.run.Phase, r.run.Task)
		if ok {
			r.run.TaskText = change.NormalizeTaskText(task.Text)
		}
	}
	if resume {
		// A resume gets a fresh round budget; the previous stop reason is kept
		// until the run starts so `status` can show why it stopped.
		r.run.Round = 1
	}

	if err := r.applyRunRoles(resume); err != nil {
		return err
	}
	if err := r.resolveAdapters(cfg); err != nil {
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

// resolveAdapters looks up the worker and reviewer adapters.
func (r *runner) resolveAdapters(cfg config.Config) error {
	if cfg.Implement.Runner == config.RunnerHerdr && r.turns == nil {
		turns, err := herdrrunner.New(herdrrunner.Options{
			Worktree: r.worktree.Dir,
			RunID:    r.run.ID,
			Split:    cfg.Implement.HerdrSplit,
			Environ:  r.opts.Environ,
			Stderr:   r.opts.Stderr,
		})
		if err != nil {
			return err
		}
		r.turns = turns
		r.report("%s", runnerReport(r.opts.Environ, cfg.Implement.HerdrSplit))
	}

	worker, err := r.opts.Harness(r.roles.Worker.Harness, harnessOptions(cfg, r.roles.Worker.Harness))
	if err != nil {
		return err
	}
	worker, err = r.wrapAdapter(worker, "worker", roleSignature(cfg, r.roles.Worker))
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
		adapter, err = r.wrapAdapter(adapter, fmt.Sprintf("reviewer-%d", i+1), roleSignature(cfg, role))
		if err != nil {
			return err
		}
		r.reportRole("reviewer", role)
		reviewers = append(reviewers, adapter)
	}
	r.reviewers = reviewers
	if cfg.Implement.Permissions == "yolo" {
		r.report("warning: permissions = yolo; the worker skips harness permission checks")
	}
	return nil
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
		todo, _, err := r.loadTodo()
		if err != nil {
			return err
		}
		r.setPlan(todo)
		phase, ok := phaseByNumber(todo, r.run.Phase)
		if !ok {
			return r.finish()
		}

		// Skip tasks the binary already ticked, which happens after a crash
		// between ticking and advancing.
		for r.run.Task <= len(phase.Tasks) && phase.Tasks[r.run.Task-1].Done {
			r.run.Task++
			r.run.Round = 1
			r.run.TaskText = ""
		}
		if r.run.Task > len(phase.Tasks) {
			if err := r.endPhase(ctx, phase); err != nil {
				return err
			}
			next, ok := nextPhase(todo, phase.Number)
			if !ok {
				if err := r.save(); err != nil {
					return err
				}
				return r.finish()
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
		if err := r.task(ctx, todo, phase, task); err != nil {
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

// lastCheckpointBase is the commit a task review diff starts from, or the run
// base before the first checkpoint.
func (r *runner) lastCheckpointBase() string {
	base := r.run.Base
	if len(r.run.Checkpoints) > 0 {
		base = r.run.Checkpoints[len(r.run.Checkpoints)-1].Commit
	}
	return base
}

// phaseStartBase is the commit a phase review diff starts from: the last
// checkpoint before the phase, or the run base for the first phase.
func (r *runner) phaseStartBase(phase int) string {
	base := r.run.Base
	for _, checkpoint := range r.run.Checkpoints {
		if checkpoint.Phase >= phase {
			break
		}
		base = checkpoint.Commit
	}
	return base
}

// reviewsPerTask reports whether every task gets its own reviewer turn.
func (r *runner) reviewsPerTask() bool {
	return r.opts.Config.Implement.ReviewCadence != reviewScopePhase
}

// reviewsPhase reports whether reviewers check the whole phase once.
func (r *runner) reviewsPhase() bool {
	return r.opts.Config.Implement.ReviewCadence == reviewScopePhase
}

// task runs one task through worker, verify, review, and approval.
func (r *runner) task(
	ctx context.Context,
	todo *change.Todo,
	phase change.Phase,
	task change.Task,
) error {
	if r.run.TaskText == "" {
		r.run.TaskText = change.NormalizeTaskText(task.Text)
	}
	if change.NormalizeTaskText(task.Text) != r.run.TaskText {
		return r.stop(fmt.Sprintf(
			"task text changed: started with %q, design now says %q",
			r.run.TaskText,
			change.NormalizeTaskText(task.Text),
		))
	}
	global := globalTask(todo, phase, r.run.Task)
	r.beginTask()
	r.observeTask(EventTaskStarted, phase, task)

	// A "Docs: none (...)" task asks for no edits, so approve it without a
	// worker, verify, or review turn. The approval still ticks the box and
	// writes the checkpoint.
	if task.IsDocsNone() {
		r.report("task %d: %s (skipped: no docs needed)", global, task.Text)
		if err := r.approve(task, phase, global, nil); err != nil {
			return err
		}
		return nil
	}

	for {
		if err := ctx.Err(); err != nil {
			return r.stopContext(ctx)
		}
		if r.run.Round > r.roles.MaxRounds {
			return r.stop(fmt.Sprintf(
				"max rounds (%d) reached for task %d: %s",
				r.roles.MaxRounds,
				global,
				task.Text,
			))
		}
		r.report("task %d, round %d: %s", global, r.run.Round, task.Text)
		r.progress()
		current, _, err := r.readDesign()
		if err != nil {
			return err
		}
		if err := r.workerTurn(ctx, r.readProposal(), current.Body, phase, task, global); err != nil {
			return err
		}
		_, afterTurn, err := r.readDesign()
		if err != nil {
			return err
		}
		if err := r.checkTaskText(afterTurn, phase); err != nil {
			return err
		}

		r.observe(EventVerifyStarted, nil)
		verification := r.runVerify(ctx, global, reviewScopeTask)
		r.lastVerify = verification
		r.observe(EventVerifyDone, func(event *Event) {
			event.Verify = r.run.Verify
		})
		if !verification.Passed {
			r.report("verify failed: %s", verification.Failed)
			r.failAttempt(task.Text, verification, nil)
			if err := r.nextRound(); err != nil {
				return err
			}
			continue
		}

		var verdicts []Verdict
		if r.reviewsPerTask() {
			verdicts, err = r.review(ctx, task, global, verification, r.lastCheckpointBase(), reviewScopeTask)
			if err != nil {
				return err
			}
		}
		if len(blockers(verdicts)) > 0 {
			r.report("%d blocker(s); sending the task back", len(blockers(verdicts)))
			r.failAttempt(task.Text, verification, verdicts)
			if err := r.nextRound(); err != nil {
				return err
			}
			continue
		}

		if err := r.approve(task, phase, global, verdicts); err != nil {
			return err
		}
		return nil
	}
}

// checkTaskText stops when the worker reworded the current task.
func (r *runner) checkTaskText(todo *change.Todo, phase change.Phase) error {
	current, ok := locate(todo, phase.Number, r.run.Task)
	if !ok {
		return r.stop(fmt.Sprintf("task %d disappeared from the design", r.run.Task))
	}
	if change.NormalizeTaskText(current.Text) != r.run.TaskText {
		return r.stop(fmt.Sprintf(
			"task text changed during the round: expected %q, design now says %q",
			r.run.TaskText,
			change.NormalizeTaskText(current.Text),
		))
	}
	return nil
}

// nextRound increments the attempt count and saves.
func (r *runner) nextRound() error {
	r.run.Round++
	return r.save()
}

// failAttempt writes the feedback the next worker turn reads.
func (r *runner) failAttempt(task string, verification VerifyResult, verdicts []Verdict) {
	feedback := mergeFeedback(task, verification, verdicts)
	path := filepath.Join(r.runs.Dir(r.run.ID), "feedback.md")
	if err := fsx.WriteFile(path, []byte(feedback)); err != nil {
		r.report("warning: write feedback: %v", err)
	}
	r.observe(EventFeedback, func(event *Event) {
		event.Detail = task
		event.Verify = r.run.Verify
		event.Blockers = len(blockers(verdicts))
		for _, verdict := range verdicts {
			event.Nits += len(verdict.Nits)
		}
	})
}

// approve ticks the task, saves a checkpoint, and records nits.
func (r *runner) approve(
	task change.Task,
	phase change.Phase,
	global int,
	verdicts []Verdict,
) error {
	design, _, err := r.readDesign()
	if err != nil {
		return err
	}
	body, found, err := change.SetTaskDone(design.Body, phase.Number, task.Text, true)
	if err != nil {
		return err
	}
	if !found {
		return r.stop(fmt.Sprintf("approved task %d is no longer in the design", global))
	}
	if err := fsx.WriteFile(design.Path, []byte(body)); err != nil {
		return err
	}

	ref := fmt.Sprintf("refs/good-vibes/%s/task-%d", r.opts.Slug, global)
	snapshot, err := r.worktree.Snapshot(ref, task.Text)
	if err != nil {
		return fmt.Errorf("checkpoint task %d: %w", global, err)
	}
	totals := r.taskTotals()
	r.run.Checkpoints = append(r.run.Checkpoints, Checkpoint{
		Name:            fmt.Sprintf("task-%d", global),
		Ref:             snapshot.Ref,
		Commit:          snapshot.Commit,
		Tree:            snapshot.Tree,
		Phase:           phase.Number,
		PhaseName:       phase.Name,
		Task:            global,
		Message:         task.Text,
		DurationMS:      totals.duration.Milliseconds(),
		CostUSD:         totals.costUSD,
		HasCost:         totals.hasCost,
		InputTokens:     totals.inputTokens,
		OutputTokens:    totals.outputTokens,
		CacheReadTokens: totals.cacheReadTokens,
		At:              r.opts.Now().UTC().Format(time.RFC3339),
	})
	for _, verdict := range verdicts {
		for _, nit := range verdict.Nits {
			r.run.Nits = append(r.run.Nits, fmt.Sprintf("phase %d, task %d: %s", phase.Number, global, nit))
		}
	}
	r.refreshPlan(body)
	r.clearTaskReviewerSessions()

	if err := r.materialize(); err != nil {
		return err
	}
	_ = os.Remove(filepath.Join(r.runs.Dir(r.run.ID), "feedback.md"))
	if err := r.save(); err != nil {
		return err
	}
	r.clearTask()
	r.report("approved task %d: %s (%s)", global, task.Text, snapshot.Ref)
	r.observe(EventApproved, func(event *Event) {
		event.Detail = snapshot.Ref
		event.Blockers = 0
		for _, verdict := range verdicts {
			event.Nits += len(verdict.Nits)
		}
	})
	return nil
}

// materialize writes real commits when implement.commit asks for them.
func (r *runner) materialize() error {
	mode := r.opts.Config.Implement.Commit
	if mode != config.CommitUnsigned && mode != config.CommitSign {
		return nil
	}
	plans, err := CommitPlans(r.run, PerTask)
	if err != nil {
		return err
	}
	sign := mode == config.CommitSign
	head, err := gitx.New(r.worktree.Dir).Replay(r.run.Branch, r.run.Base, plans, sign)
	if err != nil {
		return fmt.Errorf("write commit: %w", err)
	}
	r.run.BranchHead = head
	r.run.CommitPer = PerTask
	return nil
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

// reviewPhase reviews the whole phase under phase cadence and runs fix rounds
// until reviewers approve or the round limit stops the run.
func (r *runner) reviewPhase(ctx context.Context, phase change.Phase) error {
	if !r.reviewsPhase() || len(r.reviewers) == 0 {
		return nil
	}
	for {
		if err := ctx.Err(); err != nil {
			return r.stopContext(ctx)
		}
		if r.run.Round > r.roles.MaxRounds {
			return r.stop(fmt.Sprintf(
				"max rounds (%d) reached for phase %d: %s",
				r.roles.MaxRounds,
				phase.Number,
				phase.Name,
			))
		}
		// A saved PhaseReview means the last phase review blocked and its fix
		// turn is the next step. A fresh phase review sets it only on blockers.
		if r.run.PhaseReview {
			r.report("phase %d fix, round %d: %s", phase.Number, r.run.Round, phase.Name)
			r.progress()
			ready, err := r.phaseFixTurn(ctx, phase)
			if err != nil {
				return err
			}
			if !ready {
				continue
			}
			r.run.PhaseReview = false
			if err := r.save(); err != nil {
				return err
			}
			continue
		}

		r.report("phase %d review, round %d: %s", phase.Number, r.run.Round, phase.Name)
		r.progress()
		verdicts, err := r.review(
			ctx,
			phaseReviewTask(phase),
			0,
			r.lastVerify,
			r.phaseStartBase(phase.Number),
			reviewScopePhase,
		)
		if err != nil {
			return err
		}
		if len(blockers(verdicts)) == 0 {
			r.recordPhaseNits(phase, verdicts)
			r.report("phase %d review approved", phase.Number)
			return nil
		}
		r.report("%d phase blocker(s); starting a fix round", len(blockers(verdicts)))
		r.failAttempt(phaseReviewLabel(phase), r.lastVerify, verdicts)
		r.run.PhaseReview = true
		if err := r.nextRound(); err != nil {
			return err
		}
	}
}

// phaseFixTurn runs one phase review fix turn and reports whether it is ready
// for another phase review. A verify failure stays in the fix loop.
func (r *runner) phaseFixTurn(ctx context.Context, phase change.Phase) (bool, error) {
	design, _, err := r.readDesign()
	if err != nil {
		return false, err
	}
	// A resumed worker conversation already holds these documents.
	proposal, designText, handoff := r.readProposal(), design.Body, r.latestHandoff()
	if r.run.Sessions["worker"] != "" {
		proposal, designText, handoff = "", "", ""
	}
	prompt := renderPhaseFix(phaseFixPrompt{
		Slug:       r.opts.Slug,
		Phase:      phase,
		Proposal:   proposal,
		Design:     designText,
		Handoff:    handoff,
		Feedback:   r.feedback(),
		Verify:     r.opts.Config.Implement.Verify,
		DesignPath: filepath.Join(r.changes.Dir(r.opts.Slug), change.DesignFile),
	})

	r.beginTask()
	defer r.clearTask()
	r.observe(EventWorkerStarted, func(event *Event) {
		event.Agent = 0
		event.AgentRole = r.roles.Worker
		event.State = AgentWorking
		event.Detail = fmt.Sprintf("phase %d review fix, round %d", phase.Number, r.run.Round)
	})
	if err := r.runWorker(
		ctx,
		prompt,
		fmt.Sprintf("worker-p%d-review-r%d.log", phase.Number, r.run.Round),
	); err != nil {
		return false, err
	}
	r.observe(EventWorkerDone, func(event *Event) {
		event.Agent = 0
		event.AgentRole = r.roles.Worker
		event.State = AgentPassed
	})
	if err := r.revertAgentTicks(design.Body, design.Path); err != nil {
		return false, err
	}
	if err := r.restoreBranch(); err != nil {
		return false, err
	}

	r.observe(EventVerifyStarted, nil)
	verification := r.runVerify(ctx, 0, reviewScopePhase)
	r.lastVerify = verification
	r.observe(EventVerifyDone, func(event *Event) {
		event.Verify = r.run.Verify
	})
	if !verification.Passed {
		r.report("verify failed: %s", verification.Failed)
		r.failAttempt(phaseReviewLabel(phase), verification, nil)
		if err := r.nextRound(); err != nil {
			return false, err
		}
		return false, nil
	}

	if err := r.checkpointPhaseFix(phase); err != nil {
		return false, err
	}
	_ = os.Remove(filepath.Join(r.runs.Dir(r.run.ID), "feedback.md"))
	after, _, err := r.readDesign()
	if err != nil {
		return false, err
	}
	r.refreshPlan(after.Body)
	return true, nil
}

// checkpointPhaseFix records a phase review fix as its own checkpoint on top of
// the phase's last task.
func (r *runner) checkpointPhaseFix(phase change.Phase) error {
	name := fmt.Sprintf("phase-%d-review-%d", phase.Number, r.run.Round)
	ref := fmt.Sprintf("refs/good-vibes/%s/%s", r.opts.Slug, name)
	message := fmt.Sprintf("Fix phase %d review findings: %s", phase.Number, phase.Name)
	snapshot, err := r.worktree.Snapshot(ref, message)
	if err != nil {
		return fmt.Errorf("checkpoint %s: %w", name, err)
	}
	totals := r.taskTotals()
	r.run.Checkpoints = append(r.run.Checkpoints, Checkpoint{
		Name:            name,
		Ref:             snapshot.Ref,
		Commit:          snapshot.Commit,
		Tree:            snapshot.Tree,
		Phase:           phase.Number,
		PhaseName:       phase.Name,
		Message:         message,
		DurationMS:      totals.duration.Milliseconds(),
		CostUSD:         totals.costUSD,
		HasCost:         totals.hasCost,
		InputTokens:     totals.inputTokens,
		OutputTokens:    totals.outputTokens,
		CacheReadTokens: totals.cacheReadTokens,
		At:              r.opts.Now().UTC().Format(time.RFC3339),
	})
	return r.materialize()
}

// recordPhaseNits keeps the final phase review's non-blocking notes.
func (r *runner) recordPhaseNits(phase change.Phase, verdicts []Verdict) {
	for _, verdict := range verdicts {
		for _, nit := range verdict.Nits {
			r.run.Nits = append(r.run.Nits, fmt.Sprintf("phase %d review: %s", phase.Number, nit))
		}
	}
}

// shouldReviewHandoff reports whether a phase boundary spends reviewer turns.
// Task-scoped reviewers already checked every task, so a handoff review there
// mostly rubber-stamps the worker's notes.
func (r *runner) shouldReviewHandoff() bool {
	if len(r.reviewers) == 0 {
		return false
	}
	return r.opts.Config.Implement.ReviewerSession != "task"
}

// endPhase asks the worker for the handoff and has reviewers check it.
func (r *runner) endPhase(ctx context.Context, phase change.Phase) error {
	r.report("phase %d done: %s", phase.Number, phase.Name)
	if err := r.reviewPhase(ctx, phase); err != nil {
		return err
	}
	design, _, err := r.readDesign()
	if err != nil {
		return err
	}
	r.observePhase(EventHandoffStart, phase)
	handoffPath := filepath.Join(r.changes.Dir(r.opts.Slug), change.HandoffsDir,
		fmt.Sprintf("phase-%d.md", phase.Number))
	// A resumed worker conversation already holds these documents.
	proposalText, designText, handoffText := r.readProposal(), design.Body, r.latestHandoff()
	if r.run.Sessions["worker"] != "" {
		proposalText, designText, handoffText = "", "", ""
	}
	prompt := renderHandoff(handoffPrompt{
		Slug:        r.opts.Slug,
		Phase:       phase,
		Proposal:    proposalText,
		Design:      designText,
		Handoff:     handoffText,
		HandoffPath: handoffPath,
		DesignPath:  design.Path,
	})
	// The handoff turn runs outside task tracking, so it collects its own usage
	// and lands on the phase's final checkpoint below.
	r.beginHandoff()
	workerErr := r.runWorker(ctx, prompt, fmt.Sprintf("handoff-p%d.log", phase.Number))
	handoffUsage := r.handoffTotals()
	r.clearHandoff()
	if workerErr != nil {
		return workerErr
	}
	if err := r.revertAgentTicks(design.Body, design.Path); err != nil {
		return err
	}
	if err := r.restoreBranch(); err != nil {
		return err
	}

	handoff, err := os.ReadFile(handoffPath) //nolint:gosec // run folder path
	if err != nil {
		handoff = []byte(fmt.Sprintf(
			"# Phase %d: %s\n\n## Done\n\nThe worker did not write a handoff.\n",
			phase.Number,
			phase.Name,
		))
		if err := fsx.WriteFile(handoffPath, handoff); err != nil {
			return err
		}
	}
	handoff = append(handoff, []byte(r.runLog(phase))...)
	if err := fsx.WriteFile(handoffPath, handoff); err != nil {
		return err
	}

	if r.shouldReviewHandoff() {
		verdicts, err := r.reviewHandoff(ctx, phase, string(handoff))
		if err != nil {
			return err
		}
		if len(verdicts) > 0 {
			handoff = append(handoff, []byte(renderReviewerCheck(verdicts))...)
			if err := fsx.WriteFile(handoffPath, handoff); err != nil {
				return err
			}
		}
		for _, verdict := range verdicts {
			for _, nit := range verdict.Nits {
				r.run.Nits = append(r.run.Nits, fmt.Sprintf("phase %d handoff: %s", phase.Number, nit))
			}
		}
	}
	if err := r.checkpointHandoff(phase, handoffUsage); err != nil {
		return err
	}
	if err := r.save(); err != nil {
		return err
	}
	r.observePhase(EventHandoffDone, phase)
	return nil
}

// checkpointHandoff folds the handoff and its usage into the phase's last
// checkpoint, so a replay carries them onto the branch. Without it the final
// phase's handoff stays only in the worktree.
func (r *runner) checkpointHandoff(phase change.Phase, handoff taskUsageTotals) error {
	if len(r.run.Checkpoints) == 0 {
		return nil
	}
	last := &r.run.Checkpoints[len(r.run.Checkpoints)-1]
	if last.Phase != phase.Number {
		return nil
	}
	// The checkpoint covers every task in the phase plus the handoff turn, so
	// its cost and token counts stay a real slice of run spend.
	last.CostUSD += handoff.costUSD
	last.HasCost = last.HasCost || handoff.hasCost
	last.InputTokens += handoff.inputTokens
	last.OutputTokens += handoff.outputTokens
	last.CacheReadTokens += handoff.cacheReadTokens
	snapshot, err := r.worktree.Snapshot(last.Ref, last.Message)
	if err != nil {
		return fmt.Errorf("checkpoint phase %d handoff: %w", phase.Number, err)
	}
	last.Commit = snapshot.Commit
	last.Tree = snapshot.Tree
	return r.materialize()
}

// runLog is the binary's record appended to every phase handoff.
func (r *runner) runLog(phase change.Phase) string {
	var checkpoints []string
	for _, checkpoint := range r.run.Checkpoints {
		if checkpoint.Phase == phase.Number {
			checkpoints = append(checkpoints, checkpoint.Name)
		}
	}
	verifyLine := "passed"
	if !r.lastVerify.Passed {
		verifyLine = "failed: " + r.lastVerify.Failed
	}
	var b strings.Builder
	b.WriteString("\n## Run log\n\n")
	fmt.Fprintf(&b, "- Mode: %s\n", r.run.Profile)
	fmt.Fprintf(&b, "- Checkpoints: %s\n", strings.Join(checkpoints, ", "))
	fmt.Fprintf(&b, "- Verify: %s\n", verifyLine)
	fmt.Fprintf(&b, "- Rounds used: %d of %d\n", r.run.Round, r.roles.MaxRounds)
	if len(r.run.Nits) > 0 {
		b.WriteString("- Nits:\n")
		for _, nit := range r.run.Nits {
			fmt.Fprintf(&b, "  - %s\n", nit)
		}
	}
	return b.String()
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

// finish closes the run.
func (r *runner) finish() error {
	r.run.Status = Done
	r.run.StopReason = ""
	if err := r.save(); err != nil {
		return err
	}
	done, total := 0, 0
	if design, todo, err := r.readDesign(); err == nil {
		_ = design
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
	r.display.Done(r.event())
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
	r.run.Phase = phase.Number
	r.run.Task = 1
	r.run.Round = 1
	r.run.TaskText = ""
	r.run.Pending = ""
	r.run.PhaseReview = false
	for key := range r.run.Sessions {
		if strings.HasPrefix(key, "worker") || strings.HasPrefix(key, "reviewer") {
			delete(r.run.Sessions, key)
		}
	}
	r.observePhase(EventPhaseStarted, phase)
	return nil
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

// resumePending reports whether a role's last turn was still in flight when
// the run stopped.
func (r *runner) resumePending(role string) bool {
	return r.opts.Resume && r.run.Pending == role
}

// clearPending drops a pending turn marker and saves it, so a later crash
// cannot settle the same turn twice.
func (r *runner) clearPending(role string) error {
	if r.run.Pending != role {
		return nil
	}
	r.run.Pending = ""
	return r.save()
}

// stopBlocked records whether the role's prompt was in flight, then stops.
func (r *runner) stopBlocked(role, agent string, prompted bool) error {
	if prompted {
		r.run.Pending = role
	} else if r.run.Pending == role {
		r.run.Pending = ""
	}
	target := role
	if agent != "" {
		target = fmt.Sprintf("%s in Herdr agent %s", role, agent)
	}
	return r.stop(fmt.Sprintf(
		"%s is blocked; answer it in its pane, then run `good-vibes implement %s --run %s`",
		target,
		r.opts.Slug,
		r.run.ID,
	))
}

// stop marks the run stopped and returns a resumable error.
func (r *runner) stop(reason string) error {
	r.run.Status = Stopped
	r.run.StopReason = reason
	if err := r.runs.Save(r.run); err != nil {
		return fmt.Errorf("%s (and save failed: %w)", reason, err)
	}
	r.report("run %s stopped: %s", r.run.ID, reason)
	r.observe(EventStopped, func(event *Event) {
		event.Detail = reason
	})
	r.display.Stopped(r.event(), reason)
	return fmt.Errorf("%w: %s", ErrStopped, reason)
}

// stopContext reports why the run context ended.
func (r *runner) stopContext(ctx context.Context) error {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return r.stop("max_run_duration reached")
	}
	return r.stop("canceled")
}

// save persists the run.
func (r *runner) save() error {
	return r.runs.Save(r.run)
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
	_, _ = fmt.Fprintln(r.opts.Stdout, line)
}

// progress sends the current position to the display.
func (r *runner) progress() {
	r.display.Progress(r.event())
	r.observe(EventProgress, nil)
}

// observe sends one event with the run's common fields filled in.
func (r *runner) observe(kind EventKind, mutate func(*Event)) {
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
		Plan:      r.plan,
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

// observeTask sends an event that names the task about to run.
func (r *runner) observeTask(kind EventKind, phase change.Phase, task change.Task) {
	r.observe(kind, func(event *Event) {
		event.Phase = phase.Number
		event.PhaseName = phase.Name
		event.TaskText = change.NormalizeTaskText(task.Text)
		event.Roles = r.currentRoles()
	})
}

// event is the display view of the run.
func (r *runner) event() herdr.Event {
	return herdr.Event{
		Change: r.opts.Slug,
		Run:    r.run.ID,
		Mode:   r.run.Profile,
		Phase:  r.run.Phase,
		Task:   r.run.Task,
		Round:  r.run.Round,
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

// readProposal loads the worktree proposal body, or "".
func (r *runner) readProposal() string {
	ch, err := r.changes.Get(r.opts.Slug)
	if err != nil {
		return ""
	}
	prop, err := ch.LoadProposal()
	if err != nil || prop == nil {
		return ""
	}
	return prop.Body
}

// readDesign loads the worktree design and its TODO.
func (r *runner) readDesign() (*change.Design, *change.Todo, error) {
	ch, err := r.changes.Get(r.opts.Slug)
	if err != nil {
		return nil, nil, err
	}
	design, err := ch.LoadDesign()
	if err != nil {
		return nil, nil, err
	}
	todo, err := design.Todo()
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", design.Path, err)
	}
	return design, todo, nil
}

// loadTodo loads the design and TODO.
func (r *runner) loadTodo() (*change.Todo, *change.Design, error) {
	design, todo, err := r.readDesign()
	return todo, design, err
}

// latestHandoff returns the newest handoff body, or "".
func (r *runner) latestHandoff() string {
	ch, err := r.changes.Get(r.opts.Slug)
	if err != nil {
		return ""
	}
	handoff, err := ch.LatestHandoff()
	if err != nil || handoff == nil {
		return ""
	}
	return handoff.Body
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
