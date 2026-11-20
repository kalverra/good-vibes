package cli

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/implement"
	"github.com/kalverra/good-vibes/internal/orchestrate"
	"github.com/kalverra/good-vibes/internal/tui"
)

// styleNames lists the names in order.
func styleNames(choices []orchestrate.StartChoice) []string {
	names := make([]string, 0, len(choices))
	for _, choice := range choices {
		names = append(names, choice.Style)
	}
	return names
}

func TestPrintRunSummaryPrintsTheBody(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	store := orchestrate.NewStore(dir)
	run, err := store.New("rate-limit-api", "", time.Now())
	require.NoError(t, err)
	summary := "---\nslug: rate-limit-api\nrun: " + run.ID + "\noutcome: done\n---\n\n" +
		"# Run summary: rate-limit-api\n\n## Outcome\n\n- Status: done\n"
	require.NoError(t, fsx.WriteFile(
		filepath.Join(store.Dir(run.ID), change.SummaryFile),
		[]byte(summary),
	))

	var out bytes.Buffer
	c := &command{app: App{Stdout: &out, Stderr: &out}}
	c.printRunSummary(dir, run)

	assert.NotContains(t, out.String(), "outcome: done", "front matter stays in the file")
	assert.Contains(t, out.String(), "# Run summary: rate-limit-api")
	assert.Contains(t, out.String(), "- Status: done")
}

func TestStartChoicesIncludesSingleAndOrchestrated(t *testing.T) {
	t.Parallel()
	cfg := config.Config{
		DefaultHarness: "claude",
		Implement: config.ImplementConfig{
			Style:     config.StyleSession,
			Worker:    "mid",
			Reviewers: []string{"top"},
			MaxRounds: 3,
		},
	}

	plan, err := orchestrate.PlanStart(orchestrate.StartInput{Config: cfg})
	require.NoError(t, err)
	initial := plan.Default()

	assert.Equal(t, tui.StyleSingle, initial.Style)
	assert.Equal(t, "claude", initial.Roles.Worker.Harness)
	names := styleNames(plan.Choices)
	assert.Contains(t, names, tui.StyleSingle)
	assert.Contains(t, names, tui.StyleOrchestrated)
}

func TestImplementFlagsBecomeConfigKeys(t *testing.T) {
	t.Parallel()
	flags := implementFlags{
		harness:      "opencode",
		style:        config.StyleOrchestrated,
		worker:       "claude@opus",
		reviewers:    []string{"opencode:mid", "claude:top"},
		maxRounds:    5,
		maxRoundsSet: true,
		teams:        3,
		teamsSet:     true,
	}

	assert.Equal(t, map[string]string{
		"default_harness":      "opencode",
		"implement.style":      config.StyleOrchestrated,
		"implement.worker":     "claude@opus",
		"implement.reviewers":  `["opencode:mid", "claude:top"]`,
		"implement.max_rounds": "5",
		"implement.teams":      "3",
	}, flags.configFlags())
}

func TestImplementFlagsImplyOrchestrated(t *testing.T) {
	t.Parallel()
	flags := implementFlags{worker: "claude@opus"}
	assert.Equal(t, config.StyleOrchestrated, flags.configFlags()["implement.style"])

	noReviewers := implementFlags{noReviewers: true}
	assert.Equal(t, "[]", noReviewers.configFlags()["implement.reviewers"])

	teams := implementFlags{teams: 3, teamsSet: true}
	assert.Equal(t, config.StyleOrchestrated, teams.configFlags()["implement.style"])
	assert.True(t, teams.impliesOrchestrated())
	assert.False(t, teams.impliesNewRun(), "a resume accepts a new team count")

	maxRounds := implementFlags{maxRounds: 4, maxRoundsSet: true}
	assert.Equal(t, config.StyleOrchestrated, maxRounds.configFlags()["implement.style"])
	assert.True(t, maxRounds.impliesOrchestrated())
	assert.False(t, maxRounds.impliesNewRun(), "a resume accepts a new max-rounds")
	assert.Equal(t, 4, maxRounds.resumeMaxRounds())
}

func TestRunProfilePrecedence(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		flag       string
		effort     change.Effort
		mapping    map[string]string
		configured string
		wantName   string
		wantSource string
	}{
		{
			name: "plain settings",
		},
		{
			name:       "implement.profile",
			configured: "steady",
			wantName:   "steady",
			wantSource: "implement.profile",
		},
		{
			name:       "--profile",
			flag:       "quick",
			configured: "steady",
			wantName:   "quick",
			wantSource: "--profile",
		},
		{
			name:       "--profile beats a mapped rating",
			flag:       "quick",
			effort:     change.EffortHard,
			mapping:    map[string]string{"hard": "careful"},
			configured: "steady",
			wantName:   "quick",
			wantSource: "--profile",
		},
		{
			name:       "a mapped rating beats implement.profile",
			effort:     change.EffortHard,
			mapping:    map[string]string{"hard": "careful"},
			configured: "steady",
			wantName:   "careful",
			wantSource: "effort hard",
		},
		{
			name:       "a mapped rating wins when implement.profile matches",
			effort:     change.EffortHard,
			mapping:    map[string]string{"hard": "steady"},
			configured: "steady",
			wantName:   "steady",
			wantSource: "effort hard",
		},
		{
			name:       "an unmapped rating falls back to implement.profile",
			effort:     change.EffortMedium,
			mapping:    map[string]string{"hard": "careful"},
			configured: "steady",
			wantName:   "steady",
			wantSource: "implement.profile",
		},
		{
			name:       "an unrated change falls back to implement.profile",
			mapping:    map[string]string{"hard": "careful"},
			configured: "steady",
			wantName:   "steady",
			wantSource: "implement.profile",
		},
		{
			name:       "an unmapped rating with no configured profile uses the plain settings",
			effort:     change.EffortMedium,
			mapping:    map[string]string{"hard": "careful"},
			wantName:   "",
			wantSource: "",
		},
		{
			name:       "an unknown rating is unmapped",
			effort:     change.Effort("EPIC"),
			mapping:    map[string]string{"hard": "careful"},
			configured: "steady",
			wantName:   "steady",
			wantSource: "implement.profile",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			cfg := config.Config{
				Implement: config.ImplementConfig{
					Profile: test.configured,
					Effort:  test.mapping,
				},
			}

			name, source := orchestrate.RunProfile(test.flag, cfg, test.effort)

			assert.Equal(t, test.wantName, name)
			assert.Equal(t, test.wantSource, source)
		})
	}
}

func TestStartChoicesUsesConfigRoles(t *testing.T) {
	t.Parallel()
	cfg := config.Config{
		DefaultHarness: "claude",
		Implement: config.ImplementConfig{
			Style:     config.StyleOrchestrated,
			Worker:    "top",
			Reviewers: []string{"mid"},
			MaxRounds: 5,
		},
	}

	plan, err := orchestrate.PlanStart(orchestrate.StartInput{Config: cfg})
	require.NoError(t, err)
	initial := plan.Default()

	assert.Equal(t, tui.StyleOrchestrated, initial.Style)
	assert.Equal(t, orchestrate.Role{Harness: "claude", Tier: "top"}, initial.Roles.Worker)
	assert.Equal(t, []orchestrate.Role{{Harness: "claude", Tier: "mid"}}, initial.Roles.Reviewers)
	assert.Equal(t, 5, initial.Roles.MaxRounds)
	assert.Contains(t, styleNames(plan.Choices), tui.StyleOrchestrated)
}

func TestStartChoicesIncludesProfiles(t *testing.T) {
	t.Parallel()
	cfg := config.Config{
		DefaultHarness: "claude",
		Implement: config.ImplementConfig{
			Style:     config.StyleOrchestrated,
			Worker:    "mid",
			Reviewers: []string{"top"},
			MaxRounds: 3,
			Profiles: map[string]config.ProfileConfig{
				"careful": {MaxRounds: 5, Reviewers: []string{"top", "mid"}},
			},
		},
	}
	profiles := map[string]config.Config{
		"careful": {
			DefaultHarness: "claude",
			Implement: config.ImplementConfig{
				Style:     config.StyleOrchestrated,
				Profile:   "careful",
				Worker:    "mid",
				Reviewers: []string{"top", "mid"},
				MaxRounds: 5,
			},
		},
	}

	plan, err := orchestrate.PlanStart(orchestrate.StartInput{Config: cfg, Profiles: profiles})
	require.NoError(t, err)
	initial := plan.Default()

	assert.Equal(t, tui.StyleOrchestrated, initial.Style)
	assert.Empty(t, initial.Profile)
	found := false
	for _, style := range plan.Choices {
		if style.Profile == "careful" {
			found = true
			assert.Equal(t, "careful", style.Label)
			assert.Equal(t, 5, style.Roles.MaxRounds)
			assert.Len(t, style.Roles.Reviewers, 2)
		}
	}
	assert.True(t, found, "the profile has its own start choice")
}

func TestStartChoicesSelectsConfiguredProfile(t *testing.T) {
	t.Parallel()
	cfg := config.Config{
		DefaultHarness: "claude",
		Implement: config.ImplementConfig{
			Style:     config.StyleOrchestrated,
			Profile:   "careful",
			Worker:    "mid",
			Reviewers: []string{"top"},
			MaxRounds: 3,
		},
	}
	profiles := map[string]config.Config{
		"careful": {
			DefaultHarness: "claude",
			Implement: config.ImplementConfig{
				Style:     config.StyleOrchestrated,
				Profile:   "careful",
				Worker:    "top",
				Reviewers: []string{"mid"},
				MaxRounds: 5,
			},
		},
	}

	plan, err := orchestrate.PlanStart(orchestrate.StartInput{Config: cfg, Profiles: profiles})
	require.NoError(t, err)
	initial := plan.Default()

	assert.Equal(t, tui.StyleOrchestrated, initial.Style)
	assert.Equal(t, "careful", initial.Profile)
	assert.Equal(t, 5, initial.Roles.MaxRounds)
	assert.Equal(t, orchestrate.Role{Harness: "claude", Tier: "top"}, initial.Roles.Worker)
}

func TestDefaultSelectionOrchestrated(t *testing.T) {
	t.Parallel()
	cfg := config.Config{
		DefaultHarness: "claude",
		Implement: config.ImplementConfig{
			Style:     config.StyleOrchestrated,
			Worker:    "mid",
			Reviewers: []string{"top"},
			MaxRounds: 3,
		},
	}

	plan, err := orchestrate.PlanStart(orchestrate.StartInput{Config: cfg})
	require.NoError(t, err)
	selection := plan.Default()

	assert.Equal(t, tui.StyleOrchestrated, selection.Style)
	assert.Equal(t, orchestrate.Role{Harness: "claude", Tier: "mid"}, selection.Roles.Worker)
	assert.Equal(t, []orchestrate.Role{{Harness: "claude", Tier: "top"}}, selection.Roles.Reviewers)
	assert.Equal(t, 3, selection.Roles.MaxRounds)
}

func TestStartChoicesNeedsHarness(t *testing.T) {
	t.Parallel()

	_, err := orchestrate.PlanStart(orchestrate.StartInput{Config: config.Config{}})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no harness selected")
}

func TestWantsPhasePicker(t *testing.T) {
	t.Parallel()
	roster := []orchestrate.PhaseLineup{{
		Phase:  1,
		Worker: orchestrate.Role{Harness: "claude"},
	}}

	tests := []struct {
		name        string
		flags       implementFlags
		roster      []orchestrate.PhaseLineup
		interactive bool
		want        bool
	}{
		{
			name:        "interactive run without a roster",
			interactive: true,
			want:        true,
		},
		{
			name:        "a saved roster is silent",
			roster:      roster,
			interactive: true,
			want:        false,
		},
		{
			name:        "pick-phases overrides a roster",
			flags:       implementFlags{pickPhases: true},
			roster:      roster,
			interactive: true,
			want:        true,
		},
		{
			name:        "no terminal means no picker",
			roster:      roster,
			interactive: false,
			want:        false,
		},
		{
			name:        "no-pick wins",
			flags:       implementFlags{noPick: true},
			interactive: true,
			want:        false,
		},
		{
			name:        "an explicit worker turns the picker off",
			flags:       implementFlags{worker: "claude"},
			interactive: true,
			want:        false,
		},
		{
			name:        "an explicit reviewer turns the picker off",
			flags:       implementFlags{reviewers: []string{"claude"}},
			interactive: true,
			want:        false,
		},
		{
			name:        "no reviewers turns the picker off",
			flags:       implementFlags{noReviewers: true},
			interactive: true,
			want:        false,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, test.want, wantsPhasePicker(test.flags, test.roster, test.interactive))
		})
	}
}

func TestResolveRunner(t *testing.T) {
	t.Parallel()
	core := []string{"HC_TERMINAL_ID=t16"}
	legacy := []string{"HERDR_ENV=1", "HERDR_PANE_ID=w1:p1"}
	tests := []struct {
		name    string
		runner  string
		app     string
		environ []string
		want    string
	}{
		{
			name:    "auto in the app with setup on",
			runner:  config.RunnerAuto,
			app:     config.HerdrAppOn,
			environ: core,
			want:    config.RunnerHerdr,
		},
		{
			name:    "an empty runner means auto",
			runner:  "",
			app:     config.HerdrAppOn,
			environ: core,
			want:    config.RunnerHerdr,
		},
		{
			name:    "auto in the app before setup",
			runner:  config.RunnerAuto,
			app:     config.HerdrAppAsk,
			environ: core,
			want:    config.RunnerHeadless,
		},
		{
			name:    "auto in the app with setup off",
			runner:  config.RunnerAuto,
			app:     config.HerdrAppOff,
			environ: core,
			want:    config.RunnerHeadless,
		},
		{
			name:    "auto outside the app",
			runner:  config.RunnerAuto,
			app:     config.HerdrAppOn,
			environ: []string{},
			want:    config.RunnerHeadless,
		},
		{
			name:    "auto in the multiplexer",
			runner:  config.RunnerAuto,
			app:     config.HerdrAppOn,
			environ: legacy,
			want:    config.RunnerHeadless,
		},
		{
			name:    "explicit herdr outside the app",
			runner:  config.RunnerHerdr,
			app:     config.HerdrAppOff,
			environ: []string{},
			want:    config.RunnerHerdr,
		},
		{
			name:    "explicit headless in the app with setup on",
			runner:  config.RunnerHeadless,
			app:     config.HerdrAppOn,
			environ: core,
			want:    config.RunnerHeadless,
		},
		{
			name:    "explicit herdr in the multiplexer",
			runner:  config.RunnerHerdr,
			app:     config.HerdrAppOn,
			environ: legacy,
			want:    config.RunnerHerdr,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			cfg := config.Config{
				Herdr:     config.HerdrConfig{App: test.app},
				Implement: config.ImplementConfig{Runner: test.runner},
			}

			assert.Equal(t, test.want, resolveRunner(cfg, test.environ))
		})
	}
}

func TestHostedAgents(t *testing.T) {
	t.Parallel()
	core := []string{"HC_TERMINAL_ID=t16"}
	legacy := []string{"HERDR_ENV=1", "HERDR_PANE_ID=w1:p1"}
	tests := []struct {
		name    string
		runner  string
		environ []string
		want    bool
	}{
		{
			name:    "desktop Herdr runs agents in native panes",
			runner:  config.RunnerHerdr,
			environ: core,
			want:    true,
		},
		{
			name:    "desktop headless keeps the dashboard inspector",
			runner:  config.RunnerHeadless,
			environ: core,
			want:    false,
		},
		{
			name:    "legacy multiplexer Herdr keeps the dashboard inspector",
			runner:  config.RunnerHerdr,
			environ: legacy,
			want:    false,
		},
		{
			name:    "Herdr outside Herdr keeps the dashboard inspector",
			runner:  config.RunnerHerdr,
			environ: []string{},
			want:    false,
		},
		{
			name:    "an unresolved runner keeps the dashboard inspector",
			runner:  config.RunnerAuto,
			environ: core,
			want:    false,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			cfg := config.Config{Implement: config.ImplementConfig{Runner: test.runner}}

			assert.Equal(t, test.want, hostedAgents(cfg, test.environ))
		})
	}
}

func TestResolveUI(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		cfgUI   string
		runner  string
		flag    string
		tty     bool
		want    string
		wantErr bool
	}{
		{
			name:   "non-terminal defaults to plain even in auto",
			cfgUI:  config.UIAuto,
			runner: config.RunnerHeadless,
			want:   config.UIPlain,
		},
		{
			name:   "non-terminal with herdr runner defaults to plain",
			cfgUI:  config.UIAuto,
			runner: config.RunnerHerdr,
			want:   config.UIPlain,
		},
		{
			name:   "auto on a terminal in the app resolves to dashboard",
			cfgUI:  config.UIAuto,
			runner: config.RunnerHerdr,
			tty:    true,
			want:   config.UIDashboard,
		},
		{
			name:   "explicit plain flag on a terminal in the app resolves to plain",
			cfgUI:  config.UIAuto,
			runner: config.RunnerHerdr,
			flag:   config.UIPlain,
			tty:    true,
			want:   config.UIPlain,
		},
		{
			name:   "explicit plain flag returns plain",
			flag:   config.UIPlain,
			runner: config.RunnerHeadless,
			want:   config.UIPlain,
		},
		{
			name:   "explicit plain config returns plain",
			cfgUI:  config.UIPlain,
			runner: config.RunnerHeadless,
			want:   config.UIPlain,
		},
		{
			name:    "invalid flag reports error",
			flag:    "matrix",
			wantErr: true,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			cfg := config.Config{
				Implement: config.ImplementConfig{
					UI:     test.cfgUI,
					Runner: test.runner,
				},
			}
			var stdin io.Reader = &bytes.Buffer{}
			var stdout io.Writer = &bytes.Buffer{}
			if test.tty {
				// /dev/null is a character device, which satisfies the terminal stat check without needing a pty.
				devNull, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
				require.NoError(t, err)
				defer func() { _ = devNull.Close() }()
				stdin, stdout = devNull, devNull
			}
			got, err := resolveUI(cfg, test.flag, stdin, stdout)
			if test.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, test.want, got)
		})
	}
}

// effortProfiles is the profile map the `by effort` tests share.
func effortProfiles() map[string]config.Config {
	return map[string]config.Config{
		"quick": {
			DefaultHarness: "claude",
			Implement: config.ImplementConfig{
				Style:         config.StyleOrchestrated,
				Profile:       "quick",
				Worker:        "claude@quick-worker",
				Reviewers:     []string{"claude@quick-reviewer"},
				MaxRounds:     2,
				ReviewCadence: config.CadenceChange,
			},
		},
		"careful": {
			DefaultHarness: "claude",
			Implement: config.ImplementConfig{
				Style:         config.StyleOrchestrated,
				Profile:       "careful",
				Worker:        "claude@careful-worker",
				Reviewers:     []string{"claude@careful-reviewer"},
				MaxRounds:     5,
				ReviewCadence: config.CadencePhase,
			},
		},
	}
}

// effortConfig is the run config the `by effort` tests share.
func effortConfig() config.Config {
	return config.Config{
		DefaultHarness: "claude",
		Implement: config.ImplementConfig{
			Style:         config.StyleOrchestrated,
			Profile:       "quick",
			Worker:        "claude@run-worker",
			Reviewers:     []string{"claude@run-reviewer"},
			MaxRounds:     3,
			ReviewCadence: config.CadenceChange,
			Effort: map[string]string{
				"easy": "quick",
				"hard": "careful",
			},
			Profiles: map[string]config.ProfileConfig{
				"quick":   {},
				"careful": {},
			},
		},
	}
}

// effortBrief is a three-phase change: easy by inheritance, hard by its own
// rating, and a valid but unmapped medium phase.
func effortBrief() *implement.Brief {
	return &implement.Brief{
		Effort:       change.EffortEasy,
		DesignEffort: change.EffortEasy,
		Phases: []change.Phase{
			{Name: "Phase 1: Storage", Number: 1},
			{Name: "Phase 2: API", Number: 2, Effort: change.EffortHard},
			{Name: "Phase 3: Docs", Number: 3, Effort: change.EffortMedium},
		},
	}
}

func TestEffortRosterMapsEachPhase(t *testing.T) {
	t.Parallel()
	plan, err := orchestrate.PlanStart(orchestrate.StartInput{
		Config:   effortConfig(),
		Profiles: effortProfiles(),
		Brief:    effortBrief(),
	})
	require.NoError(t, err)
	roster := plan.Default().Roster
	require.Len(t, roster, 3)

	first, ok := orchestrate.FindLineup(roster, 1)
	require.True(t, ok)
	assert.Equal(t, "quick", first.Profile)
	assert.Equal(t, "quick-worker", first.Worker.Model, "an unrated phase inherits the design rating")
	assert.Equal(t, "quick-reviewer", first.Reviewers[0].Model)
	assert.Equal(t, config.CadenceChange, first.Cadence)

	second, ok := orchestrate.FindLineup(roster, 2)
	require.True(t, ok)
	assert.Equal(t, "careful", second.Profile, "a hard phase takes the hard profile")
	assert.Equal(t, "careful-worker", second.Worker.Model)
	assert.Equal(t, "careful-reviewer", second.Reviewers[0].Model)
	assert.Equal(t, config.CadencePhase, second.Cadence)

	third, ok := orchestrate.FindLineup(roster, 3)
	require.True(t, ok)
	assert.Empty(t, third.Profile, "an unmapped rating uses the run lineup")
	assert.Equal(t, "run-worker", third.Worker.Model)
	assert.Equal(t, "run-reviewer", third.Reviewers[0].Model)
}

func TestEffortChoiceSkipsWhenNoRatingMaps(t *testing.T) {
	t.Parallel()
	cfg := effortConfig()
	cfg.Implement.Effort = map[string]string{"medium": "careful"}
	brief := effortBrief()
	brief.Effort = change.EffortHard
	brief.DesignEffort = change.EffortHard
	brief.Phases = brief.Phases[:1]

	plan, err := orchestrate.PlanStart(orchestrate.StartInput{
		Config:   cfg,
		Profiles: effortProfiles(),
		Brief:    brief,
	})
	require.NoError(t, err)
	for _, choice := range plan.Choices {
		assert.NotEqual(t, "by effort", choice.Label)
	}
}

func TestDefaultSelectionMatchesEffortChoice(t *testing.T) {
	t.Parallel()
	cfg := effortConfig()
	profiles := effortProfiles()
	brief := effortBrief()

	plan, err := orchestrate.PlanStart(orchestrate.StartInput{
		Config:   cfg,
		Profiles: profiles,
		Brief:    brief,
	})
	require.NoError(t, err)
	initial := plan.Default()
	var byEffort orchestrate.StartChoice
	found := false
	for _, style := range plan.Choices {
		if style.Label == "by effort" {
			byEffort = style
			found = true
			break
		}
	}
	require.True(t, found, "the start screen offers the by effort choice")
	assert.Equal(t, byEffort.Roster, initial.Roster, "by effort is the initial selection")
	assert.Equal(t, "run-worker", initial.Roles.Worker.Model, "its lineup comes from the run profile")

	selection := plan.Default()
	assert.Equal(t, byEffort.Roster, selection.Roster, "--no-pick and --print use the same roster")
	assert.Equal(t, initial.Roles, selection.Roles)
	assert.Equal(t, initial.Final, selection.Final)
}

func TestDefaultSelectionHonorsExplicitProfile(t *testing.T) {
	t.Parallel()
	cfg := effortConfig()

	plan, err := orchestrate.PlanStart(orchestrate.StartInput{
		Config:          cfg,
		Profiles:        effortProfiles(),
		Brief:           effortBrief(),
		ExplicitProfile: true,
	})
	require.NoError(t, err)
	selection := plan.Default()
	assert.Equal(t, "quick", selection.Profile)
	assert.Empty(t, selection.Roster, "--profile keeps every phase on the run lineup")
}
