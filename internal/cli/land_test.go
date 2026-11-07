package cli_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/cli"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/gitx"
	"github.com/kalverra/good-vibes/internal/orchestrate"
)

// landTestConfig is the config a done checkpoint run lands with.
func landTestConfig(mode string) config.Config {
	return config.Config{Implement: config.ImplementConfig{
		Commit: config.CommitCheckpoint,
		Final:  config.FinalConfig{Land: mode},
	}}
}

func TestApplyLandMergesDoneRun(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	_, run := checkpointedRun(t, h)
	run.Status = orchestrate.Done
	require.NoError(t, orchestrate.NewStore(h.dir).Save(run))
	var out bytes.Buffer

	err := cli.LandForTest(
		h.dir, landTestConfig(config.LandMerge), run, false, strings.NewReader(""), &out, &out,
	)
	require.NoError(t, err)

	assert.Contains(t, out.String(), "committed gv/rate-limit-api")
	assert.Contains(t, out.String(), "merged gv/rate-limit-api into")
	assert.FileExists(t, h.path("one.txt"))
	assert.FileExists(t, h.path("two.txt"))
	assert.NoDirExists(t, run.Worktree)
}

func TestApplyLandNeverLandsStoppedRun(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	_, run := checkpointedRun(t, h)
	var out bytes.Buffer

	err := cli.LandForTest(
		h.dir, landTestConfig(config.LandMerge), run, false, strings.NewReader(""), &out, &out,
	)
	require.NoError(t, err)

	assert.Empty(t, out.String())
	assert.NoFileExists(t, h.path("one.txt"))
	assert.DirExists(t, run.Worktree, "a stopped run keeps its worktree")
}

func TestApplyLandAskWithoutTerminalPrintsCommand(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	_, run := checkpointedRun(t, h)
	run.Status = orchestrate.Done
	require.NoError(t, orchestrate.NewStore(h.dir).Save(run))
	var out bytes.Buffer

	err := cli.LandForTest(
		h.dir, landTestConfig(config.LandAsk), run, false, strings.NewReader("m\n"), &out, &out,
	)
	require.NoError(t, err)

	assert.Contains(t, out.String(), "committed gv/rate-limit-api")
	assert.Contains(t, out.String(), "land: good-vibes commit rate-limit-api --merge")
	assert.NotContains(t, out.String(), "merged")
	assert.NoFileExists(t, h.path("one.txt"))
	assert.NoDirExists(t, run.Worktree, "replay removes the worktree before the choice")
}

func TestApplyLandKeepReplaysAndUnlocksBranch(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	base, run := checkpointedRun(t, h)
	run.Status = orchestrate.Done
	require.NoError(t, orchestrate.NewStore(h.dir).Save(run))
	var out bytes.Buffer

	err := cli.LandForTest(
		h.dir, landTestConfig(config.LandAsk), run, true, strings.NewReader("l\n"), &out, &out,
	)
	require.NoError(t, err)

	assert.Contains(t, out.String(), "committed gv/rate-limit-api")
	assert.Contains(t, out.String(), "land: good-vibes commit rate-limit-api --merge")
	assert.NoDirExists(t, run.Worktree, "the run worktree no longer locks the branch")
	assert.Equal(
		t,
		"Add two\nAdd one",
		gitIn(t, h.dir, "log", "--format=%s", base+"..gv/rate-limit-api"),
		"keeping the branch still leaves its commits",
	)
}

func TestApplyLandSkipsReplayForRealCommitRun(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	_, run := checkpointedRun(t, h)
	plans, err := orchestrate.CommitPlans(run, orchestrate.PerTask)
	require.NoError(t, err)
	repo := gitx.New(h.dir)
	_, err = repo.Replay(run.Branch, run.Base, plans, false)
	require.NoError(t, err)
	require.NoError(t, repo.RemoveWorktree(run.Worktree))
	run.Status = orchestrate.Done
	require.NoError(t, orchestrate.NewStore(h.dir).Save(run))

	cfg := landTestConfig(config.LandMerge)
	cfg.Implement.Commit = config.CommitUnsigned
	var out bytes.Buffer
	err = cli.LandForTest(h.dir, cfg, run, false, strings.NewReader(""), &out, &out)
	require.NoError(t, err)

	assert.NotContains(t, out.String(), "committed gv/rate-limit-api",
		"real commits are not replayed")
	assert.Contains(t, out.String(), "merged gv/rate-limit-api into")
	assert.FileExists(t, h.path("one.txt"))
}

func TestAskLandReadsChoice(t *testing.T) {
	t.Parallel()
	tests := []struct {
		input string
		want  string
	}{
		{input: "m\n", want: "m"},
		{input: "checkout\n", want: "c"},
		{input: "l\n", want: "l"},
		{input: "\n", want: "l"},
		{input: "", want: "l"},
	}
	for _, tt := range tests {
		var out bytes.Buffer
		got, err := cli.AskLandForTest(
			"gv/rate-limit-api", strings.NewReader(tt.input), &out, &out,
		)
		require.NoError(t, err)
		assert.Equal(t, tt.want, got, tt.input)
	}
}
