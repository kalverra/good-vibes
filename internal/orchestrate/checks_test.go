package orchestrate_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/gitx"
	"github.com/kalverra/good-vibes/internal/harness"
	"github.com/kalverra/good-vibes/internal/orchestrate"
)

func TestCheckRowsRoundTrip(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t)
	run, err := store.New("rate-limit-api", "careful", fixedNow)
	require.NoError(t, err)
	run.Checks = []orchestrate.CheckState{
		{
			Name:       "lint",
			State:      orchestrate.CheckPassed,
			StartedAt:  "2026-10-28T12:00:00Z",
			DurationMS: 2000,
			Log:        "verify-p1-t1-a1.log",
		},
		{
			Name:       "test",
			State:      orchestrate.CheckPassed,
			DurationMS: 12000,
			Log:        "verify-p1-t1-a1.log",
			Reused:     true,
			ReusedFrom: "agent p1 t1",
		},
		{
			Name:  "build",
			State: orchestrate.CheckFailed,
			Tail:  "--- FAIL: TestThing\nmain_test.go:5: boom",
			Log:   "verify-p1-t1-a1.log",
		},
		{Name: "build", State: orchestrate.CheckQueued},
	}
	run.Gate = &orchestrate.GateState{
		Stage: orchestrate.GateStageFix,
		Checks: []orchestrate.CheckState{
			{Name: "final", State: orchestrate.CheckSkipped, Log: "verify-final-a1.log"},
		},
	}
	require.NoError(t, store.Save(run))

	loaded, err := store.Load(run.ID)
	require.NoError(t, err)
	assert.Equal(t, run.Checks, loaded.Checks)
	require.NotNil(t, loaded.Gate)
	assert.Equal(t, run.Gate.Checks, loaded.Gate.Checks)
}

func TestCheckLine(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 10, 28, 12, 0, 12, 0, time.UTC)

	checks := []orchestrate.CheckState{
		{Name: "lint", State: orchestrate.CheckPassed, DurationMS: 2000},
		{Name: "test", State: orchestrate.CheckRunning, StartedAt: "2026-10-28T12:00:00Z"},
		{Name: "build", State: orchestrate.CheckQueued},
	}
	assert.Equal(t, "lint ✓ 2s · test ● 12s · build ○", orchestrate.CheckLine(checks, now))

	reused := []orchestrate.CheckState{
		{Name: "lint", State: orchestrate.CheckPassed, DurationMS: 2000},
		{Name: "test", State: orchestrate.CheckPassed, DurationMS: 12000, Reused: true, ReusedFrom: "gate"},
	}
	assert.Equal(t, "lint ✓ 2s · test ✓ reused", orchestrate.CheckLine(reused, now),
		"a reused pass takes the word in place of its time")

	ended := []orchestrate.CheckState{
		{Name: "lint", State: orchestrate.CheckFailed, DurationMS: 3200},
		{Name: "docs", State: orchestrate.CheckSkipped},
	}
	assert.Equal(t, "lint ✗ 3s · docs –", orchestrate.CheckLine(ended, now))
	assert.Empty(t, orchestrate.CheckLine(nil, now))

	// A running row with no clock or no start time shows no elapsed time
	// rather than a wrong one.
	assert.Equal(t, "test ●", orchestrate.CheckLine(
		[]orchestrate.CheckState{{Name: "test", State: orchestrate.CheckRunning}},
		time.Time{},
	))
}

func TestRunCommandsSeeEnvProfile(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	command := `printf '%s\n' "$TMPDIR" "$TMP" "$TEMP" "$GOTMPDIR" "$PATH" "$GV_PINNED"`
	cfg.Implement.Verify = config.VerifyConfig{
		MaxFails: 5,
		Env:      map[string]string{"GV_PINNED": "pinned"},
		Checks: []config.CheckConfig{
			{
				Name: "env-fix",
				Run:  command + ` > "$TMPDIR/fix-env.txt"`,
				Fix:  true,
			},
			{
				Name: "env",
				Run:  command + ` > "$TMPDIR/check-env.txt"`,
			},
		},
	}
	cfg.Implement.Final.Verify = config.VerifyConfig{
		MaxFails: 5,
		Env:      map[string]string{"GV_FINAL": "final"},
		Checks: []config.CheckConfig{{
			Name: "final-env",
			Run:  `printf '%s' "$GV_FINAL" > "$TMPDIR/final-env.txt"`,
		}},
	}
	fake := &fakeHarness{}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	worktree := filepath.Join(dir, ".good-vibes", "worktrees", runSlug)
	temp := gitx.WorktreeTemp(worktree)
	assert.Equal(t, filepath.Dir(worktree), filepath.Dir(temp), "the temp folder is a sibling of the worktree")

	for _, name := range []string{"fix-env.txt", "check-env.txt"} {
		content, err := os.ReadFile(filepath.Join(temp, name)) //nolint:gosec // test fixture path
		require.NoError(t, err, "%s: the %s command writes its environment", name, name)
		lines := strings.Split(strings.TrimRight(string(content), "\n"), "\n")
		require.Len(t, lines, 6, name)
		assert.Equal(t, []string{temp, temp, temp, temp}, lines[:4],
			"%s: every temp variable points at the worktree's sibling folder", name)
		assert.Equal(t, os.Getenv("PATH"), lines[4], "%s: PATH comes from the binary", name)
		assert.Equal(t, "pinned", lines[5], "%s: [implement.verify] env wins", name)
	}

	finalContent, err := os.ReadFile(filepath.Join(temp, "final-env.txt")) //nolint:gosec // test fixture path
	require.NoError(t, err, "the final gate runs in the same profile")
	assert.Equal(t, "final", strings.TrimSpace(string(finalContent)),
		"final.verify env applies after the profile")

	assert.Contains(t, run.EnvProfile, "TMPDIR="+temp)
	assert.Contains(t, run.EnvProfile, "TMP="+temp)
	assert.Contains(t, run.EnvProfile, "TEMP="+temp)
	assert.Contains(t, run.EnvProfile, "GOTMPDIR="+temp)
	assert.Contains(t, run.EnvProfile, "PATH="+os.Getenv("PATH"))
	assert.Contains(t, run.EnvProfile, "GV_PINNED=pinned")
	saved, err := orchestrate.NewStore(dir).Load(run.ID)
	require.NoError(t, err)
	assert.Equal(t, run.EnvProfile, saved.EnvProfile, "the profile is saved in run state")
	assert.NoDirExists(t, filepath.Join(worktree, ".good-vibes", "tmp"),
		"the temp folder stays out of the module root")
}

func TestRunRecordsTaskCheckRows(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.Verify = config.VerifyConfig{MaxFails: 5, Checks: []config.CheckConfig{
		{Name: "lint", Run: "true"},
		{Name: "test", Run: "echo done"},
	}}
	fake := &fakeHarness{}
	observer := &recordingObserver{}

	run, output, err := startRunWithObserver(t, dir, cfg, fake, observer)
	require.NoError(t, err, output)
	require.Equal(t, orchestrate.Done, run.Status)

	require.Len(t, run.Checks, 2, "the cursor keeps the last verify's rows")
	assert.Equal(t, "lint", run.Checks[0].Name)
	assert.Equal(t, orchestrate.CheckPassed, run.Checks[0].State)
	assert.Equal(t, "test", run.Checks[1].Name)
	assert.Equal(t, orchestrate.CheckPassed, run.Checks[1].State)
	assert.NotEmpty(t, run.Checks[0].StartedAt, "a row records when its check started")
	assert.Equal(t, run.Checks[0].Log, run.Checks[1].Log)
	assert.Contains(t, run.Checks[0].Log, "verify-p")

	var sawRunning, sawDone bool
	for _, event := range observer.snapshot() {
		if event.Kind != orchestrate.EventCheck {
			continue
		}
		require.Len(t, event.Checks, 2)
		assert.Equal(t, "lint", event.Checks[0].Name)
		if event.Checks[0].State == orchestrate.CheckRunning {
			assert.Equal(t, orchestrate.CheckQueued, event.Checks[1].State,
				"a serial gate reports the next check queued")
			sawRunning = true
		}
		if event.Checks[0].State == orchestrate.CheckPassed &&
			event.Checks[1].State == orchestrate.CheckPassed {
			sawDone = true
		}
	}
	assert.True(t, sawRunning, "EventCheck reports a check as it starts")
	assert.True(t, sawDone, "EventCheck reports the finished rows")
}

func TestRunSettlesChecksBeforeVerifyDone(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.Verify = config.VerifyConfig{MaxFails: 5, Parallel: true, Checks: []config.CheckConfig{
		{Name: "lint", Run: "true"},
		{Name: "test", Run: "echo done"},
	}}
	fake := &fakeHarness{}
	observer := &recordingObserver{}

	run, output, err := startRunWithObserver(t, dir, cfg, fake, observer)
	require.NoError(t, err, output)
	require.Equal(t, orchestrate.Done, run.Status)

	// Parallel checks report progress from their own goroutines, so an older
	// copy can arrive last. The settle event before verify-done restates the
	// rows the gate ended on, whatever order the reports arrived in.
	events := observer.snapshot()
	lastCheck, lastVerify := -1, -1
	for i, event := range events {
		switch event.Kind {
		case orchestrate.EventCheck:
			if event.Lane == 0 {
				lastCheck = i
			}
		case orchestrate.EventVerifyDone:
			lastVerify = i
		}
	}
	require.NotEqual(t, -1, lastCheck, "the run reports check rows")
	require.NotEqual(t, -1, lastVerify, "the run reports verify-done")
	assert.Less(t, lastCheck, lastVerify, "the settled rows arrive before verify-done")
	require.Len(t, events[lastCheck].Checks, 2)
	for _, check := range events[lastCheck].Checks {
		assert.Equal(t, orchestrate.CheckPassed, check.State,
			"the last check event holds the settled rows, not a running one")
	}
}

func TestRunRecordsReusedTaskChecks(t *testing.T) {
	t.Parallel()
	// Two real tasks in one phase. The worker writes work.txt on the first
	// turn and leaves it alone, so the second task's gate sees the same check
	// inputs and reuses the pass the first task earned.
	design := `# Design: Rate limit the API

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
- [ ] Second task
- [ ] Docs: none (test)
`
	dir, cfg := newRunProjectWithDesign(t, design)
	cfg.Implement.Verify = config.VerifyConfig{MaxFails: 5, Checks: []config.CheckConfig{{
		Name:  "stable",
		Run:   `sleep 0.02; printf x >> "$TMPDIR/reuse-count.txt"`,
		Paths: []string{"work.txt"},
	}}}
	fake := &fakeHarness{
		skipWorkWrite: true,
		onWorker: func(_ *fakeHarness, req harness.Request) error {
			if req.Step.Kind != orchestrate.StepTask || req.Step.Task != 1 {
				return nil
			}
			return os.WriteFile(filepath.Join(req.Dir, "work.txt"), []byte("stable\n"), 0o600)
		},
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	require.Equal(t, orchestrate.Done, run.Status)

	require.Len(t, run.Checks, 1)
	assert.Equal(t, orchestrate.CheckPassed, run.Checks[0].State)
	assert.True(t, run.Checks[0].Reused, "the second task gate reuses the first task's pass")
	assert.Equal(t, "gate", run.Checks[0].ReusedFrom)
	assert.Positive(t, run.Checks[0].DurationMS, "a reused row keeps the original time")

	worktree := filepath.Join(dir, ".good-vibes", "worktrees", runSlug)
	runsPath := filepath.Join(gitx.WorktreeTemp(worktree), "reuse-count.txt")
	content, err := os.ReadFile(runsPath) //nolint:gosec // test fixture path
	require.NoError(t, err)
	assert.Equal(t, 1, strings.Count(string(content), "x"), "the reused check did not run again")
}

const fixingCheckEndToEndConfig = `
[implement.profiles.careful]
review_cadence = "task"

[implement.verify]
parallel = false

[[implement.verify.checks]]
name = "fixer"
run = 'mkdir -p gen && cp source.txt gen/out.txt'
fix = true
paths = ["source.txt", "gen/**"]

[[implement.verify.checks]]
name = "stray"
run = 'printf x >> stray.txt'
paths = ["source.txt"]

[[implement.verify.checks]]
name = "reader"
run = 'test -f pass.txt'

[[implement.verify.checks]]
name = "docs"
run = "true"
paths = ["docs/**"]
`

const fixingCheckEndToEndDesign = `# Design: Rate limit the API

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
- [ ] Second task
`

// TestRunFixingCheckEndToEnd covers the design's end-to-end requirement with one
// fixing check and a reader. The worker records a fixer pass through the CLI,
// the first task gate reuses it, and the second task edits a covered input so
// the gate runs the fixer live. The rows settle to the real statuses, the log
// and worker feedback name the fixer's writes, and only the unmarked writer
// reaches the moved-file warning.
func TestRunFixingCheckEndToEnd(t *testing.T) {
	t.Parallel()
	dir, _ := newRunProjectWithDesign(t, fixingCheckEndToEndDesign)
	require.NoError(t, fsx.WriteFile(
		filepath.Join(dir, "good-vibes.toml"),
		[]byte(fixingCheckEndToEndConfig),
	))
	gitRun(t, dir, "add", "-A")
	gitRun(t, dir, "commit", "-q", "-m", "fixing check")
	cfg := agentVerifyRunConfig(t, dir)

	fake := &fakeHarness{
		skipWorkWrite: true,
		onWorker: func(f *fakeHarness, req harness.Request) error {
			switch f.workerCount() {
			case 1:
				// Write the fixer's input, then record the pass the way a
				// worker would, so the task gate reuses the agent's run.
				if err := os.WriteFile(
					filepath.Join(req.Dir, "source.txt"), []byte("first\n"), 0o600,
				); err != nil {
					return err
				}
				err := runAgentVerify(req.Dir, "verify", "fixer")
				return err
			case 2:
				// The gate fix round only has to make the reader pass.
				return os.WriteFile(filepath.Join(req.Dir, "pass.txt"), []byte("ok\n"), 0o600)
			case 3:
				// Edit a covered input, so the second task's gate runs the
				// fixer live instead of reusing a record.
				return os.WriteFile(filepath.Join(req.Dir, "source.txt"), []byte("second\n"), 0o600)
			default:
				return nil
			}
		},
	}
	observer := &recordingObserver{}

	run, output, err := startRunWithObserver(t, dir, cfg, fake, observer)
	require.NoError(t, err, output)
	require.Equal(t, orchestrate.Done, run.Status)

	require.Len(t, run.Checks, 4, "the last gate keeps every configured row")
	assert.Equal(t, "fixer", run.Checks[0].Name)
	assert.Equal(t, orchestrate.CheckPassed, run.Checks[0].State)
	assert.False(t, run.Checks[0].Reused,
		"the second task changed a covered input, so the fixer ran live")
	assert.Equal(t, orchestrate.CheckPassed, run.Checks[1].State)
	assert.Equal(t, orchestrate.CheckPassed, run.Checks[2].State)
	assert.Equal(t, orchestrate.CheckSkipped, run.Checks[3].State)

	firstLog := "verify-p1-t1-a2.log"
	var settled []orchestrate.CheckState
	queuedDocs := false
	for _, event := range observer.snapshot() {
		if event.Kind != orchestrate.EventCheck || len(event.Checks) != 4 {
			continue
		}
		if event.Checks[0].Log != firstLog {
			continue
		}
		settled = event.Checks
		if event.Checks[3].State == orchestrate.CheckQueued {
			queuedDocs = true
		}
	}
	require.NotNil(t, settled, "the run reports the first task's rows")
	assert.True(t, queuedDocs, "a skipped row waits queued until the fixing checks finish")
	assert.Equal(t, orchestrate.CheckPassed, settled[0].State)
	assert.True(t, settled[0].Reused, "the task gate reuses the worker's pass")
	assert.Equal(t, "agent p1 t1", settled[0].ReusedFrom)
	assert.Equal(t, orchestrate.CheckPassed, settled[2].State)
	assert.Equal(t, orchestrate.CheckSkipped, settled[3].State, "the queued row settles to skipped")
	for _, check := range settled {
		assert.NotEqual(t, orchestrate.CheckQueued, check.State,
			"every row settles before verify-done")
	}

	runDir := filepath.Join(dir, ".good-vibes", "runs", run.ID)
	reusedLog := readDesign(t, filepath.Join(runDir, firstLog))
	assert.Contains(t, reusedLog, "### fixer (passed, reused from agent p1 t1")
	assert.Contains(t, reusedLog, "Changed: gen/out.txt")
	liveLog := readDesign(t, filepath.Join(runDir, "verify-p1-t2-a2.log"))
	assert.Contains(t, liveLog, "### fixer (passed, ")
	assert.NotContains(t, liveLog, "### fixer (passed, reused")
	assert.Contains(t, liveLog, "Changed: gen/out.txt")

	require.GreaterOrEqual(t, len(fake.workerRequests), 2)
	assert.Contains(t, fake.workerRequests[1].Prompt, "fixer changed: gen/out.txt",
		"worker feedback names the fixer's original writes")
	assert.Contains(t, fake.workerRequests[1].Prompt, "Skipped: docs (no matching files)")

	warnings := 0
	for _, event := range observer.snapshot() {
		if event.Kind != orchestrate.EventLog ||
			!strings.Contains(event.Log, "set fix = true for a check that may write") {
			continue
		}
		warnings++
		assert.Contains(t, event.Log, "stray.txt", "the warning names the unmarked writer")
		assert.NotContains(t, event.Log, "gen/out.txt", "a marked fixer never reaches the warning")
	}
	assert.Positive(t, warnings, "the unmarked writer emits the warning")
}

func TestRunReusesTaskChecksOnFixRound(t *testing.T) {
	t.Parallel()
	// One real task. The worker writes work.txt once, and its fix round rewrites
	// the same note, so the second gate sees the same check inputs and reuses the
	// pass the first gate earned.
	design := `# Design: Rate limit the API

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
`
	dir, cfg := newRunProjectWithDesign(t, design)
	cfg.Implement.Verify = config.VerifyConfig{MaxFails: 5, Checks: []config.CheckConfig{{
		Name:  "stable",
		Run:   `sleep 0.02; printf x >> "$TMPDIR/reuse-count.txt"`,
		Paths: []string{"work.txt"},
	}}}
	fake := &fakeHarness{
		skipWorkWrite: true,
		onWorker: func(_ *fakeHarness, req harness.Request) error {
			if req.Step.Kind != orchestrate.StepTask || req.Step.Task != 1 {
				return nil
			}
			path := filepath.Join(req.Dir, "work.txt")
			if _, err := os.Stat(path); err == nil {
				return nil
			}
			return os.WriteFile(path, []byte("stable\n"), 0o600)
		},
	}
	fake.onReviewer = func(f *fakeHarness, path string) error {
		if f.reviewerCount() == 1 {
			return writeVerdict(path, "changes", "- the task needs another look")
		}
		return nil
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	require.Equal(t, orchestrate.Done, run.Status)

	require.Len(t, run.Checks, 1)
	assert.Equal(t, orchestrate.CheckPassed, run.Checks[0].State)
	assert.True(t, run.Checks[0].Reused, "the fix round reuses the first gate's pass")
	assert.Equal(t, "gate", run.Checks[0].ReusedFrom)
	assert.Positive(t, run.Checks[0].DurationMS, "a reused row keeps the original time")

	worktree := filepath.Join(dir, ".good-vibes", "worktrees", runSlug)
	runsPath := filepath.Join(gitx.WorktreeTemp(worktree), "reuse-count.txt")
	content, err := os.ReadFile(runsPath) //nolint:gosec // test fixture path
	require.NoError(t, err)
	assert.Equal(t, 1, strings.Count(string(content), "x"), "the reused check did not run again")
}

func TestRunRecordsFinalGateCheckRows(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.Final.Verify = gateConfig("true", "false")
	cfg.Implement.Final.Verify.MaxFails = 1
	fake := &fakeHarness{}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	require.NotNil(t, run.Gate)
	require.Len(t, run.Gate.Checks, 2, "the final gate keeps its own rows")
	assert.Equal(t, "check-1", run.Gate.Checks[0].Name)
	assert.Equal(t, orchestrate.CheckPassed, run.Gate.Checks[0].State)
	assert.Equal(t, "check-2", run.Gate.Checks[1].Name)
	assert.Equal(t, orchestrate.CheckFailed, run.Gate.Checks[1].State)
	assert.Contains(t, run.Gate.Checks[1].Tail, "exit status")
	assert.Equal(t, run.Gate.Checks[0].Log, run.Gate.Checks[1].Log)
	assert.Contains(t, run.Gate.Checks[0].Log, "verify-final-a")
}

func TestFinalGateRunsFreshDespiteRecordedPass(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	// The check keys on work.txt, which the fake worker writes once and never
	// changes again. The first task gate records a pass; the final gate sees
	// the same inputs, so only its missing store keeps it from reusing one.
	command := `printf x >> "$TMPDIR/final-runs.txt"`
	verify := config.VerifyConfig{MaxFails: 5, Checks: []config.CheckConfig{{
		Name:  "stable",
		Run:   command,
		Paths: []string{"work.txt"},
	}}}
	cfg.Implement.Verify = verify
	cfg.Implement.Final.Verify = verify
	fake := &fakeHarness{
		skipWorkWrite: true,
		onWorker: func(_ *fakeHarness, req harness.Request) error {
			return os.WriteFile(filepath.Join(req.Dir, "work.txt"), []byte("stable\n"), 0o600)
		},
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	require.Equal(t, orchestrate.Done, run.Status)

	worktree := filepath.Join(dir, ".good-vibes", "worktrees", runSlug)
	runsPath := filepath.Join(gitx.WorktreeTemp(worktree), "final-runs.txt")
	content, err := os.ReadFile(runsPath) //nolint:gosec // test fixture path
	require.NoError(t, err)
	assert.Equal(t, 2, strings.Count(string(content), "x"),
		"the task gate recorded a pass, and the final gate still ran its check")

	require.Len(t, run.Gate.Checks, 1, "the final gate keeps its own rows")
	assert.Equal(t, orchestrate.CheckPassed, run.Gate.Checks[0].State)
}
