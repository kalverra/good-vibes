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
	"github.com/kalverra/good-vibes/internal/orchestrate"
)

func TestPrintRunReportIsShortAndPointsAtTheSummary(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	store := orchestrate.NewStore(dir)
	run, err := store.New("rate-limit-api", "", time.Now())
	require.NoError(t, err)
	run.Status = orchestrate.Done
	run.Gate = &orchestrate.GateState{
		Stage:    orchestrate.GateStageApproved,
		Round:    1,
		Verdicts: []orchestrate.GateVerdict{{Reviewer: "claude:top", Approved: true}},
	}
	summary := "---\nslug: rate-limit-api\n---\n\n# Run summary: rate-limit-api\n\n## Phases\n\nLong handoff text.\n"
	require.NoError(t, fsx.WriteFile(
		filepath.Join(store.Dir(run.ID), change.SummaryFile),
		[]byte(summary),
	))

	var out bytes.Buffer
	c := &command{app: App{Stdout: &out, Stderr: &out}}
	c.printRunReport(config.Config{}, dir, run)

	assert.NotContains(t, out.String(), "Long handoff text", "the summary body stays in its file")
	assert.NotContains(t, out.String(), "# Run summary")
	assert.Contains(t, out.String(), "✓ rate-limit-api done")
	assert.Contains(t, out.String(), "1 of 1 approved")
	assert.Contains(t, out.String(), "summary  "+filepath.Join(".good-vibes", "runs", run.ID, change.SummaryFile))
	assert.NotContains(t, out.String(), "resume:")
}

func TestPrintRunReportOffersResumeForAStoppedRun(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	run, err := orchestrate.NewStore(dir).New("rate-limit-api", "", time.Now())
	require.NoError(t, err)
	run.Status = orchestrate.Stopped
	run.StopReason = "max rounds reached"

	var out bytes.Buffer
	c := &command{app: App{Stdout: &out, Stderr: &out}}
	c.printRunReport(config.Config{}, dir, run)

	assert.Contains(t, out.String(), "stopped: max rounds reached")
	assert.Contains(t, out.String(), "resume: good-vibes implement rate-limit-api --run "+run.ID)
}

func TestPrintRunReportShowsBlockerRecovery(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "changes", "rate-limit-api"), 0o750))
	run, err := orchestrate.NewStore(dir).New("rate-limit-api", "", time.Now())
	require.NoError(t, err)
	run.Status = orchestrate.Stopped
	run.StopReason = "reviewer-2 needs you: Should the check include generated files?"
	run.Pending = "reviewer-2"
	run.Blocker = &orchestrate.Blocker{
		Role:     "reviewer-2",
		Agent:    "rate-limit-api-reviewer-2-phase1",
		Question: "Should the check include generated files?",
		Remedy:   "Answer yes to include them.",
	}
	require.NoError(t, orchestrate.NewStore(dir).Save(run))

	var out bytes.Buffer
	c := &command{app: App{
		Stdout:  &out,
		Stderr:  &out,
		Environ: []string{"HERDR_ENV=1", "HERDR_PANE_ID=p1"},
	}}
	c.printRunReport(config.Config{Change: config.ChangeConfig{Dir: "changes"}}, dir, run)

	text := out.String()
	assert.Contains(t, text, "■ rate-limit-api stopped")
	assert.Contains(t, text, "blocked  reviewer-2 in Herdr agent rate-limit-api-reviewer-2-phase1")
	assert.Contains(t, text, "question Should the check include generated files?")
	assert.Contains(t, text, "remedy   Answer yes to include them.")
	assert.Contains(t, text, "next     Answer the reviewer, then resume.")
	assert.Contains(t, text, "open     herdr agent focus rate-limit-api-reviewer-2-phase1")
	assert.Contains(t, text, "resume: good-vibes implement rate-limit-api --run "+run.ID)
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
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			cfg := config.Config{
				Implement: config.ImplementConfig{
					Profile: test.configured,
				},
			}

			name, source := orchestrate.RunProfile(test.flag, cfg)

			assert.Equal(t, test.wantName, name)
			assert.Equal(t, test.wantSource, source)
		})
	}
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

func TestPrivateExcludeEntries(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	sub := filepath.Join(root, "service")
	require.NoError(t, os.MkdirAll(sub, 0o750))

	entries, err := privateExcludeEntries(root, root)
	require.NoError(t, err)
	assert.Equal(t, []string{"/.good-vibes/", "/good-vibes.local.toml"}, entries)

	entries, err = privateExcludeEntries(root, sub)
	require.NoError(t, err)
	assert.Equal(t, []string{"/service/.good-vibes/", "/service/good-vibes.local.toml"}, entries)

	_, err = privateExcludeEntries(sub, root)
	require.Error(t, err, "a directory outside the repo root has no entry")
}
