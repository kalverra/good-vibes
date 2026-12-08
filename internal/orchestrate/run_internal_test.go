package orchestrate

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/gitx"
	"github.com/kalverra/good-vibes/internal/harness"
)

// rolesForTest is a saved lineup.
func rolesForTest() Roles {
	return Roles{
		Worker:    Role{Harness: "claude", Tier: "mid"},
		Reviewers: []Role{{Harness: "claude", Tier: "top"}},
		MaxRounds: 3,
	}
}

// runnerForRoles builds the smallest runner applyRunRoles needs. A nil plan
// role keeps the saved lineup.
func runnerForRoles(t *testing.T, saved, planRoles *Roles) *runner {
	t.Helper()
	plan := &ResumePlan{Roles: *saved}
	if planRoles != nil {
		plan.Roles = *planRoles
	}
	r := &runner{
		run: &Run{
			Profile: "careful",
			Roles:   saved,
			Sessions: map[string]string{
				"worker":     "worker-session",
				"reviewer-1": "review-session",
			},
		},
		opts: Options{
			Plan:   plan,
			Stdout: io.Discard,
			Harness: func(string, harness.Options) (harness.Adapter, error) {
				return nameOnlyAdapter{}, nil
			},
		},
	}
	r.seq = newRunLane(r, &gitx.Worktree{Dir: t.TempDir()}, nil)
	// setup seeds the saved lineup, which owns the saved sessions.
	r.seq.roles = *saved
	return r
}

func TestRecordChangeCopyHashesEveryFile(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		files []string
	}{
		{name: "one file", files: []string{"proposal.md"}},
		{name: "two files", files: []string{"proposal.md", "design.md"}},
		{name: "space in name", files: []string{"task notes.md"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			checkpointGit(t, dir, "init", "-q")
			changeDir := filepath.Join(dir, "changes", "x")
			require.NoError(t, os.MkdirAll(changeDir, 0o750))
			for _, name := range tc.files {
				require.NoError(t, os.WriteFile(
					filepath.Join(changeDir, name), []byte(name+"\n"), 0o600,
				))
			}

			copied, err := recordChangeCopy(gitx.New(dir), dir, changeDir)
			require.NoError(t, err)
			require.Len(t, copied, len(tc.files))
			for _, name := range tc.files {
				rel := filepath.ToSlash(filepath.Join("changes", "x", name))
				assert.Equal(t, checkpointGit(t, dir, "hash-object", rel), copied[rel], rel)
			}
		})
	}
}

func TestApplyRunRolesResumeKeepsSavedLineup(t *testing.T) {
	t.Parallel()
	saved := rolesForTest()
	r := runnerForRoles(t, &saved, nil)

	require.NoError(t, r.applyRunRoles())

	assert.Equal(t, saved, r.lane().lineup())
	assert.Len(t, r.run.Sessions, 2, "an unchanged lineup keeps the pending conversations")
}

func TestApplyRunRolesResumeEqualPickedKeepsSessions(t *testing.T) {
	t.Parallel()
	saved := rolesForTest()
	picked := rolesForTest()
	r := runnerForRoles(t, &saved, &picked)

	require.NoError(t, r.applyRunRoles())

	assert.Equal(t, saved, r.lane().lineup())
	assert.Len(t, r.run.Sessions, 2)
}

func TestApplyRunRolesResumeSameAgentsAdoptsPlanBudget(t *testing.T) {
	t.Parallel()
	saved := rolesForTest()
	picked := rolesForTest()
	picked.MaxRounds = 5
	r := runnerForRoles(t, &saved, &picked)

	require.NoError(t, r.applyRunRoles())

	assert.Equal(t, 5, r.lane().maxRounds(), "same-agent resume adopts the plan's round budget")
	require.NotNil(t, r.run.Roles)
	assert.Equal(t, 5, r.run.Roles.MaxRounds, "updated budget is persisted on run.Roles")
	assert.Len(t, r.run.Sessions, 2, "an unchanged agent lineup keeps the pending conversations")
}

func TestApplyRunRolesResumeChangedLineupStartsFresh(t *testing.T) {
	t.Parallel()
	saved := rolesForTest()
	picked := Roles{
		Worker:    Role{Harness: "opencode", Tier: "mid"},
		Reviewers: []Role{{Harness: "claude", Tier: "top"}},
		MaxRounds: 5,
	}
	r := runnerForRoles(t, &saved, &picked)

	require.NoError(t, r.applyRunRoles())

	assert.Equal(t, picked, r.lane().lineup(), "the plan's lineup runs as given")
	require.NotNil(t, r.run.Roles)
	assert.Equal(t, picked, *r.run.Roles)
	assert.Empty(t, r.run.Sessions, "a changed lineup cannot reuse the old conversations")
}

// eventCollector keeps run events for one assertion.
type eventCollector struct {
	events []Event
}

// Observe appends one event.
func (c *eventCollector) Observe(event Event) {
	c.events = append(c.events, event)
}

func TestLaneEventsCarryLaneNumber(t *testing.T) {
	t.Parallel()
	observer := &eventCollector{}
	r := &runner{
		opts: Options{Observer: observer, Now: func() time.Time { return time.Time{} }},
		run:  &Run{ID: "run-1", Phase: 1, Task: 1, Round: 1},
	}

	group := &lane{
		r:     r,
		store: &groupProgress{r: r, state: &LaneState{Phase: 2, Task: 1, Round: 1}},
		scope: laneScope{number: 2, tag: "p2", parallel: true},
	}
	group.observe(EventProgress, nil)

	sequential := newRunLane(r, nil, nil)
	sequential.observe(EventProgress, nil)

	require.Len(t, observer.events, 2)
	assert.Equal(t, 2, observer.events[0].Lane, "a group lane carries its 1-based row")
	assert.Equal(t, 2, observer.events[0].Phase)
	assert.Equal(t, 0, observer.events[1].Lane, "the sequential lane has no row")
}

func TestLogWriterNarratesAndPublishesSession(t *testing.T) {
	t.Parallel()
	observer := &eventCollector{}
	r := &runner{
		opts:     Options{Observer: observer, Now: func() time.Time { return time.Time{} }},
		run:      &Run{ID: "run-1"},
		worktree: &gitx.Worktree{Dir: "/work/tree"},
	}
	r.seq = newRunLane(r, r.worktree, nil)
	r.seq.beginTask()
	adapter, err := harness.Lookup("opencode", harness.Options{})
	require.NoError(t, err)
	narrator, ok := adapter.(harness.Narrator)
	require.True(t, ok)
	w := &logWriter{
		runner:  r,
		role:    "worker",
		agent:   0,
		spec:    Role{Harness: "opencode", Tier: "mid"},
		narrate: narrator.Narrator("/work/tree"),
	}

	_, err = w.Write([]byte(
		`{"type":"tool_use","sessionID":"ses_1","part":{"tool":"read","state":{"status":"completed","input":{"path":"/work/tree/a.go"}}}}` + "\n",
	))
	require.NoError(t, err)
	_, err = w.Write([]byte("plain warning\n"))
	require.NoError(t, err)
	_, err = w.Write([]byte(
		`{"type":"text","sessionID":"ses_1","part":{"type":"text","text":"done"}}` + "\n",
	))
	require.NoError(t, err)
	_, err = w.Write([]byte(
		`{"type":"step_finish","sessionID":"ses_1","part":{"cost":0.002,` +
			`"tokens":{"input":100,"output":20}}}` + "\n",
	))
	require.NoError(t, err)

	events := observer.events
	require.Len(t, events, 5)
	assert.Equal(t, EventSession, events[0].Kind)
	assert.Equal(t, "ses_1", events[0].Session)
	assert.Equal(t, "/work/tree", events[0].Dir)
	assert.Equal(t, 0, events[0].Agent)

	assert.Equal(t, EventLog, events[1].Kind)
	assert.Equal(t, harness.NoteAction, events[1].Note)
	assert.Equal(t, "read a.go", events[1].Log)
	assert.Equal(t, 0, events[1].Agent)

	assert.Equal(t, EventLog, events[2].Kind)
	assert.Equal(t, harness.NotePlain, events[2].Note)
	assert.Equal(t, "plain warning", events[2].Log)

	assert.Equal(t, EventLog, events[3].Kind)
	assert.Equal(t, harness.NoteText, events[3].Note)
	assert.Equal(t, "done", events[3].Log)

	assert.Equal(t, EventUsage, events[4].Kind)
	assert.Equal(t, 0, events[4].Agent)
	assert.Equal(t, harness.Usage{
		InputTokens:  100,
		OutputTokens: 20,
		CostUSD:      0.002,
		HasCost:      true,
	}, events[4].Usage)

	inFlight := r.seq.cur().InFlight
	require.NotNil(t, inFlight, "the writer folds a streamed delta into the active window")
	assert.Equal(t, 100, inFlight.InputTokens)
	assert.Equal(t, 20, inFlight.OutputTokens)
	require.Contains(t, inFlight.Roles, "worker")
	assert.Equal(t, 100, inFlight.Roles["worker"].InputTokens, "the delta lands on the role totals")
}

func TestAgentRoleAdvancesWithPhase(t *testing.T) {
	t.Parallel()
	r := &runner{run: &Run{Phase: 1}}
	l := newRunLane(r, nil, nil)

	assert.Equal(t, "worker-p1", l.agentRole("worker"))
	assert.Equal(t, "reviewer-1-p1", l.agentRole("reviewer-1"))

	r.run.Phase = 2

	assert.Equal(t, "worker-p2", l.agentRole("worker"), "a new phase gets a new agent name")
	assert.Equal(t, "reviewer-2-p2", l.agentRole("reviewer-2"))
}

func TestFinalAgentRoleDropsPhase(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "final-worker", finalAgentRole("worker"))
	assert.Equal(t, "final-reviewer", finalAgentRole("reviewer"))
	assert.Equal(t, "final-reviewer-2", finalAgentRole("reviewer-2"))
}

// nameOnlyAdapter is a harness adapter that only carries a name.
type nameOnlyAdapter struct{}

func (nameOnlyAdapter) Name() string { return "fake" }

func (nameOnlyAdapter) Run(context.Context, harness.Request) (harness.Result, error) {
	return harness.Result{}, nil
}

func TestSelectFinalRolesSkipsWhenThereIsNothingToAsk(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		mutate func(*runner)
	}{
		{name: "no picker", mutate: func(r *runner) { r.opts.SelectRoles = nil }},
		{name: "no gate", mutate: func(r *runner) { r.run.Gate = nil }},
		{name: "approved gate", mutate: func(r *runner) { r.run.Gate.Stage = GateStageApproved }},
		{name: "no final lineup", mutate: func(r *runner) { r.run.Final = nil }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			called := false
			r := runnerWithFinalGate(func(context.Context, RoleRequest) (*Roles, error) {
				called = true
				return nil, nil
			})
			tt.mutate(r)

			require.NoError(t, r.selectFinalRoles(context.Background()))
			assert.False(t, called, "no request is made")
		})
	}
}

func TestSelectFinalRolesWritesNothingForNilOrUnchangedAnswer(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		answer func(Roles) *Roles
	}{
		{name: "dismissed", answer: func(Roles) *Roles { return nil }},
		{name: "unchanged", answer: func(roles Roles) *Roles {
			// The round budget belongs to the run, so this is the same lineup.
			roles.MaxRounds = 99
			return &roles
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := runnerWithFinalGate(func(_ context.Context, req RoleRequest) (*Roles, error) {
				return tt.answer(req.Current), nil
			})
			before := r.run.Final.Clone()

			require.NoError(t, r.selectFinalRoles(context.Background()))

			// A nil runner store makes any save panic, so the call proves an
			// unanswered or unchanged lineup writes nothing.
			assert.Equal(t, before, *r.run.Final)
		})
	}
}

// runnerWithFinalGate builds the smallest runner selectFinalRoles needs. Its
// store is nil, so a save would panic.
func runnerWithFinalGate(pick RolePicker) *runner {
	return &runner{
		run: &Run{
			Profile: "careful",
			Gate:    &GateState{Stage: GateStageVerify},
			Final: &FinalLineup{
				Worker:    Role{Harness: "fake"},
				Reviewers: []Role{{Harness: "fake"}},
				MaxRounds: 2,
			},
		},
		opts: Options{Slug: "rate-limit-api", SelectRoles: pick},
	}
}

func TestUseRolesBuildsLaneAdapters(t *testing.T) {
	t.Parallel()
	r := &runner{
		run: &Run{ID: "run-1", Phase: 2},
		opts: Options{
			Stdout: io.Discard,
			Harness: func(string, harness.Options) (harness.Adapter, error) {
				return nameOnlyAdapter{}, nil
			},
		},
	}
	l := newRunLane(r, &gitx.Worktree{Dir: t.TempDir()}, nil)

	require.NoError(t, l.useRoles(rolesForTest()))

	assert.Equal(t, rolesForTest(), l.lineup())
	assert.Equal(t, 3, l.maxRounds())
	require.NotNil(t, l.workerAdapter())
	assert.Len(t, l.reviewerAdapters(), 1)
}

func TestUseRolesKeepsAdaptersForAnUnchangedLineup(t *testing.T) {
	t.Parallel()
	builds := 0
	r := &runner{
		run: &Run{ID: "run-1", Phase: 2},
		opts: Options{
			Stdout: io.Discard,
			Harness: func(string, harness.Options) (harness.Adapter, error) {
				builds++
				return nameOnlyAdapter{}, nil
			},
		},
	}
	l := newRunLane(r, &gitx.Worktree{Dir: t.TempDir()}, nil)

	require.NoError(t, l.useRoles(rolesForTest()))
	first := builds
	require.NoError(t, l.useRoles(rolesForTest()))
	assert.Equal(t, first, builds, "an unchanged lineup reuses its adapters")

	r.run.Phase = 3
	require.NoError(t, l.useRoles(rolesForTest()))
	assert.Greater(t, builds, first, "a new phase rebuilds the adapters under its names")
}

func TestUseRolesKeepsSessionsForAnUnchangedLineup(t *testing.T) {
	t.Parallel()
	r := &runner{
		run: &Run{ID: "run-1", Phase: 2, Sessions: map[string]string{
			"worker":     "worker-session",
			"reviewer-1": "review-session",
		}},
		opts: Options{
			Stdout: io.Discard,
			Harness: func(string, harness.Options) (harness.Adapter, error) {
				return nameOnlyAdapter{}, nil
			},
		},
	}
	l := newRunLane(r, &gitx.Worktree{Dir: t.TempDir()}, nil)
	// setup seeds the lineup that owns the saved sessions.
	l.roles = rolesForTest()
	require.NoError(t, l.useRoles(rolesForTest()))

	require.NoError(t, l.useRoles(rolesForTest()))
	assert.Len(t, l.cur().Sessions, 2, "an unchanged lineup keeps its conversations")

	changed := rolesForTest()
	changed.Worker = Role{Harness: "opencode", Tier: "mid"}
	require.NoError(t, l.useRoles(changed))
	assert.Empty(t, l.cur().Sessions, "a changed lineup cannot reuse the old conversations")
}

func TestApplyRunRolesNewRunUsesPickedLineup(t *testing.T) {
	t.Parallel()
	picked := rolesForTest()
	picked.Worker = Role{Harness: "opencode", Tier: "mid"}
	r := &runner{
		run: &Run{Profile: "careful", Sessions: map[string]string{}},
		opts: Options{
			Roles:  &picked,
			Stdout: io.Discard,
			Harness: func(string, harness.Options) (harness.Adapter, error) {
				return nameOnlyAdapter{}, nil
			},
		},
	}
	r.seq = newRunLane(r, &gitx.Worktree{Dir: t.TempDir()}, nil)
	r.seq.roles = rolesForTest()

	require.NoError(t, r.applyRunRoles())

	assert.Equal(t, picked, r.lane().lineup())
	require.NotNil(t, r.run.Roles)
	assert.Equal(t, picked, *r.run.Roles)
}

// lockObserver locks the run's save mutex while it receives an event. If an
// event were sent under that lock, the run would deadlock.
type lockObserver struct {
	runner *runner
	runID  string
	kinds  []EventKind
}

// Observe proves the runner is not holding r.mu when it sends the event.
func (o *lockObserver) Observe(event Event) {
	o.runner.mu.Lock()
	o.runID = o.runner.run.ID
	o.runner.mu.Unlock()
	o.kinds = append(o.kinds, event.Kind)
}

// TestSavesEmitOutsideRunLock drives every saving path and proves no event is
// sent while the run lock is held. The timeout catches a save that emits under
// r.mu, because the observer would block on that same lock.
func TestSavesEmitOutsideRunLock(t *testing.T) {
	t.Parallel()
	runs := NewStore(t.TempDir())
	run, err := runs.New("rate-limit-api", "careful", time.Now())
	require.NoError(t, err)
	observer := &lockObserver{}
	r := &runner{
		opts: Options{Observer: observer, Now: time.Now},
		run:  run,
		runs: runs,
	}
	observer.runner = r
	r.seq = newRunLane(r, nil, nil)

	save := func(name string, fn func() error) {
		t.Helper()
		done := make(chan error, 1)
		go func() { done <- fn() }()
		select {
		case err := <-done:
			require.NoError(t, err)
		case <-time.After(5 * time.Second):
			t.Fatalf("%s sent an event while r.mu was held", name)
		}
	}

	save("save", r.save)
	save("saveWith", func() error {
		return r.runRecorder().SaveWith(func(cur *Cursor) {
			cur.Step = StepVerify
		})
	})
	save("updateChecks", func() error {
		rows := []CheckState{{Name: "one", State: CheckQueued}}
		return r.seq.updateChecks(&rows, func([]CheckState) []CheckState {
			return rows
		})
	})
	r.run.Group = &GroupState{Lanes: []LaneState{{}}}
	group := newRecorder(r, &groupProgress{r: r, index: 0, state: &r.run.Group.Lanes[0]}, 1,
		func() limits { return limits{} })
	save("group save", group.Save)

	assert.Contains(t, observer.kinds, EventState)
	assert.Contains(t, observer.kinds, EventCheck)
	assert.Equal(t, run.ID, observer.runID)
}

func TestClearHerdrSessionsOnResume(t *testing.T) {
	t.Parallel()
	sessions := func() map[string]string {
		return map[string]string{
			"worker":        "w",
			"reviewer-1-p2": "r",
			"integrator":    "keep",
		}
	}
	review := func() *ReviewState {
		return &ReviewState{
			Rounds:   2,
			Reviewed: "tree-1",
			Findings: []GateFinding{{Category: "Tests", Text: "[Tests] add a resume case"}},
			Verdicts: []string{"review-t1-a1-1.md"},
		}
	}
	followUps := func() []GateFinding {
		return []GateFinding{{Category: "Naming/Comments", Text: "[Naming/Comments] rename it"}}
	}
	newRunner := func(runnerKind string) *runner {
		r := &runner{run: &Run{
			Sessions:  sessions(),
			Review:    review(),
			FollowUps: followUps(),
			Group: &GroupState{Lanes: []LaneState{{
				Sessions:  sessions(),
				Review:    review(),
				FollowUps: followUps(),
			}}},
		}}
		r.opts.Config.Implement.Runner = runnerKind
		return r
	}

	herdr := newRunner(config.RunnerHerdr)
	herdr.clearHerdrSessions()
	want := map[string]string{"integrator": "keep"}
	assert.Equal(t, want, herdr.run.Sessions, "worker and reviewer tokens are dropped")
	assert.Equal(t, want, herdr.run.Group.Lanes[0].Sessions, "group lanes drop them too")
	assert.Equal(t, review(), herdr.run.Review, "a lost session keeps its saved review history")
	assert.Equal(t, followUps(), herdr.run.FollowUps)
	assert.Equal(t, review(), herdr.run.Group.Lanes[0].Review)
	assert.Equal(t, followUps(), herdr.run.Group.Lanes[0].FollowUps)

	headless := newRunner(config.RunnerHeadless)
	headless.clearHerdrSessions()
	assert.Equal(t, sessions(), headless.run.Sessions, "headless keeps real harness sessions")
	assert.Equal(t, sessions(), headless.run.Group.Lanes[0].Sessions)
}

// TestCloneLaneStateCopiesReviewAndFollowUps pins that a saved lane snapshot
// never shares the review slices with the live lane.
func TestCloneLaneStateCopiesReviewAndFollowUps(t *testing.T) {
	t.Parallel()

	saved := LaneState{
		Review: &ReviewState{
			Rounds:   1,
			Reviewed: "tree-1",
			Findings: []GateFinding{{Category: "Tests", Text: "[Tests] one"}},
			Verdicts: []string{"review-1.md"},
		},
		FollowUps: []GateFinding{{Category: "Tests", Text: "[Tests] follow"}},
	}
	cloned := cloneLaneState(saved)
	require.NotNil(t, cloned.Review)
	assert.Equal(t, saved.Review, cloned.Review)
	assert.Equal(t, saved.FollowUps, cloned.FollowUps)

	cloned.Review.Findings[0].Text = "changed"
	cloned.Review.Verdicts[0] = "changed.md"
	cloned.FollowUps[0].Text = "changed"
	assert.Equal(t, "[Tests] one", saved.Review.Findings[0].Text)
	assert.Equal(t, "review-1.md", saved.Review.Verdicts[0])
	assert.Equal(t, "[Tests] follow", saved.FollowUps[0].Text)
	assert.Nil(t, cloneLaneState(LaneState{}).Review, "a lane with no review stays nil")
}

func TestSnapshotRunMetadata(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	proposal := &change.Proposal{
		Meta: change.Meta{
			Slug:    "rate-limit-api",
			Tickets: []string{"jira:PLAT-123", "linear:ENG-2"},
		},
		Body: "# Rate limit the API\n\n## Context\n\nPrevent starvation.\n",
	}

	cfg := config.Config{
		Docs: config.DocsConfig{
			Root:  "docs",
			Types: map[string]config.DocType{"decision": {Dir: "decisions"}},
		},
	}
	r := &runner{
		run:  &Run{Slug: "rate-limit-api"},
		opts: Options{ProjectDir: dir, Slug: "rate-limit-api"},
	}
	r.snapshotRunMetadata(cfg, proposal)
	assert.Equal(t, "Rate limit the API", r.run.Title)
	assert.Equal(t, "docs/decisions/rate-limit-api.md", r.run.ADRPath)
	assert.Equal(t, []string{"jira:PLAT-123", "linear:ENG-2"}, r.run.Tickets)

	// Custom decision dir is respected.
	customCfg := config.Config{
		Docs: config.DocsConfig{
			Root:  "documentation",
			Types: map[string]config.DocType{"decision": {Dir: "adr"}},
		},
	}
	customRunner := &runner{
		run:  &Run{Slug: "rate-limit-api"},
		opts: Options{ProjectDir: dir, Slug: "rate-limit-api"},
	}
	customRunner.snapshotRunMetadata(customCfg, proposal)
	assert.Equal(t, "documentation/adr/rate-limit-api.md", customRunner.run.ADRPath)

	// A declared area predicts its folder.
	areaCfg := config.Config{
		Docs: config.DocsConfig{
			Root:  "docs",
			Types: map[string]config.DocType{"decision": {Dir: "decisions"}},
			Areas: map[string]config.Area{"docs": {Summary: "Living docs."}},
		},
	}
	areaProposal := *proposal
	areaProposal.Meta.Area = "docs"
	areaRunner := &runner{
		run:  &Run{Slug: "rate-limit-api"},
		opts: Options{ProjectDir: dir, Slug: "rate-limit-api"},
	}
	areaRunner.snapshotRunMetadata(areaCfg, &areaProposal)
	assert.Equal(t, "docs/decisions/docs/rate-limit-api.md", areaRunner.run.ADRPath)

	// Disabled decision doc type leaves ADRPath empty.
	noDecisionCfg := config.Config{
		Docs: config.DocsConfig{
			Root:  "docs",
			Types: map[string]config.DocType{},
		},
	}
	noDecisionRunner := &runner{
		run:  &Run{Slug: "rate-limit-api"},
		opts: Options{ProjectDir: dir, Slug: "rate-limit-api"},
	}
	noDecisionRunner.snapshotRunMetadata(noDecisionCfg, proposal)
	assert.Empty(t, noDecisionRunner.run.ADRPath)

	// Existing fields are preserved on resume, while empty ones are backfilled.
	resumed := &runner{
		run: &Run{
			Slug:  "rate-limit-api",
			Title: "Already snapshotted title",
		},
		opts: Options{ProjectDir: dir, Slug: "rate-limit-api"},
	}
	resumed.snapshotRunMetadata(cfg, proposal)
	assert.Equal(t, "Already snapshotted title", resumed.run.Title)
	assert.Equal(t, "docs/decisions/rate-limit-api.md", resumed.run.ADRPath)
	assert.Equal(t, []string{"jira:PLAT-123", "linear:ENG-2"}, resumed.run.Tickets)
}

func TestLaneCommitSummary(t *testing.T) {
	t.Parallel()
	phase := change.Phase{Number: 2, Name: "Phase 2: API"}

	// Empty lane checkpoints fall back to the cleaned phase name with an empty body.
	subject, body := laneCommitSummary(phase, nil)
	assert.Equal(t, "API", subject)
	assert.Empty(t, body)

	// Populated checkpoints become a concise bullet list of subjects and why lines.
	subject, body = laneCommitSummary(phase, []Checkpoint{
		{
			Message:       "Add rate limit middleware",
			CommitSubject: "Add rate limit middleware",
			CommitBody:    "Rejects bursty callers before hitting storage. Also logs quota hits.",
		},
		{
			Message: "Add `metrics` counter.",
		},
	})
	assert.Equal(t, "API", subject)
	assert.Equal(t,
		"- Add rate limit middleware: Rejects bursty callers before hitting storage.\n- Add metrics counter",
		body,
	)
}
