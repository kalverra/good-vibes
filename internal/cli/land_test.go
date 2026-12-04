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

	"github.com/kalverra/good-vibes/internal/cli"
	"github.com/kalverra/good-vibes/internal/closing"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/gitx"
	agent "github.com/kalverra/good-vibes/internal/harness"
	"github.com/kalverra/good-vibes/internal/orchestrate"
	"github.com/kalverra/good-vibes/internal/publish"
	"github.com/kalverra/good-vibes/internal/ship"
	"github.com/kalverra/good-vibes/internal/testkit"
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

// TestImplementShipsThroughTheLandHook covers the cli wire between implement
// and ship: the run finishes, ship opens the injected landing screen, lands the
// branch, and implement prints the run report after it.
func TestImplementShipsThroughTheLandHook(t *testing.T) {
	t.Parallel()
	testkit.WholeRun(t)
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()
	require.NoError(t, fsx.WriteFile(h.path("good-vibes.toml"), []byte(`
default_harness = "claude"

[implement]
style = "orchestrated"
review_cadence = "change"

[implement.final]
ship = ["ask"]

[implement.verify]
auto_fix = false
`)))
	h.git("init", "-q", "-b", "main")
	h.git("add", "-A")
	h.git("commit", "-q", "-m", "base")

	h.adapter = &fakeAdapter{onRun: func(req agent.Request) (agent.Result, error) {
		if req.Step.Kind == orchestrate.StepFinalReview {
			require.NoError(t, fsx.WriteFile(
				req.Step.Output,
				[]byte("---\nverdict: approve\n---\n"),
			))
			return agent.Result{}, nil
		}
		if req.Step.Output != "" {
			require.NoError(t, fsx.WriteFile(req.Step.Output, []byte("done\n")))
		}
		require.NoError(t, fsx.WriteFile(
			filepath.Join(req.Dir, "changes/rate-limit-api/design.md"),
			[]byte(strings.ReplaceAll(implementDesign, "- [ ]", "- [x]")),
		))
		return agent.Result{}, nil
	}}

	opened := false
	h.land = func(_ context.Context, opts ship.ScreenOptions) (*ship.ScreenResult, error) {
		opened = true
		problem, err := opts.Apply(ship.Merge)
		require.NoError(t, err)
		require.Nil(t, problem)
		return &ship.ScreenResult{Action: ship.Merge}, nil
	}

	out := h.mustRun("implement", "rate-limit-api", "--no-pick")

	assert.True(t, opened, "implement opens the landing screen through App.Land")
	assert.Contains(t, out, "merged rate-limit-api into")
	assert.Contains(t, out, "closed: docs/decisions/rate-limit-api.md")
	assert.Contains(t, out, "✓ rate-limit-api done", "implement prints the report after the landing")
}

// TestCommitMergeUsesTheLandScreen covers commit --merge when a person can
// answer: the injected screen resolves stale change files, and a person who
// declines gets the command to land later.
func TestCommitMergeUsesTheLandScreen(t *testing.T) {
	t.Parallel()

	t.Run("accepts the overwrite and lands", func(t *testing.T) {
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
	})

	t.Run("declines and names the land command", func(t *testing.T) {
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
	})

	t.Run("reports a signed branch on a blocker", func(t *testing.T) {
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
	})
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

// TestCommitMergeWithoutAScreenRefusesTheDirtyTree covers commit --merge when
// nobody can be asked: it leaves a person's edits and the branch alone.
func TestCommitMergeWithoutAScreenRefusesTheDirtyTree(t *testing.T) {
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

// TestShipPrintsTheRecipeCommandsWithoutAScreen covers the only output a
// person sees when a recipe stops on a dirty tree: the commands that finish
// the remaining steps, signed when the run commits signed.
func TestShipPrintsTheRecipeCommandsWithoutAScreen(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		commit    string
		wantMerge string
	}{
		{
			name:      "checkpoint commits",
			commit:    config.CommitCheckpoint,
			wantMerge: "merge: good-vibes commit rate-limit-api --merge",
		},
		{
			name:      "signed commits",
			commit:    config.CommitSign,
			wantMerge: "merge: good-vibes commit rate-limit-api --sign --merge",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			h := newHarness(t)
			run := codeChangeRun(t, h)
			run.BaseBranch = "main"
			require.NoError(t, orchestrate.NewStore(h.dir).Save(run))
			if tt.commit == config.CommitSign {
				// Sign mode skips the replay, so the branch needs its commit.
				h.git("-C", run.Worktree, "add", "-A")
				h.git("-C", run.Worktree, "commit", "-q", "-m", "Change code")
			}
			require.NoError(t, fsx.WriteFile(
				h.path("code.txt"),
				[]byte("local-one\ntwo\nthree\nfour\nfive\n"),
			))

			cfg := config.Config{Implement: config.ImplementConfig{
				Commit: tt.commit,
				Final: config.FinalConfig{Ship: []string{
					config.ShipMerge,
					config.ShipPush,
				}},
			}}
			var out bytes.Buffer
			err := cli.ShipForTest(
				h.dir,
				cfg,
				run,
				false,
				strings.NewReader(""),
				&out,
				&out,
			)
			require.NoError(t, err)

			assert.Contains(t, out.String(), tt.wantMerge)
			assert.Contains(t, out.String(), "push: git push -u origin main")
			assert.Equal(
				t,
				"local-one\ntwo\nthree\nfour\nfive\n",
				readTestFile(t, h.path("code.txt")),
				"a stopped recipe leaves the person's edits alone",
			)
		})
	}
}

// TestPRReplaysCheckpointsBeforePublishing covers the cli wire into ship's
// replay: pr writes the branch from the run's checkpoints before it publishes.
func TestPRReplaysCheckpointsBeforePublishing(t *testing.T) {
	t.Parallel()
	testkit.WholeRun(t)
	h, bare := setupPublishRepo(t)
	prov := newFakePublishProvider()
	h.publishProvider = func(config.PublishConfig) (publish.Provider, error) {
		return prov, nil
	}

	base := gitIn(t, h.dir, "rev-parse", "main")
	worktreeDir := h.path(".good-vibes", "worktrees", "rate-limit-api")
	worktree, err := gitx.New(h.dir).EnsureWorktree(worktreeDir, "gv/rate-limit-api", base)
	require.NoError(t, err)
	require.NoError(t, fsx.WriteFile(
		filepath.Join(worktreeDir, "changes", "rate-limit-api", "proposal.md"),
		[]byte(landingProposal),
	))
	require.NoError(t, fsx.WriteFile(
		filepath.Join(worktreeDir, "changes", "rate-limit-api", "design.md"),
		[]byte(landingDesign),
	))
	snapshot, err := worktree.Snapshot("refs/good-vibes/rate-limit-api/task-1", "First task")
	require.NoError(t, err)

	store := orchestrate.NewStore(h.dir)
	run, err := store.New("rate-limit-api", "", fixedNow)
	require.NoError(t, err)
	run.Branch = "gv/rate-limit-api"
	run.Base = base
	run.BaseBranch = "main"
	run.Worktree = worktreeDir
	run.Status = orchestrate.Done
	run.Checkpoints = []orchestrate.Checkpoint{{
		Name: "task-1", Ref: snapshot.Ref, Commit: snapshot.Commit, Tree: snapshot.Tree,
		Message: "First task", Task: 1, Phase: 1,
	}}
	require.NoError(t, store.Save(run))

	out := h.mustRun("pr", "rate-limit-api")

	assert.Contains(t, out, "committed gv/rate-limit-api")
	assert.Contains(t, out, "opened PR #11 for rate-limit-api")
	assert.Less(
		t,
		strings.Index(out, "committed gv/rate-limit-api"),
		strings.Index(out, "opened PR #11"),
		"the replay writes the branch before the push",
	)
	require.Len(t, prov.created, 1)
	assert.Equal(t, "gv/rate-limit-api", prov.created[0].Head)
	assert.Equal(
		t,
		gitIn(t, h.dir, "rev-parse", "refs/heads/gv/rate-limit-api"),
		gitIn(t, bare, "rev-parse", "refs/heads/gv/rate-limit-api"),
		"the replayed branch reached the remote",
	)
	assert.NoDirExists(t, worktreeDir)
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
		CommitSubject: "docs: close rate-limit-api into ADR",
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

// TestAutoClosedLandingCleansUpAndNamesTheADR covers the cli output after an
// auto-closed run lands: the change folder is pruned, the refs are cleaned up,
// and the report names the ADR instead of telling a person to run done.
func TestAutoClosedLandingCleansUpAndNamesTheADR(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	run := autoClosedRun(t, h)

	out := h.mustRun("commit", "rate-limit-api", "--merge")

	assert.Contains(t, out, "merged rate-limit-api into")
	assert.Contains(t, out, "closed: docs/decisions/rate-limit-api.md")
	assert.NotContains(t, out, "next: good-vibes done")
	assert.FileExists(t, h.path("docs", "decisions", "rate-limit-api.md"))
	assert.NoDirExists(t, h.path("changes", "rate-limit-api"), "empty change folder is pruned")
	backup := filepath.Join(h.dir, ".good-vibes", "runs", run.ID, "main-backup", "changes", "rate-limit-api")
	assert.FileExists(t, filepath.Join(backup, "proposal.md"))
	assert.FileExists(t, filepath.Join(backup, "design.md"))
	assert.Empty(t, gitIn(t, h.dir, "for-each-ref", "refs/good-vibes/rate-limit-api/"))
	assert.Empty(t, gitIn(t, h.dir, "for-each-ref", "refs/heads/rate-limit-api"))
}
