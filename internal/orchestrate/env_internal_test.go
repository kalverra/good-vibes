package orchestrate

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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

	firstProfile := buildEnvProfile(first, pins)
	secondProfile := buildEnvProfile(second, pins)

	firstTemp := filepath.Join(first, runTempDir)
	secondTemp := filepath.Join(second, runTempDir)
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

	profile := buildEnvProfile(worktree, nil)

	ceiling, ok := lookupEnv(profile, gitCeilingEnv)
	require.True(t, ok)
	assert.Equal(t,
		existing+string(filepath.ListSeparator)+filepath.Join(worktree, runTempDir),
		ceiling,
		"the harness ceiling survives and duplicates are dropped")
}

func TestCommandEnvInheritsAndPins(t *testing.T) {
	t.Setenv("GV_INHERITED", "yes")
	l := &lane{envProfile: []string{"TMPDIR=/saved", "GV_PINNED=profile"}}

	env := l.commandEnv(map[string]string{"GV_PINNED": "gate"})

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
