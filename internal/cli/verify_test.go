package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/gate"
	"github.com/kalverra/good-vibes/internal/orchestrate"
)

const verifySlug = "rate-limit-api"

const verifyConfig = `
[implement.verify]
parallel = false

[implement.verify.env]
GV_PROFILE = "pinned"

[[implement.verify.checks]]
name = "test"
run = 'printf ran >> .good-vibes/tmp/ran.txt'

[[implement.verify.checks]]
name = "env"
run = 'printf "%s\n" "$GV_PROFILE" "$TMPDIR"'
`

// verifyFixture is a git project with a config, a run worktree, and a saved run.
type verifyFixture struct {
	h        *harness
	store    *orchestrate.Store
	run      *orchestrate.Run
	worktree string
}

// newVerifyFixture creates a project and a run that owns one worktree. The
// config pins GV_PROFILE and points TMPDIR inside the worktree, so a check can
// show which environment it ran in.
func newVerifyFixture(t *testing.T) *verifyFixture {
	t.Helper()
	h := newHarness(t)
	require.NoError(t, fsx.WriteFile(h.path("good-vibes.toml"), []byte(verifyConfig)))
	require.NoError(t, fsx.WriteFile(h.path(".gitignore"), []byte(".good-vibes/\n")))
	h.git("init", "-q")
	h.git("add", "-A")
	h.git("commit", "-q", "-m", "base")

	worktree := h.path(".good-vibes", "worktrees", verifySlug)
	require.NoError(t, os.MkdirAll(filepath.Dir(worktree), 0o750))
	h.git("worktree", "add", "-b", "gv/"+verifySlug, worktree, "HEAD")

	store := orchestrate.NewStore(h.dir)
	run, err := store.New(verifySlug, "careful", fixedNow)
	require.NoError(t, err)
	run.Worktree = worktree
	run.Branch = "gv/" + verifySlug
	run.Base = gitIn(t, h.dir, "rev-parse", "HEAD")
	run.EnvProfile = orchestrate.BuildEnvProfile(worktree, nil)
	run.Cursor = orchestrate.Cursor{Phase: 2, Task: 3}
	require.NoError(t, store.Save(run))
	return &verifyFixture{h: h, store: store, run: run, worktree: worktree}
}

// records reads the run's stored check passes.
func (f *verifyFixture) records(t *testing.T) []gate.Record {
	t.Helper()
	entries, err := os.ReadDir(f.store.ChecksDir(f.run.ID))
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		require.NoError(t, err)
	}
	records := make([]gate.Record, 0, len(entries))
	for _, entry := range entries {
		content, err := os.ReadFile(filepath.Join(f.store.ChecksDir(f.run.ID), entry.Name()))
		require.NoError(t, err)
		var record gate.Record
		require.NoError(t, json.Unmarshal(content, &record))
		records = append(records, record)
	}
	return records
}

func TestVerifyFindsRunWorktree(t *testing.T) {
	t.Parallel()
	f := newVerifyFixture(t)
	f.h.dir = f.worktree

	out := f.h.mustRun("verify", "test")

	assert.Contains(t, out, "### test (passed")
	assert.NotContains(t, out, "reused")
	assert.FileExists(t, filepath.Join(f.worktree, ".good-vibes", "tmp", "ran.txt"))

	records := f.records(t)
	require.Len(t, records, 1)
	assert.Equal(t, "test", records[0].Check)
	assert.Equal(t, "agent p2 t3", records[0].Source, "the record names the phase and task")
}

func TestVerifyUsesRunEnvironment(t *testing.T) {
	t.Parallel()
	f := newVerifyFixture(t)
	f.h.dir = f.worktree

	out := f.h.mustRun("verify", "env")

	assert.Contains(t, out, "### env (passed")
	assert.Contains(t, out, "pinned")
	assert.Contains(t, out, filepath.Join(f.worktree, ".good-vibes", "tmp"),
		"the command sees the profile's temp folder")
}

func TestVerifyFindsLaneWorktree(t *testing.T) {
	t.Parallel()
	f := newVerifyFixture(t)
	laneBranch := "gv/" + verifySlug + "-p1"
	laneDir := f.h.path(".good-vibes", "worktrees", verifySlug+"-p1")
	f.h.git("worktree", "add", "-b", laneBranch, laneDir, "HEAD")
	f.run.Group = &orchestrate.GroupState{
		Name: "group",
		Base: f.run.Base,
		Lanes: []orchestrate.LaneState{{
			Status:     orchestrate.LaneRunning,
			Branch:     laneBranch,
			Worktree:   laneDir,
			EnvProfile: orchestrate.BuildEnvProfile(laneDir, nil),
			Phase:      4,
			Task:       5,
		}},
	}
	require.NoError(t, f.store.Save(f.run))
	f.h.dir = laneDir

	out := f.h.mustRun("verify", "env")

	assert.Contains(t, out, "### env (passed")
	assert.Contains(t, out, filepath.Join(laneDir, ".good-vibes", "tmp"),
		"the lane worktree's own temp folder wins")
	records := f.records(t)
	require.Len(t, records, 1)
	assert.Equal(t, "agent p4 t5", records[0].Source, "the lane's own phase and task name the pass")
}

func TestVerifyFindsRunFromSubdirectory(t *testing.T) {
	t.Parallel()
	f := newVerifyFixture(t)
	sub := filepath.Join(f.worktree, "internal", "deep")
	require.NoError(t, os.MkdirAll(sub, 0o750))
	f.h.dir = sub

	out := f.h.mustRun("verify", "test")

	assert.Contains(t, out, "### test (passed")
	assert.FileExists(t, filepath.Join(f.worktree, ".good-vibes", "tmp", "ran.txt"),
		"the check runs at the worktree root")
	require.Len(t, f.records(t), 1)
}

func TestVerifyOutsideRunRunsPlainChecks(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	require.NoError(t, fsx.WriteFile(h.path("good-vibes.toml"), []byte(verifyConfig)))
	require.NoError(t, fsx.WriteFile(h.path(".gitignore"), []byte(".good-vibes/\n")))
	h.git("init", "-q")
	h.git("add", "-A")
	h.git("commit", "-q", "-m", "base")

	out := h.mustRun("verify", "env")

	assert.Contains(t, out, "### env (passed")
	assert.NotContains(t, out, "pinned", "outside a run the current environment has no profile pins")
	assert.NoDirExists(t, h.path(".good-vibes", "runs"), "no run means nothing is recorded")
}

func TestVerifyRejectsUnknownCheck(t *testing.T) {
	t.Parallel()
	f := newVerifyFixture(t)
	f.h.dir = f.worktree

	err := f.h.run("verify", "missing")

	require.Error(t, err)
	assert.Contains(t, err.Error(), `no check named "missing"`)
	assert.Contains(t, err.Error(), "test")
}

func TestVerifyPassIsReusedByNextGate(t *testing.T) {
	t.Parallel()
	f := newVerifyFixture(t)
	f.h.dir = f.worktree
	f.h.mustRun("verify", "test")

	loaded, err := config.Load(config.Options{
		Dir:            f.worktree,
		UserConfigPath: filepath.Join(f.worktree, "absent.toml"),
		Environ:        []string{},
	})
	require.NoError(t, err)
	pins := loaded.Config.Implement.Verify.Env
	result := gate.Run(t.Context(), gate.Options{
		Dir:    f.worktree,
		Config: config.VerifyConfig{Checks: loaded.Config.Implement.Verify.Checks[0:1]},
		Env:    orchestrate.CommandEnv(f.run.EnvProfile, pins),
		KeyEnv: orchestrate.KeyEnv(f.run.EnvProfile, pins),
		Store:  gate.NewFileStore(f.store.ChecksDir(f.run.ID)),
	})

	require.True(t, result.Passed())
	require.Len(t, result.Checks, 1)
	require.NotNil(t, result.Checks[0].Reused, "the gate reuses the agent's pass")
	assert.Equal(t, "agent p2 t3", result.Checks[0].Reused.Source)
	assert.Contains(t, result.Log(), "reused from agent p2 t3")
	content, err := os.ReadFile(filepath.Join(f.worktree, ".good-vibes", "tmp", "ran.txt"))
	require.NoError(t, err)
	assert.Equal(t, "ran", string(content), "the reused check did not run again")
}

func TestVerifyExecUsesRunEnvironmentWithoutRecording(t *testing.T) {
	t.Parallel()
	f := newVerifyFixture(t)
	f.h.dir = f.worktree

	out := f.h.mustRun("verify", "--exec", "--", `printf '%s\n' "$GV_PROFILE" "$TMPDIR"`)

	assert.Contains(t, out, "pinned")
	assert.Contains(t, out, filepath.Join(f.worktree, ".good-vibes", "tmp"))
	assert.Empty(t, f.records(t), "an ad-hoc command is not recorded")
}

func TestVerifyExecReportsFailure(t *testing.T) {
	t.Parallel()
	f := newVerifyFixture(t)
	f.h.dir = f.worktree

	require.Error(t, f.h.run("verify", "--exec", "--", "false"))
}

func TestVerifyExecKeepsArgumentBoundaries(t *testing.T) {
	t.Parallel()
	f := newVerifyFixture(t)
	f.h.dir = f.worktree

	out := f.h.mustRun("verify", "--exec", "--", "printf", "%s\n", "two words")

	assert.Contains(t, out, "two words")
}

func TestVerifyExecRunsOneShellCommand(t *testing.T) {
	t.Parallel()
	f := newVerifyFixture(t)
	f.h.dir = f.worktree

	out := f.h.mustRun("verify", "--exec", "--", "printf ran; printf done")

	assert.Contains(t, out, "randone", "a single argument still runs through the shell")
}
