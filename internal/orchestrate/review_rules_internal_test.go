package orchestrate

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/gitx"
	"github.com/kalverra/good-vibes/internal/harness"
)

// TestReviewStackReloadsWhenTheBaseMoves pins the per-base cache: the final
// review reads the REVIEW.md text at the base the run synced to, not the text it
// started with.
func TestReviewStackReloadsWhenTheBaseMoves(t *testing.T) {
	t.Parallel()
	repo, first := promptReviewRepo(t, map[string]string{"REVIEW.md": "First rule.\n"})

	require.NoError(t, os.WriteFile(
		filepath.Join(repo.Dir, "REVIEW.md"),
		[]byte("Second rule.\n"),
		0o600,
	))
	turnGit(t, repo.Dir, "add", "-A")
	turnGit(t, repo.Dir, "commit", "-q", "-m", "second")
	second := turnGit(t, repo.Dir, "rev-parse", "HEAD")

	r := &runner{
		run:    &Run{Base: first},
		repo:   repo,
		policy: Policy{ReviewContext: []string{"@default"}},
		opts:   Options{ProjectDir: repo.Dir},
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

// TestReviewStackReloadChecksContextGuard pins the .Context guard after a base
// sync: a custom template that loaded while the run had no standards fails once
// a root REVIEW.md lands on the base, instead of silently dropping it.
func TestReviewStackReloadChecksContextGuard(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		label  string
		prompt func(string) config.PromptConfig
	}{
		{
			name:   "reviewer",
			label:  "implement.prompts.reviewer",
			prompt: func(path string) config.PromptConfig { return config.PromptConfig{Reviewer: path} },
		},
		{
			name:  "handoff reviewer",
			label: "implement.prompts.handoff_reviewer",
			prompt: func(path string) config.PromptConfig {
				return config.PromptConfig{HandoffReviewer: path}
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			repo, first := promptReviewRepo(t, map[string]string{"main.go": "package main\n"})
			dir := t.TempDir()
			template := filepath.Join(dir, "override.md")
			require.NoError(t, os.WriteFile(template, []byte("Review the diff.\n"), 0o600))
			cfg := config.Config{Implement: config.ImplementConfig{
				ReviewContext: []string{},
				Prompts:       tc.prompt(template),
			}}
			policy := PolicyFor(nil, cfg)
			prompts, err := loadReviewPrompts(cfg, policy, dir, repo, first)
			require.NoError(t, err, "no standards at the start base")

			require.NoError(t, os.WriteFile(
				filepath.Join(repo.Dir, "REVIEW.md"),
				[]byte("Root rule.\n"),
				0o600,
			))
			turnGit(t, repo.Dir, "add", "-A")
			turnGit(t, repo.Dir, "commit", "-q", "-m", "root review")
			second := turnGit(t, repo.Dir, "rev-parse", "HEAD")

			r := &runner{
				run:     &Run{Base: second},
				repo:    repo,
				policy:  policy,
				opts:    Options{ProjectDir: dir},
				prompts: prompts,
			}
			l := &lane{r: r}

			_, err = l.reviewContext()
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.label)
			assert.Contains(t, err.Error(), ".Context")
			assert.Contains(t, err.Error(), "REVIEW.md")
		})
	}
}

// TestTaskReviewSelectsRulesByDiff pins the task scope: the nested REVIEW.md
// comes from the packet paths, and the body is the base text even when the
// worker edited the file in the worktree.
func TestTaskReviewSelectsRulesByDiff(t *testing.T) {
	t.Parallel()
	l, dir := newRulesLane(t)

	// The task changed internal/a, and the worker edited its rules file.
	require.NoError(t, os.WriteFile(
		filepath.Join(dir, "internal/a/x.go"),
		[]byte("package a\n"),
		0o600,
	))
	require.NoError(t, os.WriteFile(
		filepath.Join(dir, "internal/a/REVIEW.md"),
		[]byte("Edited rule.\n"),
		0o600,
	))

	var prompt string
	captureReviewer(t, l, &prompt)

	verdicts, err := l.review(
		context.Background(), taskOne(), 1, passingGate(), l.r.run.Base, reviewScopeTask,
	)
	require.NoError(t, err)
	require.Len(t, verdicts, 1)

	assert.Contains(t, prompt, "## Review files")
	assert.Contains(t, prompt, "internal/a/REVIEW.md")
	assert.Contains(t, prompt, "A rule.")
	assert.NotContains(t, prompt, "Edited rule.",
		"the review reads the rules at the base, not the worktree")
	assert.NotContains(t, prompt, "internal/b/REVIEW.md")
}

// TestFinalReviewSelectsRulesByWholeChange pins the final scope: the nested
// REVIEW.md comes from the whole change, not one phase.
func TestFinalReviewSelectsRulesByWholeChange(t *testing.T) {
	t.Parallel()
	l, dir := newRulesLane(t)
	require.NoError(t, os.WriteFile(
		filepath.Join(dir, "internal/b/x.go"),
		[]byte("package b\n"),
		0o600,
	))

	var prompt string
	captureReviewer(t, l, &prompt)

	todo := &change.Todo{Phases: []change.Phase{phaseOne()}}
	verdicts, _, err := l.finalReview(context.Background(), todo, passingGate(), false, 1, nil)
	require.NoError(t, err)
	require.Len(t, verdicts, 1)

	assert.Contains(t, prompt, "## Review files")
	assert.Contains(t, prompt, "internal/b/REVIEW.md")
	assert.Contains(t, prompt, "B rule.")
	assert.NotContains(t, prompt, "internal/a/REVIEW.md")
}

// TestHandoffReviewSelectsRulesByPhaseChanges pins the handoff scope: the nested
// REVIEW.md files come from the phase's changed paths, and .Rules still reaches
// a resumed reviewer turn while .Context does not.
func TestHandoffReviewSelectsRulesByPhaseChanges(t *testing.T) {
	t.Parallel()
	l, dir := newRulesLane(t)

	// The phase changed only internal/a.
	require.NoError(t, os.WriteFile(
		filepath.Join(dir, "internal/a/x.go"),
		[]byte("package a\n"),
		0o600,
	))

	var prompt string
	captureReviewer(t, l, &prompt)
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

// newRulesLane returns a test lane over a fresh repo whose base commit holds a
// REVIEW.md in internal/a and internal/b, with the review prompts loaded for
// that base.
func newRulesLane(t *testing.T) (*lane, string) {
	t.Helper()
	l, dir, _ := newTurnLane(t)
	for _, n := range []struct {
		folder string
		rule   string
	}{
		{"internal/a", "A rule.\n"},
		{"internal/b", "B rule.\n"},
	} {
		require.NoError(t, os.MkdirAll(filepath.Join(dir, n.folder), 0o750))
		require.NoError(t, os.WriteFile(
			filepath.Join(dir, n.folder, "REVIEW.md"),
			[]byte(n.rule),
			0o600,
		))
	}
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
	return l, dir
}

// captureReviewer makes the lane's one reviewer record its prompt and approve.
func captureReviewer(t *testing.T, l *lane, prompt *string) {
	t.Helper()
	l.roles = Roles{Reviewers: []Role{{Harness: "fake", Model: "fake-model"}}}
	l.reviewers = []harness.Adapter{turnAdapterFunc(func(
		_ context.Context,
		req harness.Request,
	) (harness.Result, error) {
		*prompt = req.Prompt
		writeTurnVerdict(t, req.Step.Output)
		return harness.Result{Session: "sess-1"}, nil
	})}
}
