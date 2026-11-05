package cli

import (
	"bytes"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/herdr"
	"github.com/kalverra/good-vibes/internal/orchestrate"
	"github.com/kalverra/good-vibes/internal/tui"
)

// styleNames lists the names in order.
func styleNames(styles []tui.StyleChoice) []string {
	names := make([]string, 0, len(styles))
	for _, style := range styles {
		names = append(names, style.Name)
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

	styles, initial, err := startChoices(cfg, nil)
	require.NoError(t, err)

	assert.Equal(t, tui.StyleSingle, initial.Style)
	assert.Equal(t, "claude", initial.Roles.Worker.Harness)
	names := styleNames(styles)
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

			name, source := runProfile(test.flag, cfg, test.effort)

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

	styles, initial, err := startChoices(cfg, nil)
	require.NoError(t, err)

	assert.Equal(t, tui.StyleOrchestrated, initial.Style)
	assert.Equal(t, orchestrate.Role{Harness: "claude", Tier: "top"}, initial.Roles.Worker)
	assert.Equal(t, []orchestrate.Role{{Harness: "claude", Tier: "mid"}}, initial.Roles.Reviewers)
	assert.Equal(t, 5, initial.Roles.MaxRounds)
	assert.Contains(t, styleNames(styles), tui.StyleOrchestrated)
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

	styles, initial, err := startChoices(cfg, profiles)
	require.NoError(t, err)

	assert.Equal(t, tui.StyleOrchestrated, initial.Style)
	assert.Empty(t, initial.Profile)
	found := false
	for _, style := range styles {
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

	_, initial, err := startChoices(cfg, profiles)
	require.NoError(t, err)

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

	selection, err := defaultSelection(cfg)
	require.NoError(t, err)

	assert.Equal(t, tui.StyleOrchestrated, selection.Style)
	assert.Equal(t, orchestrate.Role{Harness: "claude", Tier: "mid"}, selection.Roles.Worker)
	assert.Equal(t, []orchestrate.Role{{Harness: "claude", Tier: "top"}}, selection.Roles.Reviewers)
	assert.Equal(t, 3, selection.Roles.MaxRounds)
}

func TestStartChoicesNeedsHarness(t *testing.T) {
	t.Parallel()

	_, _, err := startChoices(config.Config{}, nil)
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

func TestShowsPanelPointer(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		ui     string
		target herdr.TargetKind
		state  herdr.ModState
		want   bool
	}{
		{
			name:   "plain in the app with the mod",
			ui:     config.UIPlain,
			target: herdr.TargetCore,
			state:  herdr.StateCurrent,
			want:   true,
		},
		{
			name:   "an outdated mod still has a panel",
			ui:     config.UIPlain,
			target: herdr.TargetCore,
			state:  herdr.StateOutdated,
			want:   true,
		},
		{
			name:   "an edited mod still has a panel",
			ui:     config.UIPlain,
			target: herdr.TargetCore,
			state:  herdr.StateEdited,
			want:   true,
		},
		{
			name:   "a missing mod has no panel",
			ui:     config.UIPlain,
			target: herdr.TargetCore,
			state:  herdr.StateMissing,
		},
		{
			name:   "the dashboard gets no pointer",
			ui:     config.UIDashboard,
			target: herdr.TargetCore,
			state:  herdr.StateCurrent,
		},
		{
			name:   "outside the app",
			ui:     config.UIPlain,
			target: herdr.TargetNone,
			state:  herdr.StateCurrent,
		},
		{
			name:   "the multiplexer",
			ui:     config.UIPlain,
			target: herdr.TargetLegacy,
			state:  herdr.StateCurrent,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, test.want, showsPanelPointer(test.ui, test.target, test.state))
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
			got, err := resolveUI(cfg, test.flag, &bytes.Buffer{}, &bytes.Buffer{})
			if test.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, test.want, got)
		})
	}
}
