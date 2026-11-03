package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/harness"
	"github.com/kalverra/good-vibes/internal/implement"
	"github.com/kalverra/good-vibes/internal/orchestrate"
	"github.com/kalverra/good-vibes/internal/tui"
)

// implementFlags collects the flags shared by the interactive and orchestrated
// paths.
type implementFlags struct {
	harness     string
	mode        string
	worker      string
	reviewers   []string
	noReviewers bool
	ui          string
	noPick      bool
	pickPhases  bool
	print       bool
	resume      bool
	runID       string
}

func (c *command) implementCmd() *cobra.Command {
	var flags implementFlags
	cmd := &cobra.Command{
		Use:   "implement <slug>",
		Short: "Start a session or an orchestrated run",
		Long: "On a terminal, opens a start screen first: the plan, then the run style. Choose one interactive\n" +
			"session or an orchestrated mode. A mode lists every phase, and you can edit each phase's worker and\n" +
			"reviewers before it starts. Confirming saves the roster; phase boundaries follow it. Use --pick-phases\n" +
			"to ask at each boundary instead. --print writes the prompt or run plan and changes nothing.\n\n" +
			"With --mode or implement.mode, the screen opens on that orchestrated mode: a worker and\n" +
			"reviewer loop in a worktree, then a live dashboard.",
		Example: `# One interactive session for the next phase
good-vibes implement rate-limit-api

# An orchestrated run with explicit agents
good-vibes implement rate-limit-api --mode balanced \
  --worker claude@claude-opus-5-5 \
  --reviewer codex:high --reviewer claude:high

# Ask for agents at every phase boundary instead of following the roster
good-vibes implement rate-limit-api --mode balanced --pick-phases

# Resume a stopped run without pickers
good-vibes implement rate-limit-api --resume --no-pick

# Show the mode and roles without starting a run
good-vibes implement rate-limit-api --mode intense --print`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			loaded, dir, err := c.load()
			if err != nil {
				return err
			}
			if flags.runID != "" && flags.mode != "" {
				return errors.New("--run continues a run; leave --mode off")
			}
			slug := args[0]
			selected := flags.mode
			if selected == "" {
				selected = loaded.Config.Implement.Mode
			}
			if flags.runID != "" {
				flags.resume = true
			}
			if flags.resume && (flags.worker != "" || len(flags.reviewers) > 0 || flags.noReviewers) {
				return errors.New(
					"--worker and --reviewer apply to a new run; change agents in the resume preview or at the phase prompt",
				)
			}
			store := c.store(loaded, dir)
			if flags.print {
				if selected != "" || flags.resume {
					return c.printRunPlan(loaded.Config, dir, slug, selected, flags)
				}
				if hasOrchestratedFlags(flags) {
					return errors.New(
						"--worker, --reviewer, --no-reviewers, --ui, and --pick-phases need an orchestrated mode",
					)
				}
				return c.printPrompt(store, loaded.Config, slug, flags)
			}
			if flags.resume {
				selection, err := c.chooseResume(cmd.Context(), loaded.Config, dir, slug, store, flags)
				if err != nil {
					if errors.Is(err, tui.ErrCanceled) {
						writef(c.app.Stdout, "canceled\n")
						return nil
					}
					return err
				}
				return c.runOrchestrated(cmd, loaded.Config, dir, slug, selection.Style, selection, flags)
			}
			if selected == "" && hasOrchestratedFlags(flags) {
				return errors.New(
					"--worker, --reviewer, --no-reviewers, --ui, and --pick-phases need an orchestrated mode",
				)
			}
			if run, ok, err := orchestrate.NewStore(dir).Unfinished(slug); err != nil {
				return err
			} else if ok {
				return fmt.Errorf(
					"run %s is unfinished for %q; continue it with `good-vibes implement %s --run %s` or finish it first",
					run.ID,
					slug,
					slug,
					run.ID,
				)
			}

			brief, err := implement.Inspect(store, loaded.Config, slug)
			if err != nil {
				return err
			}
			selection, err := c.chooseStart(cmd.Context(), loaded.Config, slug, brief, selected, flags)
			if err != nil {
				if errors.Is(err, tui.ErrCanceled) {
					writef(c.app.Stdout, "canceled\n")
					return nil
				}
				return err
			}
			if selection.Style == tui.StyleSingle {
				return c.runSingle(cmd.Context(), store, loaded.Config, dir, slug, selection.Roles.Worker)
			}
			return c.runOrchestrated(cmd, loaded.Config, dir, slug, selection.Style, selection, flags)
		},
	}
	cmd.Flags().StringVar(&flags.harness, "harness", "", "harness to start (default: default_harness)")
	cmd.Flags().BoolVar(&flags.print, "print", false, "print the plan or prompt instead of starting")
	cmd.Flags().StringVar(
		&flags.mode,
		"mode",
		"",
		"orchestrated mode: simple, balanced, intense, extreme, or a custom mode",
	)
	cmd.Flags().StringVar(
		&flags.worker,
		"worker",
		"",
		"worker agent: harness, harness:tier, or harness@model",
	)
	cmd.Flags().StringArrayVar(
		&flags.reviewers,
		"reviewer",
		nil,
		"reviewer agent (repeatable): harness, harness:tier, or harness@model",
	)
	cmd.Flags().BoolVar(&flags.noReviewers, "no-reviewers", false, "run without reviewers")
	cmd.Flags().StringVar(
		&flags.ui,
		"ui",
		"",
		"run display: auto, dashboard, or plain (default: implement.ui)",
	)
	cmd.Flags().BoolVar(&flags.noPick, "no-pick", false, "skip the start screen and per-phase agent pickers")
	cmd.Flags().BoolVar(
		&flags.pickPhases,
		"pick-phases",
		false,
		"ask for agents at each phase boundary instead of following the saved roster",
	)
	cmd.Flags().BoolVar(&flags.resume, "resume", false, "continue the newest stopped run for the change")
	cmd.Flags().StringVar(&flags.runID, "run", "", "continue this run id instead of the newest")
	return cmd
}

// hasOrchestratedFlags reports whether a flag only makes sense for a run.
func hasOrchestratedFlags(flags implementFlags) bool {
	return flags.worker != "" || len(flags.reviewers) > 0 || flags.noReviewers || flags.ui != "" ||
		flags.pickPhases
}

// wantsPhasePicker reports whether the run should ask for agents at each phase
// boundary. A saved roster is followed silently unless --pick-phases asks for
// the picker. An explicit lineup or --no-pick turns it off.
func wantsPhasePicker(flags implementFlags, roster []orchestrate.PhaseLineup, interactive bool) bool {
	return interactive &&
		!flags.noPick &&
		flags.worker == "" && len(flags.reviewers) == 0 && !flags.noReviewers &&
		(flags.pickPhases || len(roster) == 0)
}

// chooseStart builds the style choices and opens the start screen when the
// streams allow it. Otherwise it returns the selection the flags imply.
func (c *command) chooseStart(
	ctx context.Context,
	cfg config.Config,
	slug string,
	brief *implement.Brief,
	selected string,
	flags implementFlags,
) (*tui.Selection, error) {
	interactive := isTerminalReader(c.app.Stdin) && isTerminal(c.app.Stdout)
	if flags.noPick || (!interactive && c.app.Preview == nil) {
		selection, err := defaultSelection(cfg, selected, flags)
		if err != nil {
			return nil, err
		}
		return &selection, nil
	}
	styles, initial, err := startChoices(cfg, selected, flags)
	if err != nil {
		return nil, err
	}
	catalog, refresh := c.catalogFor(cfg)
	opts := tui.PickOptions{
		Catalog:   catalog,
		Refresh:   refresh,
		Initial:   initial.Roles,
		Change:    slug,
		Mode:      initial.Style,
		Style:     initial.Style,
		MaxRounds: initial.Roles.MaxRounds,
		Brief:     brief,
		Styles:    styles,
		Stdin:     c.app.Stdin,
		Stdout:    c.app.Stdout,
	}
	return c.openPreview(ctx, opts)
}

// chooseResume builds the resume selection and opens the screen when the
// streams allow it.
func (c *command) chooseResume(
	ctx context.Context,
	cfg config.Config,
	dir, slug string,
	mainStore *change.Store,
	flags implementFlags,
) (*tui.Selection, error) {
	runs := orchestrate.NewStore(dir)
	var run *orchestrate.Run
	var err error
	if flags.runID != "" {
		run, err = runs.Find(slug, flags.runID)
	} else {
		run, err = runs.Latest(slug)
	}
	if err != nil {
		if errors.Is(err, orchestrate.ErrNoRun) {
			return nil, fmt.Errorf("change %q has no run to resume", slug)
		}
		return nil, err
	}
	if run.Status == orchestrate.Done {
		return nil, fmt.Errorf("run %s for %q is done", run.ID, slug)
	}
	if run.Worktree == "" {
		return nil, fmt.Errorf("run %s has no worktree; it cannot resume", run.ID)
	}
	if flags.harness != "" && run.Roles == nil {
		cfg.Implement.WorkerHarness = flags.harness
	}
	mode, err := orchestrate.ResolveMode(cfg, run.Mode)
	if err != nil {
		return nil, err
	}
	roles := mode.Roles
	if run.Roles != nil {
		roles = *run.Roles
		roles.Reviewers = append([]orchestrate.Role(nil), run.Roles.Reviewers...)
		if roles.MaxRounds < 1 {
			roles.MaxRounds = mode.MaxRounds
		}
	}
	selection := tui.Selection{
		Style:  run.Mode,
		Roles:  roles,
		Roster: orchestrate.CloneLineups(run.Roster),
	}
	interactive := isTerminalReader(c.app.Stdin) && isTerminal(c.app.Stdout)
	if flags.noPick || (!interactive && c.app.Preview == nil) {
		return &selection, nil
	}

	store := change.NewStore(cfg.ChangesDir(run.Worktree))
	if _, err := os.Stat(cfg.ChangesDir(run.Worktree)); err != nil {
		store = mainStore
	}
	brief, err := implement.Inspect(store, cfg, slug)
	if err != nil {
		return nil, err
	}
	brief.Focus(run.Phase, run.Task)
	catalog, refresh := c.catalogFor(cfg)
	return c.openPreview(ctx, tui.PickOptions{
		Catalog:   catalog,
		Refresh:   refresh,
		Initial:   roles,
		Roster:    orchestrate.CloneLineups(run.Roster),
		Change:    slug,
		Mode:      run.Mode,
		Style:     run.Mode,
		MaxRounds: mode.MaxRounds,
		Brief:     brief,
		Styles:    []tui.StyleChoice{{Name: run.Mode, Label: run.Mode, Roles: roles}},
		Resume: &tui.ResumeInfo{
			ID:         run.ID,
			Phase:      run.Phase,
			Task:       run.Task,
			Round:      run.Round,
			StopReason: run.StopReason,
		},
		Stdin:  c.app.Stdin,
		Stdout: c.app.Stdout,
	})
}

// openPreview shows the screen through the injected hook or Bubble Tea.
func (c *command) openPreview(ctx context.Context, opts tui.PickOptions) (*tui.Selection, error) {
	if c.app.Preview != nil {
		selection, err := c.app.Preview(ctx, opts)
		if err != nil {
			return nil, err
		}
		if selection == nil {
			return nil, tui.ErrCanceled
		}
		return selection, nil
	}
	return tui.Pick(ctx, opts)
}

// defaultSelection is the path the flags imply when the start screen is
// skipped. It resolves only the chosen style, not every mode.
func defaultSelection(
	cfg config.Config,
	selected string,
	flags implementFlags,
) (tui.Selection, error) {
	if flags.harness != "" {
		cfg.Implement.WorkerHarness = flags.harness
	}
	if selected == "" {
		harness := cfg.DefaultHarness
		if flags.harness != "" {
			harness = flags.harness
		}
		if harness == "" {
			return tui.Selection{}, errors.New(
				"no harness selected; set default_harness or pass --harness",
			)
		}
		return tui.Selection{
			Style: tui.StyleSingle,
			Roles: orchestrate.Roles{
				Worker:    orchestrate.Role{Harness: harness},
				MaxRounds: 1,
			},
		}, nil
	}
	mode, err := orchestrate.ResolveMode(cfg, selected)
	if err != nil {
		return tui.Selection{}, err
	}
	roles, err := resolveRoles(cfg, mode, flags)
	if err != nil {
		return tui.Selection{}, err
	}
	return tui.Selection{Style: mode.Name, Roles: roles}, nil
}

// startChoices builds every way to start and the selection the flags imply.
func startChoices(
	cfg config.Config,
	selected string,
	flags implementFlags,
) ([]tui.StyleChoice, tui.Selection, error) {
	singleHarness := cfg.DefaultHarness
	if flags.harness != "" {
		singleHarness = flags.harness
		cfg.Implement.WorkerHarness = flags.harness
	}
	if selected == "" && singleHarness == "" {
		return nil, tui.Selection{}, errors.New(
			"no harness selected; set default_harness or pass --harness",
		)
	}
	var styles []tui.StyleChoice
	if singleHarness != "" {
		styles = append(styles, tui.StyleChoice{
			Name:  tui.StyleSingle,
			Label: "single session",
			Roles: orchestrate.Roles{
				Worker:    orchestrate.Role{Harness: singleHarness},
				MaxRounds: 1,
			},
		})
	}
	for _, name := range orchestrate.AllModeNames(cfg) {
		mode, err := orchestrate.ResolveMode(cfg, name)
		if err != nil {
			return nil, tui.Selection{}, fmt.Errorf("mode %q: %w", name, err)
		}
		styles = append(styles, tui.StyleChoice{Name: name, Label: name, Roles: mode.Roles})
	}

	initial := tui.Selection{}
	if selected == "" {
		initial = tui.Selection{Style: tui.StyleSingle, Roles: styles[0].Roles}
	} else {
		mode, err := orchestrate.ResolveMode(cfg, selected)
		if err != nil {
			return nil, tui.Selection{}, err
		}
		roles, err := resolveRoles(cfg, mode, flags)
		if err != nil {
			return nil, tui.Selection{}, err
		}
		initial = tui.Selection{Style: mode.Name, Roles: roles}
		for i := range styles {
			if styles[i].Name == mode.Name {
				styles[i].Roles = roles
			}
		}
	}

	if hasOrchestratedFlags(flags) {
		if initial.Style == tui.StyleSingle {
			return nil, tui.Selection{}, errors.New(
				"--worker, --reviewer, --no-reviewers, --ui, and --pick-phases need an orchestrated mode",
			)
		}
		filtered := styles[:0]
		for _, style := range styles {
			if style.Name != tui.StyleSingle {
				filtered = append(filtered, style)
			}
		}
		styles = filtered
	}
	return styles, initial, nil
}

// printPrompt writes the single-session prompt without changing anything.
func (c *command) printPrompt(
	store *change.Store,
	cfg config.Config,
	slug string,
	flags implementFlags,
) error {
	plan, err := implement.Prepare(store, cfg, slug, flags.harness)
	if err != nil {
		return err
	}
	if _, err := c.app.Harnesses(plan.Harness, harnessOptions(cfg, plan.Harness)); err != nil {
		return err
	}
	writef(c.app.Stdout, "%s\n", plan.Prompt)
	return nil
}

// runSingle starts one interactive harness session.
func (c *command) runSingle(
	ctx context.Context,
	store *change.Store,
	cfg config.Config,
	dir, slug string,
	role orchestrate.Role,
) error {
	plan, err := implement.Prepare(store, cfg, slug, role.Harness)
	if err != nil {
		return err
	}
	adapter, err := c.app.Harnesses(plan.Harness, harnessOptions(cfg, plan.Harness))
	if err != nil {
		return err
	}
	if err := plan.MarkStarted(); err != nil {
		return err
	}
	writef(c.app.Stdout, "implementing %s: %s with %s\n", plan.Change.Slug, plan.Phase.Name, plan.Harness)
	result, err := adapter.Run(ctx, harness.Request{
		Dir:         dir,
		Prompt:      plan.Prompt,
		Mode:        harness.Interactive,
		Permissions: harness.Edit,
		Model:       role.ModelFor(harnessOptions(cfg, plan.Harness).Tiers),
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
}

// runOrchestrated starts or resumes the worker and reviewer loop.
func (c *command) runOrchestrated(
	cmd *cobra.Command,
	cfg config.Config,
	dir, slug, modeName string,
	selection *tui.Selection,
	flags implementFlags,
) error {
	if flags.harness != "" {
		cfg.Implement.WorkerHarness = flags.harness
	}
	mode, err := orchestrate.ResolveMode(cfg, modeName)
	if err != nil {
		return err
	}
	var roles orchestrate.Roles
	if selection != nil {
		roles = selection.Roles
	} else {
		roles, err = resolveRoles(cfg, mode, flags)
		if err != nil {
			return err
		}
	}
	ui, err := resolveUI(cfg, flags.ui, c.app.Stdin, c.app.Stdout)
	if err != nil {
		return err
	}
	interactive := isTerminalReader(c.app.Stdin) && isTerminal(c.app.Stdout)
	var roster []orchestrate.PhaseLineup
	if selection != nil {
		roster = orchestrate.CloneLineups(selection.Roster)
	}
	wantsPicker := wantsPhasePicker(flags, roster, interactive)

	runCtx, cancel := context.WithCancel(cmd.Context())
	defer cancel()

	var observer orchestrate.Observer
	var selectRoles orchestrate.RolePicker
	var dashboard *tui.Dashboard
	catalog, refresh := c.catalogFor(cfg)
	if ui == config.UIDashboard {
		dashboard = tui.NewDashboard(tui.DashboardOptions{
			Catalog:    catalog,
			Change:     slug,
			Mode:       mode.Name,
			Roles:      roles,
			Roster:     roster,
			MaxRounds:  roles.MaxRounds,
			PickPhases: wantsPicker,
			Stdin:      c.app.Stdin,
			Stdout:     c.app.Stdout,
			Cancel:     cancel,
			Now:        c.app.Now,
			Hold:       interactive,
			OpenSession: func(name string, req harness.Request) (harness.Command, error) {
				if cfg.Implement.Runner == config.RunnerHerdr {
					return harness.Command{}, errors.New(
						"runner = herdr hosts agents in panes; open the agent's pane instead",
					)
				}
				adapter, err := c.app.Harnesses(name, harnessOptions(cfg, name))
				if err != nil {
					return harness.Command{}, err
				}
				starter, ok := adapter.(harness.Starter)
				if !ok {
					return harness.Command{}, fmt.Errorf("%s cannot open an interactive session", name)
				}
				return starter.Start(req)
			},
		})
		dashboard.Start()
		defer dashboard.Close()
		observer = dashboard
		if wantsPicker && interactive {
			selectRoles = dashboard.SelectRoles
		}
	} else if interactive && wantsPicker {
		selectRoles = func(ctx context.Context, req orchestrate.RoleRequest) (*orchestrate.Roles, error) {
			return tui.PickForPhase(ctx, tui.PickOptions{
				Catalog:    catalog,
				Refresh:    refresh,
				Initial:    req.Current,
				Change:     req.Change,
				Mode:       req.Mode,
				PhaseLabel: tui.PhaseLabel(req.Phase, req.PhaseName),
				MaxRounds:  req.MaxRounds,
				Stdin:      c.app.Stdin,
				Stdout:     c.app.Stdout,
			})
		}
	}

	var roleArg *orchestrate.Roles
	if selection != nil {
		roleArg = &roles
	}
	_, err = orchestrate.Start(runCtx, orchestrate.Options{
		ProjectDir:  dir,
		Config:      cfg,
		Slug:        slug,
		Mode:        modeName,
		Roles:       roleArg,
		Roster:      roster,
		SelectRoles: selectRoles,
		Observer:    observer,
		Resume:      flags.resume,
		RunID:       flags.runID,
		Harness:     c.app.Harnesses,
		Now:         c.app.Now,
		Environ:     c.app.Environ,
		Stdout:      c.app.Stdout,
		Stderr:      c.app.Stderr,
	})
	return err
}

// resolveRoles starts from the mode's lineup and applies --worker and
// --reviewer. An explicit reviewer list replaces the mode's list.
func resolveRoles(cfg config.Config, mode orchestrate.Mode, flags implementFlags) (orchestrate.Roles, error) {
	roles := orchestrate.Roles{
		Worker:    mode.Worker,
		Reviewers: append([]orchestrate.Role(nil), mode.Reviewers...),
		MaxRounds: mode.MaxRounds,
	}
	known := orchestrate.KnownHarnesses(cfg)
	defaultHarness := cfg.DefaultHarness
	if cfg.Implement.WorkerHarness != "" {
		defaultHarness = cfg.Implement.WorkerHarness
	}
	if flags.worker != "" {
		role, err := orchestrate.ParseRole(flags.worker, defaultHarness, known)
		if err != nil {
			return orchestrate.Roles{}, fmt.Errorf("--worker: %w", err)
		}
		roles.Worker = role
	}
	switch {
	case flags.noReviewers:
		roles.Reviewers = nil
	case len(flags.reviewers) > 0:
		roles.Reviewers = nil
		for _, raw := range flags.reviewers {
			if raw == "none" {
				roles.Reviewers = nil
				break
			}
			role, err := orchestrate.ParseRole(raw, roles.Worker.Harness, known)
			if err != nil {
				return orchestrate.Roles{}, fmt.Errorf("--reviewer %q: %w", raw, err)
			}
			roles.Reviewers = append(roles.Reviewers, role)
		}
	}
	if err := roles.Validate(mode.Name); err != nil {
		return orchestrate.Roles{}, err
	}
	return roles, nil
}

// resolveUI applies the flag, config, and terminal check.
func resolveUI(cfg config.Config, flag string, stdin io.Reader, stdout io.Writer) (string, error) {
	ui := flag
	if ui == "" {
		ui = cfg.Implement.UI
	}
	if ui == "" {
		ui = config.UIAuto
	}
	switch ui {
	case config.UIAuto:
		if cfg.Implement.Runner == config.RunnerHerdr ||
			!isTerminalReader(stdin) || !isTerminal(stdout) {
			return config.UIPlain, nil
		}
		return config.UIDashboard, nil
	case config.UIDashboard:
		if !isTerminalReader(stdin) || !isTerminal(stdout) {
			return config.UIPlain, nil
		}
		return config.UIDashboard, nil
	case config.UIPlain:
		return ui, nil
	default:
		return "", fmt.Errorf("--ui must be auto, dashboard, or plain, got %q", ui)
	}
}

// printRunPlan reports what a mode would do without creating a run.
func (c *command) printRunPlan(
	cfg config.Config,
	dir, slug, modeName string,
	flags implementFlags,
) error {
	runs := orchestrate.NewStore(dir)
	if flags.resume {
		var run *orchestrate.Run
		var err error
		if flags.runID != "" {
			run, err = runs.Find(slug, flags.runID)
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
		if run.Roles != nil {
			writeRolePlan(c.app.Stdout, *run.Roles)
		}
		writeSavedRoster(c.app.Stdout, run.Roster)
		return nil
	}
	if flags.harness != "" {
		cfg.Implement.WorkerHarness = flags.harness
	}
	mode, err := orchestrate.ResolveMode(cfg, modeName)
	if err != nil {
		return err
	}
	roles, err := resolveRoles(cfg, mode, flags)
	if err != nil {
		return err
	}
	ui, err := resolveUI(cfg, flags.ui, c.app.Stdin, c.app.Stdout)
	if err != nil {
		return err
	}
	_, _, _, todo, err := implement.Validate(change.NewStore(cfg.ChangesDir(dir)), cfg, slug)
	if err != nil {
		return err
	}
	writef(c.app.Stdout, "mode %s\n", mode.Name)
	writeRolePlan(c.app.Stdout, roles)
	from := 1
	if phase, _, ok := todo.Next(); ok {
		from = phase.Number
	}
	writeNewRoster(c.app.Stdout, implement.PhasesFrom(todo, from), roles)
	writef(c.app.Stdout, "ui %s\n", ui)
	writef(c.app.Stdout, "max rounds %d\n", roles.MaxRounds)
	done, total := todo.Counts()
	writef(c.app.Stdout, "tasks %d/%d\n", done, total)
	if phase, task, ok := todo.Next(); ok {
		writef(c.app.Stdout, "next %s: %s\n", phase.Name, task.Text)
	}
	return nil
}

// writeRolePlan prints the worker and reviewers in the plan format.
func writeRolePlan(w io.Writer, roles orchestrate.Roles) {
	writef(w, "worker %s\n", roles.Worker)
	for i, reviewer := range roles.Reviewers {
		writef(w, "reviewer %d %s\n", i+1, reviewer)
	}
}

// writeNewRoster prints the default lineup for every upcoming phase.
func writeNewRoster(w io.Writer, phases []change.Phase, roles orchestrate.Roles) {
	if len(phases) == 0 {
		return
	}
	writef(w, "roster %d\n", len(phases))
	for _, phase := range phases {
		lineup := roles.ForPhase(phase.Number, phase.Name)
		writef(w, "%s · %s\n", phase.Name, orchestrate.LineupSummary(lineup))
	}
}

// writeSavedRoster prints a run's saved phase roster.
func writeSavedRoster(w io.Writer, roster []orchestrate.PhaseLineup) {
	if len(roster) == 0 {
		return
	}
	writef(w, "roster %d\n", len(roster))
	for _, lineup := range roster {
		name := lineup.PhaseName
		if name == "" {
			name = fmt.Sprintf("Phase %d", lineup.Phase)
		}
		writef(w, "%s · %s\n", name, orchestrate.LineupSummary(lineup))
	}
}

// isTerminalReader reports whether a reader is a character device.
func isTerminalReader(r io.Reader) bool {
	file, ok := r.(*os.File)
	if !ok {
		return false
	}
	info, err := file.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

// changeForRun returns the store a command should read for a change: the
// run worktree when one is active, or when a finished run's worktree still
// holds more progress than the main checkout.
func (c *command) changeForRun(
	cfg config.Config,
	dir string,
	ch *change.Change,
) (*change.Change, *orchestrate.Run) {
	store := orchestrate.NewStore(dir)
	run, active, err := store.Unfinished(ch.Slug)
	if err != nil {
		return ch, nil
	}
	if !active {
		latest, err := store.Latest(ch.Slug)
		if err != nil || latest.Status != orchestrate.Done || !isDir(latest.Worktree) {
			return ch, nil
		}
		run = latest
	}
	inRun, err := change.NewStore(cfg.ChangesDir(run.Worktree)).Get(ch.Slug)
	if err != nil {
		if active {
			return ch, run
		}
		return ch, nil
	}
	if active {
		return inRun, run
	}
	if !moreDoneTasks(inRun, ch) {
		return ch, nil
	}
	return inRun, run
}

// moreDoneTasks reports whether the worktree copy has more ticked tasks than
// the main checkout copy.
func moreDoneTasks(worktree, main *change.Change) bool {
	inRun, ok := doneTasks(worktree)
	if !ok {
		return false
	}
	mainDone, mainOK := doneTasks(main)
	return !mainOK || inRun > mainDone
}

// doneTasks returns the number of ticked tasks in a change.
func doneTasks(ch *change.Change) (int, bool) {
	design, err := ch.LoadDesign()
	if err != nil {
		return 0, false
	}
	todo, err := design.Todo()
	if err != nil {
		return 0, false
	}
	done, _ := todo.Counts()
	return done, true
}

// isDir reports whether path exists and is a directory.
func isDir(path string) bool {
	if path == "" {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
