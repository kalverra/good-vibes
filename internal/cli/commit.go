package cli

import (
	"errors"
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/gitx"
	"github.com/kalverra/good-vibes/internal/orchestrate"
)

func (c *command) commitCmd() *cobra.Command {
	var per string
	var sign, merge, checkout bool
	cmd := &cobra.Command{
		Use:   "commit <slug>",
		Short: "Turn run checkpoints into commits",
		Long: "Rebuilds the run branch from its base and the checkpoints written during the\n" +
			"run. Repeating with the same grouping leaves the same history. Signing\n" +
			"follows implement.commit, or --sign. --merge brings the branch into the\n" +
			"current checkout, and --checkout switches to the branch instead.",
		Example: `good-vibes commit rate-limit-api --per task
good-vibes commit rate-limit-api --per phase
good-vibes commit rate-limit-api --per squash --sign
good-vibes commit rate-limit-api --merge
good-vibes commit rate-limit-api --checkout`,
		Args: cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			return c.replayRun(args[0], per, sign, merge, checkout)
		},
	}
	cmd.Flags().StringVar(
		&per,
		"per",
		orchestrate.PerTask,
		"one commit per task, per phase, or squash the run",
	)
	cmd.Flags().BoolVar(&sign, "sign", false, "sign the commits")
	cmd.Flags().BoolVar(&merge, "merge", false, "merge the branch into the current checkout")
	cmd.Flags().BoolVar(&checkout, "checkout", false, "check out the branch in the main workspace")
	cmd.MarkFlagsMutuallyExclusive("merge", "checkout")
	return cmd
}

func (c *command) signCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "sign <slug>",
		Short:   "Sign a run's commits again",
		Long:    "Replays the run branch with the last grouping and signs every commit.",
		Example: "good-vibes sign rate-limit-api",
		Args:    cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			return c.replayRun(args[0], "", true, false, false)
		},
	}
	return cmd
}

// replayRun turns checkpoints into commits. An empty per keeps the grouping the
// last commit used, which is what sign needs.
func (c *command) replayRun(slug, per string, sign, merge, checkout bool) error {
	loaded, dir, err := c.load()
	if err != nil {
		return err
	}
	store := orchestrate.NewStore(dir)
	run, err := store.Latest(slug)
	if err != nil {
		if errors.Is(err, orchestrate.ErrNoRun) {
			return fmt.Errorf(
				"change %q has no run; checkpoints are written by `good-vibes implement --style orchestrated`",
				slug,
			)
		}
		return err
	}
	if run.Status == orchestrate.Running {
		return fmt.Errorf(
			"run %s for %q is still running; stop or finish it before committing",
			run.ID,
			slug,
		)
	}
	// A group in flight has not landed as checkpoints the replay can trust,
	// even when every lane merged: the combined verify may not have passed.
	if run.Group != nil {
		return fmt.Errorf(
			"run %s for %q is inside parallel group %q (%s); resume it with `good-vibes implement %s --run %s`",
			run.ID,
			slug,
			run.Group.Name,
			groupProgress(run.Group),
			slug,
			run.ID,
		)
	}
	if run.Gate != nil && run.Gate.Stage != orchestrate.GateStageApproved {
		// The run stopped inside the gate, so the replay is still allowed but
		// the person should know it was never approved.
		writef(c.app.Stderr, "warning: final gate has not approved this run\n")
	}
	if len(run.Checkpoints) == 0 {
		return fmt.Errorf("run %s has no checkpoints", run.ID)
	}
	if per == "" {
		per = run.CommitPer
	}
	if per == "" {
		per = orchestrate.PerTask
	}
	if !sign {
		sign = loaded.Config.Implement.Commit == config.CommitSign
	}
	plans, err := orchestrate.CommitPlans(run, per)
	if err != nil {
		return err
	}

	repo := gitx.New(dir)
	if !repo.IsRepo() {
		return fmt.Errorf("not a git repository: %s", dir)
	}
	removeWorktree := run.Status == orchestrate.Done || merge || checkout
	if removeWorktree {
		if err := c.removeWorktreeForReplay(repo, run); err != nil {
			return err
		}
	}
	head, err := repo.Replay(run.Branch, run.Base, plans, sign)
	if err != nil {
		return err
	}
	run.CommitPer = per
	if err := store.Save(run); err != nil {
		return err
	}

	kind := "unsigned"
	if sign {
		kind = "signed"
	}
	writef(
		c.app.Stdout,
		"committed %s at %s (%d %s commit(s), %s)\n",
		run.Branch,
		shortHash(head),
		len(plans),
		per,
		kind,
	)
	if merge || checkout {
		mode := landMerge
		if checkout {
			mode = landCheckout
		}
		interactive := isTerminalReader(c.app.Stdin) && isTerminal(c.app.Stdout)
		if c.canLandScreen(interactive) {
			if err := c.applyLandInteractive(dir, loaded.Config, run, mode, sign); err != nil {
				return err
			}
		} else if err := c.land(dir, loaded.Config.Change.BranchPrefix, run, mode); err != nil {
			return err
		}
	}
	return nil
}

// removeWorktreeForReplay removes a run's linked worktree before its branch is
// replayed. It refuses when the worktree holds edits the last checkpoint does
// not, so manual work is never discarded.
func (c *command) removeWorktreeForReplay(repo *gitx.Repo, run *orchestrate.Run) error {
	if run.Worktree == "" {
		return nil
	}
	info, err := os.Stat(run.Worktree)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("check worktree %s: %w", run.Worktree, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("worktree %s is not a directory", run.Worktree)
	}
	last := run.Checkpoints[len(run.Checkpoints)-1]
	current, err := (&gitx.Worktree{Dir: run.Worktree}).Tree()
	if err != nil {
		return fmt.Errorf("read worktree %s: %w", run.Worktree, err)
	}
	if last.Tree != "" && current != last.Tree {
		return fmt.Errorf(
			"worktree %s has changes the run did not checkpoint; commit or discard them before replaying",
			run.Worktree,
		)
	}
	return repo.RemoveWorktree(run.Worktree)
}

// shortHash shortens a commit hash for terminal output.
func shortHash(hash string) string {
	if len(hash) <= 7 {
		return hash
	}
	return hash[:7]
}

// groupProgress says why a group in flight is not ready to commit.
func groupProgress(group *orchestrate.GroupState) string {
	switch {
	case group.Integrating:
		return "still integrating"
	case group.Landed < len(group.Lanes):
		return fmt.Sprintf("%d lane(s) have not landed", len(group.Lanes)-group.Landed)
	default:
		return "the combined verify has not passed"
	}
}
