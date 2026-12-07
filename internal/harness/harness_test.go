package harness_test

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/harness"
)

func TestLookup(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"claude", "opencode", "agy", "generic"} {
		adapter, err := harness.Lookup(name, harness.Options{Command: []string{"agent", "{prompt}"}})
		require.NoError(t, err)
		assert.Equal(t, name, adapter.Name())
	}

	_, err := harness.Lookup("codex", harness.Options{})
	require.Error(t, err)
	require.ErrorIs(t, err, harness.ErrUnsupported)
	assert.Contains(t, err.Error(), "supported harnesses are agy, claude, generic, opencode")
}

func TestModelTier(t *testing.T) {
	t.Parallel()
	opts := harness.Options{Tiers: map[string]string{"top": "big-model"}}
	assert.Equal(t, "big-model", opts.Model("top"))
	assert.Empty(t, opts.Model("mid"), "an unmapped tier falls back to the harness default")
	assert.Empty(t, opts.Model(""))
}

// TestHeadlessAdaptersResume pins which harnesses restore a conversation in a
// new process without a live agent behind it.
func TestHeadlessAdaptersResume(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"claude", "opencode"} {
		adapter, err := harness.Lookup(name, harness.Options{})
		require.NoError(t, err)
		probe, ok := adapter.(harness.SessionProbe)
		require.True(t, ok, "%s resumes a session headlessly", name)
		assert.True(t, probe.Resumes("session-1"))
		assert.False(t, probe.Resumes(""))
	}
	for _, name := range []string{"agy", "generic"} {
		adapter, err := harness.Lookup(name, harness.Options{Command: []string{"agent", "{prompt}"}})
		require.NoError(t, err)
		_, ok := adapter.(harness.SessionProbe)
		assert.False(t, ok, "%s keeps the old behavior", name)
	}
}

func TestClaudeInteractive(t *testing.T) { //nolint:paralleltest // uses PATH
	requireUnix(t)
	binDir := t.TempDir()
	writeFake(t, binDir, "claude", "")
	setPath(t, binDir)

	workDir := t.TempDir()
	adapter, err := harness.Lookup("claude", harness.Options{})
	require.NoError(t, err)
	result, err := adapter.Run(context.Background(), harness.Request{
		Dir:         workDir,
		Prompt:      "implement phase 1",
		Mode:        harness.Interactive,
		Permissions: harness.Edit,
	})
	require.NoError(t, err)
	assert.Equal(t, 0, result.ExitCode)
	assert.Empty(t, result.Session)
	assert.Equal(t, []string{"implement phase 1"}, readArgs(t, binDir))
	assert.Equal(t, workDir, readFile(t, filepath.Join(binDir, "cwd")))
}

func TestClaudeBatchReadOnly(t *testing.T) { //nolint:paralleltest // uses PATH
	requireUnix(t)
	binDir := t.TempDir()
	writeFake(t, binDir, "claude", `printf '%s' '{"session_id":"session-1"}'`)
	setPath(t, binDir)

	adapter, err := harness.Lookup("claude", harness.Options{})
	require.NoError(t, err)
	result, err := adapter.Run(context.Background(), harness.Request{
		Dir:         t.TempDir(),
		Prompt:      "review the diff",
		Mode:        harness.Batch,
		Model:       "big-model",
		Session:     "old-session",
		Permissions: harness.ReadOnly,
	})
	require.NoError(t, err)
	assert.Equal(t, "session-1", result.Session)
	assert.Equal(t, []string{
		"-p", "--output-format", "stream-json", "--verbose",
		"--model", "big-model",
		"--resume", "old-session",
		"--permission-mode", "plan",
		"review the diff",
	}, readArgs(t, binDir))
}

// TestClaudeSystemPrompt pins the system text flags on both a print-mode turn
// and an interactive start. The same bytes ride in --append-system-prompt, so
// every turn of one agent reads a stable prefix.
func TestClaudeSystemPrompt(t *testing.T) { //nolint:paralleltest // uses PATH
	requireUnix(t)
	binDir := t.TempDir()
	writeFake(t, binDir, "claude", "")
	setPath(t, binDir)

	adapter, err := harness.Lookup("claude", harness.Options{})
	require.NoError(t, err)
	_, err = adapter.Run(context.Background(), harness.Request{
		Dir:    t.TempDir(),
		Prompt: "review",
		System: "run-constant standards",
		Mode:   harness.Batch,
	})
	require.NoError(t, err)
	args := readArgs(t, binDir)
	assert.Equal(t, "run-constant standards", flagValueForTest(args, "--append-system-prompt"))
	assert.Contains(t, args, "--exclude-dynamic-system-prompt-sections")

	start, err := adapter.(harness.Starter).Start(harness.Request{
		Dir:    t.TempDir(),
		System: "run-constant standards",
	})
	require.NoError(t, err)
	assert.Equal(t, "run-constant standards", flagValueForTest(start.Args, "--append-system-prompt"))
	assert.Contains(t, start.Args, "--exclude-dynamic-system-prompt-sections")
}

// TestClaudeEffort pins that a requested reasoning level reaches Claude both in
// print mode and when the runner starts an interactive agent.
func TestClaudeEffort(t *testing.T) { //nolint:paralleltest // uses PATH
	requireUnix(t)
	binDir := t.TempDir()
	writeFake(t, binDir, "claude", "")
	setPath(t, binDir)

	adapter, err := harness.Lookup("claude", harness.Options{})
	require.NoError(t, err)
	_, err = adapter.Run(context.Background(), harness.Request{
		Dir:    t.TempDir(),
		Prompt: "review",
		Effort: "max",
		Mode:   harness.Batch,
	})
	require.NoError(t, err)
	assert.Equal(t, "max", flagValueForTest(readArgs(t, binDir), "--effort"))

	start, err := adapter.(harness.Starter).Start(harness.Request{
		Dir:    t.TempDir(),
		Effort: "high",
	})
	require.NoError(t, err)
	assert.Equal(t, "high", flagValueForTest(start.Args, "--effort"))
}

// flagValueForTest returns the argument after flag, or "".
func flagValueForTest(args []string, flag string) string {
	index := argIndex(args, flag)
	if index < 0 || index+1 >= len(args) {
		return ""
	}
	return args[index+1]
}

func TestClaudeBatchEditsAndYolo(t *testing.T) { //nolint:paralleltest // uses PATH
	requireUnix(t)
	for _, test := range []struct { //nolint:paralleltest // uses PATH
		name        string
		permissions harness.Permissions
		want        []string
	}{
		{
			name:        "edit",
			permissions: harness.Edit,
			want:        []string{"-p", "--output-format", "stream-json", "--verbose", "--permission-mode", "acceptEdits", "go"},
		},
		{
			name:        "yolo",
			permissions: harness.Yolo,
			want:        []string{"-p", "--output-format", "stream-json", "--verbose", "--dangerously-skip-permissions", "go"},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			binDir := t.TempDir()
			writeFake(t, binDir, "claude", "")
			setPath(t, binDir)

			adapter, err := harness.Lookup("claude", harness.Options{})
			require.NoError(t, err)
			_, err = adapter.Run(context.Background(), harness.Request{
				Dir:         t.TempDir(),
				Prompt:      "go",
				Mode:        harness.Batch,
				Permissions: test.permissions,
			})
			require.NoError(t, err)
			assert.Equal(t, test.want, readArgs(t, binDir))
		})
	}
}

// TestClaudeWorktreeReadsMainTree pins the read-only grant: a session in a
// linked worktree may read the main tree, where the run record and change
// folder live, and a main-tree session keeps the argv it had before.
func TestClaudeWorktreeReadsMainTree(t *testing.T) { //nolint:paralleltest // uses PATH
	requireUnix(t)
	main, worktree := newHarnessWorktree(t)
	binDir := t.TempDir()
	writeFake(t, binDir, "claude", "")
	setPath(t, binDir)

	adapter, err := harness.Lookup("claude", harness.Options{})
	require.NoError(t, err)
	_, err = adapter.Run(context.Background(), harness.Request{
		Dir:         worktree,
		Prompt:      "go",
		Mode:        harness.Batch,
		Permissions: harness.Edit,
	})
	require.NoError(t, err)
	args := readArgs(t, binDir)
	idx := argIndex(args, "--settings")
	require.NotEqual(t, -1, idx, "a worktree session should carry --settings")
	requireClaudeReadGrant(t, args[idx+1], main)
	assert.Equal(t, []string{
		"-p", "--output-format", "stream-json", "--verbose",
		"--permission-mode", "acceptEdits",
		"--settings", args[idx+1],
		"go",
	}, args)

	_, err = adapter.Run(context.Background(), harness.Request{
		Dir:         main,
		Prompt:      "go",
		Mode:        harness.Batch,
		Permissions: harness.Edit,
	})
	require.NoError(t, err)
	assert.Equal(t, []string{
		"-p", "--output-format", "stream-json", "--verbose",
		"--permission-mode", "acceptEdits",
		"go",
	}, readArgs(t, binDir), "a main-tree session gets no grant")
}

func TestClaudeStartWorktreeReadsMainTree(t *testing.T) {
	t.Parallel()
	main, worktree := newHarnessWorktree(t)

	adapter, err := harness.Lookup("claude", harness.Options{})
	require.NoError(t, err)
	starter, ok := adapter.(harness.Starter)
	require.True(t, ok)
	got, err := starter.Start(harness.Request{Dir: worktree, Permissions: harness.Edit})
	require.NoError(t, err)
	assert.Equal(t, "claude", got.Bin)
	require.Len(t, got.Args, 2)
	assert.Equal(t, "--settings", got.Args[0])
	requireClaudeReadGrant(t, got.Args[1], main)

	got, err = starter.Start(harness.Request{Dir: main, Permissions: harness.Edit})
	require.NoError(t, err)
	assert.Equal(t, harness.Command{Bin: "claude", Args: []string{}}, got)
}

// requireClaudeReadGrant decodes a --settings payload and checks that every
// allow rule reads the main tree and nothing else.
func requireClaudeReadGrant(t *testing.T, payload, main string) {
	t.Helper()
	var settings struct {
		Permissions struct {
			Allow []string `json:"allow"`
		} `json:"permissions"`
	}
	require.NoError(t, json.Unmarshal([]byte(payload), &settings))
	require.NotEmpty(t, settings.Permissions.Allow)
	realMain, err := filepath.EvalSymlinks(main)
	require.NoError(t, err)
	for _, rule := range settings.Permissions.Allow {
		require.True(t, strings.HasPrefix(rule, "Read(//"), "a grant should read, not edit: %s", rule)
		require.True(t, strings.HasSuffix(rule, "/**)"), "a grant should cover the folder: %s", rule)
		path := strings.TrimSuffix(strings.TrimPrefix(rule, "Read(/"), "/**)")
		realPath, err := filepath.EvalSymlinks(path)
		require.NoError(t, err, rule)
		assert.Equal(t, realMain, realPath, rule)
	}
}

// argIndex returns the position of arg in args, or -1.
func argIndex(args []string, arg string) int {
	for i, got := range args {
		if got == arg {
			return i
		}
	}
	return -1
}

// newHarnessWorktree returns a main tree with one commit and a linked worktree
// inside it, where the orchestrator puts a run worktree.
func newHarnessWorktree(t *testing.T) (main, worktree string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	main = t.TempDir()
	harnessGit(t, main, "init", "-q")
	require.NoError(t, os.WriteFile(filepath.Join(main, "base.txt"), []byte("base\n"), 0o600))
	harnessGit(t, main, "add", "-A")
	harnessGit(
		t,
		main,
		"-c",
		"user.name=Test",
		"-c",
		"user.email=test@example.com",
		"-c",
		"commit.gpgsign=false",
		"commit",
		"-q",
		"-m",
		"base",
	)
	worktree = filepath.Join(main, ".good-vibes", "worktrees", "run")
	harnessGit(t, main, "worktree", "add", "-q", "-b", "gv/run", worktree)
	return main, worktree
}

// harnessGit runs one git command in dir, failing the test on error.
func harnessGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", args...) //nolint:gosec // test helper with fixed arguments
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "git %s: %s", strings.Join(args, " "), out)
}

func TestOpencode(t *testing.T) { //nolint:paralleltest // uses PATH
	requireUnix(t)
	binDir := t.TempDir()
	writeFake(t, binDir, "opencode", `printf '%s\n' '{"type":"step"}' '{"sessionId":"oc-1"}'`)
	setPath(t, binDir)

	adapter, err := harness.Lookup("opencode", harness.Options{})
	require.NoError(t, err)
	result, err := adapter.Run(context.Background(), harness.Request{
		Dir:         t.TempDir(),
		Prompt:      "do the task",
		Mode:        harness.Batch,
		Model:       "provider/model",
		Session:     "oc-0",
		Permissions: harness.Edit,
	})
	require.NoError(t, err)
	assert.Equal(t, "oc-1", result.Session)
	assert.Equal(t, []string{
		"run", "--format", "json",
		"--model", "provider/model",
		"--session", "oc-0",
		"do the task",
	}, readArgs(t, binDir))
}

// TestOpencodeSystemPrompt pins the fallback: a harness without a system-prompt
// flag prepends the system text to a fresh conversation's first prompt and
// leaves a resumed conversation alone.
func TestOpencodeSystemPrompt(t *testing.T) { //nolint:paralleltest // uses PATH
	requireUnix(t)
	binDir := t.TempDir()
	writeFake(t, binDir, "opencode", "")
	setPath(t, binDir)

	adapter, err := harness.Lookup("opencode", harness.Options{})
	require.NoError(t, err)
	_, err = adapter.Run(context.Background(), harness.Request{
		Dir:     t.TempDir(),
		Prompt:  "review",
		System:  "run-constant standards",
		Mode:    harness.Batch,
		Session: "",
	})
	require.NoError(t, err)
	fresh := readArgs(t, binDir)
	require.NotEmpty(t, fresh)
	// The fake writes one argv element per line line-by-line, so a multi-line
	// argument reads back as several lines. Joining restores the argument.
	assert.True(t, strings.HasSuffix(strings.Join(fresh, "\n"), "run-constant standards\n\nreview"),
		"a fresh session reads the system text before its prompt")

	_, err = adapter.Run(context.Background(), harness.Request{
		Dir:     t.TempDir(),
		Prompt:  "review",
		System:  "run-constant standards",
		Mode:    harness.Batch,
		Session: "oc-0",
	})
	require.NoError(t, err)
	resumed := readArgs(t, binDir)
	require.NotEmpty(t, resumed)
	assert.Equal(t, "review", resumed[len(resumed)-1],
		"a resumed conversation already holds the system text")
	assert.NotContains(t, strings.Join(resumed, "\n"), "run-constant standards")
}

// TestOpencodeInteractivePrompt pins the prompt to --prompt: the interactive
// command reads a positional argument as the directory to start in.
func TestOpencodeInteractivePrompt(t *testing.T) { //nolint:paralleltest // uses PATH
	requireUnix(t)
	binDir := t.TempDir()
	writeFake(t, binDir, "opencode", "")
	setPath(t, binDir)

	adapter, err := harness.Lookup("opencode", harness.Options{})
	require.NoError(t, err)
	_, err = adapter.Run(context.Background(), harness.Request{
		Dir:         t.TempDir(),
		Prompt:      "do the task",
		Mode:        harness.Interactive,
		Permissions: harness.Edit,
	})
	require.NoError(t, err)
	assert.Equal(t, []string{"--prompt", "do the task"}, readArgs(t, binDir))
}

// TestOpencodeInteractiveSkipsModel pins the model to batch mode: the
// full-screen command has no --model flag in OpenCode v2, so an interactive
// start warns instead of passing a flag the CLI rejects.
func TestOpencodeInteractiveSkipsModel(t *testing.T) {
	requireUnix(t)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("OPENCODE_CONFIG", "")
	t.Setenv("OPENCODE_CONFIG_CONTENT", "")
	binDir := t.TempDir()
	writeFake(t, binDir, "opencode", "")
	setPath(t, binDir)

	adapter, err := harness.Lookup("opencode", harness.Options{})
	require.NoError(t, err)
	var stderr strings.Builder
	_, err = adapter.Run(context.Background(), harness.Request{
		Dir:         t.TempDir(),
		Prompt:      "do the task",
		Mode:        harness.Interactive,
		Model:       "provider/model",
		Permissions: harness.Edit,
		Stderr:      &stderr,
	})
	require.NoError(t, err)
	assert.Equal(t, []string{"--prompt", "do the task"}, readArgs(t, binDir))
	assert.Contains(t, stderr.String(), "opencode interactive ignores model selection")
	assert.Contains(t, stderr.String(), "provider/model")
	assert.Contains(t, stderr.String(), harness.OpencodeInteractiveModelIssueURL)
}

func TestOpencodeInteractiveSkipsWarningForDefaultModel(t *testing.T) {
	requireUnix(t)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("OPENCODE_CONFIG", "")
	t.Setenv("OPENCODE_CONFIG_CONTENT", "")
	binDir := t.TempDir()
	writeFake(t, binDir, "opencode", "")
	setPath(t, binDir)

	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "opencode.jsonc"), []byte(`{
		// project default
		"model": "provider/default-model",
	}`), 0o600))

	adapter, err := harness.Lookup("opencode", harness.Options{})
	require.NoError(t, err)
	var stderr strings.Builder
	_, err = adapter.Run(context.Background(), harness.Request{
		Dir:         dir,
		Prompt:      "do the task",
		Mode:        harness.Interactive,
		Model:       "provider/default-model",
		Permissions: harness.Edit,
		Stderr:      &stderr,
	})
	require.NoError(t, err)
	assert.Empty(t, stderr.String())
}

// TestSupportsEffort pins which harnesses carry a separate effort setting.
func TestSupportsEffort(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"claude", "opencode", "generic"} {
		assert.True(t, harness.SupportsEffort(name), "%s forwards effort", name)
	}
	for _, name := range []string{"agy", "codex", ""} {
		assert.False(t, harness.SupportsEffort(name), "%s does not forward effort", name)
	}
}

// TestOpencodeEffortBatch pins the batch mapping: effort rides on the model as
// a #variant, so one --model flag names both.
func TestOpencodeEffortBatch(t *testing.T) { //nolint:paralleltest // uses PATH
	requireUnix(t)
	binDir := t.TempDir()
	writeFake(t, binDir, "opencode", "")
	setPath(t, binDir)

	adapter, err := harness.Lookup("opencode", harness.Options{})
	require.NoError(t, err)
	_, err = adapter.Run(context.Background(), harness.Request{
		Dir:    t.TempDir(),
		Prompt: "do the task",
		Mode:   harness.Batch,
		Model:  "provider/model",
		Effort: "high",
	})
	require.NoError(t, err)
	assert.Equal(t, []string{
		"run", "--format", "json", "--model", "provider/model#high", "do the task",
	}, readArgs(t, binDir))
}

// TestOpencodeEffortBatchLeavesExistingVariant pins that a model id that
// already names a variant wins over Request.Effort.
func TestOpencodeEffortBatchLeavesExistingVariant(t *testing.T) { //nolint:paralleltest // uses PATH
	requireUnix(t)
	binDir := t.TempDir()
	writeFake(t, binDir, "opencode", "")
	setPath(t, binDir)

	adapter, err := harness.Lookup("opencode", harness.Options{})
	require.NoError(t, err)
	_, err = adapter.Run(context.Background(), harness.Request{
		Dir:    t.TempDir(),
		Prompt: "do the task",
		Mode:   harness.Batch,
		Model:  "provider/model#low",
		Effort: "high",
	})
	require.NoError(t, err)
	assert.Equal(t, []string{
		"run", "--format", "json", "--model", "provider/model#low", "do the task",
	}, readArgs(t, binDir))
}

// TestOpencodeEffortBatchUsesDefaultModel pins that an effort with no role
// model attaches to OpenCode's configured default.
func TestOpencodeEffortBatchUsesDefaultModel(t *testing.T) {
	requireUnix(t)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("OPENCODE_CONFIG", "")
	t.Setenv("OPENCODE_CONFIG_CONTENT", "")
	binDir := t.TempDir()
	writeFake(t, binDir, "opencode", "")
	setPath(t, binDir)

	dir := t.TempDir()
	require.NoError(t, os.WriteFile(
		filepath.Join(dir, "opencode.json"),
		[]byte(`{"model": "provider/default"}`),
		0o600,
	))

	adapter, err := harness.Lookup("opencode", harness.Options{})
	require.NoError(t, err)
	_, err = adapter.Run(context.Background(), harness.Request{
		Dir:    dir,
		Prompt: "do the task",
		Mode:   harness.Batch,
		Effort: "medium",
	})
	require.NoError(t, err)
	assert.Equal(t, []string{
		"run", "--format", "json", "--model", "provider/default#medium", "do the task",
	}, readArgs(t, binDir))
}

// TestOpencodeEffortNeedsModelInBatch pins the warning for a batch turn with an
// effort but no model to attach it to.
func TestOpencodeEffortNeedsModelInBatch(t *testing.T) {
	requireUnix(t)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("OPENCODE_CONFIG", "")
	t.Setenv("OPENCODE_CONFIG_CONTENT", "")
	binDir := t.TempDir()
	writeFake(t, binDir, "opencode", "")
	setPath(t, binDir)

	adapter, err := harness.Lookup("opencode", harness.Options{})
	require.NoError(t, err)
	var stderr strings.Builder
	_, err = adapter.Run(context.Background(), harness.Request{
		Dir:    t.TempDir(),
		Prompt: "do the task",
		Mode:   harness.Batch,
		Effort: "high",
		Stderr: &stderr,
	})
	require.NoError(t, err)
	assert.Equal(t, []string{
		"run", "--format", "json", "do the task",
	}, readArgs(t, binDir), "without a model there is no flag to carry the effort")
	assert.Contains(t, stderr.String(), `needs a model to apply effort "high"`)
}

// TestOpencodeEffortInteractiveWarns pins the interactive warning: the
// full-screen command can carry neither a model nor its variant.
func TestOpencodeEffortInteractiveWarns(t *testing.T) {
	requireUnix(t)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("OPENCODE_CONFIG", "")
	t.Setenv("OPENCODE_CONFIG_CONTENT", "")
	binDir := t.TempDir()
	writeFake(t, binDir, "opencode", "")
	setPath(t, binDir)

	adapter, err := harness.Lookup("opencode", harness.Options{})
	require.NoError(t, err)
	var stderr strings.Builder
	_, err = adapter.Run(context.Background(), harness.Request{
		Dir:    t.TempDir(),
		Prompt: "do the task",
		Mode:   harness.Interactive,
		Effort: "max",
		Stderr: &stderr,
	})
	require.NoError(t, err)
	assert.Equal(t, []string{"--prompt", "do the task"}, readArgs(t, binDir))
	assert.Contains(t, stderr.String(), `ignores effort "max"`)
}

// TestOpencodeEffortInteractiveWarnsForDefaultModel pins that effort still
// warns when the model already matches the configured default, because
// interactive mode cannot pick a different variant either.
func TestOpencodeEffortInteractiveWarnsForDefaultModel(t *testing.T) {
	requireUnix(t)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("OPENCODE_CONFIG", "")
	t.Setenv("OPENCODE_CONFIG_CONTENT", "")
	binDir := t.TempDir()
	writeFake(t, binDir, "opencode", "")
	setPath(t, binDir)

	dir := t.TempDir()
	require.NoError(t, os.WriteFile(
		filepath.Join(dir, "opencode.json"),
		[]byte(`{"model": "provider/default"}`),
		0o600,
	))

	adapter, err := harness.Lookup("opencode", harness.Options{})
	require.NoError(t, err)
	var stderr strings.Builder
	_, err = adapter.Run(context.Background(), harness.Request{
		Dir:    dir,
		Prompt: "do the task",
		Mode:   harness.Interactive,
		Model:  "provider/default",
		Effort: "high",
		Stderr: &stderr,
	})
	require.NoError(t, err)
	warning := stderr.String()
	assert.NotContains(t, warning, "ignores model selection")
	assert.Contains(t, warning, `ignores effort "high"`)
}

func TestOpencodeDefaultModel(t *testing.T) { //nolint:paralleltest // uses env
	home := t.TempDir()
	xdg := filepath.Join(home, "xdg")
	require.NoError(t, os.MkdirAll(filepath.Join(xdg, "opencode"), 0o750))
	require.NoError(t, os.WriteFile(
		filepath.Join(xdg, "opencode", "opencode.json"),
		[]byte(`{"model": "global/model"}`),
		0o600,
	))

	project := t.TempDir()
	baseEnv := []string{"HOME=" + home, "XDG_CONFIG_HOME=" + xdg}
	assert.Equal(t, "global/model", harness.OpencodeDefaultModel(project, baseEnv))

	require.NoError(t, os.WriteFile(
		filepath.Join(project, "opencode.jsonc"),
		[]byte(`{
			/* block comment */
			"model": "project/model", // trailing comma
		}`),
		0o600,
	))
	assert.Equal(t, "project/model", harness.OpencodeDefaultModel(project, baseEnv))

	withContent := append(append([]string{}, baseEnv...), `OPENCODE_CONFIG_CONTENT={"model":"inline/model"}`)
	assert.Equal(t, "inline/model", harness.OpencodeDefaultModel(project, withContent))
}

// TestOpencodeInteractiveReadOnlyNeedsBatch rejects a read-only interactive
// session: without --agent the full-screen command would let a reviewer edit.
func TestOpencodeInteractiveReadOnlyNeedsBatch(t *testing.T) {
	t.Parallel()
	adapter, err := harness.Lookup("opencode", harness.Options{ReadOnlyAgent: "review"})
	require.NoError(t, err)
	_, err = adapter.(harness.Starter).Start(harness.Request{Permissions: harness.ReadOnly})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "cannot select the read-only agent")
	assert.Contains(t, err.Error(), `"review"`)
	assert.Contains(t, err.Error(), "headless")
}

func TestOpencodeReadOnlyNeedsAgent(t *testing.T) { //nolint:paralleltest // uses PATH
	requireUnix(t)
	binDir := t.TempDir()
	writeFake(t, binDir, "opencode", "")
	setPath(t, binDir)

	adapter, err := harness.Lookup("opencode", harness.Options{})
	require.NoError(t, err)
	_, err = adapter.Run(context.Background(), harness.Request{
		Dir:         t.TempDir(),
		Prompt:      "review",
		Mode:        harness.Batch,
		Permissions: harness.ReadOnly,
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "harness.opencode.readonly_agent")
	assert.NoFileExists(t, filepath.Join(binDir, "args"))

	adapter, err = harness.Lookup("opencode", harness.Options{ReadOnlyAgent: "review"})
	require.NoError(t, err)
	_, err = adapter.Run(context.Background(), harness.Request{
		Dir:         t.TempDir(),
		Prompt:      "review",
		Mode:        harness.Batch,
		Permissions: harness.ReadOnly,
	})
	require.NoError(t, err)
	assert.Equal(t, []string{
		"run", "--format", "json", "--agent", "review", "review",
	}, readArgs(t, binDir))
}

// TestOpencodeWorktreeReadsMainTree pins the inline grant: a batch session in
// a linked worktree runs standalone, may read the main tree, and may still
// edit the worktree. A main-tree session keeps the argv it had before and
// inherits the environment alone.
func TestOpencodeWorktreeReadsMainTree(t *testing.T) {
	requireUnix(t)
	main, worktree := newHarnessWorktree(t)
	binDir := t.TempDir()
	writeFake(t, binDir, "opencode", `printf '%s' "$OPENCODE_CONFIG_CONTENT" > "$out/config"
printf '%s\n' '{"sessionId":"oc-1"}'`)
	setPath(t, binDir)
	t.Setenv("OPENCODE_CONFIG_CONTENT", "")

	adapter, err := harness.Lookup("opencode", harness.Options{})
	require.NoError(t, err)
	result, err := adapter.Run(context.Background(), harness.Request{
		Dir:         worktree,
		Prompt:      "go",
		Mode:        harness.Batch,
		Permissions: harness.Edit,
	})
	require.NoError(t, err)
	assert.Equal(t, "oc-1", result.Session)
	assert.Equal(t, []string{
		"--standalone", "run", "--format", "json", "go",
	}, readArgs(t, binDir))
	requireOpencodeGrant(t, readFile(t, filepath.Join(binDir, "config")), worktree, main)

	_, err = adapter.Run(context.Background(), harness.Request{
		Dir:         main,
		Prompt:      "go",
		Mode:        harness.Batch,
		Permissions: harness.Edit,
	})
	require.NoError(t, err)
	assert.Equal(t, []string{
		"run", "--format", "json", "go",
	}, readArgs(t, binDir), "a main-tree session gets no grant")
	assert.Empty(t, readFile(t, filepath.Join(binDir, "config")))
}

func TestOpencodeStartWorktreeReadsMainTree(t *testing.T) {
	t.Parallel()
	main, worktree := newHarnessWorktree(t)

	adapter, err := harness.Lookup("opencode", harness.Options{})
	require.NoError(t, err)
	starter, ok := adapter.(harness.Starter)
	require.True(t, ok)
	got, err := starter.Start(harness.Request{Dir: worktree, Permissions: harness.Edit})
	require.NoError(t, err)
	assert.Equal(t, "opencode", got.Bin)
	assert.Equal(t, []string{"--standalone"}, got.Args)
	require.Len(t, got.Env, 1)
	payload, ok := strings.CutPrefix(got.Env[0], "OPENCODE_CONFIG_CONTENT=")
	require.True(t, ok, "the grant should travel in OPENCODE_CONFIG_CONTENT: %s", got.Env[0])
	requireOpencodeGrant(t, payload, worktree, main)

	got, err = starter.Start(harness.Request{Dir: main, Permissions: harness.Edit})
	require.NoError(t, err)
	assert.Equal(t, harness.Command{Bin: "opencode", Args: []string{}}, got)
}

// requireOpencodeGrant decodes an inline config and checks its ordered rules:
// the main tree is readable and not editable, the worktree stays editable, and
// the worktree allow comes last so it overrides the main-tree deny.
func requireOpencodeGrant(t *testing.T, payload, dir, main string) {
	t.Helper()
	var config struct {
		Permissions []struct {
			Action   string `json:"action"`
			Resource string `json:"resource"`
			Effect   string `json:"effect"`
		} `json:"permissions"`
	}
	require.NoError(t, json.Unmarshal([]byte(payload), &config))
	require.NotEmpty(t, config.Permissions)

	realMain, err := filepath.EvalSymlinks(main)
	require.NoError(t, err)
	realDir, err := filepath.EvalSymlinks(dir)
	require.NoError(t, err)

	externalAllow := false
	editDeny := false
	editAllow := false
	allowStarted := false
	for _, rule := range config.Permissions {
		path, ok := strings.CutSuffix(rule.Resource, "/**")
		require.True(t, ok, "a rule should cover a folder: %s", rule.Resource)
		realPath, err := filepath.EvalSymlinks(path)
		require.NoError(t, err, rule.Resource)
		switch {
		case rule.Action == "external_directory" && rule.Effect == "allow":
			assert.Equal(t, realMain, realPath)
			externalAllow = true
		case rule.Action == "edit" && rule.Effect == "deny":
			assert.Equal(t, realMain, realPath)
			assert.False(t, allowStarted, "a deny after an allow would override the worktree: %s", rule.Resource)
			editDeny = true
		case rule.Action == "edit" && rule.Effect == "allow":
			assert.Equal(t, realDir, realPath)
			editAllow = true
			allowStarted = true
		default:
			t.Errorf("unexpected rule: %+v", rule)
		}
	}
	assert.True(t, externalAllow, "the main tree should be readable")
	assert.True(t, editDeny, "the main tree should not be editable")
	assert.True(t, editAllow, "the worktree should stay editable")
}

func agyExpectedSettings(dir string) string {
	abs, err := filepath.Abs(dir)
	if err != nil {
		abs = dir
	}
	workspaces := []string{abs}
	if realDir, err := filepath.EvalSymlinks(abs); err == nil && realDir != abs && realDir != "" {
		workspaces = append(workspaces, realDir)
	}
	payload, _ := json.Marshal(map[string]any{
		"trustedWorkspaces": workspaces,
	})
	return string(payload)
}

func TestAgy(t *testing.T) { //nolint:paralleltest // uses PATH
	requireUnix(t)
	binDir := t.TempDir()
	writeFake(t, binDir, "agy", `printf '%s' '{"conversation_id":"agy-1"}'`)
	setPath(t, binDir)

	adapter, err := harness.Lookup("agy", harness.Options{})
	require.NoError(t, err)
	dir := t.TempDir()
	result, err := adapter.Run(context.Background(), harness.Request{
		Dir:         dir,
		Prompt:      "fix it",
		Mode:        harness.Batch,
		Model:       "agy-model",
		Session:     "agy-0",
		Permissions: harness.ReadOnly,
	})
	require.NoError(t, err)
	assert.Equal(t, "agy-1", result.Session)
	assert.Equal(t, []string{
		"--output-format", "stream-json",
		"--settings", agyExpectedSettings(dir),
		"--model", "agy-model",
		"--conversation", "agy-0",
		"--mode", "plan",
		"-p=fix it",
	}, readArgs(t, binDir))
}

// TestAgyIgnoresEffort pins that Antigravity keeps effort in its model slug and
// never receives a separate effort flag that could conflict with it.
func TestAgyIgnoresEffort(t *testing.T) { //nolint:paralleltest // uses PATH
	requireUnix(t)
	binDir := t.TempDir()
	writeFake(t, binDir, "agy", "")
	setPath(t, binDir)

	adapter, err := harness.Lookup("agy", harness.Options{})
	require.NoError(t, err)
	_, err = adapter.Run(context.Background(), harness.Request{
		Dir:    t.TempDir(),
		Prompt: "go",
		Mode:   harness.Batch,
		Model:  "gemini-4-neon-high",
		Effort: "low",
	})
	require.NoError(t, err)
	args := readArgs(t, binDir)
	assert.Equal(t, "gemini-4-neon-high", flagValueForTest(args, "--model"))
	assert.NotContains(t, args, "--effort")
}

func TestAgyBatchEdit(t *testing.T) { //nolint:paralleltest // uses PATH
	requireUnix(t)
	binDir := t.TempDir()
	writeFake(t, binDir, "agy", `printf '%s' '{"conversation_id":"agy-2"}'`)
	setPath(t, binDir)

	adapter, err := harness.Lookup("agy", harness.Options{})
	require.NoError(t, err)
	dir := t.TempDir()
	result, err := adapter.Run(context.Background(), harness.Request{
		Dir:         dir,
		Prompt:      "fix it",
		Mode:        harness.Batch,
		Permissions: harness.Edit,
	})
	require.NoError(t, err)
	assert.Equal(t, "agy-2", result.Session)
	assert.Equal(t, []string{
		"--output-format", "stream-json",
		"--settings", agyExpectedSettings(dir),
		"--mode", "accept-edits",
		"-p=fix it",
	}, readArgs(t, binDir))
}

func TestAgyInteractiveYolo(t *testing.T) { //nolint:paralleltest // uses PATH
	requireUnix(t)
	binDir := t.TempDir()
	writeFake(t, binDir, "agy", "")
	setPath(t, binDir)

	adapter, err := harness.Lookup("agy", harness.Options{})
	require.NoError(t, err)
	dir := t.TempDir()
	_, err = adapter.Run(context.Background(), harness.Request{
		Dir:         dir,
		Prompt:      "go",
		Mode:        harness.Interactive,
		Permissions: harness.Yolo,
	})
	require.NoError(t, err)
	assert.Equal(t, []string{
		"--settings", agyExpectedSettings(dir),
		"--dangerously-skip-permissions",
		"--prompt-interactive=go",
	}, readArgs(t, binDir))
}

// TestAgyWorktreeReadsMainTree pins the read-only grant: a batch session in a
// linked worktree may read the main tree, where the run record and change
// folder live, and a main-tree session keeps the argv it had before.
func TestAgyWorktreeReadsMainTree(t *testing.T) { //nolint:paralleltest // uses PATH
	requireUnix(t)
	main, worktree := newHarnessWorktree(t)
	binDir := t.TempDir()
	writeFake(t, binDir, "agy", `printf '%s' '{"conversation_id":"agy-3"}'`)
	setPath(t, binDir)

	adapter, err := harness.Lookup("agy", harness.Options{})
	require.NoError(t, err)
	_, err = adapter.Run(context.Background(), harness.Request{
		Dir:         worktree,
		Prompt:      "go",
		Mode:        harness.Batch,
		Permissions: harness.Edit,
	})
	require.NoError(t, err)
	args := readArgs(t, binDir)
	idx := argIndex(args, "--settings")
	require.NotEqual(t, -1, idx, "a worktree session should carry --settings")
	requireAgyReadGrant(t, args[idx+1], worktree, main)
	assert.Equal(t, []string{
		"--output-format", "stream-json",
		"--settings", args[idx+1],
		"--mode", "accept-edits",
		"-p=go",
	}, args)

	_, err = adapter.Run(context.Background(), harness.Request{
		Dir:         main,
		Prompt:      "go",
		Mode:        harness.Batch,
		Permissions: harness.Edit,
	})
	require.NoError(t, err)
	assert.Equal(t, []string{
		"--output-format", "stream-json",
		"--settings", agyExpectedSettings(main),
		"--mode", "accept-edits",
		"-p=go",
	}, readArgs(t, binDir), "a main-tree session gets no grant")
}

func TestAgyStartWorktreeReadsMainTree(t *testing.T) {
	t.Parallel()
	main, worktree := newHarnessWorktree(t)

	adapter, err := harness.Lookup("agy", harness.Options{})
	require.NoError(t, err)
	starter, ok := adapter.(harness.Starter)
	require.True(t, ok)
	got, err := starter.Start(harness.Request{Dir: worktree, Permissions: harness.Edit})
	require.NoError(t, err)
	assert.Equal(t, "agy", got.Bin)
	idx := argIndex(got.Args, "--settings")
	require.NotEqual(t, -1, idx, "a worktree session should carry --settings")
	requireAgyReadGrant(t, got.Args[idx+1], worktree, main)
	assert.Equal(t, []string{"--settings", got.Args[idx+1], "--mode", "accept-edits"}, got.Args)

	got, err = starter.Start(harness.Request{Dir: main, Permissions: harness.Edit})
	require.NoError(t, err)
	assert.Equal(t, harness.Command{
		Bin:  "agy",
		Args: []string{"--settings", agyExpectedSettings(main), "--mode", "accept-edits"},
	}, got)
}

// requireAgyReadGrant decodes an agy --settings payload and checks that the
// worktree stays trusted and every allow rule reads the main tree, without a
// wildcard or an edit rule.
func requireAgyReadGrant(t *testing.T, payload, dir, main string) {
	t.Helper()
	var settings struct {
		TrustedWorkspaces []string `json:"trustedWorkspaces"`
		Permissions       struct {
			Allow []string `json:"allow"`
		} `json:"permissions"`
	}
	require.NoError(t, json.Unmarshal([]byte(payload), &settings))

	realDir, err := filepath.EvalSymlinks(dir)
	require.NoError(t, err)
	workspaces := make([]string, 0, len(settings.TrustedWorkspaces))
	for _, workspace := range settings.TrustedWorkspaces {
		realWorkspace, err := filepath.EvalSymlinks(workspace)
		require.NoError(t, err, workspace)
		workspaces = append(workspaces, realWorkspace)
	}
	assert.Contains(t, workspaces, realDir)

	realMain, err := filepath.EvalSymlinks(main)
	require.NoError(t, err)
	require.NotEmpty(t, settings.Permissions.Allow)
	for _, rule := range settings.Permissions.Allow {
		path, ok := strings.CutPrefix(rule, "read_file(")
		require.True(t, ok, "a grant should read, not edit: %s", rule)
		path = strings.TrimSuffix(path, ")")
		assert.NotContains(t, path, "*", "agy grants name a folder with no wildcard: %s", rule)
		realPath, err := filepath.EvalSymlinks(path)
		require.NoError(t, err, rule)
		assert.Equal(t, realMain, realPath, rule)
	}
}

func TestStartCommands(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("OPENCODE_CONFIG", "")
	t.Setenv("OPENCODE_CONFIG_CONTENT", "")
	tests := []struct {
		name   string
		lookup string
		opts   harness.Options
		req    harness.Request
		want   harness.Command
	}{
		{
			name:   "claude read-only",
			lookup: "claude",
			req: harness.Request{
				Mode: harness.Batch, Model: "top", Session: "old", Permissions: harness.ReadOnly,
			},
			want: harness.Command{
				Bin: "claude",
				Args: []string{
					"--model", "top", "--resume", "old", "--permission-mode", "plan",
				},
			},
		},
		{
			name:   "claude yolo",
			lookup: "claude",
			req:    harness.Request{Permissions: harness.Yolo},
			want: harness.Command{
				Bin:  "claude",
				Args: []string{"--dangerously-skip-permissions"},
			},
		},
		{
			name:   "claude edit has no permission flag",
			lookup: "claude",
			req:    harness.Request{Permissions: harness.Edit},
			want:   harness.Command{Bin: "claude", Args: []string{}},
		},
		{
			name:   "claude session pin",
			lookup: "claude",
			req:    harness.Request{Permissions: harness.Edit, SessionPin: "session-pin"},
			want: harness.Command{
				Bin:  "claude",
				Args: []string{"--session-id", "session-pin"},
			},
		},
		{
			name:   "opencode skips the model flag",
			lookup: "opencode",
			req:    harness.Request{Model: "small"},
			want: harness.Command{
				Bin:     "opencode",
				Args:    []string{},
				Warning: harness.OpencodeInteractiveModelWarning("small", ""),
			},
		},
		{
			name:   "opencode effort warns",
			lookup: "opencode",
			req:    harness.Request{Effort: "high"},
			want: harness.Command{
				Bin:     "opencode",
				Args:    []string{},
				Warning: harness.OpencodeInteractiveEffortWarning("high"),
			},
		},
		{
			name:   "opencode yolo",
			lookup: "opencode",
			req:    harness.Request{Permissions: harness.Yolo},
			want:   harness.Command{Bin: "opencode", Args: []string{"--auto"}},
		},
		{
			name:   "agy edit",
			lookup: "agy",
			req:    harness.Request{Permissions: harness.Edit},
			want: harness.Command{
				Bin:  "agy",
				Args: []string{"--mode", "accept-edits"},
			},
		},
		{
			name:   "agy edit with dir trusts workspace",
			lookup: "agy",
			req:    harness.Request{Dir: "/work/tree", Permissions: harness.Edit},
			want: harness.Command{
				Bin:  "agy",
				Args: []string{"--settings", `{"trustedWorkspaces":["/work/tree"]}`, "--mode", "accept-edits"},
			},
		},
		{
			name:   "agy read-only",
			lookup: "agy",
			req:    harness.Request{Model: "g", Session: "c0", Permissions: harness.ReadOnly},
			want: harness.Command{
				Bin:  "agy",
				Args: []string{"--model", "g", "--conversation", "c0", "--mode", "plan"},
			},
		},
	}
	for _, tt := range tests { //nolint:paralleltest // parent uses t.Setenv
		t.Run(tt.name, func(t *testing.T) {
			adapter, err := harness.Lookup(tt.lookup, tt.opts)
			require.NoError(t, err)
			starter, ok := adapter.(harness.Starter)
			require.True(t, ok, "%s should start an interactive session", tt.lookup)
			got, err := starter.Start(tt.req)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestStartRejectsGenericAndNeedsReadOnlyAgent(t *testing.T) {
	t.Parallel()
	generic, err := harness.Lookup("generic", harness.Options{Command: []string{"agent", "{prompt}"}})
	require.NoError(t, err)
	_, ok := generic.(harness.Starter)
	assert.False(t, ok, "generic has no Herdr agent kind")

	opencode, err := harness.Lookup("opencode", harness.Options{})
	require.NoError(t, err)
	_, err = opencode.(harness.Starter).Start(harness.Request{Permissions: harness.ReadOnly})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "harness.opencode.readonly_agent")
}

func TestGenericExpandsTemplate(t *testing.T) { //nolint:paralleltest // uses PATH
	requireUnix(t)
	binDir := t.TempDir()
	writeFake(t, binDir, "my-agent", `printf '%s' '{"id":"generic-1"}'`)
	setPath(t, binDir)

	adapter, err := harness.Lookup("generic", harness.Options{
		Command: []string{
			"my-agent", "--dir", "{dir}", "--mode", "{mode}",
			"--level", "{permissions}", "--session", "{session}", "{prompt}",
		},
	})
	require.NoError(t, err)
	workDir := t.TempDir()
	result, err := adapter.Run(context.Background(), harness.Request{
		Dir:         workDir,
		Prompt:      "do it",
		Mode:        harness.Batch,
		Session:     "g-0",
		Permissions: harness.ReadOnly,
	})
	require.NoError(t, err)
	assert.Equal(t, "generic-1", result.Session)
	assert.Equal(t, []string{
		"--dir", workDir,
		"--mode", "batch",
		"--level", "read-only",
		"--session", "g-0",
		"do it",
	}, readArgs(t, binDir))
}

// TestGenericExpandsEffort pins the generic placeholder: a template owns how
// the level travels, and an unset effort expands to an empty argument.
func TestGenericExpandsEffort(t *testing.T) { //nolint:paralleltest // uses PATH
	requireUnix(t)
	binDir := t.TempDir()
	writeFake(t, binDir, "my-agent", "")
	setPath(t, binDir)

	adapter, err := harness.Lookup("generic", harness.Options{
		Command: []string{"my-agent", "--effort", "{effort}", "{prompt}"},
	})
	require.NoError(t, err)
	_, err = adapter.Run(context.Background(), harness.Request{
		Dir:    t.TempDir(),
		Prompt: "do it",
		Mode:   harness.Batch,
		Effort: "medium",
	})
	require.NoError(t, err)
	assert.Equal(t, []string{"--effort", "medium", "do it"}, readArgs(t, binDir))

	_, err = adapter.Run(context.Background(), harness.Request{
		Dir:    t.TempDir(),
		Prompt: "do it",
		Mode:   harness.Batch,
	})
	require.NoError(t, err)
	assert.Equal(t, []string{"--effort", "", "do it"}, readArgs(t, binDir))
}

func TestGenericTemplateErrors(t *testing.T) {
	t.Parallel()
	adapter, err := harness.Lookup("generic", harness.Options{})
	require.NoError(t, err)
	_, err = adapter.Run(context.Background(), harness.Request{Dir: ".", Prompt: "go"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "harness.generic.command")

	adapter, err = harness.Lookup("generic", harness.Options{Command: []string{"agent", "--flag"}})
	require.NoError(t, err)
	_, err = adapter.Run(context.Background(), harness.Request{Dir: ".", Prompt: "go"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "{prompt}")

	adapter, err = harness.Lookup("generic", harness.Options{Command: []string{"agent", "{nope}", "{prompt}"}})
	require.NoError(t, err)
	_, err = adapter.Run(context.Background(), harness.Request{Dir: ".", Prompt: "go"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unknown placeholder {nope}")
}

func TestExitCodeAndMissingBinary(t *testing.T) { //nolint:paralleltest // uses PATH
	requireUnix(t)
	binDir := t.TempDir()
	writeFake(t, binDir, "claude", "exit 3")
	setPath(t, binDir)
	adapter, err := harness.Lookup("claude", harness.Options{})
	require.NoError(t, err)
	result, err := adapter.Run(context.Background(), harness.Request{Dir: t.TempDir(), Prompt: "go"})
	require.NoError(t, err)
	assert.Equal(t, 3, result.ExitCode)

	setPath(t, t.TempDir())
	_, err = adapter.Run(context.Background(), harness.Request{Dir: t.TempDir(), Prompt: "go"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "claude is not installed")
}

func TestSessionFromJSON(t *testing.T) { //nolint:paralleltest // uses PATH
	// The adapters read session ids through this path: a single object, a
	// stream of events, and output with no id.
	for _, test := range []struct { //nolint:paralleltest // uses PATH
		name  string
		reply string
		want  string
	}{
		{name: "single", reply: `{"session_id":"a"}`, want: "a"},
		{name: "camel", reply: `{"sessionId":"b"}`, want: "b"},
		{name: "converse", reply: `{"conversation_id":"c"}`, want: "c"},
		{name: "stream", reply: "{\"type\":\"start\"}\n{\"id\":\"d\"}\n", want: "d"},
		{name: "none", reply: "not json", want: ""},
		{name: "blank id", reply: `{"session_id":""}`, want: ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			if runtime.GOOS == "windows" {
				t.Skip("the fake harness is a shell script")
			}
			binDir := t.TempDir()
			writeFake(t, binDir, "claude", "printf '%s' '"+test.reply+"'")
			setPath(t, binDir)
			adapter, err := harness.Lookup("claude", harness.Options{})
			require.NoError(t, err)
			result, err := adapter.Run(context.Background(), harness.Request{
				Dir: t.TempDir(), Prompt: "go", Mode: harness.Batch, Session: "requested",
			})
			require.NoError(t, err)
			assert.Equal(t, test.want, result.Session)
		})
	}
}

func TestOpencodeModels(t *testing.T) { //nolint:paralleltest // uses PATH
	requireUnix(t)
	binDir := t.TempDir()
	writeFake(t, binDir, "opencode", `printf '%s\n' \
		'anthropic/claude-sonnet-4.5' \
		'' \
		'Providers' \
		'openai/gpt-5' \
		'anthropic/claude-sonnet-4.5' \
		'  spaced line  '`)
	setPath(t, binDir)

	adapter, err := harness.Lookup("opencode", harness.Options{})
	require.NoError(t, err)
	discoverer, ok := adapter.(harness.Discoverer)
	require.True(t, ok, "opencode should list its models")
	models, err := discoverer.Models(context.Background())
	require.NoError(t, err)
	assert.Equal(t, []string{"anthropic/claude-sonnet-4.5", "openai/gpt-5"}, models)
	assert.Equal(t, []string{"models"}, readArgs(t, binDir))
}

func TestClaudeModelsBuiltIn(t *testing.T) {
	t.Parallel()
	adapter, err := harness.Lookup("claude", harness.Options{})
	require.NoError(t, err)
	discoverer, ok := adapter.(harness.Discoverer)
	require.True(t, ok, "claude should list its built-in models")
	models, err := discoverer.Models(context.Background())
	require.NoError(t, err)
	assert.NotEmpty(t, models)
	assert.Contains(t, models, "claude-opus-5-5")
	assert.Contains(t, models, "claude-sonnet-5-5")
	assert.Contains(t, models, "claude-haiku-5-5")
}

func TestAgyModels(t *testing.T) { //nolint:paralleltest // uses PATH
	requireUnix(t)
	binDir := t.TempDir()
	writeFake(t, binDir, "agy", `printf '%s\n' 'Fetching available models...'; printf '%s\t%s\n' \
		'gemini-4-argon-medium' 'Gemini 4 Argon (Medium)' \
		'gemini-3.8-flash-high' 'Gemini 3.8 Flash (High)' \
		'gemini-4-argon-medium' 'Gemini 4 Argon (Medium)'`)
	setPath(t, binDir)

	adapter, err := harness.Lookup("agy", harness.Options{})
	require.NoError(t, err)
	discoverer, ok := adapter.(harness.Discoverer)
	require.True(t, ok, "agy should list its models")
	models, err := discoverer.Models(context.Background())
	require.NoError(t, err)
	assert.Equal(t, []string{"gemini-4-argon-medium", "gemini-3.8-flash-high"}, models)
	assert.Equal(t, []string{"models"}, readArgs(t, binDir))
}

func TestHarnessesWithoutDiscoverer(t *testing.T) {
	t.Parallel()
	adapter, err := harness.Lookup("generic", harness.Options{Command: []string{"agent", "{prompt}"}})
	require.NoError(t, err)
	_, ok := adapter.(harness.Discoverer)
	assert.False(t, ok, "generic should not claim to list models")
}

func TestBinary(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"claude", "opencode", "agy"} {
		got, err := harness.Binary(name, harness.Options{})
		require.NoError(t, err)
		assert.Equal(t, name, got)
	}

	got, err := harness.Binary("generic", harness.Options{Command: []string{"my-agent", "{prompt}"}})
	require.NoError(t, err)
	assert.Equal(t, "my-agent", got)

	_, err = harness.Binary("generic", harness.Options{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "harness.generic.command")

	_, err = harness.Binary("codex", harness.Options{})
	require.ErrorIs(t, err, harness.ErrUnsupported)
}

// requireUnix skips tests that use a shell script as a fake harness.
func requireUnix(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake harness is a shell script")
	}
}

// setPath replaces PATH for the fake harness. It cannot run in a parallel test.
func setPath(t *testing.T, binDir string) {
	t.Helper()
	t.Setenv("PATH", binDir)
}

// writeFake writes a shell script that records its argv and working directory,
// then runs body. It uses only shell builtins so a bare PATH still works.
func writeFake(t *testing.T, binDir, name, body string) {
	t.Helper()
	script := `#!/bin/sh
out="${0%/*}"
: > "$out/args"
for arg in "$@"; do printf '%s\n' "$arg" >> "$out/args"; done
printf '%s' "$PWD" > "$out/cwd"
` + body + "\n"
	require.NoError(t, os.WriteFile( //nolint:gosec // the fake harness must be executable
		filepath.Join(binDir, name), []byte(script), 0o755,
	))
}

// readArgs returns the argv the fake harness recorded.
func readArgs(t *testing.T, binDir string) []string {
	t.Helper()
	content := readFile(t, filepath.Join(binDir, "args"))
	if content == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(content, "\n"), "\n")
}

// readFile reads a file written by a fake harness.
func readFile(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path) //nolint:gosec // test temp dir
	require.NoError(t, err)
	return string(content)
}
