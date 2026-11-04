package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/harness"
	"github.com/kalverra/good-vibes/internal/herdr"
	"github.com/kalverra/good-vibes/internal/implement"
	"github.com/kalverra/good-vibes/internal/orchestrate"
	"github.com/kalverra/good-vibes/internal/tui"
)

// implementFlags collects the flags shared by the interactive and orchestrated
// paths.
type implementFlags struct {
	harness      string
	style        string
	profile      string
	worker       string
	reviewers    []string
	noReviewers  bool
	maxRounds    int
	maxRoundsSet bool
	teams        int
	teamsSet     bool
	ui           string
	noPick       bool
	pickPhases   bool
	print        bool
	resume       bool
	runID        string
}

func (c *command) implementCmd() *cobra.Command {
	var flags implementFlags
	cmd := &cobra.Command{
		Use:   "implement <slug>",
		Short: "Start a session or an orchestrated run",
		Long: "On a terminal, opens a start screen first: the plan, then the run style. Choose one interactive\n" +
			"session or an orchestrated run. The orchestrated entry uses the current [implement] settings;\n" +
			"each profile adds its own entry. Choosing a run lists every phase, and you can edit each phase's\n" +
			"worker and reviewers before it starts. Confirming saves the roster; phase boundaries follow it.\n" +
			"Use --pick-phases to ask at each boundary instead. --print writes the prompt or run plan and\n" +
			"changes nothing.\n\n" +
			"Set implement.style or pass --style to choose without the screen. --profile, --worker,\n" +
			"--reviewer, --no-reviewers, --max-rounds, and --teams imply an orchestrated run.",
		Example: `# One interactive session for the next phase
good-vibes implement rate-limit-api

# An orchestrated run with explicit agents
good-vibes implement rate-limit-api --style orchestrated \
  --worker claude@claude-opus-5-5 \
  --reviewer codex:high --reviewer claude:high

# Use a saved profile
good-vibes implement rate-limit-api --profile careful

# Run a parallel group three phases at a time
good-vibes implement rate-limit-api --teams 3

# Ask for agents at every phase boundary instead of following the roster
good-vibes implement rate-limit-api --style orchestrated --pick-phases

# Resume a stopped run without pickers
good-vibes implement rate-limit-api --resume --no-pick

# Show the run plan without starting it
good-vibes implement rate-limit-api --style orchestrated --print`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			flags.maxRoundsSet = cmd.Flags().Changed("max-rounds")
			flags.teamsSet = cmd.Flags().Changed("teams")
			if flags.teamsSet && flags.teams < 1 {
				return errors.New("--teams must be at least 1")
			}
			if flags.runID != "" {
				flags.resume = true
			}
			if flags.runID != "" && (flags.style != "" || flags.profile != "") {
				return errors.New("--run continues a run; leave --style and --profile off")
			}
			if flags.resume && flags.impliesNewRun() {
				return errors.New(
					"--profile, --worker, --reviewer, --no-reviewers, and --max-rounds apply to a new run; " +
						"change agents in the resume preview or at the phase prompt",
				)
			}
			loaded, dir, err := c.loadWith(flags.profile, flags.configFlags())
			if err != nil {
				return err
			}
			if !flags.resume && flags.needsOrchestrated() && loaded.Config.Implement.Style == config.StyleSession {
				if flags.impliesOrchestrated() {
					return errors.New(
						"--profile, --worker, --reviewer, --no-reviewers, --max-rounds, and --teams need an " +
							"orchestrated run; leave --style session off",
					)
				}
				return errors.New("--ui and --pick-phases need an orchestrated run")
			}
			slug := args[0]
			store := c.store(loaded, dir)
			if flags.print {
				if flags.resume || loaded.Config.Implement.Style == config.StyleOrchestrated {
					return c.printRunPlan(loaded.Config, dir, slug, flags)
				}
				return c.printPrompt(store, loaded.Config, dir, slug, flags)
			}
			if err := implement.CheckDependencies(dir, loaded.Config, slug); err != nil {
				return err
			}
			if flags.resume {
				c.maybeOfferHerdrSetup(&loaded.Config)
				selection, err := c.chooseResume(cmd.Context(), loaded.Config, dir, slug, store, flags)
				if err != nil {
					if errors.Is(err, tui.ErrCanceled) {
						writef(c.app.Stdout, "canceled\n")
						return nil
					}
					return err
				}
				return c.runOrchestrated(cmd, loaded.Config, dir, slug, selection, flags)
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
			c.maybeOfferHerdrSetup(&loaded.Config)
			selection, err := c.chooseStart(cmd.Context(), loaded.Config, slug, brief, flags)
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
			if selection.Profile != "" {
				// A profile entry reloads config with that profile so its run
				// settings, not just its lineup, reach the loop.
				profileFlags := flags.configFlags()
				profileFlags["implement.style"] = config.StyleOrchestrated
				loaded, dir, err = c.loadWith(selection.Profile, profileFlags)
				if err != nil {
					return err
				}
			}
			return c.runOrchestrated(cmd, loaded.Config, dir, slug, selection, flags)
		},
	}
	cmd.Flags().StringVar(&flags.harness, "harness", "", "harness to start (default: default_harness)")
	cmd.Flags().BoolVar(&flags.print, "print", false, "print the plan or prompt instead of starting")
	cmd.Flags().StringVar(
		&flags.style,
		"style",
		"",
		"run style: session or orchestrated (default: implement.style)",
	)
	cmd.Flags().StringVar(
		&flags.profile,
		"profile",
		"",
		"saved run profile from implement.profiles",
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
	cmd.Flags().IntVar(
		&flags.maxRounds,
		"max-rounds",
		0,
		"attempts at one task before the run stops (default: implement.max_rounds)",
	)
	cmd.Flags().IntVar(
		&flags.teams,
		"teams",
		0,
		"phases of a parallel group to run at once (default: implement.teams)",
	)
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

// configFlags maps the flags that name run settings onto config keys. They
// land in the flag layer, so they beat files, env, and profiles.
func (f implementFlags) configFlags() map[string]string {
	flags := map[string]string{}
	if f.harness != "" {
		flags["default_harness"] = f.harness
	}
	if f.style != "" {
		flags["implement.style"] = f.style
	}
	if f.worker != "" {
		flags["implement.worker"] = f.worker
	}
	switch {
	case f.noReviewers:
		flags["implement.reviewers"] = "[]"
	case len(f.reviewers) > 0:
		quoted := make([]string, len(f.reviewers))
		for i, reviewer := range f.reviewers {
			quoted[i] = strconv.Quote(reviewer)
		}
		flags["implement.reviewers"] = "[" + strings.Join(quoted, ", ") + "]"
	}
	if f.maxRoundsSet {
		flags["implement.max_rounds"] = strconv.Itoa(f.maxRounds)
	}
	if f.teamsSet {
		flags["implement.teams"] = strconv.Itoa(f.teams)
	}
	if f.impliesOrchestrated() && f.style == "" {
		flags["implement.style"] = config.StyleOrchestrated
	}
	return flags
}

// impliesOrchestrated reports whether a flag only makes sense for a run and
// turns a plain default into an orchestrated one.
func (f implementFlags) impliesOrchestrated() bool {
	return f.impliesNewRun() || f.teamsSet
}

// impliesNewRun reports whether a flag only applies to a new run. Unlike the
// team count, a resume accepts these in its preview only.
func (f implementFlags) impliesNewRun() bool {
	return f.profile != "" || f.worker != "" || len(f.reviewers) > 0 || f.noReviewers || f.maxRoundsSet
}

// needsOrchestrated reports whether a flag only makes sense for a run.
func (f implementFlags) needsOrchestrated() bool {
	return f.impliesOrchestrated() || f.ui != "" || f.pickPhases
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
// streams allow it. Otherwise it returns the selection the config implies.
func (c *command) chooseStart(
	ctx context.Context,
	cfg config.Config,
	slug string,
	brief *implement.Brief,
	flags implementFlags,
) (*tui.Selection, error) {
	interactive := isTerminalReader(c.app.Stdin) && isTerminal(c.app.Stdout)
	if flags.noPick || (!interactive && c.app.Preview == nil) {
		selection, err := defaultSelection(cfg)
		if err != nil {
			return nil, err
		}
		return &selection, nil
	}
	profiles, err := c.profileConfigs(cfg, flags)
	if err != nil {
		return nil, err
	}
	styles, initial, err := startChoices(cfg, profiles)
	if err != nil {
		return nil, err
	}
	catalog, refresh := c.catalogFor(cfg)
	opts := tui.PickOptions{
		Catalog:   catalog,
		Refresh:   refresh,
		Initial:   initial.Roles,
		Final:     initial.Final,
		Change:    slug,
		Mode:      initial.Profile,
		Style:     initial.Style,
		Profile:   initial.Profile,
		MaxRounds: initial.Roles.MaxRounds,
		Teams:     initial.Teams,
		Brief:     brief,
		Styles:    styles,
		Stdin:     c.app.Stdin,
		Stdout:    c.app.Stdout,
	}
	return c.openPreview(ctx, opts)
}

// profileConfigs reloads the merged config once per named profile, so the
// start screen can show each profile's lineup.
func (c *command) profileConfigs(cfg config.Config, flags implementFlags) (map[string]config.Config, error) {
	names := make([]string, 0, len(cfg.Implement.Profiles))
	for name := range cfg.Implement.Profiles {
		names = append(names, name)
	}
	sort.Strings(names)
	configs := make(map[string]config.Config, len(names))
	for _, name := range names {
		loaded, _, err := c.loadWith(name, flags.configFlags())
		if err != nil {
			return nil, fmt.Errorf("profile %q: %w", name, err)
		}
		configs[name] = loaded.Config
	}
	return configs, nil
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
	base, err := orchestrate.ResolveRoles(cfg)
	if err != nil && (run.Roles == nil || run.Roles.MaxRounds < 1) {
		return nil, err
	}
	roles := base
	if run.Roles != nil {
		roles = *run.Roles
		roles.Reviewers = append([]orchestrate.Role(nil), run.Roles.Reviewers...)
		if roles.MaxRounds < 1 {
			roles.MaxRounds = base.MaxRounds
		}
	}
	profile := run.Profile
	label := profile
	if label == "" {
		label = "orchestrated"
	}
	teams := cfg.Implement.Teams
	if run.Settings.Teams > 0 {
		teams = run.Settings.Teams
	}
	if flags.teamsSet {
		teams = flags.teams
	}
	final, _ := savedFinalLineup(cfg, run)
	selection := tui.Selection{
		Style:   tui.StyleOrchestrated,
		Profile: profile,
		Roles:   roles,
		Roster:  orchestrate.CloneLineups(run.Roster),
		Final:   final,
		Teams:   teams,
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
		Final:     final,
		Change:    slug,
		Mode:      label,
		Style:     tui.StyleOrchestrated,
		Profile:   profile,
		MaxRounds: roles.MaxRounds,
		Teams:     teams,
		Brief:     brief,
		Styles: []tui.StyleChoice{{
			Name:    tui.StyleOrchestrated,
			Label:   label,
			Profile: profile,
			Roles:   roles,
			Teams:   teams,
		}},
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

// finalLineupFor resolves the final gate lineup for a style's roles. It
// returns nil when neither final verify nor final reviewers are configured.
func finalLineupFor(cfg config.Config, roles orchestrate.Roles) (*orchestrate.FinalLineup, error) {
	if cfg.Implement.Final.Verify.Empty() && len(cfg.Implement.Final.Reviewers) == 0 {
		return nil, nil
	}
	final, err := orchestrate.ResolveFinalRoles(cfg, roles)
	if err != nil {
		return nil, err
	}
	return &orchestrate.FinalLineup{
		Worker:    final.Worker,
		Reviewers: final.Reviewers,
		MaxRounds: final.MaxRounds,
	}, nil
}

// savedFinalLineup returns a run's final gate lineup and verify commands when
// the gate is on. An old run keeps its saved settings; a run from before
// settings existed falls back to the current config's verify commands.
func savedFinalLineup(
	cfg config.Config,
	run *orchestrate.Run,
) (*orchestrate.FinalLineup, config.VerifyConfig) {
	if run == nil {
		return nil, config.VerifyConfig{}
	}
	if run.Final == nil {
		// A run saved before the gate existed resolves it from current config,
		// the same way its resume will.
		if cfg.Implement.Final.Verify.Empty() && len(cfg.Implement.Final.Reviewers) == 0 {
			return nil, config.VerifyConfig{}
		}
		last, err := orchestrate.ResolveRoles(cfg)
		if err != nil {
			return nil, config.VerifyConfig{}
		}
		if run.Roles != nil {
			last = *run.Roles
		}
		final, err := orchestrate.ResolveFinalRoles(cfg, last)
		if err != nil {
			return nil, config.VerifyConfig{}
		}
		return &orchestrate.FinalLineup{
			Worker:    final.Worker,
			Reviewers: final.Reviewers,
			MaxRounds: final.MaxRounds,
		}, cfg.Implement.Final.Verify
	}
	verify := run.Settings.FinalVerify
	if verify.Empty() {
		verify = cfg.Implement.Final.Verify
	}
	if verify.Empty() && len(run.Final.Reviewers) == 0 {
		return nil, verify
	}
	final := run.Final.Clone()
	return &final, verify
}

// defaultSelection is the path the config implies when the start screen is
// skipped.
func defaultSelection(cfg config.Config) (tui.Selection, error) {
	if cfg.Implement.Style != config.StyleOrchestrated {
		if cfg.DefaultHarness == "" {
			return tui.Selection{}, errors.New(
				"no harness selected; set default_harness or pass --harness",
			)
		}
		return tui.Selection{
			Style: tui.StyleSingle,
			Roles: orchestrate.Roles{
				Worker:    orchestrate.Role{Harness: cfg.DefaultHarness},
				MaxRounds: 1,
			},
		}, nil
	}
	roles, err := orchestrate.ResolveRoles(cfg)
	if err != nil {
		return tui.Selection{}, err
	}
	final, err := finalLineupFor(cfg, roles)
	if err != nil {
		return tui.Selection{}, err
	}
	return tui.Selection{
		Style:   tui.StyleOrchestrated,
		Profile: cfg.Implement.Profile,
		Roles:   roles,
		Final:   final,
		Teams:   cfg.Implement.Teams,
	}, nil
}

// startChoices builds every way to start: one session, the current config, and
// each named profile.
func startChoices(
	cfg config.Config,
	profiles map[string]config.Config,
) ([]tui.StyleChoice, tui.Selection, error) {
	if cfg.Implement.Style != config.StyleOrchestrated && cfg.DefaultHarness == "" {
		return nil, tui.Selection{}, errors.New(
			"no harness selected; set default_harness or pass --harness",
		)
	}
	styles := make([]tui.StyleChoice, 0, 2+len(profiles))
	if cfg.DefaultHarness != "" {
		styles = append(styles, tui.StyleChoice{
			Name:  tui.StyleSingle,
			Label: "single session",
			Roles: orchestrate.Roles{
				Worker:    orchestrate.Role{Harness: cfg.DefaultHarness},
				MaxRounds: 1,
			},
			Teams: cfg.Implement.Teams,
		})
	}
	roles, err := orchestrate.ResolveRoles(cfg)
	if err != nil {
		return nil, tui.Selection{}, err
	}
	final, err := finalLineupFor(cfg, roles)
	if err != nil {
		return nil, tui.Selection{}, err
	}
	styles = append(styles, tui.StyleChoice{
		Name:  tui.StyleOrchestrated,
		Label: "orchestrated",
		Roles: roles,
		Final: final,
		Teams: cfg.Implement.Teams,
	})
	names := make([]string, 0, len(profiles))
	for name := range profiles {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		profile, err := orchestrate.ResolveRoles(profiles[name])
		if err != nil {
			return nil, tui.Selection{}, fmt.Errorf("profile %q: %w", name, err)
		}
		profileFinal, err := finalLineupFor(profiles[name], profile)
		if err != nil {
			return nil, tui.Selection{}, fmt.Errorf("profile %q: %w", name, err)
		}
		styles = append(styles, tui.StyleChoice{
			Name:    tui.StyleOrchestrated,
			Label:   name,
			Profile: name,
			Roles:   profile,
			Final:   profileFinal,
			Teams:   profiles[name].Implement.Teams,
		})
	}

	initialStyle := tui.StyleSingle
	initialProfile := ""
	if cfg.Implement.Style == config.StyleOrchestrated {
		initialStyle = tui.StyleOrchestrated
		initialProfile = cfg.Implement.Profile
	}
	for _, style := range styles {
		if style.Name == initialStyle && style.Profile == initialProfile {
			return styles, tui.Selection{
				Style:   style.Name,
				Profile: style.Profile,
				Roles:   style.Roles,
				Final:   style.Final,
				Teams:   style.Teams,
			}, nil
		}
	}
	if len(styles) == 0 {
		return nil, tui.Selection{}, errors.New(
			"no harness selected; set default_harness or pass --harness",
		)
	}
	return styles, tui.Selection{
		Style:   styles[0].Name,
		Profile: styles[0].Profile,
		Roles:   styles[0].Roles,
		Final:   styles[0].Final,
		Teams:   styles[0].Teams,
	}, nil
}

// printPrompt writes the single-session prompt without changing anything.
func (c *command) printPrompt(
	store *change.Store,
	cfg config.Config,
	dir, slug string,
	flags implementFlags,
) error {
	plan, err := implement.Prepare(store, cfg, slug, flags.harness)
	if err != nil {
		return err
	}
	if _, err := c.app.Harnesses(plan.Harness, harnessOptions(cfg, plan.Harness)); err != nil {
		return err
	}
	if err := c.writeDependencyWait(cfg, dir, slug); err != nil {
		return err
	}
	writef(c.app.Stdout, "%s\n", plan.Prompt)
	return nil
}

// writeDependencyWait prints one waits-on line per unfinished dependency. A
// print changes nothing, so it adds a note instead of stopping like a run
// does.
func (c *command) writeDependencyWait(cfg config.Config, dir, slug string) error {
	unmet, err := implement.UnmetDependencies(dir, cfg, slug)
	if err != nil {
		return err
	}
	for _, dep := range unmet {
		writef(c.app.Stdout, "waits on: %s (%s)\n", dep.Slug, implement.DependencyState(dep))
	}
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
	dir, slug string,
	selection *tui.Selection,
	flags implementFlags,
) error {
	cfg = withResolvedRunner(cfg, c.app.Environ)
	var roles orchestrate.Roles
	var err error
	if selection != nil && selection.Roles.Worker.Harness != "" {
		roles = selection.Roles
	} else {
		roles, err = orchestrate.ResolveRoles(cfg)
		if err != nil {
			return err
		}
	}
	label := cfg.Implement.Profile
	if selection != nil && selection.Profile != "" {
		label = selection.Profile
	}
	ui, err := resolveUI(cfg, flags.ui, c.app.Stdin, c.app.Stdout)
	if err != nil {
		return err
	}
	c.writePanelPointer(ui)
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
			Profile:    label,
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
	var finalArg *orchestrate.FinalLineup
	teams := flags.teams
	if selection != nil {
		roleArg = &roles
		finalArg = selection.Final
		if selection.Teams > 0 {
			teams = selection.Teams
		}
	}
	run, err := orchestrate.Start(runCtx, orchestrate.Options{
		ProjectDir:  dir,
		Config:      cfg,
		Slug:        slug,
		Mode:        label,
		Roles:       roleArg,
		Roster:      roster,
		Final:       finalArg,
		SelectRoles: selectRoles,
		Observer:    observer,
		Teams:       teams,
		Resume:      flags.resume,
		RunID:       flags.runID,
		Harness:     c.app.Harnesses,
		Now:         c.app.Now,
		Environ:     c.app.Environ,
		Stdout:      c.app.Stdout,
		Stderr:      c.app.Stderr,
	})
	// Release the terminal before the summary, and print it only after the
	// dashboard's final frame or the plain stream has ended.
	if dashboard != nil {
		dashboard.Close()
	}
	c.printRunSummary(dir, run)
	if err != nil {
		return err
	}
	return c.applyLand(dir, cfg, run, interactive)
}

// resolveRunner turns auto into the concrete runner this process uses. Auto
// picks herdr only inside the desktop app with the native setup on; the
// multiplexer and every other host stay headless.
func resolveRunner(cfg config.Config, environ []string) string {
	runner := cfg.Implement.Runner
	if runner != "" && runner != config.RunnerAuto {
		return runner
	}
	if herdr.Detect(environ).Kind == herdr.TargetCore && cfg.Herdr.App == config.HerdrAppOn {
		return config.RunnerHerdr
	}
	return config.RunnerHeadless
}

// withResolvedRunner returns cfg with a concrete runner, so the run, the UI
// choice, and the saved settings never see auto.
func withResolvedRunner(cfg config.Config, environ []string) config.Config {
	cfg.Implement.Runner = resolveRunner(cfg, environ)
	return cfg
}

// showsPanelPointer reports whether a plain run should point at the panel. The
// dashboard and a missing mod stay quiet.
func showsPanelPointer(ui string, target herdr.TargetKind, state herdr.ModState) bool {
	return ui == config.UIPlain && target == herdr.TargetCore && state != herdr.StateMissing
}

// writePanelPointer points a plain run inside the app at the panel.
func (c *command) writePanelPointer(ui string) {
	target := herdr.Detect(c.app.Environ).Kind
	if target != herdr.TargetCore {
		return
	}
	state, err := herdr.State()
	if err != nil {
		return
	}
	if showsPanelPointer(ui, target, state) {
		writef(c.app.Stdout, "Run details are in the good-vibes panel.\n")
	}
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

// printRunPlan reports what a run would do without creating one.
func (c *command) printRunPlan(
	cfg config.Config,
	dir, slug string,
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
		if err := c.writeDependencyWait(cfg, dir, slug); err != nil {
			return err
		}
		writef(c.app.Stdout, "resume %s: %s on %s, phase %d task %d round %d\n",
			run.ID, run.Profile, run.Branch, run.Phase, run.Task, run.Round)
		if run.Roles != nil {
			writeRolePlan(c.app.Stdout, *run.Roles)
		}
		writeSavedRoster(c.app.Stdout, run.Roster)
		final, verify := savedFinalLineup(cfg, run)
		writeFinalPlan(c.app.Stdout, final, verify)
		writeLandPlan(c.app.Stdout, landMode(cfg, run))
		if run.Settings.Teams > 0 {
			writef(c.app.Stdout, "teams %d\n", run.Settings.Teams)
		} else if cfg.Implement.Teams > 0 {
			writef(c.app.Stdout, "teams %d\n", cfg.Implement.Teams)
		}
		return nil
	}
	roles, err := orchestrate.ResolveRoles(cfg)
	if err != nil {
		return err
	}
	cfg = withResolvedRunner(cfg, c.app.Environ)
	ui, err := resolveUI(cfg, flags.ui, c.app.Stdin, c.app.Stdout)
	if err != nil {
		return err
	}
	_, _, _, todo, err := implement.Validate(change.NewStore(cfg.ChangesDir(dir)), cfg, slug)
	if err != nil {
		return err
	}
	if err := c.writeDependencyWait(cfg, dir, slug); err != nil {
		return err
	}
	if cfg.Implement.Profile != "" {
		writef(c.app.Stdout, "profile %s\n", cfg.Implement.Profile)
	} else {
		writef(c.app.Stdout, "style %s\n", config.StyleOrchestrated)
	}
	writeRolePlan(c.app.Stdout, roles)
	from := 1
	if phase, _, ok := todo.Next(); ok {
		from = phase.Number
	}
	writeNewRoster(c.app.Stdout, implement.PhasesFrom(todo, from), roles)
	final, err := finalLineupFor(cfg, roles)
	if err != nil {
		return err
	}
	writeFinalPlan(c.app.Stdout, final, cfg.Implement.Final.Verify)
	writeLandPlan(c.app.Stdout, landMode(cfg, nil))
	writef(c.app.Stdout, "ui %s\n", ui)
	writef(c.app.Stdout, "max rounds %d\n", roles.MaxRounds)
	if groups := todo.Groups(); len(groups) > 0 {
		names := make([]string, 0, len(groups))
		for _, group := range groups {
			names = append(names, group.Name)
		}
		writef(c.app.Stdout, "teams: %d (groups: %s)\n", cfg.Implement.Teams, strings.Join(names, ", "))
	}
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

// writeFinalPlan prints the final gate lineup and the commands it runs. A nil
// lineup means the gate is off, so it prints nothing.
func writeFinalPlan(w io.Writer, final *orchestrate.FinalLineup, verify config.VerifyConfig) {
	if final == nil {
		return
	}
	lineup := orchestrate.PhaseLineup{
		Worker:    final.Worker,
		Reviewers: final.Reviewers,
	}
	writef(w, "final gate · %s\n", orchestrate.LineupSummary(lineup))
	if verify.Empty() {
		writef(w, "final verify none\n")
		return
	}
	writef(w, "final verify %s\n", strings.Join(verify.Commands(), "; "))
}

// writeLandPlan prints what the run does when it ends.
func writeLandPlan(w io.Writer, mode string) {
	writef(w, "land %s\n", mode)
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
