package orchestrate_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/cli"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/gitx"
	"github.com/kalverra/good-vibes/internal/harness"
	"github.com/kalverra/good-vibes/internal/orchestrate"
)

const agentVerifyConfig = `
[implement.profiles.careful]
review_cadence = "task"

[[implement.verify.checks]]
name = "stable"
run = 'printf x >> "$TMPDIR/agent-gate-count.txt"'
paths = ["work.txt"]
`

const agentVerifyDesign = `# Design: Rate limit the API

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

- [ ] Record the pass
- [ ] Docs: none (test)
`

// TestVerifyPassIsReusedByNextGate records a pass through the CLI in a worker
// turn, then lets the real task gate run. The gate must reuse the agent's
// record, so the command runs once and the row names the agent.
func TestVerifyPassIsReusedByNextGate(t *testing.T) {
	t.Parallel()
	dir, _ := newRunProjectWithDesign(t, agentVerifyDesign)
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, "good-vibes.toml"), []byte(agentVerifyConfig)))
	gitRun(t, dir, "add", "-A")
	gitRun(t, dir, "commit", "-q", "-m", "verify config")
	cfg := agentVerifyRunConfig(t, dir)

	fake := &fakeHarness{
		skipWorkWrite: true,
		onWorker: func(_ *fakeHarness, req harness.Request) error {
			if req.Step.Kind != orchestrate.StepTask || req.Step.Task != 1 {
				return nil
			}
			// The check keys on work.txt, so the worker writes it before the
			// CLI records the pass the gate will look for.
			if err := os.WriteFile(filepath.Join(req.Dir, "work.txt"), []byte("stable\n"), 0o600); err != nil {
				return err
			}
			err := runAgentVerify(req.Dir, "verify", "stable")
			return err
		},
	}
	observer := &recordingObserver{}

	run, output, err := startRunWithObserver(t, dir, cfg, fake, observer)
	require.NoError(t, err, output)
	require.Equal(t, orchestrate.Done, run.Status)

	worktree := filepath.Join(dir, ".good-vibes", "worktrees", runSlug)
	countPath := filepath.Join(gitx.WorktreeTemp(worktree), "agent-gate-count.txt")
	content, err := os.ReadFile(countPath) //nolint:gosec // test fixture path
	require.NoError(t, err)
	assert.Equal(t, 1, strings.Count(string(content), "x"), "the task gate reused the agent's pass")

	var source string
	for _, event := range observer.snapshot() {
		if event.Kind != orchestrate.EventCheck {
			continue
		}
		for _, check := range event.Checks {
			if check.Reused && strings.HasPrefix(check.ReusedFrom, "agent") {
				source = check.ReusedFrom
			}
		}
	}
	require.NotEmpty(t, source, "a task gate reused the agent's pass")
	assert.Equal(t, "agent p1 t1", source)
}

// agentVerifyRunConfig loads the config a run and the CLI both read, with the
// harness settings the fake needs.
func agentVerifyRunConfig(t *testing.T, dir string) config.Config {
	t.Helper()
	loaded, err := config.Load(config.Options{
		Dir:            dir,
		UserConfigPath: filepath.Join(dir, "absent.toml"),
		Environ:        []string{},
		Profile:        "careful",
	})
	require.NoError(t, err)
	cfg := loaded.Config
	cfg.DefaultHarness = "fake"
	cfg.Implement.CallTimeout = "10s"
	cfg.Implement.ReviewCadence = "task"
	// This test checks the named check, not the installed binary the built-in
	// fix step would call.
	cfg.Implement.Verify.AutoFix = false
	return cfg
}

// runAgentVerify runs one good-vibes verify command the way a worker would.
func runAgentVerify(dir string, args ...string) error {
	var out bytes.Buffer
	app := cli.App{
		Version:    "0.1.0",
		Stdout:     &out,
		Stderr:     &out,
		Environ:    []string{},
		UserConfig: filepath.Join(dir, "absent.toml"),
		CachePath:  filepath.Join(dir, "cache", "models.json"),
		Getwd:      func() (string, error) { return dir, nil },
		Home:       func() (string, error) { return dir, nil },
		Now:        func() time.Time { return fixedNow },
	}
	root := cli.New(app)
	root.SetArgs(args)
	return root.Execute()
}
