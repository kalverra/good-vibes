package cli_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/cli"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/orchestrate"
	"github.com/kalverra/good-vibes/internal/testkit"
)

// shipTestConfig is the config a done checkpoint run ships with.
func shipTestConfig(mode string) config.Config {
	return config.Config{Implement: config.ImplementConfig{
		Commit: config.CommitCheckpoint,
		Final:  config.FinalConfig{Ship: config.LegacyShip(mode)},
	}}
}

// TestShipResyncsMovedBaseBeforeMerge covers a run that finished, then saw its
// base branch move before the person shipped it. Ship syncs the run onto the
// new tip, verifies, and only then fast-forwards the base branch.
func TestShipResyncsMovedBaseBeforeMerge(t *testing.T) {
	t.Parallel()
	testkit.WholeRun(t)
	h := newHarness(t)
	_, run := checkpointedRun(t, h)
	run.Status = orchestrate.Done
	run.BaseBranch = "main"
	require.NoError(t, orchestrate.NewStore(h.dir).Save(run))

	require.NoError(t, fsx.WriteFile(h.path("base-only.txt"), []byte("base\n")))
	h.git("add", "-A")
	h.git("commit", "-q", "-m", "advance base")
	tip := gitIn(t, h.dir, "rev-parse", "HEAD")

	var out bytes.Buffer
	err := cli.ShipForTest(
		h.dir,
		shipTestConfig(config.ShipMerge),
		run,
		false,
		strings.NewReader(""),
		&out,
		&out,
	)
	require.NoError(t, err)

	assert.Contains(t, out.String(), "resynced and done")
	assert.Equal(t, tip, gitIn(t, h.dir, "merge-base", "HEAD", tip),
		"the moved tip is an ancestor of the landed branch")
	assert.FileExists(t, h.path("base-only.txt"))
	assert.FileExists(t, h.path("one.txt"))
	assert.FileExists(t, h.path("two.txt"))
	assert.NoDirExists(t, run.Worktree)
	assert.Empty(t, gitIn(t, h.dir, "rev-list", "--merges", tip+"..HEAD"),
		"the synced run keeps history linear")

	stored, err := orchestrate.NewStore(h.dir).Latest("rate-limit-api")
	require.NoError(t, err)
	require.NotNil(t, stored.Sync)
	assert.Equal(t, tip, stored.Sync.To)
	assert.Equal(t, orchestrate.Done, stored.Status)
}
