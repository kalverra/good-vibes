package consult_test

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/consult"
	"github.com/kalverra/good-vibes/internal/fsx"
)

func TestBriefKeepsStableFirstOrder(t *testing.T) {
	t.Parallel()
	input := consult.Input{
		Slug: "rate-limit-api",
		HighLevel: []consult.Doc{
			{Title: "Architecture", Path: "ARCHITECTURE.md"},
		},
		Decisions: []consult.Doc{
			{Title: "Review standards", Path: "docs/decisions/review/standards.md"},
		},
		DocsFor: []consult.PathDocs{{
			Path: "internal/api",
			Living: []consult.Doc{
				{Title: "API", Path: "docs/reference/api.md", Summary: "The HTTP surface."},
			},
		}},
		Proposal:     "# Proposal\n\n## Context\n\n<!-- hint -->\n\nTraffic is uneven.\n",
		KeyDecisions: "<!-- hint -->\n\n**Approach:** A token bucket.",
		Question:     "Which limit should we key on?",
		NotesPath:    "changes/rate-limit-api/consults/01-which-limit-should-we-key-on.md",
	}

	brief := input.Render()

	headings := []string{
		"## Role",
		"## High-level docs",
		"## Area decisions",
		"## Docs for `internal/api`",
		"## Proposal",
		"## Key decisions",
		"## Question",
		"## Notes",
	}
	last := -1
	for _, heading := range headings {
		index := strings.Index(brief.Text, heading)
		require.NotEqual(t, -1, index, heading)
		assert.Greater(t, index, last, "%s comes after the block before it", heading)
		last = index
	}
	assert.NotContains(t, brief.Text, "<!--", "hints are stripped")
	assert.Contains(t, brief.Text, "Traffic is uneven.")
	assert.Contains(t, brief.Text, "**Approach:** A token bucket.")
	assert.Contains(t, brief.Text, input.NotesPath)
	assert.Equal(t, input.NotesPath, brief.NotesPath)
	assert.Contains(t, brief.Text, "Planning consult: rate-limit-api")
}

func TestCritiqueRoleDoesNotRewrite(t *testing.T) {
	t.Parallel()
	brief := consult.Input{Slug: "x", Critique: true, Question: "What is missing?"}.Render()

	assert.Contains(t, brief.Text, "You are a critic")
	assert.Contains(t, brief.Text, "Do not rewrite the proposal")
	assert.Contains(t, brief.Text, "Mermaid diagrams")
}

func TestNextNotesPathNumbersAndSlugs(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	changeDir := filepath.Join(dir, "changes", "rate-limit-api")
	require.NoError(t, fsx.WriteFile(
		filepath.Join(changeDir, consult.NotesDir, "01-old.md"), []byte("notes\n")))
	require.NoError(t, fsx.WriteFile(
		filepath.Join(changeDir, consult.NotesDir, "07-more.md"), []byte("notes\n")))
	require.NoError(t, fsx.WriteFile(
		filepath.Join(changeDir, consult.NotesDir, "not-numbered.md"), []byte("notes\n")))

	path, err := consult.NextNotesPath(changeDir, "Which limit should we key on?")
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(changeDir, consult.NotesDir, "08-which-limit-should-we-key-on.md"), path)
}

func TestTopicFallsBackToQuestion(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "question", consult.Topic(""))
	assert.Equal(t, "question", consult.Topic("!!!"))
	assert.Equal(t, "a-b-c", consult.Topic(" A, b. C "))
}

func TestGuardReportsOnlyNewStrayEdits(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init")

	notes := "changes/x/consults/01-q.md"
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, "already.txt"), []byte("before\n")))

	guard, err := consult.Begin(dir, []string{notes})
	require.NoError(t, err)
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, filepath.FromSlash(notes)), []byte("notes\n")))
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, "stray.txt"), []byte("edited\n")))

	stray, err := guard.Stray()
	require.NoError(t, err)
	assert.Equal(t, []string{"stray.txt"}, stray)
}

func TestGuardReportsDirtyFileContentChange(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init")

	notes := "changes/x/consults/01-q.md"
	proposal := "changes/x/proposal.md"
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, filepath.FromSlash(proposal)), []byte("draft\n")))

	guard, err := consult.Begin(dir, []string{notes})
	require.NoError(t, err)
	// proposal.md was already dirty before the session, so only a content
	// change can reveal the edit.
	require.NoError(t, fsx.WriteFile(
		filepath.Join(dir, filepath.FromSlash(proposal)), []byte("draft\nrewritten\n")))

	stray, err := guard.Stray()
	require.NoError(t, err)
	assert.Equal(t, []string{proposal}, stray)
}

func TestGuardAllowsCritiqueProposalEdit(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init")

	notes := "changes/x/consults/01-q.md"
	proposal := "changes/x/proposal.md"
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, filepath.FromSlash(proposal)), []byte("draft\n")))

	guard, err := consult.Begin(dir, []string{notes, proposal})
	require.NoError(t, err)
	require.NoError(t, fsx.WriteFile(
		filepath.Join(dir, filepath.FromSlash(proposal)), []byte("draft\n```mermaid\nflowchart LR\n```\n")))

	stray, err := guard.Stray()
	require.NoError(t, err)
	assert.Empty(t, stray)
}

func TestGuardOutsideRepoIsSilent(t *testing.T) {
	t.Parallel()
	guard, err := consult.Begin(t.TempDir(), []string{"notes.md"})
	require.NoError(t, err)
	stray, err := guard.Stray()
	require.NoError(t, err)
	assert.Empty(t, stray)
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	command := exec.CommandContext(t.Context(), "git", args...) //nolint:gosec // test helper with fixed arguments
	command.Dir = dir
	out, err := command.CombinedOutput()
	require.NoError(t, err, string(out))
}
