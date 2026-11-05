package orchestrate

import (
	"context"
	"io"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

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
func runnerForRoles(saved, planRoles *Roles) *runner {
	plan := &ResumePlan{Roles: *saved}
	if planRoles != nil {
		plan.Roles = *planRoles
	}
	return &runner{
		roles: Roles{
			Worker:    Role{Harness: "claude", Tier: "mid"},
			MaxRounds: 3,
		},
		run: &Run{
			Profile: "careful",
			Roles:   saved,
			Sessions: map[string]string{
				"worker":     "worker-session",
				"reviewer-1": "review-session",
			},
		},
		opts: Options{Plan: plan},
	}
}

func TestApplyRunRolesResumeKeepsSavedLineup(t *testing.T) {
	t.Parallel()
	saved := rolesForTest()
	r := runnerForRoles(&saved, nil)

	require.NoError(t, r.applyRunRoles())

	assert.Equal(t, saved, r.roles)
	assert.Len(t, r.run.Sessions, 2, "an unchanged lineup keeps the pending conversations")
}

func TestApplyRunRolesResumeEqualPickedKeepsSessions(t *testing.T) {
	t.Parallel()
	saved := rolesForTest()
	picked := rolesForTest()
	r := runnerForRoles(&saved, &picked)

	require.NoError(t, r.applyRunRoles())

	assert.Equal(t, saved, r.roles)
	assert.Len(t, r.run.Sessions, 2)
}

func TestApplyRunRolesResumeSameAgentsKeepsSavedBudget(t *testing.T) {
	t.Parallel()
	saved := rolesForTest()
	picked := rolesForTest()
	picked.MaxRounds = 5
	r := runnerForRoles(&saved, &picked)

	require.NoError(t, r.applyRunRoles())

	assert.Equal(t, 3, r.roles.MaxRounds, "the saved run keeps its own budget")
	assert.Len(t, r.run.Sessions, 2)
}

func TestApplyRunRolesResumeChangedLineupStartsFresh(t *testing.T) {
	t.Parallel()
	saved := rolesForTest()
	picked := Roles{
		Worker:    Role{Harness: "opencode", Tier: "mid"},
		Reviewers: []Role{{Harness: "claude", Tier: "top"}},
		MaxRounds: 5,
	}
	r := runnerForRoles(&saved, &picked)

	require.NoError(t, r.applyRunRoles())

	assert.Equal(t, picked, r.roles, "the plan's lineup runs as given")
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
		r:          r,
		state:      &LaneState{Phase: 2, Task: 1, Round: 1},
		groupIndex: 1,
	}
	group.observe(EventProgress, nil)

	sequential := &lane{r: r, groupIndex: -1}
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
}

func TestAgentRoleAdvancesWithPhase(t *testing.T) {
	t.Parallel()
	r := &runner{run: &Run{Phase: 1}}

	assert.Equal(t, "worker-p1", r.agentRole("worker"))
	assert.Equal(t, "reviewer-1-p1", r.agentRole("reviewer-1"))

	r.run.Phase = 2

	assert.Equal(t, "worker-p2", r.agentRole("worker"), "a new phase gets a new agent name")
	assert.Equal(t, "reviewer-2-p2", r.agentRole("reviewer-2"))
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

func TestResolveAdaptersNamesRolesByPhase(t *testing.T) {
	t.Parallel()
	var named []string
	r := &runner{
		roles: rolesForTest(),
		run:   &Run{ID: "run-1", Phase: 2},
		opts: Options{
			Stdout: io.Discard,
			Harness: func(string, harness.Options) (harness.Adapter, error) {
				return nameOnlyAdapter{}, nil
			},
		},
	}

	err := r.resolveAdaptersWith(r.opts.Config, func(role string) string {
		name := r.agentRole(role)
		named = append(named, name)
		return name
	})
	require.NoError(t, err)

	assert.Equal(t, []string{"worker-p2", "reviewer-1-p2"}, named)
	assert.Len(t, r.reviewers, 1)
}

func TestApplyRunRolesNewRunUsesPickedLineup(t *testing.T) {
	t.Parallel()
	picked := rolesForTest()
	picked.Worker = Role{Harness: "opencode", Tier: "mid"}
	r := &runner{
		roles: rolesForTest(),
		run:   &Run{Profile: "careful", Sessions: map[string]string{}},
		opts:  Options{Roles: &picked},
	}

	require.NoError(t, r.applyRunRoles())

	assert.Equal(t, picked, r.roles)
	require.NotNil(t, r.run.Roles)
	assert.Equal(t, picked, *r.run.Roles)
}

// lockObserver locks the run's save mutex while it receives an event. If a
// state trigger were sent under that lock, the run would deadlock.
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

func TestSaveEmitsStateOutsideRunLock(t *testing.T) {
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

	save := func(name string, fn func() error) {
		t.Helper()
		done := make(chan error, 1)
		go func() { done <- fn() }()
		select {
		case err := <-done:
			require.NoError(t, err)
		case <-time.After(5 * time.Second):
			t.Fatalf("%s sent EventState while r.mu was held", name)
		}
	}

	save("save", r.save)

	r.run.Group = &GroupState{Lanes: []LaneState{{}}}
	l := &lane{r: r, state: &LaneState{}, groupIndex: 0}
	save("saveLane", func() error { return r.saveLane(l) })

	assert.Equal(t, []EventKind{EventState, EventState}, observer.kinds)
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
	newRunner := func(runnerKind string) *runner {
		r := &runner{run: &Run{
			Sessions: sessions(),
			Group:    &GroupState{Lanes: []LaneState{{Sessions: sessions()}}},
		}}
		r.opts.Config.Implement.Runner = runnerKind
		return r
	}

	herdr := newRunner(config.RunnerHerdr)
	herdr.clearHerdrSessions()
	want := map[string]string{"integrator": "keep"}
	assert.Equal(t, want, herdr.run.Sessions, "worker and reviewer tokens are dropped")
	assert.Equal(t, want, herdr.run.Group.Lanes[0].Sessions, "group lanes drop them too")

	headless := newRunner(config.RunnerHeadless)
	headless.clearHerdrSessions()
	assert.Equal(t, sessions(), headless.run.Sessions, "headless keeps real harness sessions")
	assert.Equal(t, sessions(), headless.run.Group.Lanes[0].Sessions)
}
