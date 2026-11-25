package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/analyze"
)

// copyAnalyzeFixture copies the analyze package's fixture project into a temp
// project so the command reads the same runs the golden tests cover.
func copyAnalyzeFixture(t *testing.T, h *harness) {
	t.Helper()
	source := filepath.Join("..", "analyze", "testdata", "project")
	require.NoError(t, os.CopyFS(h.dir, os.DirFS(source)))
}

func TestAnalyzeJSON(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	copyAnalyzeFixture(t, h)

	out := h.mustRun("analyze", "--json")
	var digest analyze.Digest
	require.NoError(t, json.Unmarshal([]byte(out), &digest), out)
	assert.Equal(t, 4, digest.Window.Runs)
	assert.Equal(t, 4, digest.Coverage.Runs)
	require.NotEmpty(t, digest.Clusters)
	assert.True(t, digest.Clusters[0].Recurring)
	assert.NotZero(t, digest.Timetable.Task.Samples)
	assert.NotEmpty(t, digest.Timetable.Checks)
}

func TestAnalyzeText(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	copyAnalyzeFixture(t, h)

	out := h.mustRun("analyze")
	assert.Contains(t, out, "Coverage: 4 of 4 runs have findings")
	assert.Contains(t, out, "Clusters:")
	assert.Contains(t, out, "cluster-01")
	assert.Contains(t, out, "Verify time by check")
	assert.Contains(t, out, "Task time:")
	assert.NotContains(t, out, "{\n  \"window\"")
}

func TestAnalyzeChangeFilter(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	copyAnalyzeFixture(t, h)

	out := h.mustRun("analyze", "--json", "--change", "legacy-change")
	var digest analyze.Digest
	require.NoError(t, json.Unmarshal([]byte(out), &digest), out)
	assert.Equal(t, 1, digest.Window.Runs)
	assert.Equal(t, "legacy-change", digest.Window.Change)
	assert.Contains(t, out, `"runs": 1`)
}
