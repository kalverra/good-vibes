package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/docs"
	"github.com/kalverra/good-vibes/internal/gitx"
	"github.com/kalverra/good-vibes/internal/orchestrate"
)

func (c *command) doneCmd() *cobra.Command {
	var force bool
	cmd := &cobra.Command{
		Use:   "done <slug>",
		Short: "Close a change and write its ADR",
		Long: "Writes docs/decisions/<slug>.md from the proposal and close-out, then\n" +
			"deletes the change folder. Refuses while tasks or reviews are unchecked,\n" +
			"the final gate is unapproved, or closeout.md is missing, unless --force is set.",
		Example: `good-vibes done rate-limit-api
good-vibes done rate-limit-api --force`,
		Args: cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			loaded, dir, err := c.load()
			if err != nil {
				return err
			}
			runStore := orchestrate.NewStore(dir)
			if run, ok, err := runStore.Unfinished(args[0]); err != nil {
				return err
			} else if ok {
				return fmt.Errorf(
					"run %s is unfinished for %q; finish it before closing the change",
					run.ID,
					args[0],
				)
			}
			if !force {
				switch run, err := runStore.Latest(args[0]); {
				case err == nil:
					if run.Gate != nil && run.Gate.Stage != orchestrate.GateStageApproved {
						return fmt.Errorf(
							"run %s for %q has not passed the final gate (stage: %s); resume with `good-vibes implement %s --run %s` or use --force",
							run.ID,
							args[0],
							run.Gate.Stage,
							args[0],
							run.ID,
						)
					}
				case !errors.Is(err, orchestrate.ErrNoRun):
					return err
				}
			}
			decisionsDir, ok := loaded.Config.DecisionsDir(dir)
			if !ok {
				return errors.New(`no "decision" doc type is configured; add [docs.types.decision] to good-vibes.toml`)
			}
			adrPath := filepath.Join(decisionsDir, args[0]+".md")
			tree := docs.NewTree(dir, loaded.Config.Docs)
			scan, err := tree.Scan()
			if err != nil {
				return err
			}
			adrID := change.ADRID(args[0])
			for _, doc := range scan.Docs {
				if doc.Meta.ID == adrID && doc.Path != adrPath {
					return fmt.Errorf("doc id %q is already used by %s; rename that doc's id", adrID, doc.Rel)
				}
			}
			result, err := c.store(loaded, dir).Done(args[0], change.DoneOptions{
				ADRPath: adrPath,
				Force:   force,
			})
			if err != nil {
				return err
			}
			writef(c.app.Stdout, "wrote    %s\n", relative(dir, result.ADRPath))
			writef(c.app.Stdout, "removed  %s\n", relative(dir, result.Removed))
			return c.cleanupRun(dir, loaded.Config.Change.BranchPrefix, args[0])
		},
	}
	cmd.Flags().BoolVar(&force, "force", false, "close without all tasks or a close-out; replace an existing ADR")
	return cmd
}

// cleanupRun removes a closed change's run worktree, leftover lane worktrees and
// branches, hidden checkpoint refs, and local run branch. A branch that is
// unmerged or currently checked out is left alone.
func (c *command) cleanupRun(dir, branchPrefix, slug string) error {
	repo := gitx.New(dir)
	if !repo.IsRepo() {
		return nil
	}
	worktreeDir := filepath.Join(dir, ".good-vibes", "worktrees", slug)
	branch := branchPrefix + slug
	if run, err := orchestrate.NewStore(dir).Latest(slug); err == nil {
		if run.Worktree != "" {
			worktreeDir = run.Worktree
		}
		if run.Branch != "" {
			branch = run.Branch
		}
	} else if !errors.Is(err, orchestrate.ErrNoRun) {
		return err
	}
	if _, err := os.Stat(worktreeDir); err == nil {
		if err := repo.RemoveWorktree(worktreeDir); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("check worktree %s: %w", worktreeDir, err)
	}
	if err := repo.RemoveLaneWorktrees(worktreeDir, branch); err != nil {
		return err
	}
	if _, err := repo.DeleteRefsWithPrefix("refs/good-vibes/" + slug + "/"); err != nil {
		return err
	}
	if _, err := repo.DeleteMergedBranch(branch); err != nil {
		return err
	}
	return nil
}
