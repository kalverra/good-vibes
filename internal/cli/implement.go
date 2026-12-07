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
	"github.com/kalverra/good-vibes/internal/check"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/gitx"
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
	harness        string
	style          string
	profile        string
	pair           string
	worker         string
	reviewers      []string
	noReviewers    bool
	effort         string
	maxRounds      int
	maxRoundsSet   bool
	teams          int
	teamsSet       bool
	ui             string
	noPick         bool
	pickPhases     bool
	print          bool
	resume         bool
	acceptFindings bool
	runID          string
	// profileSource names where the chosen profile came from, for --print.
	profileSource string
}

// orchestratedEffortError says how to ask for effort in a run, where each role
// carries its own level.
const orchestratedEffortError = "--effort applies to a single session; " +
	"put #<effort> on --worker and --reviewer for an orchestrated run"

func (c *command) implementCmd() *cobra.Command {
	var flags implementFlags
	cmd := &cobra.Command{
		Use:   "implement <slug>",
		Short: "Start a session or an orchestrated run",
		Long: "On a terminal, opens the single-column Launchpad first: the run preset, the run-wide worker\n" +
			"and reviewers, the cadence, any team count, and the next phase and task. Choose one\n" +
			"interactive session or an orchestrated run; each profile and resolved pair adds its own\n" +
			"entry. Press p for the Phase Customizer table to inspect every phase and override one row,\n" +
			"or w and r for the Model Picker. Confirming saves the roster; phase boundaries follow it.\n" +
			"Use --pick-phases to ask at each boundary instead. --print writes the prompt or run plan and\n" +
			"changes nothing.\n\n" +
			"Set implement.style or pass --style to choose without the screen. --profile, --pair, --worker,\n" +
			"--reviewer, --no-reviewers, --max-rounds, and --teams imply an orchestrated run.\n\n" +
			"Pass --effort to set the reasoning level of a single interactive session; it wins over the\n" +
			"role's own effort. An orchestrated run rejects it, because every role carries its own level:\n" +
			"add #low, #medium, #high, #xhigh, or #max to --worker and --reviewer, as in claude:top#high.\n" +
			"A role without a suffix uses the harness default, except final reviewers, which fall back to\n" +
			"implement.final.effort.",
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
						"--profile, --pair, --worker, --reviewer, --no-reviewers, --max-rounds, and --teams need an " +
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
			if err := c.writeManagedNotes(dir); err != nil {
				return err
			}
			if flags.print {
				if flags.resume || loaded.Config.Implement.Style == config.StyleOrchestrated {
					if flags.effort != "" {
						return errors.New(orchestratedEffortError)
					}
					return c.printRunPlan(loaded, dir, slug, flags)
				}
				return c.printPrompt(store, loaded.Config, dir, slug, flags)
			}
			if err := implement.CheckDependencies(dir, loaded.Config, slug); err != nil {
				return err
			}
			if flags.resume {
				if flags.effort != "" {
					return errors.New(orchestratedEffortError)
				}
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

			prepared, err := c.prepareStart(loaded, dir, slug, flags, false)
			if err != nil {
				return err
			}
			c.maybeOfferHerdrSetup(&loaded.Config)
			selection, err := c.chooseStart(cmd.Context(), loaded, slug, prepared, flags)
			if err != nil {
				if errors.Is(err, tui.ErrCanceled) {
					writef(c.app.Stdout, "canceled\n")
					return nil
				}
				return err
			}
			if selection.Style == tui.StyleSingle {
				return c.runSingle(cmd.Context(), store, loaded.Config, dir, slug, selection.Roles.Worker, flags.effort)
			}
			if flags.effort != "" {
				return errors.New(orchestratedEffortError)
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
		&flags.pair,
		"pair",
		"",
		"named worker-and-reviewer pair from implement.pairs",
	)
	cmd.Flags().StringVar(
		&flags.worker,
		"worker",
		"",
		"worker agent: harness, harness:tier, or harness@model; add #<effort> to set a level",
	)
	cmd.Flags().StringArrayVar(
		&flags.reviewers,
		"reviewer",
		nil,
		"reviewer agent (repeatable): harness, harness:tier, or harness@model; add #<effort> to set a level",
	)
	cmd.Flags().BoolVar(&flags.noReviewers, "no-reviewers", false, "run without reviewers")
	cmd.Flags().StringVar(
		&flags.effort,
		"effort",
		"",
		"single-session reasoning level: low, medium, high, xhigh, or max",
	)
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
	cmd.Flags().BoolVar(
		&flags.acceptFindings,
		"accept-findings",
		false,
		"accept the final gate's open findings as follow-ups and approve without another review",
	)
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
	return f.profile != "" || f.pair != "" || f.worker != "" || len(f.reviewers) > 0 || f.noReviewers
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
	f.effort = strings.TrimSpace(f.effort)
	if err := config.ValidateEffort("--effort", f.effort); err != nil {
		return err
	}
	if f.teamsSet && f.teams < 1 {
		return errors.New("--teams must be at least 1")
	}
	if f.maxRoundsSet && f.maxRounds < 1 {
		return errors.New("--max-rounds must be at least 1")
	}
	if f.runID != "" {
		f.resume = true
	}
	// Accepting a spent final gate's findings is a resume choice too, and the
	// stop reason names it without --resume. It still picks a run by id.
	if f.acceptFindings {
		f.resume = true
	}
	if f.runID != "" && (f.style != "" || f.profile != "") {
		return errors.New("--run continues a run; leave --style and --profile off")
	}
	if f.resume && f.impliesNewRun() {
		return errors.New(
			"--profile, --pair, --worker, --reviewer, and --no-reviewers apply to a new run; " +
				"change agents in the resume preview or at the phase prompt",
		)
	}
	if f.pair != "" && f.overridesRoles() {
		return errors.New(
			"--pair sets the worker and reviewers; leave --worker, --reviewer, and --no-reviewers off",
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

// startFlags returns the flags PrepareStart reads.
func (f implementFlags) startFlags() orchestrate.StartFlags {
	return orchestrate.StartFlags{
		Profile:   f.profile != "",
		MaxRounds: f.maxRoundsSet,
		Pair:      f.pair,
		SetsRoles: f.overridesRoles(),
	}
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

// startInputs is a prepared start plus the catalog the screen renders it with.
type startInputs struct {
	orchestrate.PreparedStart
	catalog     tui.Catalog
	refresh     func(context.Context) (tui.Catalog, error)
	opensScreen bool
}

// prepareStart gathers a new run's plan, brief, and warnings. It loads each
// profile only when the start screen will open, and always builds the catalog
// that supplies the machine facts planning reads.
func (c *command) prepareStart(
	loaded config.Loaded,
	dir, slug string,
	flags implementFlags,
	allowDone bool,
) (startInputs, error) {
	cfg := loaded.Config
	interactive := isTerminalReader(c.app.Stdin) && isTerminal(c.app.Stdout)
	opens := !flags.print && !flags.noPick && (interactive || c.app.Preview != nil)
	var profiles map[string]config.Config
	var profileLoaded map[string]config.Loaded
	profileOrigins := make(map[string]map[string]config.Origin, len(profileLoaded))
	if opens {
		var err error
		profileLoaded, err = c.profileConfigs(cfg, flags)
		if err != nil {
			return startInputs{}, err
		}
		profiles = make(map[string]config.Config, len(profileLoaded))
		profileOrigins = make(map[string]map[string]config.Origin, len(profileLoaded))
		for name, profile := range profileLoaded {
			profiles[name] = profile.Config
			profileOrigins[name] = profile.Origins
		}
	}
	catalog, refresh := c.catalogFor(cfg)
	prepared, err := orchestrate.PrepareStart(orchestrate.StartRequest{
		Config:         cfg,
		Changes:        change.NewStore(cfg.ChangesDir(dir)),
		Slug:           slug,
		Profiles:       profiles,
		Origins:        loaded.Origins,
		ProfileOrigins: profileOrigins,
		Flags:          flags.startFlags(),
		Runs:           orchestrate.NewStore(dir),
		Machine:        catalog,
		AllowDone:      allowDone,
		Adopted:        config.HasProjectFile(dir),
	})
	if err != nil {
		return startInputs{}, err
	}
	// Each choice can carry a risk overlay or a profile's final gate, so report
	// the checks that choice would actually execute. A named profile reads its
	// own origins; every other choice reads the base config's.
	for i := range prepared.Plan.Choices {
		choice := &prepared.Plan.Choices[i]
		source := loaded
		if choice.Profile != "" {
			if profile, ok := profileLoaded[choice.Profile]; ok {
				source = profile
			}
		}
		if choice.FinalConfig != nil {
			source.Config.Implement.Final = *choice.FinalConfig
		}
		choice.ChecksFrom = source.ChecksFromText()
	}
	return startInputs{
		PreparedStart: prepared,
		catalog:       catalog,
		refresh:       refresh,
		opensScreen:   opens,
	}, nil
}

// chooseStart renders a prepared start and opens the start screen when the
// streams allow it. Otherwise it returns the selection the config implies.
func (c *command) chooseStart(
	ctx context.Context,
	loaded config.Loaded,
	slug string,
	in startInputs,
	flags implementFlags,
) (*tui.Selection, error) {
	cfg := loaded.Config
	interactive := isTerminalReader(c.app.Stdin) && isTerminal(c.app.Stdout)
	initial := in.Plan.Default()
	if !in.opensScreen {
		if !interactive {
			writeWarnings(c.app.Stdout, in.Warnings)
		}
		return &tui.Selection{
			Style:       initial.Style,
			Profile:     initial.Profile,
			Roles:       initial.Roles,
			Roster:      initial.Roster,
			Final:       initial.Final,
			Pair:        initial.Pair,
			FinalConfig: initial.FinalConfig,
			Teams:       initial.Teams,
		}, nil
	}
	opts := tui.PickOptions{
		Catalog:       in.catalog,
		Refresh:       in.refresh,
		Change:        slug,
		Mode:          initial.Profile,
		ProfileName:   cfg.Implement.Profile,
		ProfileSource: flags.profileSource,
		Brief:         in.Brief,
		Start:         &in.Plan,
		Stdin:         c.app.Stdin,
		Stdout:        c.app.Stdout,
	}
	return c.openPreview(ctx, opts)
}

// profileConfigs reloads the merged config once per named profile, so the
// start screen can show each profile's lineup and where its checks came from.
func (c *command) profileConfigs(cfg config.Config, flags implementFlags) (map[string]config.Loaded, error) {
	names := make([]string, 0, len(cfg.Implement.Profiles))
	for name := range cfg.Implement.Profiles {
		names = append(names, name)
	}
	sort.Strings(names)
	configs := make(map[string]config.Loaded, len(names))
	for _, name := range names {
		loaded, _, err := c.loadWith(name, flags.configFlags())
		if err != nil {
			return nil, fmt.Errorf("profile %q: %w", name, err)
		}
		configs[name] = loaded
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
	resume, err := orchestrate.LoadResume(dir, cfg, slug, flags.runID, flags.teams, flags.resumeMaxRounds())
	if err != nil {
		return nil, err
	}
	run, plan, pos := resume.Run, resume.Plan, resume.Position
	plan.AcceptFindings = flags.acceptFindings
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
	if pos.Stage == "" {
		brief.Focus(run.Phase, run.Task)
	}
	catalog, refresh := c.catalogFor(cfg)
	// A read failure only costs the screen its progress columns, so the resume
	// still opens with the saved position.
	view, viewErr := runview.Load(cfg, dir, slug, run.ID)
	if viewErr != nil {
		view = nil
	}
	return c.openPreview(ctx, tui.PickOptions{
		Catalog: catalog,
		Refresh: refresh,
		Change:  slug,
		Mode:    label,
		Brief:   brief,
		Plan:    &plan,
		Start: &orchestrate.StartPlan{
			Choices: []orchestrate.StartChoice{{
				Style:   orchestrate.StyleOrchestrated,
				Label:   label,
				Profile: profile,
				Roles:   plan.Roles,
				Teams:   plan.Teams,
			}},
		},
		Resume: &tui.ResumeInfo{
			ID:         run.ID,
			Phase:      run.Phase,
			Task:       run.Task,
			Round:      pos.Round,
			Stage:      pos.Stage,
			StopReason: run.StopReason,
			DocsPass:   cfg.Implement.Final.DocsPass,
			View:       view,
		},
		Stdin:  c.app.Stdin,
		Stdout: c.app.Stdout,
	})
}

// positionLabel words a resume's saved position for --print.
func positionLabel(run *orchestrate.Run, pos orchestrate.ResumePosition) string {
	switch pos.Stage {
	case orchestrate.ResumeStageFinalGate:
		return fmt.Sprintf(
			"final gate (%s) round %d", pos.GateStage, pos.Round,
		)
	case orchestrate.ResumeStageIntegration:
		return fmt.Sprintf("integration (%s) round %d", pos.Group, pos.Round)
	default:
		return fmt.Sprintf(
			"phase %d task %d round %d", run.Phase, run.Task, pos.Round,
		)
	}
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

// withRunProfile reloads config with the profile an orchestrated new run
// picked. The flag wins, then implement.profile. A resume keeps the profile the
// saved run started with.
func (c *command) withRunProfile(
	loaded config.Loaded,
	dir, _ string,
	flags *implementFlags,
) (config.Loaded, string, error) {
	if flags.resume || loaded.Config.Implement.Style != config.StyleOrchestrated {
		return loaded, dir, nil
	}
	profile, source := orchestrate.RunProfile(flags.profile, loaded.Config)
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

// writeManagedNotes reports stale repo copies on stderr before the plan or the
// start screen. The lines match `check`, but they never stop a run: the copies
// only say which binary wrote the skills and the AGENTS.md block.
func (c *command) writeManagedNotes(dir string) error {
	findings, err := check.Managed(check.Options{ProjectDir: dir, Version: c.app.Version})
	if err != nil {
		return err
	}
	for _, finding := range findings {
		writef(c.app.Stderr, "note: %s: %s\n", finding.Rule, finding.Message)
	}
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

// ensurePrivatePaths hides run state and the local config in the repository's
// info/exclude, so a repo that never ran init keeps them out of git status.
// A write failure is a warning: a visible file is worse than a hidden one, but
// the session or run still starts.
func (c *command) ensurePrivatePaths(dir string) {
	repo := gitx.New(dir)
	if !repo.IsRepo() {
		return
	}
	root, err := repo.Root()
	if err != nil {
		c.warnPrivatePaths(err)
		return
	}
	entries, err := privateExcludeEntries(root, dir)
	if err != nil {
		c.warnPrivatePaths(err)
		return
	}
	if _, err := repo.EnsureExcluded(entries...); err != nil {
		c.warnPrivatePaths(err)
	}
}

// warnPrivatePaths reports a failed exclude write without stopping the run.
func (c *command) warnPrivatePaths(err error) {
	writef(c.app.Stderr, "warning: keep run state out of git: %v\n", err)
}

// privateExcludeEntries returns the repo-root-relative exclude entries for a
// project at dir. A project in a subdirectory gets its own prefix, so the
// rules hide only that project's run state and local file.
func privateExcludeEntries(root, dir string) ([]string, error) {
	resolvedRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, err
	}
	resolvedDir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return nil, err
	}
	project, err := filepath.Rel(resolvedRoot, resolvedDir)
	if err != nil {
		return nil, err
	}
	prefix := ""
	if project != "." {
		if project == ".." || strings.HasPrefix(project, ".."+string(filepath.Separator)) {
			return nil, fmt.Errorf("%s is outside the repository at %s", dir, root)
		}
		prefix = "/" + filepath.ToSlash(project)
	}
	return []string{prefix + "/.good-vibes/", prefix + "/good-vibes.local.toml"}, nil
}

// runSingle starts one interactive harness session. The effort flag wins over
// the role's own effort; an empty result uses the harness default.
func (c *command) runSingle(
	ctx context.Context,
	store *change.Store,
	cfg config.Config,
	dir, slug string,
	role orchestrate.Role,
	effort string,
) error {
	c.ensurePrivatePaths(dir)
	plan, err := implement.Prepare(store, cfg, slug, role.Harness)
	if err != nil {
		return err
	}
	if err := implement.RunPreChecks(ctx, implement.PreCheckOptions{
		Dir:    dir,
		Checks: cfg.Implement.PreChecks,
		Warn:   func(line string) { writef(c.app.Stdout, "%s\n", line) },
	}); err != nil {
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
	if effort == "" {
		effort = role.Effort
	}
	result, err := adapter.Run(ctx, harness.Request{
		Dir:         dir,
		Prompt:      plan.Prompt,
		Mode:        harness.Interactive,
		Permissions: harness.Edit,
		Model:       role.ModelFor(harnessOptions(cfg, plan.Harness).Tiers),
		Effort:      effort,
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
	if selection == nil {
		return errors.New("a run needs a selection")
	}
	c.ensurePrivatePaths(dir)
	plan := selection.Plan
	if flags.resume && plan == nil {
		return errors.New("a resume needs a plan")
	}
	if selection.FinalConfig != nil {
		cfg.Implement.Final = *selection.FinalConfig
	}
	var roles orchestrate.Roles
	if plan != nil {
		roles = plan.Roles
	} else {
		roles = selection.Roles
		if roles.Worker.Harness == "" {
			return errors.New("a run needs roles")
		}
	}
	label := cfg.Implement.Profile
	if selection.Profile != "" {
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
	} else {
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
	provider, err := c.resolvePublishProvider(cfg.Publish, true)
	if err != nil {
		return err
	}
	run, err := orchestrate.Start(runCtx, orchestrate.Options{
		ProjectDir:  dir,
		Config:      cfg,
		Slug:        slug,
		Mode:        label,
		Roles:       roleArg,
		Roster:      rosterArg,
		Final:       finalArg,
		Pair:        selection.Pair,
		SelectRoles: selectRoles,
		Observer:    observer,
		Teams:       teams,
		Plan:        plan,
		Harness:     c.app.Harnesses,
		Provider:    provider,
		Prices:      prices,
		Now:         c.app.Now,
		Environ:     c.app.Environ,
		Stdout:      c.app.Stdout,
		Stderr:      c.app.Stderr,
	})
	// Release the terminal before the report, and print it only after the
	// dashboard's final frame or the plain stream has ended.
	if dashboard != nil {
		dashboard.Close()
	}
	// Ship first, so the one report names the sync and what the recipe did.
	shipErr := c.shipRun(dir, cfg, run, interactive)
	c.printRunReport(cfg, dir, run)
	if err != nil {
		return err
	}
	return shipErr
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
	loaded config.Loaded,
	dir, slug string,
	flags implementFlags,
) error {
	cfg := loaded.Config
	if flags.resume {
		resume, err := orchestrate.LoadResume(dir, cfg, slug, flags.runID, flags.teams, flags.resumeMaxRounds())
		if err != nil {
			return err
		}
		run, plan := resume.Run, resume.Plan
		plan.AcceptFindings = flags.acceptFindings
		if err := c.writeDependencyWait(cfg, dir, slug); err != nil {
			return err
		}
		writef(c.app.Stdout, "resume %s: %s on %s, %s\n",
			run.ID, run.Profile, run.Branch, positionLabel(run, resume.Position))
		writePairPlan(c.app.Stdout, run.Pair)
		view := loadView(cfg, dir, slug, run.ID)
		ratings := view.Ratings
		phaseRatings := viewRatings(view)
		catalog, _ := c.catalogFor(cfg)
		writePairWarnings(c.app.Stdout, catalog, run.Pair, string(ratings.Risk))
		if line := formatRatings(ratings); line != "" {
			writef(c.app.Stdout, "%s\n", line)
		}
		writeRolePlan(c.app.Stdout, plan.Roles, plan.Final)
		writeRatingRoster(c.app.Stdout, plan.Roster, hasFinalReviewers(plan.Final), phaseRatings)
		writeFinalPlan(c.app.Stdout, plan.Final, plan.FinalVerify)
		writeShipPlan(c.app.Stdout, orchestrate.PolicyFor(run, cfg).Ship)
		writef(c.app.Stdout, "max rounds %d\n", plan.Roles.MaxRounds)
		writef(c.app.Stdout, "teams %d\n", plan.Teams)
		return nil
	}
	cfg = withResolvedRunner(cfg, c.app.Environ)
	ui, err := resolveUI(cfg, flags.ui, c.app.Stdin, c.app.Stdout)
	if err != nil {
		return err
	}
	prepared, err := c.prepareStart(loaded, dir, slug, flags, true)
	if err != nil {
		return err
	}
	brief, todo := prepared.Brief, prepared.Todo
	if err := c.writeDependencyWait(cfg, dir, slug); err != nil {
		return err
	}
	if line := formatRatings(brief.Ratings); line != "" {
		writef(c.app.Stdout, "%s\n", line)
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
	choice := prepared.Plan.Default()
	if choice.FinalConfig != nil {
		cfg.Implement.Final = *choice.FinalConfig
	}
	writePairPlan(c.app.Stdout, choice.Pair)
	writeWarnings(c.app.Stdout, prepared.Warnings)
	roles := choice.Roles
	roster := choice.FillRoster(brief.Phases)
	final := choice.Final
	writeRolePlan(c.app.Stdout, roles, final)
	writeRatingRoster(c.app.Stdout, roster, hasFinalReviewers(final), todoRatings(todo))
	writeFinalPlan(c.app.Stdout, final, cfg.Implement.Final.Verify)
	writef(c.app.Stdout, "%s\n", choice.ChecksFrom)
	if choice.Gate != nil {
		writef(c.app.Stdout, "blocked: %s\n", choice.Gate.Text)
	}
	writeShipPlan(c.app.Stdout, orchestrate.PolicyFor(nil, cfg).Ship)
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

// writeWarnings prints the non-blocking notes about a run's lineup.
func writeWarnings(w io.Writer, warnings []orchestrate.Warning) {
	for _, warning := range warnings {
		writef(w, "warning: %s\n", warning.Text)
	}
}

// writePairWarnings prints the non-blocking notes about a run's pair, so a
// resume without a start screen still says what the lineup risks. It prints
// nothing when no pair applies.
func writePairWarnings(w io.Writer, machine orchestrate.Machine, pair *orchestrate.PairRecord, risk string) {
	if pair == nil {
		return
	}
	writeWarnings(w, orchestrate.PairWarnings(machine, orchestrate.Pair{
		Worker:    pair.Worker,
		Reviewers: pair.Reviewers,
	}, risk))
}

// writePairPlan prints the pair a run starts from and where it came from. It
// prints nothing when no pair applies.
func writePairPlan(w io.Writer, pair *orchestrate.PairRecord) {
	if pair == nil {
		return
	}
	writef(w, "pair %s\n", pairLine(pair))
}

// pairLine names a pair and its source. An edited pair has no configured name,
// so it reads as the source itself.
func pairLine(pair *orchestrate.PairRecord) string {
	name := pair.Name
	if name == "" {
		name = pair.Source
	}
	if name == pair.Source {
		return name
	}
	return name + " (from " + pair.Source + ")"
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

// formatRatings formats complexity and risk levels, omitting empty axes.
func formatRatings(r change.Ratings) string {
	var parts []string
	if r.Complexity != "" {
		parts = append(parts, "complexity "+string(r.Complexity))
	}
	if r.Risk != "" {
		parts = append(parts, "risk "+string(r.Risk))
	}
	return strings.Join(parts, ", ")
}

// todoRatings maps every design phase number to its own ratings.
func todoRatings(todo *change.Todo) map[int]change.Ratings {
	if todo == nil {
		return nil
	}
	ratings := make(map[int]change.Ratings, len(todo.Phases))
	for _, phase := range todo.Phases {
		ratings[phase.Number] = phase.Ratings()
	}
	return ratings
}

// writeRatingRoster prints a run's saved phase roster with complexity/risk badges.
func writeRatingRoster(
	w io.Writer,
	roster []orchestrate.PhaseLineup,
	final bool,
	ratings map[int]change.Ratings,
) {
	writeRosterLines(w, roster, final, func(phase int) string {
		if badges := ratings[phase].Badges(); badges != "" {
			return "[" + badges + "]"
		}
		return ""
	})
}

func writeRosterLines(
	w io.Writer,
	roster []orchestrate.PhaseLineup,
	final bool,
	badgeFor func(phase int) string,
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
		if badge := badgeFor(lineup.Phase); badge != "" {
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
	switch final.ReviewersFrom {
	case orchestrate.FinalReviewersFromRun:
		summary += " (from run)"
	case orchestrate.FinalReviewersFromPair:
		summary += " (from pair)"
	}
	if note := orchestrate.FinalWorkerNote(final); note != "" {
		summary += "; " + note
	}
	writef(w, "final gate · %s\n", summary)
	if verify.Empty() {
		writef(w, "final verify none\n")
		return
	}
	writef(w, "final verify %s\n", strings.Join(verify.Commands(), "; "))
}

// writeShipPlan prints the recipe the run follows when it ends.
func writeShipPlan(w io.Writer, recipe []string) {
	if len(recipe) == 0 {
		writef(w, "ship []\n")
		return
	}
	writef(w, "ship %s\n", strings.Join(recipe, ", "))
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
