package orchestrate_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/orchestrate"
)

func baseConfig(t *testing.T) config.Config {
	t.Helper()
	dir := t.TempDir()
	loaded, err := config.Load(config.Options{
		Dir:            dir,
		UserConfigPath: dir + "/absent.toml",
		Environ:        []string{},
	})
	if err != nil {
		panic(err)
	}
	cfg := loaded.Config
	cfg.DefaultHarness = "claude"
	return cfg
}

func TestResolveRolesDefaults(t *testing.T) {
	t.Parallel()
	cfg := baseConfig(t)

	roles, err := orchestrate.ResolveRoles(cfg)
	require.NoError(t, err)
	assert.Equal(t, orchestrate.Role{Harness: "claude", Tier: "mid"}, roles.Worker)
	assert.Equal(t, []orchestrate.Role{{Harness: "claude", Tier: "top"}}, roles.Reviewers)
	assert.Equal(t, 3, roles.MaxRounds)
	assert.Equal(t, config.CadenceChange, roles.Cadence, "the run setting is the default cadence")
}

func TestResolveRolesFromConfig(t *testing.T) {
	t.Parallel()
	cfg := baseConfig(t)
	cfg.Implement.Worker = "claude@claude-opus-4-1"
	cfg.Implement.Reviewers = []string{"opencode:mid", "agy:fast"}
	cfg.Implement.MaxRounds = 5

	roles, err := orchestrate.ResolveRoles(cfg)
	require.NoError(t, err)
	assert.Equal(t, orchestrate.Role{Harness: "claude", Model: "claude-opus-4-1"}, roles.Worker)
	assert.Equal(t, []orchestrate.Role{
		{Harness: "opencode", Tier: "mid"},
		{Harness: "agy", Tier: "fast"},
	}, roles.Reviewers)
	assert.Equal(t, 5, roles.MaxRounds)
}

func TestResolveRolesReviewersInheritWorkerHarness(t *testing.T) {
	t.Parallel()
	cfg := baseConfig(t)
	cfg.Implement.Worker = "opencode:top"
	cfg.Implement.Reviewers = []string{"mid"}

	roles, err := orchestrate.ResolveRoles(cfg)
	require.NoError(t, err)
	assert.Equal(t, orchestrate.Role{Harness: "opencode", Tier: "top"}, roles.Worker)
	assert.Equal(t, []orchestrate.Role{{Harness: "opencode", Tier: "mid"}}, roles.Reviewers)
}

func TestResolveRolesWithoutReviewers(t *testing.T) {
	t.Parallel()
	cfg := baseConfig(t)
	cfg.Implement.Reviewers = []string{}

	roles, err := orchestrate.ResolveRoles(cfg)
	require.NoError(t, err)
	assert.Empty(t, roles.Reviewers)
}

func TestResolveRolesErrors(t *testing.T) {
	t.Parallel()

	t.Run("worker names no harness", func(t *testing.T) {
		t.Parallel()
		cfg := baseConfig(t)
		cfg.DefaultHarness = ""

		_, err := orchestrate.ResolveRoles(cfg)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "implement.worker")
		assert.Contains(t, err.Error(), "no harness")
	})

	t.Run("bad reviewer", func(t *testing.T) {
		t.Parallel()
		cfg := baseConfig(t)
		cfg.Implement.Reviewers = []string{"claude:"}

		_, err := orchestrate.ResolveRoles(cfg)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "implement.reviewers[0]")
		assert.Contains(t, err.Error(), "no tier")
	})

	t.Run("zero rounds", func(t *testing.T) {
		t.Parallel()
		cfg := baseConfig(t)
		cfg.Implement.MaxRounds = 0

		_, err := orchestrate.ResolveRoles(cfg)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "implement.max_rounds")
	})

	t.Run("duplicate reviewers", func(t *testing.T) {
		t.Parallel()
		cfg := baseConfig(t)
		cfg.Implement.Reviewers = []string{"top", "claude:top"}

		_, err := orchestrate.ResolveRoles(cfg)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "two reviewers")
	})
}

func TestResolveFinalRolesInheritsLastPhase(t *testing.T) {
	t.Parallel()
	cfg := baseConfig(t)
	last := orchestrate.Roles{
		Worker:    orchestrate.Role{Harness: "opencode", Tier: "top"},
		MaxRounds: 4,
	}

	final, err := orchestrate.ResolveFinalRoles(cfg, last, nil)
	require.NoError(t, err)
	assert.Equal(t, last.Worker, final.Worker)
	assert.Equal(t, 4, final.MaxRounds)
}

func TestResolveFinalRolesFromConfig(t *testing.T) {
	t.Parallel()
	cfg := baseConfig(t)
	cfg.Implement.Final.Worker = "claude@claude-opus-4-1"
	cfg.Implement.Final.Reviewers = []string{"opencode:top", "agy"}
	cfg.Implement.Final.MaxRounds = 3
	last := orchestrate.Roles{
		Worker:    orchestrate.Role{Harness: "opencode", Tier: "top"},
		MaxRounds: 4,
	}

	final, err := orchestrate.ResolveFinalRoles(cfg, last, nil)
	require.NoError(t, err)
	assert.Equal(t, orchestrate.Role{Harness: "claude", Model: "claude-opus-4-1"}, final.Worker)
	assert.Equal(t, []orchestrate.Role{
		{Harness: "opencode", Tier: "top"},
		{Harness: "agy"},
	}, final.Reviewers)
	assert.Equal(t, 3, final.MaxRounds)
}

func TestResolveFinalRolesFallsBackToRunReviewers(t *testing.T) {
	t.Parallel()
	cfg := baseConfig(t)
	cfg.Implement.Final.Reviewers = nil
	last := orchestrate.Roles{
		Worker:    orchestrate.Role{Harness: "claude"},
		MaxRounds: 2,
	}
	fallback := []orchestrate.Role{{Harness: "opencode", Tier: "top"}}

	final, err := orchestrate.ResolveFinalRoles(cfg, last, fallback)
	require.NoError(t, err)
	assert.Equal(t, fallback, final.Reviewers)
	assert.Equal(t, "run", final.ReviewersFrom)
}

func TestResolveFinalRolesConfigReviewersWinOverFallback(t *testing.T) {
	t.Parallel()
	cfg := baseConfig(t)
	cfg.Implement.Final.Reviewers = []string{"opencode:mid"}
	last := orchestrate.Roles{
		Worker:    orchestrate.Role{Harness: "claude"},
		MaxRounds: 2,
	}

	final, err := orchestrate.ResolveFinalRoles(
		cfg, last, []orchestrate.Role{{Harness: "opencode", Tier: "top"}},
	)
	require.NoError(t, err)
	assert.Equal(t, []orchestrate.Role{{Harness: "opencode", Tier: "mid"}}, final.Reviewers)
	assert.Equal(t, "final", final.ReviewersFrom)
}

func TestResolveFinalRolesReviewersInheritWorkerHarness(t *testing.T) {
	t.Parallel()
	cfg := baseConfig(t)
	cfg.Implement.Final.Reviewers = []string{"top"}

	final, err := orchestrate.ResolveFinalRoles(cfg, orchestrate.Roles{
		Worker:    orchestrate.Role{Harness: "opencode", Tier: "top"},
		MaxRounds: 2,
	}, nil)
	require.NoError(t, err)
	assert.Equal(t, []orchestrate.Role{
		{Harness: "opencode", Tier: "top"},
	}, final.Reviewers)
}

func TestResolveFinalRolesErrors(t *testing.T) {
	t.Parallel()

	t.Run("worker names no harness", func(t *testing.T) {
		t.Parallel()
		cfg := baseConfig(t)
		cfg.DefaultHarness = ""
		cfg.Implement.Final.Worker = "top"

		_, err := orchestrate.ResolveFinalRoles(cfg, orchestrate.Roles{}, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "implement.final.worker")
		assert.Contains(t, err.Error(), "no harness")
	})

	t.Run("no round budget", func(t *testing.T) {
		t.Parallel()
		cfg := baseConfig(t)
		cfg.Implement.MaxRounds = 0

		_, err := orchestrate.ResolveFinalRoles(cfg, orchestrate.Roles{
			Worker: orchestrate.Role{Harness: "claude"},
		}, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "implement.final.max_rounds")
	})

	t.Run("duplicate reviewers", func(t *testing.T) {
		t.Parallel()
		cfg := baseConfig(t)
		cfg.Implement.Final.Reviewers = []string{"claude:top", "claude:top"}

		_, err := orchestrate.ResolveFinalRoles(cfg, orchestrate.Roles{
			Worker:    orchestrate.Role{Harness: "claude"},
			MaxRounds: 2,
		}, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "implement.final.reviewers has two reviewers")
	})
}

func TestParseRole(t *testing.T) {
	t.Parallel()
	known := map[string]bool{"claude": true, "opencode": true, "agy": true}

	tests := []struct {
		name  string
		raw   string
		want  orchestrate.Role
		error string
	}{
		{
			name: "bare tier",
			raw:  "top",
			want: orchestrate.Role{Harness: "claude", Tier: "top"},
		},
		{
			name: "bare harness",
			raw:  "opencode",
			want: orchestrate.Role{Harness: "opencode"},
		},
		{
			name: "harness and tier",
			raw:  "opencode:fast",
			want: orchestrate.Role{Harness: "opencode", Tier: "fast"},
		},
		{
			name: "exact model",
			raw:  "claude@claude-opus-4-1",
			want: orchestrate.Role{Harness: "claude", Model: "claude-opus-4-1"},
		},
		{
			name: "exact model with slashes",
			raw:  "opencode@anthropic/claude-sonnet-4.5",
			want: orchestrate.Role{Harness: "opencode", Model: "anthropic/claude-sonnet-4.5"},
		},
		{
			name: "bare harness effort",
			raw:  "claude#medium",
			want: orchestrate.Role{Harness: "claude", Effort: "medium"},
		},
		{
			name: "tier and effort",
			raw:  "claude:top#high",
			want: orchestrate.Role{Harness: "claude", Tier: "top", Effort: "high"},
		},
		{
			name: "model and effort",
			raw:  "claude@claude-sonnet-5-5#low",
			want: orchestrate.Role{Harness: "claude", Model: "claude-sonnet-5-5", Effort: "low"},
		},
		{
			name: "provider model and effort",
			raw:  "opencode@anthropic/claude-sonnet-5-5#xhigh",
			want: orchestrate.Role{
				Harness: "opencode",
				Model:   "anthropic/claude-sonnet-5-5",
				Effort:  "xhigh",
			},
		},
		{
			name: "bare tier and effort",
			raw:  "top#max",
			want: orchestrate.Role{Harness: "claude", Tier: "top", Effort: "max"},
		},
		{
			name: "spaces around the effort",
			raw:  " claude:top # high ",
			want: orchestrate.Role{Harness: "claude", Tier: "top", Effort: "high"},
		},
		{
			name:  "missing model",
			raw:   "claude@",
			error: "no model",
		},
		{
			name:  "missing tier",
			raw:   "claude:",
			error: "no tier",
		},
		{
			name:  "missing effort",
			raw:   "top#",
			error: "no effort",
		},
		{
			name:  "unknown effort",
			raw:   "top#extreme",
			error: "must be low, medium, high, xhigh, or max",
		},
		{
			name:  "effort without a role",
			raw:   "#high",
			error: "no harness",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := orchestrate.ParseRole(tt.raw, "claude", known)
			if tt.error != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.error)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestRoleString(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "claude", orchestrate.Role{Harness: "claude"}.String())
	assert.Equal(t, "claude:top", orchestrate.Role{Harness: "claude", Tier: "top"}.String())
	assert.Equal(t, "claude@opus", orchestrate.Role{Harness: "claude", Model: "opus"}.String())
	assert.Equal(t, "claude#medium", orchestrate.Role{Harness: "claude", Effort: "medium"}.String())
	assert.Equal(t, "claude:top#high", orchestrate.Role{Harness: "claude", Tier: "top", Effort: "high"}.String())
	assert.Equal(t, "claude@opus#max", orchestrate.Role{Harness: "claude", Model: "opus", Effort: "max"}.String())
}

func TestRolesEqualConsidersEffort(t *testing.T) {
	t.Parallel()
	base := orchestrate.Roles{
		Worker:    orchestrate.Role{Harness: "claude", Tier: "mid", Effort: "medium"},
		Reviewers: []orchestrate.Role{{Harness: "claude", Tier: "top", Effort: "high"}},
		MaxRounds: 3,
	}

	same := base
	require.True(t, base.Equal(same))

	workerEffort := base
	workerEffort.Worker.Effort = "high"
	assert.False(t, base.Equal(workerEffort))

	reviewerEffort := base
	reviewerEffort.Reviewers = []orchestrate.Role{{Harness: "claude", Tier: "top", Effort: "max"}}
	assert.False(t, base.Equal(reviewerEffort))
}

func TestRoleJSONRoundTrip(t *testing.T) {
	t.Parallel()
	role := orchestrate.Role{Harness: "opencode", Model: "anthropic/claude-sonnet-5-5", Effort: "xhigh"}
	data, err := json.Marshal(role)
	require.NoError(t, err)
	assert.Contains(t, string(data), `"effort":"xhigh"`)

	var got orchestrate.Role
	require.NoError(t, json.Unmarshal(data, &got))
	assert.Equal(t, role, got)

	var legacy orchestrate.Role
	require.NoError(t, json.Unmarshal(
		[]byte(`{"harness":"claude","tier":"top"}`), &legacy,
	))
	assert.Equal(t, orchestrate.Role{Harness: "claude", Tier: "top"}, legacy)
	assert.Empty(t, legacy.Effort, "an old state file keeps the harness default")

	empty, err := json.Marshal(orchestrate.Role{Harness: "claude"})
	require.NoError(t, err)
	assert.NotContains(t, string(empty), `"effort"`)
}

func TestRolesValidateDuplicates(t *testing.T) {
	t.Parallel()
	roles := orchestrate.Roles{
		Worker:    orchestrate.Role{Harness: "claude"},
		Reviewers: []orchestrate.Role{{Harness: "claude", Model: "opus"}, {Harness: "claude", Model: "opus"}},
		MaxRounds: 3,
	}
	err := roles.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "implement.reviewers")
	assert.Contains(t, err.Error(), "two reviewers")

	roles.Reviewers[1] = orchestrate.Role{Harness: "claude", Tier: "mid"}
	require.NoError(t, roles.Validate())

	// The same model at two efforts is two reviewers, while the same model and
	// effort is one reviewer listed twice.
	roles.Reviewers = []orchestrate.Role{
		{Harness: "claude", Tier: "top", Effort: "medium"},
		{Harness: "claude", Tier: "top", Effort: "max"},
	}
	require.NoError(t, roles.Validate())
	roles.Reviewers[1].Effort = "medium"
	err = roles.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "two reviewers")
}
