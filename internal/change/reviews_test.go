package change_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/change"
)

func TestParseReviewsAbsent(t *testing.T) {
	t.Parallel()
	body := "# Design\n\n## TODO\n\n### Phase 1: One\n- [x] task\n"
	reviews := change.ParseReviews(body)
	assert.False(t, reviews.Present)
	done, total := reviews.Counts()
	assert.Equal(t, 0, done)
	assert.Equal(t, 0, total)
	_, ok := reviews.Next()
	assert.False(t, ok)
	assert.Empty(t, reviews.Validate())
}

func TestParseReviewsAndCounts(t *testing.T) {
	t.Parallel()
	body := "# Design\n\n## TODO\n\n### Phase 1: One\n- [x] task\n\n" +
		"## Reviews\n\n" +
		"- [x] Phase 1 review: opencode:top\n" +
		"- [ ] Final review: claude@claude-sonnet-5-5\n" +
		"- [X] Final review: codex\n"

	todo, err := change.ParseTodo(body)
	require.NoError(t, err)
	todoDone, todoTotal := todo.Counts()
	assert.Equal(t, 1, todoDone)
	assert.Equal(t, 1, todoTotal)

	reviews := change.ParseReviews(body)
	assert.True(t, reviews.Present)
	assert.Empty(t, reviews.Validate())
	done, total := reviews.Counts()
	assert.Equal(t, 2, done)
	assert.Equal(t, 3, total)

	next, ok := reviews.Next()
	require.True(t, ok)
	assert.Equal(t, "Final review: claude@claude-sonnet-5-5", next.Text)
	assert.False(t, next.Done)
}

func TestParseReviewsIgnoresFencesAndStopsAtHeading(t *testing.T) {
	t.Parallel()
	body := "# Design\n\n```markdown\n## Reviews\n- [ ] fake\n```\n\n" +
		"## Reviews\n\n" +
		"```\nnot a checkbox\n```\n" +
		"- [ ] Final review: claude\n\n" +
		"## Notes\n\n- [ ] not a review\n"

	reviews := change.ParseReviews(body)
	assert.True(t, reviews.Present)
	assert.Empty(t, reviews.Validate())
	require.Len(t, reviews.Items, 1)
	assert.Equal(t, "Final review: claude", reviews.Items[0].Text)
}

func TestReviewsValidateMalformed(t *testing.T) {
	t.Parallel()
	body := "## Reviews\n\nSome stray prose\n### Subheading\n- [ ] Final review: claude\n"
	reviews := change.ParseReviews(body)
	assert.True(t, reviews.Present)
	problems := reviews.Validate()
	require.Len(t, problems, 2)
	assert.Contains(t, problems[0], "expected checkbox item")
	assert.Contains(t, problems[1], "unexpected heading")
}

func TestSyncReviews(t *testing.T) {
	t.Parallel()
	base := "# Design\n\n## TODO\n\n### Phase 1: One\n- [x] task\n"

	// Empty reviewers on absent section is a no-op.
	out, err := change.SyncReviews(base, change.FinalReviewScope, nil)
	require.NoError(t, err)
	assert.Equal(t, base, out)

	// Seed Phase 1 reviews.
	out, err = change.SyncReviews(base, change.PhaseReviewScope(1), []string{"opencode:top", "claude"})
	require.NoError(t, err)
	assert.Contains(t, out, "## Reviews\n\n- [ ] Phase 1 review: opencode:top\n- [ ] Phase 1 review: claude\n")

	// Tick one, then seed Final review without disturbing Phase 1.
	out, ok, err := change.SetReviewerDone(out, change.PhaseReviewScope(1), "opencode:top", true)
	require.NoError(t, err)
	require.True(t, ok)

	out, err = change.SyncReviews(out, change.FinalReviewScope, []string{"claude", "codex"})
	require.NoError(t, err)

	// Tick claude in Final review, then update Final review lineup (drop codex, add gemini).
	out, ok, err = change.SetReviewerDone(out, change.FinalReviewScope, "claude", true)
	require.NoError(t, err)
	require.True(t, ok)

	out, err = change.SyncReviews(out, change.FinalReviewScope, []string{"claude", "gemini", "claude"})
	require.NoError(t, err)

	reviews := change.ParseReviews(out)
	require.Len(t, reviews.Items, 4)
	assert.Equal(
		t,
		change.ReviewItem{Text: "Phase 1 review: opencode:top", Line: reviews.Items[0].Line, Done: true},
		reviews.Items[0],
	)
	assert.Equal(
		t,
		change.ReviewItem{Text: "Phase 1 review: claude", Line: reviews.Items[1].Line, Done: false},
		reviews.Items[1],
	)
	assert.Equal(
		t,
		change.ReviewItem{Text: "Final review: claude", Line: reviews.Items[2].Line, Done: true},
		reviews.Items[2],
	)
	assert.Equal(
		t,
		change.ReviewItem{Text: "Final review: gemini", Line: reviews.Items[3].Line, Done: false},
		reviews.Items[3],
	)

	// Removing all items drops the section.
	out, err = change.SyncReviews(out, change.PhaseReviewScope(1), nil)
	require.NoError(t, err)
	out, err = change.SyncReviews(out, change.FinalReviewScope, nil)
	require.NoError(t, err)
	assert.Equal(t, base, out)
}

func TestSyncReviewsPreservesFollowingSection(t *testing.T) {
	t.Parallel()
	body := "# Design\n\n## Reviews\n\n- [ ] Final review: old\n\n## Appendix\n\nKeep me.\n"
	out, err := change.SyncReviews(body, change.FinalReviewScope, []string{"new"})
	require.NoError(t, err)
	assert.Equal(t, "# Design\n\n## Reviews\n\n- [ ] Final review: new\n\n## Appendix\n\nKeep me.\n", out)
}

func TestSetReviewDoneAndResetReviews(t *testing.T) {
	t.Parallel()
	body := "## Reviews\n\n- [ ] Phase 1 review: a\n- [x] Phase 1 review: b\n- [x] Final review: c\n"

	out, ok, err := change.SetReviewerDone(body, change.PhaseReviewScope(1), "a", true)
	require.NoError(t, err)
	require.True(t, ok)

	_, ok, err = change.SetReviewerDone(out, change.FinalReviewScope, "missing", true)
	require.NoError(t, err)
	assert.False(t, ok)

	// Reset only Phase 1; Final review stays [x].
	out, err = change.ResetReviews(out, change.PhaseReviewScope(1))
	require.NoError(t, err)
	reviews := change.ParseReviews(out)
	assert.False(t, reviews.Items[0].Done)
	assert.False(t, reviews.Items[1].Done)
	assert.True(t, reviews.Items[2].Done)

	// Reset all scopes.
	out, err = change.ResetReviews(out, "")
	require.NoError(t, err)
	reviews = change.ParseReviews(out)
	done, total := reviews.Counts()
	assert.Equal(t, 0, done)
	assert.Equal(t, 3, total)
}

func TestRevertTicksProtectsReviews(t *testing.T) {
	t.Parallel()
	before := "# Design\n\n## Approach\n\nOld.\n\n## TODO\n\n### Phase 1: One\n- [ ] task\n\n" +
		"## Reviews\n\n- [ ] Final review: claude\n"

	// Worker ticks both TODO and Reviews, and edits Approach.
	afterTicked := "# Design\n\n## Approach\n\nUpdated.\n\n## TODO\n\n### Phase 1: One\n- [x] task\n\n" +
		"## Reviews\n\n- [x] Final review: claude\n"

	got, reverted, err := change.RevertTicks(before, afterTicked)
	require.NoError(t, err)
	assert.Contains(t, reverted, "task")
	assert.Contains(t, reverted, "Final review: claude")
	assert.Contains(t, got, "Updated.")
	assert.Contains(t, got, "- [ ] task")
	assert.Contains(t, got, "- [ ] Final review: claude")

	// Worker deletes ## Reviews entirely.
	afterDeleted := "# Design\n\n## Approach\n\nUpdated.\n\n## TODO\n\n### Phase 1: One\n- [ ] task\n"
	got, reverted, err = change.RevertTicks(before, afterDeleted)
	require.NoError(t, err)
	assert.Equal(t, []string{"Final review: claude"}, reverted)
	assert.Contains(t, got, "## Reviews\n\n- [ ] Final review: claude")

	// Worker adds ## Reviews when none existed before.
	noReviewsBefore := "# Design\n\n## TODO\n\n### Phase 1: One\n- [ ] task\n"
	addedReviews := "# Design\n\n## TODO\n\n### Phase 1: One\n- [ ] task\n\n## Reviews\n\n- [x] Final review: claude\n"
	got, reverted, err = change.RevertTicks(noReviewsBefore, addedReviews)
	require.NoError(t, err)
	assert.Equal(t, []string{"Final review: claude"}, reverted)
	assert.Equal(t, noReviewsBefore, got)
}

func TestTrimDesignDropsReviews(t *testing.T) {
	t.Parallel()
	body := "# Design\n\n## Approach\n\nKeep.\n\n## TODO\n\n### Phase 1: One\n- [x] task\n\n## Reviews\n\n- [ ] Final review: claude\n"
	assert.Equal(t, "# Design\n\n## Approach\n\nKeep.\n", change.TrimDesign(body))
}

func TestCopyReviewScope(t *testing.T) {
	t.Parallel()
	src := "# Design\n\n## Reviews\n\n- [x] Phase 1 review: fake@alpha\n- [ ] Phase 1 review: fake@beta\n- [x] Phase 2 review: fake@alpha\n"
	dst := "# Design\n\n## Reviews\n\n- [x] Phase 1 review: fake@beta\n- [x] Final review: fake@gamma\n"

	out, err := change.CopyReviewScope(dst, src, change.PhaseReviewScope(1))
	require.NoError(t, err)
	reviews := change.ParseReviews(out)
	require.Len(t, reviews.Items, 3)
	assert.Equal(t, "Phase 1 review: fake@alpha", reviews.Items[0].Text)
	assert.True(t, reviews.Items[0].Done)
	assert.Equal(t, "Phase 1 review: fake@beta", reviews.Items[1].Text)
	assert.False(t, reviews.Items[1].Done)
	assert.Equal(t, "Final review: fake@gamma", reviews.Items[2].Text)
	assert.True(t, reviews.Items[2].Done)
	assert.NotContains(t, out, "Phase 2 review")
}
