package orchestrate_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/harness"
	"github.com/kalverra/good-vibes/internal/herdr"
	"github.com/kalverra/good-vibes/internal/orchestrate"
)

const runSlug = "rate-limit-api"

const runDesign = `# Design: Rate limit the API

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
- [ ] Docs: none (test)

### Phase 2: API

- [ ] Second task
- [ ] Docs: none (test)
`

// fakeHarness answers worker and reviewer turns without a model.
type fakeHarness struct {
	mu                sync.Mutex
	workerCalls       int
	reviewerCalls     int
	workerRequests    []harness.Request
	reviewerRequests  []harness.Request
	blockWorkerCall   int
	blockReviewerCall int
	blockBeforePrompt bool
	onWorker          func(f *fakeHarness, req harness.Request) error
	onReviewer        func(f *fakeHarness, path string) error
}

func (f *fakeHarness) Name() string { return "fake" }

func (f *fakeHarness) Run(_ context.Context, req harness.Request) (harness.Result, error) {
	review := strings.HasPrefix(req.Prompt, "# Review")
	f.mu.Lock()
	var count int
	blocked := false
	if review {
		f.reviewerCalls++
		count = f.reviewerCalls
		f.reviewerRequests = append(f.reviewerRequests, req)
		blocked = f.blockReviewerCall == count
	} else {
		f.workerCalls++
		count = f.workerCalls
		f.workerRequests = append(f.workerRequests, req)
		blocked = f.blockWorkerCall == count
	}
	f.mu.Unlock()
	if blocked {
		return harness.Result{
			Blocked:  true,
			Prompted: !f.blockBeforePrompt,
			Agent:    "gv-agent",
		}, nil
	}

	if review {
		path := verdictPath(req.Prompt)
		if path == "" {
			return harness.Result{}, errors.New("prompt has no verdict path")
		}
		if f.onReviewer != nil {
			if err := f.onReviewer(f, path); err != nil {
				return harness.Result{}, err
			}
		}
		if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
			if err := approveReview(path); err != nil {
				return harness.Result{}, err
			}
		}
		return harness.Result{Session: "review-session"}, nil
	}

	if f.onWorker != nil {
		if err := f.onWorker(f, req); err != nil {
			return harness.Result{}, err
		}
	}
	if strings.Contains(req.Prompt, "# Finish phase") {
		path := handoffPath(req.Prompt)
		if path != "" {
			if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
				if err := fsx.WriteFile(path, []byte("# Phase handoff\n\n## Done\n\nWork landed.\n")); err != nil {
					return harness.Result{}, err
				}
			}
		}
	} else {
		if err := fsx.WriteFile(
			filepath.Join(req.Dir, "work.txt"),
			[]byte(fmt.Sprintf("worker round %d\n", count)),
		); err != nil {
			return harness.Result{}, err
		}
	}
	return harness.Result{Session: "worker-session"}, nil
}

// fakeDisplay records display events.
type fakeDisplay struct {
	progress []herdr.Event
	stopped  []string
	done     []herdr.Event
}

func (f *fakeDisplay) Progress(event herdr.Event) {
	f.progress = append(f.progress, event)
}

func (f *fakeDisplay) Stopped(_ herdr.Event, reason string) {
	f.stopped = append(f.stopped, reason)
}

func (f *fakeDisplay) Done(event herdr.Event) {
	f.done = append(f.done, event)
}

// workerCount returns the number of worker turns so far.
func (f *fakeHarness) workerCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.workerCalls
}

// reviewerCount returns the number of reviewer turns so far.
func (f *fakeHarness) reviewerCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.reviewerCalls
}

// approveReview writes an approving verdict.
func approveReview(path string) error {
	return writeVerdict(path, "approve", "")
}

// writeVerdict writes a verdict file with optional findings.
func writeVerdict(path, verdict, findings string) error {
	body := fmt.Sprintf("---\nverdict: %s\nreviewer: fake\n---\n# Review\n\n%s\n", verdict, findings)
	return fsx.WriteFile(path, []byte(body))
}

// verdictPath extracts the path a reviewer prompt asks for.
func verdictPath(prompt string) string {
	for _, marker := range []string{
		"Write exactly this file and nothing else: ",
		"Write exactly this file: ",
	} {
		if _, after, ok := strings.Cut(prompt, marker); ok {
			line, _, _ := strings.Cut(after, "\n")
			return strings.TrimSpace(line)
		}
	}
	return ""
}

// handoffPath extracts the path a handoff prompt asks for.
func handoffPath(prompt string) string {
	if _, after, ok := strings.Cut(prompt, "1. Write "); ok {
		if before, _, ok := strings.Cut(after, " with these sections:"); ok {
			return strings.TrimSpace(before)
		}
	}
	return ""
}

// newRunProject creates a git project with a designed change.
func newRunProject(t *testing.T) (string, config.Config) {
	t.Helper()
	dir := t.TempDir()
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, "changes", runSlug, "proposal.md"), []byte(`---
slug: rate-limit-api
status: designed
created: "2026-10-28"
---
# Rate limit the API

## Context

Clients hammer the API. One client starves the rest.

## Goals and non-goals

Add per-key limits and ensure fair sharing.

## Decision

Add per-key limits.
`)))
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, "changes", runSlug, "design.md"), []byte(runDesign)))
	gitRun(t, dir, "init", "-q")
	gitRun(t, dir, "add", "-A")
	gitRun(t, dir, "commit", "-q", "-m", "base")

	loaded, err := config.Load(config.Options{
		Dir:            dir,
		UserConfigPath: filepath.Join(dir, "absent.toml"),
		Environ:        []string{},
	})
	require.NoError(t, err)
	cfg := loaded.Config
	cfg.DefaultHarness = "fake"
	cfg.Implement.Mode = "balanced"
	cfg.Implement.CallTimeout = "10s"
	return dir, cfg
}

// startRun starts a run against a fake harness.
func startRun(
	t *testing.T,
	dir string,
	cfg config.Config,
	fake *fakeHarness,
	resume bool,
	displays ...herdr.Display,
) (*orchestrate.Run, string, error) {
	t.Helper()
	var display herdr.Display
	if len(displays) > 0 {
		display = displays[0]
	}
	var out strings.Builder
	run, err := orchestrate.Start(context.Background(), orchestrate.Options{
		ProjectDir: dir,
		Config:     cfg,
		Slug:       runSlug,
		Mode:       "balanced",
		Resume:     resume,
		Harness: func(string, harness.Options) (harness.Adapter, error) {
			return fake, nil
		},
		Now:     func() time.Time { return fixedNow },
		Display: display,
		Stdout:  &out,
		Stderr:  &out,
	})
	return run, out.String(), err
}

// resumeRun resumes one named run against a fake harness.
func resumeRun(
	t *testing.T,
	dir string,
	cfg config.Config,
	fake *fakeHarness,
	runID string,
) (*orchestrate.Run, string, error) {
	t.Helper()
	var out strings.Builder
	run, err := orchestrate.Start(context.Background(), orchestrate.Options{
		ProjectDir: dir,
		Config:     cfg,
		Slug:       runSlug,
		Mode:       "balanced",
		RunID:      runID,
		Harness: func(string, harness.Options) (harness.Adapter, error) {
			return fake, nil
		},
		Now:    func() time.Time { return fixedNow },
		Stdout: &out,
		Stderr: &out,
	})
	return run, out.String(), err
}

// runWorktree is the worktree path for the default slug.
func runWorktree(t *testing.T, dir string) string {
	t.Helper()
	return filepath.Join(dir, ".good-vibes", "worktrees", runSlug)
}

// readDesign reads a design file.
func readDesign(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path) //nolint:gosec // test temp dir
	require.NoError(t, err)
	return string(content)
}

func TestRunApprovesEveryTask(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	fake := &fakeHarness{}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	require.Len(t, run.Checkpoints, 4)
	assert.Equal(t, "task-1", run.Checkpoints[0].Name)
	assert.Equal(t, "task-4", run.Checkpoints[3].Name)

	worktree := runWorktree(t, dir)
	workDesign := readDesign(t, filepath.Join(worktree, "changes", runSlug, "design.md"))
	assert.NotContains(t, workDesign, "- [ ]")
	assert.Contains(t, workDesign, "- [x] First task")

	mainDesign := readDesign(t, filepath.Join(dir, "changes", runSlug, "design.md"))
	assert.Contains(t, mainDesign, "- [ ] First task", "the worktree is the truth during a run")

	handoff := readDesign(t, filepath.Join(worktree, "changes", runSlug, "handoffs", "phase-2.md"))
	assert.Contains(t, handoff, "## Run log")
	assert.Contains(t, handoff, "## Reviewer check")
	assert.Equal(t, 6, fake.reviewerCount(), "each task and each handoff gets a review")

	transcripts, err := os.ReadDir(filepath.Join(dir, ".good-vibes", "runs", run.ID))
	require.NoError(t, err)
	var names []string
	for _, entry := range transcripts {
		names = append(names, entry.Name())
	}
	assert.Contains(t, names, "state.json")
	assert.Contains(t, strings.Join(names, ","), "worker-p1-t1-r1.log")
	assert.Contains(t, strings.Join(names, ","), "review-t1-r1-1.md")
}

func TestRunBlockerThenApprove(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	fake := &fakeHarness{}
	first := true
	fake.onReviewer = func(_ *fakeHarness, path string) error {
		if !first {
			return nil
		}
		first = false
		return writeVerdict(path, "changes", "- blocker: the first attempt is wrong")
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.GreaterOrEqual(t, fake.workerCount(), 5, "the first task runs twice, plus the other tasks and handoffs")
}

func TestRunNitOnlyApproves(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	fake := &fakeHarness{}
	fake.onReviewer = func(_ *fakeHarness, path string) error {
		return writeVerdict(path, "approve", "- nit: rename the helper")
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.NotEmpty(t, run.Nits)
	assert.Contains(t, strings.Join(run.Nits, "\n"), "rename the helper")
	assert.Equal(t, 6, fake.workerCount(), "nits do not add rounds")
}

func TestRunReportsProgressAndDone(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	fake := &fakeHarness{}
	display := &fakeDisplay{}

	run, output, err := startRun(t, dir, cfg, fake, false, display)
	require.NoError(t, err, output)
	require.Equal(t, orchestrate.Done, run.Status)

	require.NotEmpty(t, display.progress)
	for _, event := range display.progress {
		assert.Equal(t, runSlug, event.Change)
		assert.Equal(t, run.ID, event.Run)
		assert.Equal(t, "balanced", event.Mode)
	}
	require.Len(t, display.done, 1)
	assert.Equal(t, runSlug, display.done[0].Change)
	assert.Empty(t, display.stopped)
}

func TestRunStopsAtMaxRounds(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.Modes = map[string]config.ModeConfig{
		"strict": {Extends: "balanced", MaxRounds: 2},
	}
	fake := &fakeHarness{}
	fake.onReviewer = func(_ *fakeHarness, path string) error {
		return writeVerdict(path, "changes", "- blocker: never good enough")
	}
	display := &fakeDisplay{}
	var out strings.Builder
	run, err := orchestrate.Start(context.Background(), orchestrate.Options{
		ProjectDir: dir,
		Config:     cfg,
		Slug:       runSlug,
		Mode:       "strict",
		Harness: func(string, harness.Options) (harness.Adapter, error) {
			return fake, nil
		},
		Now:     func() time.Time { return fixedNow },
		Display: display,
		Stdout:  &out,
	})
	require.ErrorIs(t, err, orchestrate.ErrStopped)
	require.NotNil(t, run)
	assert.Equal(t, orchestrate.Stopped, run.Status)
	assert.Contains(t, run.StopReason, "max rounds")
	assert.Equal(t, 2, fake.workerCount())

	require.Len(t, display.stopped, 1)
	assert.Contains(t, display.stopped[0], "max rounds")
	assert.Empty(t, display.done)

	stored, loadErr := orchestrate.NewStore(dir).Latest(runSlug)
	require.NoError(t, loadErr)
	assert.Equal(t, orchestrate.Stopped, stored.Status)
	assert.Equal(t, 3, stored.Round, "the next attempt would be round 3")
}

func TestRunVerifyFailureSendsFeedback(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.Verify = []string{"test -f pass.txt"}
	fake := &fakeHarness{}
	fake.onWorker = func(f *fakeHarness, req harness.Request) error {
		if strings.Contains(req.Prompt, "# Finish phase") || f.workerCount() < 2 {
			return nil
		}
		return fsx.WriteFile(filepath.Join(req.Dir, "pass.txt"), []byte("ok\n"))
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.GreaterOrEqual(t, fake.workerCount(), 6)

	feedback := readDesign(t, filepath.Join(dir, ".good-vibes", "runs", run.ID, "verify-r1.log"))
	assert.Contains(t, feedback, "$ test -f pass.txt")

	stored, loadErr := orchestrate.NewStore(dir).Latest(runSlug)
	require.NoError(t, loadErr)
	assert.Equal(t, "passed", stored.Verify)
}

func TestRunResetsTicksAndCommits(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	base := gitOutput(t, dir, "rev-parse", "HEAD")
	fake := &fakeHarness{}
	fake.onWorker = func(_ *fakeHarness, req harness.Request) error {
		if strings.Contains(req.Prompt, "# Finish phase") {
			return nil
		}
		designPath := filepath.Join(req.Dir, "changes", runSlug, "design.md")
		body := readDesign(t, designPath)
		body = strings.Replace(body, "- [ ] Docs: none (test)", "- [x] Docs: none (test)", 1)
		if err := fsx.WriteFile(designPath, []byte(body)); err != nil {
			return err
		}
		gitRun(t, req.Dir, "add", "-A")
		gitRun(t, req.Dir, "commit", "-q", "-m", "agent commit")
		return nil
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.Contains(t, output, "reset 1 checkbox")
	assert.Contains(t, output, "reset to")

	head := gitOutput(t, runWorktree(t, dir), "rev-parse", "HEAD")
	assert.Equal(t, base, head, "the binary refuses agent commits")
	assert.FileExists(t, filepath.Join(runWorktree(t, dir), "work.txt"), "the work itself survives the reset")
}

func TestRunStopsAndResumes(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	failing := &fakeHarness{onWorker: func(*fakeHarness, harness.Request) error {
		return errors.New("boom")
	}}
	run, output, err := startRun(t, dir, cfg, failing, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	require.NotNil(t, run)
	assert.Equal(t, orchestrate.Stopped, run.Status)
	assert.Contains(t, run.StopReason, "boom")

	resuming := &fakeHarness{}
	run, output, err = startRun(t, dir, cfg, resuming, true)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
}

func TestRunTaskTextChangeStops(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	fake := &fakeHarness{}
	fake.onWorker = func(_ *fakeHarness, req harness.Request) error {
		if strings.Contains(req.Prompt, "# Finish phase") {
			return nil
		}
		designPath := filepath.Join(req.Dir, "changes", runSlug, "design.md")
		body := readDesign(t, designPath)
		body = strings.Replace(body, "- [ ] First task", "- [ ] First task, reworded", 1)
		return fsx.WriteFile(designPath, []byte(body))
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	assert.Equal(t, orchestrate.Stopped, run.Status)
	assert.Contains(t, run.StopReason, "task text changed")
}

func TestRunResetsReviewerEdits(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	fake := &fakeHarness{}
	fake.onReviewer = func(_ *fakeHarness, path string) error {
		work := filepath.Join(runWorktree(t, dir), "work.txt")
		if _, err := os.Stat(work); err == nil {
			if err := fsx.WriteFile(work, []byte("reviewer was here\n")); err != nil {
				return err
			}
		}
		return approveReview(path)
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	assert.Equal(t, orchestrate.Stopped, run.Status)
	assert.Contains(t, run.StopReason, "reviewer changed the worktree")
	assert.NotContains(t, readDesign(t, filepath.Join(runWorktree(t, dir), "work.txt")), "reviewer was here")
}

func TestRunStartsFromMainChangeFolder(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	// Uncommitted design work is copied into the run worktree.
	mainDesign := filepath.Join(dir, "changes", runSlug, "design.md")
	require.NoError(t, fsx.WriteFile(mainDesign, []byte(runDesign)))

	fake := &fakeHarness{}
	_, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.FileExists(t, filepath.Join(runWorktree(t, dir), "changes", runSlug, "design.md"))
	assert.FileExists(t, filepath.Join(runWorktree(t, dir), "changes", runSlug, "handoffs", "phase-1.md"))
}

func TestRunRejectsSecondRun(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	store := orchestrate.NewStore(dir)
	active, err := store.New(runSlug, "balanced", fixedNow)
	require.NoError(t, err)
	active.Status = orchestrate.Running
	require.NoError(t, store.Save(active))

	_, _, err = startRun(t, dir, cfg, &fakeHarness{}, false)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "use --run "+active.ID)
}

func TestRunRefusesSecondLiveRun(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)

	entered := make(chan struct{})
	release := make(chan struct{})
	var releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	t.Cleanup(unblock)
	var enteredOnce sync.Once
	blocking := &fakeHarness{onWorker: func(*fakeHarness, harness.Request) error {
		enteredOnce.Do(func() { close(entered) })
		<-release
		return nil
	}}

	type finished struct {
		run *orchestrate.Run
		out string
		err error
	}
	done := make(chan finished, 1)
	go func() {
		run, out, err := startRun(t, dir, cfg, blocking, false)
		done <- finished{run: run, out: out, err: err}
	}()

	select {
	case <-entered:
	case result := <-done:
		t.Fatalf("the first run finished before the second start: %v\n%s", result.err, result.out)
	case <-time.After(10 * time.Second):
		t.Fatal("the first run never reached a worker turn")
	}

	_, _, err := startRun(t, dir, cfg, &fakeHarness{}, false)
	require.ErrorIs(t, err, orchestrate.ErrLocked)
	assert.Contains(t, err.Error(), fmt.Sprintf("pid %d", os.Getpid()))

	unblock()
	result := <-done
	require.NoError(t, result.err, result.out)
	lock, err := orchestrate.NewStore(dir).Lock(runSlug)
	require.NoError(t, err, "a finished run releases its claim")
	require.NoError(t, lock.Release())
}

func TestRunReleasesClaimWhenStopped(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)

	_, _, err := startRun(t, dir, cfg, &fakeHarness{blockWorkerCall: 1}, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped)

	lock, err := orchestrate.NewStore(dir).Lock(runSlug)
	require.NoError(t, err, "a stopped run releases its claim")
	require.NoError(t, lock.Release())
}

func TestRunResumesNamedRun(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	stopped, _, err := startRun(t, dir, cfg, &fakeHarness{blockWorkerCall: 1}, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped)

	store := orchestrate.NewStore(dir)
	store.Now = func() time.Time { return fixedNow.Add(time.Hour) }
	newer, err := store.New(runSlug, "balanced", fixedNow)
	require.NoError(t, err)
	newer.Status = orchestrate.Stopped
	require.NoError(t, store.Save(newer))

	resumed, output, err := resumeRun(t, dir, cfg, &fakeHarness{}, stopped.ID)
	require.NoError(t, err, output)
	assert.Equal(t, stopped.ID, resumed.ID)
	assert.Equal(t, orchestrate.Done, resumed.Status)

	latest, err := store.Latest(runSlug)
	require.NoError(t, err)
	assert.Equal(t, newer.ID, latest.ID, "the named resume did not fall back to the newest run")
}

// gitRun runs git in dir with fixed identity.
func gitRun(t *testing.T, dir string, args ...string) {
	t.Helper()
	base := []string{"-c", "user.name=Test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false"}
	//nolint:gosec // test helper with fixed arguments
	cmd := exec.CommandContext(t.Context(), "git", append(base, args...)...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "git %s: %s", strings.Join(args, " "), out)
}

// gitOutput runs git and returns trimmed output.
func gitOutput(t *testing.T, dir string, args ...string) string {
	t.Helper()
	base := []string{"-c", "user.name=Test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false"}
	//nolint:gosec // test helper with fixed arguments
	cmd := exec.CommandContext(t.Context(), "git", append(base, args...)...)
	cmd.Dir = dir
	out, err := cmd.Output()
	require.NoError(t, err, "git %s", strings.Join(args, " "))
	return strings.TrimSpace(string(out))
}

func TestRunCheckpointCarriesPhaseHandoffs(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	fake := &fakeHarness{}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	require.NotEmpty(t, run.Checkpoints)

	last := run.Checkpoints[len(run.Checkpoints)-1]
	files := gitOutput(t, dir, "ls-tree", "-r", "--name-only", last.Commit)
	assert.Contains(t, files, "changes/rate-limit-api/handoffs/phase-1.md")
	assert.Contains(t, files, "changes/rate-limit-api/handoffs/phase-2.md")
}

func TestRunStopsWhenWorkerBlocks(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	blocking := &fakeHarness{blockWorkerCall: 1}

	run, output, err := startRun(t, dir, cfg, blocking, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	assert.Equal(t, orchestrate.Stopped, run.Status)
	assert.Equal(t, "worker", run.Pending)
	assert.Contains(t, run.StopReason, "blocked")
	assert.Contains(t, run.StopReason, "gv-agent")
	assert.Contains(t, run.StopReason, "--run "+run.ID)

	stored, loadErr := orchestrate.NewStore(dir).Latest(runSlug)
	require.NoError(t, loadErr)
	assert.Equal(t, "worker", stored.Pending, "the pending turn survives the stop")

	resumed := &fakeHarness{}
	run, output, err = startRun(t, dir, cfg, resumed, true)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.Empty(t, run.Pending)
	require.GreaterOrEqual(t, len(resumed.workerRequests), 2)
	assert.True(t, resumed.workerRequests[0].ResumePending, "the stopped turn settles instead of repeating")
	assert.Equal(t, "worker", resumed.workerRequests[0].Role)
	assert.False(t, resumed.workerRequests[1].ResumePending, "later turns are fresh prompts")
}

func TestRunStopsWhenReviewerBlocks(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	blocking := &fakeHarness{blockReviewerCall: 1}

	run, output, err := startRun(t, dir, cfg, blocking, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	assert.Equal(t, "reviewer-1", run.Pending)
	assert.Contains(t, run.StopReason, "reviewer-1")

	resumed := &fakeHarness{}
	run, output, err = startRun(t, dir, cfg, resumed, true)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.Empty(t, run.Pending)
	require.NotEmpty(t, resumed.reviewerRequests)
	assert.True(t, resumed.reviewerRequests[0].ResumePending)
	assert.Equal(t, "reviewer-1", resumed.reviewerRequests[0].Role)
	assert.False(t, resumed.reviewerRequests[1].ResumePending)
}

func TestRunStartupBlockDoesNotMarkPending(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	blocking := &fakeHarness{blockWorkerCall: 1, blockBeforePrompt: true}

	run, output, err := startRun(t, dir, cfg, blocking, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	assert.Empty(t, run.Pending, "a blocked startup never received the prompt")
	assert.Contains(t, run.StopReason, "blocked")

	resumed := &fakeHarness{}
	run, output, err = startRun(t, dir, cfg, resumed, true)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	require.NotEmpty(t, resumed.workerRequests)
	assert.False(t, resumed.workerRequests[0].ResumePending, "the unsent prompt is sent on resume")
}

func TestRunUsesPickedRoles(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	fake := &fakeHarness{}
	roles := orchestrate.Roles{
		Worker:    orchestrate.Role{Harness: "claude", Model: "worker-v1"},
		Reviewers: []orchestrate.Role{{Harness: "opencode", Model: "review-v1"}},
		MaxRounds: 3,
	}
	var out strings.Builder

	run, err := orchestrate.Start(context.Background(), orchestrate.Options{
		ProjectDir: dir,
		Config:     cfg,
		Slug:       runSlug,
		Mode:       "balanced",
		Roles:      &roles,
		Harness: func(string, harness.Options) (harness.Adapter, error) {
			return fake, nil
		},
		Now:    func() time.Time { return fixedNow },
		Stdout: &out,
		Stderr: &out,
	})
	require.NoError(t, err, out.String())
	assert.Equal(t, orchestrate.Done, run.Status)
	require.NotNil(t, run.Roles)
	assert.Equal(t, roles.Worker, run.Roles.Worker)
	assert.Equal(t, roles.Reviewers, run.Roles.Reviewers)

	require.NotEmpty(t, fake.workerRequests)
	assert.Equal(t, "worker-v1", fake.workerRequests[0].Model)
	require.NotEmpty(t, fake.reviewerRequests)
	assert.Equal(t, "review-v1", fake.reviewerRequests[0].Model)
}

// recordingObserver collects run events for assertions.
type recordingObserver struct {
	mu     sync.Mutex
	events []orchestrate.Event
}

func (o *recordingObserver) Observe(event orchestrate.Event) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.events = append(o.events, event)
}

func (o *recordingObserver) snapshot() []orchestrate.Event {
	o.mu.Lock()
	defer o.mu.Unlock()
	return append([]orchestrate.Event(nil), o.events...)
}

func TestRunEmitsObserverEvents(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	fake := &fakeHarness{}
	observer := &recordingObserver{}
	var out strings.Builder

	run, err := orchestrate.Start(context.Background(), orchestrate.Options{
		ProjectDir: dir,
		Config:     cfg,
		Slug:       runSlug,
		Mode:       "balanced",
		Observer:   observer,
		Harness: func(string, harness.Options) (harness.Adapter, error) {
			return fake, nil
		},
		Now:    func() time.Time { return fixedNow },
		Stdout: &out,
		Stderr: &out,
	})
	require.NoError(t, err, out.String())
	require.Equal(t, orchestrate.Done, run.Status)

	seen := map[orchestrate.EventKind]bool{}
	for _, event := range observer.snapshot() {
		seen[event.Kind] = true
		assert.Equal(t, runSlug, event.Change)
	}
	for _, kind := range []orchestrate.EventKind{
		orchestrate.EventRunStarted,
		orchestrate.EventPhaseStarted,
		orchestrate.EventTaskStarted,
		orchestrate.EventWorkerStarted,
		orchestrate.EventWorkerDone,
		orchestrate.EventVerifyStarted,
		orchestrate.EventVerifyDone,
		orchestrate.EventReviewStarted,
		orchestrate.EventReviewDone,
		orchestrate.EventApproved,
		orchestrate.EventHandoffStart,
		orchestrate.EventHandoffDone,
		orchestrate.EventDone,
	} {
		assert.True(t, seen[kind], "missing event %s", kind)
	}
}

func TestRunChangesRolesAtPhaseBoundary(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	fake := &fakeHarness{}
	var calls int
	var requestedPhase int
	var out strings.Builder

	run, err := orchestrate.Start(context.Background(), orchestrate.Options{
		ProjectDir: dir,
		Config:     cfg,
		Slug:       runSlug,
		Mode:       "balanced",
		SelectRoles: func(_ context.Context, req orchestrate.RoleRequest) (*orchestrate.Roles, error) {
			calls++
			requestedPhase = req.Phase
			roles := req.Current
			roles.Worker = orchestrate.Role{Harness: "claude", Model: "phase-two"}
			return &roles, nil
		},
		Harness: func(string, harness.Options) (harness.Adapter, error) {
			return fake, nil
		},
		Now:    func() time.Time { return fixedNow },
		Stdout: &out,
		Stderr: &out,
	})
	require.NoError(t, err, out.String())
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.Equal(t, 1, calls, "the phase boundary asks once")
	assert.Equal(t, 2, requestedPhase)
	require.NotNil(t, run.Roles)
	assert.Equal(t, "phase-two", run.Roles.Worker.Model)

	var phaseTwo *harness.Request
	for i := range fake.workerRequests {
		prompt := fake.workerRequests[i].Prompt
		if strings.Contains(prompt, "\n## Phase 2:") &&
			!strings.Contains(prompt, "# Finish phase") {
			phaseTwo = &fake.workerRequests[i]
			break
		}
	}
	require.NotNil(t, phaseTwo, "phase 2 ran a worker turn")
	assert.Equal(t, "phase-two", phaseTwo.Model)
}

func TestRunResumeAppliesPickedRoles(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	roles := orchestrate.Roles{
		Worker:    orchestrate.Role{Harness: "claude", Model: "saved-worker"},
		Reviewers: []orchestrate.Role{{Harness: "opencode", Model: "saved-reviewer"}},
		MaxRounds: 3,
	}
	stopped := startBlockedRun(t, dir, cfg, roles)

	picked := roles
	picked.Worker = orchestrate.Role{Harness: "claude", Model: "picked-worker"}
	run, resumed := resumeWithRoles(t, dir, cfg, stopped.ID, &picked)

	assert.Equal(t, orchestrate.Done, run.Status)
	require.NotNil(t, run.Roles)
	assert.Equal(t, "picked-worker", run.Roles.Worker.Model)
	require.NotEmpty(t, resumed.workerRequests)
	assert.Equal(t, "picked-worker", resumed.workerRequests[0].Model)
}

func TestRunResumeKeepsSavedRoles(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	roles := orchestrate.Roles{
		Worker:    orchestrate.Role{Harness: "claude", Model: "saved-worker"},
		Reviewers: []orchestrate.Role{{Harness: "opencode", Model: "saved-reviewer"}},
		MaxRounds: 3,
	}
	stopped := startBlockedRun(t, dir, cfg, roles)

	run, resumed := resumeWithRoles(t, dir, cfg, stopped.ID, nil)

	assert.Equal(t, orchestrate.Done, run.Status)
	require.NotNil(t, run.Roles)
	assert.Equal(t, "saved-worker", run.Roles.Worker.Model)
	require.NotEmpty(t, resumed.workerRequests)
	assert.Equal(t, "saved-worker", resumed.workerRequests[0].Model)
}

// startBlockedRun starts a run and stops it during the first worker turn.
func startBlockedRun(
	t *testing.T,
	dir string,
	cfg config.Config,
	roles orchestrate.Roles,
) *orchestrate.Run {
	t.Helper()
	blocking := &fakeHarness{blockWorkerCall: 1}
	out := &strings.Builder{}
	stopped, err := orchestrate.Start(context.Background(), orchestrate.Options{
		ProjectDir: dir,
		Config:     cfg,
		Slug:       runSlug,
		Mode:       "balanced",
		Roles:      &roles,
		Harness: func(string, harness.Options) (harness.Adapter, error) {
			return blocking, nil
		},
		Now:    func() time.Time { return fixedNow },
		Stdout: out,
		Stderr: out,
	})
	require.ErrorIs(t, err, orchestrate.ErrStopped, out.String())
	require.NotNil(t, stopped)
	return stopped
}

// resumeWithRoles continues a stopped run with an optional new lineup.
func resumeWithRoles(
	t *testing.T,
	dir string,
	cfg config.Config,
	id string,
	roles *orchestrate.Roles,
) (*orchestrate.Run, *fakeHarness) {
	t.Helper()
	resumed := &fakeHarness{}
	out := &strings.Builder{}
	run, err := orchestrate.Start(context.Background(), orchestrate.Options{
		ProjectDir: dir,
		Config:     cfg,
		Slug:       runSlug,
		Mode:       "balanced",
		RunID:      id,
		Roles:      roles,
		Harness: func(string, harness.Options) (harness.Adapter, error) {
			return resumed, nil
		},
		Now:    func() time.Time { return fixedNow },
		Stdout: out,
		Stderr: out,
	})
	require.NoError(t, err, out.String())
	return run, resumed
}
