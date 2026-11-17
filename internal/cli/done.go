package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/docs"
	"github.com/kalverra/good-vibes/internal/gitx"
	"github.com/kalverra/good-vibes/internal/orchestrate"
)

func (c *command) doneCmd() *cobra.Command {
	var force bool
	cmd := &cobra.Command{
		Use:   "done <slug>...",
		Short: "Close changes and write their ADRs",
		Long: "Writes docs/decisions/<slug>.md from each change's proposal and close-out,\n" +
			"then deletes its folder. Refuses while tasks or reviews are unchecked, the\n" +
			"final gate is unapproved, closeout.md is missing, or closeout.md is still a\n" +
			"draft, unless --force is set. With several slugs it checks every change before\n" +
			"it writes anything, then closes them in dependency order. If any change is not\n" +
			"ready, it closes none and names every problem by slug.",
		Example: `good-vibes done rate-limit-api
good-vibes done rate-limit-api audit-log --force`,
		Args: cobra.MinimumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			return c.done(args, force)
		},
	}
	cmd.Flags().
		BoolVar(&force, "force", false, "close without all tasks or a reviewed close-out; replace an existing ADR")
	return cmd
}

// done plans every change first, then closes them in dependency order. A batch
// that has any problem writes nothing and names each problem by slug.
func (c *command) done(args []string, force bool) error {
	loaded, dir, err := c.load()
	if err != nil {
		return err
	}
	decisionsDir, ok := loaded.Config.DecisionsDir(dir)
	if !ok {
		return errors.New(`no "decision" doc type is configured; add [docs.types.decision] to good-vibes.toml`)
	}
	checks, err := c.doneChecks(dir, decisionsDir, loaded.Config.Docs, force)
	if err != nil {
		return err
	}

	store := c.store(loaded, dir)
	adrPath := func(slug string) string { return filepath.Join(decisionsDir, slug+".md") }
	plans := make(map[string]*change.DonePlan, len(args))
	problems := make([]doneProblem, 0, len(args))
	seen := make(map[string]bool, len(args))
	for _, slug := range args {
		if seen[slug] {
			problems = append(
				problems,
				doneProblem{slug: slug, reason: fmt.Sprintf("change %q is listed twice; close it once", slug)},
			)
			continue
		}
		seen[slug] = true
		plan, err := store.PlanDone(slug, change.DoneOptions{
			ADRPath: adrPath(slug),
			Force:   force,
			Checks:  checks,
		})
		if err != nil {
			problems = append(problems, doneProblem{slug: slug, reason: err.Error()})
			continue
		}
		plans[slug] = plan
	}

	var order []string
	if len(problems) == 0 {
		order, err = change.OrderDone(store, args)
		if err != nil {
			// No order means no change in the batch can close, so every slug
			// carries the reason.
			for _, slug := range args {
				problems = append(problems, doneProblem{slug: slug, reason: err.Error()})
			}
		}
	}
	if len(problems) > 0 {
		if len(args) == 1 {
			return errors.New(problems[0].reason)
		}
		printDoneProblems(c.app.Stdout, problems, len(args))
		return ErrNothingClosed
	}

	closed := make([]string, 0, len(order))
	var cleanup []string
	if force {
		writef(c.app.Stdout, "forced: skipped %s\n", forcedSkips)
	}
	for i, slug := range order {
		result, err := plans[slug].Apply()
		if err != nil {
			return fmt.Errorf(
				"%w; closed: %s; not closed: %s",
				err,
				listOrNone(closed),
				listOrNone(order[i:]),
			)
		}
		writef(c.app.Stdout, "wrote    %s\n", relative(dir, result.ADRPath))
		writef(c.app.Stdout, "removed  %s\n", relative(dir, result.Removed))
		closed = append(closed, slug)
		if err := c.cleanupRun(dir, loaded.Config.Change.BranchPrefix, slug); err != nil {
			cleanup = append(cleanup, fmt.Sprintf("%s: %v", slug, err))
		}
	}
	if len(cleanup) > 0 {
		return fmt.Errorf(
			"closed %s, but cleanup failed:\n  %s",
			strings.Join(closed, ", "),
			strings.Join(cleanup, "\n  "),
		)
	}
	return nil
}

// forcedSkips names every check `--force` bypasses, so a forced close reports
// what did not run. The unfinished-run check and the ADR id clash still run.
const forcedSkips = "the unfinished-task, open-review, missing-close-out, " +
	"draft-close-out, final-gate, and existing-ADR checks"

// doneChecks builds the checks that need config, the docs tree, or a run store,
// which `change` cannot import. PlanDone runs them before it renders an ADR, so
// a batch runs every check before its first write.
func (c *command) doneChecks(
	dir, decisionsDir string,
	docTypes config.DocsConfig,
	force bool,
) ([]change.DoneCheck, error) {
	scan, err := docs.NewTree(dir, docTypes).Scan()
	if err != nil {
		return nil, err
	}
	runStore := orchestrate.NewStore(dir)
	adrPath := func(slug string) string { return filepath.Join(decisionsDir, slug+".md") }
	return []change.DoneCheck{
		func(ch *change.Change) error {
			run, ok, err := runStore.Unfinished(ch.Slug)
			if err != nil {
				return err
			}
			if ok {
				return fmt.Errorf(
					"run %s is unfinished for %q; finish it before closing the change",
					run.ID,
					ch.Slug,
				)
			}
			return nil
		},
		func(ch *change.Change) error {
			if force {
				return nil
			}
			run, err := runStore.Latest(ch.Slug)
			switch {
			case errors.Is(err, orchestrate.ErrNoRun):
				return nil
			case err != nil:
				return err
			case run.Gate != nil && run.Gate.Stage != orchestrate.GateStageApproved:
				return fmt.Errorf(
					"run %s for %q has not passed the final gate (stage: %s); resume with `good-vibes implement %s --run %s` or use --force",
					run.ID,
					ch.Slug,
					run.Gate.Stage,
					ch.Slug,
					run.ID,
				)
			}
			return nil
		},
		func(ch *change.Change) error {
			id := change.ADRID(ch.Slug)
			for _, doc := range scan.Docs {
				if doc.Meta.ID == id && doc.Path != adrPath(ch.Slug) {
					return fmt.Errorf("doc id %q is already used by %s; rename that doc's id", id, doc.Rel)
				}
			}
			return nil
		},
	}, nil
}

// doneProblem is one reason a `done` batch closed nothing.
type doneProblem struct {
	slug   string
	reason string
}

// printDoneProblems prints one block per slug, in the order the problems were
// found, then a summary line naming how many changes are not ready.
func printDoneProblems(w io.Writer, problems []doneProblem, total int) {
	order := make([]string, 0, len(problems))
	reasons := make(map[string][]string, len(problems))
	for _, problem := range problems {
		if _, ok := reasons[problem.slug]; !ok {
			order = append(order, problem.slug)
		}
		reasons[problem.slug] = append(reasons[problem.slug], problem.reason)
	}
	for _, slug := range order {
		writef(w, "%s:\n", slug)
		for _, reason := range reasons[slug] {
			writef(w, "  - %s\n", reason)
		}
	}
	writef(w, "%s\n", doneSummary(len(order), total))
}

// doneSummary reports a refused batch. The count is the changes that have a
// problem, not the problems.
func doneSummary(notReady, total int) string {
	noun := "changes"
	if total == 1 {
		noun = "change"
	}
	verb := "are"
	if notReady == 1 {
		verb = "is"
	}
	return fmt.Sprintf("nothing closed: %d of %d %s %s not ready", notReady, total, noun, verb)
}

// listOrNone renders a slug list for an error, or "none" when it is empty.
func listOrNone(slugs []string) string {
	if len(slugs) == 0 {
		return "none"
	}
	return strings.Join(slugs, ", ")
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
