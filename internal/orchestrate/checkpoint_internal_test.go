package orchestrate

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/closing"
	"github.com/kalverra/good-vibes/internal/gitx"
)

// recordingLaneStore counts commits and can fail one, so a test sees whether a
// kind commits without writing a real branch.
type recordingLaneStore struct {
	laneStore
	commits   int
	commitErr error
}

func (s *recordingLaneStore) commit() error {
	s.commits++
	if s.commitErr != nil {
		return s.commitErr
	}
	return s.laneStore.commit()
}

// checkpointFixture is a lane over a temp git repo, with a base branch and a
// clock the test can pin.
type checkpointFixture struct {
	l     *lane
	store *recordingLaneStore
	dir   string
	head  string
}

// newCheckpointFixture builds a run lane or a group lane on a real repo.
func newCheckpointFixture(t *testing.T, group bool, phase change.Phase) *checkpointFixture {
	t.Helper()
	l, dir := newRoundProgressLane(t)
	now := time.Unix(1_700_000_000, 0).UTC()
	l.r.opts.Now = func() time.Time { return now }
	head := checkpointGit(t, dir, "rev-parse", "HEAD")
	branch := checkpointGit(t, dir, "rev-parse", "--abbrev-ref", "HEAD")
	l.r.repo = gitx.New(dir)
	l.r.run.Base = head
	l.r.run.BaseBranch = branch
	l.r.run.Phase = phase.Number

	if group {
		l.r.run.Group = &GroupState{
			Name:  "group",
			Base:  head,
			Lanes: []LaneState{{Phase: phase.Number}},
		}
		store := &recordingLaneStore{laneStore: &groupProgress{
			r:     l.r,
			index: 0,
			state: &l.r.run.Group.Lanes[0],
		}}
		l.store = store
		l.scope = laneScope{number: 1, tag: fmt.Sprintf("p%d", phase.Number)}
		return &checkpointFixture{l: l, store: store, dir: dir, head: head}
	}
	store := &recordingLaneStore{laneStore: &runProgress{r: l.r}}
	l.store = store
	return &checkpointFixture{l: l, store: store, dir: dir, head: head}
}

// checkpointGit runs one git command in the fixture repo and trims the output.
func checkpointGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	//nolint:gosec // test helper with fixed arguments
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = dir
	output, err := cmd.CombinedOutput()
	require.NoError(t, err, string(output))
	return strings.TrimSpace(string(output))
}

// writeCheckpointNote writes a worker note with a commit subject and body.
func writeCheckpointNote(t *testing.T, path string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
	body := "## Commit\n\nDo the thing\n\nThe body.\n"
	require.NoError(t, os.WriteFile(path, []byte(body), 0o600))
}

// TestRecordCloseClearsStep pins that the record autoClose saves after the
// close checkpoint carries no step. The close-out turn leaves the step at
// closeout, and finish clears it later, so a record saved in between kept a
// stale step that the feed showed.
func TestRecordCloseClearsStep(t *testing.T) {
	t.Parallel()

	phase := change.Phase{Number: 1, Name: "Build", Tasks: []change.Task{{Text: "Build it"}}}
	todo := &change.Todo{Phases: []change.Phase{phase}}
	f := newCheckpointFixture(t, false, phase)
	l := f.l
	l.r.seq = l
	l.r.worktree = l.worktree
	writeCheckpointNote(t, l.taskNotePath(1))
	_, err := l.checkpoint(checkpointWrite{Kind: kindTask, Phase: phase, Task: 1, Text: "Build it"})
	require.NoError(t, err)

	l.setStep(StepCloseout)
	require.NoError(t, l.r.recordClose(closing.Result{
		CommitSubject: "Close rate-limit-api into ADR",
		CommitBody:    "The body.",
	}, todo))
	require.NoError(t, l.r.save())

	saved, err := l.r.runs.Load(l.r.run.ID)
	require.NoError(t, err)
	assert.Empty(t, saved.Step, "the record saved after auto-close has no step")
	require.NotEmpty(t, saved.Checkpoints)
	assert.True(t, saved.Checkpoints[len(saved.Checkpoints)-1].Close)
}

// TestLaneCheckpointHandoffRefreshesForecast pins that a handoff re-snapshot
// recomputes the forecast. The re-snapshot makes a new newest tree, so a saved
// forecast that still pointed at the old tree would describe a tree that is gone.
func TestLaneCheckpointHandoffRefreshesForecast(t *testing.T) {
	t.Parallel()

	phase := change.Phase{Number: 1, Name: "Build"}
	f := newCheckpointFixture(t, false, phase)
	l := f.l
	writeCheckpointNote(t, l.taskNotePath(1))
	task, err := l.checkpoint(checkpointWrite{
		Kind:  kindTask,
		Phase: phase,
		Task:  1,
		Text:  "Write the checkpoint",
	})
	require.NoError(t, err)

	l.r.run.Forecast = &Forecast{BaseTip: "stale"}
	l.setStep(StepHandoff)
	// The real flow assembles the phase handoff file before the re-snapshot.
	require.NoError(t, os.WriteFile(filepath.Join(f.dir, "handoff.txt"), []byte("handoff\n"), 0o600))

	handoff, err := l.checkpoint(checkpointWrite{Kind: kindHandoff, Phase: phase})
	require.NoError(t, err)

	require.NotNil(t, l.r.run.Forecast, "a handoff re-snapshot refreshes the forecast")
	assert.Equal(t, f.head, l.r.run.Forecast.BaseTip)
	assert.Equal(t, "2023-11-14T22:13:20Z", l.r.run.Forecast.At)
	assert.Equal(t, task.Ref, handoff.Ref, "a handoff keeps the last checkpoint's ref")
	assert.NotEqual(t, task.Commit, handoff.Commit, "the ref moves to the handoff tree")
	assert.Empty(t, l.cur().Step, "a handoff clears the step")
}

func TestLaneCheckpointLaneWriters(t *testing.T) {
	t.Parallel()

	phase := change.Phase{Number: 1, Name: "Build"}
	cases := []struct {
		name         string
		group        bool
		kind         checkpointKind
		round        int
		task         int
		text         string
		notePath     func(l *lane) string
		wantName     string
		wantRef      string
		wantTask     int
		wantMessage  string
		failSnapshot bool
	}{
		{
			name:        "task on the run lane",
			kind:        kindTask,
			task:        1,
			text:        "Write the checkpoint",
			notePath:    func(l *lane) string { return l.taskNotePath(1) },
			wantName:    "task-1",
			wantRef:     "refs/good-vibes/test-slug/task-1",
			wantTask:    1,
			wantMessage: "Write the checkpoint",
		},
		{
			name:        "task on a group lane",
			group:       true,
			kind:        kindTask,
			task:        1,
			text:        "Write the checkpoint",
			notePath:    func(l *lane) string { return l.taskNotePath(1) },
			wantName:    "task-1",
			wantRef:     "refs/good-vibes/test-slug/p1/task-1",
			wantTask:    1,
			wantMessage: "Write the checkpoint",
		},
		{
			name:        "phase fix",
			kind:        kindPhaseFix,
			round:       2,
			notePath:    func(l *lane) string { return l.phaseFixNotePath(1) },
			wantName:    "phase-1-review-2",
			wantRef:     "refs/good-vibes/test-slug/phase-1-review-2",
			wantTask:    0,
			wantMessage: "Fix phase 1 review findings: Build",
		},
		{
			name:         "snapshot failure leaves the record and step",
			kind:         kindTask,
			task:         1,
			text:         "Write the checkpoint",
			notePath:     func(l *lane) string { return l.taskNotePath(1) },
			failSnapshot: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := newCheckpointFixture(t, tc.group, phase)
			l := f.l
			l.cur().Round = tc.round
			l.setStep(StepTask)
			l.beginTask()
			l.cur().InFlight.InputTokens = 7
			writeCheckpointNote(t, tc.notePath(l))
			if tc.failSnapshot {
				l.worktree = &gitx.Worktree{Dir: t.TempDir()}
			}

			checkpoint, err := l.checkpoint(checkpointWrite{
				Kind:  tc.kind,
				Phase: phase,
				Task:  tc.task,
				Text:  tc.text,
			})

			if tc.failSnapshot {
				require.Error(t, err)
				assert.Contains(t, err.Error(), "checkpoint task-1")
				assert.Empty(t, l.cur().Checkpoints, "a failed snapshot writes no record")
				assert.Equal(t, StepTask, l.cur().Step, "a failed snapshot leaves the step")
				assert.NotNil(t, l.cur().InFlight, "a failed snapshot leaves the window open")
				assert.Zero(t, f.store.commits)
				assert.Nil(t, l.r.run.Forecast)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, tc.wantName, checkpoint.Name)
			assert.Equal(t, tc.wantRef, checkpoint.Ref)
			assert.NotEmpty(t, checkpoint.Commit)
			assert.NotEmpty(t, checkpoint.Tree)
			assert.Equal(t, phase.Number, checkpoint.Phase)
			assert.Equal(t, phase.Name, checkpoint.PhaseName)
			assert.Equal(t, tc.wantTask, checkpoint.Task)
			assert.False(t, checkpoint.Final)
			assert.False(t, checkpoint.Close)
			assert.Equal(t, tc.wantMessage, checkpoint.Message)
			assert.Equal(t, "Do the thing", checkpoint.CommitSubject)
			assert.Equal(t, "The body.", checkpoint.CommitBody)
			assert.Equal(t, "2023-11-14T22:13:20Z", checkpoint.At)
			assert.Equal(t, 7, checkpoint.Usage.InputTokens, "the closed window's usage lands on the record")
			assert.Nil(t, l.cur().InFlight)
			assert.Empty(t, l.cur().Step, "every kind clears the step")
			assert.Equal(t, 1, f.store.commits, "task and phase fix commit at once")

			hash, ok, refErr := l.r.repo.RefHash(checkpoint.Ref)
			require.NoError(t, refErr)
			require.True(t, ok, "the checkpoint ref exists")
			assert.Equal(t, checkpoint.Commit, hash, "the ref points at the returned commit")

			require.NotNil(t, l.r.run.Forecast, "the write refreshes the forecast")
			assert.Equal(t, f.head, l.r.run.Forecast.BaseTip)

			checkpoints := l.cur().Checkpoints
			require.Len(t, checkpoints, 1)
			assert.Equal(t, checkpoint, checkpoints[0])
		})
	}
}

// TestLaneCheckpointRunnerKinds pins the ref, message, note, usage, forecast,
// and commit behavior of the kinds the runner writes.
func TestLaneCheckpointRunnerKinds(t *testing.T) {
	t.Parallel()

	phases := []change.Phase{
		{Number: 1, Name: "Plan", Tasks: []change.Task{{Text: "Plan it"}}},
		{Number: 2, Name: "Build", Tasks: []change.Task{{Text: "Build it"}, {Text: "Test it"}}},
	}
	todo := &change.Todo{Phases: phases}
	phase := phases[1]

	cases := []struct {
		name         string
		write        checkpointWrite
		notePath     func(l *lane) string
		wantName     string
		wantRef      string
		wantPhase    int
		wantPhaseNm  string
		wantTask     int
		wantMessage  string
		wantSubject  string
		wantBody     string
		wantUsage    Usage
		wantForecast bool
		wantCommits  int
		wantFinal    bool
		wantClose    bool
	}{
		{
			name: "landing",
			write: checkpointWrite{
				Kind:    kindLanding,
				Phase:   phase,
				Todo:    todo,
				Subject: "Phase 2: Build",
				Body:    "- Build it",
				Usage:   Usage{InputTokens: 11},
			},
			wantName:     "phase-2",
			wantRef:      "refs/good-vibes/test-slug/phase-2",
			wantPhase:    2,
			wantPhaseNm:  "Build",
			wantTask:     3,
			wantMessage:  "Phase 2: Build",
			wantSubject:  "Phase 2: Build",
			wantBody:     "- Build it",
			wantUsage:    Usage{InputTokens: 11},
			wantForecast: true,
			wantCommits:  0,
		},
		{
			name: "integration",
			write: checkpointWrite{
				Kind:  kindIntegration,
				Phase: phase,
				Todo:  todo,
				Group: "team",
				Usage: Usage{InputTokens: 12},
			},
			notePath:     func(l *lane) string { return l.integrateNotePath("team") },
			wantName:     "integrate-team",
			wantRef:      "refs/good-vibes/test-slug/integrate-team",
			wantPhase:    2,
			wantPhaseNm:  "Build",
			wantTask:     3,
			wantMessage:  `Integrate group "team"`,
			wantSubject:  "Do the thing",
			wantBody:     "The body.",
			wantUsage:    Usage{InputTokens: 12},
			wantForecast: true,
			wantCommits:  0,
		},
		{
			name: "sync",
			write: checkpointWrite{
				Kind:   kindSync,
				Todo:   todo,
				Target: "0123456789abcdef",
				Usage:  Usage{InputTokens: 13},
			},
			notePath:     func(l *lane) string { return l.integrateNotePath(syncNoteKey) },
			wantName:     "sync",
			wantRef:      "refs/good-vibes/test-slug/sync-0123456",
			wantPhase:    2,
			wantPhaseNm:  "Build",
			wantTask:     0,
			wantSubject:  "Do the thing",
			wantBody:     "The body.",
			wantUsage:    Usage{InputTokens: 13},
			wantForecast: false,
			wantCommits:  0,
		},
		{
			name: "final",
			write: checkpointWrite{
				Kind:  kindFinal,
				Todo:  todo,
				Usage: Usage{InputTokens: 14},
			},
			notePath:     func(l *lane) string { return l.finalFixNotePath() },
			wantName:     "final",
			wantRef:      "refs/good-vibes/test-slug/final",
			wantPhase:    2,
			wantPhaseNm:  "Build",
			wantTask:     0,
			wantMessage:  "Final gate fixes",
			wantSubject:  "Do the thing",
			wantBody:     "The body.",
			wantUsage:    Usage{InputTokens: 14},
			wantForecast: true,
			wantCommits:  1,
			wantFinal:    true,
		},
		{
			name: "close",
			write: checkpointWrite{
				Kind:    kindClose,
				Todo:    todo,
				Text:    "Close rate-limit-api into ADR",
				Subject: "Close rate-limit-api into ADR",
				Body:    "The body.",
			},
			wantName:     "close",
			wantRef:      "refs/good-vibes/test-slug/close",
			wantPhase:    2,
			wantPhaseNm:  "Build",
			wantTask:     0,
			wantMessage:  "Close rate-limit-api into ADR",
			wantSubject:  "Close rate-limit-api into ADR",
			wantBody:     "The body.",
			wantForecast: true,
			wantCommits:  1,
			wantClose:    true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := newCheckpointFixture(t, false, phase)
			l := f.l
			l.setStep(StepTask)
			l.r.run.Forecast = &Forecast{BaseTip: "stale"}
			if tc.notePath != nil {
				writeCheckpointNote(t, tc.notePath(l))
			}

			checkpoint, err := l.checkpoint(tc.write)
			require.NoError(t, err)

			assert.Equal(t, tc.wantName, checkpoint.Name)
			assert.Equal(t, tc.wantRef, checkpoint.Ref)
			assert.NotEmpty(t, checkpoint.Commit)
			assert.NotEmpty(t, checkpoint.Tree)
			assert.Equal(t, tc.wantPhase, checkpoint.Phase)
			assert.Equal(t, tc.wantPhaseNm, checkpoint.PhaseName)
			assert.Equal(t, tc.wantTask, checkpoint.Task)
			assert.Equal(t, tc.wantFinal, checkpoint.Final)
			assert.Equal(t, tc.wantClose, checkpoint.Close)
			wantMessage := tc.wantMessage
			if tc.write.Kind == kindSync {
				wantMessage = fmt.Sprintf("Sync with %s at 0123456", l.r.run.BaseBranch)
			}
			assert.Equal(t, wantMessage, checkpoint.Message)
			assert.Equal(t, tc.wantSubject, checkpoint.CommitSubject)
			assert.Equal(t, tc.wantBody, checkpoint.CommitBody)
			assert.Equal(t, tc.wantUsage, checkpoint.Usage)
			assert.Equal(t, "2023-11-14T22:13:20Z", checkpoint.At)
			assert.Empty(t, l.cur().Step, "every kind clears the step")
			assert.Equal(t, tc.wantCommits, f.store.commits)

			if tc.wantForecast {
				require.NotNil(t, l.r.run.Forecast, "the write refreshes the forecast")
				assert.Equal(t, f.head, l.r.run.Forecast.BaseTip)
			} else {
				require.NotNil(t, l.r.run.Forecast)
				assert.Equal(t, "stale", l.r.run.Forecast.BaseTip,
					"a sync leaves the forecast alone")
			}

			hash, ok, refErr := l.r.repo.RefHash(checkpoint.Ref)
			require.NoError(t, refErr)
			require.True(t, ok, "the checkpoint ref exists")
			assert.Equal(t, checkpoint.Commit, hash, "the ref points at the returned commit")

			checkpoints := l.cur().Checkpoints
			require.Len(t, checkpoints, 1)
			assert.Equal(t, checkpoint, checkpoints[0])
		})
	}
}

// TestLaneCheckpointCommitFailureRows pins which kinds keep their record when
// the commit fails. Close drops it because Plan.Apply resets the worktree; a
// task keeps it because its tree stays.
func TestLaneCheckpointCommitFailureRows(t *testing.T) {
	t.Parallel()

	phase := change.Phase{Number: 1, Name: "Build", Tasks: []change.Task{{Text: "Build it"}}}
	todo := &change.Todo{Phases: []change.Phase{phase}}
	cases := []struct {
		name        string
		write       checkpointWrite
		notePath    func(l *lane) string
		wantRecords int
	}{
		{
			name: "close drops its record",
			write: checkpointWrite{
				Kind:    kindClose,
				Todo:    todo,
				Text:    "Close rate-limit-api into ADR",
				Subject: "Close rate-limit-api into ADR",
				Body:    "The body.",
			},
			wantRecords: 0,
		},
		{
			name: "task keeps its record",
			write: checkpointWrite{
				Kind:  kindTask,
				Phase: phase,
				Task:  1,
				Text:  "Build it",
			},
			notePath:    func(l *lane) string { return l.taskNotePath(1) },
			wantRecords: 1,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := newCheckpointFixture(t, false, phase)
			l := f.l
			l.setStep(StepTask)
			if tc.notePath != nil {
				writeCheckpointNote(t, tc.notePath(l))
			}
			f.store.commitErr = errors.New("commit failed")

			_, err := l.checkpoint(tc.write)
			require.Error(t, err)
			assert.Equal(t, 1, f.store.commits)
			assert.Empty(t, l.cur().Step, "the snapshot succeeded before the commit failed")
			require.Len(t, l.cur().Checkpoints, tc.wantRecords)
			if tc.wantRecords > 0 {
				assert.Equal(t, "task-1", l.cur().Checkpoints[0].Name)
			}
		})
	}
}

// TestLaneCheckpointEmptySummaryWritesNothing pins that a summary with no
// checkpoint to replace returns the zero record and leaves everything alone.
func TestLaneCheckpointEmptySummaryWritesNothing(t *testing.T) {
	t.Parallel()

	f := newCheckpointFixture(t, false, change.Phase{Number: 1, Name: "Build"})
	l := f.l
	l.r.run.Forecast = &Forecast{BaseTip: "stale"}
	l.setStep(StepCloseout)

	checkpoint, err := l.checkpoint(checkpointWrite{Kind: kindSummary})
	require.NoError(t, err)
	assert.Zero(t, checkpoint)
	assert.Empty(t, l.cur().Checkpoints)
	assert.Equal(t, StepCloseout, l.cur().Step, "an empty summary writes nothing")
	assert.Zero(t, f.store.commits)
	require.NotNil(t, l.r.run.Forecast)
	assert.Equal(t, "stale", l.r.run.Forecast.BaseTip, "an empty summary leaves the forecast alone")
}

// TestLaneCheckpointHandoffOnAnotherPhaseWritesNothing pins that a handoff for
// a phase other than the last checkpoint's phase is a no-op. A phase's handoff
// must never fold into another phase's checkpoint.
func TestLaneCheckpointHandoffOnAnotherPhaseWritesNothing(t *testing.T) {
	t.Parallel()

	phase := change.Phase{Number: 1, Name: "Build"}
	f := newCheckpointFixture(t, false, phase)
	l := f.l
	writeCheckpointNote(t, l.taskNotePath(1))
	task, err := l.checkpoint(checkpointWrite{
		Kind:  kindTask,
		Phase: phase,
		Task:  1,
		Text:  "Build it",
	})
	require.NoError(t, err)
	commits := f.store.commits

	l.r.run.Forecast = &Forecast{BaseTip: "stale"}
	l.setStep(StepHandoff)

	checkpoint, err := l.checkpoint(checkpointWrite{
		Kind:  kindHandoff,
		Phase: change.Phase{Number: 2, Name: "Ship"},
	})
	require.NoError(t, err)
	assert.Zero(t, checkpoint, "a handoff on another phase writes nothing")
	require.Len(t, l.cur().Checkpoints, 1)
	assert.Equal(t, task, l.cur().Checkpoints[0], "the last record and its commit stay")
	assert.Equal(t, StepHandoff, l.cur().Step, "a rejected handoff leaves the step")
	assert.Equal(t, commits, f.store.commits, "a rejected handoff commits nothing")
	require.NotNil(t, l.r.run.Forecast)
	assert.Equal(t, "stale", l.r.run.Forecast.BaseTip, "a rejected handoff leaves the forecast alone")
}

// TestLaneCheckpointSummaryRefreshesForecast pins that a summary re-snapshot
// moves the last checkpoint's tree and refreshes the forecast, keeping the
// record's ref and usage.
func TestLaneCheckpointSummaryRefreshesForecast(t *testing.T) {
	t.Parallel()

	phase := change.Phase{Number: 1, Name: "Build"}
	f := newCheckpointFixture(t, false, phase)
	l := f.l
	writeCheckpointNote(t, l.taskNotePath(1))
	l.beginTask()
	l.cur().InFlight.InputTokens = 9
	task, err := l.checkpoint(checkpointWrite{
		Kind:  kindTask,
		Phase: phase,
		Task:  1,
		Text:  "Build it",
	})
	require.NoError(t, err)
	assert.Equal(t, 9, task.Usage.InputTokens)

	l.r.run.Forecast = &Forecast{BaseTip: "stale"}
	l.setStep(StepCloseout)
	// The real flow writes summary.md before the re-snapshot.
	require.NoError(t, os.WriteFile(filepath.Join(f.dir, "summary.md"), []byte("summary\n"), 0o600))

	summary, err := l.checkpoint(checkpointWrite{Kind: kindSummary})
	require.NoError(t, err)

	assert.Equal(t, task.Ref, summary.Ref, "a summary keeps the last checkpoint's ref")
	assert.NotEqual(t, task.Commit, summary.Commit, "the ref moves to the summary tree")
	assert.Equal(t, task.Usage, summary.Usage, "a summary keeps the last checkpoint's usage")
	assert.Empty(t, l.cur().Step, "a summary clears the step")
	require.Len(t, l.cur().Checkpoints, 1)
	assert.Equal(t, summary, l.cur().Checkpoints[0])

	require.NotNil(t, l.r.run.Forecast, "a summary re-snapshot refreshes the forecast")
	assert.Equal(t, f.head, l.r.run.Forecast.BaseTip)
	assert.Equal(t, 2, f.store.commits, "the task and the summary each commit")
}
