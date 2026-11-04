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
	"github.com/kalverra/good-vibes/internal/orchestrate"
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
	run := document.Changes[0].Run
	require.Len(t, run.Roles, 4)
	require.Len(t, run.Lanes, 2)
	lane := run.Lanes[0]
	assert.Equal(t, &feed.Usage{CostUSD: 0.25, HasCost: true}, lane.Usage)
	require.NotNil(t, lane.Review)
	assert.Equal(t, "opencode", lane.Review.Reviewer)
	assert.Equal(t, "approve", lane.Review.Verdict)
	assert.Equal(t, 1, lane.Review.Nits)
	assert.Equal(t,
		filepath.Join(root, ".good-vibes", "runs", "20261102-100000-running-change", "review-p2-t3-r1.md"),
		lane.Review.File,
	)
	require.Len(t, lane.Roles, 2)
	assert.Equal(t, "worker", lane.Roles[0].Role)
	assert.Equal(t, "p2", lane.Roles[0].Team)
	assert.Nil(t, lane.Roles[0].Usage)
	lane.Usage, lane.Review, lane.Roles = nil, nil, nil
	assert.Equal(t, feed.Lane{
		Number:     1,
		Team:       "p2",
		Phase:      2,
		PhaseName:  "Phase 2: Store",
		Task:       1,
		TasksDone:  1,
		TasksTotal: 2,
		TaskText:   "Add the store",
		Round:      2,
		MaxRounds:  2,
		Status:     "running",
		Worktree:   filepath.Join(root, ".good-vibes", "worktrees", "running-change-p2"),
	}, lane)
	assert.Nil(t, run.Lanes[1].Usage)
	assert.Nil(t, run.Lanes[1].Review)
	require.Len(t, run.Lanes[1].Roles, 2)
	assert.Equal(t, "agy", run.Lanes[1].Roles[0].Harness)
	assert.Equal(t, "p3", run.Lanes[1].Roles[0].Team)
	second := run.Lanes[1]
	second.Roles = nil
	assert.Equal(t, feed.Lane{
		Number:     2,
		Team:       "p3",
		Phase:      3,
		PhaseName:  "Phase 3: API",
		Task:       1,
		TasksDone:  0,
		TasksTotal: 1,
		TaskText:   "Add the route",
		Round:      1,
		MaxRounds:  2,
		Status:     "pending",
		Worktree:   filepath.Join(root, ".good-vibes", "worktrees", "running-change-p3"),
	}, second)
	assert.Empty(t, run.Lanes[0].Pending)
	assert.False(t, run.Lanes[0].Landed)

	_, err = feed.Build(cfg, root, "missing-change")
	require.Error(t, err)
}

func TestBuildLanesLandedAndPending(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		pending string
		want    string
	}{
		{name: "qualifies a base role", pending: "reviewer-1", want: "reviewer-1-p2"},
		{name: "keeps a qualified role", pending: "reviewer-1-p2", want: "reviewer-1-p2"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			root, cfg := fixture(t)
			store := orchestrate.NewStore(root)
			run, err := store.Load("20261102-100000-running-change")
			require.NoError(t, err)
			require.NotNil(t, run.Group)
			run.Group.Landed = 1
			run.Group.Lanes[0].Pending = test.pending
			require.NoError(t, store.Save(run))

			document, err := feed.Build(cfg, root, "running-change")
			require.NoError(t, err)
			require.Len(t, document.Changes, 1)
			require.NotNil(t, document.Changes[0].Run)
			got := document.Changes[0].Run
			assert.Equal(t, test.want, got.Pending)
			require.Len(t, got.Lanes, 2)
			assert.True(t, got.Lanes[0].Landed)
			assert.Empty(t, got.Lanes[0].Worktree)
			assert.False(t, got.Lanes[1].Landed)
			assert.Equal(t,
				filepath.Join(root, ".good-vibes", "worktrees", "running-change-p3"),
				got.Lanes[1].Worktree,
			)
		})
	}
}
