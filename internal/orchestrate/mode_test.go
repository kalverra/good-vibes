package orchestrate_test

import (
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

func TestResolvePresets(t *testing.T) {
	t.Parallel()
	cfg := baseConfig(t)

	_, err := orchestrate.ResolveMode(cfg, "") // implement.mode is empty
	require.Error(t, err)
	assert.Contains(t, err.Error(), "--mode")

	cfg.Implement.Mode = "balanced"
	balanced, err := orchestrate.ResolveMode(cfg, "")
	require.NoError(t, err)
	assert.Equal(t, "balanced", balanced.Name)
	assert.Equal(t, orchestrate.Role{Harness: "claude", Tier: "mid"}, balanced.Worker)
	assert.Equal(t, []orchestrate.Role{{Harness: "claude", Tier: "top"}}, balanced.Reviewers)
	assert.Equal(t, 3, balanced.MaxRounds)

	intense, err := orchestrate.ResolveMode(cfg, "intense")
	require.NoError(t, err)
	assert.Equal(t, "top", intense.Worker.Tier)
	assert.Len(t, intense.Reviewers, 2)
	assert.Equal(t, 4, intense.MaxRounds)

	simple, err := orchestrate.ResolveMode(cfg, "simple")
	require.NoError(t, err)
	assert.Empty(t, simple.Reviewers)
}

func TestResolveModeErrors(t *testing.T) {
	t.Parallel()
	cfg := baseConfig(t)

	_, err := orchestrate.ResolveMode(cfg, "enormous")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unknown mode")
	assert.Contains(t, err.Error(), "balanced")

	cfg.DefaultHarness = ""
	_, err = orchestrate.ResolveMode(cfg, "balanced")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no worker harness")
}

func TestResolveCustomModes(t *testing.T) {
	t.Parallel()
	cfg := baseConfig(t)
	cfg.Implement.Modes = map[string]config.ModeConfig{
		"review-heavy": {
			Extends:   "balanced",
			Worker:    "claude:top",
			Reviewers: []string{"top", "opencode:mid"},
			MaxRounds: 5,
		},
		"bare": {},
	}

	mode, err := orchestrate.ResolveMode(cfg, "review-heavy")
	require.NoError(t, err)
	assert.Equal(t, "review-heavy", mode.Name)
	assert.Equal(t, orchestrate.Role{Harness: "claude", Tier: "top"}, mode.Worker)
	assert.Equal(t, []orchestrate.Role{
		{Harness: "claude", Tier: "top"},
		{Harness: "opencode", Tier: "mid"},
	}, mode.Reviewers)
	assert.Equal(t, 5, mode.MaxRounds)

	bare, err := orchestrate.ResolveMode(cfg, "bare")
	require.NoError(t, err)
	assert.Equal(t, orchestrate.Role{Harness: "claude", Tier: "mid"}, bare.Worker)
	assert.Empty(t, bare.Reviewers)

	cfg.Implement.Modes["bad"] = config.ModeConfig{Extends: "nope"}
	_, err = orchestrate.ResolveMode(cfg, "bad")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not a built-in mode")

	cfg.Implement.Modes["twins"] = config.ModeConfig{
		Reviewers: []string{"top", "claude:top"},
	}
	_, err = orchestrate.ResolveMode(cfg, "twins")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "two reviewers")

	cfg.Implement.Modes["typo"] = config.ModeConfig{Worker: "claude:"}
	_, err = orchestrate.ResolveMode(cfg, "typo")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no tier")
}

func TestResolveCustomModeWithoutPreset(t *testing.T) {
	t.Parallel()
	cfg := baseConfig(t)
	cfg.Implement.Modes = map[string]config.ModeConfig{
		"stripped": {Extends: "intense", Reviewers: []string{}},
	}

	mode, err := orchestrate.ResolveMode(cfg, "stripped")
	require.NoError(t, err)
	assert.Empty(t, mode.Reviewers, "an explicit empty list removes reviewers")
	assert.Equal(t, 4, mode.MaxRounds)
}
