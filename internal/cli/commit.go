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
	var sign bool
	cmd := &cobra.Command{
		Use:   "commit <slug>",
		Short: "Turn run checkpoints into commits",
		Long: "Rebuilds the run branch from its base and the checkpoints written during the\n" +
			"run. Repeating with the same grouping leaves the same history. Signing\n" +
			"follows implement.commit, or --sign.",
		Example: `good-vibes commit rate-limit-api --per task
good-vibes commit rate-limit-api --per phase
good-vibes commit rate-limit-api --per squash --sign`,
		Args: cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			return c.replayRun(args[0], per, sign)
		},
	}
	cmd.Flags().StringVar(
		&per,
		"per",
		orchestrate.PerTask,
		"one commit per task, per phase, or squash the run",
	)
	cmd.Flags().BoolVar(&sign, "sign", false, "sign the commits")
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
			return c.replayRun(args[0], "", true)
		},
	}
	return cmd
}

// replayRun turns checkpoints into commits. An empty per keeps the grouping the
// last commit used, which is what sign needs.
func (c *command) replayRun(slug, per string, sign bool) error {
	loaded, dir, err := c.load()
	if err != nil {
		return err
	}
	store := orchestrate.NewStore(dir)
	run, err := store.Latest(slug)
	if err != nil {
		if errors.Is(err, orchestrate.ErrNoRun) {
			return fmt.Errorf(
				"change %q has no run; checkpoints are written by `good-vibes implement --mode`",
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

	replayDir := dir
	if run.Worktree != "" {
		if info, statErr := os.Stat(run.Worktree); statErr == nil && info.IsDir() {
			replayDir = run.Worktree
		}
	}
	repo := gitx.New(replayDir)
	if !repo.IsRepo() {
		return fmt.Errorf("not a git repository: %s", replayDir)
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
	return nil
}

// shortHash shortens a commit hash for terminal output.
func shortHash(hash string) string {
	if len(hash) <= 7 {
		return hash
	}
	return hash[:7]
}
