package orchestrate

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/gitx"
	"github.com/kalverra/good-vibes/internal/harness"
	"github.com/kalverra/good-vibes/internal/herdr"
	"github.com/kalverra/good-vibes/internal/pricing"
)

// ResyncOptions configures a ship-time resync of a finished run. The run is
// reopened, synced with its base branch, verified, and materialized again.
type ResyncOptions struct {
	ProjectDir string
	Config     config.Config
	// Run is the finished run to reopen. Resync loads its saved state by id.
	Run *Run
	// Harness resolves adapters. Nil uses harness.Lookup.
	Harness func(string, harness.Options) (harness.Adapter, error)
	// Now is the clock. Nil uses time.Now.
	Now func() time.Time
	// Stdout and Stderr receive progress and warnings. Nil discards them.
	Stdout io.Writer
	Stderr io.Writer
	// Environ tells the display which Herdr this process sits in.
	Environ []string
	// Display overrides the Herdr reporter.
	Display herdr.Display
	// Prices prices token counts when a harness records no cost of its own.
	Prices *pricing.Catalog
}

// Resync reopens a finished run when its base branch moved after the final
// gate, syncs the run onto the new tip, runs the final verify against it, and
// materializes the branch again. It reports whether it synced the base.
//
// A stopped resync is resumable: the saved gate stage stays resync, and a later
// run continues the integration or the verify. A run that is not done is left
// alone.
func Resync(ctx context.Context, ro ResyncOptions) (*Run, bool, error) {
	if ro.Run == nil {
		return nil, false, errors.New("resync: no run")
	}
	if strings.TrimSpace(ro.ProjectDir) == "" {
		return ro.Run, false, errors.New("resync: no project directory")
	}
	if ro.Now == nil {
		ro.Now = time.Now
	}
	if ro.Harness == nil {
		ro.Harness = harness.Lookup
	}
	if ro.Stdout == nil {
		ro.Stdout = io.Discard
	}
	if ro.Stderr == nil {
		ro.Stderr = io.Discard
	}

	runs := NewStore(ro.ProjectDir)
	runs.Now = ro.Now
	run, err := runs.Load(ro.Run.ID)
	if err != nil {
		return ro.Run, false, err
	}
	if run.Status != Done {
		return run, false, nil
	}

	repo := gitx.New(ro.ProjectDir)
	if !repo.IsRepo() {
		return run, false, fmt.Errorf("not a git repository: %s", ro.ProjectDir)
	}

	opts := Options{
		ProjectDir: ro.ProjectDir,
		Config:     ro.Config,
		Slug:       run.Slug,
		Harness:    ro.Harness,
		Now:        ro.Now,
		Stdout:     ro.Stdout,
		Stderr:     ro.Stderr,
		Environ:    ro.Environ,
		Display:    ro.Display,
		Prices:     ro.Prices,
	}
	r := &runner{
		opts:    opts,
		run:     run,
		runs:    runs,
		repo:    repo,
		display: newDisplay(opts),
		policy:  PolicyFor(run, ro.Config),
	}
	r.runRecorder()
	defer r.closeWarmers()

	moved, err := r.resyncNeeded()
	if err != nil {
		return run, false, err
	}
	if !moved {
		return run, false, nil
	}

	// Save the stage before any work, so a stop is resumable. The gate gets a
	// fresh budget, like any resume.
	if r.run.Gate == nil {
		r.run.Gate = &GateState{Budgets: newBudgets()}
	}
	r.run.Gate.Stage = GateStageResync
	r.run.Gate.Round = 0
	r.run.Gate.resetGateFailures()

	if err := r.setupResync(repo); err != nil {
		// setupResync saves only after it is ready to work, so a failure leaves
		// the stored run done.
		if loaded, loadErr := runs.Load(run.ID); loadErr == nil {
			return loaded, false, err
		}
		return run, false, err
	}
	if err := r.resync(ctx); err != nil {
		if errors.Is(err, ErrStopped) {
			return r.run, true, err
		}
		if stopErr := r.runRecorder().Stop(err.Error()); stopErr != nil {
			return r.run, true, stopErr
		}
		return r.run, true, fmt.Errorf("%w: %w", ErrStopped, err)
	}
	return r.run, true, nil
}

// resyncNeeded reports whether the base branch holds commits the run base does
// not. It reads the sync target, fetching the remote first for a pr recipe, so
// a remote-only move counts.
func (r *runner) resyncNeeded() (bool, error) {
	target, ok, err := r.syncTarget()
	if err != nil || !ok {
		return false, err
	}
	if target == r.run.Base {
		return false, nil
	}
	ancestor, err := r.repo.IsAncestor(target, r.run.Base)
	if err != nil {
		return false, fmt.Errorf("compare the base branch with the run base: %w", err)
	}
	return !ancestor, nil
}

// setupResync reopens the run worktree from its branch and prepares the one
// lane the sync and verify need. It resolves no agents: a clean resync is all
// git and checks. A conflict resolves its lineup just before the worker turn.
func (r *runner) setupResync(repo *gitx.Repo) error {
	cfg := r.opts.Config
	r.callTimeout = parseDuration(cfg.Implement.CallTimeout)
	r.applyHoldConfig(cfg)
	r.applyRetryConfig(cfg)
	r.maxDuration = parseDuration(cfg.Implement.MaxRunDuration)

	// Resolve the reviewer prompts before the worktree is reopened, so a bad
	// override or a tripped guard stops the resync before any side effect.
	if err := r.loadPrompts(repo); err != nil {
		return err
	}
	worktree, err := repo.EnsureWorktree(r.run.Worktree, r.run.Branch, r.run.Base)
	if err != nil {
		return err
	}
	r.repo = repo
	r.worktree = worktree
	r.seq = newRunLane(r, worktree, change.NewStore(filepath.Join(worktree.Dir, cfg.Change.Dir)))
	r.seq.roles = r.resyncRoles()
	if err := r.prepareWorktree(worktree); err != nil {
		return err
	}
	if err := r.useReadableChanges(); err != nil {
		return err
	}

	r.run.Status = Running
	r.run.StopReason = ""
	if err := r.runs.Save(r.run); err != nil {
		return err
	}
	r.report("resync worktree %s on %s from %s",
		worktree.Dir, worktree.Branch, shortCommit(r.run.Base))
	return nil
}

// resyncRoles is the lineup a resync integration uses: the final gate's worker
// when one was saved, else the run's last lineup.
func (r *runner) resyncRoles() Roles {
	var roles Roles
	if r.run.Final != nil && r.run.Final.Worker.Harness != "" {
		roles = r.run.Final.Roles()
	} else if r.run.Roles != nil {
		roles = *r.run.Roles
		roles.Reviewers = append([]Role(nil), r.run.Roles.Reviewers...)
	}
	if roles.MaxRounds < 1 {
		roles.MaxRounds = max(1, r.policy.FinalMaxRounds)
	}
	return roles
}

// useReadableChanges points the lane at the main tree's change folder when the
// worktree no longer has one. Auto-close removes it, but a sync conflict still
// needs the design and its phases to file the integration checkpoint. The main
// tree copy is read-only here: the resync snapshot still omits it.
func (r *runner) useReadableChanges() error {
	if r.seq == nil || r.seq.changes == nil {
		return nil
	}
	if _, err := r.seq.changes.Get(r.opts.Slug); err == nil {
		return nil
	}
	main := change.NewStore(r.opts.Config.ChangesDir(r.opts.ProjectDir))
	if _, err := main.Get(r.opts.Slug); err == nil {
		r.seq.changes = main
		// Notes stay out of the branch: the worktree run folder is ignored by
		// snapshots, and the change folder stays as auto-close left it.
		r.seq.notesRoot = r.seq.runFile("resync-notes")
		if err := fsx.MkdirAll(r.seq.notesRoot); err != nil {
			return fmt.Errorf("create resync note folder: %w", err)
		}
	}
	return nil
}

// resync runs the ship-time sync, verify, and materialize. A stop leaves the
// gate stage at resync, so a resume continues it.
func (r *runner) resync(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return r.runRecorder().Stop(stopReason(ctx))
	}
	if err := r.useReadableChanges(); err != nil {
		return err
	}
	if err := r.syncBase(ctx); err != nil {
		return err
	}
	if err := r.resyncVerify(ctx); err != nil {
		return err
	}
	return r.finishResync()
}

// ensureSyncLineup builds the worker an integration round needs. A final gate
// sync already runs under the final lineup; a fresh resync has resolved no
// agents yet, so it resolves them here, just before the worker turn.
func (r *runner) ensureSyncLineup() error {
	l := r.lane()
	if l == nil {
		return nil
	}
	// The final gate already switches to its lineup before sync. A resumed
	// resync starts under the run's last lineup, so switch it to the final
	// worker before the integration turn.
	if l.worker != nil && (r.run.Gate == nil || r.run.Gate.Stage != GateStageResync) {
		return nil
	}
	roles := r.resyncRoles()
	if roles.Worker.Harness == "" {
		return errors.New("base sync: the run has no saved worker to resolve the conflict")
	}
	roles.MaxRounds = max(1, l.maxRounds())
	return l.useFinalRoles(roles)
}

// resyncVerify runs the final verify once against the synced tree. It passes a
// fresh set naming every opted-in check, so a check that forgot its own cache
// runs its fresh command against the new base. It skips the final review
// because the reviewers already approved the work, and the resync only moves it
// onto a new base. A failure stops the run with the synced branch in place, so a
// person can fix the tree and resume.
func (r *runner) resyncVerify(ctx context.Context) error {
	commands := r.policy.FinalVerify
	if commands.Empty() {
		return nil
	}
	commands = r.withFix(commands, true)
	if r.run.Gate == nil {
		r.run.Gate = &GateState{Budgets: newBudgets()}
	}
	l := r.lane()
	attempt := max(1, r.run.Gate.Attempt)
	r.report("resync verify, attempt %d", attempt)
	l.progress()
	l.observe(EventVerifyStarted, nil)
	verification := l.verifyCommands(
		ctx,
		commands,
		fmt.Sprintf("verify-resync-a%d.log", attempt),
		l.changedSince(r.run.Base),
		&r.run.Gate.Checks,
		r.finalVerifyEnv(commands.Env),
		nil,
		freshRunAll(commands.Checks),
	)
	l.observe(EventVerifyDone, func(event *Event) {
		event.Verify = l.cur().Verify
	})
	if verification.Passed() {
		return r.foldResyncVerify(l)
	}
	return r.runRecorder().Stop(
		"resync verify failed: " + strings.Join(verification.FailedNames(), ", "),
	)
}

// foldResyncVerify folds any edits written by verify fixers into the last
// checkpoint so finishResync's Materialize sees a clean worktree.
func (r *runner) foldResyncVerify(l *lane) error {
	checkpoints := l.cur().Checkpoints
	if len(checkpoints) == 0 {
		return nil
	}
	tree, err := l.worktree.Tree()
	if err != nil {
		return fmt.Errorf("read worktree after resync verify: %w", err)
	}
	if tree == checkpoints[len(checkpoints)-1].Tree {
		return nil
	}
	if _, err := l.checkpoint(checkpointWrite{Kind: kindResyncVerify}); err != nil {
		return err
	}
	return r.save()
}

// finishResync replays the synced checkpoints, removes the worktree, and marks
// the run done again. The gate returns to approved so closing checks still read
// a finished run.
func (r *runner) finishResync() error {
	done, total := r.taskCounts()
	if r.run.Close.Closed() {
		done, total = r.run.Close.TasksDone, r.run.Close.TasksTotal
	}
	if _, err := r.runs.Materialize(
		r.repo,
		r.run,
		MaterializeOptions{RemoveWorktree: true},
	); err != nil {
		return fmt.Errorf("materialize the resynced run: %w", err)
	}
	r.run.Status = Done
	r.run.StopReason = ""
	r.run.Step = ""
	if r.run.Gate != nil {
		r.run.Gate.Stage = GateStageApproved
	}
	if err := r.runs.Save(r.run); err != nil {
		return err
	}
	r.report("run %s resynced and done: %d/%d tasks, branch %s",
		r.run.ID, done, total, r.run.Branch)
	r.observe(EventDone, func(event *Event) {
		event.Detail = "resynced"
	})
	r.eventMu.Lock()
	r.display.Done(r.event())
	r.eventMu.Unlock()
	return nil
}
