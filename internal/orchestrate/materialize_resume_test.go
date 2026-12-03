package orchestrate_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/gitx"
	"github.com/kalverra/good-vibes/internal/orchestrate"
)

const materializeResumeDesign = `# Design: Rate limit the API

## Context

Traffic is uneven.

## Approach

Count per key.

## Verification

Integration test with Redis.

## Risks

Limits can be too tight.

## TODO

### Phase 1: Storage

- [ ] First task

### Phase 2: API

- [ ] Second task
`

// TestCommittedReplaySurvivesResume is the bug this change fixes: commit a
// stopped run with a new grouping, resume it, and the replay must survive the
// first worker turn instead of being rewound to Base.
func TestCommittedReplaySurvivesResume(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, materializeResumeDesign)
	cfg.Implement.Commit = config.CommitCheckpoint

	stopping := &fakeHarness{blockWorkerCall: 2}
	stopped, output, err := startRun(t, dir, cfg, stopping, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	require.Equal(t, orchestrate.Stopped, stopped.Status)
	require.Len(t, stopped.Checkpoints, 1, "task 1 checkpointed before the stop")

	// The stopped run keeps its worktree, which is what `good-vibes commit`
	// does by default. The replay moves the branch under it.
	store := orchestrate.NewStore(dir)
	result, err := store.Materialize(gitx.New(dir), stopped, orchestrate.MaterializeOptions{
		Per: orchestrate.PerSquash,
	})
	require.NoError(t, err)
	squash := gitOutput(t, dir, "rev-parse", "refs/heads/"+stopped.Branch)
	require.Equal(t, squash, result.Head)
	require.Equal(t, squash, stopped.BranchHead, "the saved head is what a resume trusts")

	resumed, output, err := startRun(t, dir, cfg, &fakeHarness{}, true)
	require.NoError(t, err, output)
	require.Equal(t, orchestrate.Done, resumed.Status)
	assert.NotContains(t, output, "the worker moved branch")

	tip := gitOutput(t, dir, "rev-parse", "refs/heads/"+stopped.Branch)
	assert.Equal(t, squash, tip, "the squash commit is still the branch tip")
	gitRun(t, dir, "merge-base", "--is-ancestor", squash, tip)
	assert.Contains(
		t,
		gitOutput(t, dir, "log", "--format=%s", "refs/heads/"+stopped.Branch),
		"Rate limit the API",
	)
}

// TestReplayedGroupingSurvivesResumeForRealCommits covers an unsigned run,
// where the loop writes a commit per task after the resume.
func TestReplayedGroupingSurvivesResumeForRealCommits(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, materializeResumeDesign)
	cfg.Implement.Commit = config.CommitUnsigned

	stopping := &fakeHarness{blockWorkerCall: 2}
	stopped, output, err := startRun(t, dir, cfg, stopping, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	require.Len(t, stopped.Checkpoints, 1)

	store := orchestrate.NewStore(dir)
	_, err = store.Materialize(gitx.New(dir), stopped, orchestrate.MaterializeOptions{
		Per: orchestrate.PerPhase,
	})
	require.NoError(t, err)

	resumed, output, err := startRun(t, dir, cfg, &fakeHarness{}, true)
	require.NoError(t, err, output)
	require.Equal(t, orchestrate.Done, resumed.Status)
	assert.NotContains(t, output, "the worker moved branch")
	assert.Equal(
		t,
		"docs: Second task\nFirst task",
		gitOutput(t, dir, "log", "--format=%s", resumed.Base+"..refs/heads/"+resumed.Branch),
	)
	assert.Equal(
		t,
		gitOutput(t, dir, "rev-parse", "refs/heads/"+resumed.Branch),
		resumed.BranchHead,
	)
}
