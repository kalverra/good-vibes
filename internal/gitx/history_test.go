package gitx_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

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

// TestDecisionSlugsForPathsFromTrailers covers the commit shapes a run leaves
// behind: one commit per task, one per phase, a squash merge, and an ADR moved
// after the run. Only the commit bodies name the change; no ADR file sits in
// the same commit as the code.
func TestDecisionSlugsForPathsFromTrailers(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		setup func(t *testing.T, dir string)
		known []string
		want  []string
	}{
		{
			name: "per task",
			setup: func(t *testing.T, dir string) {
				t.Helper()
				write(t, filepath.Join(dir, "pkg", "task.go"), "package pkg\n")
				commitAll(t, dir, "2026-01-01T00:00:00Z", "Add the parser\n\n"+
					"Change: per-task\nADR: docs/decisions/per-task.md\n"+
					"Phase: 1 (Parse)\nTask: 1 (Add the parser)\n")
			},
			want: []string{"per-task"},
		},
		{
			name: "per phase",
			setup: func(t *testing.T, dir string) {
				t.Helper()
				write(t, filepath.Join(dir, "pkg", "phase.go"), "package pkg\n")
				commitAll(t, dir, "2026-01-01T00:00:00Z", "Add the phase\n\n"+
					"Change: per-phase\nPhase: 1 (Parse)\n"+
					"Task: 1 (Add the parser)\nTask: 2 (Add the table)\n")
			},
			want: []string{"per-phase"},
		},
		{
			name: "squash merged",
			setup: func(t *testing.T, dir string) {
				t.Helper()
				write(t, filepath.Join(dir, "pkg", "squash.go"), "package pkg\n")
				commitAll(t, dir, "2026-01-01T00:00:00Z", "Add the squashed change (#7)\n\n"+
					"Add the parser\n\nChange: squash-merged\nADR: docs/decisions/squash-merged.md\n"+
					"Phase: 1 (Parse)\nTask: 1 (Add the parser)\n\n"+
					"Add the table\n\nChange: squash-merged\nPhase: 1 (Parse)\nTask: 2 (Add the table)\n")
			},
			want: []string{"squash-merged"},
		},
		{
			name: "ADR trailer only",
			setup: func(t *testing.T, dir string) {
				t.Helper()
				write(t, filepath.Join(dir, "pkg", "adr.go"), "package pkg\n")
				commitAll(t, dir, "2026-01-01T00:00:00Z", "Document the parser\n\n"+
					"ADR: docs/decisions/adr-only.md\nTask: 1 (Document the parser)\n")
			},
			want: []string{"adr-only"},
		},
		{
			name: "moved ADR",
			setup: func(t *testing.T, dir string) {
				t.Helper()
				write(t, filepath.Join(dir, "pkg", "moved.go"), "package pkg\n")
				write(t, filepath.Join(dir, "docs", "decisions", "moved.md"), "---\nid: adr-moved\n---\n")
				commitAll(t, dir, "2026-01-01T00:00:00Z", "Add the moved change\n\n"+
					"Change: moved\nADR: docs/decisions/moved.md\n")
				require.NoError(t, os.MkdirAll(filepath.Join(dir, "docs", "decisions", "archive"), 0o750))
				git(t, dir, "mv", "docs/decisions/moved.md", "docs/decisions/archive/legacy.md")
				commitAll(t, dir, "2026-01-02T00:00:00Z", "Archive the ADR")
			},
			want: []string{"moved"},
		},
		{
			name: "prose mentions a trailer",
			setup: func(t *testing.T, dir string) {
				t.Helper()
				write(t, filepath.Join(dir, "pkg", "prose.go"), "package pkg\n")
				commitAll(t, dir, "2026-01-01T00:00:00Z", "Refactor the parser\n\n"+
					"The review asked about Change: prose-says-no mid-sentence.\n")
			},
			want: []string{},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			dir := newRepo(t)
			git(t, dir, "config", "user.email", "test@example.com")
			git(t, dir, "config", "user.name", "Test")
			tc.setup(t, dir)

			slugs, err := gitx.New(dir).DecisionSlugsForPaths(
				[]string{"pkg"},
				"docs/decisions",
				tc.known,
			)
			require.NoError(t, err)
			assert.Equal(t, tc.want, slugs)
		})
	}
}

// TestDecisionSlugsForPathsAcrossADRMoves covers an ADR that moves between
// area folders. The add commit ties the ADR to its code, the move commit ties
// it to nothing, and an edit at the new path finds it again by base name.
func TestDecisionSlugsForPathsAcrossADRMoves(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	git(t, dir, "config", "user.email", "test@example.com")
	git(t, dir, "config", "user.name", "Test")

	write(t, filepath.Join(dir, "pkg", "parser.go"), "package pkg\n")
	write(t, filepath.Join(dir, "docs", "decisions", "docs", "parser.md"), "# Parser\n")
	commitAll(t, dir, "2026-01-01T00:00:00Z", "Add the parser")

	// A sync commit moves the ADR into another area folder and changes code
	// that has nothing to do with it.
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "docs", "decisions", "unsorted"), 0o750))
	git(t, dir, "mv", "docs/decisions/docs/parser.md", "docs/decisions/unsorted/parser.md")
	write(t, filepath.Join(dir, "pkg", "other.go"), "package pkg\n")
	commitAll(t, dir, "2026-01-02T00:00:00Z", "Reorganize the ADRs")

	write(t, filepath.Join(dir, "pkg", "table.go"), "package pkg\n")
	write(t, filepath.Join(dir, "docs", "decisions", "unsorted", "parser.md"), "# Parser\n\nMore.\n")
	commitAll(t, dir, "2026-01-03T00:00:00Z", "Document the table")

	repo := gitx.New(dir)
	got := func(paths []string) []string {
		t.Helper()
		slugs, err := repo.DecisionSlugsForPaths(paths, "docs/decisions", nil)
		require.NoError(t, err)
		return slugs
	}

	assert.Equal(t, []string{"parser"}, got([]string{"pkg/parser.go"}),
		"code keeps the ADR that landed with it")
	assert.Empty(t, got([]string{"pkg/other.go"}),
		"the move commit ties no ADR to its code")
	assert.Equal(t, []string{"parser"}, got([]string{"pkg/table.go"}),
		"the new folder still maps to the base-name slug")
}

func TestFirstAddedDate(t *testing.T) {
	t.Parallel()

	// Non-repo returns false without error.
	nonRepo := gitx.New(t.TempDir())
	when, ok, err := nonRepo.FirstAddedDate("docs/decisions/x.md")
	require.NoError(t, err)
	assert.False(t, ok)
	assert.True(t, when.IsZero())

	dir := newRepo(t)
	git(t, dir, "config", "user.email", "test@example.com")
	git(t, dir, "config", "user.name", "Test")
	repo := gitx.New(dir)

	// A file with an unborn HEAD has no history yet.
	write(t, filepath.Join(dir, "docs", "decisions", "x.md"), "# X\n")
	_, ok, err = repo.FirstAddedDate("docs/decisions/x.md")
	require.NoError(t, err)
	assert.False(t, ok)

	// The author date is read in UTC, so a late local add moves to the next day.
	commitAll(t, dir, "2026-01-02T23:30:00-05:00", "Add x")
	when, ok, err = repo.FirstAddedDate("docs/decisions/x.md")
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, "2026-01-03", when.Format("2006-01-02"))
	assert.Equal(t, time.UTC, when.Location())

	// A later edit does not move the add date.
	write(t, filepath.Join(dir, "docs", "decisions", "x.md"), "# X v2\n")
	commitAll(t, dir, "2026-03-03T12:00:00Z", "Edit x")
	when, ok, err = repo.FirstAddedDate("docs/decisions/x.md")
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, "2026-01-03", when.Format("2006-01-02"))

	// A rename keeps the date of the commit that first added the file.
	git(t, dir, "mv", "docs/decisions/x.md", "docs/decisions/y.md")
	commitAll(t, dir, "2026-04-04T12:00:00Z", "Rename x to y")
	when, ok, err = repo.FirstAddedDate("docs/decisions/y.md")
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, "2026-01-03", when.Format("2006-01-02"))

	// An uncommitted file has no add commit.
	write(t, filepath.Join(dir, "docs", "decisions", "z.md"), "# Z\n")
	when, ok, err = repo.FirstAddedDate("docs/decisions/z.md")
	require.NoError(t, err)
	assert.False(t, ok)
	assert.True(t, when.IsZero())

	// A path outside the project has no history to report.
	when, ok, err = repo.FirstAddedDate("../outside.md")
	require.NoError(t, err)
	assert.False(t, ok)
	assert.True(t, when.IsZero())
}

func TestFirstAddedDateFromMerge(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	git(t, dir, "config", "user.email", "test@example.com")
	git(t, dir, "config", "user.name", "Test")
	repo := gitx.New(dir)

	write(t, filepath.Join(dir, "base.txt"), "base\n")
	commitAll(t, dir, "2026-01-01T00:00:00Z", "Base")

	git(t, dir, "checkout", "-q", "-b", "side")
	write(t, filepath.Join(dir, "changes", "foo", "proposal.md"), "proposal line\n")
	commitAll(t, dir, "2026-02-02T00:00:00Z", "Propose foo")

	git(t, dir, "checkout", "-q", "-")
	write(t, filepath.Join(dir, "main.txt"), "main\n")
	commitAll(t, dir, "2026-03-03T00:00:00Z", "Work on main")

	// The merge result first carries the ADR, so neither parent has it. A
	// plain `git log --diff-filter=A` hides merge diffs, and the add would
	// look absent without --diff-merges.
	git(t, dir, "merge", "-q", "--no-ff", "--no-commit", "side")
	require.NoError(t, os.Remove(filepath.Join(dir, "changes", "foo", "proposal.md")))
	write(t, filepath.Join(dir, "docs", "decisions", "foo.md"), "# Foo\n")
	commitAll(t, dir, "2026-04-04T00:00:00Z", "Merge foo")

	when, ok, err := repo.FirstAddedDate("docs/decisions/foo.md")
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, "2026-04-04", when.Format("2006-01-02"))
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
