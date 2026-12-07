package orchestrate

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/gitx"
	"github.com/kalverra/good-vibes/internal/harness"
)

// TestReviewStackReloadsWhenTheBaseMoves pins the per-base cache: the final
// review reads the REVIEW.md text at the base the run synced to, not the text it
// started with.
func TestReviewStackReloadsWhenTheBaseMoves(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	git := func(args ...string) {
		//nolint:gosec // test helper with fixed arguments
		cmd := exec.CommandContext(t.Context(), "git", args...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, string(out))
	}
	git("init", "-q")
	git("config", "user.email", "test@example.com")
	git("config", "user.name", "Test")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "REVIEW.md"), []byte("First rule.\n"), 0o600))
	git("add", "-A")
	git("-c", "commit.gpgsign=false", "commit", "-q", "-m", "first")
	repo := gitx.New(dir)
	first, err := repo.Head()
	require.NoError(t, err)

	require.NoError(t, os.WriteFile(filepath.Join(dir, "REVIEW.md"), []byte("Second rule.\n"), 0o600))
	git("add", "-A")
	git("-c", "commit.gpgsign=false", "commit", "-q", "-m", "second")
	second, err := repo.Head()
	require.NoError(t, err)

	r := &runner{
		run:    &Run{Base: first},
		repo:   repo,
		policy: Policy{ReviewContext: []string{"@default"}},
		opts:   Options{ProjectDir: dir},
	}
	l := &lane{r: r}

	context, err := l.reviewContext()
	require.NoError(t, err)
	assert.Contains(t, context, "First rule.")

	r.run.Base = second
	context, err = l.reviewContext()
	require.NoError(t, err)
	assert.Contains(t, context, "Second rule.")
	assert.NotContains(t, context, "First rule.")
}

// TestReviewStackReloadChecksRulesGuard pins the guard after a base sync: a
// custom template that loaded before the sync fails once the new base holds a
// nested REVIEW.md, instead of dropping its rules.
func TestReviewStackReloadChecksRulesGuard(t *testing.T) {
	t.Parallel()
	repo, first := promptReviewRepo(t, map[string]string{"main.go": "package main\n"})
	dir := t.TempDir()
	template := filepath.Join(dir, "reviewer.md")
	require.NoError(t, os.WriteFile(template, []byte("{{.Context}}\n"), 0o600))
	cfg := config.Config{Implement: config.ImplementConfig{
		ReviewContext: []string{"@default"},
		Prompts:       config.PromptConfig{Reviewer: template},
	}}
	policy := PolicyFor(nil, cfg)
	prompts, err := loadReviewPrompts(cfg, policy, dir, repo, first)
	require.NoError(t, err)
	r := &runner{
		run:     &Run{Base: first},
		repo:    repo,
		policy:  policy,
		opts:    Options{ProjectDir: dir},
		prompts: prompts,
	}
	l := &lane{r: r}

	_, err = l.reviewContext()
	require.NoError(t, err, "the start base has no nested file")

	require.NoError(t, os.MkdirAll(filepath.Join(repo.Dir, "internal/a"), 0o750))
	require.NoError(t, os.WriteFile(
		filepath.Join(repo.Dir, "internal/a/REVIEW.md"),
		[]byte("A rule.\n"),
		0o600,
	))
	turnGit(t, repo.Dir, "add", "-A")
	turnGit(t, repo.Dir, "commit", "-q", "-m", "nested review")
	second := turnGit(t, repo.Dir, "rev-parse", "HEAD")
	r.run.Base = second

	_, err = l.reviewContext()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "implement.prompts.reviewer")
	assert.Contains(t, err.Error(), "internal/a/REVIEW.md")
	assert.Contains(t, err.Error(), ".Rules")
}

// TestHandoffReviewSelectsRulesByPhaseChanges pins the handoff scope: the nested
// REVIEW.md files come from the phase's changed paths, and .Rules still reaches
// a resumed reviewer turn while .Context does not.
func TestHandoffReviewSelectsRulesByPhaseChanges(t *testing.T) {
	t.Parallel()
	l, dir, _ := newTurnLane(t)
	for _, folder := range []string{"internal/a", "internal/b"} {
		require.NoError(t, os.MkdirAll(filepath.Join(dir, folder), 0o750))
	}
	require.NoError(t, os.WriteFile(
		filepath.Join(dir, "internal/a/REVIEW.md"),
		[]byte("A rule.\n"),
		0o600,
	))
	require.NoError(t, os.WriteFile(
		filepath.Join(dir, "internal/b/REVIEW.md"),
		[]byte("B rule.\n"),
		0o600,
	))
	turnGit(t, dir, "add", "-A")
	turnGit(t, dir, "commit", "-q", "-m", "review files")
	head := turnGit(t, dir, "rev-parse", "HEAD")
	l.r.run.Base = head

	cfg := config.Config{Implement: config.ImplementConfig{ReviewContext: []string{"@default"}}}
	l.r.policy = PolicyFor(nil, cfg)
	l.r.repo = gitx.New(dir)
	prompts, err := loadReviewPrompts(cfg, l.r.policy, dir, l.r.repo, head)
	require.NoError(t, err)
	l.r.prompts = prompts

	// The phase changed only internal/a.
	require.NoError(t, os.WriteFile(
		filepath.Join(dir, "internal/a/x.go"),
		[]byte("package a\n"),
		0o600,
	))

	l.roles = Roles{Reviewers: []Role{{Harness: "fake", Model: "fake-model"}}}
	var prompt string
	l.reviewers = []harness.Adapter{turnAdapterFunc(func(
		_ context.Context,
		req harness.Request,
	) (harness.Result, error) {
		prompt = req.Prompt
		writeTurnVerdict(t, l.runFile("handoff-p1-1.md"))
		return harness.Result{Session: "sess-1"}, nil
	})}
	// A live reviewer session makes the turn non-fresh, so it gets no .Context.
	l.cur().Sessions = map[string]string{l.reviewerSessionKey(0): "existing"}

	verdicts, err := l.reviewHandoff(context.Background(), phaseOne(), "# Phase 1 handoff")
	require.NoError(t, err)
	require.Len(t, verdicts, 1)

	assert.Contains(t, prompt, "## Review files")
	assert.Contains(t, prompt, "internal/a/REVIEW.md")
	assert.Contains(t, prompt, "A rule.")
	assert.NotContains(t, prompt, "internal/b/REVIEW.md")
	assert.NotContains(t, prompt, "## Review standards",
		"a resumed session keeps the standards it already has")
}
