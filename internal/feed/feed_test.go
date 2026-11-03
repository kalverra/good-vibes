package feed_test

import (
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/feed"
	"github.com/kalverra/good-vibes/internal/fsx"
)

// update rewrites the golden file instead of comparing it.
var update = flag.Bool("update", false, "update golden files")

// fixture copies the fixture project into a temp dir, gives it the runtime
// folders git ignores, and points its run worktrees at that copy, so the feed's
// absolute paths stay stable in goldens.
func fixture(t *testing.T) (string, config.Config) {
	t.Helper()
	root := t.TempDir()
	require.NoError(t, os.CopyFS(root, os.DirFS(filepath.Join("testdata", "project"))))

	runtime := filepath.Join(root, ".good-vibes")
	require.NoError(t, os.MkdirAll(runtime, 0o750))
	require.NoError(t, os.Rename(
		filepath.Join(root, "good-vibes-runs"),
		filepath.Join(runtime, "runs"),
	))
	require.NoError(t, os.Rename(
		filepath.Join(root, "good-vibes-worktrees"),
		filepath.Join(runtime, "worktrees"),
	))

	runs, err := filepath.Glob(filepath.Join(runtime, "runs", "*", "state.json"))
	require.NoError(t, err)
	for _, path := range runs {
		content, err := os.ReadFile(path) //nolint:gosec // path is inside the temp fixture
		require.NoError(t, err)
		content = []byte(strings.ReplaceAll(string(content), "{{project}}", filepath.ToSlash(root)))
		require.NoError(t, fsx.WriteFile(path, content))
	}

	loaded, err := config.Load(config.Options{
		Dir:            root,
		UserConfigPath: filepath.Join(root, "absent.toml"),
		Environ:        []string{},
	})
	require.NoError(t, err)
	return root, loaded.Config
}

func TestBuildGolden(t *testing.T) {
	t.Parallel()
	root, cfg := fixture(t)

	document, err := feed.Build(cfg, root, "")
	require.NoError(t, err)

	content, err := json.MarshalIndent(document, "", "  ")
	require.NoError(t, err)
	content = append(content, '\n')
	got := strings.ReplaceAll(string(content), filepath.ToSlash(root), "/project")

	path := filepath.Join("testdata", "document.golden.json")
	if *update {
		require.NoError(t, fsx.WriteFile(path, []byte(got)))
		return
	}
	want, err := os.ReadFile(path) //nolint:gosec // fixed golden path
	require.NoError(t, err)
	assert.Equal(t, string(want), got)
}

func TestBuildOneChangeAndBadSlug(t *testing.T) {
	t.Parallel()
	root, cfg := fixture(t)

	document, err := feed.Build(cfg, root, "running-change")
	require.NoError(t, err)
	require.Len(t, document.Changes, 1)
	assert.Equal(t, feed.Version, document.Version)
	assert.Equal(t, "running-change", document.Changes[0].Slug)
	require.NotNil(t, document.Changes[0].Run)
	require.Len(t, document.Changes[0].Run.Roles, 4)

	_, err = feed.Build(cfg, root, "missing-change")
	require.Error(t, err)
}
