package implement_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/implement"
)

func TestRunPreChecksNoChecks(t *testing.T) {
	t.Parallel()
	called := false
	err := implement.RunPreChecks(t.Context(), implement.PreCheckOptions{
		Exec: func(context.Context, string, string) (string, error) {
			called = true
			return "", nil
		},
	})
	require.NoError(t, err)
	assert.False(t, called)
}

func TestRunPreChecksSkipsDisabled(t *testing.T) {
	t.Parallel()
	var ran []string
	err := implement.RunPreChecks(t.Context(), implement.PreCheckOptions{
		Checks: map[string]config.PreCheckConfig{
			"build": {Disabled: true},
		},
		Exec: func(_ context.Context, _, command string) (string, error) {
			ran = append(ran, command)
			return "", nil
		},
	})
	require.NoError(t, err)
	assert.Empty(t, ran)
}

func TestRunPreChecksRunsInSortedOrder(t *testing.T) {
	t.Parallel()
	var ran []string
	err := implement.RunPreChecks(t.Context(), implement.PreCheckOptions{
		Checks: map[string]config.PreCheckConfig{
			"tools": {Run: "tools", Remedy: "install tools"},
			"build": {Run: "build", Remedy: "fix the build"},
			"lint":  {Run: "lint", Remedy: "fix lint"},
		},
		Exec: func(_ context.Context, _, command string) (string, error) {
			ran = append(ran, command)
			return "", nil
		},
	})
	require.NoError(t, err)
	assert.Equal(t, []string{"build", "lint", "tools"}, ran)
}

func TestRunPreChecksEachTurnRunsOnlyOptedInChecks(t *testing.T) {
	t.Parallel()
	var ran []string
	err := implement.RunPreChecks(t.Context(), implement.PreCheckOptions{
		EachTurn: true,
		Checks: map[string]config.PreCheckConfig{
			"focus": {Run: "focus", Remedy: "open the gate", EachTurn: true},
			"tools": {Run: "tools", Remedy: "install tools"},
		},
		Exec: func(_ context.Context, _, command string) (string, error) {
			ran = append(ran, command)
			return "", nil
		},
	})
	require.NoError(t, err)
	assert.Equal(t, []string{"focus"}, ran)
}

func TestRunPreChecksStartRunsEveryEnabledCheck(t *testing.T) {
	t.Parallel()
	var ran []string
	err := implement.RunPreChecks(t.Context(), implement.PreCheckOptions{
		Checks: map[string]config.PreCheckConfig{
			"focus": {Run: "focus", Remedy: "open the gate", EachTurn: true},
			"tools": {Run: "tools", Remedy: "install tools"},
		},
		Exec: func(_ context.Context, _, command string) (string, error) {
			ran = append(ran, command)
			return "", nil
		},
	})
	require.NoError(t, err)
	assert.Equal(t, []string{"focus", "tools"}, ran)
}

func TestRunPreChecksAggregatesFailures(t *testing.T) {
	t.Parallel()
	err := implement.RunPreChecks(t.Context(), implement.PreCheckOptions{
		Checks: map[string]config.PreCheckConfig{
			"lint": {
				Run:    "lint --check",
				Remedy: "Fix the lint errors, then rerun implement.",
			},
			"tools": {
				Run:    "check-tools",
				Remedy: "Install the repo tools and rerun implement.",
			},
		},
		Exec: func(_ context.Context, _, command string) (string, error) {
			switch command {
			case "lint --check":
				return "lint found 3 issues\n", errors.New("exit status 1")
			case "check-tools":
				return " \n\t", errors.New("exit status 2")
			default:
				return "", nil
			}
		},
	})

	require.Error(t, err)
	assert.Equal(t, `pre-checks failed:
  lint: exit status 1
    lint found 3 issues
    next: Fix the lint errors, then rerun implement.
  tools: exit status 2
    next: Install the repo tools and rerun implement.`, err.Error())
}

func TestRunPreChecksUsesProjectRootAndEnvironment(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "marker.txt"), []byte("ready"), 0o600))
	t.Setenv("GOOD_VIBES_PRE_CHECK_TEST", "ready")

	err := implement.RunPreChecks(t.Context(), implement.PreCheckOptions{
		Dir: dir,
		Checks: map[string]config.PreCheckConfig{
			"ready": {
				Run:    `test -f marker.txt && test "$GOOD_VIBES_PRE_CHECK_TEST" = ready`,
				Remedy: "Prepare the project.",
			},
		},
	})
	require.NoError(t, err)
}

func TestRunPreChecksTimesOut(t *testing.T) {
	t.Parallel()
	err := implement.RunPreChecks(t.Context(), implement.PreCheckOptions{
		Checks: map[string]config.PreCheckConfig{
			"tools": {
				Run:     "exec sleep 5",
				Remedy:  "Install the repo tools.",
				Timeout: "50ms",
			},
		},
	})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "tools: timed out after 50ms")
	assert.Contains(t, err.Error(), "next: Install the repo tools.")
}

func TestRunPreChecksReturnsCallerCancellation(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	var ran []string
	err := implement.RunPreChecks(ctx, implement.PreCheckOptions{
		Checks: map[string]config.PreCheckConfig{
			"focus": {Run: "focus", Remedy: "clear focus"},
			"tools": {Run: "tools", Remedy: "install tools"},
		},
		Exec: func(ctx context.Context, _, command string) (string, error) {
			ran = append(ran, command)
			cancel()
			return "", ctx.Err()
		},
	})

	require.ErrorIs(t, err, context.Canceled)
	assert.Equal(t, []string{"focus"}, ran, "a canceled caller stops later checks")
}

func TestPreCheckTimeoutDuration(t *testing.T) {
	t.Parallel()
	assert.Equal(t, config.DefaultPreCheckTimeout, config.PreCheckConfig{}.TimeoutDuration())
	assert.Equal(t, 2*time.Second, config.PreCheckConfig{Timeout: "2s"}.TimeoutDuration())
	assert.Equal(t, config.DefaultPreCheckTimeout, config.PreCheckConfig{Timeout: "soon"}.TimeoutDuration())
	assert.Equal(t, config.MaxEachTurnTimeout, config.PreCheckConfig{EachTurn: true}.TimeoutDuration())
	assert.Equal(
		t,
		2*time.Second,
		config.PreCheckConfig{EachTurn: true, Timeout: "2s"}.TimeoutDuration(),
	)
}

func TestRunPreChecksWarnsAboutSlowCheck(t *testing.T) {
	t.Parallel()
	t.Run("slow check warns once", func(t *testing.T) {
		t.Parallel()
		var warnings []string
		now := time.Unix(0, 0)
		err := implement.RunPreChecks(t.Context(), implement.PreCheckOptions{
			Checks: map[string]config.PreCheckConfig{
				"focus": {Run: "focus", Remedy: "Open the gate."},
			},
			Exec: func(context.Context, string, string) (string, error) {
				now = now.Add(implement.SlowPreCheckThreshold + 20*time.Millisecond)
				return "", nil
			},
			Now:  func() time.Time { return now },
			Warn: func(line string) { warnings = append(warnings, line) },
		})
		require.NoError(t, err)
		require.Len(t, warnings, 1)
		assert.Contains(t, warnings[0], "focus")
		assert.Contains(t, warnings[0], "took")
	})

	t.Run("fast check stays quiet", func(t *testing.T) {
		t.Parallel()
		warned := false
		err := implement.RunPreChecks(t.Context(), implement.PreCheckOptions{
			Checks: map[string]config.PreCheckConfig{
				"focus": {Run: "focus", Remedy: "Open the gate."},
			},
			Exec: func(context.Context, string, string) (string, error) {
				return "", nil
			},
			Warn: func(string) { warned = true },
		})
		require.NoError(t, err)
		assert.False(t, warned)
	})

	t.Run("nil warn is safe", func(t *testing.T) {
		t.Parallel()
		err := implement.RunPreChecks(t.Context(), implement.PreCheckOptions{
			Checks: map[string]config.PreCheckConfig{
				"focus": {Run: "focus", Remedy: "Open the gate."},
			},
			Exec: func(context.Context, string, string) (string, error) {
				return "", nil
			},
		})
		require.NoError(t, err)
	})
}

func TestRunPreChecksRunsBuiltinAfterConfigured(t *testing.T) {
	t.Parallel()
	var ran []string
	err := implement.RunPreChecks(t.Context(), implement.PreCheckOptions{
		Checks: map[string]config.PreCheckConfig{
			"tools": {Run: "tools", Remedy: "install tools"},
		},
		Exec: func(_ context.Context, _, command string) (string, error) {
			ran = append(ran, command)
			return "", nil
		},
		Builtin: []implement.BuiltinCheck{
			{
				Name:   "signing key",
				Remedy: "Load the key.",
				Run: func(context.Context) error {
					ran = append(ran, "sign")
					return nil
				},
			},
			{
				Name:   "base branch",
				Remedy: "Check out the base branch.",
				Run: func(context.Context) error {
					ran = append(ran, "base")
					return nil
				},
			},
		},
	})
	require.NoError(t, err)
	assert.Equal(t, []string{"tools", "sign", "base"}, ran,
		"configured checks run first, then built-ins in slice order")
}

func TestRunPreChecksReportsBuiltinFailure(t *testing.T) {
	t.Parallel()
	err := implement.RunPreChecks(t.Context(), implement.PreCheckOptions{
		Checks: map[string]config.PreCheckConfig{
			"tools": {Run: "tools", Remedy: "install tools"},
		},
		Exec: func(_ context.Context, _, _ string) (string, error) {
			return "", nil
		},
		Builtin: []implement.BuiltinCheck{{
			Name:   "signing key",
			Remedy: "Set user.signingkey.",
			Run: func(context.Context) error {
				return errors.New("no secret key")
			},
		}},
	})
	require.Error(t, err)
	assert.Equal(t, `pre-checks failed:
  signing key: no secret key
    next: Set user.signingkey.`, err.Error())
}

func TestRunPreChecksBuiltinSkippedWithoutRun(t *testing.T) {
	t.Parallel()
	err := implement.RunPreChecks(t.Context(), implement.PreCheckOptions{
		Builtin: []implement.BuiltinCheck{{Name: "empty"}},
	})
	require.NoError(t, err)
}

func TestRunPreChecksReturnsCancellationFromBuiltin(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	var ran []string
	err := implement.RunPreChecks(ctx, implement.PreCheckOptions{
		Builtin: []implement.BuiltinCheck{
			{
				Name: "signing key",
				Run: func(ctx context.Context) error {
					ran = append(ran, "sign")
					cancel()
					return ctx.Err()
				},
			},
			{
				Name: "base branch",
				Run: func(context.Context) error {
					ran = append(ran, "base")
					return nil
				},
			},
		},
	})
	require.ErrorIs(t, err, context.Canceled)
	assert.Equal(t, []string{"sign"}, ran, "a canceled caller stops later built-ins")
}
