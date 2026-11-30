package cli_test

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/cli"
	"github.com/kalverra/good-vibes/internal/closing"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/gitx"
	"github.com/kalverra/good-vibes/internal/orchestrate"
	"github.com/kalverra/good-vibes/internal/publish"
	"github.com/kalverra/good-vibes/internal/ship"
	"github.com/kalverra/good-vibes/internal/templates"
)

// codeChangeRun creates a done run whose branch changes the first line of
// code.txt. The main tree stays at the base commit so a test can add local
// edits to the same file.
func codeChangeRun(t *testing.T, h *harness) *orchestrate.Run {
	t.Helper()
	h.mustRun("init")
	require.NoError(t, fsx.WriteFile(h.path("code.txt"), []byte("one\ntwo\nthree\nfour\nfive\n")))
	h.git("init", "-q", "-b", "main")
	h.git("add", "-A")
	h.git("commit", "-q", "-m", "base")
	base := gitIn(t, h.dir, "rev-parse", "HEAD")

	store := orchestrate.NewStore(h.dir)
	store.Now = func() time.Time { return fixedNow }
	run, err := store.New("rate-limit-api", "careful", fixedNow)
	require.NoError(t, err)
	run.Branch = "rate-limit-api"
	run.Base = base
	run.Status = orchestrate.Done
	worktreeDir := h.path(".good-vibes", "worktrees", "rate-limit-api")
	worktree, err := gitx.New(h.dir).EnsureWorktree(worktreeDir, run.Branch, base)
	require.NoError(t, err)
	run.Worktree = worktreeDir

	require.NoError(t, fsx.WriteFile(
		filepath.Join(worktreeDir, "code.txt"),
		[]byte("branch-one\ntwo\nthree\nfour\nfive\n"),
	))
	snapshot, err := worktree.Snapshot("refs/good-vibes/rate-limit-api/task-1", "Change code")
	require.NoError(t, err)
	run.Checkpoints = []orchestrate.Checkpoint{{
		Name: "task-1", Ref: snapshot.Ref, Commit: snapshot.Commit, Tree: snapshot.Tree,
		Phase: 1, PhaseName: "Storage", Task: 1, Message: "Change code",
		At: fixedNow.Format(time.RFC3339),
	}}
	require.NoError(t, store.Save(run))
	return run
}

// shipTestConfig is the config a done checkpoint run ships with.
func shipTestConfig(mode string) config.Config {
	return config.Config{Implement: config.ImplementConfig{
		Commit: config.CommitCheckpoint,
		Final:  config.FinalConfig{Ship: config.LegacyShip(mode)},
	}}
}

func TestShipRecordsItsOutcomeAndRefreshesTheSummary(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	_, run := checkpointedRun(t, h)
	run.Status = orchestrate.Done
	run.Settings = orchestrate.RunSettings{ReviewerSession: "task", Ship: []string{config.ShipMerge}}
	store := orchestrate.NewStore(h.dir)
	require.NoError(t, store.Save(run))
	summaryPath := filepath.Join(store.Dir(run.ID), change.SummaryFile)
	seed := "---\nslug: rate-limit-api\n---\n\n# Run summary\n\n" +
		"## Ship\n\n- Sync: none\n- Recipe: merge\n\n## Docs checked\n\n- docs/a.md — updated\n"
	require.NoError(t, fsx.WriteFile(summaryPath, []byte(seed)))

	var out bytes.Buffer
	err := cli.ShipForTest(
		h.dir, shipTestConfig(config.ShipMerge), run, false, strings.NewReader(""), &out, &out,
	)
	require.NoError(t, err)

	stored, err := store.Latest("rate-limit-api")
	require.NoError(t, err)
	require.NotNil(t, stored.Ship, "ship saves what it did for the report")
	assert.Equal(t, 2, stored.Ship.Commits)
	assert.False(t, stored.Ship.Signed)
	assert.False(t, stored.Ship.Kept)
	assert.NotEmpty(t, stored.Ship.Merged)
	assert.Equal(t, "main", stored.Ship.MergedBranch)
	assert.False(t, stored.Ship.Pushed)

	summary, err := os.ReadFile(summaryPath) //nolint:gosec // test temp path
	require.NoError(t, err)
	assert.Contains(t, string(summary), "- Commits: 2 commits, unsigned")
	assert.Contains(t, string(summary), "- Result: merged into main at ")
	assert.Contains(t, string(summary), "## Docs checked\n\n- docs/a.md — updated\n",
		"the refresh keeps the rest of the summary")
	assert.NotContains(t, string(summary), "- Recipe:")
}

func TestApplyLandMergesDoneRun(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	_, run := checkpointedRun(t, h)
	run.Status = orchestrate.Done
	require.NoError(t, orchestrate.NewStore(h.dir).Save(run))
	var out bytes.Buffer

	err := cli.ShipForTest(
		h.dir, shipTestConfig(config.ShipMerge), run, false, strings.NewReader(""), &out, &out,
	)
	require.NoError(t, err)

	assert.Contains(t, out.String(), "committed gv/rate-limit-api")
	assert.Contains(t, out.String(), "merged gv/rate-limit-api into")
	assert.FileExists(t, h.path("one.txt"))
	assert.FileExists(t, h.path("two.txt"))
	assert.NoDirExists(t, run.Worktree)
}

func TestApplyLandUsesSavedLandOverConfig(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	_, run := checkpointedRun(t, h)
	run.Status = orchestrate.Done
	run.Settings = orchestrate.RunSettings{ReviewerSession: "task", Land: config.LandCheckout}
	require.NoError(t, orchestrate.NewStore(h.dir).Save(run))
	var out bytes.Buffer

	err := cli.ShipForTest(
		h.dir, shipTestConfig(config.ShipMerge), run, false, strings.NewReader(""), &out, &out,
	)
	require.NoError(t, err)

	assert.Contains(t, out.String(), "checked out gv/rate-limit-api")
	assert.NotContains(t, out.String(), "merged")
}

func TestApplyLandNeverLandsStoppedRun(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	_, run := checkpointedRun(t, h)
	var out bytes.Buffer

	err := cli.ShipForTest(
		h.dir, shipTestConfig(config.ShipMerge), run, false, strings.NewReader(""), &out, &out,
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

	err := cli.ShipForTest(
		h.dir, shipTestConfig(config.ShipAsk), run, false, strings.NewReader("m\n"), &out, &out,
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

	err := cli.ShipForTest(
		h.dir, shipTestConfig(config.ShipAsk), run, true, strings.NewReader("l\n"), &out, &out,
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
	stored, err := orchestrate.NewStore(h.dir).Latest("rate-limit-api")
	require.NoError(t, err)
	assert.Equal(
		t,
		gitIn(t, h.dir, "rev-parse", "refs/heads/"+run.Branch),
		stored.BranchHead,
		"the saved head matches the branch a later resume reads",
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

	cfg := shipTestConfig(config.ShipMerge)
	cfg.Implement.Commit = config.CommitUnsigned
	var out bytes.Buffer
	err = cli.ShipForTest(h.dir, cfg, run, false, strings.NewReader(""), &out, &out)
	require.NoError(t, err)

	assert.NotContains(t, out.String(), "committed gv/rate-limit-api",
		"real commits are not replayed")
	assert.Contains(t, out.String(), "merged gv/rate-limit-api into")
	assert.FileExists(t, h.path("one.txt"))
}

func TestCommitMergeOverwritesStaleChangeFiles(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	run := untrackedChangeRun(t, h)
	edited := landingDesign + "\nA person's edit.\n"
	require.NoError(t, fsx.WriteFile(
		h.path("changes", "rate-limit-api", "design.md"),
		[]byte(edited),
	))
	h.land = func(_ context.Context, opts ship.ScreenOptions) (*ship.ScreenResult, error) {
		require.NotNil(t, opts.Problem)
		assert.True(t, opts.Problem.CanOverwrite)
		problem, err := opts.Apply(ship.Overwrite)
		require.NoError(t, err)
		require.Nil(t, problem)
		return &ship.ScreenResult{Action: ship.Overwrite}, nil
	}

	out := h.mustRun("commit", "rate-limit-api", "--merge")

	assert.Contains(t, out, "moved 2 main-tree file(s) to")
	assert.Contains(t, out, "merged rate-limit-api into")
	backup := filepath.Join(
		h.dir, ".good-vibes", "runs", run.ID, "main-backup", "changes", "rate-limit-api",
	)
	assert.Equal(t, edited, readTestFile(t, filepath.Join(backup, "design.md")))
	assert.Contains(
		t,
		readTestFile(t, h.path("changes", "rate-limit-api", "design.md")),
		"- [x] First task",
		"the branch copy lands in the main tree",
	)
}

func TestCommitCheckoutOverwritesStaleChangeFiles(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	run := untrackedChangeRun(t, h)
	edited := landingDesign + "\nA person's edit.\n"
	require.NoError(t, fsx.WriteFile(
		h.path("changes", "rate-limit-api", "design.md"),
		[]byte(edited),
	))
	h.land = func(_ context.Context, opts ship.ScreenOptions) (*ship.ScreenResult, error) {
		require.NotNil(t, opts.Problem)
		assert.True(t, opts.Problem.CanOverwrite)
		problem, err := opts.Apply(ship.Overwrite)
		require.NoError(t, err)
		require.Nil(t, problem)
		return &ship.ScreenResult{Action: ship.Overwrite}, nil
	}

	out := h.mustRun("commit", "rate-limit-api", "--checkout")

	assert.Contains(t, out, "checked out rate-limit-api")
	assert.Equal(t, run.Branch, gitIn(t, h.dir, "rev-parse", "--abbrev-ref", "HEAD"))
	backup := filepath.Join(
		h.dir, ".good-vibes", "runs", run.ID, "main-backup", "changes", "rate-limit-api",
	)
	assert.Equal(t, edited, readTestFile(t, filepath.Join(backup, "design.md")))
}

func TestCommitMergeDeclinedStaleOverwriteKeepsFiles(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	run := untrackedChangeRun(t, h)
	edited := landingDesign + "\nA person's edit.\n"
	require.NoError(t, fsx.WriteFile(
		h.path("changes", "rate-limit-api", "design.md"),
		[]byte(edited),
	))
	h.land = func(_ context.Context, opts ship.ScreenOptions) (*ship.ScreenResult, error) {
		require.NotNil(t, opts.Problem)
		assert.True(t, opts.Problem.CanOverwrite)
		return &ship.ScreenResult{Action: ship.Keep}, nil
	}

	out := h.mustRun("commit", "rate-limit-api", "--merge")

	assert.Contains(t, out, "land: good-vibes commit rate-limit-api --merge")
	assert.Equal(t, edited, readTestFile(t, h.path("changes", "rate-limit-api", "design.md")))
	assert.NoDirExists(t, filepath.Join(h.dir, ".good-vibes", "runs", run.ID, "main-backup"))
}

func TestCommitMergeWithoutTerminalRefusesDirtyTree(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	run := codeChangeRun(t, h)
	local := "local-one\ntwo\nthree\nfour\nfive\n"
	require.NoError(t, fsx.WriteFile(h.path("code.txt"), []byte(local)))
	base := gitIn(t, h.dir, "rev-parse", "HEAD")

	err := h.run("commit", "rate-limit-api", "--merge")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "code.txt")
	assert.Contains(t, err.Error(), "your edits would be lost")

	assert.Equal(t, local, readTestFile(t, h.path("code.txt")), "the edit stays")
	assert.Equal(t, base, gitIn(t, h.dir, "rev-parse", "HEAD"), "nothing landed")
	assert.Empty(t, gitIn(t, h.dir, "stash", "list"), "nothing was stashed")
	assert.NoDirExists(t, run.Worktree)
}

func TestCommitCheckoutWithoutTerminalRefusesFileMainChanged(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	run := untrackedChangeRun(t, h)
	require.NoError(t, fsx.WriteFile(h.path("base.txt"), []byte("main\n")))
	h.git("add", "base.txt")
	h.git("commit", "-q", "-m", "main moves on")
	require.NoError(t, fsx.WriteFile(h.path("base.txt"), []byte("local\n")))
	mainHead := gitIn(t, h.dir, "rev-parse", "HEAD")

	err := h.run("commit", "rate-limit-api", "--checkout")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "base.txt")
	assert.Contains(t, err.Error(), "your edits would be lost")

	assert.Equal(t, "local\n", readTestFile(t, h.path("base.txt")), "the edit stays")
	assert.Equal(t, mainHead, gitIn(t, h.dir, "rev-parse", "HEAD"), "nothing landed")
	assert.Empty(t, gitIn(t, h.dir, "stash", "list"), "nothing was stashed")
	assert.NoDirExists(t, run.Worktree)
}

func TestCommitMergeStashesOverlappingCodeEdits(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	run := codeChangeRun(t, h)
	require.NoError(t, fsx.WriteFile(h.path("code.txt"), []byte("one\ntwo\nthree\nfour\nlocal-five\n")))
	h.land = func(_ context.Context, opts ship.ScreenOptions) (*ship.ScreenResult, error) {
		require.NotNil(t, opts.Problem)
		assert.True(t, opts.Problem.CanStash)
		problem, err := opts.Apply(ship.Stash)
		require.NoError(t, err)
		require.Nil(t, problem)
		return &ship.ScreenResult{Action: ship.Stash}, nil
	}

	out := h.mustRun("commit", "rate-limit-api", "--merge")

	assert.Contains(t, out, "merged rate-limit-api into")
	assert.Equal(
		t,
		"branch-one\ntwo\nthree\nfour\nlocal-five\n",
		readTestFile(t, h.path("code.txt")),
		"the branch edit and the stashed local edit both survive",
	)
	assert.Empty(t, gitIn(t, h.dir, "stash", "list"))
	assert.Equal(t, "Change code", gitIn(t, h.dir, "log", "--format=%s", "-1"))
	assert.NoDirExists(t, run.Worktree)
}

func TestCommitMergeKeepsStashWhenPopConflicts(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	run := codeChangeRun(t, h)
	require.NoError(t, fsx.WriteFile(h.path("code.txt"), []byte("local-one\ntwo\nthree\nfour\nfive\n")))
	h.land = func(_ context.Context, opts ship.ScreenOptions) (*ship.ScreenResult, error) {
		require.NotNil(t, opts.Problem)
		assert.True(t, opts.Problem.CanStash)
		problem, err := opts.Apply(ship.Stash)
		require.NoError(t, err)
		require.Nil(t, problem)
		return &ship.ScreenResult{Action: ship.Stash}, nil
	}

	out := h.mustRun("commit", "rate-limit-api", "--merge")

	assert.Contains(t, out, "merged rate-limit-api into")
	assert.Contains(t, out, "stashed local edits did not apply cleanly")
	assert.NotEmpty(t, gitIn(t, h.dir, "stash", "list"), "a failed pop keeps the stash")
	assert.Equal(
		t,
		"Change code",
		gitIn(t, h.dir, "log", "--format=%s", "-1"),
		"the landing stays in place",
	)
	assert.NoDirExists(t, run.Worktree)
}

func TestCommitMergeConflictSwitchesToBranchWhenAsked(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	run := codeChangeRun(t, h)
	require.NoError(t, fsx.WriteFile(h.path("code.txt"), []byte("main-one\ntwo\nthree\nfour\nfive\n")))
	h.git("add", "-A")
	h.git("commit", "-q", "-m", "main moves on")
	h.land = func(_ context.Context, opts ship.ScreenOptions) (*ship.ScreenResult, error) {
		require.NotNil(t, opts.Problem)
		assert.True(t, opts.Problem.CanSwitch)
		problem, err := opts.Apply(ship.Switch)
		require.NoError(t, err)
		require.Nil(t, problem)
		return &ship.ScreenResult{Action: ship.Switch}, nil
	}

	out := h.mustRun("commit", "rate-limit-api", "--merge")

	assert.Contains(t, out, "checked out rate-limit-api")
	assert.Equal(t, run.Branch, gitIn(t, h.dir, "rev-parse", "--abbrev-ref", "HEAD"))
	assert.Equal(t, "branch-one\ntwo\nthree\nfour\nfive\n", readTestFile(t, h.path("code.txt")))
}

func TestCommitMergeConflictStaysWhenDeclined(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	run := codeChangeRun(t, h)
	require.NoError(t, fsx.WriteFile(h.path("code.txt"), []byte("main-one\ntwo\nthree\nfour\nfive\n")))
	h.git("add", "-A")
	h.git("commit", "-q", "-m", "main moves on")
	mainHead := gitIn(t, h.dir, "rev-parse", "HEAD")
	h.land = func(_ context.Context, opts ship.ScreenOptions) (*ship.ScreenResult, error) {
		require.NotNil(t, opts.Problem)
		assert.True(t, opts.Problem.CanSwitch)
		return &ship.ScreenResult{Action: ship.Keep}, nil
	}

	out := h.mustRun("commit", "rate-limit-api", "--merge")

	assert.Contains(t, out, "land: good-vibes commit rate-limit-api --merge")
	assert.Equal(t, mainHead, gitIn(t, h.dir, "rev-parse", "HEAD"), "the merge did not land")
	assert.Equal(t, "main-one\ntwo\nthree\nfour\nfive\n", readTestFile(t, h.path("code.txt")))
	assert.NoDirExists(t, run.Worktree)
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

func TestApplyLandScreenChoosesMerge(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	_, run := checkpointedRun(t, h)
	run.Status = orchestrate.Done
	require.NoError(t, orchestrate.NewStore(h.dir).Save(run))
	var out bytes.Buffer
	var opts ship.ScreenOptions

	err := cli.ShipScreenForTest(
		h.dir,
		shipTestConfig(config.ShipAsk),
		run,
		false,
		strings.NewReader(""),
		&out,
		&out,
		func(_ context.Context, got ship.ScreenOptions) (*ship.ScreenResult, error) {
			opts = got
			problem, applyErr := got.Apply(ship.Merge)
			require.NoError(t, applyErr)
			require.Nil(t, problem)
			return &ship.ScreenResult{Action: ship.Merge}, nil
		},
	)
	require.NoError(t, err)

	assert.Equal(t, "rate-limit-api", opts.Change)
	assert.Equal(t, run.ID, opts.RunID)
	assert.Equal(t, "gv/rate-limit-api", opts.Branch)
	assert.Equal(t, "main", opts.Current)
	assert.True(t, opts.Preflight.FastForward)
	assert.Equal(t, "task", opts.Grouping)
	assert.Equal(t, 2, opts.Commits)
	require.NotNil(t, opts.Apply)
	require.NotNil(t, opts.Recheck)
	require.NotNil(t, opts.Cycle, "checkpointed runs can change grouping")
	assert.Nil(t, opts.Problem, "a clean tree opens the ready view")

	assert.Contains(t, out.String(), "merged gv/rate-limit-api into")
	assert.Contains(
		t,
		out.String(),
		"next: write the close-out with the close skill, then good-vibes done rate-limit-api",
	)
	assert.FileExists(t, h.path("one.txt"))
	assert.FileExists(t, h.path("two.txt"))
}

func TestApplyLandScreenConfiguredModeLandsWithoutScreen(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	_, run := checkpointedRun(t, h)
	run.Status = orchestrate.Done
	require.NoError(t, orchestrate.NewStore(h.dir).Save(run))
	var out bytes.Buffer
	called := false

	err := cli.ShipScreenForTest(
		h.dir,
		shipTestConfig(config.ShipMerge),
		run,
		false,
		strings.NewReader(""),
		&out,
		&out,
		func(context.Context, ship.ScreenOptions) (*ship.ScreenResult, error) {
			called = true
			return nil, nil
		},
	)
	require.NoError(t, err)

	assert.False(t, called, "a configured mode with a clean tree skips the screen")
	assert.Contains(t, out.String(), "merged gv/rate-limit-api into")
	assert.FileExists(t, h.path("one.txt"))
}

func TestApplyLandScreenRecoversFromStaleChangeFiles(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	run := untrackedChangeRun(t, h)
	edited := landingDesign + "\nA person's edit.\n"
	require.NoError(t, fsx.WriteFile(
		h.path("changes", "rate-limit-api", "design.md"),
		[]byte(edited),
	))
	var out bytes.Buffer

	err := cli.ShipScreenForTest(
		h.dir,
		shipTestConfig(config.ShipAsk),
		run,
		false,
		strings.NewReader(""),
		&out,
		&out,
		func(_ context.Context, opts ship.ScreenOptions) (*ship.ScreenResult, error) {
			problem, applyErr := opts.Apply(ship.Merge)
			require.NoError(t, applyErr)
			require.NotNil(t, problem)
			assert.True(t, problem.CanOverwrite)
			require.Len(t, problem.Files, 1)
			assert.Equal(t, "changes/rate-limit-api/design.md", problem.Files[0].Path)

			problem, applyErr = opts.Apply(ship.Overwrite)
			require.NoError(t, applyErr)
			assert.Nil(t, problem)
			return &ship.ScreenResult{Action: ship.Overwrite}, nil
		},
	)
	require.NoError(t, err)

	assert.Contains(t, out.String(), "moved 2 main-tree file(s) to")
	assert.Contains(t, out.String(), "merged rate-limit-api into")
	backup := filepath.Join(
		h.dir, ".good-vibes", "runs", run.ID, "main-backup", "changes", "rate-limit-api",
	)
	assert.Equal(t, edited, readTestFile(t, filepath.Join(backup, "design.md")))
	assert.Contains(
		t,
		readTestFile(t, h.path("changes", "rate-limit-api", "design.md")),
		"- [x] First task",
		"the branch copy lands in the main tree",
	)
}

func TestApplyLandScreenSwitchWarnsAboutFileOnlyMainChanged(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	run := untrackedChangeRun(t, h)
	require.NoError(t, fsx.WriteFile(h.path("base.txt"), []byte("main\n")))
	h.git("add", "base.txt")
	h.git("commit", "-q", "-m", "main moves on")
	require.NoError(t, fsx.WriteFile(h.path("base.txt"), []byte("local\n")))
	var out bytes.Buffer

	err := cli.ShipScreenForTest(
		h.dir,
		shipTestConfig(config.ShipAsk),
		run,
		false,
		strings.NewReader(""),
		&out,
		&out,
		func(_ context.Context, opts ship.ScreenOptions) (*ship.ScreenResult, error) {
			assert.Empty(t, opts.Preflight.DirtyConflicts, "a merge leaves the file alone")
			assert.Equal(t, []string{"base.txt"}, opts.Preflight.SwitchBlockers)

			problem, applyErr := opts.Apply(ship.Switch)
			require.NoError(t, applyErr)
			require.NotNil(t, problem)
			assert.True(t, problem.CanStash)
			require.NotNil(t, problem.Preflight)
			assert.Equal(t, []string{"base.txt"}, problem.Preflight.DirtyConflicts)
			return &ship.ScreenResult{Action: ship.Keep}, nil
		},
	)
	require.NoError(t, err)

	assert.Contains(t, out.String(), "land: good-vibes commit rate-limit-api --merge")
	assert.Equal(t, "local\n", readTestFile(t, h.path("base.txt")), "keeping leaves the edit")
}

func TestApplyLandScreenRecoversFromMergeConflict(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	run := codeChangeRun(t, h)
	require.NoError(t, fsx.WriteFile(h.path("code.txt"), []byte("main-one\ntwo\nthree\nfour\nfive\n")))
	h.git("add", "-A")
	h.git("commit", "-q", "-m", "main moves on")
	var out bytes.Buffer

	err := cli.ShipScreenForTest(
		h.dir,
		shipTestConfig(config.ShipAsk),
		run,
		false,
		strings.NewReader(""),
		&out,
		&out,
		func(_ context.Context, opts ship.ScreenOptions) (*ship.ScreenResult, error) {
			problem, applyErr := opts.Apply(ship.Merge)
			require.NoError(t, applyErr)
			require.NotNil(t, problem)
			assert.True(t, problem.CanSwitch)
			require.Len(t, problem.Files, 1)
			assert.Equal(t, "code.txt", problem.Files[0].Path)

			problem, applyErr = opts.Apply(ship.Switch)
			require.NoError(t, applyErr)
			assert.Nil(t, problem)
			return &ship.ScreenResult{Action: ship.Switch}, nil
		},
	)
	require.NoError(t, err)

	assert.Contains(t, out.String(), "checked out rate-limit-api")
	assert.Equal(t, run.Branch, gitIn(t, h.dir, "rev-parse", "--abbrev-ref", "HEAD"))
	assert.Equal(t, "branch-one\ntwo\nthree\nfour\nfive\n", readTestFile(t, h.path("code.txt")))
}

func TestApplyLandScreenCyclesCommitGrouping(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	base, run := checkpointedRun(t, h)
	run.Status = orchestrate.Done
	require.NoError(t, orchestrate.NewStore(h.dir).Save(run))
	var out bytes.Buffer

	err := cli.ShipScreenForTest(
		h.dir,
		shipTestConfig(config.ShipAsk),
		run,
		false,
		strings.NewReader(""),
		&out,
		&out,
		func(_ context.Context, opts ship.ScreenOptions) (*ship.ScreenResult, error) {
			require.NotNil(t, opts.Cycle)
			commits, cycleErr := opts.Cycle(orchestrate.PerSquash)
			require.NoError(t, cycleErr)
			assert.Equal(t, 1, commits)
			return &ship.ScreenResult{Action: ship.Keep}, nil
		},
	)
	require.NoError(t, err)

	assert.Contains(t, out.String(), "replayed gv/rate-limit-api")
	assert.Contains(t, out.String(), "1 squash commit(s)")
	assert.Contains(t, out.String(), "land: good-vibes commit rate-limit-api --merge")
	assert.Equal(
		t,
		"1",
		gitIn(t, h.dir, "rev-list", "--count", base+"..gv/rate-limit-api"),
		"the branch holds the squashed commit",
	)
	stored, err := orchestrate.NewStore(h.dir).Latest("rate-limit-api")
	require.NoError(t, err)
	assert.Equal(t, orchestrate.PerSquash, stored.CommitPer)
	assert.Equal(
		t,
		gitIn(t, h.dir, "rev-parse", "refs/heads/"+run.Branch),
		stored.BranchHead,
		"the saved head matches the squashed branch",
	)
}

// sshSigningKey points the test repo at a passphrase-free SSH key so
// `git commit-tree -S` signs without a prompt.
func sshSigningKey(t *testing.T, h *harness) {
	t.Helper()
	bin, err := exec.LookPath("ssh-keygen")
	if err != nil {
		t.Skip("ssh-keygen is not available for signed commits")
	}
	key := filepath.Join(t.TempDir(), "signing_key")
	//nolint:gosec // test helper with fixed arguments
	cmd := exec.CommandContext(t.Context(), bin, "-q", "-t", "ed25519", "-N", "", "-f", key)
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "ssh-keygen: %s", out)
	h.git("config", "gpg.format", "ssh")
	h.git("config", "user.signingkey", key)
}

// assertSignedHistory requires every commit between base and branch to carry
// a signature.
func assertSignedHistory(t *testing.T, dir, base, branch string) {
	t.Helper()
	commits := strings.Fields(gitIn(t, dir, "rev-list", base+".."+branch))
	require.NotEmpty(t, commits)
	for _, commit := range commits {
		assert.Contains(
			t,
			gitIn(t, dir, "cat-file", "-p", commit),
			"gpgsig",
			"commit %s is signed",
			commit,
		)
	}
}

func TestApplyLandScreenSignsAndLandsDeferredCommits(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	base, run := checkpointedRun(t, h)
	run.Status = orchestrate.Done
	require.NoError(t, orchestrate.NewStore(h.dir).Save(run))
	sshSigningKey(t, h)
	var out bytes.Buffer

	err := cli.ShipScreenForTest(
		h.dir,
		shipTestConfig(config.ShipAsk),
		run,
		false,
		strings.NewReader(""),
		&out,
		&out,
		func(_ context.Context, opts ship.ScreenOptions) (*ship.ScreenResult, error) {
			assert.False(t, opts.Signed, "deferred commits start unsigned")
			require.NotNil(t, opts.Sign, "a checkpointed run offers signing")
			commits, signErr := opts.Sign(orchestrate.PerTask)
			require.NoError(t, signErr)
			assert.Equal(t, 2, commits)
			assert.NoDirExists(t, run.Worktree, "signing removes the worktree before replay")

			require.NotNil(t, opts.Cycle)
			commits, cycleErr := opts.Cycle(orchestrate.PerSquash)
			require.NoError(t, cycleErr)
			assert.Equal(t, 1, commits)

			problem, applyErr := opts.Apply(ship.Merge)
			require.NoError(t, applyErr)
			require.Nil(t, problem)
			return &ship.ScreenResult{Action: ship.Merge}, nil
		},
	)
	require.NoError(t, err)

	assert.Contains(t, out.String(), "signed gv/rate-limit-api")
	assert.Contains(t, out.String(), "replayed gv/rate-limit-api")
	assert.Contains(t, out.String(), "merged gv/rate-limit-api into")
	assertSignedHistory(t, h.dir, base, run.Branch)
	assert.FileExists(t, h.path("one.txt"))
	stored, err := orchestrate.NewStore(h.dir).Latest("rate-limit-api")
	require.NoError(t, err)
	assert.Equal(t, orchestrate.PerSquash, stored.CommitPer)
	assert.Equal(
		t,
		gitIn(t, h.dir, "rev-parse", "refs/heads/"+run.Branch),
		stored.BranchHead,
		"the saved head keeps the signed squash a resume reads",
	)
}

func TestApplyLandScreenSignsUnsignedRun(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	base, run := checkpointedRun(t, h)
	run.Status = orchestrate.Done
	require.NoError(t, orchestrate.NewStore(h.dir).Save(run))
	sshSigningKey(t, h)
	cfg := shipTestConfig(config.ShipAsk)
	cfg.Implement.Commit = config.CommitUnsigned
	var out bytes.Buffer

	err := cli.ShipScreenForTest(
		h.dir,
		cfg,
		run,
		false,
		strings.NewReader(""),
		&out,
		&out,
		func(_ context.Context, opts ship.ScreenOptions) (*ship.ScreenResult, error) {
			assert.False(t, opts.Signed)
			assert.Nil(t, opts.Cycle, "unsigned runs are not replayed for grouping")
			require.NotNil(t, opts.Sign, "unsigned runs can still sign")
			assert.DirExists(t, run.Worktree, "the run worktree outlives an unsigned run")

			commits, signErr := opts.Sign(orchestrate.PerTask)
			require.NoError(t, signErr)
			assert.Equal(t, 2, commits)
			return &ship.ScreenResult{Action: ship.Keep}, nil
		},
	)
	require.NoError(t, err)

	assert.Contains(t, out.String(), "signed gv/rate-limit-api")
	assert.Contains(t, out.String(), "land: good-vibes commit rate-limit-api --merge")
	assert.NoDirExists(t, run.Worktree, "signing removes the worktree before replay")
	assertSignedHistory(t, h.dir, base, run.Branch)
	stored, err := orchestrate.NewStore(h.dir).Latest("rate-limit-api")
	require.NoError(t, err)
	assert.Equal(
		t,
		gitIn(t, h.dir, "rev-parse", "refs/heads/"+run.Branch),
		stored.BranchHead,
		"the saved head matches the signed branch",
	)
}

func TestApplyLandScreenOmitsSignForSignedRun(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	_, run := checkpointedRun(t, h)
	sshSigningKey(t, h)
	plans, err := orchestrate.CommitPlans(run, orchestrate.PerTask)
	require.NoError(t, err)
	repo := gitx.New(h.dir)
	_, err = repo.Replay(run.Branch, run.Base, plans, true)
	require.NoError(t, err)
	require.NoError(t, repo.RemoveWorktree(run.Worktree))
	run.Status = orchestrate.Done
	require.NoError(t, orchestrate.NewStore(h.dir).Save(run))
	cfg := shipTestConfig(config.ShipAsk)
	cfg.Implement.Commit = config.CommitSign
	var out bytes.Buffer

	err = cli.ShipScreenForTest(
		h.dir,
		cfg,
		run,
		false,
		strings.NewReader(""),
		&out,
		&out,
		func(_ context.Context, opts ship.ScreenOptions) (*ship.ScreenResult, error) {
			assert.True(t, opts.Signed, "sign-mode runs arrive signed")
			assert.Nil(t, opts.Sign, "a signed run has nothing left to sign")
			return &ship.ScreenResult{Action: ship.Keep}, nil
		},
	)
	require.NoError(t, err)

	assert.Contains(t, out.String(), "land: good-vibes commit rate-limit-api --merge")
}

func TestCommitSignMergeBlockerReportsSigned(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	base, run := checkpointedRun(t, h)
	sshSigningKey(t, h)
	require.NoError(t, fsx.WriteFile(h.path("one.txt"), []byte("dirty local change\n")))

	var sawScreen bool
	h.land = func(_ context.Context, opts ship.ScreenOptions) (*ship.ScreenResult, error) {
		sawScreen = true
		require.NotNil(t, opts.Problem)
		assert.True(t, opts.Signed, "commit --sign --merge must report signed on a blocker")

		require.NoError(t, os.Remove(h.path("one.txt")))
		preflight, err := opts.Recheck()
		require.NoError(t, err)
		assert.Empty(t, preflight.DirtyConflicts)

		problem, err := opts.Apply(ship.Merge)
		require.NoError(t, err)
		require.Nil(t, problem)
		return &ship.ScreenResult{Action: ship.Merge}, nil
	}

	out := h.mustRun("commit", "rate-limit-api", "--sign", "--merge")
	assert.True(t, sawScreen)
	assert.Contains(t, out, "committed gv/rate-limit-api")
	assert.Contains(t, out, "signed)")
	assert.Contains(t, out, "merged gv/rate-limit-api into")
	assertSignedHistory(t, h.dir, base, run.Branch)
}

func TestCloseHintNamesTheNextStep(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		content string
		want    string
	}{
		{
			name: "missing",
			want: "next: write the close-out with the close skill, then good-vibes done rate-limit-api",
		},
		{
			name:    "draft",
			content: "---\ndraft: true\n---\n\n# Close-out\n\n## Consequences\n\nNone.\n",
			want:    "next: good-vibes done rate-limit-api",
		},
		{
			name:    "present",
			content: "# Close-out\n\n## Consequences\n\nNone.\n",
			want:    "next: good-vibes done rate-limit-api",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			if test.content != "" {
				require.NoError(t, fsx.WriteFile(
					filepath.Join(dir, "changes", "rate-limit-api", change.CloseoutFile),
					[]byte(test.content),
				))
			}
			cfg := config.Config{Change: config.ChangeConfig{Dir: "changes"}}
			assert.Equal(
				t,
				test.want,
				closing.NextStep(closing.Tree{Dir: dir, Config: cfg}, "rate-limit-api", nil),
			)
		})
	}
}

// TestCloseHintNamesThingsThatExist keeps the hint honest: it may only point at
// a command or skill this binary ships.
func TestCloseHintNamesThingsThatExist(t *testing.T) {
	t.Parallel()
	root := cli.New(cli.App{})
	cmd, _, err := root.Find([]string{"done"})
	require.NoError(t, err)
	assert.Equal(t, "done", cmd.Name())
	assert.Contains(t, templates.SkillNames(), "close")
}

// autoClosedRun extends untrackedChangeRun with a close checkpoint that writes
// docs/decisions/rate-limit-api.md and removes changes/rate-limit-api/.
func autoClosedRun(t *testing.T, h *harness) *orchestrate.Run {
	t.Helper()
	run := untrackedChangeRun(t, h)
	worktree := &gitx.Worktree{Dir: run.Worktree}
	require.NoError(t, fsx.WriteFile(
		filepath.Join(run.Worktree, "docs", "decisions", "rate-limit-api.md"),
		[]byte("---\nid: adr-rate-limit-api\n---\n# Rate limit API\n"),
	))
	require.NoError(t, os.RemoveAll(filepath.Join(run.Worktree, "changes", "rate-limit-api")))
	snapshot, err := worktree.Snapshot("refs/good-vibes/rate-limit-api/close", "Close rate-limit-api into ADR")
	require.NoError(t, err)
	run.Checkpoints = append(run.Checkpoints, orchestrate.Checkpoint{
		Name:          "close",
		Ref:           snapshot.Ref,
		Commit:        snapshot.Commit,
		Tree:          snapshot.Tree,
		Phase:         1,
		PhaseName:     "Storage",
		Close:         true,
		Message:       "Close rate-limit-api into ADR",
		CommitSubject: "Close rate-limit-api into ADR",
		CommitBody:    "Write docs/decisions/rate-limit-api.md and remove changes/rate-limit-api/.",
		At:            fixedNow.Format(time.RFC3339),
	})
	run.Close = &closing.State{
		Status:  closing.CloseDone,
		ADRPath: "docs/decisions/rate-limit-api.md",
	}
	require.NoError(t, orchestrate.NewStore(h.dir).Save(run))
	return run
}

func TestApplyLandAutoClosedMergesAndCleansUp(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	run := autoClosedRun(t, h)
	var out bytes.Buffer

	err := cli.ShipForTest(
		h.dir, shipTestConfig(config.ShipMerge), run, false, strings.NewReader(""), &out, &out,
	)
	require.NoError(t, err)

	assert.Contains(t, out.String(), "merged rate-limit-api into")
	assert.Contains(t, out.String(), "closed: docs/decisions/rate-limit-api.md")
	assert.NotContains(t, out.String(), "next: good-vibes done")
	assert.FileExists(t, h.path("docs", "decisions", "rate-limit-api.md"))
	assert.NoDirExists(t, h.path("changes", "rate-limit-api"), "empty change folder is pruned")
	backup := filepath.Join(h.dir, ".good-vibes", "runs", run.ID, "main-backup", "changes", "rate-limit-api")
	assert.FileExists(t, filepath.Join(backup, "proposal.md"))
	assert.FileExists(t, filepath.Join(backup, "design.md"))
	assert.Empty(t, gitIn(t, h.dir, "for-each-ref", "refs/good-vibes/rate-limit-api/"))
	assert.Empty(t, gitIn(t, h.dir, "for-each-ref", "refs/heads/rate-limit-api"))
}

func TestApplyLandAutoClosedCheckoutCleansUpRefs(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	run := autoClosedRun(t, h)
	var out bytes.Buffer

	err := cli.ShipForTest(
		h.dir, shipTestConfig(config.ShipCheckout), run, false, strings.NewReader(""), &out, &out,
	)
	require.NoError(t, err)

	assert.Contains(t, out.String(), "checked out rate-limit-api")
	assert.Contains(t, out.String(), "closed: docs/decisions/rate-limit-api.md")
	assert.NotContains(t, out.String(), "next: good-vibes done")
	assert.Equal(t, run.Branch, gitIn(t, h.dir, "rev-parse", "--abbrev-ref", "HEAD"))
	assert.NoDirExists(t, h.path("changes", "rate-limit-api"))
	assert.Empty(t, gitIn(t, h.dir, "for-each-ref", "refs/good-vibes/rate-limit-api/"))
}

func TestApplyLandScreenAutoClosedStaleChangeAndKeep(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	run := autoClosedRun(t, h)
	edited := landingProposal + "\nHand-edited on main.\n"
	require.NoError(t, fsx.WriteFile(
		h.path("changes", "rate-limit-api", "proposal.md"),
		[]byte(edited),
	))

	// Choosing keep leaves the hand-edited file and checkpoint refs intact.
	var keepOut bytes.Buffer
	err := cli.ShipScreenForTest(
		h.dir,
		shipTestConfig(config.ShipAsk),
		run,
		false,
		strings.NewReader(""),
		&keepOut,
		&keepOut,
		func(_ context.Context, opts ship.ScreenOptions) (*ship.ScreenResult, error) {
			assert.Equal(t, []string{"changes/rate-limit-api/design.md"}, opts.Preflight.SafeBackups)
			assert.Equal(t, []string{"changes/rate-limit-api/proposal.md"}, opts.Preflight.StaleChange)
			return &ship.ScreenResult{Action: ship.Keep}, nil
		},
	)
	require.NoError(t, err)
	assert.Contains(t, keepOut.String(), "land: good-vibes commit rate-limit-api --merge")
	assert.Equal(t, edited, readTestFile(t, h.path("changes", "rate-limit-api", "proposal.md")))
	assert.NotEmpty(t, gitIn(t, h.dir, "for-each-ref", "refs/good-vibes/rate-limit-api/"))

	// Landing with overwrite backs up the edited file, prunes changes/<slug>/,
	// prints closed: <ADRPath>, and cleans up checkpoint refs.
	var landOut bytes.Buffer
	err = cli.ShipScreenForTest(
		h.dir,
		shipTestConfig(config.ShipAsk),
		run,
		false,
		strings.NewReader(""),
		&landOut,
		&landOut,
		func(_ context.Context, opts ship.ScreenOptions) (*ship.ScreenResult, error) {
			problem, applyErr := opts.Apply(ship.Merge)
			require.NoError(t, applyErr)
			require.NotNil(t, problem)
			assert.True(t, problem.CanOverwrite)
			require.Len(t, problem.Files, 1)
			assert.Equal(t, "changes/rate-limit-api/proposal.md", problem.Files[0].Path)

			problem, applyErr = opts.Apply(ship.Overwrite)
			require.NoError(t, applyErr)
			assert.Nil(t, problem)
			return &ship.ScreenResult{Action: ship.Overwrite}, nil
		},
	)
	require.NoError(t, err)
	assert.Contains(t, landOut.String(), "merged rate-limit-api into")
	assert.Contains(t, landOut.String(), "closed: docs/decisions/rate-limit-api.md")
	assert.NotContains(t, landOut.String(), "next: good-vibes done")
	assert.NoDirExists(t, h.path("changes", "rate-limit-api"))
	backup := filepath.Join(h.dir, ".good-vibes", "runs", run.ID, "main-backup", "changes", "rate-limit-api")
	assert.Equal(t, edited, readTestFile(t, filepath.Join(backup, "proposal.md")))
	assert.Empty(t, gitIn(t, h.dir, "for-each-ref", "refs/good-vibes/rate-limit-api/"))
}

func TestApplyLandScreenOpenPRAutoClosedKeepsMainOnMain(t *testing.T) {
	t.Parallel()
	h, _ := setupPublishRepo(t)
	createRunBranchWithADR(t, h, "rate-limit-api", "Rate limit API", "main", nil)
	gitIn(t, h.dir, "checkout", "main")

	run, err := orchestrate.NewStore(h.dir).Latest("rate-limit-api")
	require.NoError(t, err)
	// Add a checkpoint ref to confirm OpenPR cleans up checkpoint refs while keeping the branch.
	branchSHA := gitIn(t, h.dir, "rev-parse", run.Branch)
	gitIn(t, h.dir, "update-ref", "refs/good-vibes/rate-limit-api/task-1", branchSHA)

	loaded, err := config.Load(config.Options{Dir: h.dir})
	require.NoError(t, err)
	cfg := loaded.Config
	cfg.Implement.Commit = config.CommitCheckpoint
	cfg.Implement.Final.Ship = []string{config.ShipAsk}
	cfg.Publish = config.PublishConfig{
		Provider: "github",
		Remote:   "origin",
		Draft:    true,
	}
	prov := newFakePublishProvider()
	var out bytes.Buffer

	err = cli.ShipWithPublishForTest(
		h.dir,
		cfg,
		run,
		true,
		strings.NewReader(""),
		&out,
		&out,
		func(config.PublishConfig) (publish.Provider, error) { return prov, nil },
		func(_ context.Context, opts ship.ScreenOptions) (*ship.ScreenResult, error) {
			require.NotNil(t, opts.OpenPR)
			assert.Equal(t, "Open draft PR against main", opts.PRLabel)
			prRes, openErr := opts.OpenPR()
			require.NoError(t, openErr)
			return &ship.ScreenResult{Action: ship.OpenPR, PR: &prRes}, nil
		},
	)
	require.NoError(t, err)

	assert.Equal(t, "main", gitIn(t, h.dir, "rev-parse", "--abbrev-ref", "HEAD"), "main checkout stays on main")
	assert.NoFileExists(t, h.path("docs", "decisions", "rate-limit-api.md"), "ADR stays on the run branch")
	require.Len(t, prov.created, 1)
	assert.Equal(t, "gv/rate-limit-api", prov.created[0].Head)
	assert.Equal(t, "main", prov.created[0].Base)
	assert.True(t, prov.created[0].Draft)
	assert.Equal(t, "Rate limit API", prov.created[0].Title)
	assert.Contains(t, prov.created[0].Body, "Need rate-limit-api.")
	assert.NotContains(t, prov.created[0].Body, "Docs:")
	assert.NotContains(t, prov.created[0].Body, "docs/decisions/rate-limit-api.md")
	assert.Contains(t, out.String(), "https://github.com/acme/widget/pull/11")

	saved, err := orchestrate.NewStore(h.dir).Latest("rate-limit-api")
	require.NoError(t, err)
	assert.Equal(t, branchSHA, saved.PublishedHead)
	require.NotNil(t, saved.PR)
	assert.Equal(t, 11, saved.PR.Number)
	assert.Empty(t, gitIn(t, h.dir, "for-each-ref", "refs/good-vibes/rate-limit-api/"))
	assert.NotEmpty(t, gitIn(t, h.dir, "for-each-ref", "refs/heads/gv/rate-limit-api"))
}

func TestApplyLandUnattendedPRAndSoftFail(t *testing.T) {
	t.Parallel()

	t.Run("opens PR when unattended", func(t *testing.T) {
		t.Parallel()
		h, _ := setupPublishRepo(t)
		createRunBranchWithADR(t, h, "rate-limit-api", "Rate limit API", "main", nil)
		gitIn(t, h.dir, "checkout", "main")

		run, err := orchestrate.NewStore(h.dir).Latest("rate-limit-api")
		require.NoError(t, err)

		loaded, err := config.Load(config.Options{Dir: h.dir})
		require.NoError(t, err)
		cfg := loaded.Config
		cfg.Implement.Commit = config.CommitCheckpoint
		cfg.Implement.Final.Ship = []string{config.ShipPR}
		cfg.Publish = config.PublishConfig{
			Provider: "github",
			Remote:   "origin",
			Draft:    true,
		}
		prov := newFakePublishProvider()
		var stdout, stderr bytes.Buffer

		err = cli.ShipWithPublishForTest(
			h.dir,
			cfg,
			run,
			false,
			strings.NewReader(""),
			&stdout,
			&stderr,
			func(config.PublishConfig) (publish.Provider, error) { return prov, nil },
			nil,
		)
		require.NoError(t, err)
		assert.Empty(t, stderr.String())
		assert.Contains(t, stdout.String(), "opened PR #11 for rate-limit-api")
		assert.Equal(t, "main", gitIn(t, h.dir, "rev-parse", "--abbrev-ref", "HEAD"))
		require.Len(t, prov.created, 1)
	})

	t.Run("soft-fails with warning on publish error", func(t *testing.T) {
		t.Parallel()
		h, _ := setupPublishRepo(t)
		createRunBranchWithADR(t, h, "rate-limit-api", "Rate limit API", "main", nil)
		gitIn(t, h.dir, "checkout", "main")

		run, err := orchestrate.NewStore(h.dir).Latest("rate-limit-api")
		require.NoError(t, err)

		loaded, err := config.Load(config.Options{Dir: h.dir})
		require.NoError(t, err)
		cfg := loaded.Config
		cfg.Implement.Commit = config.CommitCheckpoint
		cfg.Implement.Final.Ship = []string{config.ShipPR}
		cfg.Publish = config.PublishConfig{
			Provider: "github",
			Remote:   "origin",
			Draft:    true,
		}
		var stdout, stderr bytes.Buffer

		err = cli.ShipWithPublishForTest(
			h.dir,
			cfg,
			run,
			false,
			strings.NewReader(""),
			&stdout,
			&stderr,
			func(config.PublishConfig) (publish.Provider, error) {
				return nil, context.DeadlineExceeded
			},
			nil,
		)
		require.NoError(t, err, "unattended ship = pr must soft-fail without failing the run")
		assert.Contains(t, stderr.String(), "warning:")
		assert.Contains(t, stdout.String(), "good-vibes pr rate-limit-api")
		assert.NotEmpty(t, gitIn(t, h.dir, "for-each-ref", "refs/heads/gv/rate-limit-api"))
	})
}

func TestApplyLandScreenOpensPRForFeatureBranchAfterMerge(t *testing.T) {
	t.Parallel()
	h, _ := setupPublishRepo(t)
	createRunBranchWithADR(t, h, "rate-limit-api", "Rate limit API", "main", nil)
	gitIn(t, h.dir, "checkout", "-b", "feature/limits", "main")

	run, err := orchestrate.NewStore(h.dir).Latest("rate-limit-api")
	require.NoError(t, err)

	loaded, err := config.Load(config.Options{Dir: h.dir})
	require.NoError(t, err)
	cfg := loaded.Config
	cfg.Implement.Commit = config.CommitCheckpoint
	cfg.Implement.Final.Ship = []string{config.ShipAsk}
	cfg.Publish = config.PublishConfig{Provider: "github", Remote: "origin"}
	prov := newFakePublishProvider()
	var out bytes.Buffer

	err = cli.ShipWithPublishForTest(
		h.dir,
		cfg,
		run,
		true,
		strings.NewReader(""),
		&out,
		&out,
		func(config.PublishConfig) (publish.Provider, error) { return prov, nil },
		func(_ context.Context, opts ship.ScreenOptions) (*ship.ScreenResult, error) {
			require.NotNil(t, opts.OpenBranchPR)
			assert.Equal(t, "Open PR for feature/limits against main", opts.BranchPRLabel)
			problem, applyErr := opts.Apply(ship.Merge)
			require.NoError(t, applyErr)
			require.Nil(t, problem)
			prRes, openErr := opts.OpenBranchPR()
			require.NoError(t, openErr)
			return &ship.ScreenResult{Action: ship.Merge, PR: &prRes}, nil
		},
	)
	require.NoError(t, err)

	require.Len(t, prov.created, 1)
	assert.Equal(t, "feature/limits", prov.created[0].Head, "the PR comes from the branch the merge landed on")
	assert.Equal(t, "main", prov.created[0].Base)
	assert.Equal(t, "feature/limits", gitIn(t, h.dir, "rev-parse", "--abbrev-ref", "HEAD"))
	assert.NotContains(t, out.String(), "good-vibes pr rate-limit-api --current", "no hint once the PR is open")
}

func TestPublishCurrentBranchRefusesTheBaseBranch(t *testing.T) {
	t.Parallel()
	h, _ := setupPublishRepo(t)
	createRunBranchWithADR(t, h, "rate-limit-api", "Rate limit API", "main", nil)
	gitIn(t, h.dir, "checkout", "main")
	run, err := orchestrate.NewStore(h.dir).Latest("rate-limit-api")
	require.NoError(t, err)

	loaded, err := config.Load(config.Options{Dir: h.dir})
	require.NoError(t, err)
	cfg := loaded.Config
	cfg.Publish = config.PublishConfig{Provider: "github", Remote: "origin"}
	prov := newFakePublishProvider()
	var out bytes.Buffer

	err = cli.ShipWithPublishForTest(
		h.dir, cfg, run, true, strings.NewReader(""), &out, &out,
		func(config.PublishConfig) (publish.Provider, error) { return prov, nil },
		func(_ context.Context, opts ship.ScreenOptions) (*ship.ScreenResult, error) {
			_, openErr := opts.OpenBranchPR()
			require.Error(t, openErr)
			assert.Contains(t, openErr.Error(), "is the base branch")
			return &ship.ScreenResult{Action: ship.Keep}, nil
		},
	)
	require.NoError(t, err)
	assert.Empty(t, prov.created)
}

// shipRecipeConfig builds a done checkpoint run's config with an explicit
// recipe.
func shipRecipeConfig(steps ...string) config.Config {
	cfg := shipTestConfig(config.ShipAsk)
	cfg.Implement.Final.Ship = steps
	return cfg
}

func TestShipSignsThenMergesWithoutScreen(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	base, run := checkpointedRun(t, h)
	run.Status = orchestrate.Done
	require.NoError(t, orchestrate.NewStore(h.dir).Save(run))
	sshSigningKey(t, h)
	var out bytes.Buffer

	err := cli.ShipForTest(
		h.dir,
		shipRecipeConfig(config.ShipSign, config.ShipMerge),
		run,
		false,
		strings.NewReader(""),
		&out,
		&out,
	)
	require.NoError(t, err)

	assert.Contains(t, out.String(), "signed gv/rate-limit-api")
	assert.Contains(t, out.String(), "merged gv/rate-limit-api into")
	assertSignedHistory(t, h.dir, base, run.Branch)
	assert.FileExists(t, h.path("one.txt"))
	assert.FileExists(t, h.path("two.txt"))
	assert.NoDirExists(t, run.Worktree)
}

func TestShipSignsThenOpensPR(t *testing.T) {
	t.Parallel()
	h, _ := setupPublishRepo(t)
	createRunBranchWithADR(t, h, "rate-limit-api", "Rate limit API", "main", nil)
	store := orchestrate.NewStore(h.dir)
	run, err := store.Latest("rate-limit-api")
	require.NoError(t, err)
	// One checkpoint holds the branch's finished tree so sign can replay it.
	run.Checkpoints = []orchestrate.Checkpoint{{
		Name: "task-1", Tree: gitIn(t, h.dir, "rev-parse", run.Branch+"^{tree}"),
		Phase: 1, PhaseName: "API", Task: 1, Message: "Ship rate limit API",
		At: fixedNow.Format(time.RFC3339),
	}}
	run.BaseBranch = "main"
	require.NoError(t, store.Save(run))
	sshSigningKey(t, h)

	loaded, err := config.Load(config.Options{Dir: h.dir})
	require.NoError(t, err)
	cfg := loaded.Config
	cfg.Implement.Commit = config.CommitCheckpoint
	cfg.Implement.Final.Ship = []string{config.ShipSign, config.ShipPR}
	cfg.Publish = config.PublishConfig{Provider: "github", Remote: "origin", Draft: true}
	prov := newFakePublishProvider()
	var out bytes.Buffer

	err = cli.ShipWithPublishForTest(
		h.dir,
		cfg,
		run,
		false,
		strings.NewReader(""),
		&out,
		&out,
		func(config.PublishConfig) (publish.Provider, error) { return prov, nil },
		nil,
	)
	require.NoError(t, err)

	assert.Contains(t, out.String(), "signed "+run.Branch)
	require.Len(t, prov.created, 1, out.String())
	assert.Equal(t, run.Branch, prov.created[0].Head)
	assertSignedHistory(t, h.dir, run.Base, run.Branch)
	assert.Equal(t, "main", gitIn(t, h.dir, "rev-parse", "--abbrev-ref", "HEAD"))
}

func TestShipRecipeOpensScreenAtBlockingStep(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	run := untrackedChangeRun(t, h)
	edited := landingDesign + "\nA person's edit.\n"
	require.NoError(t, fsx.WriteFile(
		h.path("changes", "rate-limit-api", "design.md"),
		[]byte(edited),
	))
	var out bytes.Buffer

	err := cli.ShipScreenForTest(
		h.dir,
		shipRecipeConfig(config.ShipMerge),
		run,
		false,
		strings.NewReader(""),
		&out,
		&out,
		func(_ context.Context, opts ship.ScreenOptions) (*ship.ScreenResult, error) {
			require.NotNil(t, opts.Problem, "the screen opens at the merge that blocked")
			assert.True(t, opts.Problem.CanOverwrite)
			assert.Equal(t, ship.Merge, opts.Preselect)
			problem, applyErr := opts.Apply(ship.Overwrite)
			require.NoError(t, applyErr)
			require.Nil(t, problem)
			return &ship.ScreenResult{Action: ship.Merge}, nil
		},
	)
	require.NoError(t, err)

	assert.Contains(t, out.String(), "merged rate-limit-api into")
	assert.FileExists(t, h.path("work.txt"))
}

func TestShipRecipeWithoutTerminalPrintsFinishingCommand(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	run := untrackedChangeRun(t, h)
	require.NoError(t, fsx.WriteFile(
		h.path("changes", "rate-limit-api", "design.md"),
		[]byte(landingDesign+"\nA person's edit.\n"),
	))
	var out bytes.Buffer

	err := cli.ShipForTest(
		h.dir,
		shipRecipeConfig(config.ShipMerge),
		run,
		false,
		strings.NewReader(""),
		&out,
		&out,
	)
	require.NoError(t, err)

	assert.Contains(t, out.String(), "merge: good-vibes commit rate-limit-api --merge")
	assert.NotContains(t, out.String(), "merged rate-limit-api into")
	assert.NoFileExists(t, h.path("work.txt"), "the main checkout is untouched")
}

func TestShipMergeRefusesMergeCommitWhenBaseMoved(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	_, run := checkpointedRun(t, h)
	run.Status = orchestrate.Done
	run.BaseBranch = "main"
	repo := gitx.New(h.dir)
	_, err := orchestrate.NewStore(h.dir).Materialize(
		repo,
		run,
		orchestrate.MaterializeOptions{RemoveWorktree: true},
	)
	require.NoError(t, err)

	// The base moves after the last resync, the way a push during signing can
	// move it. The branch no longer fast-forwards.
	require.NoError(t, fsx.WriteFile(h.path("late.txt"), []byte("late\n")))
	h.git("add", "-A")
	h.git("commit", "-q", "-m", "move base after resync")
	movedTip := gitIn(t, h.dir, "rev-parse", "HEAD")

	var out, errOut bytes.Buffer
	err = cli.ShipRecipeForTest(
		h.dir,
		shipTestConfig(config.ShipMerge),
		run,
		false,
		&out,
		&errOut,
	)
	require.NoError(t, err)

	assert.Equal(t, movedTip, gitIn(t, h.dir, "rev-parse", "HEAD"), "main does not move")
	assert.Contains(t, errOut.String(), "cannot fast-forward")
	assert.Contains(t, out.String(), "good-vibes commit rate-limit-api --merge")
}

func TestShipMergeRefusesAnotherBaseBranch(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	_, run := checkpointedRun(t, h)
	run.Status = orchestrate.Done
	run.BaseBranch = "main"
	require.NoError(t, orchestrate.NewStore(h.dir).Save(run))
	h.git("checkout", "-q", "-b", "sidework")
	mainTip := gitIn(t, h.dir, "rev-parse", "main")

	var out, errOut bytes.Buffer
	err := cli.ShipForTest(
		h.dir,
		shipTestConfig(config.ShipMerge),
		run,
		false,
		strings.NewReader(""),
		&out,
		&errOut,
	)
	require.NoError(t, err)

	assert.Contains(t, errOut.String(), "on sidework, not main")
	assert.Equal(t, mainTip, gitIn(t, h.dir, "rev-parse", "main"), "the base branch does not move")
	assert.Equal(t, "sidework", gitIn(t, h.dir, "rev-parse", "--abbrev-ref", "HEAD"))
	assert.Contains(t, out.String(), "good-vibes commit rate-limit-api --merge")
}

func TestShipMergeThenPush(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	_, run := checkpointedRun(t, h)
	run.Status = orchestrate.Done
	run.BaseBranch = "main"
	require.NoError(t, orchestrate.NewStore(h.dir).Save(run))

	bare := filepath.Join(t.TempDir(), "remote.git")
	gitIn(t, h.dir, "init", "--bare", bare)
	gitIn(t, h.dir, "remote", "add", "origin", bare)
	gitIn(t, h.dir, "push", "-u", "origin", "main")
	gitIn(t, bare, "symbolic-ref", "HEAD", "refs/heads/main")

	var out bytes.Buffer
	err := cli.ShipForTest(
		h.dir,
		shipRecipeConfig(config.ShipMerge, config.ShipPush),
		run,
		false,
		strings.NewReader(""),
		&out,
		&out,
	)
	require.NoError(t, err)

	assert.Contains(t, out.String(), "merged gv/rate-limit-api into")
	assert.Contains(t, out.String(), "pushed main to origin")
	assert.Equal(
		t,
		gitIn(t, h.dir, "rev-parse", "main"),
		gitIn(t, bare, "rev-parse", "refs/heads/main"),
		"push sends the merged base branch",
	)
}
