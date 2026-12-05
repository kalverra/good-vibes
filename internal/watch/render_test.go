package watch

import (
	"errors"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/orchestrate"
	"github.com/kalverra/good-vibes/internal/runview"
)

// update rewrites the render golden instead of comparing it.
var update = flag.Bool("update", false, "update golden files")

func testView() *runview.View {
	return &runview.View{
		Slug:       "rate-limit-api",
		TasksDone:  0,
		TasksTotal: 4,
		Phases:     []runview.Phase{{Number: 1}, {Number: 2}},
		Run: &orchestrate.Run{
			ID:          "20261028-120000-rate-limit-api",
			Profile:     "careful",
			Status:      orchestrate.Running,
			Branch:      "gv/rate-limit-api",
			Worktree:    ".good-vibes/worktrees/rate-limit-api",
			Updated:     "2026-10-28T12:00:00Z",
			Verify:      "passed",
			Checkpoints: []orchestrate.Checkpoint{{Name: "task-1"}},
		},
		Position: runview.Position{
			Phase:          1,
			PhaseName:      "Phase 1: Storage",
			Task:           1,
			TaskText:       "First task",
			Round:          2,
			MaxRounds:      3,
			MaxVerifyFails: 5,
		},
		Review: &runview.Review{
			File:     "review-t1-r2-1.md",
			Reviewer: "claude:top",
			Approved: false,
			Intent:   "Adds a rate limiter that matches the design.",
			Good:     []string{"Keeps the seam.", "Names the errors."},
			Issues:   2,
		},
	}
}

func testTail() Tail {
	return Tail{
		Name:  "worker-p1-t1-r2.log",
		Lines: []string{"working on it", "tests pass"},
	}
}

func TestRenderRunning(t *testing.T) {
	t.Parallel()
	frame := Render(testView(), testTail(), 100, false, "")

	assert.Contains(t, frame, "good-vibes watch  rate-limit-api")
	assert.Contains(t, frame, "20261028-120000-rate-limit-api")
	assert.Contains(t, frame, "careful")
	assert.Contains(t, frame, "running")
	assert.Contains(t, frame, "gv/rate-limit-api")
	assert.Contains(t, frame, "phase     1/2  Phase 1: Storage")
	assert.Contains(t, frame, "task      0/4  First task")
	assert.Contains(t, frame, "round     2/3")
	assert.Contains(t, frame, "verify    passed")
	assert.Contains(t, frame, "1 checkpoint(s)")
	assert.Contains(t, frame, "review-t1-r2-1.md")
	assert.Contains(t, frame, "changes  by claude:top")
	assert.Contains(t, frame, "Adds a rate limiter that matches the design.")
	assert.Contains(t, frame, "- Keeps the seam.")
	assert.Contains(t, frame, "- Names the errors.")
	assert.Contains(t, frame, "2 issue(s)")
	assert.Contains(t, frame, "log  worker-p1-t1-r2.log")
	assert.Contains(t, frame, "  working on it")
	assert.NotContains(t, frame, "\x1b[")
}

func TestRenderConflictForecast(t *testing.T) {
	t.Parallel()
	view := testView()
	view.Forecast = &runview.Forecast{
		BaseBranch: "main",
		BaseTip:    "dddd4444",
		Conflicts:  []string{"store.go", "store_test.go"},
	}

	frame := Render(view, testTail(), 100, false, "")
	assert.Contains(t, frame,
		"forecast  ⚠ conflicts with main in 2 files: store.go, store_test.go")

	view.Forecast = nil
	frame = Render(view, testTail(), 100, false, "")
	assert.NotContains(t, frame, "forecast", "a clean forecast draws nothing")
}

func TestRenderVerifyFailures(t *testing.T) {
	t.Parallel()
	view := testView()
	view.Run.VerifyFails = 2

	frame := Render(view, testTail(), 100, false, "")
	assert.Contains(t, frame, "round     2/3  verify 2/5")
}

func TestRenderHidesZeroVerifyFailures(t *testing.T) {
	t.Parallel()
	frame := Render(testView(), testTail(), 100, false, "")
	assert.NotContains(t, frame, "verify  /", "a zero count shows no budget")
}

func TestRenderLaneVerifyFailures(t *testing.T) {
	t.Parallel()
	view := testView()
	view.Lanes = []runview.Lane{{
		Number: 1, Phase: 1, PhaseName: "Phase 1: Storage", Task: 2, TasksTotal: 2,
		Round: 1, MaxRounds: 3, VerifyFails: 2, MaxVerifyFails: 5,
		Status: orchestrate.LaneRunning,
	}}

	frame := Render(view, testTail(), 100, false, "")
	assert.Contains(t, frame, "round 1/3  verify 2/5")
}

func TestRenderStoppedAndPending(t *testing.T) {
	t.Parallel()
	view := testView()
	view.Run.Status = orchestrate.Stopped
	view.Run.StopReason = "max rounds (3) reached"
	view.Pending = "worker"
	view.Review = nil

	frame := Render(view, testTail(), 100, true, "")
	assert.Contains(t, frame, "stopped")
	assert.Contains(t, frame, "max rounds (3) reached")
	assert.Contains(t, frame, "blocked")
	assert.Contains(t, frame, "worker needs you; answer it, then resume")
	assert.Contains(t, frame, "\x1b[31m", "a stop is red")
}

func TestRenderBlocker(t *testing.T) {
	t.Parallel()
	view := testView()
	view.Run.Status = orchestrate.Stopped
	view.Run.StopReason = "reviewer-2 needs you: Should the check include generated files?"
	view.Pending = "reviewer-2"
	view.Blocker = &runview.Blocker{
		Role:     "reviewer-2",
		Agent:    "deep-lens-reviewer-2-phase1",
		Question: "Should the check include generated files?",
		Remedy:   "Say yes to include them.",
		Lane:     1,
		Phase:    1,
		Task:     2,
		Step:     orchestrate.StepTaskReview,
	}

	frame := Render(view, testTail(), 100, false, "herdr agent focus deep-lens-reviewer-2-phase1")
	assert.Contains(t, frame, "blocked   reviewer-2 in Herdr agent deep-lens-reviewer-2-phase1 needs you")
	assert.Contains(t, frame, "question  Should the check include generated files?")
	assert.Contains(t, frame, "remedy    Say yes to include them.")
	assert.Contains(t, frame, "next      Answer the reviewer, then resume.")
	assert.Contains(t, frame, "open      herdr agent focus deep-lens-reviewer-2-phase1")
	assert.Contains(t, frame, "resume    good-vibes implement rate-limit-api --run 20261028-120000-rate-limit-api")
	assert.NotContains(t, frame, "needs you; answer it, then resume", "the blocker replaces the old fallback")
}

func TestRenderBlockerOmitsUnsupportedOpen(t *testing.T) {
	t.Parallel()
	view := testView()
	view.Run.Status = orchestrate.Stopped
	view.Blocker = &runview.Blocker{Role: "worker", Question: "Which target?"}

	frame := Render(view, testTail(), 100, false, "")
	assert.Contains(t, frame, "blocked   worker needs you")
	assert.NotContains(t, frame, "open      ")
}

func TestRenderHoldWaitsWithoutResume(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 10, 28, 12, 0, 0, 0, time.UTC)
	view := testView()
	view.Now = now
	view.Blocker = &runview.Blocker{
		Role:     "worker",
		Agent:    "worker-p1",
		Question: "Should this deploy to staging?",
		Remedy:   "Answer in the pane.",
	}
	view.Hold = &runview.Hold{
		Kind:  orchestrate.HoldBlocked,
		Since: now.Add(-2 * time.Minute),
		Until: now.Add(30 * time.Minute),
	}

	frame := Render(view, testTail(), 120, false, "herdr agent focus worker-p1")
	assert.Contains(t, frame, "blocked   worker in Herdr agent worker-p1 needs you · waiting 2m, gives up at 12:30")
	assert.Contains(t, frame, "next      Open the agent; the run continues by itself.")
	assert.Contains(t, frame, "open      herdr agent focus worker-p1")
	assert.NotContains(t, frame, "resume", "a live hold continues by itself")
}

func TestRenderRetryHoldHasNoRecovery(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 10, 28, 12, 0, 0, 0, time.UTC)
	view := testView()
	view.Now = now
	view.Blocker = nil
	view.Hold = &runview.Hold{
		Kind:  orchestrate.HoldRetry,
		Since: now.Add(-time.Minute),
		Until: now.Add(20 * time.Minute),
		Try:   2,
		Of:    3,
	}

	frame := Render(view, testTail(), 120, false, "")
	assert.Contains(t, frame, "blocked   transient failure · retry 2/3 at 12:20")
	assert.NotContains(t, frame, "next")
	assert.NotContains(t, frame, "resume")
}

func TestRenderExpiredHoldOffersResume(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 10, 28, 12, 0, 0, 0, time.UTC)
	view := testView()
	view.Now = now
	view.Blocker = &runview.Blocker{Role: "worker", Question: "Still waiting?"}
	view.Hold = &runview.Hold{
		Kind:  orchestrate.HoldBlocked,
		Since: now.Add(-40 * time.Minute),
		Until: now.Add(-10 * time.Minute),
	}

	frame := Render(view, testTail(), 120, false, "")
	assert.Contains(t, frame, "blocked   worker needs you")
	assert.Contains(t, frame, "resume    good-vibes implement rate-limit-api --run 20261028-120000-rate-limit-api")
}

func TestRenderDone(t *testing.T) {
	t.Parallel()
	view := testView()
	view.Run.Status = orchestrate.Done
	view.Run.StopReason = ""
	view.Pending = ""
	view.Review = nil

	frame := Render(view, testTail(), 100, true, "")
	assert.Contains(t, frame, "done")
	assert.Contains(t, frame, "\x1b[32m", "done is green")
	assert.NotContains(t, frame, "stopped")
	assert.NotContains(t, frame, "blocked")
}

func TestRenderChangeCadenceAndFinalGate(t *testing.T) {
	t.Parallel()
	view := testView()
	view.Phases[0].Cadence = "change"
	view.Final = &runview.FinalGate{
		Stage:         "review",
		Reviewers:     []orchestrate.Role{{Harness: "opencode", Tier: "top"}},
		ReviewersFrom: "run",
		Review: &runview.Review{
			File:     "final-review-1.md",
			Reviewer: "opencode:top",
			Approved: true,
		},
	}

	frame := Render(view, testTail(), 100, false, "")
	assert.Contains(t, frame, "cadence   final review")
	assert.Contains(t, frame, "final gate")
	assert.Contains(t, frame, "stage     review")
	assert.Contains(t, frame, "reviewers opencode:top (from run)")
	assert.Contains(t, frame, "final verdict final-review-1.md")
	assert.Contains(t, frame, "approved  by opencode:top")
}

func TestRenderRatingBadges(t *testing.T) {
	t.Parallel()
	view := testView()
	view.Ratings = change.Ratings{
		Complexity: change.LevelMedium,
		Risk:       change.LevelHigh,
	}
	view.Phases[0].Complexity = change.LevelHigh
	view.Phases[0].Risk = change.LevelLow
	view.Phases[1].Complexity = change.LevelMedium
	view.Lanes = []runview.Lane{{
		Number: 1, Phase: 1, PhaseName: "Phase 1: Storage", Task: 1,
		Status: orchestrate.LaneRunning,
	}, {
		Number: 2, Phase: 2, PhaseName: "Phase 2: API", Task: 1,
		Status: orchestrate.LaneRunning,
	}}

	frame := Render(view, testTail(), 100, false, "")
	assert.Contains(t, frame, "good-vibes watch  rate-limit-api  c:med r:high")
	assert.Contains(t, frame, "phase     1/2  Phase 1: Storage  c:high r:low")
	assert.Contains(t, frame, "Phase 1: Storage  c:high r:low")
	assert.Contains(t, frame, "Phase 2: API  c:med")
}

func TestRenderBrokenReview(t *testing.T) {
	t.Parallel()
	view := testView()
	view.Review = &runview.Review{File: "review-bad.md", Broken: true}

	frame := Render(view, testTail(), 100, false, "")
	assert.Contains(t, frame, "review-bad.md")
	assert.Contains(t, frame, "verdict   unreadable")
}

func TestRenderEmptyParts(t *testing.T) {
	t.Parallel()
	view := testView()
	view.TasksTotal = 0
	view.Phases = nil
	view.Review = nil
	view.Run.Verify = ""

	frame := Render(view, Tail{}, 100, false, "")
	assert.Contains(t, frame, "(no output yet)")
	assert.Contains(t, frame, "task      0")
	assert.Contains(t, frame, "phase     1  Phase 1: Storage")
	assert.NotContains(t, frame, "verify")
	assert.NotContains(t, frame, "review")
	assert.NotContains(t, frame, "issues")
}

func TestRenderTruncatesToWidth(t *testing.T) {
	t.Parallel()
	view := testView()
	view.Position.TaskText = strings.Repeat("long task ", 30)

	frame := Render(view, testTail(), 40, false, "")
	assert.Contains(t, frame, "…")
	for line := range strings.SplitSeq(strings.TrimSuffix(frame, "\n"), "\n") {
		assert.LessOrEqual(t, len([]rune(line)), 40, "line %q", line)
	}
}

func TestRenderNil(t *testing.T) {
	t.Parallel()
	assert.Empty(t, Render(nil, Tail{}, 80, false, ""))
	assert.Empty(t, Render(&runview.View{}, Tail{}, 80, false, ""))
}

func TestRenderErrorFitsOneLine(t *testing.T) {
	t.Parallel()
	line := RenderError(errors.New("state.json: unexpected end of JSON input"), 40)

	assert.Contains(t, line, "good-vibes watch  error:")
	assert.Contains(t, line, "state.json")
	assert.NotContains(t, line, "\n")
	assert.LessOrEqual(t, len([]rune(line)), 40)
}

func TestRenderChecksGolden(t *testing.T) {
	t.Parallel()
	view := testView()
	view.Now = time.Date(2026, 10, 28, 12, 0, 12, 0, time.UTC)
	view.Checks = []orchestrate.CheckState{
		{Name: "lint", State: orchestrate.CheckPassed, DurationMS: 2000},
		{Name: "test", State: orchestrate.CheckRunning, StartedAt: "2026-10-28T12:00:00Z"},
		{Name: "build", State: orchestrate.CheckQueued},
	}
	view.Lanes = []runview.Lane{{
		Number: 1, Phase: 1, PhaseName: "Phase 1: Storage", Task: 2, TasksTotal: 2,
		Round: 1, MaxRounds: 3, VerifyFails: 1, MaxVerifyFails: 5,
		Status: orchestrate.LaneRunning,
		Checks: []orchestrate.CheckState{
			{Name: "lint", State: orchestrate.CheckPassed, DurationMS: 2000, Reused: true, ReusedFrom: "gate"},
			{
				Name:       "test",
				State:      orchestrate.CheckFailed,
				DurationMS: 12000,
				Log:        "/runs/one/verify-lane.log",
				Tail:       "--- FAIL: TestStore\n    store_test.go:42: want 3 rows, got 2\nexit status 1",
			},
		},
	}}
	view.Final = &runview.FinalGate{
		Stage:     "verify",
		Reviewers: []orchestrate.Role{{Harness: "opencode", Tier: "top"}},
		Checks: []orchestrate.CheckState{{
			Name:       "build",
			State:      orchestrate.CheckFailed,
			DurationMS: 5000,
			Log:        "/runs/one/verify-final.log",
			Tail:       "make: *** [build] Error 1",
		}},
	}

	got := Render(view, testTail(), 100, false, "")
	path := filepath.Join("testdata", "frame.golden.txt")
	if *update {
		require.NoError(t, fsx.WriteFile(path, []byte(got)))
		return
	}
	want, err := os.ReadFile(path) //nolint:gosec // fixed golden path
	require.NoError(t, err)
	assert.Equal(t, string(want), got)
}
