package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/gitx"
	"github.com/kalverra/good-vibes/internal/orchestrate"
)

// Landing modes. A run lands by merging its branch into the current checkout
// or by checking the branch out.
const (
	landMerge    = config.LandMerge
	landCheckout = config.LandCheckout
)

// land brings a run's branch into the main checkout. A merge or checkout first
// moves the run's own start copy of the change folder out of the way, then
// lands. When a person's edits block the landing, a terminal offers to back up
// stale change files or stash conflicting code files, so the edits are never
// lost.
func (c *command) land(dir string, run *orchestrate.Run, mode string) error {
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

	preflight, err := repo.InspectLanding(run.Branch, changePrefix(run.Slug), run.ChangeCopy)
	if err != nil {
		return err
	}
	overwriteStale, err := c.confirmOverwriteStale(dir, run, preflight)
	if err != nil {
		return err
	}
	stashed, err := c.stashConflicts(repo, run, preflight)
	if err != nil {
		return err
	}
	if err := c.backupMainTreeCopy(dir, repo, run, overwriteStale); err != nil {
		if stashed {
			c.popLandingStash(repo, run, false)
		}
		return err
	}

	landErr := c.applyLandMode(repo, run, mode)
	var conflict *mergeConflictError
	if errors.As(landErr, &conflict) && c.canAsk() {
		ok, askErr := c.ask(fmt.Sprintf(
			"Merging %s into %s had conflicts in %s. Switch to %s instead?",
			run.Branch,
			conflict.current,
			strings.Join(conflict.paths, ", "),
			run.Branch,
		))
		switch {
		case askErr != nil:
			landErr = askErr
		case ok:
			landErr = c.checkoutRunBranch(repo, run)
		}
	}
	if stashed {
		c.popLandingStash(repo, run, true)
	}
	return landErr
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

// confirmOverwriteStale asks whether to back up and overwrite stale change
// files. Without a terminal the caller cannot answer, so landing refuses and
// names the files.
func (c *command) confirmOverwriteStale(
	dir string,
	run *orchestrate.Run,
	preflight gitx.LandPreflight,
) (bool, error) {
	if len(preflight.StaleChange) == 0 {
		return false, nil
	}
	if !c.canAsk() {
		return false, dirtyTreeError(run.Branch, preflight)
	}
	ok, err := c.ask(fmt.Sprintf(
		"Overwrite %d stale file(s) in %s/ (backed up to %s) and retry?",
		len(preflight.StaleChange),
		changePrefix(run.Slug),
		mainBackupDir(dir, run),
	))
	if err != nil {
		return false, err
	}
	if !ok {
		return false, dirtyTreeError(run.Branch, preflight)
	}
	return true, nil
}

// stashConflicts sets aside local edits to code files the branch touches. The
// caller lands the branch, then pops the stash. Without a terminal it refuses
// instead of touching a person's work.
func (c *command) stashConflicts(
	repo *gitx.Repo,
	run *orchestrate.Run,
	preflight gitx.LandPreflight,
) (bool, error) {
	if len(preflight.DirtyConflicts) == 0 {
		return false, nil
	}
	if !c.canAsk() {
		return false, dirtyTreeError(run.Branch, preflight)
	}
	ok, err := c.ask(fmt.Sprintf(
		"Stash %d conflicting local file(s), land %s, and pop the stash?",
		len(preflight.DirtyConflicts),
		run.Branch,
	))
	if err != nil {
		return false, err
	}
	if !ok {
		return false, dirtyTreeError(run.Branch, preflight)
	}
	if err := repo.StashPaths("good-vibes land "+run.Branch, blockerPaths(preflight.DirtyConflicts)); err != nil {
		return false, err
	}
	return true, nil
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
) error {
	preflight, err := repo.InspectLanding(run.Branch, changePrefix(run.Slug), run.ChangeCopy)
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
	return c.backupBlockers(dir, repo, run, moved)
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

// landMode returns the landing choice a run ends with. A saved choice wins;
// an older run falls back to config, and an unset config asks.
func landMode(cfg config.Config, run *orchestrate.Run) string {
	if run != nil && run.Settings.Land != "" {
		return run.Settings.Land
	}
	if cfg.Implement.Final.Land != "" {
		return cfg.Implement.Final.Land
	}
	return config.LandAsk
}

// applyLand lands a done run the way its settings ask. It never lands a
// stopped run: a person resumes or commits that one.
func (c *command) applyLand(dir string, cfg config.Config, run *orchestrate.Run, interactive bool) error {
	if run == nil || run.Status != orchestrate.Done {
		return nil
	}
	// Replay before asking, so the branch holds real commits and no linked
	// worktree keeps it locked even when the person keeps it for later.
	if err := c.replayForLanding(dir, cfg, run); err != nil {
		return err
	}
	switch mode := landMode(cfg, run); mode {
	case config.LandMerge:
		return c.land(dir, run, landMerge)
	case config.LandCheckout:
		return c.land(dir, run, landCheckout)
	case config.LandAsk:
		if !interactive {
			c.printLandCommand(run.Slug)
			return nil
		}
		choice, err := c.askLand(run.Branch)
		if err != nil {
			return err
		}
		switch choice {
		case "m":
			return c.land(dir, run, landMerge)
		case "c":
			return c.land(dir, run, landCheckout)
		default:
			c.printLandCommand(run.Slug)
			return nil
		}
	case config.LandNone:
		c.printLandCommand(run.Slug)
		return nil
	default:
		return fmt.Errorf(
			"implement.final.land must be %s, %s, %s, or %s, got %q",
			config.LandAsk,
			config.LandMerge,
			config.LandCheckout,
			config.LandNone,
			mode,
		)
	}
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
	per := run.CommitPer
	if per == "" {
		per = orchestrate.PerTask
	}
	plans, err := orchestrate.CommitPlans(run, per)
	if err != nil {
		return err
	}
	repo := gitx.New(dir)
	if !repo.IsRepo() {
		return fmt.Errorf("not a git repository: %s", dir)
	}
	if err := c.removeWorktreeForReplay(repo, run); err != nil {
		return err
	}
	head, err := repo.Replay(run.Branch, run.Base, plans, false)
	if err != nil {
		return err
	}
	run.CommitPer = per
	if err := orchestrate.NewStore(dir).Save(run); err != nil {
		return err
	}
	writef(
		c.app.Stdout,
		"committed %s at %s (%d %s commit(s), unsigned)\n",
		run.Branch,
		shortHash(head),
		len(plans),
		per,
	)
	return nil
}

// printLandCommand tells a person how to land the run later.
func (c *command) printLandCommand(slug string) {
	writef(c.app.Stdout, "land: good-vibes commit %s --merge\n", slug)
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
