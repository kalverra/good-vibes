package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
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
	"github.com/kalverra/good-vibes/internal/runview"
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
	// profileSource names where the chosen profile came from, for --print.
	profileSource string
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
			if err := validateImplementFlags(cmd, &flags); err != nil {
				return err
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
			loaded, dir, err = c.withRunProfile(loaded, dir, slug, &flags)
			if err != nil {
				return err
			}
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
		flags["implement.final.reviewers"] = "[]"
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
	return f.impliesNewRun() || f.teamsSet || f.maxRoundsSet
}

// impliesNewRun reports whether a flag only applies to a new run. Unlike
// teams and max-rounds, a resume accepts these in its preview only.
func (f implementFlags) impliesNewRun() bool {
	return f.profile != "" || f.worker != "" || len(f.reviewers) > 0 || f.noReviewers
}

// resumeMaxRounds returns the --max-rounds override for a resume, or 0 when unset.
func (f implementFlags) resumeMaxRounds() int {
	if f.maxRoundsSet {
		return f.maxRounds
	}
	return 0
}

// validateImplementFlags records which integer flags were explicitly passed,
// normalizes --run into --resume, and rejects incompatible flag combinations.
func validateImplementFlags(cmd *cobra.Command, f *implementFlags) error {
	f.maxRoundsSet = cmd.Flags().Changed("max-rounds")
	f.teamsSet = cmd.Flags().Changed("teams")
	if f.teamsSet && f.teams < 1 {
		return errors.New("--teams must be at least 1")
	}
	if f.maxRoundsSet && f.maxRounds < 1 {
		return errors.New("--max-rounds must be at least 1")
	}
	if f.runID != "" {
		f.resume = true
	}
	if f.runID != "" && (f.style != "" || f.profile != "") {
		return errors.New("--run continues a run; leave --style and --profile off")
	}
	if f.resume && f.impliesNewRun() {
		return errors.New(
			"--profile, --worker, --reviewer, and --no-reviewers apply to a new run; " +
				"change agents in the resume preview or at the phase prompt",
		)
	}
	return nil
}

// needsOrchestrated reports whether a flag only makes sense for a run.
func (f implementFlags) needsOrchestrated() bool {
	return f.impliesOrchestrated() || f.ui != "" || f.pickPhases
}

// overridesRoles reports whether the flags set the worker or reviewers for
// every phase.
func (f implementFlags) overridesRoles() bool {
	return f.worker != "" || len(f.reviewers) > 0 || f.noReviewers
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
	effortBrief := brief
	if flags.overridesRoles() {
		// An explicit worker or reviewer applies to every phase, so the
		// per-phase ratings must not prefill over it.
		effortBrief = nil
	}
	profiles, err := c.effortProfiles(cfg, flags, effortBrief)
	if err != nil {
		return nil, err
	}
	if flags.noPick || (!interactive && c.app.Preview == nil) {
		selection, err := defaultSelection(cfg, profiles, effortBrief, flags.profile != "")
		if err != nil {
			return nil, err
		}
		return &selection, nil
	}
	if len(profiles) == 0 && (effortBrief == nil || len(cfg.Implement.Effort) == 0) {
		var err error
		profiles, err = c.profileConfigs(cfg, flags)
		if err != nil {
			return nil, err
		}
	}
	styles, initial, err := startChoices(cfg, profiles, effortBrief, flags.profile != "")
	if err != nil {
		return nil, err
	}
	catalog, refresh := c.catalogFor(cfg)
	opts := tui.PickOptions{
		Catalog:       catalog,
		Refresh:       refresh,
		Initial:       initial.Roles,
		Roster:        initial.Roster,
		Final:         initial.Final,
		Change:        slug,
		Mode:          initial.Profile,
		Style:         initial.Style,
		Profile:       initial.Profile,
		ProfileName:   cfg.Implement.Profile,
		ProfileSource: flags.profileSource,
		MaxRounds:     initial.Roles.MaxRounds,
		Teams:         initial.Teams,
		Brief:         brief,
		Styles:        styles,
		Stdin:         c.app.Stdin,
		Stdout:        c.app.Stdout,
	}
	return c.openPreview(ctx, opts)
}

// effortProfiles loads every named profile when a rating may select one. The
// start screen skips this step when no mapping exists.
func (c *command) effortProfiles(
	cfg config.Config,
	flags implementFlags,
	brief *implement.Brief,
) (map[string]config.Config, error) {
	if brief == nil || len(cfg.Implement.Effort) == 0 {
		return nil, nil
	}
	return c.profileConfigs(cfg, flags)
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
	run, plan, err := orchestrate.LoadResumePlan(dir, cfg, slug, flags.runID, flags.teams, flags.resumeMaxRounds())
	if err != nil {
		return nil, err
	}
	profile := run.Profile
	label := profile
	if label == "" {
		label = "orchestrated"
	}
	selection := tui.Selection{
		Style:   tui.StyleOrchestrated,
		Profile: profile,
		Plan:    &plan,
	}
	interactive := isTerminalReader(c.app.Stdin) && isTerminal(c.app.Stdout)
	if flags.noPick || (!interactive && c.app.Preview == nil) {
		return &selection, nil
	}

	store := mainStore
	if main, err := mainStore.Get(slug); err == nil {
		if shown := runview.ChangeCopy(cfg, main, run); shown != nil {
			store = change.NewStore(filepath.Dir(shown.Dir))
		}
	}
	brief, err := implement.InspectResume(store, cfg, slug)
	if err != nil {
		return nil, err
	}
	stage := resumeStage(run)
	if stage == "" {
		brief.Focus(run.Phase, run.Task)
	}
	catalog, refresh := c.catalogFor(cfg)
	return c.openPreview(ctx, tui.PickOptions{
		Catalog: catalog,
		Refresh: refresh,
		Change:  slug,
		Mode:    label,
		Style:   tui.StyleOrchestrated,
		Profile: profile,
		Brief:   brief,
		Plan:    &plan,
		Styles: []tui.StyleChoice{{
			Name:    tui.StyleOrchestrated,
			Label:   label,
			Profile: profile,
			Roles:   plan.Roles,
			Teams:   plan.Teams,
		}},
		Resume: &tui.ResumeInfo{
			ID:         run.ID,
			Phase:      run.Phase,
			Task:       run.Task,
			Round:      resumeRound(run),
			Stage:      stage,
			StopReason: run.StopReason,
		},
		Stdin:  c.app.Stdin,
		Stdout: c.app.Stdout,
	})
}

func resumeStage(run *orchestrate.Run) string {
	if run == nil {
		return ""
	}
	if run.Gate != nil && run.Gate.Stage != orchestrate.GateStageApproved {
		return "final gate"
	}
	if run.Group != nil && run.Group.Integrating {
		return "integration"
	}
	return ""
}

func resumeRound(run *orchestrate.Run) int {
	if run == nil {
		return 0
	}
	if run.Gate != nil && run.Gate.Stage != orchestrate.GateStageApproved {
		return run.Gate.Round
	}
	if run.Group != nil && run.Group.Integrating {
		return run.Group.Round
	}
	return run.Round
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

// finalPlanner returns the function the start screen uses to plan the final
// gate from its current roster. The last phase supplies the worker and the
// change phases supply the fallback reviewers.
func finalPlanner(
	cfg config.Config,
	roles orchestrate.Roles,
) func([]orchestrate.PhaseLineup) (*orchestrate.FinalLineup, error) {
	return func(roster []orchestrate.PhaseLineup) (*orchestrate.FinalLineup, error) {
		last := roles
		if lineup, ok := orchestrate.LastLineup(roster); ok {
			last = lineup.Roles(roles.MaxRounds)
		}
		return orchestrate.PlanFinal(cfg, roster, last)
	}
}

// withRunProfile reloads config with the profile an orchestrated new run
// picked. The flag wins, then the change rating mapped through
// implement.effort, then implement.profile. A resume keeps the profile the
// saved run started with.
func (c *command) withRunProfile(
	loaded config.Loaded,
	dir, slug string,
	flags *implementFlags,
) (config.Loaded, string, error) {
	if flags.resume || loaded.Config.Implement.Style != config.StyleOrchestrated {
		return loaded, dir, nil
	}
	store := c.store(loaded, dir)
	profile, source := runProfile(flags.profile, loaded.Config, changeEffort(store, slug))
	flags.profileSource = source
	if profile == "" || profile == loaded.Config.Implement.Profile {
		return loaded, dir, nil
	}
	loaded, dir, err := c.loadWith(profile, flags.configFlags())
	if err != nil {
		return config.Loaded{}, "", err
	}
	// A --set implement.profile would otherwise win the scalar back after the
	// overlay loaded the chosen profile's settings.
	loaded.Config.Implement.Profile = profile
	return loaded, dir, nil
}

// changeEffort reads a change's effective rating. A missing or unreadable file
// leaves the change unrated; the command's normal validation reports the
// problem.
func changeEffort(store *change.Store, slug string) change.Effort {
	ch, err := store.Get(slug)
	if err != nil {
		return ""
	}
	proposal, err := ch.LoadProposal()
	if err != nil {
		return ""
	}
	design, err := ch.LoadDesign()
	if err != nil {
		return proposal.Meta.Effort
	}
	todo, err := design.Todo()
	if err != nil {
		return proposal.Meta.Effort
	}
	return change.EffectiveEffort(todo, proposal.Meta)
}

// runProfile chooses a new run's profile. The flag wins, then the change's
// rating mapped through implement.effort, then implement.profile. An empty name
// means the plain settings. The source labels where the name came from for
// --print.
func runProfile(explicit string, cfg config.Config, effort change.Effort) (string, string) {
	if name := strings.TrimSpace(explicit); name != "" {
		return name, "--profile"
	}
	if level, ok := change.ParseEffort(string(effort)); ok && level != "" {
		if name := strings.TrimSpace(cfg.Implement.Effort[string(level)]); name != "" {
			return name, "effort " + string(level)
		}
	}
	if name := strings.TrimSpace(cfg.Implement.Profile); name != "" {
		return name, "implement.profile"
	}
	return "", ""
}

// defaultSelection is the path the config implies when the start screen is
// skipped.
func defaultSelection(
	cfg config.Config,
	profiles map[string]config.Config,
	brief *implement.Brief,
	explicitProfile bool,
) (tui.Selection, error) {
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
	plan := finalPlanner(cfg, roles)
	final, err := plan(nil)
	if err != nil {
		return tui.Selection{}, err
	}
	selection := tui.Selection{
		Style:   tui.StyleOrchestrated,
		Profile: cfg.Implement.Profile,
		Roles:   roles,
		Final:   final,
		Teams:   cfg.Implement.Teams,
	}
	effort, used, err := effortChoice(cfg, profiles, brief)
	if err != nil {
		return tui.Selection{}, err
	}
	if used && !explicitProfile {
		selection.Roles = effort.Roles
		selection.Final = effort.Final
		selection.Roster = effort.Roster
		selection.Profile = effort.Profile
	}
	return selection, nil
}

// mappedProfile returns the profile a rating maps to, or an empty name when
// the level is unrated, unmapped, or names no loaded profile.
func mappedProfile(
	cfg config.Config,
	profiles map[string]config.Config,
	effort change.Effort,
) string {
	level, ok := change.ParseEffort(string(effort))
	if !ok || level == "" {
		return ""
	}
	name := strings.TrimSpace(cfg.Implement.Effort[string(level)])
	if name == "" || profiles == nil {
		return ""
	}
	if _, ok := profiles[name]; !ok {
		return ""
	}
	return name
}

// effortRoster builds the per-phase lineup the `by effort` style uses. Each
// phase takes the worker, reviewers, and cadence of its own rating's profile;
// an unmapped rating falls back to the run's lineup. used reports whether the
// mapping covers any rating this change uses.
func effortRoster(
	cfg config.Config,
	profiles map[string]config.Config,
	brief *implement.Brief,
) ([]orchestrate.PhaseLineup, bool, error) {
	if brief == nil {
		return nil, false, nil
	}
	roles, err := orchestrate.ResolveRoles(cfg)
	if err != nil {
		return nil, false, err
	}
	roster := make([]orchestrate.PhaseLineup, 0, len(brief.Phases))
	used := mappedProfile(cfg, profiles, brief.Effort) != ""
	for _, phase := range brief.Phases {
		name := mappedProfile(cfg, profiles, brief.PhaseEffort(phase))
		if name == "" {
			roster = append(roster, roles.ForPhase(phase.Number, phase.Name))
			continue
		}
		profileRoles, err := orchestrate.ResolveRoles(profiles[name])
		if err != nil {
			return nil, false, fmt.Errorf("profile %q: %w", name, err)
		}
		lineup := profileRoles.ForPhase(phase.Number, phase.Name)
		lineup.Profile = name
		roster = append(roster, lineup)
		used = true
	}
	return roster, used, nil
}

// effortChoice builds the `by effort` start choice. Its own lineup and final
// gate come from the run's profile; its roster prefills each phase from that
// phase's rating.
func effortChoice(
	cfg config.Config,
	profiles map[string]config.Config,
	brief *implement.Brief,
) (tui.StyleChoice, bool, error) {
	roles, err := orchestrate.ResolveRoles(cfg)
	if err != nil {
		return tui.StyleChoice{}, false, err
	}
	roster, used, err := effortRoster(cfg, profiles, brief)
	if err != nil {
		return tui.StyleChoice{}, false, err
	}
	plan := finalPlanner(cfg, roles)
	final, err := plan(roster)
	if err != nil {
		return tui.StyleChoice{}, false, err
	}
	return tui.StyleChoice{
		Name:      tui.StyleOrchestrated,
		Label:     "by effort",
		Roles:     roles,
		Final:     final,
		FinalPlan: plan,
		Roster:    roster,
		Teams:     cfg.Implement.Teams,
	}, used, nil
}

// startChoices builds every way to start: one session, the current config, and
// each named profile.
func startChoices(
	cfg config.Config,
	profiles map[string]config.Config,
	brief *implement.Brief,
	explicitProfile bool,
) ([]tui.StyleChoice, tui.Selection, error) {
	if cfg.Implement.Style != config.StyleOrchestrated && cfg.DefaultHarness == "" {
		return nil, tui.Selection{}, errors.New(
			"no harness selected; set default_harness or pass --harness",
		)
	}
	styles := make([]tui.StyleChoice, 0, 3+len(profiles))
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
	effort, effortUsed, err := effortChoice(cfg, profiles, brief)
	if err != nil {
		return nil, tui.Selection{}, err
	}
	if effortUsed {
		styles = append(styles, effort)
	}
	roles, err := orchestrate.ResolveRoles(cfg)
	if err != nil {
		return nil, tui.Selection{}, err
	}
	plan := finalPlanner(cfg, roles)
	final, err := plan(nil)
	if err != nil {
		return nil, tui.Selection{}, err
	}
	styles = append(styles, tui.StyleChoice{
		Name:      tui.StyleOrchestrated,
		Label:     "orchestrated",
		Roles:     roles,
		Final:     final,
		FinalPlan: plan,
		Teams:     cfg.Implement.Teams,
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
		profilePlan := finalPlanner(profiles[name], profile)
		profileFinal, err := profilePlan(nil)
		if err != nil {
			return nil, tui.Selection{}, fmt.Errorf("profile %q: %w", name, err)
		}
		styles = append(styles, tui.StyleChoice{
			Name:      tui.StyleOrchestrated,
			Label:     name,
			Profile:   name,
			Roles:     profile,
			Final:     profileFinal,
			FinalPlan: profilePlan,
			Teams:     profiles[name].Implement.Teams,
		})
	}

	initialStyle := tui.StyleSingle
	initialProfile := ""
	if cfg.Implement.Style == config.StyleOrchestrated {
		initialStyle = tui.StyleOrchestrated
		initialProfile = cfg.Implement.Profile
	}
	if effortUsed && !explicitProfile && cfg.Implement.Style == config.StyleOrchestrated {
		initialProfile = ""
	}
	for _, style := range styles {
		if style.Name == initialStyle && style.Profile == initialProfile {
			return styles, tui.Selection{
				Style:   style.Name,
				Profile: style.Profile,
				Roles:   style.Roles,
				Roster:  style.Roster,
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
		Roster:  styles[0].Roster,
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
		writef(c.app.Stdout, "waits on: %s (%s)\n", dep.Slug, dep.State())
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
	var plan *orchestrate.ResumePlan
	if selection != nil {
		plan = selection.Plan
	}
	if flags.resume && plan == nil {
		return errors.New("a resume needs a plan")
	}
	var roles orchestrate.Roles
	var err error
	switch {
	case plan != nil:
		roles = plan.Roles
	case selection != nil && selection.Roles.Worker.Harness != "":
		roles = selection.Roles
	default:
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
	interactive := isTerminalReader(c.app.Stdin) && isTerminal(c.app.Stdout)
	var roster []orchestrate.PhaseLineup
	if plan != nil {
		roster = orchestrate.CloneLineups(plan.Roster)
	} else if selection != nil {
		roster = orchestrate.CloneLineups(selection.Roster)
	}
	wantsPicker := wantsPhasePicker(flags, roster, interactive)

	runCtx, cancel := context.WithCancel(cmd.Context())
	defer cancel()

	var observer orchestrate.Observer
	var selectRoles orchestrate.RolePicker
	var dashboard *tui.Dashboard
	catalog, refresh := c.catalogFor(cfg)
	prices := catalog.Prices()
	if prices == nil {
		prices = c.cachedPrices()
	}
	if ui == config.UIDashboard {
		dashboard = tui.NewDashboard(tui.DashboardOptions{
			Catalog:      catalog,
			Change:       slug,
			Profile:      label,
			Roles:        roles,
			Roster:       roster,
			MaxRounds:    roles.MaxRounds,
			PickPhases:   wantsPicker,
			Stdin:        c.app.Stdin,
			Stdout:       c.app.Stdout,
			Cancel:       cancel,
			Now:          c.app.Now,
			Hold:         interactive,
			HostedAgents: hostedAgents(cfg, c.app.Environ),
			LoadView: func(runID string) (*runview.View, error) {
				return runview.Load(cfg, dir, slug, runID)
			},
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
			label := ""
			if !req.Final {
				label = tui.PhaseLabel(req.Phase, req.PhaseName)
			}
			return tui.PickForPhase(ctx, tui.PickOptions{
				Catalog:     catalog,
				Refresh:     refresh,
				Initial:     req.Current,
				Change:      req.Change,
				Mode:        req.Mode,
				PhaseLabel:  label,
				MaxRounds:   req.MaxRounds,
				Gate:        req.Final,
				FinalVerify: req.FinalVerify,
				Stdin:       c.app.Stdin,
				Stdout:      c.app.Stdout,
			})
		}
	}

	var roleArg *orchestrate.Roles
	var finalArg *orchestrate.FinalLineup
	var rosterArg []orchestrate.PhaseLineup
	teams := flags.teams
	if plan != nil {
		roleArg = nil
		finalArg = nil
		rosterArg = nil
		teams = 0
	} else if selection != nil {
		roleArg = &roles
		finalArg = selection.Final
		rosterArg = roster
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
		Roster:      rosterArg,
		Final:       finalArg,
		SelectRoles: selectRoles,
		Observer:    observer,
		Teams:       teams,
		Plan:        plan,
		Harness:     c.app.Harnesses,
		Prices:      prices,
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

// hostedAgents reports whether the concrete runner shows each agent in its own
// desktop-app pane. Only the Herdr desktop target has that native agent UI; a
// headless run, or Herdr in the multiplexer, keeps the dashboard's inspector.
func hostedAgents(cfg config.Config, environ []string) bool {
	return cfg.Implement.Runner == config.RunnerHerdr && herdr.Detect(environ).Kind == herdr.TargetCore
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
	case config.UIAuto, config.UIDashboard:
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
	if flags.resume {
		run, plan, err := orchestrate.LoadResumePlan(dir, cfg, slug, flags.runID, flags.teams, flags.resumeMaxRounds())
		if err != nil {
			return err
		}
		if err := c.writeDependencyWait(cfg, dir, slug); err != nil {
			return err
		}
		switch {
		case run.Gate != nil && run.Gate.Stage != orchestrate.GateStageApproved:
			stage := run.Gate.Stage
			if stage == "" {
				stage = "pending"
			}
			writef(c.app.Stdout, "resume %s: %s on %s, final gate (%s) round %d\n",
				run.ID, run.Profile, run.Branch, stage, run.Gate.Round)
		case run.Group != nil && run.Group.Integrating:
			writef(c.app.Stdout, "resume %s: %s on %s, integration (%s) round %d\n",
				run.ID, run.Profile, run.Branch, run.Group.Name, run.Group.Round)
		default:
			writef(c.app.Stdout, "resume %s: %s on %s, phase %d task %d round %d\n",
				run.ID, run.Profile, run.Branch, run.Phase, run.Task, run.Round)
		}
		view := loadView(cfg, dir, slug, run.ID)
		if view.Effort != "" {
			if run.Profile != "" {
				writef(c.app.Stdout, "effort %s → profile %s\n", view.Effort, run.Profile)
			} else {
				writef(c.app.Stdout, "effort %s\n", view.Effort)
			}
		}
		writeRolePlan(c.app.Stdout, plan.Roles, plan.Final)
		writeSavedRoster(c.app.Stdout, plan.Roster, hasFinalReviewers(plan.Final),
			viewEfforts(view))
		writeFinalPlan(c.app.Stdout, plan.Final, plan.FinalVerify)
		writeLandPlan(c.app.Stdout, landMode(cfg, run))
		writef(c.app.Stdout, "max rounds %d\n", plan.Roles.MaxRounds)
		writef(c.app.Stdout, "teams %d\n", plan.Teams)
		return nil
	}
	cfg = withResolvedRunner(cfg, c.app.Environ)
	ui, err := resolveUI(cfg, flags.ui, c.app.Stdin, c.app.Stdout)
	if err != nil {
		return err
	}
	ch, proposal, _, todo, err := implement.Validate(change.NewStore(cfg.ChangesDir(dir)), cfg, slug)
	if err != nil {
		return err
	}
	from := 1
	if phase, _, ok := todo.Next(); ok {
		from = phase.Number
	}
	brief := &implement.Brief{
		Change:       ch,
		Phases:       implement.PhasesFrom(todo, from),
		Effort:       change.EffectiveEffort(todo, proposal.Meta),
		DesignEffort: todo.Effort,
	}
	if err := c.writeDependencyWait(cfg, dir, slug); err != nil {
		return err
	}
	if brief.Effort != "" {
		if cfg.Implement.Profile != "" {
			writef(c.app.Stdout, "effort %s → profile %s\n", brief.Effort, cfg.Implement.Profile)
		} else {
			writef(c.app.Stdout, "effort %s\n", brief.Effort)
		}
	}
	if cfg.Implement.Profile != "" {
		if flags.profileSource != "" {
			writef(c.app.Stdout, "profile %s (from %s)\n", cfg.Implement.Profile, flags.profileSource)
		} else {
			writef(c.app.Stdout, "profile %s\n", cfg.Implement.Profile)
		}
	} else {
		writef(c.app.Stdout, "style %s\n", config.StyleOrchestrated)
	}
	effortBrief := brief
	if flags.overridesRoles() {
		effortBrief = nil
	}
	profiles, err := c.effortProfiles(cfg, flags, effortBrief)
	if err != nil {
		return err
	}
	selection, err := defaultSelection(cfg, profiles, effortBrief, flags.profile != "")
	if err != nil {
		return err
	}
	roles := selection.Roles
	roster := selection.Roster
	if len(roster) == 0 {
		roster = make([]orchestrate.PhaseLineup, 0, len(brief.Phases))
		for _, phase := range brief.Phases {
			roster = append(roster, roles.ForPhase(phase.Number, phase.Name))
		}
	}
	final := selection.Final
	writeRolePlan(c.app.Stdout, roles, final)
	writeSavedRoster(c.app.Stdout, roster, hasFinalReviewers(final), todoEfforts(todo))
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

// writeRolePlan prints the worker and reviewers in the plan format. It says
// no review only when no reviewer runs anywhere, including the final gate.
func writeRolePlan(w io.Writer, roles orchestrate.Roles, final *orchestrate.FinalLineup) {
	writef(w, "worker %s\n", roles.Worker)
	for i, reviewer := range roles.Reviewers {
		writef(w, "reviewer %d %s\n", i+1, reviewer)
	}
	if len(roles.Reviewers) == 0 && !hasFinalReviewers(final) {
		writef(w, "no review\n")
	}
}

// writeSavedRoster prints a run's saved phase roster. Efforts maps a phase
// number to its effective rating, so each line can carry the short badge.
func writeSavedRoster(
	w io.Writer,
	roster []orchestrate.PhaseLineup,
	final bool,
	efforts map[int]change.Effort,
) {
	if len(roster) == 0 {
		return
	}
	writef(w, "roster %d\n", len(roster))
	for _, lineup := range roster {
		name := lineup.PhaseName
		if name == "" {
			name = fmt.Sprintf("Phase %d", lineup.Phase)
		}
		if badge := efforts[lineup.Phase].Badge(); badge != "" {
			name += " · " + badge
		}
		summary := orchestrate.LineupSummary(lineup, final)
		if lineup.Profile != "" {
			summary += "; from " + lineup.Profile
		}
		writef(w, "%s · %s\n", name, summary)
	}
}

// hasFinalReviewers reports whether a final gate will run a reviewer.
func hasFinalReviewers(final *orchestrate.FinalLineup) bool {
	return final != nil && len(final.Reviewers) > 0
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
	summary := orchestrate.LineupSummary(lineup, true)
	if final.ReviewersFrom == orchestrate.FinalReviewersFromRun {
		summary += " (from run)"
	}
	writef(w, "final gate · %s\n", summary)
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

// isDir reports whether path exists and is a directory.
func isDir(path string) bool {
	if path == "" {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
