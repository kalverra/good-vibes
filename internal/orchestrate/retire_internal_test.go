package orchestrate

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/gitx"
	"github.com/kalverra/good-vibes/internal/harness"
	herdrrunner "github.com/kalverra/good-vibes/internal/runner"
)

type fakeRetirer struct {
	mu      sync.Mutex
	retired []string
	grid    *herdrrunner.Grid
}

func (f *fakeRetirer) Retire(_ context.Context, role string) error {
	f.mu.Lock()
	f.retired = append(f.retired, role)
	f.mu.Unlock()
	f.grid.Release(role)
	return nil
}

func (f *fakeRetirer) roles() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.retired...)
}

func newTestGrid(t *testing.T) *herdrrunner.Grid {
	t.Helper()
	wall := herdrrunner.Wall{
		Space:   "sp-1",
		Tab:     "tb-1",
		RunTab:  true,
		RunPane: "p0",
	}
	var next int
	fakeApp := func(_ context.Context, args ...string) ([]byte, []byte, error) {
		if len(args) >= 2 && args[0] == "do" && args[1] == "pane.split" {
			next++
			data, _ := json.Marshal(map[string]string{
				"pane":     fmt.Sprintf("p-new-%d", next),
				"terminal": fmt.Sprintf("t-new-%d", next),
			})
			return data, nil, nil
		}
		return []byte("{}"), nil, nil
	}
	fakeHC := func(context.Context, ...string) ([]byte, []byte, error) {
		return []byte("{}"), nil, nil
	}
	return herdrrunner.NewGrid(wall, herdrrunner.WallOptions{
		RunID:       "run-1",
		CoreCommand: fakeHC,
		AppCommand:  fakeApp,
	}, nil)
}

func gitInitCommit(t *testing.T, dir string) {
	t.Helper()
	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), "git", args...) //nolint:gosec // test helper runs fixed git subcommands
		cmd.Dir = dir
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=Test",
			"GIT_AUTHOR_EMAIL=test@example.com",
			"GIT_COMMITTER_NAME=Test",
			"GIT_COMMITTER_EMAIL=test@example.com",
		)
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, "git %v: %s", args, string(out))
	}
	runGit("init", "-q")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "README.md"), []byte("init\n"), 0o600))
	runGit("add", "README.md")
	runGit("commit", "-q", "-m", "init")
}

func newParallelRetireLane(t *testing.T, grid *herdrrunner.Grid, retiree roleRetirer) (*runner, *lane) {
	t.Helper()
	dir := t.TempDir()
	gitInitCommit(t, dir)

	slug := "test-change"
	changes := change.NewStore(filepath.Join(dir, "changes"))
	designPath := filepath.Join(changes.Dir(slug), "design.md")
	require.NoError(t, os.MkdirAll(filepath.Dir(designPath), 0o750))
	design := "# Design\n\n## TODO\n\n### Phase 1: One\n\n- [x] Done task\n"
	require.NoError(t, os.WriteFile(designPath, []byte(design), 0o600))

	runs := NewStore(dir)
	run := &Run{
		ID:      "run-1",
		Slug:    slug,
		Profile: "careful",
		Status:  Running,
		Phase:   1,
		Task:    1,
		Group: &GroupState{
			Name: "g1",
			Lanes: []LaneState{
				{Phase: 1, Task: 1, Status: LaneRunning, Sessions: map[string]string{}},
			},
		},
	}
	require.NoError(t, runs.Save(run))

	var cfg config.Config
	cfg.Change.Dir = "changes"
	cfg.Implement.ReviewerSession = "task"
	prompts, err := loadConfigPrompts(cfg, dir)
	require.NoError(t, err)
	r := &runner{
		opts: Options{
			ProjectDir: dir,
			Slug:       slug,
			Config:     cfg,
			Harness: func(string, harness.Options) (harness.Adapter, error) {
				return nameOnlyAdapter{}, nil
			},
		},
		run:      run,
		runs:     runs,
		policy:   PolicyFor(run, cfg),
		prompts:  prompts,
		display:  newDisplay(Options{}),
		wallGrid: grid,
	}
	roles := Roles{
		Worker:    Role{Harness: "claude", Tier: "mid"},
		Reviewers: []Role{{Harness: "claude", Tier: "top"}},
		MaxRounds: 3,
	}
	l, err := newGroupLane(r, 0, &run.Group.Lanes[0], &gitx.Worktree{Dir: dir}, roles)
	require.NoError(t, err)
	l.retiree = retiree
	l.adapterKey = ""
	require.NoError(t, l.useRoles(roles))
	return r, l
}

func TestRetireShrinkingLineupAndSlotReuse(t *testing.T) {
	t.Parallel()
	grid := newTestGrid(t)
	retiree := &fakeRetirer{grid: grid}

	wide := Roles{
		Worker: Role{Harness: "claude", Tier: "mid"},
		Reviewers: []Role{
			{Harness: "claude", Tier: "top"},
			{Harness: "claude", Tier: "top"},
			{Harness: "claude", Tier: "top"},
		},
		MaxRounds: 3,
	}
	narrow := Roles{
		Worker:    Role{Harness: "claude", Tier: "mid"},
		Reviewers: []Role{{Harness: "claude", Tier: "top"}},
		MaxRounds: 3,
	}

	r := runnerForRoles(t, &wide, nil)
	r.run.Phase = 1
	l := r.lane()
	l.retiree = retiree

	require.NoError(t, l.useRoles(wide))
	ctx := context.Background()
	for i, role := range []string{"worker-p1", "reviewer-1-p1", "reviewer-2-p1", "reviewer-3-p1"} {
		require.NoError(t, grid.Show(ctx, role, filepath.Join("agent", string(rune('0'+i)))))
	}

	// Shrink the lineup in phase 1 from 3 reviewers to 1 reviewer.
	require.NoError(t, l.useRoles(narrow))
	assert.Equal(t, []string{"reviewer-2-p1", "reviewer-3-p1"}, retiree.roles())

	slots := grid.Wall().Slots
	require.Len(t, slots, 2, "retiring a role closes its pane")
	assert.Equal(t, "worker-p1", slots[0].Role)
	assert.Equal(t, "reviewer-1-p1", slots[1].Role)

	// A new role opens a fresh pane beside the remaining ones.
	require.NoError(t, grid.Show(ctx, "worker-p2", "agent-new"))
	slots = grid.Wall().Slots
	require.Len(t, slots, 3)
	assert.Equal(t, "worker-p2", slots[2].Role)
}

func TestRetireFinishedParallelLaneReleasesSlots(t *testing.T) {
	t.Parallel()
	grid := newTestGrid(t)
	retiree := &fakeRetirer{grid: grid}
	_, l := newParallelRetireLane(t, grid, retiree)

	ctx := context.Background()
	require.NoError(t, grid.Show(ctx, "worker-p1", "t-w"))
	require.NoError(t, grid.Show(ctx, "reviewer-1-p1", "t-r1"))

	require.NoError(t, l.runPhase(ctx))
	assert.Equal(t, []string{"worker-p1", "reviewer-1-p1"}, retiree.roles())

	assert.Empty(t, grid.Wall().Slots, "retiring every role closes every pane")

	// Next phase opens a fresh pane.
	require.NoError(t, grid.Show(ctx, "worker-p2", "t-w2"))
	slots := grid.Wall().Slots
	require.Len(t, slots, 1)
	assert.Equal(t, "worker-p2", slots[0].Role)
}

func TestStopPathKeepsEveryPane(t *testing.T) {
	t.Parallel()

	t.Run("canceled context keeps panes", func(t *testing.T) {
		t.Parallel()
		grid := newTestGrid(t)
		retiree := &fakeRetirer{grid: grid}
		_, l := newParallelRetireLane(t, grid, retiree)

		require.NoError(t, grid.Show(context.Background(), "worker-p1", "t-w"))
		require.NoError(t, grid.Show(context.Background(), "reviewer-1-p1", "t-r1"))

		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		err := l.runPhase(ctx)
		require.ErrorIs(t, err, ErrStopped)

		assert.Empty(t, retiree.roles())
		assert.Equal(t, "worker-p1", grid.Wall().Slots[0].Role)
		assert.Equal(t, "reviewer-1-p1", grid.Wall().Slots[1].Role)
	})

	t.Run("halted run keeps panes", func(t *testing.T) {
		t.Parallel()
		grid := newTestGrid(t)
		retiree := &fakeRetirer{grid: grid}
		r, l := newParallelRetireLane(t, grid, retiree)

		require.NoError(t, grid.Show(context.Background(), "worker-p1", "t-w"))
		require.NoError(t, grid.Show(context.Background(), "reviewer-1-p1", "t-r1"))

		r.halted = true
		err := l.runPhase(context.Background())
		require.ErrorIs(t, err, errLaneHalted)

		assert.Empty(t, retiree.roles())
		assert.Equal(t, "worker-p1", grid.Wall().Slots[0].Role)
		assert.Equal(t, "reviewer-1-p1", grid.Wall().Slots[1].Role)
	})
}

func TestRetireConsecutiveGroupsRetiresIntegrationRoles(t *testing.T) {
	t.Parallel()
	grid := newTestGrid(t)
	retiree := &fakeRetirer{grid: grid}

	dir := t.TempDir()
	gitInitCommit(t, dir)

	slug := "test-change"
	changes := change.NewStore(filepath.Join(dir, "changes"))
	designPath := filepath.Join(changes.Dir(slug), "design.md")
	require.NoError(t, os.MkdirAll(filepath.Dir(designPath), 0o750))
	design := "# Design\n\n## TODO\n\n" +
		"### Phase 1: One\nParallel: g1\n\n- [x] Task 1\n\n" +
		"### Phase 2: Two\nParallel: g1\n\n- [x] Task 2\n\n" +
		"### Phase 3: Three\nParallel: g2\n\n- [ ] Task 3\n\n" +
		"### Phase 4: Four\nParallel: g2\n\n- [ ] Task 4\n"
	require.NoError(t, os.WriteFile(designPath, []byte(design), 0o600))

	todo, err := change.ParseTodo(design)
	require.NoError(t, err)
	groups := todo.Groups()
	require.Len(t, groups, 2)

	runs := NewStore(dir)
	roles := Roles{
		Worker:    Role{Harness: "claude", Tier: "mid"},
		Reviewers: []Role{{Harness: "claude", Tier: "top"}},
		MaxRounds: 3,
	}
	run := &Run{
		ID:      "run-1",
		Slug:    slug,
		Profile: "careful",
		Status:  Running,
		Phase:   1,
		Task:    1,
		Roles:   &roles,
		Group: &GroupState{
			Name:   "g1",
			Landed: len(groups[0].Phases),
			Lanes: []LaneState{
				{Phase: 1, Task: 2, Status: LaneDone},
				{Phase: 2, Task: 2, Status: LaneDone},
			},
		},
	}
	require.NoError(t, runs.Save(run))

	var cfg config.Config
	cfg.Change.Dir = "changes"
	cfg.Implement.Teams = 2
	cfg.Implement.ReviewerSession = "task"
	prompts, err := loadConfigPrompts(cfg, dir)
	require.NoError(t, err)

	r := &runner{
		opts: Options{
			ProjectDir: dir,
			Slug:       slug,
			Config:     cfg,
			Harness: func(string, harness.Options) (harness.Adapter, error) {
				return nameOnlyAdapter{}, nil
			},
		},
		run:      run,
		runs:     runs,
		worktree: &gitx.Worktree{Dir: dir},
		policy:   PolicyFor(run, cfg),
		prompts:  prompts,
		display:  newDisplay(Options{}),
		wallGrid: grid,
	}

	r.seq = newRunLane(r, r.worktree, changes)

	// Simulate integration roles resolved on the run lane during g1 landing.
	l := r.lane()
	l.retiree = retiree
	l.adapterKey = ""
	require.NoError(t, l.useRoles(roles))

	ctx := context.Background()
	require.NoError(t, grid.Show(ctx, "worker-p1", "t-int-w"))
	require.NoError(t, grid.Show(ctx, "reviewer-1-p1", "t-int-r1"))

	done, err := r.landGroup(ctx, todo, groups[0])
	require.NoError(t, err)
	assert.False(t, done)
	assert.Equal(t, 3, r.run.Phase)
	assert.Nil(t, r.run.Group)
	assert.Equal(t, []string{"worker-p1", "reviewer-1-p1"}, retiree.roles())

	assert.Empty(t, grid.Wall().Slots, "retiring every role closes every pane")
}
