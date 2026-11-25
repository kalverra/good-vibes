package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/closing"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/gitx"
	"github.com/kalverra/good-vibes/internal/orchestrate"
	"github.com/kalverra/good-vibes/internal/publish"
	"github.com/kalverra/good-vibes/internal/tui"
)

// Landing modes. A run lands by merging its branch into the current checkout
// or by checking the branch out.
const (
	landMerge    = config.LandMerge
	landCheckout = config.LandCheckout
)

// land brings a run's branch into the main checkout without a screen. It moves
// the run's own start copy of the change folder out of the way, then lands.
// A person's edits block the landing with an error naming them, so a
// non-interactive caller never moves or stashes work it cannot ask about. The
// screen owns the recovery choices in landSession.
func (c *command) land(dir string, cfg config.Config, run *orchestrate.Run, mode string) error {
	if run == nil {
		return errors.New("land: no run")
	}
	if strings.TrimSpace(run.Branch) == "" {
		return fmt.Errorf("run %s has no branch to land", run.ID)
	}
	repo := gitx.New(dir)
	if !repo.IsRepo() {
		return fmt.Errorf("not a git repository: %s", dir)
	}
	switch mode {
	case landMerge, landCheckout:
	default:
		return fmt.Errorf("unknown landing mode %q", mode)
	}

	if err := c.backupMainTreeCopy(dir, repo, run, false, gitx.LandMode(mode)); err != nil {
		return err
	}
	if err := c.applyLandMode(repo, run, mode); err != nil {
		return err
	}
	c.finishAutoClosedLanding(dir, cfg, run)
	if mode == landMerge {
		c.printBranchPRHint(run)
	}
	return nil
}

// printBranchPRHint names the follow-up after a merge: open a pull request for
// the branch the run landed on.
func (c *command) printBranchPRHint(run *orchestrate.Run) {
	tui.RenderNextSteps(c.app.Stdout, tui.NextStep{
		Label:   "pr",
		Command: "good-vibes pr " + run.Slug + " --current",
		Note:    "push this branch and open a PR",
	})
}

// popLandingStash restores stashed local edits after a landing attempt. A
// failed pop leaves the stash entry in place, so the edits are never lost.
func (c *command) popLandingStash(repo *gitx.Repo, run *orchestrate.Run, landed bool) {
	if err := repo.StashPop(); err != nil {
		if landed {
			writef(
				c.app.Stderr,
				"warning: %s landed, but the stashed local edits did not apply cleanly; "+
					"they remain in `git stash list` for `git stash pop`\n",
				run.Branch,
			)
			return
		}
		writef(
			c.app.Stderr,
			"warning: could not restore the stashed local edits; "+
				"they remain in `git stash list` for `git stash pop`\n",
		)
	}
}

// applyLandMode merges or checks out the branch and reports the result. A
// 3-way conflict comes back as a mergeConflictError so the caller can offer
// the checkout fallback.
func (c *command) applyLandMode(repo *gitx.Repo, run *orchestrate.Run, mode string) error {
	switch mode {
	case landMerge:
		conflicts, err := repo.MergeBranch(run.Branch)
		if len(conflicts) > 0 {
			current, currentErr := repo.CurrentBranch()
			if currentErr != nil {
				current = "the current branch"
			}
			return &mergeConflictError{
				branch:  run.Branch,
				slug:    run.Slug,
				current: current,
				paths:   conflicts,
			}
		}
		if err != nil {
			return err
		}
		current, err := repo.CurrentBranch()
		if err != nil {
			return err
		}
		writef(c.app.Stdout, "merged %s into %s\n", run.Branch, current)
	case landCheckout:
		return c.checkoutRunBranch(repo, run)
	}
	return nil
}

// checkoutRunBranch switches the main checkout to the run branch.
func (c *command) checkoutRunBranch(repo *gitx.Repo, run *orchestrate.Run) error {
	if err := repo.Checkout(run.Branch); err != nil {
		return err
	}
	writef(c.app.Stdout, "checked out %s\n", run.Branch)
	return nil
}

// mergeConflictError reports a 3-way merge conflict that was aborted. It keeps
// the details needed to offer the checkout fallback.
type mergeConflictError struct {
	branch  string
	slug    string
	current string
	paths   []string
}

func (e *mergeConflictError) Error() string {
	return fmt.Sprintf(
		"merge %s: conflicts in %s; the merge was aborted. "+
			"Land the branch with `good-vibes commit %s --checkout` instead",
		e.branch,
		strings.Join(e.paths, ", "),
		e.slug,
	)
}

// dirtyTreeError names the files that block landing and says why the landing
// stopped before touching them.
func dirtyTreeError(branch string, preflight gitx.LandPreflight) error {
	blockers := make([]gitx.LandBlocker, 0, len(preflight.StaleChange)+len(preflight.DirtyConflicts))
	blockers = append(blockers, preflight.StaleChange...)
	blockers = append(blockers, preflight.DirtyConflicts...)
	return fmt.Errorf(
		"cannot land %s: these files in the main checkout would be overwritten "+
			"and do not match the change copy or the branch:\n  %s\n"+
			"move or commit them first, or land on a terminal to back up or stash them; "+
			"your edits would be lost",
		branch,
		strings.Join(blockerPaths(blockers), "\n  "),
	)
}

// backupMainTreeCopy moves main-tree files the landing would overwrite into the
// run folder. A file that matches the start copy or the branch is the run's
// own copy, so moving it is safe. When overwriteStale is set, a person's edit
// inside changes/<slug>/ moves too, after being backed up the same way. A
// conflicting code file still stops the landing because it belongs in a stash.
func (c *command) backupMainTreeCopy(
	dir string,
	repo *gitx.Repo,
	run *orchestrate.Run,
	overwriteStale bool,
	mode gitx.LandMode,
) error {
	preflight, err := repo.InspectLanding(
		run.Branch,
		changePrefix(run.Slug),
		run.ChangeCopy,
		mode,
		run.Close.Closed(),
	)
	if err != nil {
		return err
	}
	if len(preflight.DirtyConflicts) > 0 {
		return dirtyTreeError(run.Branch, preflight)
	}
	if len(preflight.StaleChange) > 0 && !overwriteStale {
		return dirtyTreeError(run.Branch, preflight)
	}
	moved := make([]gitx.LandBlocker, 0, len(preflight.SafeBackups)+len(preflight.StaleChange))
	moved = append(moved, preflight.SafeBackups...)
	if overwriteStale {
		moved = append(moved, preflight.StaleChange...)
	}
	if err := c.backupBlockers(dir, repo, run, moved); err != nil {
		return err
	}
	if run.Close.Closed() {
		if root, err := repo.Root(); err == nil {
			pruneEmptyDirs(filepath.Join(root, filepath.FromSlash(changePrefix(run.Slug))))
		}
	}
	return nil
}

// backupBlockers moves the given main-tree files into main-backup. Tracked
// files also go back to HEAD so the landing sees a clean path.
func (c *command) backupBlockers(
	dir string,
	repo *gitx.Repo,
	run *orchestrate.Run,
	blockers []gitx.LandBlocker,
) error {
	if len(blockers) == 0 {
		return nil
	}
	root, err := repo.Root()
	if err != nil {
		return err
	}
	backupDir := mainBackupDir(dir, run)
	for _, blocker := range blockers {
		src := filepath.Join(root, filepath.FromSlash(blocker.Path))
		dst := filepath.Join(backupDir, filepath.FromSlash(blocker.Path))
		if err := moveFile(src, dst); err != nil {
			return fmt.Errorf("back up %s: %w", blocker.Path, err)
		}
		if !blocker.Untracked {
			// A tracked file must go back to HEAD as well as leave the worktree,
			// so the landing sees a clean path.
			if err := repo.RestorePath(blocker.Path); err != nil {
				return err
			}
		}
	}
	writef(c.app.Stdout, "moved %d main-tree file(s) to %s\n", len(blockers), backupDir)
	return nil
}

// changePrefix is the change folder a landing may overwrite after backing it
// up.
func changePrefix(slug string) string {
	return "changes/" + slug
}

// mainBackupDir is where landing puts main-tree files it moves aside.
func mainBackupDir(dir string, run *orchestrate.Run) string {
	return filepath.Join(dir, ".good-vibes", "runs", run.ID, "main-backup")
}

// blockerPaths lists blocker paths in order.
func blockerPaths(blockers []gitx.LandBlocker) []string {
	paths := make([]string, 0, len(blockers))
	for _, blocker := range blockers {
		paths = append(paths, blocker.Path)
	}
	return paths
}

// ship finishes a done run with the recipe its policy asks for. It never ships
// a stopped run: a person resumes or commits that one. Each step runs in order
// through a landSession. The first step that needs a person opens the landing
// screen there; without a terminal the run stops, keeps its branch, and prints
// the commands that finish the recipe.
func (c *command) ship(dir string, cfg config.Config, run *orchestrate.Run, interactive bool) error {
	if run == nil || run.Status != orchestrate.Done {
		return nil
	}
	// The base may have moved after the final gate. Sync once before the
	// recipe, and retry once if it moved again while the sync ran. A second
	// move falls back to the landing screen so a person decides.
	stillMoving, err := c.resyncForShip(dir, cfg, run)
	if err != nil {
		return err
	}
	var session *landSession
	var shipErr error
	if stillMoving {
		session, shipErr = c.askShip(dir, cfg, run, interactive)
	} else if replayErr := c.replayForLanding(dir, cfg, run); replayErr != nil {
		return replayErr
	} else {
		session, shipErr = c.shipRecipe(dir, cfg, run, interactive)
	}
	c.recordShip(dir, cfg, run, session)
	return shipErr
}

// shipRecipe runs the ordered recipe a run's policy asks for. An empty recipe
// keeps the branch; ask opens the landing screen. The session records what
// happened so the report can name it.
func (c *command) shipRecipe(
	dir string,
	cfg config.Config,
	run *orchestrate.Run,
	interactive bool,
) (*landSession, error) {
	recipe := orchestrate.PolicyFor(run, cfg).Ship
	if len(recipe) == 0 {
		session := c.newLandSession(dir, cfg, run, "", cfg.Implement.Commit == config.CommitSign)
		session.interactive = interactive
		session.kept = true
		c.printLandCommand(run)
		return session, nil
	}
	if len(recipe) == 1 && recipe[0] == config.ShipAsk {
		return c.askShip(dir, cfg, run, interactive)
	}
	session := c.newLandSession(dir, cfg, run, "", cfg.Implement.Commit == config.CommitSign)
	session.interactive = interactive
	session.recipe = slices.Clone(recipe)
	// The recipe's merge step promises a fast-forward. The landing screen a
	// step blocks into keeps that promise too; the manual landing does not.
	session.ffOnly = true
	return session, session.runRecipe()
}

// newLandSession builds a session for the main checkout.
func (c *command) newLandSession(
	dir string,
	cfg config.Config,
	run *orchestrate.Run,
	mode string,
	signed bool,
) *landSession {
	return &landSession{
		c:      c,
		dir:    dir,
		cfg:    cfg,
		run:    run,
		repo:   gitx.New(dir),
		mode:   mode,
		signed: signed,
	}
}

// recordShip saves what the recipe did and refreshes the run summary with it.
// The report reads the saved outcome after ship returns.
func (c *command) recordShip(
	dir string,
	cfg config.Config,
	run *orchestrate.Run,
	session *landSession,
) {
	if run == nil || run.Status != orchestrate.Done {
		return
	}
	now := time.Now
	if c.app.Now != nil {
		now = c.app.Now
	}
	state := &orchestrate.ShipState{
		Steps: slices.Clone(orchestrate.PolicyFor(run, cfg).Ship),
		At:    now().UTC().Format(time.RFC3339),
	}
	if session != nil {
		state.Signed = session.signed
		state.Merged = session.mergedHead
		state.MergedBranch = session.mergedBranch
		state.CheckedOut = session.checkedOut
		state.Pushed = session.pushed
		state.Kept = session.kept || (!session.landed && !session.prOpened)
		if len(session.ranSteps) > 0 {
			state.Steps = slices.Clone(session.ranSteps)
		}
	}
	per := run.CommitPer
	if per == "" {
		per = orchestrate.PerTask
	}
	if plans, err := orchestrate.CommitPlans(run, per); err == nil {
		state.Commits = len(plans)
	}
	run.Ship = state
	if err := orchestrate.NewStore(dir).Save(run); err != nil {
		writef(c.app.Stderr, "warning: save ship outcome: %v\n", err)
	}
	if err := orchestrate.RefreshRunSummary(dir, run); err != nil {
		writef(c.app.Stderr, "warning: update run summary: %v\n", err)
	}
}

// resyncForShip syncs a finished run with its base branch when the base moved.
// It retries once, so a sync that lets the base move again still ships from the
// latest tip. A second move reports that the caller should fall back to the
// landing screen.
func (c *command) resyncForShip(
	dir string,
	cfg config.Config,
	run *orchestrate.Run,
) (bool, error) {
	if run == nil || run.Status != orchestrate.Done {
		return false, nil
	}
	for range 2 {
		next, synced, err := orchestrate.Resync(context.Background(), orchestrate.ResyncOptions{
			ProjectDir: dir,
			Config:     cfg,
			Run:        run,
			Harness:    c.app.Harnesses,
			Now:        c.app.Now,
			Stdout:     c.app.Stdout,
			Stderr:     c.app.Stderr,
			Environ:    c.app.Environ,
		})
		if next != nil {
			*run = *next
		}
		if err != nil {
			return false, err
		}
		if !synced {
			return false, nil
		}
	}
	return true, nil
}

// askShip opens the landing screen, or asks on a terminal without a screen.
// Without a terminal it prints the commands that land the branch later.
func (c *command) askShip(
	dir string,
	cfg config.Config,
	run *orchestrate.Run,
	interactive bool,
) (*landSession, error) {
	session := c.newLandSession(dir, cfg, run, "", cfg.Implement.Commit == config.CommitSign)
	session.interactive = interactive
	if c.canLandScreen(interactive) {
		return session, session.open()
	}
	if !interactive {
		session.kept = true
		c.printLandCommand(run)
		return session, nil
	}
	choice, err := c.askLand(run.Branch)
	if err != nil {
		return session, err
	}
	switch choice {
	case "m":
		err := c.land(dir, cfg, run, landMerge)
		if err == nil {
			session.landed = true
			session.mergedHead, _ = session.repo.Head()
			session.mergedBranch, _ = session.repo.CurrentBranch()
		}
		return session, err
	case "c":
		err := c.land(dir, cfg, run, landCheckout)
		if err == nil {
			session.landed = true
			session.checkedOut = true
		}
		return session, err
	default:
		session.kept = true
		c.printLandCommand(run)
		return session, nil
	}
}

// canLandScreen reports whether the interactive landing screen has somewhere
// to go. Tests inject Land; otherwise both streams must be terminals.
func (c *command) canLandScreen(interactive bool) bool {
	if c.app.Land != nil {
		return true
	}
	return interactive && isTerminalReader(c.app.Stdin) && isTerminal(c.app.Stdout)
}

// openLand shows the landing screen through the injected hook or Bubble Tea.
func (c *command) openLand(ctx context.Context, opts tui.LandOptions) (*tui.LandResult, error) {
	if c.app.Land != nil {
		return c.app.Land(ctx, opts)
	}
	return tui.Land(ctx, opts)
}

// applyLandInteractive opens the landing screen. A configured mode with no
// blockers lands directly; otherwise the screen opens with the problem it
// found, or on the ready view for the ask mode.
func (c *command) applyLandInteractive(
	dir string,
	cfg config.Config,
	run *orchestrate.Run,
	mode string,
	signed bool,
) error {
	session := &landSession{
		c:      c,
		dir:    dir,
		cfg:    cfg,
		run:    run,
		repo:   gitx.New(dir),
		mode:   mode,
		signed: signed,
	}
	return session.open()
}

// landSession drives one landing through the screen. It owns the decisions a
// person makes in the recovery view so the screen never touches git directly.
type landSession struct {
	c    *command
	dir  string
	cfg  config.Config
	run  *orchestrate.Run
	repo *gitx.Repo
	mode string
	// recipe is the ordered ship steps still to run. It is nil for a screen
	// opened on its own.
	recipe []string
	// ffOnly makes the recipe's merge step refuse a merge commit. A person on
	// the screen can still ask for one through the manual landing.
	ffOnly bool
	// interactive reports whether the caller has a terminal. Tests inject a
	// screen and do not need it.
	interactive bool
	// preselect puts the screen's cursor on the step that blocked.
	preselect tui.LandAction

	pending        string
	overwriteStale bool
	stashConflicts bool
	stashed        bool
	landed         bool
	signed         bool
	// prOpened is set when the screen opened the post-merge pull request.
	prOpened bool
	// mergedHead and mergedBranch record a successful fast-forward, and
	// checkedOut records a switch. pushed records a pushed base branch. The
	// ship outcome saves them for the report and the summary.
	mergedHead   string
	mergedBranch string
	checkedOut   bool
	pushed       bool
	kept         bool
	// ranSteps are the recipe steps that finished, in order.
	ranSteps []string
}

// runRecipe runs ship steps in order. The first step that blocks opens the
// landing screen there and continues the rest when the person finishes it.
func (s *landSession) runRecipe() error {
	for i, step := range s.recipe {
		problem, err := s.performStep(step)
		if problem == nil && err == nil {
			s.ranSteps = append(s.ranSteps, step)
			continue
		}
		return s.blockAt(i, problem, err)
	}
	s.kept = !s.landed && !s.prOpened
	s.printDone()
	return nil
}

// performStep runs one ship step. A non-nil problem means the step needs a
// person in the recovery view.
func (s *landSession) performStep(step string) (*tui.LandProblem, error) {
	switch step {
	case config.ShipSign:
		if s.signed {
			return nil, nil
		}
		_, err := s.sign(s.grouping())
		return nil, err
	case config.ShipMerge, config.ShipCheckout:
		s.pending = step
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

// blockAt opens the landing screen at the step that blocked. Without a
// terminal, or for a step the screen cannot run, it prints the commands that
// finish the recipe instead.
func (s *landSession) blockAt(index int, problem *tui.LandProblem, stepErr error) error {
	step := s.recipe[index]
	if stepErr != nil {
		writef(s.c.app.Stderr, "warning: ship %s: %v\n", step, stepErr)
	}
	if !s.c.canLandScreen(s.interactive) || step == config.ShipPush {
		if problem != nil {
			writef(s.c.app.Stderr, "%s\n", problem.Summary)
		}
		s.kept = !s.landed && !s.prOpened
		s.printRecipeCommand(s.recipe[index:])
		return nil
	}
	s.preselect = actionForStep(step)
	preflight, err := s.preflight()
	if err != nil {
		return err
	}
	result, err := s.c.openLand(context.Background(), s.options(preflight, problem))
	if err != nil {
		return err
	}
	if result == nil || result.Action == tui.LandKeep || !stepDone(step, result.Action) {
		s.kept = !s.landed && !s.prOpened
		s.printRecipeCommand(s.recipe[index:])
		return nil
	}
	s.ranSteps = append(s.ranSteps, step)
	s.recipe = s.recipe[index+1:]
	return s.runRecipe()
}

// stepDone reports whether a screen action finished the blocking ship step.
func stepDone(step string, action tui.LandAction) bool {
	switch step {
	case config.ShipSign:
		return action == tui.LandSign
	case config.ShipMerge:
		return action == tui.LandMerge
	case config.ShipCheckout:
		return action == tui.LandSwitch
	case config.ShipPR:
		return action == tui.LandOpenPR
	default:
		return false
	}
}

// pushBase pushes the base branch after a merge.
func (s *landSession) pushBase() error {
	branch := strings.TrimSpace(s.run.BaseBranch)
	if branch == "" {
		current, err := s.repo.CurrentBranch()
		if err != nil {
			return fmt.Errorf("push: cannot find the base branch: %w", err)
		}
		branch = current
	}
	remote := resolvePublishRemote(s.cfg.Publish, "")
	if err := s.repo.PushBranch(remote, branch, ""); err != nil {
		return fmt.Errorf("push %s to %s: %w", branch, remote, err)
	}
	s.pushed = true
	writef(s.c.app.Stdout, "pushed %s to %s\n", branch, remote)
	return nil
}

// printRecipeCommand names the commands that finish a stopped recipe.
func (s *landSession) printRecipeCommand(steps []string) {
	commands := make([]tui.NextStep, 0, len(steps))
	for _, step := range steps {
		switch step {
		case config.ShipSign:
			commands = append(commands, tui.NextStep{
				Label:   "sign",
				Command: "good-vibes sign " + s.run.Slug,
				Note:    "sign the branch's commits",
			})
		case config.ShipMerge:
			command := fmt.Sprintf("good-vibes commit %s --merge", s.run.Slug)
			if s.signed {
				command = fmt.Sprintf("good-vibes commit %s --sign --merge", s.run.Slug)
			}
			commands = append(commands, tui.NextStep{
				Label:   "merge",
				Command: command,
				Note:    "merge the branch into this checkout",
			})
		case config.ShipCheckout:
			command := fmt.Sprintf("good-vibes commit %s --checkout", s.run.Slug)
			if s.signed {
				command = fmt.Sprintf("good-vibes commit %s --sign --checkout", s.run.Slug)
			}
			commands = append(commands, tui.NextStep{
				Label:   "checkout",
				Command: command,
				Note:    "check out the branch in the main workspace",
			})
		case config.ShipPush:
			branch := strings.TrimSpace(s.run.BaseBranch)
			if branch == "" {
				branch = "main"
			}
			commands = append(commands, tui.NextStep{
				Label:   "push",
				Command: fmt.Sprintf("git push -u %s %s", resolvePublishRemote(s.cfg.Publish, ""), branch),
				Note:    "push the base branch",
			})
		case config.ShipPR:
			note := "push the branch and open a PR"
			if s.run.PR != nil {
				note = fmt.Sprintf("push new commits and update PR #%d", s.run.PR.Number)
			}
			commands = append(commands, tui.NextStep{
				Label:   "pr",
				Command: "good-vibes pr " + s.run.Slug,
				Note:    note,
			})
		}
	}
	if len(commands) == 0 {
		s.c.printLandCommand(s.run)
		return
	}
	tui.RenderNextSteps(s.c.app.Stdout, commands...)
}

// actionForStep maps a ship step to the screen action that finishes it.
func actionForStep(step string) tui.LandAction {
	switch step {
	case config.ShipSign:
		return tui.LandSign
	case config.ShipCheckout:
		return tui.LandSwitch
	case config.ShipPR:
		return tui.LandOpenPR
	default:
		return tui.LandMerge
	}
}

// open lands a configured mode directly when nothing blocks it, then falls
// back to the screen for the ready view or the recovery view.
func (s *landSession) open() error {
	preflight, err := s.preflight()
	if err != nil {
		return err
	}
	var problem *tui.LandProblem
	if s.mode != "" {
		s.pending = s.mode
		problem, err = s.landPending()
		if err != nil {
			return err
		}
		if problem == nil {
			s.printDone()
			return nil
		}
	}
	result, err := s.c.openLand(context.Background(), s.options(preflight, problem))
	if err != nil {
		return err
	}
	if result == nil || result.Action == tui.LandKeep {
		s.kept = !s.landed && !s.prOpened
		s.c.printLandCommand(s.run)
		return nil
	}
	s.kept = !s.landed && !s.prOpened
	s.printDone()
	return nil
}

// options builds the screen from the current session and preflight.
func (s *landSession) options(preflight gitx.LandPreflight, problem *tui.LandProblem) tui.LandOptions {
	view := s.preflightView(preflight)
	if problem == nil && s.pending == "" && s.mode == "" {
		view.SwitchBlockers = s.switchBlockers(preflight)
	}
	opts := tui.LandOptions{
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
		Signed:    s.signed,
		Preselect: s.preselect,
		Stdin:     s.c.app.Stdin,
		Stdout:    s.c.app.Stdout,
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
func (s *landSession) apply(action tui.LandAction) (*tui.LandProblem, error) {
	switch action {
	case tui.LandMerge:
		s.pending = landMerge
	case tui.LandSwitch:
		s.pending = landCheckout
	case tui.LandOverwrite:
		s.overwriteStale = true
	case tui.LandStash:
		s.stashConflicts = true
	default:
		return nil, fmt.Errorf("unknown landing action %q", action)
	}
	return s.landPending()
}

// landPending runs the pending action with the decisions made so far. A dirty
// tree or a 3-way conflict comes back as a problem the screen can recover from.
func (s *landSession) landPending() (*tui.LandProblem, error) {
	if s.pending == "" {
		return nil, errors.New("land: no landing action")
	}
	preflight, err := s.preflight()
	if err != nil {
		return nil, err
	}
	if problem := s.blocked(preflight); problem != nil {
		return problem, nil
	}
	if s.stashConflicts {
		if err := s.repo.StashPaths(
			"good-vibes land "+s.run.Branch,
			blockerPaths(preflight.DirtyConflicts),
		); err != nil {
			return nil, err
		}
		s.stashConflicts = false
		s.stashed = true
	}
	if err := s.c.backupMainTreeCopy(s.dir, s.repo, s.run, s.overwriteStale, s.landingMode()); err != nil {
		s.restoreStash(false)
		return nil, err
	}
	s.overwriteStale = false

	var landErr error
	if s.ffOnly && s.pending == landMerge {
		problem, err := s.landFastForward(preflight)
		if problem != nil || err != nil {
			s.restoreStash(false)
			return problem, err
		}
	} else {
		landErr = s.c.applyLandMode(s.repo, s.run, s.pending)
		if conflict, ok := errors.AsType[*mergeConflictError](landErr); ok {
			s.restoreStash(false)
			view := s.preflightView(preflight)
			return &tui.LandProblem{
				Action: actionForMode(s.pending),
				Summary: fmt.Sprintf(
					"Merging %s into %s had conflicts; the merge was aborted.",
					s.run.Branch,
					conflict.current,
				),
				Files:     conflictFiles(conflict.paths),
				CanSwitch: true,
				Preflight: &view,
			}, nil
		}
	}
	if s.stashed {
		s.c.popLandingStash(s.repo, s.run, landErr == nil)
		s.stashed = false
	}
	if landErr != nil {
		return nil, landErr
	}
	s.landed = true
	switch s.pending {
	case landMerge:
		s.mergedHead, _ = s.repo.Head()
		s.mergedBranch, _ = s.repo.CurrentBranch()
	case landCheckout:
		s.checkedOut = true
	}
	return nil, nil
}

// landFastForward moves the main checkout forward to the run branch for the
// recipe's merge step. A diverged base or a checkout on another branch comes
// back as a problem for a person, because an unattended recipe must not write a
// merge commit or land the run on a branch it did not name.
func (s *landSession) landFastForward(preflight gitx.LandPreflight) (*tui.LandProblem, error) {
	if want := strings.TrimSpace(s.run.BaseBranch); want != "" && preflight.CurrentBranch != want {
		view := s.preflightView(preflight)
		return &tui.LandProblem{
			Action: tui.LandMerge,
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
		view := s.preflightView(preflight)
		return &tui.LandProblem{
			Action: tui.LandMerge,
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
	writef(s.c.app.Stdout, "merged %s into %s\n", s.run.Branch, current)
	s.landed = true
	s.mergedHead, _ = s.repo.Head()
	s.mergedBranch = current
	return nil, nil
}

// restoreStash puts stashed local edits back after a failed landing attempt.
func (s *landSession) restoreStash(landed bool) {
	if !s.stashed {
		return
	}
	s.c.popLandingStash(s.repo, s.run, landed)
	s.stashed = false
}

// blocked reports the recovery actions a dirty tree needs.
func (s *landSession) blocked(preflight gitx.LandPreflight) *tui.LandProblem {
	needOverwrite := len(preflight.StaleChange) > 0 && !s.overwriteStale
	needStash := len(preflight.DirtyConflicts) > 0 && !s.stashConflicts
	if !needOverwrite && !needStash {
		return nil
	}
	view := s.preflightView(preflight)
	problem := &tui.LandProblem{
		Action:       actionForMode(s.pending),
		Summary:      "These files in the main checkout would be overwritten by the landing.",
		CanOverwrite: needOverwrite,
		CanStash:     needStash,
		Preflight:    &view,
	}
	if needOverwrite {
		for _, blocker := range preflight.StaleChange {
			problem.Files = append(problem.Files, tui.LandFile{
				Path:   blocker.Path,
				Reason: "edited in the main checkout after the run started",
			})
		}
	}
	if needStash {
		for _, blocker := range preflight.DirtyConflicts {
			problem.Files = append(problem.Files, tui.LandFile{
				Path:   blocker.Path,
				Reason: "local edits overlap with the branch",
			})
		}
	}
	return problem
}

// recheck refreshes the preflight after a person fixes files elsewhere. It
// clears pending decisions so the screen reports the tree as it is now.
func (s *landSession) recheck() (tui.LandPreflight, error) {
	s.overwriteStale = false
	s.stashConflicts = false
	preflight, err := s.preflight()
	if err != nil {
		return tui.LandPreflight{}, err
	}
	return s.preflightView(preflight), nil
}

// landingMode is the action the session is trying now, or the configured mode
// before a choice is made. It picks the revision range the preflight compares.
func (s *landSession) landingMode() gitx.LandMode {
	mode := s.pending
	if mode == "" {
		mode = s.mode
	}
	return gitx.LandMode(mode)
}

// preflight inspects the main tree without touching it.
func (s *landSession) preflight() (gitx.LandPreflight, error) {
	return s.preflightFor(s.landingMode())
}

// preflightFor inspects the main tree for one explicit landing mode.
func (s *landSession) preflightFor(mode gitx.LandMode) (gitx.LandPreflight, error) {
	return s.repo.InspectLanding(
		s.run.Branch,
		changePrefix(s.run.Slug),
		s.run.ChangeCopy,
		mode,
		s.run.Close.Closed(),
	)
}

// switchBlockers names the files a switch would overwrite but a merge would
// leave alone, so the ready view does not promise a switch is safe. It compares
// the checkout preflight with the merge one.
func (s *landSession) switchBlockers(merge gitx.LandPreflight) []string {
	checkout, err := s.preflightFor(gitx.LandCheckout)
	if err != nil {
		return nil
	}
	merged := map[string]bool{}
	for _, blocker := range merge.StaleChange {
		merged[blocker.Path] = true
	}
	for _, blocker := range merge.DirtyConflicts {
		merged[blocker.Path] = true
	}
	var paths []string
	for _, blocker := range checkout.StaleChange {
		if !merged[blocker.Path] {
			paths = append(paths, blocker.Path)
		}
	}
	for _, blocker := range checkout.DirtyConflicts {
		if !merged[blocker.Path] {
			paths = append(paths, blocker.Path)
		}
	}
	return paths
}

// preflightView copies a git preflight into the screen's view model.
func (s *landSession) preflightView(preflight gitx.LandPreflight) tui.LandPreflight {
	return tui.LandPreflight{
		CurrentBranch:  preflight.CurrentBranch,
		Branch:         preflight.Branch,
		FastForward:    preflight.FastForward,
		SafeBackups:    blockerPaths(preflight.SafeBackups),
		StaleChange:    blockerPaths(preflight.StaleChange),
		DirtyConflicts: blockerPaths(preflight.DirtyConflicts),
		UnrelatedDirty: preflight.UnrelatedDirty,
		BackupDir: filepath.ToSlash(filepath.Join(
			".good-vibes", "runs", s.run.ID, "main-backup",
		)),
	}
}

// grouping is the commit grouping the branch currently holds.
func (s *landSession) grouping() string {
	if s.run.CommitPer != "" {
		return s.run.CommitPer
	}
	return orchestrate.PerTask
}

// commits counts the commits the branch will hold at the current grouping.
func (s *landSession) commits() int {
	plans, err := orchestrate.CommitPlans(s.run, s.grouping())
	if err != nil {
		return 0
	}
	return len(plans)
}

// canCycle reports whether the screen may replay the branch with a new
// grouping. Real-commit runs keep their signatures and are not replayed.
func (s *landSession) canCycle() bool {
	if s.cfg.Implement.Commit == config.CommitUnsigned ||
		s.cfg.Implement.Commit == config.CommitSign {
		return false
	}
	return len(s.run.Checkpoints) > 0
}

// canSign reports whether the screen may replay the branch with signed
// commits. A run that already signs its commits has nothing to offer, and a
// run without checkpoints has no trees to replay.
func (s *landSession) canSign() bool {
	if s.cfg.Implement.Commit == config.CommitSign {
		return false
	}
	return len(s.run.Checkpoints) > 0
}

// canOpenPR reports whether the landing screen can push the branch and open a PR.
func (s *landSession) canOpenPR() bool {
	if s.run == nil || strings.TrimSpace(s.run.Branch) == "" {
		return false
	}
	return s.cfg.Publish.Provider != "" || s.c.app.PublishProvider != nil
}

// prLabel formats the Open PR row label for the ready view.
func (s *landSession) prLabel(preflight gitx.LandPreflight) string {
	if s.run.PR != nil && s.run.PR.Number > 0 {
		return fmt.Sprintf("Update PR #%d", s.run.PR.Number)
	}
	base := s.prBaseLabel(preflight)
	if s.cfg.Publish.Draft {
		return "Open draft PR against " + base
	}
	return "Open PR against " + base
}

// prBaseLabel resolves the display base branch for the Open PR label without
// making network calls.
func (s *landSession) prBaseLabel(preflight gitx.LandPreflight) string {
	candidates, _ := buildPublishCandidates(
		change.NewStore(s.cfg.ChangesDir(s.dir)),
		[]*orchestrate.Run{s.run},
	)
	base, err := publish.ResolveBaseLocal(
		s.repo,
		candidates[0],
		publish.PlanOptions{
			ConfigBase:    s.cfg.Publish.Base,
			Remote:        resolvePublishRemote(s.cfg.Publish, ""),
			BranchForSlug: branchForSlugLookup(s.dir),
		},
		preflight.CurrentBranch,
	)
	if err != nil {
		if preflight.CurrentBranch != "" {
			return preflight.CurrentBranch
		}
		return "main"
	}
	return base
}

// openPR pushes the run branch and opens or updates its pull request.
func (s *landSession) openPR() (tui.LandPRResult, error) {
	res, err := s.c.publishSingleRun(context.Background(), s.dir, s.cfg, s.run)
	if err != nil {
		return tui.LandPRResult{}, err
	}
	s.prOpened = true
	if res != nil && len(res.Items) > 0 && res.Items[0].PR != nil {
		pr := res.Items[0].PR
		return tui.LandPRResult{
			Number: pr.Number,
			URL:    pr.URL,
			Base:   pr.Base,
		}, nil
	}
	return tui.LandPRResult{}, nil
}

// branchPRLabel formats the post-merge Open PR row: the branch the merge
// landed on, and the branch its PR targets.
func (s *landSession) branchPRLabel(preflight gitx.LandPreflight) string {
	current := preflight.CurrentBranch
	candidates, _ := buildPublishCandidates(
		change.NewStore(s.cfg.ChangesDir(s.dir)),
		[]*orchestrate.Run{s.run},
	)
	candidates[0].Branch = current
	candidates[0].BaseBranch = ""
	base, err := publish.ResolveBaseLocal(
		s.repo,
		candidates[0],
		publish.PlanOptions{
			ConfigBase:    s.cfg.Publish.Base,
			Remote:        resolvePublishRemote(s.cfg.Publish, ""),
			BranchForSlug: branchForSlugLookup(s.dir),
		},
		"",
	)
	if err != nil || base == "" {
		base = "main"
	}
	verb := "Open PR"
	if s.cfg.Publish.Draft {
		verb = "Open draft PR"
	}
	return fmt.Sprintf("%s for %s against %s", verb, current, base)
}

// openBranchPR pushes the branch the merge landed on and opens or updates its
// pull request.
func (s *landSession) openBranchPR() (tui.LandPRResult, error) {
	branch, err := s.repo.CurrentBranch()
	if err != nil {
		return tui.LandPRResult{}, err
	}
	res, err := s.c.publishCurrentBranch(
		context.Background(), s.dir, s.cfg, s.run, branch, currentBranchOptions{},
	)
	if err != nil {
		return tui.LandPRResult{}, err
	}
	s.prOpened = true
	if res != nil && len(res.Items) > 0 && res.Items[0].PR != nil {
		pr := res.Items[0].PR
		return tui.LandPRResult{Number: pr.Number, URL: pr.URL, Base: pr.Base}, nil
	}
	return tui.LandPRResult{}, nil
}

// sign replays the branch with signed commits and reports its commit count.
// Removing the worktree first keeps it from locking the branch, and the
// signature state survives a later grouping change through cycle.
func (s *landSession) sign(grouping string) (int, error) {
	result, err := orchestrate.NewStore(s.dir).Materialize(
		s.repo,
		s.run,
		orchestrate.MaterializeOptions{
			Per:            grouping,
			Sign:           true,
			RemoveWorktree: true,
		},
	)
	if err != nil {
		return 0, err
	}
	s.signed = true
	writef(
		s.c.app.Stdout,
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
func (s *landSession) cycle(grouping string) (int, error) {
	result, err := orchestrate.NewStore(s.dir).Materialize(
		s.repo,
		s.run,
		orchestrate.MaterializeOptions{
			Per:            grouping,
			Sign:           s.signed,
			RemoveWorktree: true,
		},
	)
	if err != nil {
		return 0, err
	}
	writef(
		s.c.app.Stdout,
		"replayed %s at %s (%d %s commit(s))\n",
		s.run.Branch,
		shortHash(result.Head),
		result.Commits,
		result.Per,
	)
	return result.Commits, nil
}

// printDone names the next step after a landing.
func (s *landSession) printDone() {
	if !s.landed {
		return
	}
	if s.run.Close.Closed() {
		s.c.finishAutoClosedLanding(s.dir, s.cfg, s.run)
	} else {
		writef(s.c.app.Stdout, "%s\n", closing.NextStep(
			closing.Tree{Dir: s.dir, Config: s.cfg}, s.run.Slug, s.run.Close,
		))
	}
	if s.pending == landMerge && !s.prOpened && s.canOpenPR() {
		s.c.printBranchPRHint(s.run)
	}
}

// finishAutoClosedLanding cleans up run refs and branches after an auto-closed
// run lands and prints the ADR it wrote.
func (c *command) finishAutoClosedLanding(dir string, cfg config.Config, run *orchestrate.Run) {
	if !run.Close.Closed() {
		return
	}
	if err := c.cleanupRun(dir, cfg.Change.BranchPrefix, run.Slug); err != nil {
		writef(c.app.Stderr, "warning: clean up %s: %v\n", run.Slug, err)
	}
	writef(c.app.Stdout, "%s\n", closing.NextStep(
		closing.Tree{Dir: dir, Config: cfg}, run.Slug, run.Close,
	))
}

// pruneEmptyDirs removes empty directories inside dir bottom-up, including dir
// itself when empty.
func pruneEmptyDirs(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if entry.IsDir() {
			pruneEmptyDirs(filepath.Join(dir, entry.Name()))
		}
	}
	_ = os.Remove(dir)
}

// actionForMode maps a landing mode to its screen action.
func actionForMode(mode string) tui.LandAction {
	if mode == landCheckout {
		return tui.LandSwitch
	}
	return tui.LandMerge
}

// conflictFiles describes the paths a merge could not combine.
func conflictFiles(paths []string) []tui.LandFile {
	files := make([]tui.LandFile, 0, len(paths))
	for _, path := range paths {
		files = append(files, tui.LandFile{Path: path, Reason: "conflicts with the current branch"})
	}
	return files
}

// replayForLanding writes the run branch from its checkpoints. A run that
// already wrote real commits, or whose worktree is gone, has nothing to replay.
func (c *command) replayForLanding(dir string, cfg config.Config, run *orchestrate.Run) error {
	if run == nil || run.Status != orchestrate.Done {
		return nil
	}
	commitMode := cfg.Implement.Commit
	if commitMode == config.CommitUnsigned || commitMode == config.CommitSign {
		return nil
	}
	if !isDir(run.Worktree) {
		return nil
	}
	repo := gitx.New(dir)
	if !repo.IsRepo() {
		return fmt.Errorf("not a git repository: %s", dir)
	}
	result, err := orchestrate.NewStore(dir).Materialize(
		repo,
		run,
		orchestrate.MaterializeOptions{RemoveWorktree: true},
	)
	if err != nil {
		return err
	}
	writef(
		c.app.Stdout,
		"committed %s at %s (%d %s commit(s), unsigned)\n",
		run.Branch,
		shortHash(result.Head),
		result.Commits,
		result.Per,
	)
	return nil
}

// printLandCommand tells a person how to land the run later, or publish it as
// a pull request. The pr command opens the pull request, or pushes new commits
// and refreshes the description of the one already open.
func (c *command) printLandCommand(run *orchestrate.Run) {
	prNote := "push the branch and open a PR"
	if run.PR != nil {
		prNote = fmt.Sprintf("push new commits and update the description of PR #%d", run.PR.Number)
	}
	tui.RenderNextSteps(c.app.Stdout,
		tui.NextStep{
			Label:   "land",
			Command: fmt.Sprintf("good-vibes commit %s --merge", run.Slug),
			Note:    "merge the branch into this checkout",
		},
		tui.NextStep{
			Label:   "pr",
			Command: "good-vibes pr " + run.Slug,
			Note:    prNote,
		},
	)
}

// askLand prompts for a merge, checkout, or later on a terminal. EOF and an
// empty answer both mean later.
func (c *command) askLand(branch string) (string, error) {
	reader := bufio.NewReader(c.app.Stdin)
	for {
		writef(c.app.Stdout, "Land %s? [m]erge / [c]heckout / [l]ater ", branch)
		line, err := reader.ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return "", fmt.Errorf("read landing choice: %w", err)
		}
		switch strings.ToLower(strings.TrimSpace(line)) {
		case "m", "merge":
			return "m", nil
		case "c", "checkout":
			return "c", nil
		case "l", "later", "":
			return "l", nil
		}
		writef(c.app.Stdout, "enter m, c, or l\n")
		if errors.Is(err, io.EOF) {
			return "l", nil
		}
	}
}

// moveFile moves src to dst, making dst's folders first.
func moveFile(src, dst string) error {
	if err := fsx.MkdirAll(filepath.Dir(dst)); err != nil {
		return err
	}
	if err := os.Remove(dst); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return os.Rename(src, dst)
}
