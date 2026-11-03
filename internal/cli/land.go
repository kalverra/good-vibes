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

// land brings a run's branch into the main checkout. A merge first moves the
// run's own start copy of the change folder out of the way, then merges. It
// refuses before the merge when a main-tree file does not match the start copy
// or the branch, so a person's edits are never lost.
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
	case landMerge:
		if err := c.backupMainTreeCopy(dir, repo, run); err != nil {
			return err
		}
		conflicts, err := repo.MergeBranch(run.Branch)
		if len(conflicts) > 0 {
			return fmt.Errorf(
				"merge %s: conflicts in %s; the merge was aborted. "+
					"Land the branch with `good-vibes commit %s --checkout` instead",
				run.Branch,
				strings.Join(conflicts, ", "),
				run.Slug,
			)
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
		if err := repo.Checkout(run.Branch); err != nil {
			return err
		}
		writef(c.app.Stdout, "checked out %s\n", run.Branch)
	default:
		return fmt.Errorf("unknown landing mode %q", mode)
	}
	return nil
}

// backupMainTreeCopy moves main-tree files the merge would overwrite into the
// run folder. A file that matches the start copy or the branch is the run's
// own copy, so moving it is safe. Any other file is a person's edit, and the
// merge stops before it starts.
func (c *command) backupMainTreeCopy(dir string, repo *gitx.Repo, run *orchestrate.Run) error {
	blockers, err := repo.LandBlockers(run.Branch)
	if err != nil {
		return err
	}
	if len(blockers) == 0 {
		return nil
	}
	root, err := repo.Root()
	if err != nil {
		return err
	}

	var matched []gitx.LandBlocker
	var mismatched []string
	for _, blocker := range blockers {
		if matchesStartCopy(repo, run, blocker) {
			matched = append(matched, blocker)
		} else {
			mismatched = append(mismatched, blocker.Path)
		}
	}
	if len(mismatched) > 0 {
		return fmt.Errorf(
			"cannot merge %s: these files in the main checkout would be overwritten "+
				"and do not match the change copy or the branch:\n  %s\n"+
				"move or commit them first; your edits would be lost",
			run.Branch,
			strings.Join(mismatched, "\n  "),
		)
	}

	backupDir := filepath.Join(dir, ".good-vibes", "runs", run.ID, "main-backup")
	for _, blocker := range matched {
		src := filepath.Join(root, filepath.FromSlash(blocker.Path))
		dst := filepath.Join(backupDir, filepath.FromSlash(blocker.Path))
		if err := moveFile(src, dst); err != nil {
			return fmt.Errorf("back up %s: %w", blocker.Path, err)
		}
		if !blocker.Untracked {
			// A tracked file must go back to HEAD as well as leave the worktree,
			// so the merge sees a clean path.
			if err := repo.RestorePath(blocker.Path); err != nil {
				return err
			}
		}
	}
	writef(c.app.Stdout, "moved %d main-tree file(s) to %s\n", len(matched), backupDir)
	return nil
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
	switch mode := landMode(cfg, run); mode {
	case config.LandMerge:
		return c.landDoneRun(dir, cfg, run, landMerge)
	case config.LandCheckout:
		return c.landDoneRun(dir, cfg, run, landCheckout)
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
			return c.landDoneRun(dir, cfg, run, landMerge)
		case "c":
			return c.landDoneRun(dir, cfg, run, landCheckout)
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

// landDoneRun writes the branch if the run kept checkpoints instead of real
// commits, then merges or checks it out.
func (c *command) landDoneRun(
	dir string,
	cfg config.Config,
	run *orchestrate.Run,
	mode string,
) error {
	if err := c.replayForLanding(dir, cfg, run); err != nil {
		return err
	}
	return c.land(dir, run, mode)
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

// matchesStartCopy reports whether a main-tree file is the run's own copy: its
// hash equals the start-copy hash or the blob the branch brings.
func matchesStartCopy(repo *gitx.Repo, run *orchestrate.Run, blocker gitx.LandBlocker) bool {
	if copied, ok := run.ChangeCopy[blocker.Path]; ok && copied == blocker.Hash {
		return true
	}
	hash, ok, err := repo.BlobAt(run.Branch, blocker.Path)
	return err == nil && ok && hash == blocker.Hash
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
