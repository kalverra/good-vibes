package runner

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/harness"
)

func TestGridShowClaimsReusesAndMemos(t *testing.T) {
	t.Parallel()
	fakeHC := &wallFakeHC{}
	fakeApp := &wallFakeApp{}
	var saved []Wall
	wall := Wall{
		Space: "sp-1",
		Tab:   "tb-1",
		Slots: []Slot{
			{Pane: "p1", Terminal: "t1"},
			{Pane: "p2", Terminal: "t2"},
		},
	}
	grid := NewGrid(wall, WallOptions{
		RunID:       "run-1",
		Change:      "rate-limit-api",
		CoreCommand: fakeHC.command,
		AppCommand:  fakeApp.command,
	}, func(w Wall) error {
		saved = append(saved, w)
		return nil
	})

	ctx := context.Background()
	require.NoError(t, grid.Show(ctx, "worker", "t-w1"))
	require.NoError(t, grid.Show(ctx, "worker", "t-w1")) // memo hit
	require.NoError(t, grid.Show(ctx, "worker", "t-w2")) // replacement in same slot
	require.NoError(t, grid.Show(ctx, "reviewer-1", "t-r1"))
	require.NoError(t, grid.Show(ctx, "reviewer-2", "t-r2")) // grows grid

	shows := fakeApp.showRequests()
	require.Len(t, shows, 4)
	assert.Equal(t, "p1", shows[0].Pane)
	assert.Equal(t, "t-w1", shows[0].Terminal)
	assert.Equal(t, "p1", shows[1].Pane)
	assert.Equal(t, "t-w2", shows[1].Terminal)
	assert.Equal(t, "p2", shows[2].Pane)
	assert.Equal(t, "t-r1", shows[2].Terminal)
	assert.Equal(t, "p2", shows[3].Pane) // fakeApp starts nextIdx=1 -> p2; verify terminal matches
	assert.Equal(t, "t-r2", shows[3].Terminal)

	splits := fakeApp.splitRequests()
	require.Len(t, splits, 1)
	assert.Equal(t, "p2", splits[0].Pane)
	assert.Equal(t, "down", splits[0].Direction)

	// Saved once per claim/grow (worker, reviewer-1, reviewer-2).
	require.Len(t, saved, 3)
	assert.Equal(t, "worker", saved[0].Slots[0].Role)
	assert.Equal(t, "reviewer-1", saved[1].Slots[1].Role)
	assert.Len(t, saved[2].Slots, 3)
	assert.Equal(t, "reviewer-2", saved[2].Slots[2].Role)
}

func TestGridShowLaneRace(t *testing.T) {
	t.Parallel()
	fakeApp := &wallFakeApp{}
	var saveMu sync.Mutex
	var lastSaved Wall
	wall := Wall{
		Space: "sp-1",
		Tab:   "tb-1",
		Slots: []Slot{
			{Pane: "p1", Terminal: "t1"},
			{Pane: "p2", Terminal: "t2"},
			{Pane: "p3", Terminal: "t3"},
			{Pane: "p4", Terminal: "t4"},
			{Pane: "p5", Terminal: "t5"},
			{Pane: "p6", Terminal: "t6"},
		},
	}
	grid := NewGrid(wall, WallOptions{
		RunID:      "run-1",
		AppCommand: fakeApp.command,
	}, func(w Wall) error {
		saveMu.Lock()
		lastSaved = w
		saveMu.Unlock()
		return nil
	})

	roles := []string{
		"worker-p1", "reviewer-1-p1", "reviewer-2-p1",
		"worker-p2", "reviewer-1-p2", "reviewer-2-p2",
	}
	var wg sync.WaitGroup
	for i, role := range roles {
		wg.Add(1)
		go func(idx int, roleName string) {
			defer wg.Done()
			ctx := context.Background()
			assert.NoError(t, grid.Show(ctx, roleName, fmt.Sprintf("t-%d-a", idx)))
			assert.NoError(t, grid.Show(ctx, roleName, fmt.Sprintf("t-%d-a", idx)))
			assert.NoError(t, grid.Show(ctx, roleName, fmt.Sprintf("t-%d-b", idx)))
		}(i, role)
	}
	wg.Wait()

	final := grid.Wall()
	seen := map[string]bool{}
	for _, slot := range final.Slots {
		assert.NotEmpty(t, slot.Role)
		assert.False(t, seen[slot.Role], "duplicate role %s", slot.Role)
		seen[slot.Role] = true
	}
	assert.Len(t, seen, len(roles))
	saveMu.Lock()
	assert.Len(t, lastSaved.Slots, len(roles))
	saveMu.Unlock()
	assert.Len(t, fakeApp.showRequests(), len(roles)*2)
}

func TestCoreWarmSpareUnplacedUntilAdopted(t *testing.T) {
	t.Parallel()
	fake := newFakeHC()
	fake.killDelay = 1
	fakeApp := &wallFakeApp{}
	wall := Wall{
		Space: "sp-1",
		Tab:   "tb-1",
		Slots: []Slot{
			{Pane: "p1", Terminal: "t-s1"},
			{Pane: "p2", Terminal: "t-s2"},
		},
	}
	grid := NewGrid(wall, WallOptions{RunID: "run-1", AppCommand: fakeApp.command}, nil)
	runner := newCoreRunnerInGrid(t, fake, grid)
	defer func() { _ = runner.Close(context.Background()) }()

	inner := fakeAdapter{name: "claude", args: []string{"--model", "top"}}
	adapter, err := runner.Wrap(inner, "worker")
	require.NoError(t, err)

	// Start a live agent first so slot 0 is claimed for worker.
	first, err := adapter.Run(context.Background(), harness.Request{
		Dir: runner.worktree, Prompt: "one", Model: "top",
	})
	require.NoError(t, err)
	require.NotEmpty(t, first.Session)
	require.Len(t, fakeApp.showRequests(), 1)

	// Warm a spare; it must not call terminal.show while waiting.
	runner.Warm(context.Background(), "worker", inner, harness.Request{
		Dir: runner.worktree, Model: "top",
	})
	spare := runner.pendingSpare("worker")
	require.NotNil(t, spare)
	<-spare.ready
	require.NoError(t, spare.err)
	assert.Len(t, fakeApp.showRequests(), 1, "warm spare must stay unplaced until adopted")

	// Adopt the spare in the next turn; it must show in slot 0 (p1).
	_, err = adapter.Run(context.Background(), harness.Request{
		Dir: runner.worktree, Prompt: "two", Model: "top",
	})
	require.NoError(t, err)

	shows := fakeApp.showRequests()
	require.Len(t, shows, 2)
	assert.Equal(t, "p1", shows[1].Pane)
	assert.Equal(t, spare.info.Pane, shows[1].Terminal)
}

func TestCoreKeptAgentOnResumePlacedInSlot(t *testing.T) {
	t.Parallel()
	fake := newFakeHC()
	fakeApp := &wallFakeApp{}
	wall := Wall{
		Space: "sp-1",
		Tab:   "tb-1",
		Slots: []Slot{
			{Role: "worker", Pane: "p1", Terminal: "t-s1"},
			{Pane: "p2", Terminal: "t-s2"},
		},
	}
	grid := NewGrid(wall, WallOptions{RunID: "run-1", AppCommand: fakeApp.command}, nil)
	runner := newCoreRunnerInGrid(t, fake, grid)
	name := agentName("rate-limit-api", "worker", 2)
	fake.addAgent(name, "claude", statusIdle, runner.worktree)

	adapter, err := runner.Wrap(fakeAdapter{name: "claude"}, "worker")
	require.NoError(t, err)

	// First turn after resume keeps the live agent and places it in slot 0.
	res, err := adapter.Run(context.Background(), harness.Request{
		Dir:           runner.worktree,
		Prompt:        "continue",
		Session:       "prev-session",
		ResumePending: true,
	})
	require.NoError(t, err)
	shows := fakeApp.showRequests()
	require.Len(t, shows, 1)
	assert.Equal(t, "p1", shows[0].Pane)
	assert.Equal(t, "t-"+name, shows[0].Terminal)

	// Second turn keeping the same agent hits the memo and skips terminal.show.
	_, err = adapter.Run(context.Background(), harness.Request{
		Dir:     runner.worktree,
		Prompt:  "next",
		Session: res.Session,
	})
	require.NoError(t, err)
	assert.Len(t, fakeApp.showRequests(), 1)
}

func TestCorePlaceFailureWarnsOnceAndContinues(t *testing.T) {
	t.Parallel()
	fake := newFakeHC()
	fakeApp := &wallFakeApp{showErr: errors.New("app down")}
	wall := Wall{
		Space: "sp-1",
		Tab:   "tb-1",
		Slots: []Slot{{Pane: "p1", Terminal: "t-s1"}},
	}
	grid := NewGrid(wall, WallOptions{RunID: "run-1", AppCommand: fakeApp.command}, nil)
	var stderr strings.Builder
	worktree := t.TempDir()
	fake.mu.Lock()
	fake.terminals[fake.terminal] = fakeHCTerminal{status: statusIdle, cwd: worktree, state: "live"}
	fake.mu.Unlock()
	runner, err := New(Options{
		Worktree:    worktree,
		RunID:       "run-1",
		Change:      "rate-limit-api",
		Grid:        grid,
		Reviewers:   1,
		Environ:     []string{"HC_TERMINAL_ID=" + fake.terminal},
		CoreCommand: fake.command,
		Ready:       ReadyOptions{StartQuiet: -1, DeliveryCheck: -1},
		Stderr:      &stderr,
	})
	require.NoError(t, err)

	adapter, err := runner.Wrap(fakeAdapter{name: "claude"}, "worker")
	require.NoError(t, err)

	_, err = adapter.Run(context.Background(), harness.Request{
		Dir: runner.worktree, Prompt: "one",
	})
	require.NoError(t, err)
	_, err = adapter.Run(context.Background(), harness.Request{
		Dir: runner.worktree, Prompt: "two",
	})
	require.NoError(t, err)

	lines := strings.Split(strings.TrimSpace(stderr.String()), "\n")
	require.Len(t, lines, 1)
	assert.Contains(t, lines[0], "app down")
}

func TestGridShowRebuildsClosedPane(t *testing.T) {
	t.Parallel()
	fakeHC := &wallFakeHC{}
	fakeApp := &wallFakeApp{
		lsState: appLS{
			Spaces: []appSpace{
				{ID: "sp-1", Tabs: []appTab{{ID: "tb-1", Terminals: []appTerminal{{Terminal: "t1", Pane: "p1"}}}}},
			},
		},
		splits:      []paneSplitResult{{Pane: "p3", Terminal: "t11"}},
		showPaneErr: map[string]error{"p2": errors.New("pane not found")},
	}
	var saved []Wall
	wall := Wall{
		Space: "sp-1",
		Tab:   "tb-1",
		Slots: []Slot{
			{Role: "worker", Pane: "p1", Terminal: "t1"},
			{Pane: "p2", Terminal: "t2"},
		},
	}
	grid := NewGrid(wall, WallOptions{
		RunID:       "run-1",
		Change:      "rate-limit-api",
		CoreCommand: fakeHC.command,
		AppCommand:  fakeApp.command,
	}, func(w Wall) error {
		saved = append(saved, w)
		return nil
	})

	ctx := context.Background()
	require.NoError(t, grid.Show(ctx, "reviewer-1", "t-r1"))

	splits := fakeApp.splitRequests()
	require.Len(t, splits, 1)
	assert.Equal(t, "p1", splits[0].Pane)
	assert.Equal(t, "right", splits[0].Direction)

	shows := fakeApp.showRequests()
	require.Len(t, shows, 2)
	assert.Equal(t, "p2", shows[0].Pane)
	assert.Equal(t, "p3", shows[1].Pane)
	assert.Equal(t, "t-r1", shows[1].Terminal)

	require.Len(t, saved, 1)
	assert.Equal(t, "reviewer-1", saved[0].Slots[1].Role)
	assert.Equal(t, "p3", saved[0].Slots[1].Pane)
	assert.Equal(t, "t11", saved[0].Slots[1].Terminal)

	// Next agent for reviewer-1 shows directly in the rebuilt pane.
	require.NoError(t, grid.Show(ctx, "reviewer-1", "t-r2"))
	assert.Len(t, fakeApp.splitRequests(), 1)
	shows = fakeApp.showRequests()
	require.Len(t, shows, 3)
	assert.Equal(t, "p3", shows[2].Pane)
	assert.Equal(t, "t-r2", shows[2].Terminal)
}

func TestGridShowRebuildsClosedSlotZeroFromLiveNeighbor(t *testing.T) {
	t.Parallel()
	fakeHC := &wallFakeHC{}
	fakeApp := &wallFakeApp{
		lsState: appLS{
			Spaces: []appSpace{
				{ID: "sp-1", Tabs: []appTab{{ID: "tb-1", Terminals: []appTerminal{{Terminal: "t2", Pane: "p2"}}}}},
			},
		},
		splits:      []paneSplitResult{{Pane: "p3", Terminal: "t11"}},
		showPaneErr: map[string]error{"p1": errors.New("pane not found")},
	}
	wall := Wall{
		Space: "sp-1",
		Tab:   "tb-1",
		Slots: []Slot{
			{Role: "worker", Pane: "p1", Terminal: "t1"},
			{Role: "reviewer-1", Pane: "p2", Terminal: "t2"},
		},
	}
	grid := NewGrid(wall, WallOptions{
		RunID:       "run-1",
		Change:      "rate-limit-api",
		CoreCommand: fakeHC.command,
		AppCommand:  fakeApp.command,
	}, nil)

	require.NoError(t, grid.Show(context.Background(), "worker", "t-w2"))

	splits := fakeApp.splitRequests()
	require.Len(t, splits, 1)
	assert.Equal(t, "p2", splits[0].Pane)
	assert.Equal(t, "p3", grid.Wall().Slots[0].Pane)
}

func TestCoreClosedTabWarnsOnceAndFallsBackToSubAgents(t *testing.T) {
	t.Parallel()
	fake := newFakeHC()
	fakeApp := &wallFakeApp{
		lsState: appLS{}, // no live panes left: entire tab is closed
		showErr: errors.New("pane not found"),
	}
	var saved []Wall
	wall := Wall{
		Space: "sp-1",
		Tab:   "tb-1",
		Slots: []Slot{
			{Pane: "p1", Terminal: "t-s1"},
			{Pane: "p2", Terminal: "t-s2"},
		},
	}
	grid := NewGrid(wall, WallOptions{RunID: "run-1", AppCommand: fakeApp.command}, func(w Wall) error {
		saved = append(saved, w)
		return nil
	})
	var stderr strings.Builder
	worktree := t.TempDir()
	fake.mu.Lock()
	fake.terminals[fake.terminal] = fakeHCTerminal{status: statusIdle, cwd: worktree, state: "live"}
	fake.mu.Unlock()
	runner, err := New(Options{
		Worktree:    worktree,
		RunID:       "run-1",
		Change:      "rate-limit-api",
		Grid:        grid,
		Reviewers:   1,
		Environ:     []string{"HC_TERMINAL_ID=" + fake.terminal},
		CoreCommand: fake.command,
		Ready:       ReadyOptions{StartQuiet: -1, DeliveryCheck: -1},
		Stderr:      &stderr,
	})
	require.NoError(t, err)

	worker, err := runner.Wrap(fakeAdapter{name: "claude"}, "worker")
	require.NoError(t, err)
	reviewer, err := runner.Wrap(fakeAdapter{name: "claude"}, "reviewer-1")
	require.NoError(t, err)

	_, err = worker.Run(context.Background(), harness.Request{
		Dir: runner.worktree, Prompt: "one",
	})
	require.NoError(t, err)
	callsAfterFirst := len(fakeApp.showRequests())

	// Second role runs as a sub-agent without calling herdr-app or warning again.
	_, err = reviewer.Run(context.Background(), harness.Request{
		Dir: runner.worktree, Prompt: "review",
	})
	require.NoError(t, err)
	assert.Len(t, fakeApp.showRequests(), callsAfterFirst)
	assert.Empty(t, grid.Wall().Slots)
	require.NotEmpty(t, saved)
	assert.Empty(t, saved[len(saved)-1].Slots)

	lines := strings.Split(strings.TrimSpace(stderr.String()), "\n")
	require.Len(t, lines, 1)
	assert.Contains(t, lines[0], "pane not found")
}

func TestCoreMissingHerdrAppWarnsOnceAndFallsBackToSubAgents(t *testing.T) {
	t.Parallel()
	fake := newFakeHC()
	var appCalls int
	missingApp := func(context.Context, ...string) ([]byte, []byte, error) {
		appCalls++
		return nil, nil, exec.ErrNotFound
	}
	wall := Wall{
		Space: "sp-1",
		Tab:   "tb-1",
		Slots: []Slot{{Pane: "p1", Terminal: "t-s1"}},
	}
	grid := NewGrid(wall, WallOptions{RunID: "run-1", AppCommand: missingApp}, nil)
	var stderr strings.Builder
	worktree := t.TempDir()
	fake.mu.Lock()
	fake.terminals[fake.terminal] = fakeHCTerminal{status: statusIdle, cwd: worktree, state: "live"}
	fake.mu.Unlock()
	runner, err := New(Options{
		Worktree:    worktree,
		RunID:       "run-1",
		Change:      "rate-limit-api",
		Grid:        grid,
		Reviewers:   1,
		Environ:     []string{"HC_TERMINAL_ID=" + fake.terminal},
		CoreCommand: fake.command,
		Ready:       ReadyOptions{StartQuiet: -1, DeliveryCheck: -1},
		Stderr:      &stderr,
	})
	require.NoError(t, err)

	worker, err := runner.Wrap(fakeAdapter{name: "claude"}, "worker")
	require.NoError(t, err)

	_, err = worker.Run(context.Background(), harness.Request{
		Dir: runner.worktree, Prompt: "one",
	})
	require.NoError(t, err)
	assert.Equal(t, 1, appCalls)

	_, err = worker.Run(context.Background(), harness.Request{
		Dir: runner.worktree, Prompt: "two",
	})
	require.NoError(t, err)
	assert.Equal(t, 1, appCalls, "disabled grid must not call herdr-app again")
	assert.Empty(t, grid.Wall().Slots)

	lines := strings.Split(strings.TrimSpace(stderr.String()), "\n")
	require.Len(t, lines, 1)
	assert.Contains(t, lines[0], exec.ErrNotFound.Error())
}

func TestGridReleaseAndLowestFreeSlotReuse(t *testing.T) {
	t.Parallel()
	fakeApp := &wallFakeApp{}
	var saved []Wall
	wall := Wall{
		Space: "sp-1",
		Tab:   "tb-1",
		Slots: []Slot{
			{Pane: "p1", Terminal: "t-s1"},
			{Pane: "p2", Terminal: "t-s2"},
			{Pane: "p3", Terminal: "t-s3"},
		},
	}
	grid := NewGrid(wall, WallOptions{RunID: "run-1", AppCommand: fakeApp.command}, func(w Wall) error {
		saved = append(saved, w)
		return nil
	})

	ctx := context.Background()
	require.NoError(t, grid.Show(ctx, "worker", "t-w"))
	require.NoError(t, grid.Show(ctx, "reviewer-1", "t-r1"))
	require.NoError(t, grid.Show(ctx, "reviewer-2", "t-r2"))

	// Release slot 1 and slot 2; a new role must claim the lowest free slot (1).
	grid.Release("reviewer-1")
	grid.Release("reviewer-2")
	require.NoError(t, grid.Show(ctx, "reviewer-3", "t-r3"))

	// Re-showing reviewer-1 with the same terminal must not hit the stale memo
	// and must claim the remaining free slot (2) without growing the grid.
	require.NoError(t, grid.Show(ctx, "reviewer-1", "t-r1"))

	got := grid.Wall()
	require.Len(t, got.Slots, 3)
	assert.Equal(t, "worker", got.Slots[0].Role)
	assert.Equal(t, "reviewer-3", got.Slots[1].Role)
	assert.Equal(t, "reviewer-1", got.Slots[2].Role)

	shows := fakeApp.showRequests()
	require.Len(t, shows, 5)
	assert.Equal(t, "p2", shows[3].Pane)
	assert.Equal(t, "t-r3", shows[3].Terminal)
	assert.Equal(t, "p3", shows[4].Pane)
	assert.Equal(t, "t-r1", shows[4].Terminal)

	// Nil and disabled grids handle Release safely.
	var nilGrid *Grid
	nilGrid.Release("worker")
	grid.mu.Lock()
	grid.disableLocked()
	grid.mu.Unlock()
	grid.Release("worker")
	assert.NotEmpty(t, saved)
}

func TestRunnerRetireStopsAgentsSpareAndReleasesSlot(t *testing.T) {
	t.Parallel()
	fake := newFakeHC()
	fake.killDelay = 1
	fakeApp := &wallFakeApp{}
	wall := Wall{
		Space: "sp-1",
		Tab:   "tb-1",
		Slots: []Slot{
			{Pane: "p1", Terminal: "t-s1"},
			{Pane: "p2", Terminal: "t-s2"},
		},
	}
	grid := NewGrid(wall, WallOptions{RunID: "run-1", AppCommand: fakeApp.command}, nil)
	runner := newCoreRunnerInGrid(t, fake, grid)
	defer func() { _ = runner.Close(context.Background()) }()

	inner := fakeAdapter{name: "claude", args: []string{"--model", "top"}}
	worker, err := runner.Wrap(inner, "worker")
	require.NoError(t, err)
	rev2, err := runner.Wrap(inner, "reviewer-2")
	require.NoError(t, err)

	ctx := context.Background()
	_, err = worker.Run(ctx, harness.Request{Dir: runner.worktree, Prompt: "w1"})
	require.NoError(t, err)
	_, err = rev2.Run(ctx, harness.Request{Dir: runner.worktree, Prompt: "r2"})
	require.NoError(t, err)

	// Start a warm spare for reviewer-2 (under its -b alternate name).
	runner.Warm(ctx, "reviewer-2", inner, harness.Request{Dir: runner.worktree, Model: "top"})
	spare := runner.pendingSpare("reviewer-2")
	require.NotNil(t, spare)
	<-spare.ready

	// Simulate shrinking the lineup before retiring reviewer-2; hosted names
	// must still stop the original base and spare names.
	runner.SetReviewers(1)
	require.NoError(t, runner.Retire(ctx, "reviewer-2"))

	// Both reviewer-2's live agent and its warm spare must be gone, while
	// worker stays live.
	fake.mu.Lock()
	_, hasWorker := fake.terminals[agentName("rate-limit-api", "worker", 2)]
	_, hasRev2 := fake.terminals[agentName("rate-limit-api", "reviewer-2", 2)]
	_, hasRev2Spare := fake.terminals[spareName("rate-limit-api", "reviewer-2", 2)]
	fake.mu.Unlock()
	assert.True(t, hasWorker)
	assert.False(t, hasRev2)
	assert.False(t, hasRev2Spare)

	slots := grid.Wall().Slots
	require.Len(t, slots, 2)
	assert.Equal(t, "worker", slots[0].Role)
	assert.Empty(t, slots[1].Role)

	// A new role reuses the freed slot 1.
	require.NoError(t, grid.Show(ctx, "final-worker", "t-fw"))
	assert.Equal(t, "final-worker", grid.Wall().Slots[1].Role)
}

func TestGridRunTabGrowsDownThenStartsASecondColumn(t *testing.T) {
	t.Parallel()
	fakeHC := &wallFakeHC{}
	fakeApp := &wallFakeApp{splits: []paneSplitResult{
		{Pane: "p-grow-1", Terminal: "t-grow-1"},
		{Pane: "p-grow-2", Terminal: "t-grow-2"},
	}}
	wall := Wall{
		Space:  "sp-1",
		Tab:    "tb-1",
		RunTab: true,
		Slots: []Slot{
			{Role: "worker", Pane: "p1", Terminal: "t1"},
			{Role: "reviewer-1", Pane: "p2", Terminal: "t2"},
		},
	}
	grid := NewGrid(wall, WallOptions{
		RunID:       "run-1",
		CoreCommand: fakeHC.command,
		AppCommand:  fakeApp.command,
	}, nil)
	ctx := context.Background()

	require.NoError(t, grid.Show(ctx, "reviewer-2", "t-r2"))
	require.NoError(t, grid.Show(ctx, "reviewer-3", "t-r3"))

	splits := fakeApp.splitRequests()
	require.Len(t, splits, 2)
	assert.Equal(t, "p2", splits[0].Pane, "a third role stacks under the first column")
	assert.Equal(t, "down", splits[0].Direction)
	assert.Equal(t, "p-grow-1", splits[1].Pane, "a fourth role starts the second column")
	assert.Equal(t, "right", splits[1].Direction)
}

func TestGridRunTabRebuildsClosedSlotDown(t *testing.T) {
	t.Parallel()
	fakeHC := &wallFakeHC{}
	fakeApp := &wallFakeApp{
		lsState: appLS{
			Spaces: []appSpace{
				{ID: "sp-1", Tabs: []appTab{{ID: "tb-1", Terminals: []appTerminal{{Terminal: "t1", Pane: "p1"}}}}},
			},
		},
		splits:      []paneSplitResult{{Pane: "p9", Terminal: "t99"}},
		showPaneErr: map[string]error{"p2": errors.New("pane not found")},
	}
	wall := Wall{
		Space:  "sp-1",
		Tab:    "tb-1",
		RunTab: true,
		Slots: []Slot{
			{Role: "worker", Pane: "p1", Terminal: "t1"},
			{Pane: "p2", Terminal: "t2"},
		},
	}
	grid := NewGrid(wall, WallOptions{
		RunID:       "run-1",
		CoreCommand: fakeHC.command,
		AppCommand:  fakeApp.command,
	}, nil)

	require.NoError(t, grid.Show(context.Background(), "reviewer-1", "t-r1"))

	splits := fakeApp.splitRequests()
	require.Len(t, splits, 1)
	assert.Equal(t, "p1", splits[0].Pane)
	assert.Equal(t, "down", splits[0].Direction, "a two-slot run-tab grid rebuilds downward")
	assert.Equal(t, "p9", grid.Wall().Slots[1].Pane)
}
