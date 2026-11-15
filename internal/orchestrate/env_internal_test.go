package orchestrate

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/gitx"
)

// lookupEnv returns the last value for a name, the way a child process sees a
// duplicated entry.
func lookupEnv(env []string, name string) (string, bool) {
	value := ""
	found := false
	for _, entry := range env {
		key, got, ok := strings.Cut(entry, "=")
		if ok && key == name {
			value = got
			found = true
		}
	}
	return value, found
}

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
		value, ok := lookupEnv(firstProfile, name)
		require.True(t, ok, name)
		assert.Equal(t, firstTemp, value)
		value, ok = lookupEnv(secondProfile, name)
		require.True(t, ok, name)
		assert.Equal(t, secondTemp, value)
	}
	ceiling, ok := lookupEnv(firstProfile, gitCeilingEnv)
	require.True(t, ok)
	paths := filepath.SplitList(ceiling)
	assert.Equal(t, firstTemp, paths[len(paths)-1], "git discovery stops at the temp folder")
	assert.NotEqual(t, firstTemp, secondTemp, "each lane points temp at its own tree")
	for _, profile := range [][]string{firstProfile, secondProfile} {
		path, ok := lookupEnv(profile, "PATH")
		require.True(t, ok)
		assert.NotEmpty(t, path)
		flags, ok := lookupEnv(profile, "GOFLAGS")
		require.True(t, ok)
		assert.Equal(t, "-mod=mod", flags)
	}
}

func TestBuildEnvProfileKeepsAnInheritedGitCeiling(t *testing.T) {
	worktree := t.TempDir()
	existing := t.TempDir()
	t.Setenv(gitCeilingEnv, existing+string(filepath.ListSeparator)+existing)

	profile := BuildEnvProfile(worktree, nil)

	ceiling, ok := lookupEnv(profile, gitCeilingEnv)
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
	value, ok := lookupEnv(built, "GV_PINNED")
	require.True(t, ok)
	assert.Equal(t, "yes", value, "a missing profile is built from the config pins")
}

func TestCommandEnvInheritsAndPins(t *testing.T) {
	t.Setenv("GV_INHERITED", "yes")
	l := &lane{envProfile: []string{"TMPDIR=/saved", "GV_PINNED=profile"}}

	env := CommandEnv(l.envProfile, map[string]string{"GV_PINNED": "gate"})

	inherited, ok := lookupEnv(env, "GV_INHERITED")
	require.True(t, ok, "every other variable comes from the process")
	assert.Equal(t, "yes", inherited)
	temp, ok := lookupEnv(env, "TMPDIR")
	require.True(t, ok)
	assert.Equal(t, "/saved", temp, "the saved profile wins over the process")
	pinned, ok := lookupEnv(env, "GV_PINNED")
	require.True(t, ok)
	assert.Equal(t, "gate", pinned, "a gate's pins apply after the profile")
}
