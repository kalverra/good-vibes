package cli_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/gate"
	"github.com/kalverra/good-vibes/internal/gitx"
	"github.com/kalverra/good-vibes/internal/orchestrate"
)

const verifySlug = "rate-limit-api"

// verifyEnvPins is what the run bakes into its saved profile when it starts.
var verifyEnvPins = map[string]string{"GV_PROFILE": "pinned"}

const verifyConfig = `
[implement.profiles.careful]
review_cadence = "task"

[implement.verify]
parallel = false

[implement.verify.env]
GV_PROFILE = "pinned"

[[implement.verify.checks]]
name = "test"
run = 'printf ran >> "$TMPDIR/ran.txt"'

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
// config pins GV_PROFILE and the profile points TMPDIR at the worktree's
// sibling temp folder, so a check can show which environment it ran in.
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
	run.EnvProfile = orchestrate.BuildEnvProfile(worktree, verifyEnvPins)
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

// fixerConfig lists the reader before the fixing check that writes the file it
// needs, so only the gate's own ordering can make a selected pair pass.
const fixerConfig = `
[implement.profiles.careful]
review_cadence = "task"

[implement.verify]
parallel = false

[implement.verify.env]
GV_PROFILE = "pinned"

[[implement.verify.checks]]
name = "test"
run = 'test -f gen/out.go && printf read >> "$TMPDIR/read.txt"'

[[implement.verify.checks]]
name = "generate"
run = 'mkdir -p gen && printf "generated\n" > gen/out.go'
fix = true
paths = ["gen/**"]
`

// newFixerFixture swaps the run worktree's config for one with a fixing check.
func newFixerFixture(t *testing.T) *verifyFixture {
	t.Helper()
	f := newVerifyFixture(t)
	require.NoError(t, fsx.WriteFile(filepath.Join(f.worktree, "good-vibes.toml"), []byte(fixerConfig)))
	return f
}

func TestVerifyFindsRunWorktree(t *testing.T) {
	t.Parallel()
	f := newVerifyFixture(t)
	f.h.dir = f.worktree

	out := f.h.mustRun("verify", "test")

	assert.Contains(t, out, "### test (passed")
	assert.NotContains(t, out, "reused")
	assert.FileExists(t, filepath.Join(gitx.WorktreeTemp(f.worktree), "ran.txt"))

	records := f.records(t)
	require.Len(t, records, 1)
	assert.Equal(t, "test", records[0].Check)
	assert.Equal(t, "agent p2 t3", records[0].Source, "the record names the phase and task")
}

func TestVerifyReadsLocalChecksFromMainCheckout(t *testing.T) {
	t.Parallel()
	f := newVerifyFixture(t)
	local := `
[change]
dir = "local-changes"

[[implement.verify.checks]]
name = "local-only"
run = 'printf local >> "$TMPDIR/local.txt"'
`
	require.NoError(t, fsx.WriteFile(f.h.path(config.LocalFile), []byte(local)))
	f.h.dir = f.worktree

	out := f.h.mustRun("verify", "local-only")

	assert.Contains(t, out, "### local-only (passed")
	assert.FileExists(t, filepath.Join(gitx.WorktreeTemp(f.worktree), "local.txt"),
		"the check the main checkout's local file names runs in the worktree")

	shown := f.h.mustRun("config", "show")
	assert.NotContains(t, shown, "local-changes", "config show in a worktree keeps the local layer out")
	assert.NotContains(t, shown, "local-only")
}

func TestVerifyUsesRunEnvironment(t *testing.T) {
	t.Parallel()
	f := newVerifyFixture(t)
	f.h.dir = f.worktree

	out := f.h.mustRun("verify", "env")

	assert.Contains(t, out, "### env (passed")
	assert.Contains(t, out, "pinned")
	assert.Contains(t, out, gitx.WorktreeTemp(f.worktree),
		"the command sees the profile's sibling temp folder")
}

func TestVerifyKeepsSavedProfileAfterConfigEdit(t *testing.T) {
	t.Parallel()
	f := newVerifyFixture(t)
	f.h.dir = f.worktree
	edited := strings.Replace(verifyConfig, `GV_PROFILE = "pinned"`, `GV_PROFILE = "edited"`, 1)
	require.NoError(t, fsx.WriteFile(filepath.Join(f.worktree, "good-vibes.toml"), []byte(edited)))

	out := f.h.mustRun("verify", "env")

	assert.Contains(t, out, "pinned", "the saved profile wins over a mid-run config edit")
	assert.NotContains(t, out, "edited")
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
			EnvProfile: orchestrate.BuildEnvProfile(laneDir, verifyEnvPins),
			Phase:      4,
			Task:       5,
		}},
	}
	require.NoError(t, f.store.Save(f.run))
	f.h.dir = laneDir

	out := f.h.mustRun("verify", "env")

	assert.Contains(t, out, "### env (passed")
	assert.Contains(t, out, gitx.WorktreeTemp(laneDir),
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
	assert.FileExists(t, filepath.Join(gitx.WorktreeTemp(f.worktree), "ran.txt"),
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

func TestVerifyRunsOnlySelectedChecks(t *testing.T) {
	t.Parallel()
	f := newFixerFixture(t)
	f.h.dir = f.worktree

	require.Error(t, f.h.run("verify", "test"), "the reader needs the fixer's output")

	assert.NoFileExists(t, filepath.Join(f.worktree, "gen", "out.go"),
		"selecting the reader does not run the unrequested fixer")
	assert.Empty(t, f.records(t), "a failed check leaves no pass")
}

func TestVerifyRunsSelectedChecksInConfigOrder(t *testing.T) {
	t.Parallel()
	f := newFixerFixture(t)
	f.h.dir = f.worktree

	out := f.h.mustRun("verify", "generate", "test")

	require.Less(t, strings.Index(out, "### test"), strings.Index(out, "### generate"),
		"the log follows config order, not the order the names were given")
	assert.FileExists(t, filepath.Join(gitx.WorktreeTemp(f.worktree), "read.txt"),
		"the fixing check runs before the selected reader")
	assert.Len(t, f.records(t), 2)
}

func TestVerifyFixingCheckPassFeedsTheTaskGate(t *testing.T) {
	t.Parallel()
	f := newFixerFixture(t)
	f.h.dir = f.worktree

	out := f.h.mustRun("verify", "generate")

	assert.Contains(t, out, "### generate (passed")
	assert.Contains(t, out, "Changed: gen/out.go")
	records := f.records(t)
	require.Len(t, records, 1)
	assert.Equal(t, "generate", records[0].Check)
	assert.Equal(t, []string{"gen/out.go"}, records[0].Changed)
	assert.Equal(t, "agent p2 t3", records[0].Source)

	taskGate := gate.Run(context.Background(), gate.Options{
		Dir: f.worktree,
		Config: config.VerifyConfig{Checks: []config.CheckConfig{{
			Name:  "generate",
			Run:   `mkdir -p gen && printf "generated\n" > gen/out.go`,
			Fix:   true,
			Paths: []string{"gen/**"},
		}}},
		Changed: []string{"gen/out.go"},
		Env:     orchestrate.CommandEnv(f.run.EnvProfile, nil),
		KeyEnv:  orchestrate.KeyEnv(f.run.EnvProfile, nil),
		Store:   gate.NewFileStore(f.store.ChecksDir(f.run.ID)),
	})

	require.True(t, taskGate.Passed(), taskGate.Log())
	require.NotNil(t, taskGate.Checks[0].Reused, "the task gate reuses the worker's pass")
	assert.Equal(t, "agent p2 t3", taskGate.Checks[0].Reused.Source)
	assert.Equal(t, []string{"gen/out.go"}, taskGate.Checks[0].Changed)
	assert.Contains(t, taskGate.Log(), "reused from agent p2 t3")
	assert.Contains(t, taskGate.Log(), "Changed: gen/out.go")
}

func TestVerifyExecUsesRunEnvironmentWithoutRecording(t *testing.T) {
	t.Parallel()
	f := newVerifyFixture(t)
	f.h.dir = f.worktree

	out := f.h.mustRun("verify", "--exec", "--", `printf '%s\n' "$GV_PROFILE" "$TMPDIR"`)

	assert.Contains(t, out, "pinned")
	assert.Contains(t, out, gitx.WorktreeTemp(f.worktree))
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
