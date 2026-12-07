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

// testWall is an opened wall with no agent panes.
func testWall() Wall {
	return Wall{
		Space:   "sp-1",
		Tab:     "tb-1",
		RunTab:  true,
		RunPane: "p0",
	}
}

func TestGridShowOpensRunPaneRightThenStacksConcurrentAgents(t *testing.T) {
	t.Parallel()
	fakeHC := &wallFakeHC{}
	fakeApp := &wallFakeApp{}
	var saved []Wall
	grid := NewGrid(testWall(), WallOptions{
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
	require.NoError(t, grid.Show(ctx, "worker", "t-w2")) // swap in place
	require.NoError(t, grid.Show(ctx, "reviewer-1", "t-r1"))

	shows := fakeApp.showRequests()
	require.Len(t, shows, 3)
	assert.Equal(t, "p1", shows[0].Pane)
	assert.Equal(t, "t-w1", shows[0].Terminal)
	assert.Equal(t, "p1", shows[1].Pane, "a new agent swaps into the role's pane")
	assert.Equal(t, "t-w2", shows[1].Terminal)
	assert.Equal(t, "p2", shows[2].Pane, "a concurrent agent stacks under the last pane")
	assert.Equal(t, "t-r1", shows[2].Terminal)

	splits := fakeApp.splitRequests()
	require.Len(t, splits, 2)
	assert.Equal(t, "p0", splits[0].Pane)
	assert.Equal(t, "right", splits[0].Direction, "the first pane splits the run pane right")
	assert.Equal(t, "p1", splits[1].Pane)
	assert.Equal(t, "down", splits[1].Direction, "later concurrent panes stack down")

	slots := grid.Wall().Slots
	require.Len(t, slots, 2)
	assert.Equal(t, Slot{Role: "worker", Pane: "p1", Terminal: "t11"}, slots[0])
	assert.Equal(t, Slot{Role: "reviewer-1", Pane: "p2", Terminal: "t12"}, slots[1])

	// One save per opened pane; an in-place swap leaves the wall unchanged.
	require.Len(t, saved, 2)
	assert.Len(t, saved[0].Slots, 1)
	assert.Len(t, saved[1].Slots, 2)
}

func TestGridShowRestoresFocus(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		prior appStatus
		want  []focusRequest
	}{
		{
			name:  "another space",
			prior: appStatus{Space: "sp-2", Tab: "tb-2", Pane: "p-2"},
			want: []focusRequest{
				{Command: "space.select", ID: "sp-2"},
				{Command: "tab.select", ID: "tb-2"},
				{Command: "pane.focus", Pane: "p-2"},
			},
		},
		{
			name:  "another tab in the same space",
			prior: appStatus{Space: "sp-1", Tab: "tb-2", Pane: "p-2"},
			want: []focusRequest{
				{Command: "tab.select", ID: "tb-2"},
				{Command: "pane.focus", Pane: "p-2"},
			},
		},
		{
			name:  "another pane in the same tab",
			prior: appStatus{Space: "sp-1", Tab: "tb-1", Pane: "p-2"},
			want:  []focusRequest{{Command: "pane.focus", Pane: "p-2"}},
		},
		{
			name:  "the target pane already",
			prior: appStatus{Space: "sp-1", Tab: "tb-1", Pane: "p1"},
			want:  nil,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			fakeApp := &wallFakeApp{statusState: tc.prior}
			fakeHC := &wallFakeHC{}
			grid := NewGrid(testWall(), WallOptions{
				RunID:       "run-1",
				CoreCommand: fakeHC.command,
				AppCommand:  fakeApp.command,
			}, nil)
			ctx := context.Background()

			require.NoError(t, grid.Show(ctx, "worker", "t-w"))
			assert.Equal(t, 1, fakeApp.statusCalls(), "one snapshot per opening")
			assert.Equal(t, tc.want, fakeApp.focusRequests())
			require.Len(t, fakeApp.showRequests(), 1)

			// A repeated show is memoized: no snapshot and no restore.
			require.NoError(t, grid.Show(ctx, "worker", "t-w"))
			assert.Equal(t, 1, fakeApp.statusCalls())
			assert.Equal(t, tc.want, fakeApp.focusRequests())
			assert.Len(t, fakeApp.showRequests(), 1)
		})
	}
}

func TestGridShowSkipsPlacementWhenFocusSnapshotFails(t *testing.T) {
	t.Parallel()
	fakeApp := &wallFakeApp{statusErr: errors.New("window busy")}
	fakeHC := &wallFakeHC{}
	var saved []Wall
	grid := NewGrid(testWall(), WallOptions{
		RunID:       "run-1",
		CoreCommand: fakeHC.command,
		AppCommand:  fakeApp.command,
	}, func(w Wall) error {
		saved = append(saved, w)
		return nil
	})
	ctx := context.Background()

	err := grid.Show(ctx, "worker", "t-w")
	require.ErrorContains(t, err, "read window focus")
	require.ErrorContains(t, err, "window busy")
	assert.Empty(t, fakeApp.showRequests(), "no show without a snapshot")
	assert.Empty(t, fakeApp.splitRequests(), "no pane without a snapshot")
	assert.Empty(t, saved)
	assert.Empty(t, grid.Wall().Slots)

	// A transient failure leaves the grid enabled for the next placement.
	fakeApp.mu.Lock()
	fakeApp.statusErr = nil
	fakeApp.mu.Unlock()
	require.NoError(t, grid.Show(ctx, "worker", "t-w"))
	require.Len(t, grid.Wall().Slots, 1)
}

func TestGridShowKeepsPaneWhenFocusRestoreFails(t *testing.T) {
	t.Parallel()
	fakeApp := &wallFakeApp{
		statusState: appStatus{Space: "sp-2", Tab: "tb-2", Pane: "p-2"},
		commandErrs: map[string]error{"space.select": errors.New("space gone")},
	}
	fakeHC := &wallFakeHC{}
	var saved []Wall
	grid := NewGrid(testWall(), WallOptions{
		RunID:       "run-1",
		CoreCommand: fakeHC.command,
		AppCommand:  fakeApp.command,
	}, func(w Wall) error {
		saved = append(saved, w)
		return nil
	})
	ctx := context.Background()

	err := grid.Show(ctx, "worker", "t-w")
	require.ErrorContains(t, err, "restore focus to space sp-2")
	require.Len(t, fakeApp.showRequests(), 1, "the agent is visible before the restore fails")
	require.Len(t, grid.Wall().Slots, 1)
	assert.Equal(t, "worker", grid.Wall().Slots[0].Role)
	require.NotEmpty(t, saved)
	assert.Equal(t, "worker", saved[len(saved)-1].Slots[0].Role)

	// The failed restore does not disable the grid or clear the memo.
	assert.False(t, grid.disabled)
	require.NoError(t, grid.Show(ctx, "worker", "t-w"))
	assert.Len(t, fakeApp.showRequests(), 1, "memo hit after the visible show")
	err = grid.Show(ctx, "reviewer-1", "t-r1")
	require.ErrorContains(t, err, "restore focus to space sp-2")
	require.Len(t, grid.Wall().Slots, 2)
	assert.Len(t, fakeApp.showRequests(), 2)
}

func TestGridShowRelocatesStaleRunPane(t *testing.T) {
	t.Parallel()
	fakeApp := &wallFakeApp{
		lsState: appLS{
			Spaces: []appSpace{{
				ID: "sp-run",
				Tabs: []appTab{{
					ID:        "tb-run",
					Terminals: []appTerminal{{Terminal: "t16", Pane: "p9"}},
				}},
			}},
		},
		splitFailAt: 1,
	}
	fakeHC := &wallFakeHC{}
	grid := NewGrid(testWall(), WallOptions{
		RunID:       "run-1",
		Terminal:    "t16",
		CoreCommand: fakeHC.command,
		AppCommand:  fakeApp.command,
	}, nil)

	require.NoError(t, grid.Show(context.Background(), "worker", "t-w"))

	splits := fakeApp.splitRequests()
	require.Len(t, splits, 2)
	assert.Equal(t, "p0", splits[0].Pane, "the stale saved pane is tried first")
	assert.Equal(t, "p9", splits[1].Pane, "a failed split re-locates the run pane once")
	assert.Equal(t, "right", splits[1].Direction)

	wall := grid.Wall()
	assert.Equal(t, "p9", wall.RunPane)
	assert.Equal(t, "sp-run", wall.Space)
	assert.Equal(t, "tb-run", wall.Tab)
	require.Len(t, wall.Slots, 1)
	assert.Equal(t, "p1", wall.Slots[0].Pane)
}

func TestGridShowCapsAtSixPanes(t *testing.T) {
	t.Parallel()
	fakeApp := &wallFakeApp{}
	fakeHC := &wallFakeHC{}
	var saved []Wall
	grid := NewGrid(testWall(), WallOptions{
		RunID:       "run-1",
		CoreCommand: fakeHC.command,
		AppCommand:  fakeApp.command,
	}, func(w Wall) error {
		saved = append(saved, w)
		return nil
	})
	ctx := context.Background()

	for i := range maxWallSlots {
		require.NoError(t, grid.Show(ctx, fmt.Sprintf("role-%d", i), fmt.Sprintf("t-%d", i)))
	}
	require.NoError(t, grid.Show(ctx, "overflow", "t-overflow"), "overflow stays hidden without failing")
	require.NoError(t, grid.Show(ctx, "role-0", "t-0"), "an open role still memoizes")

	assert.Len(t, fakeApp.splitRequests(), maxWallSlots)
	assert.Len(t, fakeApp.showRequests(), maxWallSlots)
	assert.Len(t, grid.Wall().Slots, maxWallSlots)
	require.Len(t, saved, maxWallSlots)
}

func TestGridShowLaneRace(t *testing.T) {
	t.Parallel()
	fakeApp := &wallFakeApp{}
	fakeHC := &wallFakeHC{}
	var saveMu sync.Mutex
	var lastSaved Wall
	grid := NewGrid(testWall(), WallOptions{
		RunID:       "run-1",
		CoreCommand: fakeHC.command,
		AppCommand:  fakeApp.command,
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
	assert.Equal(t, len(roles)*2, fakeApp.statusCalls())
	assert.Len(t, fakeApp.splitRequests(), len(roles))
}

func TestGridShowFailureClosesPlaceholderAndStaysEnabled(t *testing.T) {
	t.Parallel()
	fakeHC := &wallFakeHC{}
	fakeApp := &wallFakeApp{showErr: errors.New("pane not found")}
	var saved []Wall
	grid := NewGrid(testWall(), WallOptions{
		RunID:       "run-1",
		AppCommand:  fakeApp.command,
		CoreCommand: fakeHC.command,
	}, func(w Wall) error {
		saved = append(saved, w)
		return nil
	})
	ctx := context.Background()

	err := grid.Show(ctx, "worker", "t-w")
	require.ErrorContains(t, err, "pane not found")
	require.Len(t, fakeApp.splitRequests(), 1)
	assert.Empty(t, grid.Wall().Slots, "a pane that cannot show its agent is not kept")
	assert.Empty(t, saved)
	assert.False(t, grid.disabled)

	// The split's placeholder closes instead of lingering empty.
	require.Len(t, fakeHC.callsMatching("kill"), 1)
	assert.Equal(t, "t11", fakeHC.callsMatching("kill")[0][1])
	require.Len(t, fakeHC.callsMatching("rm"), 1)

	fakeApp.mu.Lock()
	fakeApp.showErr = nil
	fakeApp.mu.Unlock()
	require.NoError(t, grid.Show(ctx, "worker", "t-w"))
	require.Len(t, grid.Wall().Slots, 1)
}

func TestGridMissingHerdrAppDisables(t *testing.T) {
	t.Parallel()
	var appCalls int
	missingApp := func(context.Context, ...string) ([]byte, []byte, error) {
		appCalls++
		return nil, nil, exec.ErrNotFound
	}
	grid := NewGrid(testWall(), WallOptions{
		RunID:      "run-1",
		AppCommand: missingApp,
	}, nil)
	ctx := context.Background()

	err := grid.Show(ctx, "worker", "t-w")
	require.ErrorIs(t, err, exec.ErrNotFound)
	assert.True(t, grid.disabled)
	assert.Empty(t, grid.Wall().Slots)

	require.NoError(t, grid.Show(ctx, "worker", "t-w"))
	assert.Equal(t, 1, appCalls, "a disabled grid makes no more app calls")
}

func TestGridShowWithoutRunPaneFailsWithoutAppCalls(t *testing.T) {
	t.Parallel()
	fakeHC := &wallFakeHC{}
	fakeApp := &wallFakeApp{}
	grid := NewGrid(Wall{Space: "sp-1", Tab: "tb-1", RunTab: true}, WallOptions{
		RunID:       "run-1",
		CoreCommand: fakeHC.command,
		AppCommand:  fakeApp.command,
	}, nil)

	err := grid.Show(context.Background(), "worker", "t-w")
	require.ErrorContains(t, err, "no run pane")
	assert.Empty(t, fakeApp.calls)
	assert.Empty(t, fakeHC.calls)
}

func TestGridHideDetachesAndClosesPlaceholder(t *testing.T) {
	t.Parallel()
	fakeHC := &wallFakeHC{}
	fakeApp := &wallFakeApp{}
	var saved []Wall
	grid := NewGrid(testWall(), WallOptions{
		RunID:       "run-1",
		CoreCommand: fakeHC.command,
		AppCommand:  fakeApp.command,
	}, func(w Wall) error {
		saved = append(saved, w)
		return nil
	})
	ctx := context.Background()

	require.NoError(t, grid.Show(ctx, "worker", "t-w"))
	grid.Hide(ctx, "worker")

	shows := fakeApp.showRequests()
	require.Len(t, shows, 2)
	assert.Equal(t, "p1", shows[1].Pane)
	assert.Empty(t, shows[1].Terminal, "hide detaches the agent before closing the pane")

	kills := fakeHC.callsMatching("kill")
	require.Len(t, kills, 1)
	assert.Equal(t, "t11", kills[0][1], "only the ephemeral placeholder terminal is killed")
	require.Len(t, fakeHC.callsMatching("rm"), 1)

	assert.Empty(t, grid.Wall().Slots)
	require.NotEmpty(t, saved)
	assert.Empty(t, saved[len(saved)-1].Slots)
	assert.Equal(t, "p0", saved[len(saved)-1].RunPane, "the run pane anchor stays on the wall")

	// Hiding the role again is a no-op.
	grid.Hide(ctx, "worker")
	assert.Len(t, fakeApp.showRequests(), 2)
	assert.Len(t, fakeHC.callsMatching("kill"), 1)
}

func TestGridHideUnknownRoleIsNoOp(t *testing.T) {
	t.Parallel()
	fakeHC := &wallFakeHC{}
	fakeApp := &wallFakeApp{}
	grid := NewGrid(testWall(), WallOptions{
		RunID:       "run-1",
		CoreCommand: fakeHC.command,
		AppCommand:  fakeApp.command,
	}, nil)

	grid.Hide(context.Background(), "worker")
	assert.Empty(t, fakeApp.calls)
	assert.Empty(t, fakeHC.calls)
}

func TestGridReleaseHidesSlot(t *testing.T) {
	t.Parallel()
	fakeHC := &wallFakeHC{}
	fakeApp := &wallFakeApp{}
	grid := NewGrid(testWall(), WallOptions{
		RunID:       "run-1",
		CoreCommand: fakeHC.command,
		AppCommand:  fakeApp.command,
	}, nil)

	require.NoError(t, grid.Show(context.Background(), "worker", "t-w"))
	grid.Release("worker")

	assert.Empty(t, grid.Wall().Slots)
	require.Len(t, fakeHC.callsMatching("kill"), 1)
	assert.Equal(t, "t11", fakeHC.callsMatching("kill")[0][1])

	// Nil and disabled grids handle Release safely.
	var nilGrid *Grid
	nilGrid.Release("worker")
	grid.mu.Lock()
	grid.disableLocked()
	grid.mu.Unlock()
	grid.Release("worker")
}

func TestGridCloseHidesEverySlot(t *testing.T) {
	t.Parallel()
	fakeHC := &wallFakeHC{}
	fakeApp := &wallFakeApp{}
	var saved []Wall
	grid := NewGrid(testWall(), WallOptions{
		RunID:       "run-1",
		CoreCommand: fakeHC.command,
		AppCommand:  fakeApp.command,
	}, func(w Wall) error {
		saved = append(saved, w)
		return nil
	})
	ctx := context.Background()

	require.NoError(t, grid.Show(ctx, "worker", "t-w"))
	require.NoError(t, grid.Show(ctx, "reviewer-1", "t-r1"))
	grid.Close(ctx)

	assert.Empty(t, grid.Wall().Slots)
	assert.Len(t, fakeApp.showRequests(), 4, "two opens and two detaches")
	var killed []string
	for _, call := range fakeHC.callsMatching("kill") {
		killed = append(killed, call[1])
	}
	assert.Equal(t, []string{"t12", "t11"}, killed)
	require.NotEmpty(t, saved)
	assert.Empty(t, saved[len(saved)-1].Slots)

	grid.Close(ctx)
	assert.Len(t, fakeApp.showRequests(), 4, "a second close hides nothing")
}

func TestCoreWarmSpareUnplacedUntilAdopted(t *testing.T) {
	t.Parallel()
	fake := newFakeHC()
	fake.killDelay = 1
	fakeApp := &wallFakeApp{
		statusState: appStatus{Space: "sp-2", Tab: "tb-2", Pane: "p-2"},
	}
	fakeHC := &wallFakeHC{}
	grid := NewGrid(testWall(), WallOptions{
		RunID:       "run-1",
		CoreCommand: fakeHC.command,
		AppCommand:  fakeApp.command,
	}, nil)
	runner := newCoreRunnerInGrid(t, fake, grid)
	defer func() { _ = runner.Close(context.Background()) }()

	inner := fakeAdapter{name: "claude", args: []string{"--model", "top"}}
	adapter, err := runner.Wrap(inner, "worker")
	require.NoError(t, err)

	// Start a live agent first: its clean turn opens and closes one pane.
	first, err := adapter.Run(context.Background(), harness.Request{
		Dir: runner.worktree, Prompt: "one", Model: "top",
	})
	require.NoError(t, err)
	require.NotEmpty(t, first.Session)
	shows := fakeApp.showRequests()
	require.Len(t, shows, 2)
	assert.Equal(t, "p1", shows[0].Pane)
	assert.Empty(t, shows[1].Terminal, "a clean turn closes its pane")
	require.Equal(t, 1, fakeApp.statusCalls())
	require.Len(t, fakeApp.splitRequests(), 1)

	// Warm a spare; it must not call terminal.show while waiting.
	runner.Warm(context.Background(), "worker", inner, harness.Request{
		Dir: runner.worktree, Model: "top",
	})
	spare := runner.pendingSpare("worker")
	require.NotNil(t, spare)
	<-spare.ready
	require.NoError(t, spare.err)
	assert.Len(t, fakeApp.showRequests(), 2, "warm spare must stay unplaced until adopted")
	assert.Equal(t, 1, fakeApp.statusCalls(), "a warm spare takes no focus snapshot")

	// Adopt the spare in the next turn; it opens a fresh pane and shows the
	// spare there, then closes the pane when the turn settles.
	_, err = adapter.Run(context.Background(), harness.Request{
		Dir: runner.worktree, Prompt: "two", Model: "top",
	})
	require.NoError(t, err)

	shows = fakeApp.showRequests()
	require.Len(t, shows, 4)
	assert.Equal(t, "p2", shows[2].Pane)
	assert.Equal(t, spare.info.Pane, shows[2].Terminal)
	assert.Empty(t, shows[3].Terminal)
	assert.Equal(t, 2, fakeApp.statusCalls())
	assert.Len(t, fakeApp.focusRequests(), 2*3)
	assert.Len(t, fakeApp.splitRequests(), 2, "the closed pane needs a fresh split for the adopted spare")
}

func TestCoreKeptAgentOnResumeOpensPane(t *testing.T) {
	t.Parallel()
	fake := newFakeHC()
	fakeApp := &wallFakeApp{
		statusState: appStatus{Space: "sp-1", Tab: "tb-2", Pane: "p-2"},
	}
	fakeHC := &wallFakeHC{}
	grid := NewGrid(testWall(), WallOptions{
		RunID:       "run-1",
		CoreCommand: fakeHC.command,
		AppCommand:  fakeApp.command,
	}, nil)
	runner := newCoreRunnerInGrid(t, fake, grid)
	name := agentName("rate-limit-api", "worker", 2)
	fake.addAgent(name, "claude", statusIdle, runner.worktree)

	adapter, err := runner.Wrap(fakeAdapter{name: "claude"}, "worker")
	require.NoError(t, err)

	// First turn after resume keeps the live agent, opens its pane, and closes
	// the pane again once the turn settles.
	res, err := adapter.Run(context.Background(), harness.Request{
		Dir:           runner.worktree,
		Prompt:        "continue",
		Session:       "prev-session",
		ResumePending: true,
	})
	require.NoError(t, err)
	shows := fakeApp.showRequests()
	require.Len(t, shows, 2)
	assert.Equal(t, "p1", shows[0].Pane)
	assert.Equal(t, "t-"+name, shows[0].Terminal)
	assert.Empty(t, shows[1].Terminal, "a clean resume closes its pane")

	// Second turn keeping the same agent opens a fresh pane, because the clean
	// first turn closed the earlier one.
	_, err = adapter.Run(context.Background(), harness.Request{
		Dir:     runner.worktree,
		Prompt:  "next",
		Session: res.Session,
	})
	require.NoError(t, err)
	shows = fakeApp.showRequests()
	require.Len(t, shows, 4)
	assert.Equal(t, "p2", shows[2].Pane)
	assert.Equal(t, "t-"+name, shows[2].Terminal)
	assert.Empty(t, shows[3].Terminal)
	assert.Equal(t, 2, fakeApp.statusCalls())
	assert.Len(t, fakeApp.focusRequests(), 2*2)
}

// TestCoreCleanTurnClosesPane pins the turn lifecycle: a clean turn closes its
// pane while the agent keeps running as a hidden sub-agent.
func TestCoreCleanTurnClosesPane(t *testing.T) {
	t.Parallel()
	fake := newFakeHC()
	fakeApp := &wallFakeApp{}
	fakeHC := &wallFakeHC{}
	grid := NewGrid(testWall(), WallOptions{
		RunID:       "run-1",
		CoreCommand: fakeHC.command,
		AppCommand:  fakeApp.command,
	}, nil)
	runner := newCoreRunnerInGrid(t, fake, grid)
	adapter, err := runner.Wrap(fakeAdapter{name: "claude"}, "worker")
	require.NoError(t, err)

	result, err := adapter.Run(context.Background(), harness.Request{
		Dir: runner.worktree, Prompt: "go",
	})
	require.NoError(t, err)
	assert.False(t, result.Blocked)
	assert.Empty(t, grid.Wall().Slots, "a clean turn closes its pane")

	shows := fakeApp.showRequests()
	require.Len(t, shows, 2)
	assert.Equal(t, "t-"+result.Agent, shows[0].Terminal)
	assert.Equal(t, "p1", shows[0].Pane)
	assert.Equal(t, "p1", shows[1].Pane)
	assert.Empty(t, shows[1].Terminal, "hide detaches the agent from the pane")
	assert.Equal(t, []string{"t11"}, killedPlaceholders(fakeHC), "only the placeholder terminal is closed")

	fake.mu.Lock()
	_, alive := fake.terminals[result.Agent]
	fake.mu.Unlock()
	assert.True(t, alive, "the agent keeps running as a hidden sub-agent")
}

// TestCoreBlockedTurnKeepsPaneUntilAnswered pins that a blocked turn leaves its
// pane open for a person, and the answer turn closes it once it settles.
func TestCoreBlockedTurnKeepsPaneUntilAnswered(t *testing.T) {
	t.Parallel()
	fake := newFakeHC()
	fake.startStatus = statusBlocked
	fakeApp := &wallFakeApp{}
	fakeHC := &wallFakeHC{}
	grid := NewGrid(testWall(), WallOptions{
		RunID:       "run-1",
		CoreCommand: fakeHC.command,
		AppCommand:  fakeApp.command,
	}, nil)
	runner := newCoreRunnerInGrid(t, fake, grid)
	adapter, err := runner.Wrap(fakeAdapter{name: "claude"}, "worker")
	require.NoError(t, err)

	result, err := adapter.Run(context.Background(), harness.Request{
		Dir: runner.worktree, Prompt: "go",
	})
	require.NoError(t, err)
	assert.True(t, result.Blocked)
	slots := grid.Wall().Slots
	require.Len(t, slots, 1, "a blocked turn keeps its pane open")
	assert.Equal(t, "worker", slots[0].Role)

	// The person answers the dialog; the answer turn settles cleanly.
	fake.mu.Lock()
	terminal := fake.terminals[result.Agent]
	terminal.status = statusIdle
	fake.terminals[result.Agent] = terminal
	fake.mu.Unlock()

	answered, err := adapter.(harness.Holder).Answered(context.Background(), harness.Request{})
	require.NoError(t, err)
	assert.False(t, answered.Blocked)
	assert.Empty(t, grid.Wall().Slots, "the settled answer turn closes its pane")
}

// killedPlaceholders lists the placeholder terminals Hide closed.
func killedPlaceholders(fake *wallFakeHC) []string {
	var killed []string
	for _, call := range fake.callsMatching("kill") {
		killed = append(killed, call[1])
	}
	return killed
}

func TestCorePlaceFailureWarnsOnceAndContinues(t *testing.T) {
	t.Parallel()
	fake := newFakeHC()
	fakeApp := &wallFakeApp{showErr: errors.New("app down")}
	fakeHC := &wallFakeHC{}
	grid := NewGrid(testWall(), WallOptions{
		RunID:       "run-1",
		CoreCommand: fakeHC.command,
		AppCommand:  fakeApp.command,
	}, nil)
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

func TestCoreFocusRestoreFailureWarnsAndKeepsRunSemantics(t *testing.T) {
	t.Parallel()
	fake := newFakeHC()
	fakeApp := &wallFakeApp{
		statusState: appStatus{Space: "sp-2", Tab: "tb-2", Pane: "p-2"},
		commandErrs: map[string]error{"space.select": errors.New("space gone")},
	}
	fakeHC := &wallFakeHC{}
	grid := NewGrid(testWall(), WallOptions{
		RunID:       "run-1",
		CoreCommand: fakeHC.command,
		AppCommand:  fakeApp.command,
	}, nil)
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

	first, err := adapter.Run(context.Background(), harness.Request{
		Dir: runner.worktree, Prompt: "one",
	})
	require.NoError(t, err)
	require.NotEmpty(t, first.Session)
	require.Len(t, fakeApp.showRequests(), 2, "the agent is visible despite the restore warning")
	assert.Equal(t, "p1", fakeApp.showRequests()[0].Pane)
	assert.Empty(t, fakeApp.showRequests()[1].Terminal, "a clean turn closes its pane")
	assert.Empty(t, grid.Wall().Slots)

	// The continued turn reuses the agent and opens a fresh pane, which closes
	// again. The restore warning is only reported once.
	second, err := adapter.Run(context.Background(), harness.Request{
		Dir: runner.worktree, Prompt: "two", Session: first.Session,
	})
	require.NoError(t, err)
	assert.NotEmpty(t, second.Session)
	require.Len(t, fakeApp.showRequests(), 4)
	assert.Equal(t, "p2", fakeApp.showRequests()[2].Pane)
	assert.Equal(t, 2, fakeApp.statusCalls())

	lines := strings.Split(strings.TrimSpace(stderr.String()), "\n")
	require.Len(t, lines, 1)
	assert.Contains(t, lines[0], "restore focus to space sp-2")
	assert.NotContains(t, lines[0], "run failed")
}

func TestCoreMissingHerdrAppWarnsOnceAndFallsBackToSubAgents(t *testing.T) {
	t.Parallel()
	fake := newFakeHC()
	var appCalls int
	missingApp := func(context.Context, ...string) ([]byte, []byte, error) {
		appCalls++
		return nil, nil, exec.ErrNotFound
	}
	grid := NewGrid(testWall(), WallOptions{
		RunID:      "run-1",
		AppCommand: missingApp,
	}, nil)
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

func TestRunnerRetireStopsAgentsSpareAndClosesSlot(t *testing.T) {
	t.Parallel()
	fake := newFakeHC()
	fake.killDelay = 1
	fakeApp := &wallFakeApp{}
	fakeHC := &wallFakeHC{}
	grid := NewGrid(testWall(), WallOptions{
		RunID:       "run-1",
		CoreCommand: fakeHC.command,
		AppCommand:  fakeApp.command,
	}, nil)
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
	assert.Empty(t, grid.Wall().Slots, "each clean turn closed its pane")

	// Start a warm spare for reviewer-2 (under its -b alternate name).
	runner.Warm(ctx, "reviewer-2", inner, harness.Request{Dir: runner.worktree, Model: "top"})
	spare := runner.pendingSpare("reviewer-2")
	require.NotNil(t, spare)
	<-spare.ready

	// Show the live reviewer beside the worker, as a held turn would.
	require.NoError(t, grid.Show(ctx, "worker", "t-w"))
	require.NoError(t, grid.Show(ctx, "reviewer-2", "t-r2"))
	require.Len(t, grid.Wall().Slots, 2)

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
	require.Len(t, slots, 1)
	assert.Equal(t, "worker", slots[0].Role)
	assert.Equal(t, "p3", slots[0].Pane)

	// A new role opens a fresh pane beside the remaining one.
	require.NoError(t, grid.Show(ctx, "final-worker", "t-fw"))
	slots = grid.Wall().Slots
	require.Len(t, slots, 2)
	assert.Equal(t, "final-worker", slots[1].Role)
	assert.Equal(t, "p5", slots[1].Pane)
}
