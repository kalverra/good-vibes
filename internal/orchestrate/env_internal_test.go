package orchestrate

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/gitx"
)

func TestBuildEnvProfileIsPerWorktree(t *testing.T) {
	t.Parallel()
	first := t.TempDir()
	second := t.TempDir()
	pins := map[string]string{"GOFLAGS": "-mod=mod"}

	firstProfile := BuildEnvProfile(first, pins)
	secondProfile := BuildEnvProfile(second, pins)

	firstTemp := gitx.WorktreeTemp(first)
	secondTemp := gitx.WorktreeTemp(second)
	assert.Equal(t, filepath.Dir(first), filepath.Dir(firstTemp),
		"the temp folder is the worktree's sibling, outside the module root")
	for _, name := range tempEnvNames {
		value, ok := envValue(firstProfile, name)
		require.True(t, ok, name)
		assert.Equal(t, firstTemp, value)
		value, ok = envValue(secondProfile, name)
		require.True(t, ok, name)
		assert.Equal(t, secondTemp, value)
	}
	ceiling, ok := envValue(firstProfile, gitCeilingEnv)
	require.True(t, ok)
	paths := filepath.SplitList(ceiling)
	assert.Equal(t, firstTemp, paths[len(paths)-1], "git discovery stops at the temp folder")
	assert.NotEqual(t, firstTemp, secondTemp, "each lane points temp at its own tree")
	for _, profile := range [][]string{firstProfile, secondProfile} {
		path, ok := envValue(profile, "PATH")
		require.True(t, ok)
		assert.NotEmpty(t, path)
		flags, ok := envValue(profile, "GOFLAGS")
		require.True(t, ok)
		assert.Equal(t, "-mod=mod", flags)
	}
}

func TestBuildEnvProfileKeepsAnInheritedGitCeiling(t *testing.T) {
	worktree := t.TempDir()
	existing := t.TempDir()
	t.Setenv(gitCeilingEnv, existing+string(filepath.ListSeparator)+existing)

	profile := BuildEnvProfile(worktree, nil)

	ceiling, ok := envValue(profile, gitCeilingEnv)
	require.True(t, ok)
	assert.Equal(t,
		existing+string(filepath.ListSeparator)+gitx.WorktreeTemp(worktree),
		ceiling,
		"the harness ceiling survives and duplicates are dropped")
}

func TestEnsureEnvProfileKeepsSavedAndCreatesTemp(t *testing.T) {
	t.Parallel()
	worktree := t.TempDir()
	saved := []string{"GV_SAVED=yes"}

	profile, err := EnsureEnvProfile(worktree, saved, map[string]string{"GV_PINNED": "yes"})
	require.NoError(t, err)
	assert.Equal(t, saved, profile, "a saved profile wins over a rebuild")
	assert.DirExists(t, gitx.WorktreeTemp(worktree), "the helper creates the sibling temp folder")
	assert.NoDirExists(t, filepath.Join(worktree, ".good-vibes", "tmp"),
		"the temp folder is not inside the worktree")

	built, err := EnsureEnvProfile(worktree, nil, map[string]string{"GV_PINNED": "yes"})
	require.NoError(t, err)
	value, ok := envValue(built, "GV_PINNED")
	require.True(t, ok)
	assert.Equal(t, "yes", value, "a missing profile is built from the config pins")
}

func TestEnsureEnvProfileCreatesPinnedTempFolders(t *testing.T) {
	t.Parallel()
	worktree := t.TempDir()
	outside := t.TempDir()
	pins := map[string]string{
		"TMPDIR":   filepath.Join(".good-vibes", "tmp"),
		"GOTMPDIR": filepath.Join(outside, "go"),
	}

	profile, err := EnsureEnvProfile(worktree, nil, pins)
	require.NoError(t, err)
	value, ok := envValue(profile, "TMPDIR")
	require.True(t, ok)
	assert.Equal(t, filepath.Join(".good-vibes", "tmp"), value, "a pin replaces the profile's temp path")
	assert.DirExists(t, filepath.Join(worktree, ".good-vibes", "tmp"),
		"a relative pinned temp folder is created from the worktree")
	assert.DirExists(t, filepath.Join(outside, "go"), "an absolute pinned temp folder is created where it points")

	saved := []string{"TMPDIR=" + filepath.Join(".cache", "tmp")}
	_, err = EnsureEnvProfile(worktree, saved, nil)
	require.NoError(t, err)
	assert.DirExists(t, filepath.Join(worktree, ".cache", "tmp"),
		"a saved profile's relative temp folder is created on resume")
}

func TestCommandEnvInheritsAndPins(t *testing.T) {
	t.Setenv("GV_INHERITED", "yes")
	l := &lane{envProfile: []string{"TMPDIR=/saved", "GV_PINNED=profile"}}

	env := CommandEnv(l.envProfile, map[string]string{"GV_PINNED": "gate"})

	inherited, ok := envValue(env, "GV_INHERITED")
	require.True(t, ok, "every other variable comes from the process")
	assert.Equal(t, "yes", inherited)
	temp, ok := envValue(env, "TMPDIR")
	require.True(t, ok)
	assert.Equal(t, "/saved", temp, "the saved profile wins over the process")
	pinned, ok := envValue(env, "GV_PINNED")
	require.True(t, ok)
	assert.Equal(t, "gate", pinned, "a gate's pins apply after the profile")
}

func TestFinalVerifyEnvExpandsRunCache(t *testing.T) {
	t.Parallel()
	store := NewStore(t.TempDir())
	run := &Run{ID: "20260101-000000-run-cache"}
	r := &runner{run: run, runs: store}

	env := r.finalVerifyEnv(map[string]string{
		"GOCACHE":      "{run_cache}/go",
		"OTHER":        "keep",
		"SECOND_CACHE": "{run_cache}",
	})

	cache := filepath.Join(store.Dir(run.ID), runCacheFolder)
	assert.Equal(t, cache+"/go", env["GOCACHE"])
	assert.Equal(t, "keep", env["OTHER"])
	assert.Equal(t, cache, env["SECOND_CACHE"])
	_, err := os.Stat(cache)
	require.NoError(t, err, "the run cache folder is created before a command runs")
	assert.Nil(t, r.finalVerifyEnv(nil), "a gate with no pins passes no pins")
}
