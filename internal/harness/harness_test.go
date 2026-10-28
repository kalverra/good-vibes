package harness_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/harness"
)

func TestLookup(t *testing.T) {
	t.Parallel()
	adapter, err := harness.Lookup("claude")
	require.NoError(t, err)
	assert.Equal(t, "claude", adapter.Name())

	_, err = harness.Lookup("codex")
	require.Error(t, err)
	require.ErrorIs(t, err, harness.ErrUnsupported)
	assert.Contains(t, err.Error(), "supported harnesses are claude")
}

func TestClaudeRunsInProjectWithPrompt(t *testing.T) {
	// The fake harness is a shell script, so this test needs a Unix host.
	if runtime.GOOS == "windows" {
		t.Skip("the fake claude harness is a shell script")
	}
	binDir := t.TempDir()
	writeFakeClaude(t, binDir, 0)
	t.Setenv("PATH", binDir)

	workDir := t.TempDir()
	adapter, err := harness.Lookup("claude")
	require.NoError(t, err)

	result, err := adapter.Run(context.Background(), harness.Request{
		Dir:    workDir,
		Prompt: "implement phase 1",
	})
	require.NoError(t, err)
	assert.Equal(t, 0, result.ExitCode)

	prompt, err := os.ReadFile(filepath.Join(binDir, "prompt")) //nolint:gosec // test temp dir
	require.NoError(t, err)
	assert.Equal(t, "implement phase 1", string(prompt))

	cwd, err := os.ReadFile(filepath.Join(binDir, "cwd")) //nolint:gosec // test temp dir
	require.NoError(t, err)
	assert.Equal(t, workDir, string(cwd))
}

func TestClaudeReportsExitCode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fake claude harness is a shell script")
	}
	binDir := t.TempDir()
	writeFakeClaude(t, binDir, 3)
	t.Setenv("PATH", binDir)

	adapter, err := harness.Lookup("claude")
	require.NoError(t, err)

	result, err := adapter.Run(context.Background(), harness.Request{Dir: t.TempDir(), Prompt: "go"})
	require.NoError(t, err)
	assert.Equal(t, 3, result.ExitCode)
}

func TestClaudeMissing(t *testing.T) {
	t.Setenv("PATH", t.TempDir())

	adapter, err := harness.Lookup("claude")
	require.NoError(t, err)

	_, err = adapter.Run(context.Background(), harness.Request{Dir: t.TempDir(), Prompt: "go"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not installed")
}

// writeFakeClaude writes a `claude` script that records its prompt and working
// directory, then exits with the given code. It uses only shell builtins, so a
// PATH holding nothing but binDir still works.
func writeFakeClaude(t *testing.T, binDir string, exitCode int) {
	t.Helper()
	script := fmt.Sprintf(`#!/bin/sh
out="${0%%/*}"
printf '%%s' "$1" > "$out/prompt"
printf '%%s' "$PWD" > "$out/cwd"
exit %d
`, exitCode)
	require.NoError(t, os.WriteFile( //nolint:gosec // the fake harness must be executable
		filepath.Join(binDir, "claude"), []byte(script), 0o755,
	))
}
