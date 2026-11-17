package orchestrate_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/harness"
	"github.com/kalverra/good-vibes/internal/orchestrate"
)

// closeoutRequests returns the draft close-out turns the fake served.
func closeoutRequests(f *fakeHarness) []harness.Request {
	f.mu.Lock()
	defer f.mu.Unlock()
	var found []harness.Request
	for _, req := range f.workerRequests {
		if req.Step.Kind == orchestrate.StepCloseout {
			found = append(found, req)
		}
	}
	return found
}

func TestRunDraftsCloseout(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg.Implement.Closeout.Draft = true
	fake := &fakeHarness{usage: &harness.Usage{
		InputTokens: 10, OutputTokens: 5, HasCost: true, CostUSD: 0.01,
	}}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.NotContains(t, output, "the close-out draft changed other files",
		"writing the draft alone is not a guarded edit")
	require.NotNil(t, run.Closeout)
	assert.Equal(t, orchestrate.CloseoutDrafted, run.Closeout.Status)
	assert.Equal(t, "fake", run.Closeout.Worker.Harness)
	assert.Equal(t, 10, run.Closeout.Usage.InputTokens, "the turn's spend is saved")
	assert.InDelta(t, 0.01, run.Closeout.Usage.CostUSD, 0.0001)

	turns := closeoutRequests(fake)
	require.Len(t, turns, 1)
	assert.Contains(t, turns[0].Prompt, change.CloseoutGuide)
	assert.Contains(t, turns[0].Prompt, "changes/rate-limit-api/closeout.md")
	assert.Contains(t, turns[0].Prompt, "---\ndraft: true\n---")

	body := readFile(t, filepath.Join(runWorktree(t, dir), "changes", runSlug, change.CloseoutFile))
	assert.True(t, change.CloseoutIsDraft([]byte(body)), "the draft carries the marker")
	assert.Contains(t, body, "# Close-out")
	for _, section := range change.CloseoutSections {
		assert.Contains(t, body, "## "+section)
	}

	// The draft lands in the last checkpoint, so it lands with the branch.
	require.NotEmpty(t, run.Checkpoints)
	last := run.Checkpoints[len(run.Checkpoints)-1]
	tree := gitOutput(t, runWorktree(t, dir), "ls-tree", "-r", "--name-only", last.Tree)
	assert.Contains(t, tree, "changes/rate-limit-api/"+change.CloseoutFile)
}

func TestRunCloseoutDraftOffWritesNoState(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg.Implement.Closeout.Draft = false
	fake := &fakeHarness{}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.Nil(t, run.Closeout)
	assert.Empty(t, closeoutRequests(fake))
	_, err = os.Stat(filepath.Join(runWorktree(t, dir), "changes", runSlug, change.CloseoutFile))
	assert.ErrorIs(t, err, os.ErrNotExist)
}

func TestRunCloseoutGuardKeepsOnlyTheDraft(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg.Implement.Closeout.Draft = true
	fake := &fakeHarness{
		onWorker: func(_ *fakeHarness, req harness.Request) error {
			if req.Step.Kind != orchestrate.StepCloseout {
				return nil
			}
			return fsx.WriteFile(filepath.Join(req.Dir, "sneaky.txt"), []byte("not allowed\n"))
		},
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.Contains(t, output, "the close-out draft changed other files")
	require.NotNil(t, run.Closeout)
	assert.Equal(t, orchestrate.CloseoutDrafted, run.Closeout.Status)
	_, err = os.Stat(filepath.Join(runWorktree(t, dir), "sneaky.txt"))
	require.ErrorIs(t, err, os.ErrNotExist, "the guard undoes an edit outside closeout.md")
	body := readFile(t, filepath.Join(runWorktree(t, dir), "changes", runSlug, change.CloseoutFile))
	assert.Contains(t, body, "## Consequences")
}

func TestRunCloseoutWorkerInheritsFinalGate(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg.Implement.Closeout.Draft = true
	cfg.Implement.Final.Verify = gateConfig("true")
	cfg.Implement.Final.Worker = "fake@final-worker"
	fake := &fakeHarness{}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	require.NotNil(t, run.Final)
	require.NotNil(t, run.Closeout)
	assert.Equal(t, "final-worker", run.Closeout.Worker.Model,
		"an empty closeout worker uses the final gate's worker")
}

func TestRunCloseoutKeepsAPersonsCloseout(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg.Implement.Closeout.Draft = true
	path := filepath.Join(dir, "changes", runSlug, change.CloseoutFile)
	person := "---\nslug: rate-limit-api\n---\n\n# Close-out\n\n## Consequences\n\nA person wrote this.\n"
	require.NoError(t, os.WriteFile(path, []byte(person), 0o600))
	fake := &fakeHarness{}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	require.NotNil(t, run.Closeout)
	assert.Equal(t, orchestrate.CloseoutDrafted, run.Closeout.Status)
	assert.Empty(t, closeoutRequests(fake), "a person's close-out starts no turn")
	assert.Equal(t, person, readFile(t, filepath.Join(runWorktree(t, dir), "changes", runSlug, change.CloseoutFile)))
}

// readFile reads a test file.
func readFile(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path) //nolint:gosec // test temp dir
	require.NoError(t, err)
	return string(content)
}

// TestCloseoutPromptNamesEveryPhase checks that the draft prompt carries each
// handoff the run wrote.
func TestCloseoutPromptNamesEveryPhase(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.Closeout.Draft = true
	fake := &fakeHarness{}
	_, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)

	turns := closeoutRequests(fake)
	require.Len(t, turns, 1)
	assert.Contains(t, turns[0].Prompt, "### Phase 1: Storage")
	assert.Contains(t, turns[0].Prompt, "### Phase 2: API")
	assert.Contains(t, turns[0].Prompt, "**Follow-ups**")
}
