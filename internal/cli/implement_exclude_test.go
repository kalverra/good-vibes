package cli_test

import (
	"errors"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/fsx"
)

// TestImplementExcludesRunState starts a session in a repo that never ran init,
// so implement itself must hide run state and the local config from git.
func TestImplementExcludesRunState(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.git("init", "-q", "-b", "main")
	h.designedChange()
	h.adapter = &fakeAdapter{}

	h.mustRun("implement", "rate-limit-api")

	exclude, err := os.ReadFile(h.path(".git", "info", "exclude"))
	require.NoError(t, err)
	assert.Contains(t, string(exclude), "/.good-vibes/")
	assert.Contains(t, string(exclude), "/good-vibes.local.toml")

	require.NoError(t, os.MkdirAll(h.path(".good-vibes"), 0o750))
	require.NoError(t, fsx.WriteFile(h.path(".good-vibes", "state.json"), []byte("{}\n")))
	require.NoError(t, fsx.WriteFile(h.path("good-vibes.local.toml"), []byte("[implement]\n")))
	assert.Empty(t, h.gitOutput("status", "--porcelain", "--", ".good-vibes", "good-vibes.local.toml"))
}

// TestImplementPrintWritesNoExclude pins that --print changes nothing, as it
// writes no run and starts no session.
func TestImplementPrintWritesNoExclude(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.git("init", "-q", "-b", "main")
	h.designedChange()

	h.mustRun("implement", "rate-limit-api", "--style", "orchestrated", "--print")

	if exclude, err := os.ReadFile(h.path(".git", "info", "exclude")); err == nil {
		assert.NotContains(t, string(exclude), ".good-vibes")
		assert.NotContains(t, string(exclude), "good-vibes.local.toml")
	}
}

// TestImplementOrchestratedRunExcludesRunState covers the run path, which
// writes the exclude before it creates the run worktree.
func TestImplementOrchestratedRunExcludesRunState(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.git("init", "-q", "-b", "main")
	h.designedChange()
	h.git("add", "-A")
	h.git("commit", "-q", "-m", "base")
	h.adapter = &fakeAdapter{err: errors.New("stop")}

	_ = h.run("implement", "rate-limit-api", "--style", "orchestrated", "--no-pick")

	exclude, err := os.ReadFile(h.path(".git", "info", "exclude"))
	require.NoError(t, err)
	assert.Contains(t, string(exclude), "/.good-vibes/")
	assert.Contains(t, string(exclude), "/good-vibes.local.toml")
}
