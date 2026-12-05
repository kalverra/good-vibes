package orchestrate_test

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/orchestrate"
)

func TestGateChecksProblem(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		cfg      config.Config
		adopted  bool
		want     bool
		wantText []string
	}{
		{
			name: "both gates empty in an un-adopted repo",
			cfg: config.Config{Implement: config.ImplementConfig{
				RequireChecks: true,
			}},
			want: true,
			wantText: []string{
				"no checks in implement.verify",
				"good-vibes.local.toml",
				"implement.require_checks = false",
			},
		},
		{
			name: "both gates empty in an adopted repo",
			cfg: config.Config{Implement: config.ImplementConfig{
				RequireChecks: true,
			}},
			adopted:  true,
			want:     true,
			wantText: []string{"no project checks", "good-vibes guide configure", "implement.require_checks = false"},
		},
		{
			name: "verify has a check",
			cfg: config.Config{Implement: config.ImplementConfig{
				RequireChecks: true,
				Verify:        gateConfig("go test ./..."),
			}},
		},
		{
			name: "only the final gate has a check",
			cfg: config.Config{Implement: config.ImplementConfig{
				RequireChecks: true,
				Final:         config.FinalConfig{Verify: gateConfig("go test ./...")},
			}},
		},
		{
			name: "the switch turns it off",
			cfg: config.Config{Implement: config.ImplementConfig{
				RequireChecks: false,
			}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			problem := orchestrate.GateChecksProblem(tt.cfg, tt.adopted)
			if !tt.want {
				assert.Nil(t, problem)
				return
			}
			require.NotNil(t, problem)
			for _, want := range tt.wantText {
				assert.Contains(t, problem.Text, want)
			}
		})
	}
}

func TestStartRefusesNewRunWithNoChecks(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.RequireChecks = true

	run, _, err := startRun(t, dir, cfg, &fakeHarness{}, false)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "project checks: neither implement.verify nor implement.final.verify has a check")
	assert.Contains(t, err.Error(), "next: no checks in implement.verify")
	assert.Nil(t, run)
	assert.NoDirExists(t, filepath.Join(dir, ".good-vibes", "worktrees"))
	assert.NoFileExists(t, filepath.Join(dir, ".good-vibes", "runs", runSlug+".lock"))
	runs, listErr := orchestrate.NewStore(dir).List()
	require.NoError(t, listErr)
	assert.Empty(t, runs, "a refused start creates no run record")
}

func TestStartListsProjectChecksWithFailingPreCheck(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.RequireChecks = true
	cfg.Implement.PreChecks = preCheckConfig("focus")
	var calls []preCheckCall

	run, _, err := startWithPreChecks(
		t,
		dir,
		cfg,
		&fakeHarness{},
		nil,
		recordPreChecks(&calls, errors.New("exit status 1"), "focus gate denied this change"),
	)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "focus: exit status 1")
	assert.Contains(t, err.Error(), "project checks: neither implement.verify nor implement.final.verify has a check")
	assert.Nil(t, run)
	assert.Len(t, calls, 1)
	assert.NoDirExists(t, filepath.Join(dir, ".good-vibes", "worktrees"))
}

func TestStartAllowsNewRunWithoutChecksWhenNotRequired(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.RequireChecks = false

	run, output, err := startRun(t, dir, cfg, &fakeHarness{}, false)

	require.NoError(t, err, output)
	require.NotNil(t, run)
	assert.Equal(t, orchestrate.Done, run.Status)
}

func TestResumeAllowsRunWithoutChecks(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	stopped := startBlockedRun(t, dir, cfg, orchestrate.Roles{
		Worker:    orchestrate.Role{Harness: "claude", Tier: "mid"},
		Reviewers: []orchestrate.Role{{Harness: "claude", Tier: "top"}},
		MaxRounds: 3,
	})
	cfg.Implement.RequireChecks = true

	run, output, err := startRun(t, dir, cfg, &fakeHarness{}, true)

	require.NoError(t, err, output)
	require.NotNil(t, run)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.NotEmpty(t, stopped.ID)
}
