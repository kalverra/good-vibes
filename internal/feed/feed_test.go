package feed_test

import (
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/feed"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/herdr"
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
	// runview picks the newest review file by mod time. Pin every file to one
	// time so the name tie-break keeps the golden readable and stable.
	fixedTime := time.Date(2026, 11, 3, 0, 0, 0, 0, time.UTC)
	require.NoError(t, filepath.WalkDir(
		filepath.Join(runtime, "runs"),
		func(path string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() {
				return err
			}
			return os.Chtimes(path, fixedTime, fixedTime) //nolint:gosec // test temp fixture
		},
	))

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

func TestBuildRatings(t *testing.T) {
	t.Parallel()
	root, cfg := fixture(t)

	document, err := feed.Build(cfg, root, "designed-change")
	require.NoError(t, err)
	require.Len(t, document.Changes, 1)
	entry := document.Changes[0]

	assert.Equal(t, "high", entry.Complexity, "max complexity across phases replaces proposal rating")
	assert.Equal(t, "high", entry.Risk, "max risk across phases replaces proposal rating")
	require.Len(t, entry.Phases, 2)
	assert.Equal(t, "medium", entry.Phases[0].Complexity)
	assert.Equal(t, "(the store and the handler share one model)", entry.Phases[0].ComplexityReason)
	assert.Equal(t, "low", entry.Phases[0].Risk)
	assert.Equal(t, "(the schema is additive)", entry.Phases[0].RiskReason)
	assert.Equal(t, "high", entry.Phases[1].Complexity)
	assert.Equal(t, "(the handler rewrite touches every route)", entry.Phases[1].ComplexityReason)
	assert.Equal(t, "high", entry.Phases[1].Risk)
	assert.Equal(t, "(rate limits can drop live traffic)", entry.Phases[1].RiskReason)

	require.Len(t, entry.Segments, 2)
	assert.Equal(t, "medium", entry.Segments[0].Complexity)
	assert.Equal(t, "low", entry.Segments[0].Risk)
	assert.Equal(t, "high", entry.Segments[1].Complexity)
	assert.Equal(t, "high", entry.Segments[1].Risk)

	running, err := feed.Build(cfg, root, "running-change")
	require.NoError(t, err)
	require.Len(t, running.Changes, 1)
	assert.Equal(t, "high", running.Changes[0].Complexity)
	assert.Equal(t, "medium", running.Changes[0].Risk)
	for _, segment := range running.Changes[0].Segments {
		assert.Equal(t, "high", segment.Complexity)
		assert.Equal(t, "medium", segment.Risk)
	}
}

func TestBuildRunForecast(t *testing.T) {
	t.Parallel()
	root, cfg := fixture(t)

	document, err := feed.Build(cfg, root, "running-change")
	require.NoError(t, err)
	require.Len(t, document.Changes, 1)
	run := document.Changes[0].Run
	require.NotNil(t, run)
	require.NotNil(t, run.Forecast)
	assert.Equal(t, "main", run.Forecast.BaseBranch)
	assert.Equal(t, "dddd4444", run.Forecast.BaseTip)
	assert.Equal(t, []string{"store.go", "store_test.go"}, run.Forecast.Conflicts)
	assert.Equal(t,
		"⚠ conflicts with main in 2 files: store.go, store_test.go",
		run.Forecast.Summary,
	)
}

func TestBuildRunWall(t *testing.T) {
	t.Parallel()
	root, cfg := fixture(t)

	document, err := feed.Build(cfg, root, "running-change")
	require.NoError(t, err)
	require.Len(t, document.Changes, 1)
	assert.Equal(t, feed.Version, document.Version)
	run := document.Changes[0].Run
	require.NotNil(t, run)
	require.NotNil(t, run.Wall)
	assert.Equal(t, feed.Wall{
		Space:  "gv-aaaa11112222",
		Tab:    "gv-aaaa11112222-w",
		RunTab: true,
	}, *run.Wall)

	done, err := feed.Build(cfg, root, "done-change")
	require.NoError(t, err)
	require.Len(t, done.Changes, 1)
	require.NotNil(t, done.Changes[0].Run)
	assert.Nil(t, done.Changes[0].Run.Wall, "a run outside the app has no wall")
}

func TestBuildRunWallKeepsLegacyRecordsUnclaimed(t *testing.T) {
	t.Parallel()
	root, cfg := fixture(t)
	store := orchestrate.NewStore(root)
	run, err := store.Load("20261102-100000-running-change")
	require.NoError(t, err)
	require.NotNil(t, run.Wall)
	run.Wall.RunTab = false
	require.NoError(t, store.Save(run))

	document, err := feed.Build(cfg, root, "running-change")
	require.NoError(t, err)
	require.Len(t, document.Changes, 1)
	wire := document.Changes[0].Run.Wall
	require.NotNil(t, wire)
	assert.False(t, wire.RunTab, "an older separate-space wall carries no run_tab")
	assert.Equal(t, "gv-aaaa11112222", wire.Space)
	assert.Equal(t, "gv-aaaa11112222-w", wire.Tab)
}

func TestBuildPhaseActivity(t *testing.T) {
	t.Parallel()
	root, cfg := fixture(t)
	store := orchestrate.NewStore(root)
	run, err := store.Load("20261102-100000-running-change")
	require.NoError(t, err)
	run.Group = nil
	run.Phase = 2
	run.Task = 2
	run.Step = orchestrate.StepPhaseReview
	run.Round = 2
	require.NoError(t, store.Save(run))

	document, err := feed.Build(cfg, root, "running-change")
	require.NoError(t, err)
	phase := phaseByNumber(document.Changes[0].Phases, 2)
	require.NotNil(t, phase)
	require.NotNil(t, phase.Activity)
	assert.Equal(t, feed.Activity{
		Kind:  orchestrate.StepPhaseReview,
		State: "review",
		Round: 2,
	}, *phase.Activity)
	for _, task := range phase.Tasks {
		assert.Equal(t, "queued", task.State, "a phase-level step marks no task")
	}
}

func TestBuildParallelTasksAgreeWithLanes(t *testing.T) {
	t.Parallel()
	root, cfg := fixture(t)
	store := orchestrate.NewStore(root)
	run, err := store.Load("20261102-100000-running-change")
	require.NoError(t, err)
	require.NotNil(t, run.Group)
	run.Group.Lanes[0].Task = 2
	run.Group.Lanes[0].TaskText = "Docs: none (fixture)"
	run.Group.Lanes[0].Step = orchestrate.StepTask
	run.Group.Lanes[0].Round = 2
	run.Group.Lanes[1].Task = 1
	run.Group.Lanes[1].Status = orchestrate.LaneRunning
	run.Group.Lanes[1].Step = orchestrate.StepTaskReview
	run.Group.Lanes[1].Round = 1
	require.NoError(t, store.Save(run))

	document, err := feed.Build(cfg, root, "running-change")
	require.NoError(t, err)
	entry := document.Changes[0]
	require.NotNil(t, entry.Run)

	first := taskByNumber(entry.Phases, 4)
	require.NotNil(t, first)
	assert.Equal(t, "Docs: none (fixture)", first.Text)
	assert.Equal(t, "working", first.State)
	assert.Equal(t, 1, first.Lane)
	assert.Equal(t, 2, first.Round)

	second := taskByNumber(entry.Phases, 5)
	require.NotNil(t, second)
	assert.Equal(t, "review", second.State)
	assert.Equal(t, 2, second.Lane)
	assert.Equal(t, 1, second.Round)

	// Each lane's saved position names the same task and lane the phase view
	// marks, so a board can draw lanes and checklists from one story.
	for _, lane := range entry.Run.Lanes {
		phase := phaseByNumber(entry.Phases, lane.Phase)
		require.NotNil(t, phase)
		require.GreaterOrEqual(t, len(phase.Tasks), lane.Task)
		task := phase.Tasks[lane.Task-1]
		assert.Equal(t, lane.TaskText, task.Text, "lane %d text", lane.Number)
		assert.Equal(t, lane.Number, task.Lane, "lane %d number", lane.Number)
		assert.Equal(t, lane.Round, task.Round, "lane %d round", lane.Number)
		assert.Contains(t, []string{"working", "review"}, task.State, "lane %d state", lane.Number)
	}
}

// TestBuildFinalGateAcceptFindings checks that the feed carries the accept
// command only for a spent final review budget with open findings.
func TestBuildFinalGateAcceptFindings(t *testing.T) {
	t.Parallel()
	root, cfg := fixture(t)
	store := orchestrate.NewStore(root)
	run, err := store.Load("20261102-100000-running-change")
	require.NoError(t, err)
	run.Status = orchestrate.Stopped
	run.Final = &orchestrate.FinalLineup{
		Worker:    orchestrate.Role{Harness: "claude"},
		Reviewers: []orchestrate.Role{{Harness: "opencode"}},
		MaxRounds: 2,
	}
	run.Gate = &orchestrate.GateState{
		Stage:       orchestrate.GateStageFix,
		Round:       3,
		BudgetSpent: true,
		Findings: []orchestrate.GateFinding{
			{Category: "Naming/Comments", Text: "- [Naming/Comments] name it"},
		},
	}
	require.NoError(t, store.Save(run))

	document, err := feed.Build(cfg, root, "running-change")
	require.NoError(t, err)
	require.Len(t, document.Changes, 1)
	entry := document.Changes[0]
	require.NotNil(t, entry.Run)
	assert.Equal(t,
		"good-vibes implement running-change --run 20261102-100000-running-change --accept-findings",
		entry.Run.AcceptFindings)

	// A budget that is not spent, or a gate that approved, offers no accept.
	run.Gate.BudgetSpent = false
	require.NoError(t, store.Save(run))
	document, err = feed.Build(cfg, root, "running-change")
	require.NoError(t, err)
	assert.Empty(t, document.Changes[0].Run.AcceptFindings)

	run.Gate.BudgetSpent = true
	run.Gate.Stage = orchestrate.GateStageApproved
	require.NoError(t, store.Save(run))
	document, err = feed.Build(cfg, root, "running-change")
	require.NoError(t, err)
	assert.Empty(t, document.Changes[0].Run.AcceptFindings)
}

func TestBuildFinalGate(t *testing.T) {
	t.Parallel()
	root, cfg := fixture(t)
	store := orchestrate.NewStore(root)
	run, err := store.Load("20261102-100000-running-change")
	require.NoError(t, err)
	run.Roster[0].Cadence = config.CadencePhase
	run.Roster[0].CadenceSource = "suggested"
	run.Roster[0].CadenceReason = "risk high, complexity high"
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

	document, err := feed.Build(cfg, root, "running-change")
	require.NoError(t, err)
	require.Len(t, document.Changes, 1)
	entry := document.Changes[0]

	require.Len(t, entry.Phases, 3)
	assert.Equal(t, config.CadencePhase, entry.Phases[1].Cadence)
	assert.Equal(t, "suggested", entry.Phases[1].CadenceSource)
	assert.Equal(t, "risk high, complexity high", entry.Phases[1].CadenceReason)
	assert.Equal(t, config.CadenceChange, entry.Phases[2].Cadence)
	assert.Equal(t, "review per phase", entry.Phases[1].ReviewLabel)
	assert.Equal(t, "final review", entry.Phases[2].ReviewLabel)

	require.NotNil(t, entry.Run)
	require.NotNil(t, entry.Run.Final)
	assert.Equal(t, orchestrate.GateStageReview, entry.Run.Final.Stage)
	assert.Equal(t, "review", entry.Run.Final.State)
	assert.Equal(t, "run", entry.Run.Final.ReviewersFrom)
	require.Len(t, entry.Run.Final.Reviewers, 1)
	assert.Equal(t, "reviewer-1", entry.Run.Final.Reviewers[0].Role)
	assert.Equal(t, "opencode", entry.Run.Final.Reviewers[0].Harness)
	require.NotNil(t, entry.Run.Final.Review)
	assert.Equal(t, "approve", entry.Run.Final.Review.Verdict)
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
	assert.Equal(t, root, run.Project, "the run names the project that owns it")
	assert.Equal(t, 2, run.VerifyFails)
	require.Len(t, document.Changes[0].Phases, 3)
	require.NotNil(t, document.Changes[0].Phases[1].Review,
		"a phase review is counted even outside a parallel group")
	assert.Equal(t, "review-p2-t3-r1.md", filepath.Base(document.Changes[0].Phases[1].Review.File))
	assert.Equal(t, 3, run.Attempt)
	assert.Equal(t, 5, run.MaxVerifyFails)
	require.Len(t, run.Roles, 4)
	require.Len(t, run.Lanes, 2)
	lane := run.Lanes[0]
	require.Len(t, lane.Roles, 2)
	assert.Equal(t, "worker", lane.Roles[0].Role)
	assert.Equal(t, "p2", lane.Roles[0].Team)
	lane.Usage, lane.Review, lane.Roles, lane.Checks, lane.Blocker = nil, nil, nil, nil, nil
	assert.Equal(t, feed.Lane{
		Number:         1,
		Team:           "p2",
		Phase:          2,
		PhaseName:      "Phase 2: Store",
		Task:           1,
		TasksDone:      1,
		TasksTotal:     2,
		TaskText:       "Add the store",
		Round:          2,
		MaxRounds:      2,
		Attempt:        3,
		VerifyFails:    2,
		MaxVerifyFails: 5,
		Status:         "running",
		Verify:         "failed: test",
		Worktree:       filepath.Join(root, ".good-vibes", "worktrees", "running-change-p2"),
	}, lane)
	second := run.Lanes[1]
	require.NotNil(t, second.Review)
	require.Len(t, second.Roles, 2)
	assert.Equal(t, "agy", second.Roles[0].Harness)
	assert.Equal(t, "p3", second.Roles[0].Team)
	second.Usage, second.Review, second.Roles, second.Checks = nil, nil, nil, nil
	assert.Equal(t, feed.Lane{
		Number:         2,
		Team:           "p3",
		Phase:          3,
		PhaseName:      "Phase 3: API",
		Task:           1,
		TasksDone:      0,
		TasksTotal:     1,
		TaskText:       "Add the route",
		Round:          1,
		MaxRounds:      2,
		Attempt:        1,
		MaxVerifyFails: 5,
		Status:         "pending",
		Worktree:       filepath.Join(root, ".good-vibes", "worktrees", "running-change-p3"),
	}, second)
	assert.Empty(t, run.Lanes[0].Pending)
	assert.False(t, run.Lanes[0].Landed)

	_, err = feed.Build(cfg, root, "missing-change")
	require.Error(t, err)
}

func TestBuildRoleEffort(t *testing.T) {
	t.Parallel()
	root, cfg := fixture(t)
	store := orchestrate.NewStore(root)
	run, err := store.Load("20261102-100000-running-change")
	require.NoError(t, err)
	run.Group = nil
	run.Roles = &orchestrate.Roles{
		Worker:    orchestrate.Role{Harness: "claude", Tier: "mid", Effort: "medium"},
		Reviewers: []orchestrate.Role{{Harness: "opencode", Tier: "top", Effort: "high"}},
		MaxRounds: 2,
	}
	require.NoError(t, store.Save(run))

	document, err := feed.Build(cfg, root, "running-change")
	require.NoError(t, err)
	require.Len(t, document.Changes, 1)
	wire := document.Changes[0].Run
	require.NotNil(t, wire)

	worker := roleByName(wire.Roles, "worker", "")
	require.NotNil(t, worker)
	assert.Equal(t, "medium", worker.Effort)
	reviewer := roleByName(wire.Roles, "reviewer-1", "")
	require.NotNil(t, reviewer)
	assert.Equal(t, "high", reviewer.Effort)

	encoded, err := json.Marshal(worker)
	require.NoError(t, err)
	assert.Contains(t, string(encoded), `"effort":"medium"`)

	empty, err := json.Marshal(feed.Role{Role: "worker", Harness: "claude"})
	require.NoError(t, err)
	assert.NotContains(t, string(empty), `"effort"`, "an unset effort stays out of the feed")
}

func TestBuildVerifyBudget(t *testing.T) {
	t.Parallel()

	t.Run("a saved budget survives a config edit", func(t *testing.T) {
		t.Parallel()
		root, cfg := fixture(t)
		store := orchestrate.NewStore(root)
		run, err := store.Load("20261102-100000-running-change")
		require.NoError(t, err)
		run.Settings.VerifyMaxFails = 5
		require.NoError(t, store.Save(run))
		cfg.Implement.Verify.MaxFails = 2

		document, err := feed.Build(cfg, root, "running-change")
		require.NoError(t, err)
		require.Len(t, document.Changes, 1)
		wire := document.Changes[0].Run
		require.NotNil(t, wire)
		assert.Equal(t, 5, wire.MaxVerifyFails)
		require.NotEmpty(t, wire.Lanes)
		for _, lane := range wire.Lanes {
			assert.Equal(t, 5, lane.MaxVerifyFails, "lane %d", lane.Number)
		}
	})

	t.Run("a run saved before the field reads config", func(t *testing.T) {
		t.Parallel()
		root, cfg := fixture(t)
		cfg.Implement.Verify.MaxFails = 2

		document, err := feed.Build(cfg, root, "running-change")
		require.NoError(t, err)
		require.Len(t, document.Changes, 1)
		wire := document.Changes[0].Run
		require.NotNil(t, wire)
		assert.Equal(t, 2, wire.MaxVerifyFails)
		require.NotEmpty(t, wire.Lanes)
		for _, lane := range wire.Lanes {
			assert.Equal(t, 2, lane.MaxVerifyFails, "lane %d", lane.Number)
		}
	})

	t.Run("an empty saved final verify keeps the gate off", func(t *testing.T) {
		t.Parallel()
		root, cfg := fixture(t)
		store := orchestrate.NewStore(root)
		run, err := store.Load("20261102-100000-running-change")
		require.NoError(t, err)
		run.Settings.FinalVerify = config.VerifyConfig{}
		run.Final = &orchestrate.FinalLineup{
			Worker:    orchestrate.Role{Harness: "claude"},
			MaxRounds: 2,
		}
		run.Gate = nil
		require.NoError(t, store.Save(run))
		cfg.Implement.Final.Verify.Checks = []config.CheckConfig{
			{Name: "test", Run: "go test ./..."},
		}

		document, err := feed.Build(cfg, root, "running-change")
		require.NoError(t, err)
		require.Len(t, document.Changes, 1)
		require.NotNil(t, document.Changes[0].Run)
		assert.Nil(t, document.Changes[0].Run.Final, "the saved empty gate wins over config")
	})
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

func TestBuildBlockers(t *testing.T) {
	t.Parallel()

	t.Run("a sequential run carries its resolved blocker", func(t *testing.T) {
		t.Parallel()
		root, cfg := fixture(t)

		document, err := feed.Build(cfg, root, "stopped-change")
		require.NoError(t, err)
		require.Len(t, document.Changes, 1)
		run := document.Changes[0].Run
		require.NotNil(t, run)
		require.NotNil(t, run.Blocker)
		assert.Equal(t, feed.Blocker{
			Role:     "worker",
			Agent:    "worker-p1",
			Question: "Which queue backend should this target?",
			Remedy:   "Answer the worker, then resume.",
			Phase:    1,
			Task:     2,
		}, *run.Blocker)
		assert.Equal(t, "worker", run.Pending, "the old pending field stays")
	})

	t.Run("a pending-only record keeps no blocker", func(t *testing.T) {
		t.Parallel()
		root, cfg := fixture(t)
		store := orchestrate.NewStore(root)
		run, err := store.Load("20261102-090000-stopped-change")
		require.NoError(t, err)
		run.Blocker = nil
		require.NoError(t, store.Save(run))

		document, err := feed.Build(cfg, root, "stopped-change")
		require.NoError(t, err)
		require.Len(t, document.Changes, 1)
		wire := document.Changes[0].Run
		require.NotNil(t, wire)
		assert.Nil(t, wire.Blocker, "an older run keeps only pending and the stop reason")
		assert.Equal(t, "worker", wire.Pending)
		assert.Equal(t, "worker is blocked", wire.StopReason)
	})

	t.Run("a group lane carries its own blocker and the run takes the first", func(t *testing.T) {
		t.Parallel()
		root, cfg := fixture(t)
		store := orchestrate.NewStore(root)
		run, err := store.Load("20261102-100000-running-change")
		require.NoError(t, err)
		require.NotNil(t, run.Group)
		run.Pending = ""
		run.Blocker = nil
		run.Group.Lanes[0].Pending = ""
		run.Group.Lanes[1].Pending = ""
		run.Group.Lanes[0].Blocker = &orchestrate.Blocker{
			Role:     "worker",
			Agent:    "running-change-worker-p2",
			Question: "Which index should this migration add?",
		}
		run.Group.Lanes[1].Blocker = &orchestrate.Blocker{
			Role:     "reviewer-1",
			Question: "Later lane question?",
		}
		require.NoError(t, store.Save(run))

		document, err := feed.Build(cfg, root, "running-change")
		require.NoError(t, err)
		require.Len(t, document.Changes, 1)
		wire := document.Changes[0].Run
		require.NotNil(t, wire)
		require.NotNil(t, wire.Blocker)
		assert.Equal(t, "worker-p2", wire.Blocker.Role)
		assert.Equal(t, 1, wire.Blocker.Lane)
		assert.Equal(t, 2, wire.Blocker.Phase)
		require.Len(t, wire.Lanes, 2)
		require.NotNil(t, wire.Lanes[0].Blocker)
		assert.Equal(t, "worker-p2", wire.Lanes[0].Blocker.Role)
		require.NotNil(t, wire.Lanes[1].Blocker)
		assert.Equal(t, "reviewer-1-p3", wire.Lanes[1].Blocker.Role)
		assert.Equal(t, "Later lane question?", wire.Lanes[1].Blocker.Question)
	})
}

func TestBuildBlockerHold(t *testing.T) {
	t.Parallel()
	root, cfg := fixture(t)

	document, err := feed.Build(cfg, root, "running-change")
	require.NoError(t, err)
	require.Len(t, document.Changes, 1)
	run := document.Changes[0].Run
	require.NotNil(t, run)
	require.NotNil(t, run.Blocker)
	require.NotNil(t, run.Blocker.Hold)
	assert.Equal(t, feed.Hold{
		Kind:  orchestrate.HoldBlocked,
		Since: "2026-11-02T10:29:00Z",
		Until: "2099-11-02T10:59:00Z",
	}, *run.Blocker.Hold)
	require.Len(t, run.Lanes, 2)
	require.NotNil(t, run.Lanes[0].Blocker)
	require.NotNil(t, run.Lanes[0].Blocker.Hold, "each lane carries its own hold")
	require.NotNil(t, run.Hold, "the run carries the first live lane hold")
	assert.Equal(t, feed.Hold{
		Kind:  orchestrate.HoldBlocked,
		Since: "2026-11-02T10:29:00Z",
		Until: "2099-11-02T10:59:00Z",
		Lane:  1,
		Role:  "worker-p2",
	}, *run.Hold, "the run hold names the lane that owns it")
}

func TestBuildRetryHold(t *testing.T) {
	t.Parallel()
	root, cfg := fixture(t)

	document, err := feed.Build(cfg, root, "retrying-change")
	require.NoError(t, err)
	require.Len(t, document.Changes, 1)
	run := document.Changes[0].Run
	require.NotNil(t, run)
	assert.Nil(t, run.Blocker, "a retry saves no blocker")
	require.NotNil(t, run.Hold, "the run-level hold carries a retry")
	assert.False(t, run.HoldExpired, "a live retry is not expired")
	assert.Equal(t, feed.Hold{
		Kind:  orchestrate.HoldRetry,
		Since: "2026-11-02T12:04:00Z",
		Until: "2099-11-02T12:34:00Z",
		Try:   2,
		Of:    3,
	}, *run.Hold)
}

func TestBuildExpiredRetryHold(t *testing.T) {
	t.Parallel()
	root, cfg := fixture(t)

	document, err := feed.Build(cfg, root, "crashed-retry-change")
	require.NoError(t, err)
	require.Len(t, document.Changes, 1)
	run := document.Changes[0].Run
	require.NotNil(t, run)
	assert.Equal(t, "running", run.Status)
	assert.Nil(t, run.Blocker, "a retry saves no blocker")
	assert.Nil(t, run.Hold, "an expired hold is filtered from the live hold field")
	assert.True(t, run.HoldExpired, "a crashed retry hold reads as expired")
}

func TestBuildTelemetryRollups(t *testing.T) {
	t.Parallel()
	root, cfg := fixture(t)

	document, err := feed.Build(cfg, root, "")
	require.NoError(t, err)
	changes := make(map[string]feed.Change, len(document.Changes))
	for _, ch := range document.Changes {
		changes[ch.Slug] = ch
	}

	running := changes["running-change"]
	require.NotNil(t, running.Run)
	run := running.Run

	// The run total is the unlanded lane's checkpoint plus its open window.
	assert.Equal(t, feed.Usage{
		DurationSeconds:  420,
		CostUSD:          0.35,
		HasCost:          true,
		InputTokens:      1500,
		FreshInputTokens: 950,
		OutputTokens:     280,
		CacheReadTokens:  550,
		CacheHitRate:     new(550.0 / 1500.0),
		Models: []feed.ModelUsage{
			{
				Model:            "claude-sonnet-4-5",
				InputTokens:      1000,
				FreshInputTokens: 610,
				CacheReadTokens:  390,
				OutputTokens:     190,
				CostUSD:          0.18 + 0.06,
				HasCost:          true,
			},
			{
				Model:            "gpt-5",
				InputTokens:      500,
				FreshInputTokens: 340,
				CacheReadTokens:  160,
				OutputTokens:     90,
				CostUSD:          0.11000000000000001,
				HasCost:          true,
			},
		},
	}, run.Usage)
	require.NotNil(t, run.CostPerTask)
	assert.InDelta(t, 0.35/3.0, *run.CostPerTask, 1e-9, "three tasks finished")

	// Run roles carry the run-wide total for each role name.
	worker := roleByName(run.Roles, "worker", "p2")
	require.NotNil(t, worker, "the phase 2 worker is in the lineup")
	require.NotNil(t, worker.Usage)
	assert.Equal(t, int64(270), worker.Usage.DurationSeconds)
	assert.InDelta(t, 0.24, worker.Usage.CostUSD, 1e-9)
	assert.Equal(t, 1000, worker.Usage.InputTokens)
	assert.Equal(t, 190, worker.Usage.OutputTokens)
	assert.Equal(t, 390, worker.Usage.CacheReadTokens)
	reviewer := roleByName(run.Roles, "reviewer-1", "p2")
	require.NotNil(t, reviewer)
	require.NotNil(t, reviewer.Usage)
	assert.Equal(t, int64(150), reviewer.Usage.DurationSeconds)
	assert.InDelta(t, 0.11, reviewer.Usage.CostUSD, 1e-9)
	// The p3 worker shows the same run-wide role total.
	otherWorker := roleByName(run.Roles, "worker", "p3")
	require.NotNil(t, otherWorker)
	require.NotNil(t, otherWorker.Usage)
	assert.Equal(t, *worker.Usage, *otherWorker.Usage)

	// Phase 2 is the only phase with usage, so it matches the run total.
	phaseTwo := phaseByNumber(running.Phases, 2)
	require.NotNil(t, phaseTwo)
	require.NotNil(t, phaseTwo.Usage)
	assert.Equal(t, run.Usage, *phaseTwo.Usage)
	phaseWorker := roleByName(phaseTwo.Roles, "worker", "p2")
	require.NotNil(t, phaseWorker)
	require.NotNil(t, phaseWorker.Usage)
	assert.Equal(t, *worker.Usage, *phaseWorker.Usage)
	assert.Nil(t, phaseByNumber(running.Phases, 1).Usage)
	assert.Nil(t, phaseByNumber(running.Phases, 3).Usage)

	// Lane 1 mirrors phase 2 and carries its own review verdict.
	lane := run.Lanes[0]
	require.NotNil(t, lane.Usage)
	assert.Equal(t, *phaseTwo.Usage, *lane.Usage)
	require.NotNil(t, lane.Review)
	assert.Equal(t, "review-p2-t3-r1.md", filepath.Base(lane.Review.File))
	assert.Equal(t, "opencode", lane.Review.Reviewer)
	assert.Equal(t, "approve", lane.Review.Verdict)
	assert.Equal(t, "The store is ready.", lane.Review.Intent)
	assert.Equal(t, []string{"Names the store after its table."}, lane.Review.Good)
	assert.Zero(t, lane.Review.Issues)
	laneWorker := roleByName(lane.Roles, "worker", "p2")
	require.NotNil(t, laneWorker)
	require.NotNil(t, laneWorker.Usage)
	assert.Equal(t, *worker.Usage, *laneWorker.Usage)

	// Lane 2 has no usage yet and resolves its review from a handoff file.
	second := run.Lanes[1]
	assert.Nil(t, second.Usage)
	require.NotNil(t, second.Review)
	assert.Equal(t, "handoff-p3-r1-1.md", filepath.Base(second.Review.File))
	assert.Equal(t, "changes", second.Review.Verdict)
	assert.Equal(t, 2, second.Review.Issues, "legacy blocker and nit labels both count as issues")

	// A landed checkpoint contributes aggregate and per-role usage without
	// reporting cost.
	done := changes["done-change"]
	require.NotNil(t, done.Run)
	assert.Equal(t, feed.Usage{
		DurationSeconds:  1200,
		InputTokens:      5000,
		FreshInputTokens: 3800,
		OutputTokens:     900,
		CacheReadTokens:  1200,
		CacheHitRate:     new(0.24),
	}, done.Run.Usage)
	donePhase := phaseByNumber(done.Phases, 1)
	require.NotNil(t, donePhase)
	require.NotNil(t, donePhase.Usage)
	assert.Equal(t, done.Run.Usage, *donePhase.Usage)
	doneWorker := roleByName(done.Run.Roles, "worker", "")
	require.NotNil(t, doneWorker)
	require.NotNil(t, doneWorker.Usage)
	assert.Equal(t, int64(900), doneWorker.Usage.DurationSeconds)
	assert.Equal(t, 3500, doneWorker.Usage.InputTokens)
	assert.False(t, doneWorker.Usage.HasCost)

	// A run checkpoint without a roles map still reports aggregate usage, and
	// its lineup roles stay without a per-role split.
	stopped := changes["stopped-change"]
	require.NotNil(t, stopped.Run)
	assert.Equal(t, int64(60), stopped.Run.Usage.DurationSeconds)
	assert.InDelta(t, 0.4, stopped.Run.Usage.CostUSD, 1e-9)
	require.Len(t, stopped.Run.Roles, 2)
	assert.Nil(t, stopped.Run.Roles[0].Usage)
}

func TestBuildUsageBreakdown(t *testing.T) {
	t.Parallel()
	root, cfg := fixture(t)

	document, err := feed.Build(cfg, root, "running-change")
	require.NoError(t, err)
	require.Len(t, document.Changes, 1)
	run := document.Changes[0].Run
	require.NotNil(t, run)

	// Two models in the fixture, ordered by spend.
	require.Len(t, run.Usage.Models, 2)
	assert.Equal(t, "claude-sonnet-4-5", run.Usage.Models[0].Model)
	assert.Equal(t, "gpt-5", run.Usage.Models[1].Model)
	assert.Equal(t, 610, run.Usage.Models[0].FreshInputTokens)
	assert.Equal(t, 340, run.Usage.Models[1].FreshInputTokens)
	assert.True(t, run.Usage.Models[0].HasCost)
	assert.True(t, run.Usage.Models[1].HasCost)

	require.NotNil(t, run.Usage.CacheHitRate)
	assert.InDelta(t, 550.0/1500.0, *run.Usage.CacheHitRate, 1e-9)
	assert.Equal(t, 950, run.Usage.FreshInputTokens)

	require.NotNil(t, run.CostPerTask, "the spend is known")
	assert.InDelta(t, 0.35/3.0, *run.CostPerTask, 1e-9, "three tasks finished across the run")
	phaseTwo := phaseByNumber(document.Changes[0].Phases, 2)
	require.NotNil(t, phaseTwo)
	require.NotNil(t, phaseTwo.CostPerTask)
	assert.InDelta(t, 0.35, *phaseTwo.CostPerTask, 1e-9)
	assert.Nil(t, phaseByNumber(document.Changes[0].Phases, 1).CostPerTask, "no usage has no per-task cost")

	// Two roles split the run's spend and time. The shares use the role
	// entries as their denominator.
	worker := roleByName(run.Roles, "worker", "p2")
	require.NotNil(t, worker)
	require.NotNil(t, worker.CostShare)
	require.NotNil(t, worker.TimeShare)
	assert.InDelta(t, 0.24/0.35, *worker.CostShare, 1e-9)
	assert.InDelta(t, 270.0/420.0, *worker.TimeShare, 1e-9)
	reviewer := roleByName(run.Roles, "reviewer-1", "p2")
	require.NotNil(t, reviewer)
	require.NotNil(t, reviewer.CostShare)
	require.NotNil(t, reviewer.TimeShare)
	assert.InDelta(t, 0.11/0.35, *reviewer.CostShare, 1e-9)
	assert.InDelta(t, 150.0/420.0, *reviewer.TimeShare, 1e-9)
	assert.InDelta(t, 1, *worker.CostShare+*reviewer.CostShare, 1e-9)
	assert.InDelta(t, 1, *worker.TimeShare+*reviewer.TimeShare, 1e-9)

	// A role with no recorded usage carries no shares.
	stopped, err := feed.Build(cfg, root, "stopped-change")
	require.NoError(t, err)
	for _, role := range stopped.Changes[0].Run.Roles {
		assert.Nil(t, role.Usage)
		assert.Nil(t, role.CostShare)
		assert.Nil(t, role.TimeShare)
	}

	// An old-state fixture records no models, so its wire block has no models
	// key at all.
	done, err := feed.Build(cfg, root, "done-change")
	require.NoError(t, err)
	assert.Empty(t, done.Changes[0].Run.Usage.Models)
	encoded, err := json.Marshal(done.Changes[0].Run.Usage)
	require.NoError(t, err)
	assert.NotContains(t, string(encoded), `"models"`)
}

func TestBuildSegmentsAndPhaseState(t *testing.T) {
	t.Parallel()
	root, cfg := fixture(t)

	document, err := feed.Build(cfg, root, "running-change")
	require.NoError(t, err)
	require.Len(t, document.Changes, 1)
	change := document.Changes[0]

	require.Len(t, change.Phases, 3)
	assert.Equal(t, "done", change.Phases[0].State)
	assert.Equal(t, "active", change.Phases[1].State)
	assert.Equal(t, "queued", change.Phases[2].State)

	require.Len(t, change.Segments, 3)
	assert.Equal(t, feed.Segment{
		State:            "done",
		First:            1,
		Last:             1,
		TasksDone:        2,
		TasksTotal:       2,
		Complexity:       "high",
		ComplexityReason: "(the lanes touch the same file)",
		Risk:             "medium",
		RiskReason:       "(shared branch setup)",
	}, *withoutUsage(change.Segments[0]))
	assert.Equal(t, "active", change.Segments[1].State)
	assert.Equal(t, 2, change.Segments[1].First)
	assert.Equal(t, "queued", change.Segments[2].State)
	assert.Equal(t, 3, change.Segments[2].First)
}

// withoutUsage copies a segment without its usage block for equality checks.
func withoutUsage(segment feed.Segment) *feed.Segment {
	segment.Usage = nil
	return &segment
}

// roleByName returns one lineup slot by role name and team.
func roleByName(roles []feed.Role, name, team string) *feed.Role {
	for i := range roles {
		if roles[i].Role == name && roles[i].Team == team {
			return &roles[i]
		}
	}
	return nil
}

// phaseByNumber returns one design phase by number.
func phaseByNumber(phases []feed.Phase, number int) *feed.Phase {
	for i := range phases {
		if phases[i].Number == number {
			return &phases[i]
		}
	}
	return nil
}

// taskByNumber returns one task across a phase list by its global number.
func taskByNumber(phases []feed.Phase, number int) *feed.Task {
	for _, phase := range phases {
		for i := range phase.Tasks {
			if phase.Tasks[i].Number == number {
				return &phase.Tasks[i]
			}
		}
	}
	return nil
}

func TestGoldenUsageMatchesRollup(t *testing.T) {
	t.Parallel()
	root, cfg := fixture(t)

	document, err := feed.Build(cfg, root, "")
	require.NoError(t, err)

	store := orchestrate.NewStore(root)
	runsChecked := 0
	for _, ch := range document.Changes {
		if ch.Run == nil {
			continue
		}
		rawRun, err := store.Latest(ch.Slug)
		require.NoError(t, err)
		require.NotNil(t, rawRun)
		runsChecked++

		// Run usage equals RunScope rollup.
		expectedRunUsage := testWireUsage(rawRun.Usage(orchestrate.RunScope()))
		if expectedRunUsage == nil {
			assert.Equal(t, feed.Usage{}, ch.Run.Usage)
		} else {
			assert.Equal(t, *expectedRunUsage, ch.Run.Usage)
		}

		// Run roles equal RunScope role rollups.
		runRolesRollup := rawRun.Usage(orchestrate.RunScope()).Roles
		for _, role := range ch.Run.Roles {
			expectedRoleUsage := testWireUsage(runRolesRollup[role.Role])
			assert.Equal(t, expectedRoleUsage, role.Usage, "change %s run role %s", ch.Slug, role.Role)
		}

		// Phase and phase role usage equal PhaseScope rollup.
		for _, phase := range ch.Phases {
			phaseRollup := rawRun.Usage(orchestrate.PhaseScope(phase.Number))
			expectedPhaseUsage := testWireUsage(phaseRollup)
			assert.Equal(t, expectedPhaseUsage, phase.Usage, "change %s phase %d", ch.Slug, phase.Number)
			for _, role := range phase.Roles {
				expectedRoleUsage := testWireUsage(phaseRollup.Roles[role.Role])
				assert.Equal(
					t,
					expectedRoleUsage,
					role.Usage,
					"change %s phase %d role %s",
					ch.Slug,
					phase.Number,
					role.Role,
				)
			}
		}

		// Lane and lane role usage equal LaneScope rollup.
		for i, lane := range ch.Run.Lanes {
			laneRollup := rawRun.Usage(orchestrate.LaneScope(i))
			expectedLaneUsage := testWireUsage(laneRollup)
			assert.Equal(t, expectedLaneUsage, lane.Usage, "change %s lane %d", ch.Slug, lane.Number)
			for _, role := range lane.Roles {
				expectedRoleUsage := testWireUsage(laneRollup.Roles[role.Role])
				assert.Equal(
					t,
					expectedRoleUsage,
					role.Usage,
					"change %s lane %d role %s",
					ch.Slug,
					lane.Number,
					role.Role,
				)
			}
		}
	}
	assert.Positive(t, runsChecked)
}

func testWireUsage(u orchestrate.Usage) *feed.Usage {
	if u.Empty() {
		return nil
	}
	out := &feed.Usage{
		DurationSeconds:  u.DurationMS / 1000,
		CostUSD:          u.CostUSD,
		HasCost:          u.HasCost,
		InputTokens:      u.InputTokens,
		FreshInputTokens: u.FreshInput(),
		OutputTokens:     u.OutputTokens,
		CacheReadTokens:  u.CacheReadTokens,
		CacheWriteTokens: u.CacheWriteTokens,
	}
	if rate, ok := u.CacheHitRate(); ok {
		out.CacheHitRate = &rate
	}
	for _, model := range u.ModelsByCost() {
		out.Models = append(out.Models, feed.ModelUsage{
			Model:            model.Model,
			InputTokens:      model.Usage.InputTokens,
			FreshInputTokens: model.Usage.FreshInput(),
			CacheReadTokens:  model.Usage.CacheReadTokens,
			CacheWriteTokens: model.Usage.CacheWriteTokens,
			OutputTokens:     model.Usage.OutputTokens,
			CostUSD:          model.Usage.CostUSD,
			HasCost:          model.Usage.HasCost,
		})
	}
	return out
}

// TestPanelKnowsTheFeedVersion pins the embedded panel's schema gate to the
// feed version, so a bump cannot leave the panel refusing its own binary.
func TestPanelKnowsTheFeedVersion(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HERDR_APP_HOME", home)
	require.NoError(t, herdr.Install("0.1.0", false))

	data, err := os.ReadFile(filepath.Join(home, "mods", herdr.ModName, "feed.js")) //nolint:gosec // test home
	require.NoError(t, err)
	assert.Contains(t, string(data), fmt.Sprintf("const FEED_VERSION = %d;", feed.Version))
}
