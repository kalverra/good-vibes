package gitx_test

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/gitx"
)

func TestDecisionSlugsForPaths(t *testing.T) {
	t.Parallel()

	// Non-repo returns nil without error.
	nonRepo := gitx.New(t.TempDir())
	if slugs, err := nonRepo.DecisionSlugsForPaths(
		[]string{"pkg/a.go"},
		"docs/decisions",
		nil,
	); err != nil ||
		len(slugs) != 0 {
		t.Fatalf("non-repo got (%v, %v), want (nil, nil)", slugs, err)
	}

	dir := newRepo(t)
	git(t, dir, "config", "user.email", "test@example.com")
	git(t, dir, "config", "user.name", "Test")
	repo := gitx.New(dir)

	// Commit 1: touches pkg/a.go and docs/decisions/alpha-change.md in same commit.
	write(t, filepath.Join(dir, "pkg", "a.go"), "package pkg\n")
	write(t, filepath.Join(dir, "docs", "decisions", "alpha-change.md"), "# Alpha\n")
	commitAll(t, dir, "2026-01-01T00:00:00Z", "Add alpha")

	// Commit 2: touches pkg/b.go with slug in commit subject.
	write(t, filepath.Join(dir, "pkg", "b.go"), "package pkg\n")
	commitAll(t, dir, "2026-01-02T00:00:00Z", "Implement beta-change")

	// Commit 3: unrelated file and ADR.
	write(t, filepath.Join(dir, "other", "c.go"), "package other\n")
	write(t, filepath.Join(dir, "docs", "decisions", "gamma-change.md"), "# Gamma\n")
	commitAll(t, dir, "2026-01-03T00:00:00Z", "Add gamma")

	slugs, err := repo.DecisionSlugsForPaths(
		[]string{"pkg"},
		"docs/decisions",
		[]string{"alpha-change", "beta-change", "gamma-change"},
	)
	if err != nil {
		t.Fatalf("DecisionSlugsForPaths error: %v", err)
	}
	want := []string{"alpha-change", "beta-change"}
	if !slices.Equal(slugs, want) {
		t.Fatalf("got slugs %v, want %v", slugs, want)
	}
}

func TestLastCommitWithPath(t *testing.T) {
	t.Parallel()

	// Non-repo returns false without error.
	nonRepo := gitx.New(t.TempDir())
	sha, ok, err := nonRepo.LastCommitWithPath("HEAD", "docs/decisions/x.md")
	require.NoError(t, err)
	assert.False(t, ok)
	assert.Empty(t, sha)

	dir := newRepo(t)
	git(t, dir, "config", "user.email", "test@example.com")
	git(t, dir, "config", "user.name", "Test")
	repo := gitx.New(dir)

	// Unborn HEAD returns false without error.
	sha, ok, err = repo.LastCommitWithPath("HEAD", "changes/feat/proposal.md")
	require.NoError(t, err)
	assert.False(t, ok)
	assert.Empty(t, sha)

	// Commit 1: add proposal and design.
	write(t, filepath.Join(dir, "changes", "feat", "proposal.md"), "# Proposal v1\n")
	write(t, filepath.Join(dir, "changes", "feat", "design.md"), "# Design v1\n")
	commitAll(t, dir, "2026-01-01T00:00:00Z", "Propose and design feat")
	commit1, err := repo.Head()
	require.NoError(t, err)

	// Commit 2: modify proposal.
	write(t, filepath.Join(dir, "changes", "feat", "proposal.md"), "# Proposal v2\n")
	commitAll(t, dir, "2026-01-02T00:00:00Z", "Update proposal")
	commit2, err := repo.Head()
	require.NoError(t, err)

	// Commit 3: simulate `good-vibes done` — delete change dir and add ADR.
	git(t, dir, "rm", "-rf", "changes/feat")
	write(t, filepath.Join(dir, "docs", "decisions", "feat.md"), "# ADR\n")
	commitAll(t, dir, "2026-01-03T00:00:00Z", "Close feat")
	commit3, err := repo.Head()
	require.NoError(t, err)

	// Existing ADR resolves to HEAD.
	sha, ok, err = repo.LastCommitWithPath("HEAD", "docs/decisions/feat.md")
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, commit3, sha)

	// Deleted proposal resolves to commit2 (last modification before deletion).
	sha, ok, err = repo.LastCommitWithPath("HEAD", "changes/feat/proposal.md")
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, commit2, sha)

	// Deleted design resolves to commit1 (only commit that touched it).
	sha, ok, err = repo.LastCommitWithPath("HEAD", "changes/feat/design.md")
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, commit1, sha)

	// Never-committed file returns false without error.
	sha, ok, err = repo.LastCommitWithPath("HEAD", "changes/feat/never.md")
	require.NoError(t, err)
	assert.False(t, ok)
	assert.Empty(t, sha)

	// Renamed-then-deleted file resolves to the rename commit (requires --diff-filter=d).
	write(t, filepath.Join(dir, "changes", "feat2", "draft.md"), "# Draft\n")
	commitAll(t, dir, "2026-01-04T00:00:00Z", "Add draft")
	git(t, dir, "mv", "changes/feat2/draft.md", "changes/feat2/proposal.md")
	commitAll(t, dir, "2026-01-05T00:00:00Z", "Rename draft to proposal")
	renameCommit, err := repo.Head()
	require.NoError(t, err)
	git(t, dir, "rm", "-rf", "changes/feat2")
	commitAll(t, dir, "2026-01-06T00:00:00Z", "Delete feat2")

	sha, ok, err = repo.LastCommitWithPath("HEAD", "changes/feat2/proposal.md")
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, renameCommit, sha)
}
