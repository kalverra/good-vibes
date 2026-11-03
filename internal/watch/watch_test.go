package watch

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/orchestrate"
)

const testSlug = "rate-limit-api"

const testDesign = `# Design: Rate limit the API

## Context

Traffic is uneven.

## Approach

Count per key.

## Risks

Limits can be too tight.

## TODO

### Phase 1: Storage

- [ ] First task
- [ ] Second task

### Phase 2: API

- [ ] Third task
- [ ] Docs: none (test)
`

var testNow = time.Date(2026, 10, 28, 12, 0, 0, 0, time.UTC)

// newProject returns a temp project with a designed change and its config.
func newProject(t *testing.T) (string, config.Config) {
	t.Helper()
	dir := t.TempDir()
	require.NoError(t, fsx.WriteFile(
		filepath.Join(dir, "changes", testSlug, "design.md"),
		[]byte(testDesign),
	))
	loaded, err := config.Load(config.Options{
		Dir:            dir,
		UserConfigPath: filepath.Join(dir, "absent.toml"),
		Environ:        []string{},
	})
	require.NoError(t, err)
	return dir, loaded.Config
}

// newRun creates a run and returns its record and folder.
func newRun(t *testing.T, dir string) (*orchestrate.Run, string) {
	t.Helper()
	store := orchestrate.NewStore(dir)
	run, err := store.New(testSlug, "careful", testNow)
	require.NoError(t, err)
	run.Status = orchestrate.Running
	run.Branch = "gv/" + testSlug
	run.Worktree = filepath.Join(dir, ".good-vibes", "worktrees", testSlug)
	run.Phase = 1
	run.Task = 1
	run.Round = 2
	run.Verify = "passed"
	run.Nits = []string{"rename the helper"}
	run.Checkpoints = []orchestrate.Checkpoint{{Name: "task-1"}}
	require.NoError(t, store.Save(run))
	return run, store.Dir(run.ID)
}

func TestLoadRunningRun(t *testing.T) {
	t.Parallel()
	dir, cfg := newProject(t)
	run, runDir := newRun(t, dir)
	require.NoError(t, fsx.WriteFile(
		filepath.Join(runDir, "worker-p1-t1-r2.log"),
		[]byte("first line\nsecond line\nthird line\n"),
	))
	require.NoError(t, fsx.WriteFile(
		filepath.Join(runDir, "review-t1-r2-1.md"),
		[]byte("---\nverdict: changes\nreviewer: claude:top\n---\n# Review\n\n- blocker: fix it\n- nit: rename\n"),
	))

	snapshot, err := Load(cfg, dir, testSlug, run.ID, 2)
	require.NoError(t, err)
	assert.Equal(t, testSlug, snapshot.Change)
	assert.Equal(t, run.ID, snapshot.RunID)
	assert.Equal(t, "careful", snapshot.Mode)
	assert.Equal(t, orchestrate.Running, snapshot.Status)
	assert.Equal(t, "gv/"+testSlug, snapshot.Branch)
	assert.Equal(t, 1, snapshot.Phase)
	assert.Equal(t, "Phase 1: Storage", snapshot.PhaseName)
	assert.Equal(t, 1, snapshot.Task)
	assert.Equal(t, "First task", snapshot.TaskText)
	assert.Equal(t, 0, snapshot.TasksDone)
	assert.Equal(t, 4, snapshot.TasksTotal)
	assert.Equal(t, 2, snapshot.Round)
	assert.Equal(t, 2, snapshot.MaxRounds)
	assert.Equal(t, "passed", snapshot.Verify)
	assert.Equal(t, 1, snapshot.Checkpoints)
	assert.Equal(t, []string{"rename the helper"}, snapshot.Nits)
	assert.Equal(t, "worker-p1-t1-r2.log", snapshot.LogName)
	assert.Equal(t, []string{"second line", "third line"}, snapshot.Log)
	require.NotNil(t, snapshot.Review)
	assert.Equal(t, "claude:top", snapshot.Review.Reviewer)
	assert.False(t, snapshot.Review.Approved)
	assert.Equal(t, 1, snapshot.Review.Blockers)
	assert.Equal(t, 1, snapshot.Review.Nits)
}

func TestLoadAndRenderRunningLanes(t *testing.T) {
	t.Parallel()
	dir, cfg := newProject(t)
	run, _ := newRun(t, dir)
	run.Group = &orchestrate.GroupState{
		Name:   "surfaces",
		Landed: 0,
		Lanes: []orchestrate.LaneState{
			{Phase: 1, Task: 2, Round: 1, TaskText: "Second task", Status: orchestrate.LaneRunning},
			{Phase: 2, Task: 1, Round: 2, Status: orchestrate.LaneDone},
		},
	}
	require.NoError(t, orchestrate.NewStore(dir).Save(run))

	snapshot, err := Load(cfg, dir, testSlug, run.ID, 5)
	require.NoError(t, err)
	require.Len(t, snapshot.Lanes, 2)
	assert.Equal(t, "Phase 1: Storage", snapshot.Lanes[0].PhaseName)
	assert.Equal(t, 2, snapshot.Lanes[0].TasksTotal)
	assert.Equal(t, 2, snapshot.Lanes[0].Task)
	assert.Equal(t, "Second task", snapshot.Lanes[0].TaskText)
	assert.Equal(t, orchestrate.LaneRunning, snapshot.Lanes[0].Status)
	assert.Equal(t, "Phase 2: API", snapshot.Lanes[1].PhaseName)
	assert.Equal(t, 2, snapshot.Lanes[1].Round)

	frame := Render(snapshot, 100, false)
	assert.Contains(t, frame, "lanes")
	assert.Contains(t, frame, "lane 1    Phase 1: Storage  task 2/2  round 1/2  Second task")
	assert.NotContains(t, frame, "lane 2", "a finished lane has no running row")
}

func TestLoadStoppedAndDone(t *testing.T) {
	t.Parallel()
	dir, cfg := newProject(t)
	run, _ := newRun(t, dir)
	run.Status = orchestrate.Stopped
	run.StopReason = "worker is blocked"
	run.Pending = "worker"
	require.NoError(t, orchestrate.NewStore(dir).Save(run))

	snapshot, err := Load(cfg, dir, testSlug, run.ID, 5)
	require.NoError(t, err)
	assert.Equal(t, orchestrate.Stopped, snapshot.Status)
	assert.Equal(t, "worker is blocked", snapshot.StopReason)
	assert.Equal(t, "worker", snapshot.Pending)
	assert.Nil(t, snapshot.Review)
	assert.Empty(t, snapshot.LogName)

	run.Status = orchestrate.Done
	run.StopReason = ""
	run.Pending = ""
	require.NoError(t, orchestrate.NewStore(dir).Save(run))
	snapshot, err = Load(cfg, dir, testSlug, run.ID, 5)
	require.NoError(t, err)
	assert.Equal(t, orchestrate.Done, snapshot.Status)
	assert.Empty(t, snapshot.StopReason)
}

func TestLoadUsesNewestRunWithoutID(t *testing.T) {
	t.Parallel()
	dir, cfg := newProject(t)
	first, _ := newRun(t, dir)
	second, err := orchestrate.NewStore(dir).New(testSlug, "fast", testNow.Add(time.Hour))
	require.NoError(t, err)

	snapshot, err := Load(cfg, dir, testSlug, "", 5)
	require.NoError(t, err)
	assert.Equal(t, second.ID, snapshot.RunID)
	assert.NotEqual(t, first.ID, snapshot.RunID)
}

func TestLoadMissingRunAndWrongSlug(t *testing.T) {
	t.Parallel()
	dir, cfg := newProject(t)
	_, err := Load(cfg, dir, testSlug, "", 5)
	require.ErrorIs(t, err, orchestrate.ErrNoRun)

	run, _ := newRun(t, dir)
	_, err = Load(cfg, dir, "other-change", run.ID, 5)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "belongs to")
}

func TestLoadWithoutDesign(t *testing.T) {
	t.Parallel()
	dir, cfg := newProject(t)
	run, _ := newRun(t, dir)
	require.NoError(t, os.Remove(filepath.Join(dir, "changes", testSlug, "design.md")))

	snapshot, err := Load(cfg, dir, testSlug, run.ID, 5)
	require.NoError(t, err)
	assert.Equal(t, 0, snapshot.TasksTotal)
	assert.Empty(t, snapshot.PhaseName)
	assert.Empty(t, snapshot.TaskText)
}

func TestLoadBrokenReview(t *testing.T) {
	t.Parallel()
	dir, cfg := newProject(t)
	run, runDir := newRun(t, dir)
	require.NoError(t, fsx.WriteFile(filepath.Join(runDir, "review-t1-r1-1.md"), []byte("no front matter\n")))

	snapshot, err := Load(cfg, dir, testSlug, run.ID, 5)
	require.NoError(t, err)
	require.NotNil(t, snapshot.Review)
	assert.True(t, snapshot.Review.Broken)
	assert.Empty(t, snapshot.Review.Reviewer)
}

func TestLoadUnreadableLogIsEmpty(t *testing.T) {
	t.Parallel()
	dir, cfg := newProject(t)
	run, runDir := newRun(t, dir)
	require.NoError(t, os.Mkdir(filepath.Join(runDir, "not-a-log.log"), 0o750))

	snapshot, err := Load(cfg, dir, testSlug, run.ID, 5)
	require.NoError(t, err)
	assert.Empty(t, snapshot.Log)
}

func TestLoadLogTailLimit(t *testing.T) {
	t.Parallel()
	dir, cfg := newProject(t)
	run, runDir := newRun(t, dir)
	content := strings.Join([]string{"1", "2", "3", "4", "5"}, "\n") + "\n"
	require.NoError(t, fsx.WriteFile(filepath.Join(runDir, "worker.log"), []byte(content)))

	snapshot, err := Load(cfg, dir, testSlug, run.ID, 3)
	require.NoError(t, err)
	assert.Equal(t, []string{"3", "4", "5"}, snapshot.Log)
}
