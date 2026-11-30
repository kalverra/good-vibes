package orchestrate

import (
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
