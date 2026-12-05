package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/config"
)

func TestProjectRootStopsAtGitTopLevelOnSymlinkedPath(t *testing.T) {
	t.Parallel()
	outer := t.TempDir()
	repo := filepath.Join(outer, "repo")
	nested := filepath.Join(repo, "changes")
	require.NoError(t, os.MkdirAll(nested, 0o750))
	runGit(t, repo, "init", "-q")
	// A stray project file above the repo must not win over the git top-level.
	require.NoError(t, os.WriteFile(
		filepath.Join(outer, config.ProjectFile),
		[]byte("[change]\ndir = \"outside\"\n"),
		0o600,
	))

	// The link's unresolved parent is outer, so a walk that does not resolve
	// symlinks climbs out of the repo and finds the stray project file.
	link := filepath.Join(outer, "work")
	require.NoError(t, os.Symlink(nested, link))

	got := projectRoot(link)
	want, err := filepath.EvalSymlinks(repo)
	require.NoError(t, err)
	resolved, err := filepath.EvalSymlinks(got)
	require.NoError(t, err)
	assert.Equal(t, want, resolved)
}
