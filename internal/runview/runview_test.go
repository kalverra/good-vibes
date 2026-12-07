package runview

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/orchestrate"
)

const fixtureSlug = "parallel-change"

// fixture copies the fixture project into a temp dir and resolves its project
// placeholder, so absolute paths stay inside the temp dir.
func fixture(t *testing.T) (string, config.Config) {
	t.Helper()
	root := t.TempDir()
	require.NoError(t, os.CopyFS(root, os.DirFS(filepath.Join("testdata", "project"))))

	runs := filepath.Join(root, ".good-vibes", "runs")
	require.NoError(t, filepath.WalkDir(runs, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		content, err := os.ReadFile(path) //nolint:gosec // path is inside the temp fixture
		if err != nil {
			return err
		}
		content = []byte(strings.ReplaceAll(string(content), "{{project}}", filepath.ToSlash(root)))
		return fsx.WriteFile(path, content)
	}))

	fixed := time.Date(2026, 11, 4, 12, 0, 0, 0, time.UTC)
	require.NoError(t, filepath.WalkDir(runs, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		name := entry.Name()
		at := fixed
		if strings.HasPrefix(name, "handoff-") {
			at = fixed.Add(time.Minute)
		}
		return os.Chtimes(path, at, at) //nolint:gosec // test temp fixture
	}))

	loaded, err := config.Load(config.Options{
		Dir:            root,
		UserConfigPath: filepath.Join(root, "absent.toml"),
		Environ:        []string{},
	})
	require.NoError(t, err)
	return root, loaded.Config
}

func TestLoadParallelFixture(t *testing.T) {
	t.Parallel()
	root, cfg := fixture(t)

	view, err := Load(cfg, root, fixtureSlug, "")
	require.NoError(t, err)
	require.NotNil(t, view.Run)
	require.NotNil(t, view.Change)
	assert.True(t, view.InRun, "a running run reads the worktree copy")
	assert.Equal(t, orchestrate.Running, view.Run.Status)
	require.NotNil(t, view.Forecast)
	assert.Equal(t,
		"⚠ conflicts with main in 2 files: store.go, store_test.go",
		view.Forecast.Summary(),
	)

	// Two ticks in the worktree plus the unlanded lane's approved task.
	assert.Equal(t, 3, view.TasksDone)
	assert.Equal(t, 6, view.TasksTotal)

	require.Len(t, view.Phases, 4)
	assert.Equal(t, PhaseDone, view.Phases[0].State)
	assert.Equal(t, PhaseActive, view.Phases[1].State)
	assert.Equal(t, PhaseQueued, view.Phases[2].State)
	assert.Equal(t, PhaseQueued, view.Phases[3].State)

	segments := view.Segments()
	require.Len(t, segments, 3)

	assert.Equal(t, change.Ratings{
		Complexity: change.LevelHigh,
		Risk:       change.LevelMedium,
	}, view.Ratings, "effective ratings take the per-axis max across phases")
	assert.Equal(t, change.LevelLow, view.Phases[0].Complexity)
	assert.Equal(t, "(one branch and one tool)", view.Phases[0].ComplexityReason)
	assert.Equal(t, change.LevelLow, view.Phases[0].Risk)
	assert.Equal(t, "(local setup only)", view.Phases[0].RiskReason)
	assert.Equal(t, change.LevelHigh, view.Phases[1].Complexity)
	assert.Equal(t, "(the store rewrite touches every query)", view.Phases[1].ComplexityReason)
	assert.Equal(t, change.LevelMedium, view.Phases[1].Risk)
	assert.Equal(t, "(migration is reversible)", view.Phases[1].RiskReason)
	assert.Empty(t, view.Phases[2].Complexity, "unrated phases do not inherit")
	assert.Empty(t, view.Phases[2].ComplexityReason)
	assert.Empty(t, view.Phases[2].Risk)
	assert.Empty(t, view.Phases[2].RiskReason)
	assert.Empty(t, view.Phases[3].Complexity)
	assert.Empty(t, view.Phases[3].Risk)

	assert.Equal(t, change.LevelLow, segments[0].Complexity)
	assert.Equal(t, "(one branch and one tool)", segments[0].ComplexityReason)
	assert.Equal(t, change.LevelLow, segments[0].Risk)
	assert.Equal(t, "(local setup only)", segments[0].RiskReason)
	assert.Equal(t, change.LevelHigh, segments[1].Complexity)
	assert.Equal(t, change.LevelMedium, segments[1].Risk)
	assert.Empty(t, segments[2].Complexity)
	assert.Empty(t, segments[2].Risk)

	require.Len(t, view.Phases[1].Tasks, 2)
	assert.True(t, view.Phases[1].Tasks[0].Done, "the unlanded lane approved this task")
	assert.False(t, view.Phases[1].Tasks[1].Done)
	assert.Equal(t, "Docs: none (fixture)", view.Phases[1].Tasks[1].Text)

	require.Len(t, view.Lanes, 2)
	assert.Equal(t, 1, view.Lanes[0].Number)
	assert.Equal(t, 2, view.Lanes[0].Phase)
	assert.Equal(t, "Phase 2: Store", view.Lanes[0].PhaseName)
	assert.Equal(t, "Add the store", view.Lanes[0].TaskText)
	assert.Equal(t, orchestrate.LaneRunning, view.Lanes[0].Status)
	assert.Equal(t, 2, view.Lanes[0].MaxRounds)
	assert.Equal(t, 5, view.Lanes[0].MaxVerifyFails)
	assert.False(t, view.Lanes[0].Landed)
	assert.Equal(t,
		filepath.Join(root, ".good-vibes", "worktrees", "parallel-change-p2"),
		view.Lanes[0].Worktree,
	)
	require.NotNil(t, view.Lanes[0].Review)
	assert.Equal(t, "review-p2-t3-r1.md", view.Lanes[0].Review.File)
	assert.Equal(t, "The store is ready.", view.Lanes[0].Review.Intent)
	assert.Equal(t, []string{"Names the store after its table."}, view.Lanes[0].Review.Good)
	assert.Zero(t, view.Lanes[0].Review.Issues)
	require.NotNil(t, view.Phases[1].Review, "a phase carries its newest verdict")
	assert.Equal(t, "review-p2-t3-r1.md", view.Phases[1].Review.File)

	second := view.Lanes[1]
	assert.Equal(t, 2, second.Number)
	assert.Equal(t, 3, second.Phase)
	assert.Equal(t, orchestrate.LanePending, second.Status)
	assert.Empty(t, second.TasksDone)
	assert.Equal(t, 1, second.TasksTotal)
	require.NotNil(t, second.Review)
	assert.Equal(t, "handoff-p3-r1-1.md", second.Review.File)
	assert.Equal(t, "The API needs a test before the handoff.", second.Review.Intent)
	assert.Equal(t, []string{"Keeps the handler small."}, second.Review.Good)
	assert.Equal(t, []string{
		"[Tests] internal/api/route.go:42 — The route has no test. Fix: add a table test.",
	}, second.Review.Findings)
	assert.Equal(t, 1, second.Review.Issues)

	assert.Equal(t, 2, view.Position.Phase)
	assert.Equal(t, "Phase 2: Store", view.Position.PhaseName)
	assert.Equal(t, 1, view.Position.Task)
	assert.Equal(t, "Add the store", view.Position.TaskText)
	assert.Equal(t, 2, view.Position.Round)
	assert.Equal(t, 2, view.Position.MaxRounds)
	assert.Equal(t, "reviewer-1-p3", view.Pending)

	// The run total is the lane checkpoint plus its open window.
	assert.Equal(t, int64(420000), view.Usage.DurationMS)
	assert.InDelta(t, 0.35, view.Usage.CostUSD, 1e-9)
	assert.True(t, view.Usage.HasCost)
	assert.Equal(t, 1500, view.Usage.InputTokens)
	assert.Equal(t, 280, view.Usage.OutputTokens)
	assert.Equal(t, 550, view.Usage.CacheReadTokens)
	assert.True(t, view.InFlight.Empty(), "the run cursor has no open window in a group")
	assert.Equal(t, int64(120000), view.Lanes[0].InFlight.DurationMS)
	assert.Equal(t, view.Usage, view.Phases[1].Usage)
	assert.True(t, view.Phases[2].Usage.Empty())

	// The run-wide review picks the newest file overall.
	require.NotNil(t, view.Review)
	assert.Equal(t, "handoff-p3-r1-1.md", view.Review.File)

	require.Len(t, view.Phases[1].Tasks, 2)
	assert.Equal(t, "Add the store", view.Phases[1].Tasks[0].Text)

	// The saved roster has no cadence, so the run uses the config default.
	for _, phase := range view.Phases {
		assert.Equal(t, config.CadenceChange, phase.Cadence)
	}
	assert.Nil(t, view.Final, "the fixture saved no final lineup")
}

func TestLoadFinalGateAndPerPhaseCadence(t *testing.T) {
	t.Parallel()
	root, cfg := fixture(t)
	store := orchestrate.NewStore(root)
	run, err := store.Load("20261104-120000-parallel-change")
	require.NoError(t, err)
	run.Roster[0].Cadence = config.CadencePhase
	run.Final = &orchestrate.FinalLineup{
		Worker:        orchestrate.Role{Harness: "claude"},
		Reviewers:     []orchestrate.Role{{Harness: "opencode", Tier: "top"}},
		MaxRounds:     2,
		ReviewersFrom: "run",
	}
	run.Gate = &orchestrate.GateState{Stage: orchestrate.GateStageReview}
	require.NoError(t, store.Save(run))
	require.NoError(t, fsx.WriteFile(
		filepath.Join(store.Dir(run.ID), "final-review-1.md"),
		[]byte("---\nverdict: approve\nreviewer: opencode\n---\n\n# Final review\n"),
	))

	view, err := Load(cfg, root, fixtureSlug, run.ID)
	require.NoError(t, err)
	assert.Equal(t, config.CadencePhase, view.Phases[1].Cadence,
		"the roster entry overrides the run default")
	assert.Equal(t, config.CadenceChange, view.Phases[2].Cadence,
		"a phase with no roster cadence uses the run setting")

	require.NotNil(t, view.Final)
	assert.Equal(t, orchestrate.GateStageReview, view.Final.Stage)
	assert.Equal(t, "run", view.Final.ReviewersFrom)
	assert.Equal(t, []orchestrate.Role{{Harness: "opencode", Tier: "top"}}, view.Final.Reviewers)
	require.NotNil(t, view.Final.Review)
	assert.Equal(t, "final-review-1.md", view.Final.Review.File)
	assert.True(t, view.Final.Review.Approved)

	// The doc re-ask writes its own file. It is not a verdict, even when it is
	// newer and sorts after the reviewer's file.
	require.NoError(t, fsx.WriteFile(
		filepath.Join(store.Dir(run.ID), "final-review-1-docs.md"),
		[]byte("## Docs checked\n\n- docs/concepts/x.md — still true: the rule holds.\n"),
	))
	view, err = Load(cfg, root, fixtureSlug, run.ID)
	require.NoError(t, err)
	require.NotNil(t, view.Final.Review)
	assert.Equal(t, "final-review-1.md", view.Final.Review.File,
		"a doc re-ask file is not the final verdict")
	assert.True(t, view.Final.Review.Approved)
}

func TestFinalReviewBreaksTieByRound(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	at := time.Date(2026, 11, 4, 12, 0, 0, 0, time.UTC)
	for _, name := range []string{"final-review-r9-1.md", "final-review-r10-1.md"} {
		path := filepath.Join(dir, name)
		require.NoError(t, fsx.WriteFile(path, []byte(
			"---\nverdict: approve\nreviewer: opencode\n---\n\n# Final review\n",
		)))
		require.NoError(t, os.Chtimes(path, at, at))
	}

	review := newReviewIndex(dir).finalReview()
	require.NotNil(t, review)
	assert.Equal(t, "final-review-r10-1.md", review.File,
		"the parsed round, not the name's string order, breaks the tie")
}

// writeVerdict writes a reviewer verdict with a fixed modification time, so a
// test controls which file the run folder calls newest.
func writeVerdict(t *testing.T, dir, name, verdict, reviewer string, at time.Time, issues ...string) {
	t.Helper()
	var body strings.Builder
	fmt.Fprintf(&body,
		"---\nverdict: %s\nreviewer: %s\n---\n\n# Review\n\n## Intent\n\nA verdict for the test.\n",
		verdict, reviewer)
	if len(issues) > 0 {
		body.WriteString("\n## Bad\n\n")
		for _, issue := range issues {
			fmt.Fprintf(&body, "- %s\n", issue)
		}
	}
	path := filepath.Join(dir, name)
	require.NoError(t, fsx.WriteFile(path, []byte(body.String())))
	require.NoError(t, os.Chtimes(path, at, at))
}

func TestOpenFindingsSingleReviewer(t *testing.T) {
	t.Parallel()
	root, cfg := fixture(t)
	dir := filepath.Join(root, ".good-vibes", "runs", fixtureRunID)
	at := time.Date(2026, 11, 4, 13, 0, 0, 0, time.UTC)

	writeVerdict(t, dir, "review-t3-a2-1.md", "changes", "claude:top", at,
		"[Correctness] internal/store/store.go:41 — The read path skips the index.")

	view, err := Load(cfg, root, fixtureSlug, fixtureRunID)
	require.NoError(t, err)
	assert.Equal(t, []ReviewFinding{{
		Reviewer: "claude:top",
		Text:     "[Correctness] internal/store/store.go:41 — The read path skips the index.",
	}}, view.OpenFindings)

	writeVerdict(t, dir, "review-t3-a3-1.md", "approve", "claude:top", at.Add(time.Minute))
	view, err = Load(cfg, root, fixtureSlug, fixtureRunID)
	require.NoError(t, err)
	assert.Empty(t, view.OpenFindings, "an approving round clears the findings")
}

func TestOpenFindingsKeepsEveryReviewer(t *testing.T) {
	t.Parallel()
	root, cfg := fixture(t)
	dir := filepath.Join(root, ".good-vibes", "runs", fixtureRunID)
	at := time.Date(2026, 11, 4, 13, 0, 0, 0, time.UTC)

	// Reviewer 1 rejects and reviewer 2 approves later in the same round. The
	// approval must not hide reviewer 1's findings.
	writeVerdict(t, dir, "review-t3-a2-1.md", "changes", "claude:top", at,
		"[Correctness] internal/store/store.go:41 — The read path skips the index.",
		"[Tests] internal/store/store_test.go:12 — The new path has no test.")
	writeVerdict(t, dir, "review-t3-a2-2.md", "approve", "opencode", at.Add(time.Second))

	view, err := Load(cfg, root, fixtureSlug, fixtureRunID)
	require.NoError(t, err)
	require.Len(t, view.OpenFindings, 2)
	assert.Equal(t, "claude:top", view.OpenFindings[0].Reviewer)
	assert.Equal(t, "claude:top", view.OpenFindings[1].Reviewer)
	assert.Equal(t,
		"[Tests] internal/store/store_test.go:12 — The new path has no test.",
		view.OpenFindings[1].Text)

	// A fresh round where every reviewer approves clears them.
	writeVerdict(t, dir, "review-t3-a3-1.md", "approve", "claude:top", at.Add(2*time.Second))
	writeVerdict(t, dir, "review-t3-a3-2.md", "approve", "opencode", at.Add(3*time.Second))
	view, err = Load(cfg, root, fixtureSlug, fixtureRunID)
	require.NoError(t, err)
	assert.Empty(t, view.OpenFindings)
}

func TestOpenFindingsFinalGate(t *testing.T) {
	t.Parallel()
	root, cfg := fixtureWithRun(t, func(run *orchestrate.Run) {
		run.Final = &orchestrate.FinalLineup{
			Worker:    orchestrate.Role{Harness: "claude"},
			Reviewers: []orchestrate.Role{{Harness: "opencode", Tier: "top"}},
		}
		run.Gate = &orchestrate.GateState{Stage: orchestrate.GateStageReview}
	})
	dir := filepath.Join(root, ".good-vibes", "runs", fixtureRunID)
	at := time.Date(2026, 11, 4, 13, 0, 0, 0, time.UTC)

	writeVerdict(t, dir, "final-review-r1-1.md", "changes", "opencode", at,
		"[Docs] docs/guides/store.md — The guide no longer matches the store.")
	writeVerdict(t, dir, "final-review-r1-2.md", "approve", "claude", at.Add(time.Second))

	view, err := Load(cfg, root, fixtureSlug, fixtureRunID)
	require.NoError(t, err)
	assert.Equal(t, []ReviewFinding{{
		Reviewer: "opencode",
		Text:     "[Docs] docs/guides/store.md — The guide no longer matches the store.",
	}}, view.OpenFindings)

	writeVerdict(t, dir, "final-review-r2-1.md", "approve", "opencode", at.Add(2*time.Second))
	writeVerdict(t, dir, "final-review-r2-2.md", "approve", "claude", at.Add(3*time.Second))
	view, err = Load(cfg, root, fixtureSlug, fixtureRunID)
	require.NoError(t, err)
	assert.Empty(t, view.OpenFindings, "the approving final round clears the findings")
}

func TestLaneApprovedTaskCountsOnce(t *testing.T) {
	t.Parallel()
	root, cfg := fixture(t)

	// Tick the task the lane already approved in the worktree copy.
	worktreeDesign := filepath.Join(
		root, ".good-vibes", "worktrees", fixtureSlug, "changes", fixtureSlug, "design.md",
	)
	content, err := os.ReadFile(worktreeDesign) //nolint:gosec // path is inside the temp fixture
	require.NoError(t, err)
	body, ok, err := changeSetDone(string(content), 2, "Add the store")
	require.NoError(t, err)
	require.True(t, ok)
	require.NoError(t, os.WriteFile(worktreeDesign, []byte(body), 0o600)) //nolint:gosec // test temp fixture

	view, err := Load(cfg, root, fixtureSlug, "")
	require.NoError(t, err)
	assert.Equal(t, 3, view.TasksDone, "the ticked task and the lane approval count once")
}

func TestLoadNeverRan(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	slug := "new-change"
	require.NoError(t, fsx.WriteFile(
		filepath.Join(root, "changes", slug, "design.md"),
		[]byte("## TODO\n\n### Phase 1: One\n\n- [ ] A task\n"),
	))
	loaded, err := config.Load(config.Options{
		Dir:            root,
		UserConfigPath: filepath.Join(root, "absent.toml"),
		Environ:        []string{},
	})
	require.NoError(t, err)

	view, err := Load(loaded.Config, root, slug, "")
	require.NoError(t, err)
	assert.Nil(t, view.Run)
	require.NotNil(t, view.Change)
	assert.False(t, view.InRun)
	assert.Equal(t, 0, view.TasksDone)
	assert.Equal(t, 1, view.TasksTotal)
	require.Len(t, view.Phases, 1)
	assert.Equal(t, PhaseQueued, view.Phases[0].State)
	require.Len(t, view.Phases[0].Tasks, 1)
	assert.Equal(t, TaskQueued, view.Phases[0].Tasks[0].State)
	assert.Empty(t, view.Lanes)
	assert.True(t, view.Usage.Empty())
}

func TestLoadWrongSlugAndMissingChange(t *testing.T) {
	t.Parallel()
	root, cfg := fixture(t)
	_, err := Load(cfg, root, "other-change", "20261104-120000-parallel-change")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "belongs to")

	_, err = Load(cfg, root, "missing-change", "")
	require.Error(t, err)
}

func TestChangeCopy(t *testing.T) {
	t.Parallel()
	root, cfg := fixture(t)
	main, err := newMainChange(cfg, root)
	require.NoError(t, err)
	run, err := orchestrate.NewStore(root).Load("20261104-120000-parallel-change")
	require.NoError(t, err)

	running := *run
	assert.NotEqual(t, main.Dir, ChangeCopy(cfg, main, &running).Dir, "a running run reads the worktree")

	stopped := *run
	stopped.Status = orchestrate.Stopped
	assert.NotEqual(t, main.Dir, ChangeCopy(cfg, main, &stopped).Dir, "a stopped run reads the worktree")

	// A done run reads the worktree only when it has more ticks.
	worktree, err := changeCopyStore(cfg, *run)
	require.NoError(t, err)
	mainDesign, err := os.ReadFile(main.DesignPath())
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(worktree.DesignPath(), mainDesign, 0o600)) //nolint:gosec // test temp fixture
	done := *run
	done.Status = orchestrate.Done
	assert.Equal(t, main.Dir, ChangeCopy(cfg, main, &done).Dir,
		"a done run with no extra ticks reads main")

	require.NoError(t, tickDesign(worktree.DesignPath()))
	assert.Equal(t, worktree.Dir, ChangeCopy(cfg, main, &done).Dir,
		"a done run with more ticks reads the worktree")

	// A missing worktree reads main.
	missing := *run
	missing.Worktree = filepath.Join(root, "absent-worktree")
	assert.Equal(t, main.Dir, ChangeCopy(cfg, main, &missing).Dir)

	// A run with no worktree reads main.
	nowhere := *run
	nowhere.Worktree = ""
	assert.Equal(t, main.Dir, ChangeCopy(cfg, main, &nowhere).Dir)
}

func TestPhaseStateRules(t *testing.T) {
	t.Parallel()
	lane := func(status string) *Lane { return &Lane{Status: status} }
	running := &orchestrate.Run{Status: orchestrate.Running, Phase: 2}
	stopped := &orchestrate.Run{Status: orchestrate.Stopped, Phase: 2}
	done := &orchestrate.Run{Status: orchestrate.Done, Phase: 2}

	tests := []struct {
		name  string
		run   *orchestrate.Run
		phase Phase
		want  PhaseState
	}{
		{
			name:  "done lane with unticked tasks",
			run:   running,
			phase: Phase{Number: 3, TasksDone: 0, TasksTotal: 2, Lane: lane(orchestrate.LaneDone)},
			want:  PhaseDone,
		},
		{
			name:  "lane with every task done",
			run:   running,
			phase: Phase{Number: 3, TasksDone: 2, TasksTotal: 2, Lane: lane(orchestrate.LaneRunning)},
			want:  PhaseDone,
		},
		{
			name:  "pending lane with no ticks",
			run:   running,
			phase: Phase{Number: 3, TasksDone: 0, TasksTotal: 2, Lane: lane(orchestrate.LanePending)},
			want:  PhaseQueued,
		},
		{
			name:  "running lane with no ticks",
			run:   running,
			phase: Phase{Number: 3, TasksDone: 0, TasksTotal: 2, Lane: lane(orchestrate.LaneRunning)},
			want:  PhaseActive,
		},
		{
			name:  "stopped run on its cursor phase",
			run:   stopped,
			phase: Phase{Number: 2, TasksDone: 0, TasksTotal: 2},
			want:  PhaseActive,
		},
		{
			name:  "done run on its cursor phase falls through",
			run:   done,
			phase: Phase{Number: 2, TasksDone: 0, TasksTotal: 2},
			want:  PhaseQueued,
		},
		{
			name:  "all tasks done",
			run:   running,
			phase: Phase{Number: 4, TasksDone: 2, TasksTotal: 2},
			want:  PhaseDone,
		},
		{
			name:  "some tasks done",
			run:   running,
			phase: Phase{Number: 4, TasksDone: 1, TasksTotal: 2},
			want:  PhaseActive,
		},
		{
			name:  "no tasks done",
			run:   running,
			phase: Phase{Number: 4, TasksDone: 0, TasksTotal: 2},
			want:  PhaseQueued,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			view := &View{Run: test.run}
			assert.Equal(t, test.want, view.phaseState(test.phase))
		})
	}
}

func TestSegments(t *testing.T) {
	t.Parallel()
	view := &View{}
	for number := 1; number <= 35; number++ {
		phase := Phase{Number: number, TasksDone: 1, TasksTotal: 1}
		switch {
		case number <= 13:
			phase.State = PhaseDone
			if number >= 12 {
				phase.Lane = &Lane{Landed: false}
			}
		case number == 14, number == 16, number == 17:
			phase.State = PhaseActive
		case number == 15:
			phase.State = PhaseDone
		default:
			phase.State = PhaseQueued
			phase.TasksDone = 0
		}
		phase.Usage = orchestrate.Usage{DurationMS: int64(number) * 1000}
		view.Phases = append(view.Phases, phase)
	}

	segments := view.Segments()
	require.Len(t, segments, 6)
	assert.Equal(t, Segment{
		State: PhaseDone, First: 1, Last: 13, TasksDone: 13, TasksTotal: 13, Unlanded: 2,
		Usage: orchestrate.Usage{DurationMS: 91000},
	}, segments[0])
	assert.Equal(t, PhaseActive, segments[1].State)
	assert.Equal(t, 14, segments[1].First)
	assert.Equal(t, 14, segments[1].Last)
	assert.Equal(t, PhaseDone, segments[2].State)
	assert.Equal(t, 15, segments[2].First)
	assert.Equal(t, PhaseActive, segments[3].State)
	assert.Equal(t, 16, segments[3].First)
	assert.Equal(t, PhaseActive, segments[4].State)
	assert.Equal(t, 17, segments[4].First)
	assert.Equal(t, Segment{
		State: PhaseQueued, First: 18, Last: 35, TasksDone: 0, TasksTotal: 18,
		Usage: orchestrate.Usage{DurationMS: (18 + 35) * 18 / 2 * 1000},
	}, segments[5])
}

func TestSegmentRatingsIndependentSharing(t *testing.T) {
	t.Parallel()
	view := &View{Phases: []Phase{
		{
			Number:           1,
			State:            PhaseQueued,
			Complexity:       change.LevelLow,
			ComplexityReason: "(one file)",
			Risk:             change.LevelLow,
			RiskReason:       "(local only)",
		},
		{
			Number:           2,
			State:            PhaseQueued,
			Complexity:       change.LevelLow,
			ComplexityReason: "(one file)",
			Risk:             change.LevelHigh,
			RiskReason:       "(touches auth)",
		},
	}}

	segment := view.Segments()[0]
	assert.Equal(t, change.LevelLow, segment.Complexity)
	assert.Equal(t, "(one file)", segment.ComplexityReason)
	assert.Empty(t, segment.Risk, "differing risk clears only the risk axis")
	assert.Empty(t, segment.RiskReason)

	// Differing complexity reasons keep the shared level but clear the reason.
	view.Phases[1].ComplexityReason = "(two files)"
	view.Phases[1].Risk = change.LevelLow
	view.Phases[1].RiskReason = "(local only)"
	segment = view.Segments()[0]
	assert.Equal(t, change.LevelLow, segment.Complexity)
	assert.Empty(t, segment.ComplexityReason)
	assert.Equal(t, change.LevelLow, segment.Risk)
	assert.Equal(t, "(local only)", segment.RiskReason)

	// One unrated phase clears that axis on the segment without affecting the other.
	view.Phases[1].Complexity = ""
	view.Phases[1].ComplexityReason = ""
	segment = view.Segments()[0]
	assert.Empty(t, segment.Complexity)
	assert.Empty(t, segment.ComplexityReason)
	assert.Equal(t, change.LevelLow, segment.Risk)
	assert.Equal(t, "(local only)", segment.RiskReason)
}

func TestLoadRatingsProposalFallback(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	loaded, err := config.Load(config.Options{
		Dir:            root,
		UserConfigPath: filepath.Join(root, "absent.toml"),
		Environ:        []string{},
	})
	require.NoError(t, err)

	proposal := `---
slug: fallback-change
status: accepted
complexity: medium
risk: high
created: "2026-11-04"
---

# Fallback change
`
	design := `# Design: Fallback change

## TODO

### Phase 1: Work

Complexity: low (isolated helper)

- [ ] Do the work
`
	changeDir := filepath.Join(root, "changes", "fallback-change")
	require.NoError(t, fsx.WriteFile(filepath.Join(changeDir, "proposal.md"), []byte(proposal)))
	require.NoError(t, fsx.WriteFile(filepath.Join(changeDir, "design.md"), []byte(design)))

	view, err := Load(loaded.Config, root, "fallback-change", "")
	require.NoError(t, err)
	assert.Equal(t, change.Ratings{
		Complexity: change.LevelLow,
		Risk:       change.LevelHigh,
	}, view.Ratings, "unrated risk falls back to proposal while rated complexity comes from phases")
	require.Len(t, view.Phases, 1)
	assert.Equal(t, change.LevelLow, view.Phases[0].Complexity)
	assert.Equal(t, "(isolated helper)", view.Phases[0].ComplexityReason)
	assert.Empty(t, view.Phases[0].Risk, "phase does not inherit proposal risk")
	assert.Empty(t, view.Phases[0].RiskReason)
}

func TestNext(t *testing.T) {
	t.Parallel()
	view := &View{Phases: []Phase{
		{Number: 1, Tasks: []Task{{Number: 1, Done: true}}},
		{Number: 2, Tasks: []Task{{Number: 2, Text: "Next one"}}},
	}}
	phase, task, ok := view.Next()
	require.True(t, ok)
	assert.Equal(t, 2, phase.Number)
	assert.Equal(t, "Next one", task.Text)

	view.Phases[1].Tasks[0].Done = true
	_, _, ok = view.Next()
	assert.False(t, ok)
}

func TestLaneOnlyPhase(t *testing.T) {
	t.Parallel()
	root, cfg := fixture(t)
	store := orchestrate.NewStore(root)
	run, err := store.Load("20261104-120000-parallel-change")
	require.NoError(t, err)
	run.Group.Lanes[1].Phase = 9
	run.Group.Lanes[1].Task = 1
	run.Group.Lanes[1].TaskText = ""
	run.Roster[1].Phase = 9
	require.NoError(t, store.Save(run))

	view, err := Load(cfg, root, fixtureSlug, "")
	require.NoError(t, err)
	phase := findViewPhase(view.Phases, 9)
	require.NotNil(t, phase, "a lane-only phase is added")
	assert.Equal(t, "Phase 3: API", phase.Name, "the saved roster names it")
	assert.Empty(t, phase.Tasks)
	assert.Equal(t, PhaseQueued, phase.State)
	assert.Empty(t, phase.Complexity, "lane-only phase stays unrated")
	assert.Empty(t, phase.ComplexityReason)
	assert.Empty(t, phase.Risk)
	assert.Empty(t, phase.RiskReason)
	require.NotNil(t, phase.Lane)
}

func TestBrokenReview(t *testing.T) {
	t.Parallel()
	root, cfg := fixture(t)
	runDir := filepath.Join(root, ".good-vibes", "runs", "20261104-120000-parallel-change")
	require.NoError(t, fsx.WriteFile(filepath.Join(runDir, "review-p4-r1-1.md"), []byte("no front matter\n")))

	view, err := Load(cfg, root, fixtureSlug, "")
	require.NoError(t, err)
	assert.True(t, view.Review.Broken)
}

// newMainChange returns the main tree's copy of the fixture change.
func newMainChange(cfg config.Config, root string) (*change.Change, error) {
	return change.NewStore(cfg.ChangesDir(root)).Get(fixtureSlug)
}

// changeCopyStore returns the worktree copy of the fixture change.
func changeCopyStore(cfg config.Config, run orchestrate.Run) (*change.Change, error) {
	return change.NewStore(cfg.ChangesDir(run.Worktree)).Get(fixtureSlug)
}

// tickDesign ticks a design's first open task.
func tickDesign(path string) error {
	content, err := os.ReadFile(path) //nolint:gosec // path is a test fixture
	if err != nil {
		return err
	}
	body, ok, err := changeSetDone(string(content), 2, "Add the store")
	if err != nil {
		return err
	}
	if !ok {
		return os.ErrNotExist
	}
	return os.WriteFile(path, []byte(body), 0o600) //nolint:gosec // path is a test fixture
}

// changeSetDone is a small wrapper so the tests do not import change directly
// for one call.
func changeSetDone(body string, phase int, text string) (string, bool, error) {
	return change.SetTaskDone(body, phase, text, true)
}

// findViewPhase returns one phase by number.
func findViewPhase(phases []Phase, number int) *Phase {
	for i := range phases {
		if phases[i].Number == number {
			return &phases[i]
		}
	}
	return nil
}

const fixtureRunID = "20261104-120000-parallel-change"

// fixtureWithRun applies a change to the fixture run and saves it, so a test
// can cover a state the committed fixture does not hold.
func fixtureWithRun(t *testing.T, mutate func(*orchestrate.Run)) (string, config.Config) {
	t.Helper()
	root, cfg := fixture(t)
	store := orchestrate.NewStore(root)
	run, err := store.Load(fixtureRunID)
	require.NoError(t, err)
	mutate(run)
	require.NoError(t, store.Save(run))
	return root, cfg
}

// taskAt returns one task in a phase by its 1-based position in that phase.
func taskAt(t *testing.T, view *View, phase, position int) Task {
	t.Helper()
	entry := findViewPhase(view.Phases, phase)
	require.NotNil(t, entry)
	require.GreaterOrEqual(t, len(entry.Tasks), position)
	return entry.Tasks[position-1]
}

func TestSequentialTaskStates(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		step    string
		round   int
		pending string
		want    TaskState
	}{
		{name: "worker on a task", step: orchestrate.StepTask, round: 1, want: TaskWorking},
		{name: "no step yet maps to working", want: TaskWorking},
		{name: "task review", step: orchestrate.StepTaskReview, round: 2, want: TaskReview},
		{name: "verify", step: orchestrate.StepVerify, round: 2, want: TaskReview},
		{
			name: "blocked reviewer", step: orchestrate.StepTaskReview, round: 2,
			pending: "reviewer-1", want: TaskReview,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			root, cfg := fixtureWithRun(t, func(run *orchestrate.Run) {
				run.Group = nil
				run.Phase = 2
				run.Task = 2
				run.TaskText = "Docs: none (fixture)"
				run.Step = test.step
				run.Round = test.round
				run.Pending = test.pending
			})

			view, err := Load(cfg, root, fixtureSlug, "")
			require.NoError(t, err)
			task := taskAt(t, view, 2, 2)
			assert.Equal(t, 4, task.Number)
			assert.Equal(t, test.want, task.State)
			assert.Zero(t, task.Lane)
			assert.Equal(t, test.round, task.Round)
			assert.Equal(t, test.pending != "", task.Blocked)
			assert.Nil(t, findViewPhase(view.Phases, 2).Activity)
			assert.Equal(t, TaskQueued, taskAt(t, view, 2, 1).State,
				"no other task is marked")
		})
	}
}

func TestResolvesSequentialBlocker(t *testing.T) {
	t.Parallel()
	root, cfg := fixtureWithRun(t, func(run *orchestrate.Run) {
		run.Group = nil
		run.Phase = 2
		run.Task = 2
		run.Step = orchestrate.StepTaskReview
		run.Pending = "reviewer-1"
		run.Blocker = &orchestrate.Blocker{
			Role:     "reviewer-1",
			Agent:    "deep-lens-reviewer-1",
			Question: "Should the check include generated files?",
			Remedy:   "Reply with yes or no.",
		}
	})

	view, err := Load(cfg, root, fixtureSlug, "")
	require.NoError(t, err)
	require.NotNil(t, view.Blocker)
	assert.Equal(t, Blocker{
		Role:     "reviewer-1",
		Agent:    "deep-lens-reviewer-1",
		Question: "Should the check include generated files?",
		Remedy:   "Reply with yes or no.",
		Lane:     0,
		Phase:    2,
		Task:     2,
		Step:     orchestrate.StepTaskReview,
	}, *view.Blocker)
	assert.Equal(t, "reviewer-1", view.Pending)
}

func TestResolvesFirstLaneBlockerWithPhaseSuffix(t *testing.T) {
	t.Parallel()
	root, cfg := fixtureWithRun(t, func(run *orchestrate.Run) {
		require.NotNil(t, run.Group)
		run.Blocker = nil
		run.Group.Lanes[0].Blocker = &orchestrate.Blocker{
			Role:     "worker",
			Agent:    "worker-p2",
			Question: "Which migration order?",
		}
		run.Group.Lanes[1].Blocker = &orchestrate.Blocker{
			Role:     "reviewer-1",
			Question: "A later lane question.",
		}
	})

	view, err := Load(cfg, root, fixtureSlug, "")
	require.NoError(t, err)
	require.NotNil(t, view.Blocker)
	assert.Equal(t, "worker-p2", view.Blocker.Role, "the qualifier is added once")
	assert.Equal(t, "worker-p2", view.Lanes[0].Blocker.Role, "the lane keeps its own qualified role")
	assert.Equal(t, 1, view.Blocker.Lane)
	assert.Equal(t, 2, view.Blocker.Phase)
	assert.Equal(t, "Which migration order?", view.Blocker.Question)
	assert.Equal(t, "reviewer-1-p3", view.Lanes[1].Blocker.Role)
	assert.Equal(t, "reviewer-1-p3", view.Pending, "the existing pending fallback is unchanged")
}

func TestPendingOnlyKeepsNoBlocker(t *testing.T) {
	t.Parallel()
	root, cfg := fixtureWithRun(t, func(run *orchestrate.Run) {
		run.Group = nil
		run.Phase = 2
		run.Task = 2
		run.Step = orchestrate.StepTaskReview
		run.Pending = "reviewer-1"
		run.Blocker = nil
	})

	view, err := Load(cfg, root, fixtureSlug, "")
	require.NoError(t, err)
	assert.Nil(t, view.Blocker, "an older run shows the pending-role fallback")
	assert.Equal(t, "reviewer-1", view.Pending)
}

func TestCloseoutStepMarksNoTask(t *testing.T) {
	t.Parallel()
	root, cfg := fixtureWithRun(t, func(run *orchestrate.Run) {
		run.Group = nil
		run.Phase = 2
		run.Task = 2
		run.Step = orchestrate.StepCloseout
		run.Round = 1
	})

	view, err := Load(cfg, root, fixtureSlug, "")
	require.NoError(t, err)
	assert.Equal(t, TaskQueued, taskAt(t, view, 2, 2).State)
	assert.Nil(t, findViewPhase(view.Phases, 2).Activity)
}

func TestPhaseActivityStates(t *testing.T) {
	t.Parallel()
	tests := []struct {
		step string
		want TaskState
	}{
		{step: orchestrate.StepPhaseReview, want: TaskReview},
		{step: orchestrate.StepHandoffReview, want: TaskReview},
		{step: orchestrate.StepPhaseFix, want: TaskWorking},
		{step: orchestrate.StepHandoff, want: TaskWorking},
		{step: orchestrate.StepIntegrate, want: TaskWorking},
	}
	for _, test := range tests {
		t.Run(test.step, func(t *testing.T) {
			t.Parallel()
			root, cfg := fixtureWithRun(t, func(run *orchestrate.Run) {
				run.Group = nil
				run.Phase = 2
				run.Task = 2
				run.Step = test.step
				run.Round = 2
			})

			view, err := Load(cfg, root, fixtureSlug, "")
			require.NoError(t, err)
			phase := findViewPhase(view.Phases, 2)
			require.NotNil(t, phase.Activity, "phase-level work sets activity")
			assert.Equal(t, test.step, phase.Activity.Kind)
			assert.Equal(t, test.want, phase.Activity.State)
			assert.Equal(t, 2, phase.Activity.Round)
			assert.False(t, phase.Activity.Blocked)
			assert.Equal(t, TaskQueued, taskAt(t, view, 2, 2).State,
				"a phase-level step does not mark a task")
		})
	}
}

func TestParallelGroupTaskStates(t *testing.T) {
	t.Parallel()
	root, cfg := fixtureWithRun(t, func(run *orchestrate.Run) {
		run.Phase = 4
		run.Task = 1
		run.Step = orchestrate.StepTask
		run.Group.Lanes[0].Task = 2
		run.Group.Lanes[0].Step = orchestrate.StepTask
		run.Group.Lanes[0].Round = 2
		run.Group.Lanes[1].Status = orchestrate.LaneRunning
		run.Group.Lanes[1].Step = orchestrate.StepTaskReview
		run.Group.Lanes[1].Round = 1
	})

	view, err := Load(cfg, root, fixtureSlug, "")
	require.NoError(t, err)

	first := taskAt(t, view, 2, 2)
	assert.Equal(t, 4, first.Number)
	assert.Equal(t, TaskWorking, first.State)
	assert.Equal(t, 1, first.Lane, "lane one holds phase 2's second task")
	assert.Equal(t, 2, first.Round)

	second := taskAt(t, view, 3, 1)
	assert.Equal(t, 5, second.Number)
	assert.Equal(t, TaskReview, second.State)
	assert.Equal(t, 2, second.Lane, "lane two holds phase 3's first task")
	assert.Equal(t, 1, second.Round)

	assert.Equal(t, TaskDone, taskAt(t, view, 2, 1).State,
		"a lane-approved task stays done")
	assert.Equal(t, TaskQueued, taskAt(t, view, 4, 1).State,
		"a pending lane marks no task")
}

func TestFinalGateStates(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		stage string
		want  TaskState
	}{
		{name: "not started", stage: "", want: TaskQueued},
		{name: "verify", stage: orchestrate.GateStageVerify, want: TaskReview},
		{name: "fix", stage: orchestrate.GateStageFix, want: TaskWorking},
		{name: "resync", stage: orchestrate.GateStageResync, want: TaskWorking},
		{name: "review", stage: orchestrate.GateStageReview, want: TaskReview},
		{name: "approved", stage: orchestrate.GateStageApproved, want: TaskDone},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			root, cfg := fixtureWithRun(t, func(run *orchestrate.Run) {
				run.Group = nil
				run.Phase = 2
				run.Task = 2
				run.Step = orchestrate.StepFinalFix
				run.Final = &orchestrate.FinalLineup{
					Worker:    orchestrate.Role{Harness: "claude"},
					Reviewers: []orchestrate.Role{{Harness: "opencode"}},
					MaxRounds: 2,
				}
				run.Gate = &orchestrate.GateState{Stage: test.stage}
			})

			view, err := Load(cfg, root, fixtureSlug, "")
			require.NoError(t, err)
			require.NotNil(t, view.Final)
			assert.Equal(t, test.stage, view.Final.Stage)
			assert.Equal(t, test.want, view.Final.State)
			assert.Equal(t, TaskQueued, taskAt(t, view, 2, 2).State,
				"the final gate does not mark a task")
			assert.Nil(t, findViewPhase(view.Phases, 2).Activity)
		})
	}
}

func TestFinishedRunMarksNoWork(t *testing.T) {
	t.Parallel()
	root, cfg := fixtureWithRun(t, func(run *orchestrate.Run) {
		run.Status = orchestrate.Done
		run.Group = nil
		run.Phase = 2
		run.Task = 2
		run.Step = orchestrate.StepTaskReview
		run.Pending = "reviewer-1"
		run.Final = &orchestrate.FinalLineup{
			Worker:    orchestrate.Role{Harness: "claude"},
			Reviewers: []orchestrate.Role{{Harness: "opencode"}},
			MaxRounds: 2,
		}
		run.Gate = &orchestrate.GateState{Stage: orchestrate.GateStageApproved}
	})

	view, err := Load(cfg, root, fixtureSlug, "")
	require.NoError(t, err)
	assert.Equal(t, TaskQueued, taskAt(t, view, 2, 2).State,
		"a finished run marks no task")
	assert.Nil(t, findViewPhase(view.Phases, 2).Activity)
	assert.Equal(t, TaskDone, view.Final.State, "an approved final gate is done")
	for _, phase := range view.Phases {
		for _, task := range phase.Tasks {
			assert.Contains(t, []TaskState{TaskDone, TaskQueued}, task.State,
				"task %d has no live state", task.Number)
		}
	}
}

func TestLoadAtMapsCheckRows(t *testing.T) {
	t.Parallel()
	root, cfg := fixture(t)
	store := orchestrate.NewStore(root)
	run, err := store.Load("20261104-120000-parallel-change")
	require.NoError(t, err)
	now := time.Date(2026, 11, 4, 12, 30, 0, 0, time.UTC)
	run.Checks = []orchestrate.CheckState{{
		Name:      "lint",
		State:     orchestrate.CheckRunning,
		StartedAt: "2026-11-04T12:29:48Z",
		Log:       "verify-p1-t1-a1.log",
	}}
	require.NotNil(t, run.Group)
	run.Group.Lanes[0].Checks = []orchestrate.CheckState{
		{Name: "test", State: orchestrate.CheckPassed, DurationMS: 4000, Log: "verify-lane.log"},
	}
	run.Final = &orchestrate.FinalLineup{
		Worker:    orchestrate.Role{Harness: "claude"},
		Reviewers: []orchestrate.Role{{Harness: "opencode"}},
		MaxRounds: 2,
	}
	run.Gate = &orchestrate.GateState{
		Stage: orchestrate.GateStageApproved,
		Checks: []orchestrate.CheckState{
			{Name: "build", State: orchestrate.CheckPassed, DurationMS: 5000, Log: "verify-final.log"},
		},
	}
	require.NoError(t, store.Save(run))

	view, err := LoadAt(cfg, root, fixtureSlug, run.ID, now)
	require.NoError(t, err)
	require.Equal(t, now, view.Now)

	require.Len(t, view.Checks, 1)
	assert.Equal(t, int64(12000), view.Checks[0].DurationMS, "a running row keeps the time it has spent")
	assert.Equal(t, filepath.Join(store.Dir(run.ID), "verify-p1-t1-a1.log"), view.Checks[0].Log,
		"a row's log is an absolute path in the run folder")
	require.Len(t, view.Lanes, 2)
	require.Len(t, view.Lanes[0].Checks, 1)
	assert.Equal(t, "test", view.Lanes[0].Checks[0].Name)
	require.NotNil(t, view.Final)
	require.Len(t, view.Final.Checks, 1)
	assert.Equal(t, "build", view.Final.Checks[0].Name)

	// A running row read while the run stopped is canceled instead of running
	// forever.
	run.Status = orchestrate.Stopped
	require.NoError(t, store.Save(run))
	stopped, err := LoadAt(cfg, root, fixtureSlug, run.ID, now)
	require.NoError(t, err)
	require.Len(t, stopped.Checks, 1)
	assert.Equal(t, CheckCanceled, stopped.Checks[0].State)
}

func TestFinalGatePopulatesRoundAndMaxRounds(t *testing.T) {
	t.Parallel()

	t.Run("uses saved final max rounds and gate round", func(t *testing.T) {
		t.Parallel()
		root, cfg := fixtureWithRun(t, func(run *orchestrate.Run) {
			run.Final = &orchestrate.FinalLineup{
				Worker:    orchestrate.Role{Harness: "claude"},
				Reviewers: []orchestrate.Role{{Harness: "opencode"}},
				MaxRounds: 4,
			}
			run.Gate = &orchestrate.GateState{
				Stage: orchestrate.GateStageFix,
				Round: 2,
			}
		})

		view, err := Load(cfg, root, fixtureSlug, "")
		require.NoError(t, err)
		require.NotNil(t, view.Final)
		assert.Equal(t, 2, view.Final.Round)
		assert.Equal(t, 4, view.Final.MaxRounds)
	})

	t.Run("falls back to final config then run max rounds", func(t *testing.T) {
		t.Parallel()
		root, cfg := fixtureWithRun(t, func(run *orchestrate.Run) {
			run.Final = &orchestrate.FinalLineup{
				Worker:    orchestrate.Role{Harness: "claude"},
				Reviewers: []orchestrate.Role{{Harness: "opencode"}},
			}
			run.Gate = &orchestrate.GateState{
				Stage: orchestrate.GateStageVerify,
				Round: 1,
			}
		})
		cfg.Implement.Final.MaxRounds = 5

		view, err := Load(cfg, root, fixtureSlug, "")
		require.NoError(t, err)
		require.NotNil(t, view.Final)
		assert.Equal(t, 1, view.Final.Round)
		assert.Equal(t, 5, view.Final.MaxRounds)

		cfg.Implement.Final.MaxRounds = 0
		view, err = Load(cfg, root, fixtureSlug, "")
		require.NoError(t, err)
		require.NotNil(t, view.Final)
		assert.Equal(t, 2, view.Final.MaxRounds)
	})
}

func TestLoadVerifyBudget(t *testing.T) {
	t.Parallel()

	t.Run("a saved budget survives a config edit", func(t *testing.T) {
		t.Parallel()
		root, cfg := fixtureWithRun(t, func(run *orchestrate.Run) {
			run.Settings.VerifyMaxFails = 5
		})
		cfg.Implement.Verify.MaxFails = 2

		view, err := Load(cfg, root, fixtureSlug, "")
		require.NoError(t, err)
		assert.Equal(t, 5, view.Position.MaxVerifyFails)
		require.NotEmpty(t, view.Lanes)
		for _, lane := range view.Lanes {
			assert.Equal(t, 5, lane.MaxVerifyFails, "lane %d", lane.Number)
		}
	})

	t.Run("a run saved before the field reads config", func(t *testing.T) {
		t.Parallel()
		root, cfg := fixture(t)
		cfg.Implement.Verify.MaxFails = 2

		view, err := Load(cfg, root, fixtureSlug, "")
		require.NoError(t, err)
		assert.Equal(t, 2, view.Position.MaxVerifyFails)
		require.NotEmpty(t, view.Lanes)
		for _, lane := range view.Lanes {
			assert.Equal(t, 2, lane.MaxVerifyFails, "lane %d", lane.Number)
		}
	})

	t.Run("an empty saved final verify keeps the gate off", func(t *testing.T) {
		t.Parallel()
		root, cfg := fixtureWithRun(t, func(run *orchestrate.Run) {
			run.Settings.FinalVerify = config.VerifyConfig{}
			run.Final = &orchestrate.FinalLineup{
				Worker:    orchestrate.Role{Harness: "claude"},
				MaxRounds: 2,
			}
			run.Gate = nil
		})
		cfg.Implement.Final.Verify.Checks = []config.CheckConfig{
			{Name: "test", Run: "go test ./..."},
		}

		view, err := Load(cfg, root, fixtureSlug, "")
		require.NoError(t, err)
		assert.Nil(t, view.Final, "the saved empty gate wins over config")
	})
}

func TestLoadReviewsCounts(t *testing.T) {
	t.Parallel()
	root, cfg := fixture(t)

	view, err := Load(cfg, root, fixtureSlug, "")
	require.NoError(t, err)
	assert.Zero(t, view.ReviewsDone)
	assert.Zero(t, view.ReviewsTotal)

	designPath := filepath.Join(view.Change.Dir, "design.md")
	body, err := os.ReadFile(designPath) //nolint:gosec // test temp fixture
	require.NoError(t, err)
	withReviews := string(body) + "\n## Reviews\n\n- [x] Phase 1 review: claude\n- [ ] Final review: opencode\n"
	require.NoError(t, fsx.WriteFile(designPath, []byte(withReviews)))

	view, err = Load(cfg, root, fixtureSlug, "")
	require.NoError(t, err)
	assert.Equal(t, 1, view.ReviewsDone)
	assert.Equal(t, 2, view.ReviewsTotal)
}
