package orchestrate_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/harness"
	"github.com/kalverra/good-vibes/internal/orchestrate"
	"github.com/kalverra/good-vibes/internal/publish"
)

// stubProvider answers the publish provider calls a recipe check makes.
type stubProvider struct {
	readyErr error
}

func (p *stubProvider) Name() string { return "stub" }

func (p *stubProvider) EnsureReady(context.Context, string) error { return p.readyErr }

func (p *stubProvider) RepoURL(context.Context, string, string) (string, bool) { return "", false }

func (p *stubProvider) Permalink(base, sha, relPath string) string {
	return base + "/" + sha + "/" + relPath
}

func (p *stubProvider) FindPR(context.Context, string, string) (*publish.PR, error) {
	return nil, nil
}

func (p *stubProvider) CreatePR(context.Context, string, publish.PRRequest) (*publish.PR, error) {
	return nil, errors.New("unused")
}

func (p *stubProvider) UpdatePR(context.Context, string, publish.PR, publish.PRRequest) (*publish.PR, error) {
	return nil, errors.New("unused")
}

func (p *stubProvider) LinkStack(context.Context, string, string, []publish.PR) error {
	return nil
}

func (p *stubProvider) SquashSettings(context.Context, string) (publish.SquashSettings, bool, error) {
	return publish.SquashSettings{}, false, nil
}

// startProviderRun starts or resumes a run with an injected publish provider.
func startProviderRun(
	t *testing.T,
	dir string,
	cfg config.Config,
	fake *fakeHarness,
	plan *orchestrate.ResumePlan,
	provider publish.Provider,
) (*orchestrate.Run, string, error) {
	t.Helper()
	out := &strings.Builder{}
	run, err := orchestrate.Start(context.Background(), orchestrate.Options{
		ProjectDir: dir,
		Config:     cfg,
		Slug:       runSlug,
		Mode:       "careful",
		Plan:       plan,
		Provider:   provider,
		Harness: func(string, harness.Options) (harness.Adapter, error) {
			return fake, nil
		},
		Now:    func() time.Time { return fixedNow },
		Stdout: out,
		Stderr: out,
	})
	return run, out.String(), err
}

// rewriteGPG makes every signing call fail through one script, so the probe
// test does not depend on the host's keyring.
func rewriteGPG(t *testing.T, dir string) {
	t.Helper()
	script := filepath.Join(t.TempDir(), "fake-gpg")
	require.NoError(t, os.WriteFile( //nolint:gosec // the fake signer must be executable
		script,
		[]byte("#!/bin/sh\necho 'no signing key' >&2\nexit 1\n"),
		0o700,
	))
	gitRun(t, dir, "config", "gpg.program", script)
}

func TestStartSignPreCheckFailsBeforeWorktree(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	rewriteGPG(t, dir)
	cfg.Implement.Final.Ship = []string{config.ShipSign}

	run, _, err := startProviderRun(t, dir, cfg, &fakeHarness{}, nil, nil)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "pre-checks failed:")
	assert.Contains(t, err.Error(), "signing key:")
	assert.Contains(t, err.Error(), "no signing key")
	assert.Contains(t, err.Error(), "next: Set user.signingkey")
	assert.Nil(t, run)
	assert.NoDirExists(t, filepath.Join(dir, ".good-vibes", "worktrees"))
}

func TestResumeSignPreCheckUsesSavedRecipe(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	stopped := startBlockedRun(t, dir, cfg, orchestrate.Roles{
		Worker:    orchestrate.Role{Harness: "claude", Tier: "mid"},
		Reviewers: []orchestrate.Role{{Harness: "claude", Tier: "top"}},
		MaxRounds: 3,
	})
	store := orchestrate.NewStore(dir)
	stored, err := store.Load(stopped.ID)
	require.NoError(t, err)
	stored.Settings.Ship = []string{config.ShipSign}
	require.NoError(t, store.Save(stored))
	rewriteGPG(t, dir)

	run, _, err := startProviderRun(
		t,
		dir,
		cfg,
		&fakeHarness{},
		loadResumePlan(t, dir, cfg, stopped.ID),
		nil,
	)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "signing key:")
	assert.Nil(t, run)
	assert.DirExists(t, runWorktree(t, dir), "a failed resume keeps its worktree")
}

func TestStartPRPreCheckFailsWithoutProvider(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.Final.Ship = []string{config.ShipPR}

	run, _, err := startProviderRun(t, dir, cfg, &fakeHarness{}, nil, nil)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "publish provider: no publish provider is configured")
	assert.Contains(t, err.Error(), "next: Run gh auth login")
	assert.Nil(t, run)
}

func TestStartPRPreCheckFailsWhenProviderIsNotReady(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.Final.Ship = []string{config.ShipPR}

	run, _, err := startProviderRun(
		t,
		dir,
		cfg,
		&fakeHarness{},
		nil,
		&stubProvider{readyErr: errors.New("gh is not logged in")},
	)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "publish provider: gh is not logged in")
	assert.Nil(t, run)
	assert.NoDirExists(t, filepath.Join(dir, ".good-vibes", "worktrees"))
}

func TestStartPRPreCheckFailsWithoutRemote(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.Final.Ship = []string{config.ShipPR}

	run, _, err := startProviderRun(t, dir, cfg, &fakeHarness{}, nil, &stubProvider{})

	require.Error(t, err)
	assert.Contains(t, err.Error(), `publish provider: no "origin" remote`)
	assert.Nil(t, run)
}

func TestStartPRPreCheckFailsWithoutBase(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	bare := filepath.Join(t.TempDir(), "remote.git")
	gitRun(t, filepath.Dir(bare), "init", "--bare", "-q", bare)
	gitRun(t, dir, "remote", "add", "origin", bare)
	cfg.Implement.Final.Ship = []string{config.ShipPR}
	cfg.Publish.Base = "missing"

	run, _, err := startProviderRun(t, dir, cfg, &fakeHarness{}, nil, &stubProvider{})

	require.Error(t, err)
	assert.Contains(t, err.Error(), `publish provider: base branch "missing" not found`)
	assert.Nil(t, run)
}

func TestStartMergePreCheckFailsOnDetachedHead(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	gitRun(t, dir, "checkout", "-q", "--detach")
	cfg.Implement.Final.Ship = []string{config.ShipMerge}

	run, _, err := startProviderRun(t, dir, cfg, &fakeHarness{}, nil, nil)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "base branch: the main checkout has no current branch")
	assert.Nil(t, run)
}

func TestStartPushPreCheckFailsWithoutUpstream(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.Final.Ship = []string{config.ShipMerge, config.ShipPush}

	run, _, err := startProviderRun(t, dir, cfg, &fakeHarness{}, nil, nil)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "base upstream: base branch")
	assert.Contains(t, err.Error(), "has no upstream")
	assert.Nil(t, run)
}

func TestStartPushPreCheckPassesWithUpstream(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	bare := filepath.Join(t.TempDir(), "remote.git")
	gitRun(t, filepath.Dir(bare), "init", "--bare", "-q", bare)
	gitRun(t, dir, "remote", "add", "origin", bare)
	gitRun(t, dir, "push", "-u", "origin", "HEAD")
	cfg.Implement.Final.Ship = []string{config.ShipMerge, config.ShipPush}

	run, output, err := startProviderRun(t, dir, cfg, &fakeHarness{}, nil, nil)

	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
}
