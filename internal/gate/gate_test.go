package gate_test

import (
	"context"
	"encoding/json"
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
	"github.com/kalverra/good-vibes/internal/gate"
)

// newRepo creates a git worktree with one committed file.
func newRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	git(t, dir, "init", "-q")
	git(t, dir, "config", "user.email", "test@example.com")
	git(t, dir, "config", "user.name", "Test")
	git(t, dir, "config", "commit.gpgsign", "false")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "README.md"), []byte("base\n"), 0o600))
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-q", "-m", "base")
	return dir
}

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	//nolint:gosec // tests run git with fixed arguments
	cmd := exec.CommandContext(context.Background(), "git", args...)
	cmd.Dir = dir
	output, err := cmd.CombinedOutput()
	require.NoError(t, err, string(output))
}

func check(name, run string) config.CheckConfig {
	return config.CheckConfig{Name: name, Run: run}
}

func TestRunRunsEveryCheckAfterFailure(t *testing.T) {
	t.Parallel()
	for _, parallel := range []bool{false, true} {
		t.Run(fmt.Sprintf("parallel=%v", parallel), func(t *testing.T) {
			t.Parallel()
			dir := newRepo(t)

			result := gate.Run(context.Background(), gate.Options{
				Dir: dir,
				Config: config.VerifyConfig{
					Parallel: parallel,
					Checks: []config.CheckConfig{
						check("first", "echo first; false"),
						check("second", "echo second"),
					},
				},
			})

			require.False(t, result.Passed())
			require.Len(t, result.Checks, 2)
			assert.Equal(t, gate.Failed, result.Checks[0].Status)
			assert.Equal(t, gate.Passed, result.Checks[1].Status,
				"a failure in the first check does not cancel the second")
			assert.Contains(t, result.Checks[1].Output, "second")
			assert.Equal(t, []string{"first"}, result.FailedNames())
		})
	}
}

func TestRunSkipsChecksWithNoMatchingChanges(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)

	result := gate.Run(context.Background(), gate.Options{
		Dir: dir,
		Config: config.VerifyConfig{
			Checks: []config.CheckConfig{
				{
					Name:  "lint",
					Run:   "true",
					Paths: []string{"**/*.go", "go.mod"},
				},
				{
					Name:  "docs",
					Run:   "false",
					Paths: []string{"docs/**"},
				},
				check("always", "true"),
			},
		},
		Changed: []string{"internal/app/main.go"},
	})

	assert.True(t, result.Passed(), "the skipped docs check never fails")
	require.Len(t, result.Checks, 3)
	assert.Equal(t, gate.Passed, result.Checks[0].Status)
	assert.Equal(t, gate.Skipped, result.Checks[1].Status)
	assert.Equal(t, gate.Passed, result.Checks[2].Status, "a check without paths always runs")
	assert.Contains(t, result.Summary(), "skipped: docs (no matching files)")
	assert.Contains(t, result.Log(), "### docs (skipped)")
}

func TestRunNilChangedRunsEveryCheck(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)

	result := gate.Run(context.Background(), gate.Options{
		Dir: dir,
		Config: config.VerifyConfig{
			Checks: []config.CheckConfig{
				{Name: "docs", Run: "true", Paths: []string{"docs/**"}},
			},
		},
	})

	assert.Equal(t, gate.Passed, result.Checks[0].Status)
	assert.Empty(t, result.Skipped())
}

func TestRunRunsNarrowCheckWhenOnlyATaskNoteChanged(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)

	result := gate.Run(context.Background(), gate.Options{
		Dir: dir,
		Config: config.VerifyConfig{
			Checks: []config.CheckConfig{
				{Name: "docs", Run: "true", Paths: []string{"docs/**"}},
			},
		},
		Changed: []string{"changes/rate-limit-api/handoffs/notes/task-1.md"},
	})

	assert.Equal(t, gate.Passed, result.Checks[0].Status,
		"a binary-owned note is not a reason to skip a narrow check")
}

func TestRunRecordsFilesChangedByChecks(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)

	result := gate.Run(context.Background(), gate.Options{
		Dir: dir,
		Config: config.VerifyConfig{
			Checks: []config.CheckConfig{
				check("generates", "printf 'made\\n' > generated.txt"),
			},
		},
	})

	assert.True(t, result.Passed(), "a check that writes files still passes")
	assert.Equal(t, []string{"generated.txt"}, result.Moved)
	assert.Contains(t, result.Summary(), "checks changed: generated.txt")
}

func TestRunCancellationStopsChecks(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	started := time.Now()
	result := gate.Run(ctx, gate.Options{
		Dir: dir,
		Config: config.VerifyConfig{
			Checks: []config.CheckConfig{check("slow", "sleep 5")},
		},
	})

	assert.Less(t, time.Since(started), 3*time.Second)
	require.Len(t, result.Checks, 1)
	assert.Equal(t, gate.Failed, result.Checks[0].Status)
}

// A shell may fork its command instead of execing it, so the child holds the
// output pipe open after a cancel kills the shell. The gate must stop the whole
// process group, or it waits for a check that no longer has a parent.
func TestRunCancellationStopsSpawnedCommands(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	started := time.Now()
	result := gate.Run(ctx, gate.Options{
		Dir: dir,
		Config: config.VerifyConfig{
			Checks: []config.CheckConfig{check("spawns", "sleep 5 & wait")},
		},
	})

	assert.Less(t, time.Since(started), 3*time.Second)
	require.Len(t, result.Checks, 1)
	assert.Equal(t, gate.Failed, result.Checks[0].Status)
}

func TestFingerprintIgnoresDurations(t *testing.T) {
	t.Parallel()
	first := gate.Result{Checks: []gate.CheckResult{{
		Name:   "test",
		Status: gate.Failed,
		Output: "--- FAIL: TestThing (0.12s)\nmain_test.go:4: boom\nFAIL\texample.com/pkg\t0.532s",
	}}}
	second := gate.Result{Checks: []gate.CheckResult{{
		Name:   "test",
		Status: gate.Failed,
		Output: "--- FAIL: TestThing (0.31s)\nmain_test.go:4: boom\nFAIL\texample.com/pkg\t1.204s",
	}}}
	assert.Equal(t, first.Fingerprint(), second.Fingerprint())

	changed := gate.Result{Checks: []gate.CheckResult{{
		Name:   "test",
		Status: gate.Failed,
		Output: "--- FAIL: TestThing (0.12s)\nmain_test.go:5: boom",
	}}}
	assert.NotEqual(t, first.Fingerprint(), changed.Fingerprint())
}

func TestFingerprintIgnoresOrderAndCached(t *testing.T) {
	t.Parallel()
	first := gate.Result{Checks: []gate.CheckResult{
		{
			Name:   "test",
			Status: gate.Failed,
			Output: "--- FAIL: TestB (0.12s)\nmain_test.go:9: boom\n--- FAIL: TestA (0.31s)\nmain_test.go:3: boom\nok\texample.com/pkg\t1.204s",
		},
	}}
	second := gate.Result{Checks: []gate.CheckResult{
		{
			Name:   "test",
			Status: gate.Failed,
			Output: "ok\texample.com/pkg\t(cached)\n--- FAIL: TestA (0.44s)\nmain_test.go:3: boom\n--- FAIL: TestB (0.55s)\nmain_test.go:9: boom\nmain_test.go:9: boom",
		},
	}}
	assert.Equal(t, first.Fingerprint(), second.Fingerprint(),
		"order, repetition, durations, and cached markers do not change the fingerprint")

	changed := gate.Result{Checks: []gate.CheckResult{{
		Name:   "test",
		Status: gate.Failed,
		Output: "--- FAIL: TestA (0.12s)\nmain_test.go:4: boom",
	}}}
	assert.NotEqual(t, first.Fingerprint(), changed.Fingerprint(), "a different failing line changes the fingerprint")
}

func TestFeedbackKeepsTail(t *testing.T) {
	t.Parallel()
	var lines []string
	for i := 1; i <= 100; i++ {
		lines = append(lines, fmt.Sprintf("line %d", i))
	}
	result := gate.Result{Checks: []gate.CheckResult{{
		Name:    "lint",
		Command: "golangci-lint run ./...",
		Status:  gate.Failed,
		Output:  strings.Join(lines, "\n"),
	}}}

	feedback := result.Feedback(5)

	assert.Contains(t, feedback, "lint failed")
	assert.Contains(t, feedback, "golangci-lint run ./...")
	assert.Contains(t, feedback, "line 100")
	assert.NotContains(t, feedback, "line 90")
	assert.Contains(t, feedback, "verify log")
}

func TestSummaryListsChecksAndSkipped(t *testing.T) {
	t.Parallel()
	result := gate.Result{
		Checks: []gate.CheckResult{
			{Name: "lint", Status: gate.Passed, Duration: 4200 * time.Millisecond},
			{Name: "docs", Status: gate.Skipped},
		},
	}

	assert.Equal(t, "verify passed: lint 4.2s; skipped: docs (no matching files)",
		result.Summary())
}

// progressCall is one Progress report from a gate run.
type progressCall struct {
	index  int
	name   string
	status gate.Status
}

// progressRecorder collects Progress calls from every goroutine a gate uses.
type progressRecorder struct {
	mu    sync.Mutex
	calls []progressCall
}

func (r *progressRecorder) record(index int, check gate.CheckResult) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, progressCall{index: index, name: check.Name, status: check.Status})
}

func (r *progressRecorder) snapshot() []progressCall {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]progressCall(nil), r.calls...)
}

// statusesFor returns one index's statuses in the order they were reported.
func statusesFor(calls []progressCall, index int) []gate.Status {
	statuses := make([]gate.Status, 0, len(calls))
	for _, call := range calls {
		if call.index == index {
			statuses = append(statuses, call.status)
		}
	}
	return statuses
}

func TestRunReportsCheckProgressInOrder(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	recorder := &progressRecorder{}

	gate.Run(context.Background(), gate.Options{
		Dir: dir,
		Config: config.VerifyConfig{
			Checks: []config.CheckConfig{
				{Name: "docs", Run: "true", Paths: []string{"docs/**"}},
				check("lint", "true"),
				check("test", "echo failing; false"),
			},
		},
		Changed:  []string{"internal/app/main.go"},
		Progress: recorder.record,
	})

	calls := recorder.snapshot()
	require.NotEmpty(t, calls)
	assert.Equal(t, progressCall{index: 0, name: "docs", status: gate.Skipped}, calls[0],
		"a skipped check is reported before any check runs")
	assert.Equal(t, []gate.Status{gate.Running, gate.Passed}, statusesFor(calls, 1))
	assert.Equal(t, []gate.Status{gate.Running, gate.Failed}, statusesFor(calls, 2))
	assert.Equal(t, []gate.Status{gate.Skipped}, statusesFor(calls, 0))
}

func TestRunReportsParallelCheckProgress(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	recorder := &progressRecorder{}

	gate.Run(context.Background(), gate.Options{
		Dir: dir,
		Config: config.VerifyConfig{
			Parallel: true,
			Checks: []config.CheckConfig{
				{Name: "docs", Run: "true", Paths: []string{"docs/**"}},
				check("lint", "sleep 0.1"),
				check("test", "sleep 0.1; false"),
			},
		},
		Changed:  []string{"internal/app/main.go"},
		Progress: recorder.record,
	})

	calls := recorder.snapshot()
	require.NotEmpty(t, calls)
	assert.Equal(t, progressCall{index: 0, name: "docs", status: gate.Skipped}, calls[0],
		"a skipped check is reported before any check runs")
	assert.Equal(t, []gate.Status{gate.Running, gate.Passed}, statusesFor(calls, 1))
	assert.Equal(t, []gate.Status{gate.Running, gate.Failed}, statusesFor(calls, 2))
}

func TestRunReportsCanceledChecks(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	recorder := &progressRecorder{}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	started := filepath.Join(dir, "slow-started")
	go func() {
		for {
			if _, err := os.Stat(started); err == nil {
				cancel()
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
	}()

	result := gate.Run(ctx, gate.Options{
		Dir: dir,
		Config: config.VerifyConfig{
			Checks: []config.CheckConfig{
				check("slow", fmt.Sprintf("touch %q; sleep 5", started)),
				check("after", "true"),
			},
		},
		Progress: recorder.record,
	})

	calls := recorder.snapshot()
	assert.Equal(t, []gate.Status{gate.Running, gate.Failed}, statusesFor(calls, 0),
		"a running check reports its canceled end")
	assert.Equal(t, []gate.Status{gate.Failed}, statusesFor(calls, 1),
		"a check that never starts still reports its final canceled result")
	assert.Equal(t, "canceled", result.Checks[0].Output)
	assert.Equal(t, "canceled", result.Checks[1].Output)
}

// newCheckStore returns a file store in a fresh folder and that folder.
func newCheckStore(t *testing.T) (gate.Store, string) {
	t.Helper()
	dir := t.TempDir()
	return gate.NewFileStore(dir), dir
}

// storedRecords names the record files a store holds.
func storedRecords(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	require.NoError(t, err)
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

func TestRunReusesPassingCheck(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	store, storeDir := newCheckStore(t)
	check := check("test", "printf 'ok\\n'")
	calls := 0
	opts := gate.Options{
		Dir:    dir,
		Config: config.VerifyConfig{Checks: []config.CheckConfig{check}},
		Store:  store,
		Exec: func(context.Context, string, []string, string) (string, error) {
			calls++
			return "ok\n", nil
		},
	}

	first := gate.Run(context.Background(), opts)
	require.True(t, first.Passed())
	assert.Nil(t, first.Checks[0].Reused, "the first pass ran live")
	assert.Equal(t, 1, calls)

	// A later gate builds a fresh store over the same run folder.
	opts.Store = gate.NewFileStore(storeDir)
	second := gate.Run(context.Background(), opts)
	require.True(t, second.Passed())
	require.NotNil(t, second.Checks[0].Reused, "the unchanged tree reuses the pass")
	assert.Equal(t, gate.Passed, second.Checks[0].Status)
	assert.Equal(t, "gate", second.Checks[0].Reused.Source)
	assert.Equal(t, first.Checks[0].Duration.Milliseconds(), second.Checks[0].Reused.DurationMS)
	assert.Equal(t, "ok", second.Checks[0].Output, "the stored tail fills the result")
	assert.Equal(t, 1, calls, "a reused check does not run")

	// Every surface that words a result names the reuse.
	assert.Contains(t, second.Log(), "### test (passed, reused from gate at ")
	assert.Contains(t, second.Log(), ", ran ")
	assert.Contains(t, second.Log(), "ok", "the log prints the stored tail")
	assert.Contains(t, second.Summary(), "test reused")
}

func TestRunReuseMissesWhenMatchedFileChanges(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	store, _ := newCheckStore(t)
	docs := filepath.Join(dir, "docs")
	require.NoError(t, os.MkdirAll(docs, 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(docs, "a.md"), []byte("one\n"), 0o600))
	calls := 0
	opts := gate.Options{
		Dir: dir,
		Config: config.VerifyConfig{Checks: []config.CheckConfig{{
			Name:  "docs",
			Run:   "true",
			Paths: []string{"docs/**"},
		}}},
		Store: store,
		Exec: func(context.Context, string, []string, string) (string, error) {
			calls++
			return "", nil
		},
	}

	gate.Run(context.Background(), opts)
	require.Equal(t, 1, calls)

	require.NoError(t, os.WriteFile(filepath.Join(docs, "a.md"), []byte("two\n"), 0o600))
	changed := gate.Run(context.Background(), opts)
	assert.Nil(t, changed.Checks[0].Reused, "a file inside the paths is an input")
	assert.Equal(t, 2, calls)

	require.NoError(t, os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("outside\n"), 0o600))
	outside := gate.Run(context.Background(), opts)
	assert.NotNil(t, outside.Checks[0].Reused, "a file outside the paths does not move the key")
	assert.Equal(t, 2, calls)
}

func TestRunReuseMissesWhenCommandChanges(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	store, _ := newCheckStore(t)
	calls := 0
	opts := gate.Options{
		Dir:    dir,
		Config: config.VerifyConfig{Checks: []config.CheckConfig{check("test", "one")}},
		Store:  store,
		Exec: func(context.Context, string, []string, string) (string, error) {
			calls++
			return "", nil
		},
	}

	gate.Run(context.Background(), opts)
	opts.Config.Checks[0].Run = "two"
	changed := gate.Run(context.Background(), opts)

	assert.Nil(t, changed.Checks[0].Reused, "a different command cannot reuse the pass")
	assert.Equal(t, 2, calls)
}

func TestRunReuseMissesWhenKeyEnvChanges(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	store, _ := newCheckStore(t)
	calls := 0
	opts := gate.Options{
		Dir:    dir,
		Config: config.VerifyConfig{Checks: []config.CheckConfig{check("test", "true")}},
		Store:  store,
		KeyEnv: []string{"GOFLAGS=-mod=mod"},
		Exec: func(context.Context, string, []string, string) (string, error) {
			calls++
			return "", nil
		},
	}

	gate.Run(context.Background(), opts)
	opts.KeyEnv = []string{"GOFLAGS=-mod=vendor"}
	changed := gate.Run(context.Background(), opts)
	assert.Nil(t, changed.Checks[0].Reused, "a pinned variable moves the cache key")
	assert.Equal(t, 2, calls)

	opts.KeyEnv = []string{"GOFLAGS=-mod=mod"}
	again := gate.Run(context.Background(), opts)
	assert.NotNil(t, again.Checks[0].Reused, "the original environment still has its record")
	assert.Equal(t, 2, calls)
}

func TestRunDoesNotRecordCheckThatMovesInputs(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	store, storeDir := newCheckStore(t)
	calls := 0
	opts := gate.Options{
		Dir:    dir,
		Config: config.VerifyConfig{Checks: []config.CheckConfig{check("writes", "true")}},
		Store:  store,
		Exec: func(_ context.Context, dir string, _ []string, _ string) (string, error) {
			calls++
			content := fmt.Sprintf("run %d\n", calls)
			return "", os.WriteFile(filepath.Join(dir, "data.txt"), []byte(content), 0o600)
		},
	}

	gate.Run(context.Background(), opts)
	assert.Empty(t, storedRecords(t, storeDir),
		"a check that writes a matched file raced its own key")

	gate.Run(context.Background(), opts)
	assert.Empty(t, storedRecords(t, storeDir), "a changing input is never stored")
	assert.Equal(t, 2, calls)
}

func TestRunReuseWithNoPathsCoversTheWholeTree(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".gitignore"), []byte("ignored/\n"), 0o600))
	git(t, dir, "add", ".gitignore")
	git(t, dir, "commit", "-q", "-m", "ignore")
	store, _ := newCheckStore(t)
	calls := 0
	opts := gate.Options{
		Dir:    dir,
		Config: config.VerifyConfig{Checks: []config.CheckConfig{check("all", "true")}},
		Store:  store,
		Exec: func(context.Context, string, []string, string) (string, error) {
			calls++
			return "", nil
		},
	}

	gate.Run(context.Background(), opts)
	require.Equal(t, 1, calls)

	require.NoError(t, os.MkdirAll(filepath.Join(dir, "ignored"), 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "ignored", "blob"), []byte("x"), 0o600))
	ignored := gate.Run(context.Background(), opts)
	assert.NotNil(t, ignored.Checks[0].Reused, "an ignored file is not an input")
	assert.Equal(t, 1, calls)

	notes := filepath.Join(dir, "changes", "rate-limit-api", "handoffs", "notes")
	require.NoError(t, os.MkdirAll(notes, 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(notes, "task-1.md"), []byte("notes\n"), 0o600))
	noted := gate.Run(context.Background(), opts)
	assert.NotNil(t, noted.Checks[0].Reused, "the binary's task notes are not check inputs")
	assert.Equal(t, 1, calls)

	require.NoError(t, os.WriteFile(filepath.Join(dir, "README.md"), []byte("changed\n"), 0o600))
	changed := gate.Run(context.Background(), opts)
	assert.Nil(t, changed.Checks[0].Reused, "a check without paths keys on every file")
	assert.Equal(t, 2, calls)
}

func TestRunNeverRecordsFailure(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	store, storeDir := newCheckStore(t)
	calls := 0
	opts := gate.Options{
		Dir:    dir,
		Config: config.VerifyConfig{Checks: []config.CheckConfig{check("test", "true")}},
		Store:  store,
		Exec: func(context.Context, string, []string, string) (string, error) {
			calls++
			if calls == 1 {
				return "boom", errors.New("exit status 1")
			}
			return "ok", nil
		},
	}

	failed := gate.Run(context.Background(), opts)
	assert.Equal(t, gate.Failed, failed.Checks[0].Status)
	assert.Empty(t, storedRecords(t, storeDir), "a failure is never stored")

	passed := gate.Run(context.Background(), opts)
	assert.Nil(t, passed.Checks[0].Reused, "the failure did not leave a pass behind")
	assert.Equal(t, 2, calls)

	reused := gate.Run(context.Background(), opts)
	assert.NotNil(t, reused.Checks[0].Reused, "the live pass is reused")
	assert.Equal(t, 2, calls)
}

func TestRunRunsFixingChecksSeriallyBeforeReaders(t *testing.T) {
	t.Parallel()
	for _, parallel := range []bool{false, true} {
		t.Run(fmt.Sprintf("parallel=%v", parallel), func(t *testing.T) {
			t.Parallel()
			dir := newRepo(t)
			var mu sync.Mutex
			var order []string

			result := gate.Run(context.Background(), gate.Options{
				Dir: dir,
				Config: config.VerifyConfig{
					Parallel: parallel,
					Checks: []config.CheckConfig{
						{Name: "fmt-go", Run: "fmt-go", Fix: true},
						{Name: "test", Run: "test-reader"},
						{Name: "generate", Run: "generate", Fix: true},
						{Name: "lint", Run: "lint-reader"},
					},
				},
				Exec: func(_ context.Context, dir string, _ []string, command string) (string, error) {
					mu.Lock()
					order = append(order, command)
					mu.Unlock()
					if command == "generate" {
						return "", os.WriteFile(filepath.Join(dir, "gen.go"), []byte("package gen\n"), 0o600)
					}
					return "", nil
				},
			})

			require.True(t, result.Passed(), result.Log())
			require.Len(t, order, 4)
			assert.Equal(t, []string{"fmt-go", "generate"}, order[:2],
				"fixing checks run one at a time in config order")
			assert.ElementsMatch(t, []string{"test-reader", "lint-reader"}, order[2:],
				"no reader starts before the last fixing check finishes")
			for i, name := range []string{"fmt-go", "test", "generate", "lint"} {
				assert.Equal(t, name, result.Checks[i].Name, "results stay in config order")
				assert.Equal(t, gate.Passed, result.Checks[i].Status)
			}
		})
	}
}

func TestRunFixingCheckWritesActivateLaterChecks(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)

	result := gate.Run(context.Background(), gate.Options{
		Dir: dir,
		Config: config.VerifyConfig{
			Checks: []config.CheckConfig{
				{
					Name:  "generate",
					Run:   "printf 'package gen\\n' > gen.go",
					Fix:   true,
					Paths: []string{"spec/**"},
				},
				{
					Name:  "test",
					Run:   "true",
					Paths: []string{"**/*.go"},
				},
				{
					Name:  "fmt",
					Run:   "true",
					Fix:   true,
					Paths: []string{"**/*.go"},
				},
			},
		},
		Changed: []string{"spec/api.yaml"},
	})

	require.Len(t, result.Checks, 3)
	assert.Equal(t, gate.Passed, result.Checks[0].Status)
	assert.Equal(t, gate.Passed, result.Checks[1].Status,
		"a file written by the generator activates a later reader")
	assert.Equal(t, gate.Passed, result.Checks[2].Status,
		"a file written by the generator activates a later fixing check")
}

func TestRunSkipsFixingCheckWhenNoChangedPathMatches(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	calls := 0

	result := gate.Run(context.Background(), gate.Options{
		Dir: dir,
		Config: config.VerifyConfig{
			Checks: []config.CheckConfig{
				{Name: "generate", Run: "generate", Fix: true, Paths: []string{"spec/**"}},
				check("always", "reader"),
			},
		},
		Changed: []string{"docs/readme.md"},
		Exec: func(context.Context, string, []string, string) (string, error) {
			calls++
			return "", nil
		},
	})

	assert.Equal(t, gate.Skipped, result.Checks[0].Status,
		"an unrelated change does not run a fixing check")
	assert.Equal(t, gate.Passed, result.Checks[1].Status)
	assert.Equal(t, 1, calls, "only the reader ran")
}

func TestRunNilChangedRunsFixingChecks(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)

	result := gate.Run(context.Background(), gate.Options{
		Dir: dir,
		Config: config.VerifyConfig{
			Checks: []config.CheckConfig{
				{Name: "fmt", Run: "true", Fix: true, Paths: []string{"**/*.go"}},
			},
		},
	})

	assert.Equal(t, gate.Passed, result.Checks[0].Status)
	assert.Empty(t, result.Skipped())
}

func TestRunKeepsConfigIndexesForFixingChecks(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	recorder := &progressRecorder{}

	result := gate.Run(context.Background(), gate.Options{
		Dir: dir,
		Config: config.VerifyConfig{
			Checks: []config.CheckConfig{
				{Name: "fmt", Run: "true", Fix: true},
				{Name: "docs", Run: "true", Paths: []string{"docs/**"}},
				{Name: "generate", Run: "true", Fix: true, Paths: []string{"spec/**"}},
				check("test", "true"),
			},
		},
		Changed:  []string{"spec/api.yaml"},
		Progress: recorder.record,
	})

	names := make([]string, 0, len(result.Checks))
	for _, check := range result.Checks {
		names = append(names, check.Name)
	}
	assert.Equal(t, []string{"fmt", "docs", "generate", "test"}, names)
	assert.Equal(t, gate.Passed, result.Checks[0].Status)
	assert.Equal(t, gate.Skipped, result.Checks[1].Status,
		"a reader is still judged against the augmented changed list")
	assert.Equal(t, gate.Passed, result.Checks[2].Status)
	assert.Equal(t, gate.Passed, result.Checks[3].Status)

	calls := recorder.snapshot()
	require.NotEmpty(t, calls)
	configured := map[int]string{0: "fmt", 1: "docs", 2: "generate", 3: "test"}
	for _, call := range calls {
		assert.Equal(t, configured[call.index], call.name,
			"progress keeps the config index and name together")
	}
	assert.Equal(t, []gate.Status{gate.Running, gate.Passed}, statusesFor(calls, 0))
	assert.Equal(t, []gate.Status{gate.Skipped}, statusesFor(calls, 1))
	assert.Equal(t, []gate.Status{gate.Running, gate.Passed}, statusesFor(calls, 2))
}

func TestRunFailedFixingCheckDoesNotCancelLaterChecks(t *testing.T) {
	t.Parallel()
	for _, parallel := range []bool{false, true} {
		t.Run(fmt.Sprintf("parallel=%v", parallel), func(t *testing.T) {
			t.Parallel()
			dir := newRepo(t)

			result := gate.Run(context.Background(), gate.Options{
				Dir: dir,
				Config: config.VerifyConfig{
					Parallel: parallel,
					Checks: []config.CheckConfig{
						{Name: "bad", Run: "false", Fix: true},
						{Name: "later fixer", Run: "true", Fix: true},
						check("reader", "true"),
					},
				},
			})

			require.False(t, result.Passed())
			assert.Equal(t, []string{"bad"}, result.FailedNames())
			assert.Equal(t, gate.Passed, result.Checks[1].Status)
			assert.Equal(t, gate.Passed, result.Checks[2].Status)
			assert.NotContains(t, result.Feedback(10), "later fixer")
		})
	}
}

func TestRunCanceledFixingCheckMarksLaterChecks(t *testing.T) {
	t.Parallel()
	for _, parallel := range []bool{false, true} {
		t.Run(fmt.Sprintf("parallel=%v", parallel), func(t *testing.T) {
			t.Parallel()
			dir := newRepo(t)
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			started := filepath.Join(dir, "fixer-started")

			result := gate.Run(ctx, gate.Options{
				Dir: dir,
				Config: config.VerifyConfig{
					Parallel: parallel,
					Checks: []config.CheckConfig{
						{
							Name: "fixer",
							Run:  fmt.Sprintf("touch %q", started),
							Fix:  true,
						},
						check("reader", "true"),
					},
				},
			})

			require.Len(t, result.Checks, 2)
			for i, check := range result.Checks {
				assert.Equal(t, gate.Failed, check.Status)
				assert.Equal(t, "canceled", check.Output, "check %d", i)
			}
			_, err := os.Stat(started)
			assert.ErrorIs(t, err, os.ErrNotExist, "a canceled fixing check never starts")
		})
	}
}

// countGitStatusCalls puts a git shim first on PATH that records every status
// call and forwards to the real git. The returned func reports the count. The
// caller must not run in parallel, because the shim changes PATH.
func countGitStatusCalls(t *testing.T) func() int {
	t.Helper()
	realGit, err := exec.LookPath("git")
	require.NoError(t, err)
	dir := t.TempDir()
	logPath := filepath.Join(dir, "status.log")
	script := fmt.Sprintf(
		"#!/bin/sh\nif [ \"$1\" = status ]; then printf x >> %q; fi\nexec %q \"$@\"\n",
		logPath,
		realGit,
	)
	require.NoError(t, os.WriteFile( //nolint:gosec // the shim must be executable
		filepath.Join(dir, "git"), []byte(script), 0o755,
	))
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return func() int {
		data, err := os.ReadFile(logPath) //nolint:gosec // path comes from t.TempDir
		if errors.Is(err, os.ErrNotExist) {
			return 0
		}
		require.NoError(t, err)
		return len(data)
	}
}

func TestRunSkipsReaderSnapshotsWhenNoReaderRuns(t *testing.T) { //nolint:paralleltest // uses PATH
	for _, tc := range []struct { //nolint:paralleltest // uses PATH
		name    string
		checks  []config.CheckConfig
		changed []string
	}{
		{
			name:   "only fixing checks",
			checks: []config.CheckConfig{{Name: "fixer", Run: "true", Fix: true}},
		},
		{
			name: "every reader skipped",
			checks: []config.CheckConfig{
				{Name: "fixer", Run: "true", Fix: true},
				{Name: "docs", Run: "true", Paths: []string{"docs/**"}},
			},
			changed: []string{"internal/gate/gate.go"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := newRepo(t)
			statusCalls := countGitStatusCalls(t)

			result := gate.Run(context.Background(), gate.Options{
				Dir:     dir,
				Config:  config.VerifyConfig{Checks: tc.checks},
				Changed: tc.changed,
			})

			require.True(t, result.Passed(), result.Log())
			assert.Empty(t, result.Moved)
			assert.Equal(t, 2, statusCalls(),
				"only the fixing check's before and after snapshots read the tree")
		})
	}
}

func TestRunMovedHoldsOnlyReaderWrites(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)

	result := gate.Run(context.Background(), gate.Options{
		Dir: dir,
		Config: config.VerifyConfig{
			Checks: []config.CheckConfig{
				{Name: "fixer", Run: "printf 'fixed\\n' > fixed.txt", Fix: true},
				check("reader", "printf 'read\\n' > read.txt"),
			},
		},
	})

	require.True(t, result.Passed())
	assert.Equal(t, []string{"read.txt"}, result.Moved,
		"a fixing check's writes are not what the moved-file warning reports")
}

func TestRunFixingCheckReportsItsChangedFiles(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)

	result := gate.Run(context.Background(), gate.Options{
		Dir: dir,
		Config: config.VerifyConfig{
			Checks: []config.CheckConfig{
				{Name: "fmt", Run: "printf 'formatted\\n' > fmt.out", Fix: true},
				check("test", "true"),
			},
		},
	})

	require.True(t, result.Passed(), result.Log())
	assert.Equal(t, []string{"fmt.out"}, result.Checks[0].Changed)
	assert.Empty(t, result.Checks[1].Changed, "a reading check reports no writes")
	assert.Empty(t, result.Moved, "a marked write is not the moved-file warning")
	assert.Contains(t, result.Log(), "Changed: fmt.out")
	assert.Contains(t, result.Summary(), "fmt changed: fmt.out")
	assert.NotContains(t, result.Summary(), "checks changed: fmt.out",
		"a fixing check's writes do not ride the moved-file summary")
}

func TestRunAttributesEachFixersWriteToTheSameDirtyFile(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "shared.txt"), []byte("base\n"), 0o600))

	result := gate.Run(context.Background(), gate.Options{
		Dir: dir,
		Config: config.VerifyConfig{Checks: []config.CheckConfig{
			{Name: "first", Run: "printf 'first\\n' >> shared.txt", Fix: true},
			{Name: "second", Run: "printf 'second\\n' >> shared.txt", Fix: true},
		}},
	})

	require.True(t, result.Passed(), result.Log())
	assert.Equal(t, []string{"shared.txt"}, result.Checks[0].Changed)
	assert.Equal(t, []string{"shared.txt"}, result.Checks[1].Changed,
		"each fixer owns the diff its own command made, even to an already-dirty file")
	assert.Empty(t, result.Moved)
}

func TestRunReusedFixingCheckKeepsItsChangedFiles(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	store, storeDir := newCheckStore(t)
	calls := 0
	opts := gate.Options{
		Dir: dir,
		Config: config.VerifyConfig{Checks: []config.CheckConfig{{
			Name:  "generate",
			Run:   "generate gen.txt",
			Fix:   true,
			Paths: []string{"README.md"},
		}}},
		Store: store,
		Exec: func(_ context.Context, _ string, _ []string, _ string) (string, error) {
			calls++
			return "", os.WriteFile(filepath.Join(dir, "gen.txt"), []byte("generated\n"), 0o600)
		},
	}

	first := gate.Run(context.Background(), opts)
	require.True(t, first.Passed(), first.Log())
	assert.Equal(t, []string{"gen.txt"}, first.Checks[0].Changed)
	assert.Equal(t, 1, calls)

	// The command writes gen.txt, which its paths do not cover. The record
	// still carries the paths a later gate must report for the original run.
	records := storedRecords(t, storeDir)
	require.Len(t, records, 1)
	//nolint:gosec // record path comes from the test store
	content, err := os.ReadFile(filepath.Join(storeDir, records[0]))
	require.NoError(t, err)
	var record gate.Record
	require.NoError(t, json.Unmarshal(content, &record))
	assert.Equal(t, []string{"gen.txt"}, record.Changed)

	opts.Store = gate.NewFileStore(storeDir)
	second := gate.Run(context.Background(), opts)
	require.True(t, second.Passed(), second.Log())
	require.NotNil(t, second.Checks[0].Reused)
	assert.Equal(t, []string{"gen.txt"}, second.Checks[0].Changed,
		"a reused fixing check restores the original run's paths")
	assert.Equal(t, 1, calls, "a reused fixing check does not write again")
	assert.Empty(t, second.Moved)
	assert.Contains(t, second.Log(), "reused")
	assert.Contains(t, second.Log(), "Changed: gen.txt")
	assert.Contains(t, second.Summary(), "generate reused, changed: gen.txt")
}

func TestRunRecordsFixingCheckUnderTheTreeItLeft(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	store, storeDir := newCheckStore(t)
	gen := filepath.Join(dir, "gen")
	calls := 0
	opts := gate.Options{
		Dir: dir,
		Config: config.VerifyConfig{Checks: []config.CheckConfig{{
			Name:  "generate",
			Run:   "generate",
			Fix:   true,
			Paths: []string{"gen/**"},
		}}},
		Store: store,
		Exec: func(context.Context, string, []string, string) (string, error) {
			calls++
			if err := os.MkdirAll(gen, 0o750); err != nil {
				return "", err
			}
			return "", os.WriteFile(filepath.Join(gen, "out.go"),
				[]byte(fmt.Sprintf("generated %d\n", calls)), 0o600)
		},
	}

	first := gate.Run(context.Background(), opts)
	require.True(t, first.Passed(), first.Log())
	assert.Equal(t, []string{"gen/out.go"}, first.Checks[0].Changed)
	require.Len(t, storedRecords(t, storeDir), 1,
		"a fixer that rewrites its own inputs records the tree it left")

	second := gate.Run(context.Background(), opts)
	require.True(t, second.Passed(), second.Log())
	require.NotNil(t, second.Checks[0].Reused, "the post-run inputs are the key the next gate finds")
	assert.Equal(t, []string{"gen/out.go"}, second.Checks[0].Changed)
	assert.Equal(t, 1, calls, "a reused fixer does not run again")

	require.NoError(t, os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("notes\n"), 0o600))
	outside := gate.Run(context.Background(), opts)
	require.NotNil(t, outside.Checks[0].Reused, "an unrelated edit keeps the pass")
	assert.Equal(t, 1, calls)

	require.NoError(t, os.WriteFile(filepath.Join(gen, "out.go"), []byte("hand edited\n"), 0o600))
	stale := gate.Run(context.Background(), opts)
	assert.Nil(t, stale.Checks[0].Reused, "a covered input edit cannot keep the old pass alive")
	assert.Equal(t, 2, calls)
}

func TestRunRetriesFailedFixingCheckOnUnchangedTree(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	store, storeDir := newCheckStore(t)
	gen := filepath.Join(dir, "gen")
	calls := 0
	opts := gate.Options{
		Dir: dir,
		Config: config.VerifyConfig{Checks: []config.CheckConfig{{
			Name:  "generate",
			Run:   "generate",
			Fix:   true,
			Paths: []string{"gen/**"},
		}}},
		Store: store,
		Exec: func(context.Context, string, []string, string) (string, error) {
			calls++
			if calls == 1 {
				return "boom", errors.New("exit status 1")
			}
			if err := os.MkdirAll(gen, 0o750); err != nil {
				return "", err
			}
			return "", os.WriteFile(filepath.Join(gen, "out.go"), []byte("generated\n"), 0o600)
		},
	}

	failed := gate.Run(context.Background(), opts)
	assert.Equal(t, gate.Failed, failed.Checks[0].Status)
	assert.Empty(t, storedRecords(t, storeDir), "a failure is never stored")

	retried := gate.Run(context.Background(), opts)
	assert.Nil(t, retried.Checks[0].Reused, "an unchanged tree retries the failed fixer")
	assert.Equal(t, gate.Passed, retried.Checks[0].Status)
	require.Equal(t, 2, calls)
	assert.Len(t, storedRecords(t, storeDir), 1, "the retry's pass covers the tree it left")

	reused := gate.Run(context.Background(), opts)
	require.NotNil(t, reused.Checks[0].Reused, "the retry's pass is reused from then on")
	assert.Equal(t, 2, calls)
}

func TestRunNilStoreRunsFixingCheckFresh(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	gen := filepath.Join(dir, "gen")
	calls := 0
	opts := gate.Options{
		Dir: dir,
		Config: config.VerifyConfig{Checks: []config.CheckConfig{{
			Name:  "generate",
			Run:   "generate",
			Fix:   true,
			Paths: []string{"gen/**"},
		}}},
		Exec: func(context.Context, string, []string, string) (string, error) {
			calls++
			if err := os.MkdirAll(gen, 0o750); err != nil {
				return "", err
			}
			return "", os.WriteFile(filepath.Join(gen, "out.go"), []byte("generated\n"), 0o600)
		},
	}

	gate.Run(context.Background(), opts)
	second := gate.Run(context.Background(), opts)

	assert.Nil(t, second.Checks[0].Reused)
	assert.Equal(t, 2, calls, "the final gate's nil store always runs its fixers fresh")
}

func TestRunFreshCheckRunsFreshOnceThenTrustsTheStore(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	store := gate.NewMemoryStore()
	var ran []string
	opts := gate.Options{
		Dir: dir,
		Config: config.VerifyConfig{Checks: []config.CheckConfig{{
			Name:  "race",
			Run:   "run-race",
			Fresh: "fresh-race",
		}}},
		Store:    store,
		FreshRun: map[string]bool{"race": true},
		Exec: func(_ context.Context, _ string, _ []string, command string) (string, error) {
			ran = append(ran, command)
			return "ok\n", nil
		},
	}

	first := gate.Run(context.Background(), opts)
	require.True(t, first.Passed(), first.Log())
	assert.Equal(t, []string{"fresh-race"}, ran, "the first attempt runs the fresh command")
	assert.Equal(t, gate.ModeFresh, first.Checks[0].Mode)
	assert.Contains(t, first.Log(), "### race (passed, fresh, ")

	// The second attempt has no fresh_run mark, so it trusts the pass the fresh
	// run stored under the plain command's key.
	opts.FreshRun = map[string]bool{}
	second := gate.Run(context.Background(), opts)
	require.True(t, second.Passed(), second.Log())
	require.NotNil(t, second.Checks[0].Reused, "a fresh pass answers a later attempt")
	assert.Equal(t, []string{"fresh-race"}, ran)
	assert.Empty(t, second.Checks[0].Mode, "a reused result names no live command form")

	// An input move misses the pass, so the plain command runs inside the cache
	// the fresh pass filled.
	require.NoError(t, os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("changed\n"), 0o600))
	third := gate.Run(context.Background(), opts)
	require.True(t, third.Passed(), third.Log())
	assert.Equal(t, []string{"fresh-race", "run-race"}, ran)
	assert.Equal(t, gate.ModeCached, third.Checks[0].Mode)
	assert.Contains(t, third.Log(), "### race (passed, cached, ")
}

func TestRunFreshCheckRunsFreshEvenWhenStoredPassMatches(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	store := gate.NewMemoryStore()
	var ran []string
	opts := gate.Options{
		Dir: dir,
		Config: config.VerifyConfig{Checks: []config.CheckConfig{{
			Name:  "race",
			Run:   "run-race",
			Fresh: "fresh-race",
		}}},
		Store:    store,
		FreshRun: map[string]bool{},
		Exec: func(_ context.Context, _ string, _ []string, command string) (string, error) {
			ran = append(ran, command)
			return "", nil
		},
	}

	first := gate.Run(context.Background(), opts)
	require.True(t, first.Passed(), first.Log())
	require.Equal(t, gate.ModeCached, first.Checks[0].Mode)
	require.Equal(t, []string{"run-race"}, ran)

	// The stored pass matches the unchanged inputs, but fresh_paths may name an
	// input outside the check's paths, so a fresh-run attempt must not reuse it.
	opts.FreshRun = map[string]bool{"race": true}
	second := gate.Run(context.Background(), opts)
	require.True(t, second.Passed(), second.Log())
	assert.Equal(t, []string{"run-race", "fresh-race"}, ran,
		"a fresh-run check skips the store even when a stored pass matches")
	assert.Nil(t, second.Checks[0].Reused)
	assert.Equal(t, gate.ModeFresh, second.Checks[0].Mode)
}

func TestRunCheckWithoutFreshNeverUsesTheFreshStore(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	store := gate.NewMemoryStore()
	calls := 0
	opts := gate.Options{
		Dir: dir,
		Config: config.VerifyConfig{Checks: []config.CheckConfig{
			{Name: "race", Run: "run-race", Fresh: "fresh-race"},
			{Name: "plain", Run: "plain"},
		}},
		Store:    store,
		FreshRun: map[string]bool{"race": true},
		Exec: func(_ context.Context, _ string, _ []string, _ string) (string, error) {
			calls++
			return "", nil
		},
	}

	gate.Run(context.Background(), opts)
	opts.FreshRun = map[string]bool{}
	second := gate.Run(context.Background(), opts)

	require.True(t, second.Passed(), second.Log())
	assert.Equal(t, 3, calls, "the opted-in check reused its fresh pass while the plain one ran again")
	assert.NotNil(t, second.Checks[0].Reused)
	assert.Nil(t, second.Checks[1].Reused, "a check without fresh never takes part in the store")
}

func TestRunFreshCheckFailureIsNeverStored(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	store := gate.NewMemoryStore()
	var ran []string
	fail := true
	opts := gate.Options{
		Dir: dir,
		Config: config.VerifyConfig{Checks: []config.CheckConfig{{
			Name:  "race",
			Run:   "run-race",
			Fresh: "fresh-race",
		}}},
		Store:    store,
		FreshRun: map[string]bool{"race": true},
		Exec: func(_ context.Context, _ string, _ []string, command string) (string, error) {
			ran = append(ran, command)
			if fail {
				return "boom", errors.New("exit status 1")
			}
			return "", nil
		},
	}

	failed := gate.Run(context.Background(), opts)
	require.Equal(t, gate.Failed, failed.Checks[0].Status)
	require.Equal(t, gate.ModeFresh, failed.Checks[0].Mode)

	fail = false
	opts.FreshRun = map[string]bool{"race": true}
	second := gate.Run(context.Background(), opts)
	require.True(t, second.Passed(), second.Log())
	assert.Equal(t, []string{"fresh-race", "fresh-race"}, ran,
		"a failed fresh attempt leaves no pass behind, so the next attempt runs fresh again")
	assert.Equal(t, gate.ModeFresh, second.Checks[0].Mode)
}
