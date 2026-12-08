package orchestrate_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/closing"
	"github.com/kalverra/good-vibes/internal/orchestrate"
)

var fixedNow = time.Date(2026, 10, 28, 12, 0, 0, 0, time.UTC)

// newStore returns a store with a movable clock.
func newStore(t *testing.T) (*orchestrate.Store, *time.Time) {
	t.Helper()
	clock := fixedNow
	store := orchestrate.NewStore(t.TempDir())
	store.Now = func() time.Time { return clock }
	return store, &clock
}

func TestStoreLoadsLegacyFinalVerifyList(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t)
	id := "20261028-120000-legacy"
	require.NoError(t, os.MkdirAll(store.Dir(id), 0o750))
	body := `{
  "id": "20261028-120000-legacy",
  "slug": "legacy",
  "status": "stopped",
  "started": "2026-10-28T12:00:00Z",
  "updated": "2026-10-28T12:10:00Z",
  "settings": {
    "reviewer_session": "phase",
    "final_verify": ["go test -race ./..."]
  }
}`
	require.NoError(t, os.WriteFile(store.Path(id), []byte(body), 0o600))

	run, err := store.Load(id)
	require.NoError(t, err)
	assert.Equal(t, []string{"go test -race ./..."}, run.Settings.FinalVerify.Commands())
	assert.Equal(t, 5, run.Settings.FinalVerify.MaxFails)
	assert.True(t, run.Settings.FinalVerify.Parallel)
}

func TestStoreLoadsStateWithoutEnvProfile(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t)
	id := "20261028-120000-no-env"
	require.NoError(t, os.MkdirAll(store.Dir(id), 0o750))
	body := `{
  "id": "20261028-120000-no-env",
  "slug": "no-env",
  "status": "stopped",
  "started": "2026-10-28T12:00:00Z",
  "updated": "2026-10-28T12:10:00Z",
  "group": {
    "name": "group",
    "base": "abc",
    "lanes": [{"status": "stopped", "branch": "run-p1", "worktree": "/tmp/run-p1"}]
  }
}`
	require.NoError(t, os.WriteFile(store.Path(id), []byte(body), 0o600))

	run, err := store.Load(id)
	require.NoError(t, err)
	assert.Empty(t, run.EnvProfile, "a run from before the profile loads unchanged")
	require.NotNil(t, run.Group)
	require.Len(t, run.Group.Lanes, 1)
	assert.Empty(t, run.Group.Lanes[0].EnvProfile)
}

func TestStoreLoadsStateWithoutLedgerFields(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t)
	id := "20261028-120000-no-ledger"
	require.NoError(t, os.MkdirAll(store.Dir(id), 0o750))
	body := `{
  "id": "20261028-120000-no-ledger",
  "slug": "no-ledger",
  "status": "stopped",
  "started": "2026-10-28T12:00:00Z",
  "updated": "2026-10-28T12:10:00Z",
  "checkpoints": [{
    "name": "task-1",
    "phase": 1,
    "task": 1,
    "usage": {"duration_ms": 1000, "input_tokens": 10,
      "roles": {"worker": {"duration_ms": 1000, "input_tokens": 10}}}
  }],
  "in_flight": {"duration_ms": 500, "input_tokens": 5}
}`
	require.NoError(t, os.WriteFile(store.Path(id), []byte(body), 0o600))

	run, err := store.Load(id)
	require.NoError(t, err)
	require.Len(t, run.Checkpoints, 1)
	usage := run.Checkpoints[0].Usage
	assert.Equal(t, int64(1000), usage.DurationMS)
	assert.Zero(t, usage.ModelMS)
	assert.Zero(t, usage.CommandMS)
	assert.Zero(t, usage.VerifyMS)
	assert.Zero(t, usage.Roles["worker"].ModelMS)
	require.NotNil(t, run.InFlight)
	assert.Zero(t, run.InFlight.VerifyMS)
	assert.Empty(t, run.Commands)
	assert.Empty(t, run.GateChecks)
	assert.Zero(t, run.FinalReviews, "a run from before the counter starts at 0")

	require.NoError(t, store.Save(run))
	out, err := os.ReadFile(store.Path(id))
	require.NoError(t, err)
	assert.NotContains(t, string(out), "model_ms")
	assert.NotContains(t, string(out), "command_ms")
	assert.NotContains(t, string(out), "verify_ms")
	assert.NotContains(t, string(out), "gate_checks")
	assert.NotContains(t, string(out), "commands")
}

func TestStoreLoadsLegacyGateBlockersAsIssues(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t)
	id := "20261028-120000-legacy-issues"
	require.NoError(t, os.MkdirAll(store.Dir(id), 0o750))
	body := `{
  "id": "20261028-120000-legacy-issues",
  "slug": "legacy-issues",
  "status": "stopped",
  "started": "2026-10-28T12:00:00Z",
  "updated": "2026-10-28T12:10:00Z",
  "gate": {
    "stage": "fix",
    "blockers": ["the seam is bypassed"],
    "verdicts": [{"reviewer": "top", "approved": false, "blockers": 1, "nits": 2}]
  }
}`
	require.NoError(t, os.WriteFile(store.Path(id), []byte(body), 0o600))

	run, err := store.Load(id)
	require.NoError(t, err)
	require.NotNil(t, run.Gate)
	assert.Equal(t, []string{"the seam is bypassed"}, run.Gate.Issues)
	require.Len(t, run.Gate.Verdicts, 1)
	assert.Equal(t, 1, run.Gate.Verdicts[0].Issues)
}

func TestRunRoundTrip(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t)

	run, err := store.New("rate-limit-api", "careful", fixedNow)
	require.NoError(t, err)
	assert.Equal(t, "20261028-120000-rate-limit-api", run.ID)
	assert.Equal(t, orchestrate.Running, run.Status)
	assert.Equal(t, 1, run.Phase)
	assert.FileExists(t, store.Path(run.ID))

	run.Phase = 2
	run.Task = 3
	run.Branch = "gv/rate-limit-api"
	run.BaseBranch = "main"
	run.Sync = &orchestrate.SyncState{
		From: "aaaa1111", To: "bbbb2222", At: "2026-10-28T12:05:00Z",
		Folded: []string{"task-2"}, Resolved: []string{"api.go"},
	}
	run.PublishedHead = "deadbeef"
	run.FinalReviews = 4
	run.PR = &orchestrate.PRState{
		Number: 42,
		URL:    "https://github.com/kalverra/good-vibes/pull/42",
		Base:   "main",
		Draft:  true,
	}
	run.Roster = []orchestrate.PhaseLineup{{
		Phase:     2,
		PhaseName: "API",
		Worker:    orchestrate.Role{Harness: "claude", Model: "opus"},
		Reviewers: []orchestrate.Role{{Harness: "opencode", Tier: "top"}},
	}}
	run.Checkpoints = append(run.Checkpoints, orchestrate.Checkpoint{
		Name: "task-3", Ref: "refs/good-vibes/rate-limit-api/task-3", Task: 3, Phase: 2,
		Usage: orchestrate.Usage{
			DurationMS: 302000, CostUSD: 0.42, HasCost: true,
			InputTokens: 1200, OutputTokens: 340, CacheReadTokens: 900,
		},
	})
	require.NoError(t, store.Save(run))

	loaded, err := store.Load(run.ID)
	require.NoError(t, err)
	assert.Equal(t, 2, loaded.Phase)
	assert.Equal(t, "gv/rate-limit-api", loaded.Branch)
	assert.Equal(t, "main", loaded.BaseBranch)
	require.NotNil(t, loaded.Sync)
	assert.Equal(t, "aaaa1111", loaded.Sync.From)
	assert.Equal(t, "bbbb2222", loaded.Sync.To)
	assert.Equal(t, "2026-10-28T12:05:00Z", loaded.Sync.At)
	assert.Equal(t, []string{"task-2"}, loaded.Sync.Folded)
	assert.Equal(t, []string{"api.go"}, loaded.Sync.Resolved)
	assert.Equal(t, "deadbeef", loaded.PublishedHead)
	assert.Equal(t, 4, loaded.FinalReviews)
	require.NotNil(t, loaded.PR)
	assert.Equal(t, 42, loaded.PR.Number)
	assert.Equal(t, "https://github.com/kalverra/good-vibes/pull/42", loaded.PR.URL)
	assert.Equal(t, "main", loaded.PR.Base)
	assert.True(t, loaded.PR.Draft)
	require.Len(t, loaded.Roster, 1)
	assert.Equal(t, "API", loaded.Roster[0].PhaseName)
	assert.Equal(t, "opus", loaded.Roster[0].Worker.Model)
	assert.Equal(t, "top", loaded.Roster[0].Reviewers[0].Tier)
	require.Len(t, loaded.Checkpoints, 1)
	assert.Equal(t, "task-3", loaded.Checkpoints[0].Name)
	assert.Equal(t, int64(302000), loaded.Checkpoints[0].Usage.DurationMS)
	assert.InDelta(t, 0.42, loaded.Checkpoints[0].Usage.CostUSD, 0.0001)
	assert.True(t, loaded.Checkpoints[0].Usage.HasCost)
	assert.Equal(t, 1200, loaded.Checkpoints[0].Usage.InputTokens)
	assert.Equal(t, 340, loaded.Checkpoints[0].Usage.OutputTokens)
	assert.Equal(t, 900, loaded.Checkpoints[0].Usage.CacheReadTokens)
	assert.Equal(t, "2026-10-28T12:00:00Z", loaded.Updated)
}

func TestFinalGateStateRoundTrip(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t)

	run, err := store.New("rate-limit-api", "careful", fixedNow)
	require.NoError(t, err)
	run.Final = &orchestrate.FinalLineup{
		Worker:    orchestrate.Role{Harness: "claude", Tier: "top"},
		Reviewers: []orchestrate.Role{{Harness: "opencode", Tier: "top"}},
		MaxRounds: 3,
	}
	run.Settings.FinalVerify = gateConfig("go test -race ./...")
	run.Settings.Ship = []string{"merge"}
	run.Gate = &orchestrate.GateState{
		Stage:  orchestrate.GateStageFix,
		Round:  2,
		Verify: "$ go test\nFAIL",
		Issues: []string{"the seam is bypassed"},
		Verdicts: []orchestrate.GateVerdict{
			{Reviewer: "opencode:top", Approved: false, Issues: 1},
		},
	}
	require.NoError(t, store.Save(run))

	loaded, err := store.Load(run.ID)
	require.NoError(t, err)
	require.NotNil(t, loaded.Final)
	assert.Equal(t, orchestrate.Role{Harness: "claude", Tier: "top"}, loaded.Final.Worker)
	assert.Equal(t, []orchestrate.Role{{Harness: "opencode", Tier: "top"}}, loaded.Final.Reviewers)
	assert.Equal(t, 3, loaded.Final.MaxRounds)
	assert.Equal(t, []string{"go test -race ./..."}, loaded.Settings.FinalVerify.Commands())
	assert.Equal(t, []string{"merge"}, loaded.Settings.Ship)
	require.NotNil(t, loaded.Gate)
	assert.Equal(t, orchestrate.GateStageFix, loaded.Gate.Stage)
	assert.Equal(t, 2, loaded.Gate.Round)
	assert.Contains(t, loaded.Gate.Verify, "FAIL")
	assert.Equal(t, []string{"the seam is bypassed"}, loaded.Gate.Issues)
	assert.Equal(t, []orchestrate.GateVerdict{
		{Reviewer: "opencode:top", Approved: false, Issues: 1},
	}, loaded.Gate.Verdicts)
}

func TestTaskReviewStateRoundTrip(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t)

	run, err := store.New("rate-limit-api", "careful", fixedNow)
	require.NoError(t, err)
	run.Review = &orchestrate.ReviewState{
		Rounds:   2,
		Reviewed: "tree-1",
		Findings: []orchestrate.GateFinding{{
			Category: "Tests",
			Reviewer: "opencode:top",
			Text:     "[Tests] add a resume case",
		}},
		Verdicts: []string{"review-t1-a1-1.md"},
	}
	run.FollowUps = []orchestrate.GateFinding{{
		Category: "Naming/Comments",
		Text:     "[Naming/Comments] rename the helper",
	}}
	run.Group = &orchestrate.GroupState{Lanes: []orchestrate.LaneState{{
		Phase:     2,
		Review:    &orchestrate.ReviewState{Rounds: 1, Reviewed: "tree-2", Verdicts: []string{"review-p2-a1-1.md"}},
		FollowUps: []orchestrate.GateFinding{{Category: "Tests", Text: "[Tests] add another"}},
	}}}
	require.NoError(t, store.Save(run))

	loaded, err := store.Load(run.ID)
	require.NoError(t, err)
	require.NotNil(t, loaded.Review)
	assert.Equal(t, 2, loaded.Review.Rounds)
	assert.Equal(t, "tree-1", loaded.Review.Reviewed)
	assert.Equal(t, []orchestrate.GateFinding{{
		Category: "Tests",
		Reviewer: "opencode:top",
		Text:     "[Tests] add a resume case",
	}}, loaded.Review.Findings)
	assert.Equal(t, []string{"review-t1-a1-1.md"}, loaded.Review.Verdicts)
	assert.Equal(t, []orchestrate.GateFinding{{
		Category: "Naming/Comments",
		Text:     "[Naming/Comments] rename the helper",
	}}, loaded.FollowUps)
	require.NotNil(t, loaded.Group)
	require.Len(t, loaded.Group.Lanes, 1)
	lane := loaded.Group.Lanes[0]
	require.NotNil(t, lane.Review)
	assert.Equal(t, 1, lane.Review.Rounds)
	assert.Equal(t, "tree-2", lane.Review.Reviewed)
	assert.Equal(t, []string{"review-p2-a1-1.md"}, lane.Review.Verdicts)
	assert.Equal(t, []orchestrate.GateFinding{{
		Category: "Tests",
		Text:     "[Tests] add another",
	}}, lane.FollowUps)
}

func TestRunSettingsShipRecipeRoundTrip(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t)

	keep, err := store.New("keep-branch", "", fixedNow)
	require.NoError(t, err)
	keep.Settings.Ship = []string{}
	require.NoError(t, store.Save(keep))
	loadedKeep, err := store.Load(keep.ID)
	require.NoError(t, err)
	require.NotNil(t, loadedKeep.Settings.Ship, "an empty recipe must survive a save")
	assert.Empty(t, loadedKeep.Settings.Ship)

	legacy, err := store.New("legacy-land", "", fixedNow)
	require.NoError(t, err)
	legacy.Settings.Land = "pr"
	require.NoError(t, store.Save(legacy))
	loadedLegacy, err := store.Load(legacy.ID)
	require.NoError(t, err)
	assert.Nil(t, loadedLegacy.Settings.Ship)
	recipe, ok := loadedLegacy.Settings.ShipRecipe()
	assert.True(t, ok)
	assert.Equal(t, []string{"pr"}, recipe)
}

func TestGroupStateRoundTrip(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t)

	run, err := store.New("rate-limit-api", "careful", fixedNow)
	require.NoError(t, err)
	run.Group = &orchestrate.GroupState{
		Name:        "surfaces",
		Base:        "8e2f4c1",
		Landed:      1,
		Round:       2,
		Integrating: true,
		Problem:     &orchestrate.IntegrationProblem{Conflicts: []string{"shared.txt"}},
		Lanes: []orchestrate.LaneState{
			{
				Phase:    3,
				Task:     2,
				Round:    1,
				TaskText: "add the export command",
				Verify:   "passed",
				Pending:  "reviewer",
				Status:   "running",
				Branch:   "gv/rate-limit-api-p3",
				Worktree: "/tmp/rate-limit-api-p3",
				Sessions: map[string]string{"worker": "worker-1", "reviewer": "reviewer-1"},
				Checkpoints: []orchestrate.Checkpoint{{
					Name: "p3/task-1", Ref: "refs/good-vibes/rate-limit-api/p3/task-1",
					Phase: 3, Task: 1, Message: "add the export command",
				}},
			},
			{
				Phase:    4,
				Task:     1,
				Round:    1,
				TaskText: "add the dashboard panel",
				Status:   "pending",
				Branch:   "gv/rate-limit-api-p4",
				Worktree: "/tmp/rate-limit-api-p4",
			},
		},
	}
	require.NoError(t, store.Save(run))

	loaded, err := store.Load(run.ID)
	require.NoError(t, err)
	require.NotNil(t, loaded.Group)
	group := loaded.Group
	assert.Equal(t, "surfaces", group.Name)
	assert.Equal(t, "8e2f4c1", group.Base)
	assert.Equal(t, 1, group.Landed)
	assert.Equal(t, 2, group.Round)
	assert.True(t, group.Integrating)
	require.NotNil(t, group.Problem)
	assert.Equal(t, []string{"shared.txt"}, group.Problem.Conflicts)
	require.Len(t, group.Lanes, 2)

	first := group.Lanes[0]
	assert.Equal(t, 3, first.Phase)
	assert.Equal(t, 2, first.Task)
	assert.Equal(t, 1, first.Round)
	assert.Equal(t, "add the export command", first.TaskText)
	assert.Equal(t, "passed", first.Verify)
	assert.Equal(t, "reviewer", first.Pending)
	assert.Equal(t, "running", first.Status)
	assert.Equal(t, "gv/rate-limit-api-p3", first.Branch)
	assert.Equal(t, "/tmp/rate-limit-api-p3", first.Worktree)
	assert.Equal(t, map[string]string{"worker": "worker-1", "reviewer": "reviewer-1"}, first.Sessions)
	require.Len(t, first.Checkpoints, 1)
	assert.Equal(t, "p3/task-1", first.Checkpoints[0].Name)
	assert.Equal(t, "refs/good-vibes/rate-limit-api/p3/task-1", first.Checkpoints[0].Ref)

	second := group.Lanes[1]
	assert.Equal(t, 4, second.Phase)
	assert.Equal(t, "pending", second.Status)
	assert.NotNil(t, second.Sessions, "a loaded lane can always record a session")
	assert.Empty(t, second.Sessions)
	assert.Empty(t, second.Checkpoints)
}

func TestGroupStateIsOmittedOutsideAGroup(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t)

	run, err := store.New("rate-limit-api", "careful", fixedNow)
	require.NoError(t, err)
	require.NoError(t, store.Save(run))

	content, err := os.ReadFile(store.Path(run.ID))
	require.NoError(t, err)
	var state map[string]any
	require.NoError(t, json.Unmarshal(content, &state))

	_, ok := state["group"]
	assert.False(t, ok, "a sequential run writes no group key, so its state stays as it was")
}

func TestCheckpointTokensRoundTrip(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t)

	run, err := store.New("rate-limit-api", "careful", fixedNow)
	require.NoError(t, err)
	run.Checkpoints = []orchestrate.Checkpoint{{
		Name: "task-1", Task: 1, Phase: 1,
		Usage: orchestrate.Usage{
			InputTokens: 1200, OutputTokens: 340, CacheReadTokens: 900,
		},
	}}
	require.NoError(t, store.Save(run))

	loaded, err := store.Load(run.ID)
	require.NoError(t, err)
	require.Len(t, loaded.Checkpoints, 1)
	checkpoint := loaded.Checkpoints[0]
	assert.False(t, checkpoint.Usage.HasCost, "a harness that reports no USD cost still keeps its tokens")
	assert.Equal(t, 1200, checkpoint.Usage.InputTokens)
	assert.Equal(t, 340, checkpoint.Usage.OutputTokens)
	assert.Equal(t, 900, checkpoint.Usage.CacheReadTokens)
}

func TestCheckpointTokensUseSchemaNamesAndOmitEmpty(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t)

	run, err := store.New("rate-limit-api", "careful", fixedNow)
	require.NoError(t, err)
	run.Checkpoints = []orchestrate.Checkpoint{
		{Name: "task-1", Task: 1, Phase: 1},
		{
			Name: "task-2", Task: 2, Phase: 1,
			Usage: orchestrate.Usage{
				InputTokens: 1200, OutputTokens: 340, CacheReadTokens: 900,
			},
		},
	}
	require.NoError(t, store.Save(run))

	content, err := os.ReadFile(store.Path(run.ID))
	require.NoError(t, err)
	var state struct {
		Checkpoints []struct {
			Usage map[string]any `json:"usage"`
		} `json:"checkpoints"`
	}
	require.NoError(t, json.Unmarshal(content, &state))
	require.Len(t, state.Checkpoints, 2)

	withTokens := state.Checkpoints[1].Usage
	assert.InDelta(t, 1200, withTokens["input_tokens"], 0)
	assert.InDelta(t, 340, withTokens["output_tokens"], 0)
	assert.InDelta(t, 900, withTokens["cache_read_tokens"], 0)

	withoutTokens := state.Checkpoints[0].Usage
	for _, key := range []string{"input_tokens", "output_tokens", "cache_read_tokens"} {
		_, ok := withoutTokens[key]
		assert.False(t, ok, "%s is left out when the harness reported no tokens", key)
	}
}

func TestNewAvoidsCollisions(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t)

	first, err := store.New("rate-limit-api", "fast", fixedNow)
	require.NoError(t, err)
	second, err := store.New("rate-limit-api", "fast", fixedNow)
	require.NoError(t, err)

	assert.Equal(t, first.ID+"-2", second.ID)
	assert.DirExists(t, store.Dir(first.ID))
	assert.DirExists(t, store.Dir(second.ID))
}

func TestLatestAndActive(t *testing.T) {
	t.Parallel()
	store, clock := newStore(t)

	older, err := store.New("rate-limit-api", "fast", fixedNow)
	require.NoError(t, err)
	older.Status = orchestrate.Stopped
	require.NoError(t, store.Save(older))

	*clock = fixedNow.Add(time.Minute)
	newer, err := store.New("rate-limit-api", "careful", *clock)
	require.NoError(t, err)
	other, err := store.New("other-change", "careful", *clock)
	require.NoError(t, err)
	assert.NotEqual(t, newer.ID, other.ID)

	latest, err := store.Latest("rate-limit-api")
	require.NoError(t, err)
	assert.Equal(t, newer.ID, latest.ID)

	active, ok, err := store.Active("rate-limit-api")
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, newer.ID, active.ID)

	newer.Status = orchestrate.Done
	require.NoError(t, store.Save(newer))
	active, ok, err = store.Active("rate-limit-api")
	require.NoError(t, err)
	assert.False(t, ok)
	assert.Nil(t, active)

	unfinished, ok, err := store.Unfinished("rate-limit-api")
	require.NoError(t, err)
	assert.False(t, ok, "a done run leaves nothing unfinished")
	assert.Nil(t, unfinished)

	active, ok, err = store.Active("never-ran")
	require.NoError(t, err)
	assert.False(t, ok)
	assert.Nil(t, active)

	older.Status = orchestrate.Stopped
	require.NoError(t, store.Save(older))
	newer.Status = orchestrate.Stopped
	require.NoError(t, store.Save(newer))
	unfinished, ok, err = store.Unfinished("rate-limit-api")
	require.NoError(t, err)
	assert.True(t, ok, "a stopped run is still unfinished")
	assert.Equal(t, newer.ID, unfinished.ID)
	active, ok, err = store.Active("rate-limit-api")
	require.NoError(t, err)
	assert.False(t, ok, "a stopped run is not active")
	assert.Nil(t, active)
	assert.Nil(t, active)
}

func TestLatestReportsNoRun(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t)

	_, err := store.Latest("rate-limit-api")
	require.ErrorIs(t, err, orchestrate.ErrNoRun)
	assert.Contains(t, err.Error(), "rate-limit-api")
}

func TestRunsFiltersBySlug(t *testing.T) {
	t.Parallel()
	store, clock := newStore(t)
	older, err := store.New("rate-limit-api", "fast", *clock)
	require.NoError(t, err)
	*clock = fixedNow.Add(time.Minute)
	newer, err := store.New("rate-limit-api", "careful", *clock)
	require.NoError(t, err)
	_, err = store.New("other-change", "careful", *clock)
	require.NoError(t, err)

	runs, err := store.Runs("rate-limit-api")
	require.NoError(t, err)
	require.Len(t, runs, 2)
	assert.Equal(t, older.ID, runs[0].ID)
	assert.Equal(t, newer.ID, runs[1].ID)
}

func TestFindSelectsOneRun(t *testing.T) {
	t.Parallel()
	store, clock := newStore(t)
	older, err := store.New("rate-limit-api", "fast", *clock)
	require.NoError(t, err)
	*clock = fixedNow.Add(time.Minute)
	newer, err := store.New("rate-limit-api", "careful", *clock)
	require.NoError(t, err)
	other, err := store.New("other-change", "careful", *clock)
	require.NoError(t, err)

	found, err := store.Find("rate-limit-api", older.ID)
	require.NoError(t, err)
	assert.Equal(t, older.ID, found.ID)

	_, err = store.Find("rate-limit-api", "20260101-000000-gone")
	require.Error(t, err)
	require.NotErrorIs(t, err, orchestrate.ErrNoRun)
	assert.Contains(t, err.Error(), older.ID)
	assert.Contains(t, err.Error(), newer.ID)

	_, err = store.Find("rate-limit-api", other.ID)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "belongs to")

	_, err = store.Find("rate-limit-api", "../escape")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid run id")
}

func TestFindReportsNoRun(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t)

	_, err := store.Find("rate-limit-api", "20260101-000000-gone")
	require.ErrorIs(t, err, orchestrate.ErrNoRun)
	assert.Contains(t, err.Error(), "rate-limit-api")
}

func TestCorruptStateFails(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t)
	require.NoError(t, os.MkdirAll(filepath.Join(store.Root, "broken"), 0o750))
	require.NoError(t, os.WriteFile(
		filepath.Join(store.Root, "broken", "state.json"), []byte("{not json"), 0o600,
	))

	_, err := store.Load("broken")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "parse run")

	_, err = store.Latest("broken")
	require.Error(t, err)
}

func TestNewRejectsUnsafeSlug(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t)

	_, err := store.New("../escape", "fast", fixedNow)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid run slug")
}

func TestMissingRunsFolderIsEmpty(t *testing.T) {
	t.Parallel()
	store := orchestrate.NewStore(filepath.Join(t.TempDir(), "absent"))

	runs, err := store.Latest("rate-limit-api")
	require.ErrorIs(t, err, orchestrate.ErrNoRun)
	assert.Nil(t, runs)
}

func TestLaneApprovedSkipsLandedLanes(t *testing.T) {
	t.Parallel()
	run := &orchestrate.Run{Group: &orchestrate.GroupState{Landed: 1, Lanes: []orchestrate.LaneState{
		{Checkpoints: []orchestrate.Checkpoint{{Task: 1}}},
		{Checkpoints: []orchestrate.Checkpoint{{Task: 2}}},
	}}}
	approved := run.LaneApproved()
	assert.NotContains(t, approved, 1, "a landed lane already ticked the run design")
	assert.Contains(t, approved, 2)
	assert.Empty(t, (&orchestrate.Run{}).LaneApproved())
}

func TestStoreLegacyAndCommitMetadataRoundTrip(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t)
	id := "20261028-120000-legacy-commit-meta"
	require.NoError(t, os.MkdirAll(store.Dir(id), 0o750))
	legacy := `{
  "id": "20261028-120000-legacy-commit-meta",
  "slug": "legacy-commit-meta",
  "status": "stopped",
  "started": "2026-10-28T12:00:00Z",
  "updated": "2026-10-28T12:10:00Z",
  "checkpoints": [
    {
      "name": "task-1",
      "ref": "refs/good-vibes/legacy-commit-meta/task-1",
      "commit": "abc123",
      "tree": "def456",
      "phase": 1,
      "phase_name": "Phase 1: Core",
      "task": 1,
      "message": "Implement core"
    }
  ]
}`
	require.NoError(t, os.WriteFile(store.Path(id), []byte(legacy), 0o600))

	loaded, err := store.Load(id)
	require.NoError(t, err)
	assert.Empty(t, loaded.Title)
	assert.Empty(t, loaded.ADRPath)
	assert.Empty(t, loaded.Tickets)
	require.Len(t, loaded.Checkpoints, 1)
	assert.Empty(t, loaded.Checkpoints[0].CommitSubject)
	assert.Empty(t, loaded.Checkpoints[0].CommitBody)

	raw, err := json.Marshal(loaded)
	require.NoError(t, err)
	var asMap map[string]any
	require.NoError(t, json.Unmarshal(raw, &asMap))
	for _, omitted := range []string{"title", "adr_path", "tickets"} {
		assert.NotContains(t, asMap, omitted, "empty %s should be omitted", omitted)
	}
	cps, ok := asMap["checkpoints"].([]any)
	require.True(t, ok)
	cpMap, ok := cps[0].(map[string]any)
	require.True(t, ok)
	assert.NotContains(t, cpMap, "commit_subject")
	assert.NotContains(t, cpMap, "commit_body")

	loaded.Title = "Rate limit the API"
	loaded.ADRPath = "docs/decisions/rate-limit-api.md"
	loaded.Tickets = []string{"jira:PLAT-123", "linear:ENG-7"}
	loaded.Checkpoints[0].CommitSubject = "Add token bucket limiter"
	loaded.Checkpoints[0].CommitBody = "Prevent single clients from starving shared workers."
	require.NoError(t, store.Save(loaded))

	reloaded, err := store.Load(id)
	require.NoError(t, err)
	assert.Equal(t, "Rate limit the API", reloaded.Title)
	assert.Equal(t, "docs/decisions/rate-limit-api.md", reloaded.ADRPath)
	assert.Equal(t, []string{"jira:PLAT-123", "linear:ENG-7"}, reloaded.Tickets)
	require.Len(t, reloaded.Checkpoints, 1)
	assert.Equal(t, "Add token bucket limiter", reloaded.Checkpoints[0].CommitSubject)
	assert.Equal(t, "Prevent single clients from starving shared workers.", reloaded.Checkpoints[0].CommitBody)
}

func TestCloseStateRoundTrip(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t)

	run, err := store.New("auto-close", "", fixedNow)
	require.NoError(t, err)
	assert.Nil(t, run.Close)

	run.Close = &closing.State{
		Status:     closing.CloseDone,
		ADRPath:    "docs/decisions/auto-close.md",
		TasksDone:  3,
		TasksTotal: 4,
	}
	run.Checkpoints = append(run.Checkpoints, orchestrate.Checkpoint{
		Name:  "close",
		Ref:   "refs/good-vibes/auto-close/close",
		Phase: 1,
		Close: true,
	})
	require.NoError(t, store.Save(run))

	loaded, err := store.Load(run.ID)
	require.NoError(t, err)
	require.NotNil(t, loaded.Close)
	assert.Equal(t, closing.CloseDone, loaded.Close.Status)
	assert.Equal(t, "docs/decisions/auto-close.md", loaded.Close.ADRPath)
	assert.Equal(t, 3, loaded.Close.TasksDone)
	assert.Equal(t, 4, loaded.Close.TasksTotal)
	require.Len(t, loaded.Checkpoints, 1)
	assert.True(t, loaded.Checkpoints[0].Close)
}

func TestStoreLoadsStateWithoutTaskCounts(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t)
	id := "20261028-120000-old-close"
	require.NoError(t, os.MkdirAll(store.Dir(id), 0o750))
	body := `{
  "id": "20261028-120000-old-close",
  "slug": "old-close",
  "status": "done",
  "started": "2026-10-28T12:00:00Z",
  "updated": "2026-10-28T12:10:00Z",
  "closeout": {"status": "written"},
  "close": {"status": "closed", "adr_path": "docs/decisions/old-close.md"}
}`
	require.NoError(t, os.WriteFile(store.Path(id), []byte(body), 0o600))

	run, err := store.Load(id)
	require.NoError(t, err)
	require.NotNil(t, run.Closeout)
	assert.Equal(t, closing.CloseoutWritten, run.Closeout.Status)
	require.NotNil(t, run.Close)
	assert.Equal(t, closing.CloseDone, run.Close.Status)
	assert.Equal(t, "docs/decisions/old-close.md", run.Close.ADRPath)
	assert.Zero(t, run.Close.TasksDone, "an old state has no saved counts")
	assert.Zero(t, run.Close.TasksTotal, "an old state has no saved counts")
	assert.Equal(t, "closed (docs/decisions/old-close.md)", closing.Line(run.Close))
}

func TestStoreCloseFacts(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t)

	facts, err := store.CloseFacts("missing")
	require.NoError(t, err)
	assert.Nil(t, facts, "a change with no run has no facts")

	run, err := store.New("with-run", "careful", fixedNow)
	require.NoError(t, err)
	run.Base = "abc123"
	run.Branch = "change/with-run"
	run.Gate = &orchestrate.GateState{Stage: orchestrate.GateStageReview}
	require.NoError(t, store.Save(run))

	facts, err = store.CloseFacts("with-run")
	require.NoError(t, err)
	require.NotNil(t, facts)
	assert.Equal(t, run.ID, facts.ID)
	assert.True(t, facts.Unfinished, "a running run is unfinished")
	assert.Equal(t, orchestrate.GateStageReview, facts.GateStage)
	assert.Equal(t, "abc123", facts.Base)
	assert.Equal(t, "change/with-run", facts.Branch)

	run.Status = orchestrate.Done
	require.NoError(t, store.Save(run))
	facts, err = store.CloseFacts("with-run")
	require.NoError(t, err)
	assert.False(t, facts.Unfinished)
}

func TestStoreRoundTripsPairRecord(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t)
	run, err := store.New("pairs", "", fixedNow)
	require.NoError(t, err)
	run.Pair = &orchestrate.PairRecord{
		Name:      "deep",
		Worker:    orchestrate.Role{Harness: "claude", Model: "worker"},
		Reviewers: []orchestrate.Role{{Harness: "codex", Model: "reviewer"}},
		Rating:    "high",
		Source:    orchestrate.PairSourceConfig,
	}
	require.NoError(t, store.Save(run))

	loaded, err := store.Load(run.ID)
	require.NoError(t, err)
	require.NotNil(t, loaded.Pair)
	assert.Equal(t, run.Pair, loaded.Pair)
}
