package ship

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/gitx"
	"github.com/kalverra/good-vibes/internal/orchestrate"
)

// Options configures one landing or ship recipe. The repo is required; a nil
// screen means nobody can be asked, and a nil forge means no PR actions.
type Options struct {
	Dir    string
	Config config.Config
	Repo   Repo
	Screen Screen
	Forge  Forge
	// Resync syncs a done run with its base branch. Nil skips the resync.
	Resync Resync
	Now    func() time.Time
	// Out and Err receive progress lines and warnings.
	Out io.Writer
	Err io.Writer
}

// Outcome reports what a landing or recipe did. cli renders it.
type Outcome struct {
	// State is what Ship saved on the run; Land leaves it nil.
	State *orchestrate.ShipState
	// Landed is true when the branch reached the main checkout.
	Landed bool
	// Merged is true when the landing was a merge.
	Merged bool
	// PROpened is true when the screen opened or updated a pull request.
	PROpened bool
	// PRHint asks the caller to print the "pr --current" follow-up.
	PRHint bool
	// Kept is true when the branch stayed where it was.
	Kept bool
	// Next lists recipe steps still to run. Empty with Kept means "land later".
	Next []string
}

// Land lands a run by hand, through the screen when o.Screen is set. A landing
// mode of "" opens the screen without trying a mode first. Without a screen, a
// blocking tree or a merge conflict comes back as an error that never moves or
// stashes a person's edits.
func Land(
	ctx context.Context,
	run *orchestrate.Run,
	mode string,
	signed bool,
	o Options,
) (Outcome, error) {
	if run == nil {
		return Outcome{}, errors.New("land: no run")
	}
	if strings.TrimSpace(run.Branch) == "" {
		return Outcome{}, fmt.Errorf("run %s has no branch to land", run.ID)
	}
	switch mode {
	case "", config.LandMerge, config.LandCheckout:
	default:
		return Outcome{}, fmt.Errorf("unknown landing mode %q", mode)
	}
	if o.Repo == nil {
		return Outcome{}, errors.New("land: no repo")
	}
	s := newSession(run, mode, signed, o)
	s.manual = true
	return s.open(ctx)
}

// Ship finishes a done run with the recipe its policy asks for. It syncs the
// base, replays the branch, runs the recipe, and saves what it did as run.Ship.
// It never ships a stopped run.
func Ship(ctx context.Context, run *orchestrate.Run, o Options) (Outcome, error) {
	if run == nil || run.Status != orchestrate.Done {
		return Outcome{}, nil
	}
	if o.Repo == nil {
		return Outcome{}, errors.New("ship: no repo")
	}
	// The base may have moved after the final gate. Sync once before the
	// recipe, and retry once if it moved again while the sync ran. A second
	// move falls back to the landing screen so a person decides.
	stillMoving, err := resyncForShip(ctx, run, o)
	if err != nil {
		return Outcome{}, err
	}
	signed := o.Config.Implement.Commit == config.CommitSign
	s := newSession(run, "", signed, o)
	var outcome Outcome
	if stillMoving {
		outcome, err = s.open(ctx)
	} else if replayErr := Replay(run, o); replayErr != nil {
		return Outcome{}, replayErr
	} else {
		outcome, err = s.shipRecipe(ctx)
	}
	state := s.result.shipState(orchestrate.PolicyFor(run, o.Config).Ship, s.commits(), s.now())
	run.Ship = state
	if saveErr := orchestrate.NewStore(o.Dir).Save(run); saveErr != nil {
		writef(o.Err, "warning: save ship outcome: %v\n", saveErr)
	}
	if refreshErr := orchestrate.RefreshRunSummary(o.Dir, run); refreshErr != nil {
		writef(o.Err, "warning: update run summary: %v\n", refreshErr)
	}
	outcome.State = state
	return outcome, err
}

// Replay writes a done checkpoint run's branch before it lands or publishes. A
// run that already wrote real commits, or whose worktree is gone, has nothing
// to replay.
func Replay(run *orchestrate.Run, o Options) error {
	if run == nil || run.Status != orchestrate.Done {
		return nil
	}
	commitMode := o.Config.Implement.Commit
	if commitMode == config.CommitUnsigned || commitMode == config.CommitSign {
		return nil
	}
	if !isDir(run.Worktree) {
		return nil
	}
	if o.Repo == nil {
		return errors.New("replay: no repo")
	}
	result, err := o.Repo.Replay(orchestrate.MaterializeOptions{RemoveWorktree: true})
	if err != nil {
		return err
	}
	writef(
		o.Out,
		"committed %s at %s (%d %s commit(s), unsigned)\n",
		run.Branch,
		shortHash(result.Head),
		result.Commits,
		result.Per,
	)
	return nil
}

// resyncForShip syncs a finished run with its base branch when the base moved.
// It retries once, so a sync that lets the base move again still ships from the
// latest tip. A second move reports that the caller should fall back to the
// landing screen.
func resyncForShip(ctx context.Context, run *orchestrate.Run, o Options) (bool, error) {
	if o.Resync == nil {
		return false, nil
	}
	for range 2 {
		next, moved, err := o.Resync(ctx, run)
		if next != nil {
			*run = *next
		}
		if err != nil {
			return false, err
		}
		if !moved {
			return false, nil
		}
	}
	return true, nil
}

// decisions are the landing choices a person has made so far. They record the
// action being tried and the recoveries already accepted, so the recovery
// rules can skip a question that is answered.
type decisions struct {
	pending        string
	overwriteStale bool
	stashConflicts bool
	stashed        bool
	preselect      Action
}

// result is what a landing did, in the order the outcome builder reads it.
type result struct {
	landed       bool
	signed       bool
	prOpened     bool
	mergedHead   string
	mergedBranch string
	checkedOut   bool
	pushed       bool
	kept         bool
	ranSteps     []string
}

// session drives one landing. It owns the decisions a person makes in the
// recovery view so the screen never touches git directly.
type session struct {
	o      Options
	run    *orchestrate.Run
	repo   Repo
	screen Screen
	forge  Forge
	mode   string
	// recipe is the ordered ship steps still to run. It is nil for a screen
	// opened on its own.
	recipe []string
	// ffOnly makes the recipe's merge step refuse a merge commit. A person on
	// the screen can still ask for one through the manual landing.
	ffOnly bool
	// manual is true for Land, which turns a blocking tree into an error when
	// nobody can be asked.
	manual bool

	decisions decisions
	result    result
}

func newSession(run *orchestrate.Run, mode string, signed bool, o Options) *session {
	return &session{
		o:      o,
		run:    run,
		repo:   o.Repo,
		screen: o.Screen,
		forge:  o.Forge,
		mode:   mode,
		result: result{signed: signed},
	}
}

// outcome builds the landing report. next lists the recipe steps still to run.
func (s *session) outcome(next []string) Outcome {
	return Outcome{
		Landed:   s.result.landed,
		Merged:   s.result.mergedHead != "",
		PROpened: s.result.prOpened,
		PRHint:   s.prHint(),
		Kept:     s.result.kept,
		Next:     slices.Clone(next),
	}
}

// shipState builds the saved ship record from what the session did. An empty
// ranSteps means the recipe never started, so the policy's recipe is saved.
func (r result) shipState(policy []string, commits int, now time.Time) *orchestrate.ShipState {
	steps := slices.Clone(r.ranSteps)
	if len(steps) == 0 {
		steps = slices.Clone(policy)
	}
	return &orchestrate.ShipState{
		Steps:        steps,
		Commits:      commits,
		Signed:       r.signed,
		Merged:       r.mergedHead,
		MergedBranch: r.mergedBranch,
		CheckedOut:   r.checkedOut,
		Pushed:       r.pushed,
		Kept:         r.kept || (!r.landed && !r.prOpened),
		At:           now.UTC().Format(time.RFC3339),
	}
}

// now is the session clock: the injected one, else time.Now.
func (s *session) now() time.Time {
	if s.o.Now != nil {
		return s.o.Now()
	}
	return time.Now()
}

// shipRecipe runs the ordered recipe a run's policy asks for. An empty recipe
// keeps the branch; ask opens the landing screen.
func (s *session) shipRecipe(ctx context.Context) (Outcome, error) {
	recipe := orchestrate.PolicyFor(s.run, s.o.Config).Ship
	if len(recipe) == 1 && recipe[0] == config.ShipAsk {
		return s.open(ctx)
	}
	s.recipe = slices.Clone(recipe)
	// The recipe's merge step promises a fast-forward. The landing screen a
	// step blocks into keeps that promise too; the manual landing does not.
	s.ffOnly = true
	if len(s.recipe) == 0 {
		s.result.kept = true
		return s.outcome(nil), nil
	}
	return s.runRecipe(ctx)
}

// prHint reports whether the caller should print the "pr --current" follow-up.
// A manual landing without a screen always prints it after a merge; a screen or
// recipe path prints it only when a forge can open the PR for it.
func (s *session) prHint() bool {
	if !s.result.landed || s.result.prOpened || s.decisions.pending != config.LandMerge {
		return false
	}
	if s.manual && s.screen == nil {
		return true
	}
	return s.forge != nil
}

// runRecipe runs ship steps in order. The first step that blocks opens the
// landing screen there and continues the rest when the person finishes it.
func (s *session) runRecipe(ctx context.Context) (Outcome, error) {
	for i, step := range s.recipe {
		problem, err := s.performStep(step)
		if problem == nil && err == nil {
			s.result.ranSteps = append(s.result.ranSteps, step)
			continue
		}
		return s.blockAt(ctx, i, problem, err)
	}
	s.result.kept = !s.result.landed && !s.result.prOpened
	return s.outcome(nil), nil
}

// performStep runs one ship step. A non-nil problem means the step needs a
// person in the recovery view.
func (s *session) performStep(step string) (*Problem, error) {
	switch step {
	case config.ShipSign:
		if s.result.signed {
			return nil, nil
		}
		_, err := s.sign(s.grouping())
		return nil, err
	case config.ShipMerge, config.ShipCheckout:
		s.decisions.pending = step
		return s.landPending()
	case config.ShipPush:
		return nil, s.pushBase()
	case config.ShipPR:
		_, err := s.openPR()
		return nil, err
	default:
		return nil, fmt.Errorf("unknown ship step %q", step)
	}
}

// blockAt opens the landing screen at the step that blocked. Without a screen,
// or for a step the screen cannot run, it reports the commands that finish the
// recipe instead.
func (s *session) blockAt(
	ctx context.Context,
	index int,
	problem *Problem,
	stepErr error,
) (Outcome, error) {
	step := s.recipe[index]
	next := s.recipe[index:]
	if stepErr != nil {
		writef(s.o.Err, "warning: ship %s: %v\n", step, stepErr)
	}
	if s.screen == nil || step == config.ShipPush {
		if problem != nil {
			writef(s.o.Err, "%s\n", problem.Summary)
		}
		s.result.kept = !s.result.landed && !s.result.prOpened
		return s.outcome(next), nil
	}
	s.decisions.preselect = actionForStep(step)
	preflight, err := s.preflight()
	if err != nil {
		return s.outcome(next), err
	}
	result, err := s.screen.Open(ctx, s.options(preflight, problem))
	if err != nil {
		return s.outcome(next), err
	}
	if result == nil || result.Action == Keep || !stepDone(step, result.Action) {
		s.result.kept = !s.result.landed && !s.result.prOpened
		return s.outcome(next), nil
	}
	s.result.ranSteps = append(s.result.ranSteps, step)
	s.recipe = s.recipe[index+1:]
	return s.runRecipe(ctx)
}

// stepDone reports whether a screen action finished the blocking ship step.
func stepDone(step string, action Action) bool {
	switch step {
	case config.ShipSign:
		return action == Sign
	case config.ShipMerge:
		return action == Merge
	case config.ShipCheckout:
		return action == Switch
	case config.ShipPR:
		return action == OpenPR
	default:
		return false
	}
}

// pushBase pushes the base branch after a merge.
func (s *session) pushBase() error {
	branch := strings.TrimSpace(s.run.BaseBranch)
	if branch == "" {
		current, err := s.repo.CurrentBranch()
		if err != nil {
			return fmt.Errorf("push: cannot find the base branch: %w", err)
		}
		branch = current
	}
	remote := remoteName(s.o.Config.Publish)
	if err := s.repo.Push(remote, branch); err != nil {
		return fmt.Errorf("push %s to %s: %w", branch, remote, err)
	}
	s.result.pushed = true
	writef(s.o.Out, "pushed %s to %s\n", branch, remote)
	return nil
}

// actionForStep maps a ship step to the screen action that finishes it.
func actionForStep(step string) Action {
	switch step {
	case config.ShipSign:
		return Sign
	case config.ShipCheckout:
		return Switch
	case config.ShipPR:
		return OpenPR
	default:
		return Merge
	}
}

// open lands a configured mode directly when nothing blocks it, then falls
// back to the screen for the ready view or the recovery view. With no screen
// and no mode there is nobody to ask, so the branch stays.
func (s *session) open(ctx context.Context) (Outcome, error) {
	if s.screen == nil && s.mode == "" {
		s.result.kept = true
		return s.outcome(nil), nil
	}
	preflight, err := s.preflight()
	if err != nil {
		return s.outcome(nil), err
	}
	var problem *Problem
	if s.mode != "" {
		s.decisions.pending = s.mode
		problem, err = s.landPending()
		if err != nil {
			return s.outcome(nil), err
		}
		if problem == nil {
			return s.outcome(nil), nil
		}
	}
	if s.screen == nil {
		s.result.kept = !s.result.landed && !s.result.prOpened
		return s.outcome(nil), nil
	}
	if _, err := s.screen.Open(ctx, s.options(preflight, problem)); err != nil {
		return s.outcome(nil), err
	}
	s.result.kept = !s.result.landed && !s.result.prOpened
	return s.outcome(nil), nil
}

// options builds the screen from the current session and preflight.
func (s *session) options(preflight gitx.LandPreflight, problem *Problem) ScreenOptions {
	view := PreflightView(preflight, s.run.ID)
	if problem == nil && s.decisions.pending == "" && s.mode == "" {
		if checkout, err := s.preflightFor(gitx.LandCheckout); err == nil {
			view.SwitchBlockers = SwitchBlockers(preflight, checkout)
		}
	}
	opts := ScreenOptions{
		Change:    s.run.Slug,
		RunID:     s.run.ID,
		Branch:    s.run.Branch,
		Current:   preflight.CurrentBranch,
		Grouping:  s.grouping(),
		Commits:   s.commits(),
		Preflight: view,
		Problem:   problem,
		Apply:     s.apply,
		Recheck:   s.recheck,
		Signed:    s.result.signed,
		Preselect: s.decisions.preselect,
	}
	if s.canCycle() {
		opts.Cycle = s.cycle
	}
	if s.canSign() {
		opts.Sign = s.sign
	}
	if s.canOpenPR() {
		opts.OpenPR = s.openPR
		opts.PRLabel = s.prLabel(preflight)
		opts.OpenBranchPR = s.openBranchPR
		opts.BranchPRLabel = s.branchPRLabel(preflight)
	}
	return opts
}

// apply records a decision from the recovery view and retries the landing.
func (s *session) apply(action Action) (*Problem, error) {
	switch action {
	case Merge:
		s.decisions.pending = config.LandMerge
	case Switch:
		s.decisions.pending = config.LandCheckout
	case Overwrite:
		s.decisions.overwriteStale = true
	case Stash:
		s.decisions.stashConflicts = true
	default:
		return nil, fmt.Errorf("unknown landing action %q", action)
	}
	return s.landPending()
}

// landPending runs the pending action with the decisions made so far. A dirty
// tree or a 3-way conflict comes back as a problem the screen can recover from.
func (s *session) landPending() (*Problem, error) {
	if s.decisions.pending == "" {
		return nil, errors.New("land: no landing action")
	}
	preflight, err := s.preflight()
	if err != nil {
		return nil, err
	}
	if problem := Blocked(preflight, Decisions{
		Action:         actionForMode(s.decisions.pending),
		OverwriteStale: s.decisions.overwriteStale,
		StashConflicts: s.decisions.stashConflicts,
	}, s.run.ID); problem != nil {
		if s.manual && s.screen == nil {
			return nil, DirtyTreeError(s.run.Branch, preflight)
		}
		return problem, nil
	}
	if s.decisions.stashConflicts {
		if err := s.repo.Stash(
			"good-vibes land "+s.run.Branch,
			blockerPaths(preflight.DirtyConflicts),
		); err != nil {
			return nil, err
		}
		s.decisions.stashConflicts = false
		s.decisions.stashed = true
	}
	if err := s.backUp(); err != nil {
		s.restoreStash(false)
		return nil, err
	}

	var landErr error
	if s.ffOnly && s.decisions.pending == config.LandMerge {
		problem, err := s.landFastForward(preflight)
		if problem != nil || err != nil {
			s.restoreStash(false)
			return problem, err
		}
	} else {
		landErr = s.landMode()
		if conflict, ok := errors.AsType[*MergeConflictError](landErr); ok {
			s.restoreStash(false)
			if s.manual && s.screen == nil {
				return nil, conflict
			}
			return ConflictProblem(conflict, preflight, s.run.ID), nil
		}
	}
	if s.decisions.stashed {
		s.popStash(landErr == nil)
		s.decisions.stashed = false
	}
	if landErr != nil {
		return nil, landErr
	}
	s.result.landed = true
	switch s.decisions.pending {
	case config.LandMerge:
		s.result.mergedHead, _ = s.repo.Head()
		s.result.mergedBranch, _ = s.repo.CurrentBranch()
	case config.LandCheckout:
		s.result.checkedOut = true
	}
	return nil, nil
}

// backUp re-inspects the tree after a stash and moves the run's own files, plus
// the stale change files a person agreed to, into main-backup.
func (s *session) backUp() error {
	preflight, err := s.repo.Inspect(s.landingMode())
	if err != nil {
		return err
	}
	if len(preflight.DirtyConflicts) > 0 {
		return DirtyTreeError(s.run.Branch, preflight)
	}
	if len(preflight.StaleChange) > 0 && !s.decisions.overwriteStale {
		return DirtyTreeError(s.run.Branch, preflight)
	}
	blockers := make([]gitx.LandBlocker, 0, len(preflight.SafeBackups)+len(preflight.StaleChange))
	blockers = append(blockers, preflight.SafeBackups...)
	if s.decisions.overwriteStale {
		blockers = append(blockers, preflight.StaleChange...)
	}
	backupDir, err := s.repo.BackUp(blockers)
	if err != nil {
		return err
	}
	if backupDir != "" {
		writef(s.o.Out, "moved %d main-tree file(s) to %s\n", len(blockers), backupDir)
	}
	s.decisions.overwriteStale = false
	return nil
}

// landMode merges or checks out the branch and reports the result. A 3-way
// conflict comes back as a MergeConflictError so the caller can offer the
// checkout fallback.
func (s *session) landMode() error {
	switch s.decisions.pending {
	case config.LandMerge:
		conflicts, err := s.repo.Merge(s.run.Branch)
		if len(conflicts) > 0 {
			current, currentErr := s.repo.CurrentBranch()
			if currentErr != nil {
				current = "the current branch"
			}
			return &MergeConflictError{
				Branch:  s.run.Branch,
				Slug:    s.run.Slug,
				Current: current,
				Paths:   conflicts,
			}
		}
		if err != nil {
			return err
		}
		current, err := s.repo.CurrentBranch()
		if err != nil {
			return err
		}
		writef(s.o.Out, "merged %s into %s\n", s.run.Branch, current)
	case config.LandCheckout:
		if err := s.repo.Switch(s.run.Branch); err != nil {
			return err
		}
		writef(s.o.Out, "checked out %s\n", s.run.Branch)
	}
	return nil
}

// landFastForward moves the main checkout forward to the run branch for the
// recipe's merge step. A diverged base or a checkout on another branch comes
// back as a problem for a person, because an unattended recipe must not write a
// merge commit or land the run on a branch it did not name.
func (s *session) landFastForward(preflight gitx.LandPreflight) (*Problem, error) {
	if want := strings.TrimSpace(s.run.BaseBranch); want != "" && preflight.CurrentBranch != want {
		view := PreflightView(preflight, s.run.ID)
		return &Problem{
			Action: Merge,
			Summary: fmt.Sprintf(
				"The main checkout is on %s, not %s; check out %s before merging.",
				preflight.CurrentBranch,
				want,
				want,
			),
			CanSwitch: true,
			Preflight: &view,
		}, nil
	}
	moved, err := s.repo.FastForward(s.run.Branch)
	if err != nil {
		return nil, err
	}
	if !moved {
		view := PreflightView(preflight, s.run.ID)
		return &Problem{
			Action: Merge,
			Summary: fmt.Sprintf(
				"%s cannot fast-forward into %s; merge it by hand to create a merge commit.",
				s.run.Branch,
				preflight.CurrentBranch,
			),
			CanSwitch: true,
			Preflight: &view,
		}, nil
	}
	current, err := s.repo.CurrentBranch()
	if err != nil {
		return nil, err
	}
	writef(s.o.Out, "merged %s into %s\n", s.run.Branch, current)
	s.result.landed = true
	s.result.mergedHead, _ = s.repo.Head()
	s.result.mergedBranch = current
	return nil, nil
}

// restoreStash puts stashed local edits back after a failed landing attempt.
func (s *session) restoreStash(landed bool) {
	if !s.decisions.stashed {
		return
	}
	s.popStash(landed)
	s.decisions.stashed = false
}

// popStash restores stashed local edits after a landing attempt. A failed pop
// leaves the stash entry in place, so the edits are never lost.
func (s *session) popStash(landed bool) {
	if err := s.repo.Unstash(); err != nil {
		if landed {
			writef(
				s.o.Err,
				"warning: %s landed, but the stashed local edits did not apply cleanly; "+
					"they remain in `git stash list` for `git stash pop`\n",
				s.run.Branch,
			)
			return
		}
		writef(
			s.o.Err,
			"warning: could not restore the stashed local edits; "+
				"they remain in `git stash list` for `git stash pop`\n",
		)
	}
}

// recheck refreshes the preflight after a person fixes files elsewhere. It
// clears pending decisions so the screen reports the tree as it is now.
func (s *session) recheck() (Preflight, error) {
	s.decisions.overwriteStale = false
	s.decisions.stashConflicts = false
	preflight, err := s.preflight()
	if err != nil {
		return Preflight{}, err
	}
	return PreflightView(preflight, s.run.ID), nil
}

// landingMode is the action the session is trying now, or the configured mode
// before a choice is made. It picks the revision range the preflight compares.
func (s *session) landingMode() gitx.LandMode {
	mode := s.decisions.pending
	if mode == "" {
		mode = s.mode
	}
	return gitx.LandMode(mode)
}

// preflight inspects the main tree without touching it.
func (s *session) preflight() (gitx.LandPreflight, error) {
	return s.preflightFor(s.landingMode())
}

// preflightFor inspects the main tree for one explicit landing mode.
func (s *session) preflightFor(mode gitx.LandMode) (gitx.LandPreflight, error) {
	return s.repo.Inspect(mode)
}

// grouping is the commit grouping the branch currently holds.
func (s *session) grouping() string {
	if s.run.CommitPer != "" {
		return s.run.CommitPer
	}
	return orchestrate.PerTask
}

// commits counts the commits the branch will hold at the current grouping.
func (s *session) commits() int {
	plans, err := orchestrate.CommitPlans(s.run, s.grouping())
	if err != nil {
		return 0
	}
	return len(plans)
}

// canCycle reports whether the screen may replay the branch with a new
// grouping. Real-commit runs keep their signatures and are not replayed.
func (s *session) canCycle() bool {
	if s.o.Config.Implement.Commit == config.CommitUnsigned ||
		s.o.Config.Implement.Commit == config.CommitSign {
		return false
	}
	return len(s.run.Checkpoints) > 0
}

// canSign reports whether the screen may replay the branch with signed
// commits. A run that already signs its commits has nothing to offer, and a
// run without checkpoints has no trees to replay.
func (s *session) canSign() bool {
	if s.o.Config.Implement.Commit == config.CommitSign {
		return false
	}
	return len(s.run.Checkpoints) > 0
}

// canOpenPR reports whether the landing screen can push the branch and open a PR.
func (s *session) canOpenPR() bool {
	if s.run == nil || strings.TrimSpace(s.run.Branch) == "" {
		return false
	}
	return s.forge != nil
}

// prLabel formats the Open PR row label for the ready view.
func (s *session) prLabel(preflight gitx.LandPreflight) string {
	return s.forge.RunPRLabel(preflight.CurrentBranch)
}

// openPR pushes the run branch and opens or updates its pull request.
func (s *session) openPR() (PRResult, error) {
	if s.forge == nil {
		return PRResult{}, errors.New("open PR: no forge configured")
	}
	res, err := s.forge.OpenRunPR(context.Background())
	if err != nil {
		return PRResult{}, err
	}
	s.result.prOpened = true
	if res == nil {
		return PRResult{}, nil
	}
	return *res, nil
}

// branchPRLabel formats the post-merge Open PR row: the branch the merge
// landed on, and the branch its PR targets.
func (s *session) branchPRLabel(preflight gitx.LandPreflight) string {
	return s.forge.BranchPRLabel(preflight.CurrentBranch)
}

// openBranchPR pushes the branch the merge landed on and opens or updates its
// pull request.
func (s *session) openBranchPR() (PRResult, error) {
	if s.forge == nil {
		return PRResult{}, errors.New("open PR: no forge configured")
	}
	res, err := s.forge.OpenBranchPR(context.Background())
	if err != nil {
		return PRResult{}, err
	}
	s.result.prOpened = true
	if res == nil {
		return PRResult{}, nil
	}
	return *res, nil
}

// sign replays the branch with signed commits and reports its commit count.
// Removing the worktree first keeps it from locking the branch, and the
// signature state survives a later grouping change through cycle.
func (s *session) sign(grouping string) (int, error) {
	result, err := s.repo.Replay(orchestrate.MaterializeOptions{
		Per:            grouping,
		Sign:           true,
		RemoveWorktree: true,
	})
	if err != nil {
		return 0, err
	}
	s.result.signed = true
	writef(
		s.o.Out,
		"signed %s at %s (%d %s commit(s))\n",
		s.run.Branch,
		shortHash(result.Head),
		result.Commits,
		result.Per,
	)
	return result.Commits, nil
}

// cycle replays the branch with a new grouping and reports its commit count.
// It keeps signatures already made, so changing grouping never unsigns them.
func (s *session) cycle(grouping string) (int, error) {
	result, err := s.repo.Replay(orchestrate.MaterializeOptions{
		Per:            grouping,
		Sign:           s.result.signed,
		RemoveWorktree: true,
	})
	if err != nil {
		return 0, err
	}
	writef(
		s.o.Out,
		"replayed %s at %s (%d %s commit(s))\n",
		s.run.Branch,
		shortHash(result.Head),
		result.Commits,
		result.Per,
	)
	return result.Commits, nil
}

// actionForMode maps a landing mode to its screen action.
func actionForMode(mode string) Action {
	if mode == config.LandCheckout {
		return Switch
	}
	return Merge
}

// remoteName is the remote a push uses: publish.remote, else origin.
func remoteName(cfg config.PublishConfig) string {
	if remote := strings.TrimSpace(cfg.Remote); remote != "" {
		return remote
	}
	return "origin"
}

// shortHash shortens a commit hash for terminal output.
func shortHash(hash string) string {
	if len(hash) <= 7 {
		return hash
	}
	return hash[:7]
}

// isDir reports whether path is an existing directory.
func isDir(path string) bool {
	if strings.TrimSpace(path) == "" {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// writef writes one progress line when a writer is set.
func writef(w io.Writer, format string, args ...any) {
	if w == nil {
		return
	}
	_, _ = fmt.Fprintf(w, format, args...)
}
