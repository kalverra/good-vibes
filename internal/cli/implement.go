package cli

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/harness"
	"github.com/kalverra/good-vibes/internal/implement"
	"github.com/kalverra/good-vibes/internal/orchestrate"
)

func (c *command) implementCmd() *cobra.Command {
	var harnessName string
	var printPrompt bool
	var modeName string
	var resume bool
	var runID string
	cmd := &cobra.Command{
		Use:   "implement <slug>",
		Short: "Start one interactive session or an orchestrated run",
		Long: "With no mode, builds a prompt from the design, the latest handoff, and\n" +
			"the next phase, then starts the selected harness interactively. --print\n" +
			"writes the prompt and changes nothing.\n\n" +
			"With --mode, or when implement.mode is set, runs the worker and reviewer\n" +
			"loop in a worktree. --resume continues a stopped run; --run <id> picks\n" +
			"which one.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			loaded, dir, err := c.load()
			if err != nil {
				return err
			}
			if runID != "" && modeName != "" {
				return errors.New("--run continues a run; leave --mode off")
			}
			slug := args[0]
			selected := modeName
			if selected == "" {
				selected = loaded.Config.Implement.Mode
			}
			if runID != "" {
				resume = true
			}
			if selected != "" || resume {
				return c.runOrchestrated(
					cmd,
					loaded.Config,
					dir,
					slug,
					selected,
					harnessName,
					resume,
					runID,
					printPrompt,
				)
			}
			if run, ok, err := orchestrate.NewStore(dir).Unfinished(slug); err != nil {
				return err
			} else if ok {
				return fmt.Errorf(
					"run %s is unfinished for %q; use --run %s to continue it or finish it first",
					run.ID,
					slug,
					run.ID,
				)
			}

			plan, err := implement.Prepare(c.store(loaded, dir), loaded.Config, slug, harnessName)
			if err != nil {
				return err
			}
			adapter, err := c.app.Harnesses(plan.Harness, harnessOptions(loaded.Config, plan.Harness))
			if err != nil {
				return err
			}
			if printPrompt {
				writef(c.app.Stdout, "%s\n", plan.Prompt)
				return nil
			}
			if err := plan.MarkStarted(); err != nil {
				return err
			}
			writef(c.app.Stdout, "implementing %s: %s with %s\n", plan.Change.Slug, plan.Phase.Name, plan.Harness)
			result, err := adapter.Run(cmd.Context(), harness.Request{
				Dir:         dir,
				Prompt:      plan.Prompt,
				Mode:        harness.Interactive,
				Permissions: harness.Edit,
				Stdin:       c.app.Stdin,
				Stdout:      c.app.Stdout,
				Stderr:      c.app.Stderr,
			})
			if err != nil {
				return err
			}
			if result.ExitCode != 0 {
				return fmt.Errorf("%s exited with code %d", plan.Harness, result.ExitCode)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&harnessName, "harness", "", "harness to start (default: default_harness)")
	cmd.Flags().BoolVar(&printPrompt, "print", false, "print the prompt instead of starting a session")
	cmd.Flags().StringVar(
		&modeName,
		"mode",
		"",
		"orchestrated mode: simple, balanced, intense, extreme, or a custom mode",
	)
	cmd.Flags().BoolVar(&resume, "resume", false, "continue the newest stopped run for the change")
	cmd.Flags().StringVar(&runID, "run", "", "continue this run id instead of the newest")
	return cmd
}

// runOrchestrated starts or resumes the worker and reviewer loop.
func (c *command) runOrchestrated(
	cmd *cobra.Command,
	cfg config.Config,
	dir, slug, mode, harnessName string,
	resume bool,
	runID string,
	printOnly bool,
) error {
	if printOnly {
		return c.printRunPlan(cfg, dir, slug, mode, resume, runID)
	}
	if harnessName != "" {
		cfg.Implement.WorkerHarness = harnessName
	}
	_, err := orchestrate.Start(cmd.Context(), orchestrate.Options{
		ProjectDir: dir,
		Config:     cfg,
		Slug:       slug,
		Mode:       mode,
		Resume:     resume,
		RunID:      runID,
		Harness:    c.app.Harnesses,
		Now:        c.app.Now,
		Environ:    c.app.Environ,
		Stdout:     c.app.Stdout,
		Stderr:     c.app.Stderr,
	})
	return err
}

// printRunPlan reports what a mode would do without creating a run.
func (c *command) printRunPlan(
	cfg config.Config,
	dir, slug, modeName string,
	resume bool,
	runID string,
) error {
	runs := orchestrate.NewStore(dir)
	if resume {
		var run *orchestrate.Run
		var err error
		if runID != "" {
			run, err = runs.Find(slug, runID)
		} else {
			run, err = runs.Latest(slug)
		}
		if err != nil {
			if errors.Is(err, orchestrate.ErrNoRun) {
				return fmt.Errorf("change %q has no run to resume", slug)
			}
			return err
		}
		if run.Status == orchestrate.Done {
			return fmt.Errorf("run %s for %q is done", run.ID, slug)
		}
		writef(c.app.Stdout, "resume %s: %s on %s, phase %d task %d round %d\n",
			run.ID, run.Mode, run.Branch, run.Phase, run.Task, run.Round)
		return nil
	}
	mode, err := orchestrate.ResolveMode(cfg, modeName)
	if err != nil {
		return err
	}
	_, _, _, todo, err := implement.Validate(change.NewStore(cfg.ChangesDir(dir)), cfg, slug)
	if err != nil {
		return err
	}
	writef(c.app.Stdout, "mode %s\n", mode.Name)
	writef(c.app.Stdout, "worker %s\n", mode.Worker)
	for i, reviewer := range mode.Reviewers {
		writef(c.app.Stdout, "reviewer %d %s\n", i+1, reviewer)
	}
	writef(c.app.Stdout, "max rounds %d\n", mode.MaxRounds)
	done, total := todo.Counts()
	writef(c.app.Stdout, "tasks %d/%d\n", done, total)
	if phase, task, ok := todo.Next(); ok {
		writef(c.app.Stdout, "next %s: %s\n", phase.Name, task.Text)
	}
	return nil
}

// changeForRun returns the store a command should read for a change: the
// run worktree when one is active, else the project.
func (c *command) changeForRun(
	cfg config.Config,
	dir string,
	ch *change.Change,
) (*change.Change, *orchestrate.Run) {
	run, ok, err := orchestrate.NewStore(dir).Unfinished(ch.Slug)
	if err != nil || !ok {
		return ch, nil
	}
	store := change.NewStore(cfg.ChangesDir(run.Worktree))
	inRun, err := store.Get(ch.Slug)
	if err != nil {
		return ch, run
	}
	return inRun, run
}
