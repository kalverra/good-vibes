package runview

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/orchestrate"
)

// holdFixture builds a sequential run holding from since until and loads it at
// now. The blocker is whatever the caller sets.
func holdFixture(
	t *testing.T,
	mutate func(*orchestrate.Run, time.Time, time.Time),
) (*View, time.Time) {
	t.Helper()
	now := time.Date(2026, 11, 4, 12, 0, 0, 0, time.UTC)
	since := now.Add(-2 * time.Minute)
	until := now.Add(30 * time.Minute)
	root, cfg := fixtureWithRun(t, func(run *orchestrate.Run) {
		run.Group = nil
		mutate(run, since, until)
	})
	view, err := LoadAt(cfg, root, fixtureSlug, "", now)
	require.NoError(t, err)
	return view, now
}

func TestHoldsABlockedTurn(t *testing.T) {
	t.Parallel()
	view, now := holdFixture(t, func(run *orchestrate.Run, since, until time.Time) {
		run.Blocker = &orchestrate.Blocker{
			Role:     "worker",
			Agent:    "worker-p1",
			Question: "Which queue backend?",
			Remedy:   "Answer in the pane.",
		}
		run.Hold = &orchestrate.Hold{Kind: orchestrate.HoldBlocked, Since: since, Until: until}
	})

	require.True(t, view.Held(now))
	require.NotNil(t, view.Hold)
	assert.Equal(t, orchestrate.HoldBlocked, view.Hold.Kind)
	require.NotNil(t, view.Blocker)
	require.NotNil(t, view.Blocker.Hold, "the blocker carries the same cursor's hold")
	assert.Equal(t,
		"worker in Herdr agent worker-p1 needs you · waiting 2m, gives up at 12:30",
		view.HoldHeading(now))
	assert.Equal(t, "Open the agent; the run continues by itself.", view.HoldAction(now))
	assert.False(t, view.HoldExpired(now))
}

func TestHoldsAQuestion(t *testing.T) {
	t.Parallel()
	view, now := holdFixture(t, func(run *orchestrate.Run, since, until time.Time) {
		run.Blocker = &orchestrate.Blocker{
			Role:     "reviewer-1",
			Agent:    "reviewer-p1",
			Question: "Include generated files?",
		}
		run.Hold = &orchestrate.Hold{Kind: orchestrate.HoldQuestion, Since: since, Until: until}
	})

	assert.Equal(t,
		"reviewer-1 in Herdr agent reviewer-p1 needs you · waiting 2m, gives up at 12:30",
		view.HoldHeading(now))
	assert.Equal(t, "Open the agent; the run continues by itself.", view.HoldAction(now))
}

func TestHoldsAFailedPreCheck(t *testing.T) {
	t.Parallel()
	view, now := holdFixture(t, func(run *orchestrate.Run, since, until time.Time) {
		run.Blocker = &orchestrate.Blocker{
			Role:     "worker",
			Question: "pre-checks failed:\n  lint: exit status 1\n    next: fix lint",
			Remedy:   "fix lint",
		}
		run.Hold = &orchestrate.Hold{
			Kind:  orchestrate.HoldPreCheck,
			Since: since,
			Until: until,
			Check: "lint",
		}
	})

	assert.Equal(t,
		"pre-check lint failed · rechecking, gives up at 12:30",
		view.HoldHeading(now))
	assert.Equal(t, "fix lint", view.HoldAction(now))
}

func TestHoldsAFailedPreCheckWithoutAName(t *testing.T) {
	t.Parallel()
	view, now := holdFixture(t, func(run *orchestrate.Run, since, until time.Time) {
		run.Blocker = &orchestrate.Blocker{Role: "worker", Remedy: "fix it"}
		run.Hold = &orchestrate.Hold{Kind: orchestrate.HoldPreCheck, Since: since, Until: until}
	})

	assert.Equal(t, "pre-check failed · rechecking, gives up at 12:30", view.HoldHeading(now))
	assert.Equal(t, "fix it", view.HoldAction(now))
}

func TestHoldsARetry(t *testing.T) {
	t.Parallel()
	view, now := holdFixture(t, func(run *orchestrate.Run, since, _ time.Time) {
		run.Blocker = nil
		run.Hold = &orchestrate.Hold{
			Kind:  orchestrate.HoldRetry,
			Since: since,
			Until: since.Add(23 * time.Minute),
			Try:   2,
			Of:    3,
		}
	})

	assert.Nil(t, view.Blocker, "a retry hold saves no blocker")
	require.NotNil(t, view.Hold)
	assert.True(t, view.Held(now))
	assert.Equal(t, "transient failure · retry 2/3 at 12:21", view.HoldHeading(now))
	assert.Empty(t, view.HoldAction(now), "a retry needs no recovery action")
}

func TestHoldPastItsDeadlineReadsAsAStop(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 4, 12, 0, 0, 0, time.UTC)
	root, cfg := fixtureWithRun(t, func(run *orchestrate.Run) {
		run.Group = nil
		run.Blocker = &orchestrate.Blocker{Role: "worker", Question: "Still there?"}
		run.Hold = &orchestrate.Hold{
			Kind:  orchestrate.HoldBlocked,
			Since: now.Add(-40 * time.Minute),
			Until: now.Add(-10 * time.Minute),
		}
	})
	view, err := LoadAt(cfg, root, fixtureSlug, "", now)
	require.NoError(t, err)

	assert.False(t, view.Held(now), "an expired hold is not a live wait")
	assert.Nil(t, view.Hold)
	assert.Empty(t, view.HoldHeading(now), "an expired hold falls back to stopped wording")
	assert.True(t, view.HoldExpired(now))
	require.NotNil(t, view.Blocker)
	require.NotNil(t, view.Blocker.Hold, "the blocker keeps the saved hold for a reader")
}

func TestHoldResolvesFromAHandGroupLane(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 4, 12, 0, 0, 0, time.UTC)
	root, cfg := fixtureWithRun(t, func(run *orchestrate.Run) {
		require.NotNil(t, run.Group)
		run.Blocker = nil
		run.Group.Lanes[0].Blocker = &orchestrate.Blocker{
			Role:     "worker",
			Agent:    "worker-p2",
			Question: "Which index?",
		}
		run.Group.Lanes[0].Hold = &orchestrate.Hold{
			Kind:  orchestrate.HoldBlocked,
			Since: now.Add(-time.Minute),
			Until: now.Add(10 * time.Minute),
		}
	})
	view, err := LoadAt(cfg, root, fixtureSlug, "", now)
	require.NoError(t, err)

	require.True(t, view.Held(now))
	require.NotNil(t, view.Blocker)
	assert.Equal(t, "worker-p2", view.Blocker.Role, "the lane's phase qualifies the role")
	assert.Equal(t,
		"worker-p2 in Herdr agent worker-p2 needs you · waiting 1m, gives up at 12:10",
		view.HoldHeading(now))
}

// TestHoldPairsWithItsOwnLaneBlocker pins that a live hold and the view's
// blocker come from the same cursor. A settling lane can keep its blocker while
// another lane holds, so the first blocker in design order is not the owner.
func TestHoldPairsWithItsOwnLaneBlocker(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 4, 12, 0, 0, 0, time.UTC)
	root, cfg := fixtureWithRun(t, func(run *orchestrate.Run) {
		require.NotNil(t, run.Group)
		require.GreaterOrEqual(t, len(run.Group.Lanes), 2)
		run.Blocker = nil
		run.Hold = nil
		run.Group.Lanes[0].Blocker = &orchestrate.Blocker{
			Role:     "worker",
			Agent:    "worker-p2",
			Question: "Lane one question",
			Remedy:   "Lane one remedy",
		}
		run.Group.Lanes[0].Hold = nil
		run.Group.Lanes[1].Blocker = &orchestrate.Blocker{
			Role:     "reviewer-1",
			Agent:    "reviewer-p3",
			Question: "Lane two question",
			Remedy:   "Lane two remedy",
		}
		run.Group.Lanes[1].Hold = &orchestrate.Hold{
			Kind:  orchestrate.HoldBlocked,
			Since: now.Add(-time.Minute),
			Until: now.Add(10 * time.Minute),
		}
	})
	view, err := LoadAt(cfg, root, fixtureSlug, "", now)
	require.NoError(t, err)

	require.NotNil(t, view.Hold, "the later lane is the live wait")
	require.NotNil(t, view.Blocker)
	assert.Equal(t, 2, view.Blocker.Lane, "the blocker comes from the holding lane")
	assert.Equal(t, "reviewer-1-p3", view.Blocker.Role)
	assert.Equal(t, "reviewer-p3", view.Blocker.Agent)
	assert.Equal(t, "Lane two question", view.Blocker.Question)
	assert.Contains(t, view.HoldHeading(now), "reviewer-1-p3")
	assert.NotContains(t, view.HoldHeading(now), "worker-p2")
}

// TestHoldPrefersALaneNeedingAPerson pins that a retry in one lane cannot hide a
// dialog in another. The view picks the first hold that needs a person and keeps
// that lane's blocker, falling back to a retry only when no lane waits on one.
func TestHoldPrefersALaneNeedingAPerson(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 4, 12, 0, 0, 0, time.UTC)
	root, cfg := fixtureWithRun(t, func(run *orchestrate.Run) {
		require.NotNil(t, run.Group)
		require.GreaterOrEqual(t, len(run.Group.Lanes), 2)
		run.Blocker = nil
		run.Hold = nil
		run.Group.Lanes[0].Blocker = nil
		run.Group.Lanes[0].Hold = &orchestrate.Hold{
			Kind:  orchestrate.HoldRetry,
			Since: now.Add(-30 * time.Second),
			Until: now.Add(30 * time.Second),
			Try:   2,
			Of:    3,
		}
		run.Group.Lanes[1].Blocker = &orchestrate.Blocker{
			Role:     "reviewer-1",
			Agent:    "reviewer-p3",
			Question: "Lane two question",
			Remedy:   "Lane two remedy",
		}
		run.Group.Lanes[1].Hold = &orchestrate.Hold{
			Kind:  orchestrate.HoldBlocked,
			Since: now.Add(-time.Minute),
			Until: now.Add(10 * time.Minute),
		}
	})
	view, err := LoadAt(cfg, root, fixtureSlug, "", now)
	require.NoError(t, err)

	require.NotNil(t, view.Hold)
	assert.Equal(t, orchestrate.HoldBlocked, view.Hold.Kind, "a person's block outranks a retry")
	require.NotNil(t, view.Blocker, "the blocked lane keeps its blocker")
	assert.Equal(t, "reviewer-1-p3", view.Blocker.Role)
	assert.Equal(t, "Lane two question", view.Blocker.Question)
	assert.Contains(t, view.HoldHeading(now), "reviewer-1-p3")
	assert.NotContains(t, view.HoldHeading(now), "transient failure")
}
