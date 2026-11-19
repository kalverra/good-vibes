package gitx_test

import (
	"path/filepath"
	"slices"
	"testing"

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
