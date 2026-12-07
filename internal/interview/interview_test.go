package interview_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/docshape"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/interview"
	"github.com/kalverra/good-vibes/internal/lens"
	"github.com/kalverra/good-vibes/internal/templates"
)

func proposalScaffold(t *testing.T, lenses lens.Set) string {
	t.Helper()
	content, err := templates.Render(templates.TemplateProposal, templates.Data{
		Slug:          "demo",
		Title:         "Demo",
		Date:          "2026-12-07",
		ProposalHints: interview.QuestionHints(interview.ProposalQuestions(lenses)),
	})
	require.NoError(t, err)
	return string(content)
}

func TestProposalQuestionsOrder(t *testing.T) {
	t.Parallel()
	set := lens.New(lens.Lens{
		Name:     "threat",
		Title:    "Threat model",
		Guidance: "Name each attacker.",
		Stages:   []lens.Stage{lens.StageProposal},
	})
	questions := interview.ProposalQuestions(set)
	var ids []string
	for _, question := range questions {
		ids = append(ids, question.ID)
	}
	assert.Equal(t, []string{
		"context", "why-now", "goals", "non-goals", "direction",
		"area", "amends", "depends-on", "tickets",
		"lens-threat-model",
	}, ids)
	assert.Equal(t, docshape.Goals, questions[1].Section)
	assert.Equal(t, "Why now", questions[1].Label)
	assert.Equal(t, interview.PickArea, questions[5].Pick)
	assert.Equal(t, "Threat model", questions[9].Section)
}

func TestKeyDecisionQuestionsOrder(t *testing.T) {
	t.Parallel()
	questions := interview.KeyDecisionQuestions(lens.New())
	var ids []string
	for _, question := range questions {
		ids = append(ids, question.ID)
	}
	assert.Equal(t, []string{"approach", "touches", "done-when"}, ids)
	for _, question := range questions {
		assert.Equal(t, docshape.KeyDecisions, question.Section)
	}
}

func TestQuestionHints(t *testing.T) {
	t.Parallel()
	hints := interview.QuestionHints(interview.ProposalQuestions(lens.New()))
	assert.Contains(t, hints[docshape.Context], "What happens today")
	assert.Contains(t, hints[docshape.Goals], "Why now:")
	assert.Contains(t, hints[docshape.Goals], "Goals:")
	assert.Contains(t, hints[docshape.Goals], "Non-goals:")
	assert.Contains(t, hints[docshape.Decision], "Which way will you go")
	assert.NotContains(t, hints, "")
}

func TestFillWholeSectionDropsHint(t *testing.T) {
	t.Parallel()
	document := proposalScaffold(t, lens.New())
	question := interview.ProposalQuestions(lens.New())[0]
	updated, err := interview.Fill(document, question, "One client starves the rest.")
	require.NoError(t, err)
	assert.Contains(t, updated, "## Context\n\nOne client starves the rest.")
	assert.NotContains(t, updated, "What happens today")
}

func TestFillLabeledAnswers(t *testing.T) {
	t.Parallel()
	document := proposalScaffold(t, lens.New())
	questions := interview.ProposalQuestions(lens.New())

	updated, err := interview.Fill(document, questions[1], "Tickets doubled.")
	require.NoError(t, err)
	assert.Contains(t, updated, "**Why now:** Tickets doubled.")
	assert.NotContains(t, updated, "Why now: Why is this worth doing now?")

	updated, err = interview.Fill(updated, questions[2], "Each client gets its own limit.")
	require.NoError(t, err)
	body, ok := sectionBody(updated, docshape.Goals)
	require.True(t, ok)
	assert.Contains(t, body, "**Why now:** Tickets doubled.")
	assert.Contains(t, body, "**Goals:** Each client gets its own limit.")
}

func TestFillReplacesSameLabel(t *testing.T) {
	t.Parallel()
	document := proposalScaffold(t, lens.New())
	question := interview.ProposalQuestions(lens.New())[1]
	updated, err := interview.Fill(document, question, "First answer.")
	require.NoError(t, err)
	updated, err = interview.Fill(updated, question, "Better answer.")
	require.NoError(t, err)
	body, ok := sectionBody(updated, docshape.Goals)
	require.True(t, ok)
	assert.Contains(t, body, "**Why now:** Better answer.")
	assert.NotContains(t, body, "First answer.")
	assert.Equal(t, 1, countPrefix(body, "**Why now:**"))
}

func TestFillKeepsGoalsAlias(t *testing.T) {
	t.Parallel()
	document := "---\nslug: demo\n---\n\n# Demo\n\n## Goals\n\n<!-- hint -->\n"
	question := interview.ProposalQuestions(lens.New())[2]
	updated, err := interview.Fill(document, question, "It works.")
	require.NoError(t, err)
	assert.Contains(t, updated, "## Goals\n\n**Goals:** It works.")
	assert.NotContains(t, updated, "## Goals and non-goals")
}

func TestFillPicksFrontMatter(t *testing.T) {
	t.Parallel()
	document := proposalScaffold(t, lens.New())
	questions := interview.ProposalQuestions(lens.New())

	updated, err := interview.Fill(document, questions[5], "changes")
	require.NoError(t, err)
	assert.Contains(t, updated, "area: changes\n")

	updated, err = interview.Fill(updated, questions[6], "architecture, glossary, architecture")
	require.NoError(t, err)
	assert.Contains(t, updated, "amends: [architecture, glossary]\n")

	updated, err = interview.Fill(updated, questions[7], "other-change")
	require.NoError(t, err)
	assert.Contains(t, updated, "depends_on: [other-change]\n")

	updated, err = interview.Fill(updated, questions[8], "jira:PLAT-123")
	require.NoError(t, err)
	assert.Contains(t, updated, "tickets: [jira:PLAT-123]\n")

	proposal, err := change.LoadProposal(writeProposal(t, updated))
	require.NoError(t, err)
	assert.Equal(t, "changes", proposal.Meta.Area)
	assert.Equal(t, []string{"architecture", "glossary"}, proposal.Meta.Amends)
	assert.Equal(t, []string{"other-change"}, proposal.Meta.DependsOn)
	assert.Equal(t, []string{"jira:PLAT-123"}, proposal.Meta.Tickets)
}

func TestFillPickRewritesOnlyItsKey(t *testing.T) {
	t.Parallel()
	document := "---\nslug: demo\nstatus: proposed\nsummary: Kept.\narea: old\n---\n\n# Demo\n"
	question := interview.ProposalQuestions(lens.New())[5]
	updated, err := interview.Fill(document, question, "new")
	require.NoError(t, err)
	assert.Contains(t, updated, "summary: Kept.")
	assert.Contains(t, updated, "area: new")
	assert.NotContains(t, updated, "area: old")
}

func TestFillPicksRejectBadAnswers(t *testing.T) {
	t.Parallel()
	document := proposalScaffold(t, lens.New())
	questions := interview.ProposalQuestions(lens.New())
	_, err := interview.Fill(document, questions[5], "Not An Area")
	require.Error(t, err)
	_, err = interview.Fill(document, questions[7], "Not A Slug")
	require.Error(t, err)
	_, err = interview.Fill(document, questions[8], "nope")
	require.Error(t, err)
}

func TestPendingFreshScaffold(t *testing.T) {
	t.Parallel()
	document := proposalScaffold(t, lens.New())
	pending := interview.Pending(document, interview.ProposalQuestions(lens.New()))
	assert.Equal(t, []string{"context", "why-now", "goals", "non-goals", "direction"}, ids(pending))
}

func TestPendingAfterWholeSectionAnswer(t *testing.T) {
	t.Parallel()
	document := proposalScaffold(t, lens.New())
	questions := interview.ProposalQuestions(lens.New())
	updated, err := interview.Fill(document, questions[0], "It hurts.")
	require.NoError(t, err)
	pending := interview.Pending(updated, questions)
	assert.Equal(t, []string{"why-now", "goals", "non-goals", "direction"}, ids(pending))
}

func TestPendingLabeledSection(t *testing.T) {
	t.Parallel()
	document := proposalScaffold(t, lens.New())
	questions := interview.ProposalQuestions(lens.New())
	updated, err := interview.Fill(document, questions[0], "It hurts.")
	require.NoError(t, err)
	updated, err = interview.Fill(updated, questions[1], "Now.")
	require.NoError(t, err)
	pending := interview.Pending(updated, questions)
	assert.Equal(t, []string{"goals", "non-goals", "direction"}, ids(pending))

	updated, err = interview.Fill(updated, questions[2], "Done.")
	require.NoError(t, err)
	updated, err = interview.Fill(updated, questions[3], "Not that.")
	require.NoError(t, err)
	assert.Equal(t, []string{"direction"}, ids(interview.Pending(updated, questions)))
}

func TestPendingTreatsHandWrittenProseAsAnswered(t *testing.T) {
	t.Parallel()
	document := "---\nslug: demo\n---\n\n# Demo\n\n## Goals and non-goals\n\nWe will do the thing.\n"
	pending := interview.Pending(document, interview.ProposalQuestions(lens.New()))
	assert.NotContains(t, ids(pending), "why-now")
	assert.NotContains(t, ids(pending), "goals")
	assert.NotContains(t, ids(pending), "non-goals")
}

func TestProposalRoundTripPassesCheck(t *testing.T) {
	t.Parallel()
	set := lens.New()
	document := proposalScaffold(t, set)
	questions := interview.ProposalQuestions(set)
	for _, question := range questions {
		answer := "Answer for " + question.ID
		switch question.Pick {
		case interview.PickArea:
			answer = "changes"
		case interview.PickAmends:
			answer = "architecture"
		case interview.PickDependsOn:
			answer = "other-change"
		case interview.PickTickets:
			answer = "jira:PLAT-123"
		}
		var err error
		document, err = interview.Fill(document, question, answer)
		require.NoError(t, err)
	}
	assert.Empty(t, interview.Pending(document, questions))

	path := writeProposal(t, document)
	proposal, err := change.LoadProposal(path)
	require.NoError(t, err)
	assert.Empty(t, proposal.UnfilledSections())
	for _, section := range docshape.ProposalSections() {
		assert.True(t, hasSection(proposal.Body, section), "missing %s", section)
	}
}

func writeProposal(t *testing.T, document string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), change.ProposalFile)
	require.NoError(t, fsx.WriteFile(path, []byte(document)))
	return path
}

func ids(questions []interview.Question) []string {
	var out []string
	for _, question := range questions {
		out = append(out, question.ID)
	}
	return out
}

func countPrefix(body, prefix string) int {
	count := 0
	for _, paragraph := range splitParagraphs(body) {
		if len(paragraph) >= len(prefix) && paragraph[:len(prefix)] == prefix {
			count++
		}
	}
	return count
}

func splitParagraphs(body string) []string {
	var paragraphs []string
	current := ""
	for _, line := range splitLines(body) {
		if line == "" {
			if current != "" {
				paragraphs = append(paragraphs, current)
				current = ""
			}
			continue
		}
		if current != "" {
			current += "\n"
		}
		current += line
	}
	if current != "" {
		paragraphs = append(paragraphs, current)
	}
	return paragraphs
}

func splitLines(text string) []string {
	var lines []string
	start := 0
	for i := range len(text) {
		if text[i] == '\n' {
			lines = append(lines, text[start:i])
			start = i + 1
		}
	}
	return append(lines, text[start:])
}

func sectionBody(document, section string) (string, bool) {
	for _, heading := range docshape.Headings(section) {
		if body, ok := sectionText(document, heading); ok {
			return body, true
		}
	}
	return "", false
}

func sectionText(document, heading string) (string, bool) {
	lines := splitLines(document)
	start := -1
	for i, line := range lines {
		if line == "## "+heading {
			start = i
			break
		}
	}
	if start < 0 {
		return "", false
	}
	var body []string
	for _, line := range lines[start+1:] {
		if line == "" && len(body) == 0 {
			continue
		}
		if line != "" && line[0] == '#' {
			break
		}
		body = append(body, line)
	}
	for len(body) > 0 && body[len(body)-1] == "" {
		body = body[:len(body)-1]
	}
	return joinLines(body), true
}

func hasSection(document, section string) bool {
	_, ok := sectionBody(document, section)
	return ok
}

func joinLines(lines []string) string {
	return strings.Join(lines, "\n")
}
