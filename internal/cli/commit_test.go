package cli_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/gitx"
	"github.com/kalverra/good-vibes/internal/orchestrate"
)

// checkpointedRun creates a git project with a run that has two checkpoints.
func checkpointedRun(t *testing.T, h *harness) (base string, run *orchestrate.Run) {
	t.Helper()
	h.mustRun("init")
	require.NoError(t, fsx.WriteFile(h.path("base.txt"), []byte("base\n")))
	h.git("init", "-q", "-b", "main")
	h.git("add", "-A")
	h.git("commit", "-q", "-m", "base")
	base = gitIn(t, h.dir, "rev-parse", "HEAD")

	store := orchestrate.NewStore(h.dir)
	store.Now = func() time.Time { return fixedNow }
	run, err := store.New("rate-limit-api", "careful", fixedNow)
	require.NoError(t, err)
	run.Branch = "gv/rate-limit-api"
	run.Base = base
	run.Status = orchestrate.Stopped
	worktreeDir := h.path(".good-vibes", "worktrees", "rate-limit-api")
	worktree, err := gitx.New(h.dir).EnsureWorktree(worktreeDir, run.Branch, base)
	require.NoError(t, err)
	run.Worktree = worktreeDir

	require.NoError(t, fsx.WriteFile(filepath.Join(worktreeDir, "one.txt"), []byte("one\n")))
	first, err := worktree.Snapshot("refs/good-vibes/rate-limit-api/task-1", "Add one")
	require.NoError(t, err)
	require.NoError(t, fsx.WriteFile(filepath.Join(worktreeDir, "two.txt"), []byte("two\n")))
	second, err := worktree.Snapshot("refs/good-vibes/rate-limit-api/task-2", "Add two")
	require.NoError(t, err)

	run.Checkpoints = []orchestrate.Checkpoint{
		{
			Name: "task-1", Ref: first.Ref, Commit: first.Commit, Tree: first.Tree,
			Phase: 1, PhaseName: "Storage", Task: 1, Message: "Add one", At: fixedNow.Format(time.RFC3339),
		},
		{
			Name: "task-2", Ref: second.Ref, Commit: second.Commit, Tree: second.Tree,
			Phase: 2, PhaseName: "API", Task: 2, Message: "Add two", At: fixedNow.Format(time.RFC3339),
		},
	}
	require.NoError(t, store.Save(run))
	return base, run
}

const landingProposal = `---
slug: rate-limit-api
status: designed
created: "2026-10-28"
---
# Rate limit the API

## Context

Clients hammer the API.

## Goals and non-goals

Add per-key limits.

## Decision

Add per-key limits.
`

const landingDesign = `# Design: Rate limit the API

## Context

Traffic is uneven.

## Approach

Count per key.

## Verification

Integration test.

## Risks

Limits can be too tight.

## TODO

### Phase 1: Storage

- [ ] First task
- [ ] Docs: none (test)
`

// finishedWorktreeRun creates a project with a done run whose worktree has
// all tasks ticked and a phase handoff.
func finishedWorktreeRun(t *testing.T, h *harness) (base string, run *orchestrate.Run) {
	t.Helper()
	h.mustRun("init")
	require.NoError(t, fsx.WriteFile(
		h.path("changes", "rate-limit-api", "proposal.md"),
		[]byte(landingProposal),
	))
	require.NoError(t, fsx.WriteFile(
		h.path("changes", "rate-limit-api", "design.md"),
		[]byte(landingDesign),
	))
	h.git("init", "-q", "-b", "main")
	h.git("add", "-A")
	h.git("commit", "-q", "-m", "base")
	base = gitIn(t, h.dir, "rev-parse", "HEAD")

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
		filepath.Join(worktreeDir, "changes", "rate-limit-api", "proposal.md"),
		[]byte(strings.Replace(landingProposal, "status: designed", "status: implementing", 1)),
	))
	require.NoError(t, fsx.WriteFile(
		filepath.Join(worktreeDir, "changes", "rate-limit-api", "design.md"),
		[]byte(strings.ReplaceAll(landingDesign, "- [ ]", "- [x]")),
	))
	require.NoError(t, fsx.WriteFile(
		filepath.Join(worktreeDir, "changes", "rate-limit-api", "handoffs", "phase-1.md"),
		[]byte("# Phase 1: Storage\n\n## Done\n\nWork landed.\n"),
	))
	require.NoError(t, fsx.WriteFile(filepath.Join(worktreeDir, "work.txt"), []byte("work\n")))

	snapshot, err := worktree.Snapshot("refs/good-vibes/rate-limit-api/task-1", "First task")
	require.NoError(t, err)
	run.Checkpoints = []orchestrate.Checkpoint{{
		Name: "task-1", Ref: snapshot.Ref, Commit: snapshot.Commit, Tree: snapshot.Tree,
		Phase: 1, PhaseName: "Storage", Task: 1, Message: "First task",
		At: fixedNow.Format(time.RFC3339),
	}}
	require.NoError(t, store.Save(run))
	return base, run
}

// untrackedChangeRun creates a done run whose branch adds a change folder that
// the main tree still has untracked. The run records the main copy's hashes,
// the way setup does, so landing can tell it from a person's edit.
func untrackedChangeRun(t *testing.T, h *harness) *orchestrate.Run {
	t.Helper()
	h.mustRun("init")
	require.NoError(t, fsx.WriteFile(h.path("base.txt"), []byte("base\n")))
	h.git("init", "-q", "-b", "main")
	h.git("add", "-A")
	h.git("commit", "-q", "-m", "base")
	base := gitIn(t, h.dir, "rev-parse", "HEAD")

	require.NoError(t, fsx.WriteFile(
		h.path("changes", "rate-limit-api", "proposal.md"),
		[]byte(landingProposal),
	))
	require.NoError(t, fsx.WriteFile(
		h.path("changes", "rate-limit-api", "design.md"),
		[]byte(landingDesign),
	))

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
		filepath.Join(worktreeDir, "changes", "rate-limit-api", "proposal.md"),
		[]byte(strings.Replace(landingProposal, "status: designed", "status: implementing", 1)),
	))
	require.NoError(t, fsx.WriteFile(
		filepath.Join(worktreeDir, "changes", "rate-limit-api", "design.md"),
		[]byte(strings.ReplaceAll(landingDesign, "- [ ]", "- [x]")),
	))
	require.NoError(t, fsx.WriteFile(
		filepath.Join(worktreeDir, "changes", "rate-limit-api", "handoffs", "phase-1.md"),
		[]byte("# Phase 1: Storage\n\n## Done\n\nWork landed.\n"),
	))
	require.NoError(t, fsx.WriteFile(filepath.Join(worktreeDir, "work.txt"), []byte("work\n")))

	snapshot, err := worktree.Snapshot("refs/good-vibes/rate-limit-api/task-1", "First task")
	require.NoError(t, err)
	run.Checkpoints = []orchestrate.Checkpoint{{
		Name: "task-1", Ref: snapshot.Ref, Commit: snapshot.Commit, Tree: snapshot.Tree,
		Phase: 1, PhaseName: "Storage", Task: 1, Message: "First task",
		At: fixedNow.Format(time.RFC3339),
	}}
	run.ChangeCopy = map[string]string{
		"changes/rate-limit-api/proposal.md": gitIn(
			t, h.dir, "hash-object", "changes/rate-limit-api/proposal.md",
		),
		"changes/rate-limit-api/design.md": gitIn(
			t, h.dir, "hash-object", "changes/rate-limit-api/design.md",
		),
	}
	require.NoError(t, store.Save(run))
	return run
}

// readTestFile reads a test file.
func readTestFile(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path) //nolint:gosec // test temp dir
	require.NoError(t, err)
	return string(content)
}

func TestCommitMergeLandsBranch(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	base, run := finishedWorktreeRun(t, h)

	out := h.mustRun("commit", "rate-limit-api", "--merge")

	assert.Contains(t, out, "merged rate-limit-api into")
	assert.NoDirExists(t, run.Worktree, "the finished worktree is removed")
	assert.Equal(t, "First task", gitIn(t, h.dir, "log", "--format=%s", base+"..HEAD"))
	assert.NotContains(t, readTestFile(t, h.path("changes", "rate-limit-api", "design.md")), "- [ ]")
	assert.Contains(t, readTestFile(t, h.path("changes", "rate-limit-api", "design.md")), "- [x] First task")
	assert.FileExists(t, h.path("changes", "rate-limit-api", "handoffs", "phase-1.md"))
	assert.FileExists(t, h.path("work.txt"))
}

func TestCommitMergeMovesMatchingUntrackedChangeFolder(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	run := untrackedChangeRun(t, h)

	out := h.mustRun("commit", "rate-limit-api", "--merge")

	assert.Contains(t, out, "moved 2 main-tree file(s) to")
	assert.Contains(t, out, "main-backup")
	assert.Contains(t, out, "merged rate-limit-api into")
	backup := filepath.Join(
		h.dir, ".good-vibes", "runs", run.ID, "main-backup", "changes", "rate-limit-api",
	)
	assert.Equal(t, landingProposal, readTestFile(t, filepath.Join(backup, "proposal.md")))
	assert.Equal(t, landingDesign, readTestFile(t, filepath.Join(backup, "design.md")))
	assert.Contains(
		t,
		readTestFile(t, h.path("changes", "rate-limit-api", "design.md")),
		"- [x] First task",
		"the branch copy lands in the main tree",
	)
}

func TestCommitMergeStopsOnHandEditedChangeFolder(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	run := untrackedChangeRun(t, h)
	edited := landingDesign + "\nA person's edit.\n"
	require.NoError(t, fsx.WriteFile(
		h.path("changes", "rate-limit-api", "design.md"),
		[]byte(edited),
	))

	err := h.run("commit", "rate-limit-api", "--merge")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "changes/rate-limit-api/design.md")
	assert.Contains(t, err.Error(), "your edits would be lost")

	assert.Equal(t, edited, readTestFile(t, h.path("changes", "rate-limit-api", "design.md")))
	assert.Equal(
		t,
		landingProposal,
		readTestFile(t, h.path("changes", "rate-limit-api", "proposal.md")),
		"nothing moves when one file does not match",
	)
	assert.NoDirExists(t, filepath.Join(h.dir, ".good-vibes", "runs", run.ID, "main-backup"))
}

func TestCommitMergeAbortsConflictingMainBranch(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	_, run := checkpointedRun(t, h)
	require.NoError(t, fsx.WriteFile(h.path("one.txt"), []byte("main\n")))
	h.git("add", "-A")
	h.git("commit", "-q", "-m", "main moves on")
	mainHead := gitIn(t, h.dir, "rev-parse", "HEAD")

	err := h.run("commit", "rate-limit-api", "--merge")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "conflicts in one.txt")
	assert.Contains(t, err.Error(), "--checkout")

	assert.Equal(t, "main\n", readTestFile(t, h.path("one.txt")))
	assert.Equal(t, mainHead, gitIn(t, h.dir, "rev-parse", "HEAD"), "the merge did not land")
	assert.Empty(t, gitIn(t, h.dir, "status", "--porcelain"), "the aborted merge left the tree clean")
	assert.NoDirExists(t, run.Worktree)
}

func TestCommitCheckoutMovesMatchingUntrackedChangeFolder(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	run := untrackedChangeRun(t, h)

	out := h.mustRun("commit", "rate-limit-api", "--checkout")

	assert.Contains(t, out, "moved 2 main-tree file(s) to")
	assert.Contains(t, out, "main-backup")
	assert.Contains(t, out, "checked out rate-limit-api")
	assert.Equal(t, run.Branch, gitIn(t, h.dir, "rev-parse", "--abbrev-ref", "HEAD"))
	backup := filepath.Join(
		h.dir, ".good-vibes", "runs", run.ID, "main-backup", "changes", "rate-limit-api",
	)
	assert.Equal(t, landingProposal, readTestFile(t, filepath.Join(backup, "proposal.md")))
	assert.Equal(t, landingDesign, readTestFile(t, filepath.Join(backup, "design.md")))
	assert.Contains(
		t,
		readTestFile(t, h.path("changes", "rate-limit-api", "design.md")),
		"- [x] First task",
		"the branch copy lands in the main tree",
	)
}

func TestCommitCheckoutLandsBranch(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	_, run := finishedWorktreeRun(t, h)

	out := h.mustRun("commit", "rate-limit-api", "--checkout")

	assert.Contains(t, out, "checked out rate-limit-api")
	assert.NoDirExists(t, run.Worktree, "the finished worktree is removed")
	assert.Equal(t, run.Branch, gitIn(t, h.dir, "rev-parse", "--abbrev-ref", "HEAD"))
	assert.Contains(t, readTestFile(t, h.path("changes", "rate-limit-api", "design.md")), "- [x] First task")
	assert.FileExists(t, h.path("changes", "rate-limit-api", "handoffs", "phase-1.md"))
	assert.FileExists(t, h.path("work.txt"))
}

func TestCommitRefusesUncheckpointedWorktreeEdits(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	_, run := finishedWorktreeRun(t, h)
	require.NoError(t, fsx.WriteFile(filepath.Join(run.Worktree, "manual.txt"), []byte("manual\n")))

	err := h.run("commit", "rate-limit-api", "--merge")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "did not checkpoint")
	assert.DirExists(t, run.Worktree, "manual work keeps the worktree alive")
}

func TestCommitPerTask(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	base, run := checkpointedRun(t, h)

	out := h.mustRun("commit", "rate-limit-api")

	assert.Contains(t, out, "committed gv/rate-limit-api")
	assert.Contains(t, out, "2 task commit(s), unsigned")
	assert.Equal(t, "Add two\nAdd one", gitIn(t, run.Worktree, "log", "--format=%s", base+"..HEAD"))

	// A stopped run keeps its worktree, so the replay lands under it. The
	// saved head must match the branch a resume will find.
	tip := gitIn(t, run.Worktree, "rev-parse", "HEAD")
	stored, err := orchestrate.NewStore(h.dir).Latest("rate-limit-api")
	require.NoError(t, err)
	assert.Equal(t, tip, stored.BranchHead)
	assert.Equal(t, orchestrate.PerTask, stored.CommitPer)

	// Repeating the same replay keeps the history and the head.
	out = h.mustRun("commit", "rate-limit-api")
	assert.Contains(t, out, "committed gv/rate-limit-api")
	assert.Equal(t, tip, gitIn(t, run.Worktree, "rev-parse", "HEAD"))

	stored, err = orchestrate.NewStore(h.dir).Latest("rate-limit-api")
	require.NoError(t, err)
	assert.Equal(t, tip, stored.BranchHead)
	assert.Equal(t, orchestrate.PerTask, stored.CommitPer)
}

func TestCommitPerPhaseAndSquash(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	base, run := checkpointedRun(t, h)

	h.mustRun("commit", "rate-limit-api", "--per", "phase")
	assert.Equal(t, "API\nStorage", gitIn(t, run.Worktree, "log", "--format=%s", base+"..HEAD"))

	h.mustRun("commit", "rate-limit-api", "--per", "squash")
	assert.Equal(t, "Complete rate-limit-api", gitIn(t, run.Worktree, "log", "--format=%s", base+"..HEAD"))
	files := strings.Split(gitIn(t, run.Worktree, "show", "--name-only", "--format=", "HEAD"), "\n")
	assert.ElementsMatch(t, []string{"one.txt", "two.txt"}, files)
}

func TestCommitWarnsWhenFinalGateNotApproved(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		gate *orchestrate.GateState
		warn bool
	}{
		{name: "stopped in the gate", gate: &orchestrate.GateState{Stage: orchestrate.GateStageFix}, warn: true},
		{name: "approved", gate: &orchestrate.GateState{Stage: orchestrate.GateStageApproved}},
		{name: "no final gate", gate: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			h := newHarness(t)
			_, run := checkpointedRun(t, h)
			run.Gate = tt.gate
			require.NoError(t, orchestrate.NewStore(h.dir).Save(run))

			out := h.mustRun("commit", "rate-limit-api")
			if tt.warn {
				assert.Contains(t, out, "warning: final gate has not approved this run")
			} else {
				assert.NotContains(t, out, "warning: final gate has not approved this run")
			}
		})
	}
}

func TestCommitRefusesRunningRun(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	_, run := checkpointedRun(t, h)
	store := orchestrate.NewStore(h.dir)
	run.Status = orchestrate.Running
	require.NoError(t, store.Save(run))

	err := h.run("commit", "rate-limit-api")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "still running")
}

func TestCommitRefusesUnfinishedGroup(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		group *orchestrate.GroupState
		want  string
	}{
		{
			name: "unlanded lanes",
			group: &orchestrate.GroupState{
				Name:   "surfaces",
				Landed: 1,
				Lanes:  []orchestrate.LaneState{{Phase: 1}, {Phase: 2}},
			},
			want: "have not landed",
		},
		{
			name: "integration in flight",
			group: &orchestrate.GroupState{
				Name:        "surfaces",
				Landed:      2,
				Integrating: true,
				Lanes:       []orchestrate.LaneState{{Phase: 1}, {Phase: 2}},
			},
			want: "still integrating",
		},
		{
			name: "landed but not verified",
			group: &orchestrate.GroupState{
				Name:   "surfaces",
				Landed: 2,
				Lanes:  []orchestrate.LaneState{{Phase: 1}, {Phase: 2}},
			},
			want: "combined verify has not passed",
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()
			h := newHarness(t)
			_, run := checkpointedRun(t, h)
			run.Group = testCase.group
			require.NoError(t, orchestrate.NewStore(h.dir).Save(run))

			err := h.run("commit", "rate-limit-api")
			require.Error(t, err)
			assert.Contains(t, err.Error(), testCase.want)
			assert.Contains(
				t,
				err.Error(),
				"good-vibes implement rate-limit-api --run "+run.ID,
				"the refusal tells the person how to resume",
			)
		})
	}
}

func TestCommitNeedsCheckpoints(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")

	err := h.run("commit", "rate-limit-api")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "has no run")

	require.NoError(t, fsx.WriteFile(h.path("base.txt"), []byte("base\n")))
	h.git("init", "-q", "-b", "main")
	h.git("add", "-A")
	h.git("commit", "-q", "-m", "base")
	store := orchestrate.NewStore(h.dir)
	run, err := store.New("rate-limit-api", "fast", fixedNow)
	require.NoError(t, err)
	run.Status = orchestrate.Stopped
	require.NoError(t, store.Save(run))

	err = h.run("commit", "rate-limit-api")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no checkpoints")
}

func TestCommitWithoutWorktree(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	base, run := checkpointedRun(t, h)
	require.NoError(t, os.RemoveAll(run.Worktree))

	out := h.mustRun("commit", "rate-limit-api")

	assert.Contains(t, out, "committed gv/rate-limit-api")
	assert.Equal(t, "Add two\nAdd one", gitIn(t, h.dir, "log", "--format=%s", base+"..gv/rate-limit-api"))
}

func TestCommitTrailersParseWithGitInterpretTrailers(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	_, run := checkpointedRun(t, h)
	run.Title = "Rate limit the API"
	run.ADRPath = "docs/decisions/rate-limit-api.md"
	run.Tickets = []string{"ENG-101", "ENG-102"}
	run.Checkpoints[0].PhaseName = "Phase 1: Storage"
	run.Checkpoints[0].CommitSubject = "Add token bucket storage"
	run.Checkpoints[0].CommitBody = "Persists per-key counters across restarts."
	run.Checkpoints[1].PhaseName = "Phase 2: API"
	run.Checkpoints[1].CommitSubject = "Enforce per-key rate limits"
	run.Checkpoints[1].CommitBody = "Rejects burst traffic before hitting downstream handlers."
	require.NoError(t, orchestrate.NewStore(h.dir).Save(run))

	parseTrailers := func(msg string) string {
		t.Helper()

		cmd := exec.CommandContext(t.Context(), "git", "interpret-trailers", "--parse")
		cmd.Dir = h.dir
		cmd.Stdin = strings.NewReader(msg)
		out, err := cmd.Output()
		require.NoError(t, err)
		return strings.TrimSpace(string(out))
	}

	h.mustRun("commit", "rate-limit-api", "--per", "task")
	taskMsg := gitIn(t, run.Worktree, "log", "-1", "--format=%B", "HEAD")
	assert.Equal(t, strings.Join([]string{
		"Change: rate-limit-api",
		"ADR: docs/decisions/rate-limit-api.md",
		"Phase: 2 (API)",
		"Task: 2 (Add two)",
		"Ticket: ENG-101",
		"Ticket: ENG-102",
	}, "\n"), parseTrailers(taskMsg))

	h.mustRun("commit", "rate-limit-api", "--per", "phase")
	phaseMsg := gitIn(t, run.Worktree, "log", "-1", "--format=%B", "HEAD~1")
	assert.Equal(t, strings.Join([]string{
		"Change: rate-limit-api",
		"ADR: docs/decisions/rate-limit-api.md",
		"Phase: 1 (Storage)",
		"Task: 1 (Add one)",
		"Ticket: ENG-101",
		"Ticket: ENG-102",
	}, "\n"), parseTrailers(phaseMsg))

	h.mustRun("commit", "rate-limit-api", "--per", "squash")
	squashMsg := gitIn(t, run.Worktree, "log", "-1", "--format=%B", "HEAD")
	assert.Equal(t, "Rate limit the API", gitIn(t, run.Worktree, "log", "-1", "--format=%s", "HEAD"))
	assert.Equal(t, strings.Join([]string{
		"Change: rate-limit-api",
		"ADR: docs/decisions/rate-limit-api.md",
		"Task: 1 (Add one)",
		"Task: 2 (Add two)",
		"Ticket: ENG-101",
		"Ticket: ENG-102",
	}, "\n"), parseTrailers(squashMsg))
}

// gitIn runs git in dir and returns trimmed stdout.
func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	//nolint:gosec // test helper with fixed arguments
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	require.NoError(t, err, "git %s", strings.Join(args, " "))
	return strings.TrimSpace(string(out))
}
