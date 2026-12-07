package cli_test

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/fsx"
	agent "github.com/kalverra/good-vibes/internal/harness"
	"github.com/kalverra/good-vibes/internal/tui"
)

// consultNotesPath reads the notes path the brief names.
var consultNotesPath = regexp.MustCompile("`(changes/[^`]*consults/[^`]*\\.md)`")

func TestConsultPrintKeepsStableFirstOrder(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.mustRun("propose", "rate-limit-api", "--no-prompt")
	fillProposal(t, h, "rate-limit-api")
	h.mustRun("design", "rate-limit-api", "--no-prompt")
	fillDesign(t, h, "rate-limit-api")

	out := h.mustRun("consult", "rate-limit-api", "Which limit should we key on?", "--print")

	headings := []string{
		"## Role",
		"## High-level docs",
		"## Area decisions",
		"## Proposal",
		"## Key decisions",
		"## Question",
		"## Notes",
	}
	last := -1
	for _, heading := range headings {
		index := strings.Index(out, heading)
		require.NotEqual(t, -1, index, heading)
		assert.Greater(t, index, last, "%s comes after the block before it", heading)
		last = index
	}
	assert.Contains(t, out, "Filled for the test.", "the proposal prose is in the brief")
	assert.Contains(t, out, "changes/rate-limit-api/consults/01-which-limit-should-we-key-on.md")
	assert.Contains(t, out, "Which limit should we key on?")
	assert.NoDirExists(t, h.path("changes", "rate-limit-api", "consults"), "--print writes nothing")
}

func TestConsultWritesNumberedNotes(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.mustRun("propose", "rate-limit-api", "--no-prompt")
	fillProposal(t, h, "rate-limit-api")
	fake := &fakeAdapter{onRun: writeConsultNotes}
	h.adapter = fake

	first := h.mustRun("consult", "rate-limit-api", "Which limit?")
	second := h.mustRun("consult", "rate-limit-api", "Which limit?")

	assert.Contains(t, first, "notes: changes/rate-limit-api/consults/01-which-limit.md")
	assert.Contains(t, second, "notes: changes/rate-limit-api/consults/02-which-limit.md")
	assert.FileExists(t, h.path("changes", "rate-limit-api", "consults", "01-which-limit.md"))
	assert.FileExists(t, h.path("changes", "rate-limit-api", "consults", "02-which-limit.md"))
	assert.Contains(t, fake.req.Prompt, "## Question")
	assert.Equal(t, agent.Interactive, fake.req.Mode)
	assert.Equal(t, agent.Edit, fake.req.Permissions)
	assert.Equal(t, "high", fake.req.Effort, "plan.advisor_effort reaches the session")
}

func TestConsultRoleEffortBeatsConfiguredFallback(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.mustRun("propose", "rate-limit-api", "--no-prompt")
	fillProposal(t, h, "rate-limit-api")
	require.NoError(t, fsx.WriteFile(h.path("good-vibes.toml"), []byte(`
[plan]
advisor = "claude#medium"
advisor_effort = "low"
`)))
	fake := &fakeAdapter{onRun: writeConsultNotes}
	h.adapter = fake

	h.mustRun("consult", "rate-limit-api", "Which limit?")

	assert.Equal(t, "medium", fake.req.Effort, "the advisor role's effort beats plan.advisor_effort")
}

func TestConsultEffortFlagBeatsRoleEffort(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.mustRun("propose", "rate-limit-api", "--no-prompt")
	fillProposal(t, h, "rate-limit-api")
	require.NoError(t, fsx.WriteFile(h.path("good-vibes.toml"), []byte(`
[plan]
advisor = "claude#medium"
`)))
	fake := &fakeAdapter{onRun: writeConsultNotes}
	h.adapter = fake

	h.mustRun("consult", "rate-limit-api", "Which limit?", "--effort", "high")

	assert.Equal(t, "high", fake.req.Effort, "--effort beats the advisor role's effort")
}

func TestConsultCriticRoleEffort(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.mustRun("propose", "rate-limit-api", "--no-prompt")
	fillProposal(t, h, "rate-limit-api")
	require.NoError(t, fsx.WriteFile(h.path("good-vibes.toml"), []byte(`
[plan]
critic = "claude#max"
`)))
	fake := &fakeAdapter{onRun: writeConsultNotes}
	h.adapter = fake

	h.mustRun("consult", "rate-limit-api", "What is missing?", "--critique")

	assert.Equal(t, "max", fake.req.Effort, "the critic role's effort reaches the session")
}

func TestConsultWarnsAboutStrayEdits(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.git("init")
	h.mustRun("init")
	h.mustRun("propose", "rate-limit-api", "--no-prompt")
	fillProposal(t, h, "rate-limit-api")
	h.adapter = &fakeAdapter{onRun: func(req agent.Request) (agent.Result, error) {
		result, err := writeConsultNotes(req)
		if err != nil {
			return result, err
		}
		return result, fsx.WriteFile(filepath.Join(req.Dir, "stray.txt"), []byte("edited\n"))
	}}

	out := h.mustRun("consult", "rate-limit-api", "Which limit?")

	assert.Contains(t, out,
		"warning: consult changed stray.txt; only changes/rate-limit-api/consults/01-which-limit.md was expected")
}

func TestConsultWarnsWhenSessionRewritesDirtyProposal(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.git("init")
	h.mustRun("init")
	h.mustRun("propose", "rate-limit-api", "--no-prompt")
	fillProposal(t, h, "rate-limit-api")
	h.adapter = &fakeAdapter{onRun: func(req agent.Request) (agent.Result, error) {
		result, err := writeConsultNotes(req)
		if err != nil {
			return result, err
		}
		path := filepath.Join(req.Dir, "changes", "rate-limit-api", change.ProposalFile)
		content, err := os.ReadFile(path) //nolint:gosec // path is the change's proposal in the test repo
		if err != nil {
			return result, err
		}
		return result, fsx.WriteFile(path, append(content, "\nRewritten by the advisor.\n"...))
	}}

	out := h.mustRun("consult", "rate-limit-api", "Which limit?")

	assert.Contains(t, out,
		"warning: consult changed changes/rate-limit-api/proposal.md; only "+
			"changes/rate-limit-api/consults/01-which-limit.md was expected")
}

func TestConsultCritiqueMayEditProposal(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.git("init")
	h.mustRun("init")
	h.mustRun("propose", "rate-limit-api", "--no-prompt")
	fillProposal(t, h, "rate-limit-api")
	h.adapter = &fakeAdapter{onRun: func(req agent.Request) (agent.Result, error) {
		result, err := writeConsultNotes(req)
		if err != nil {
			return result, err
		}
		path := filepath.Join(req.Dir, "changes", "rate-limit-api", change.ProposalFile)
		content, err := os.ReadFile(path) //nolint:gosec // path is the change's proposal in the test repo
		if err != nil {
			return result, err
		}
		return result, fsx.WriteFile(path, append(content, "\n```mermaid\nflowchart LR\n```\n"...))
	}}

	out := h.mustRun("consult", "rate-limit-api", "What is missing?", "--critique")

	assert.NotContains(t, out, "warning: consult changed")
}

func TestConsultCritiqueUsesCritic(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.mustRun("propose", "rate-limit-api", "--no-prompt")
	fillProposal(t, h, "rate-limit-api")
	fake := &fakeAdapter{onRun: writeConsultNotes}
	h.adapter = fake

	out := h.mustRun("consult", "rate-limit-api", "What is missing?", "--critique", "--effort", "max")

	assert.Contains(t, out, "consulting rate-limit-api with claude:fast")
	assert.Contains(t, fake.req.Prompt, "You are a critic")
	assert.Equal(t, "max", fake.req.Effort)
}

func TestConsultNeedsQuestionOffTerminal(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.mustRun("propose", "rate-limit-api", "--no-prompt")

	err := h.run("consult", "rate-limit-api")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "needs a question")
}

// writeConsultNotes parses the notes path from the brief and writes it, as a
// real session is asked to do.
func writeConsultNotes(req agent.Request) (agent.Result, error) {
	match := consultNotesPath.FindStringSubmatch(req.Prompt)
	if match == nil {
		return agent.Result{ExitCode: 1}, nil
	}
	return agent.Result{}, fsx.WriteFile(filepath.Join(req.Dir, filepath.FromSlash(match[1])), []byte("notes\n"))
}

func TestConsultNotesLiveUnderTheChange(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.mustRun("propose", "rate-limit-api", "--no-prompt")
	fillProposal(t, h, "rate-limit-api")
	h.adapter = &fakeAdapter{onRun: writeConsultNotes}

	h.mustRun("consult", "rate-limit-api", "Which limit?")

	entries, err := os.ReadDir(h.path("changes", "rate-limit-api", "consults"))
	require.NoError(t, err)
	require.Len(t, entries, 1)
	proposal, err := change.LoadProposal(h.path("changes", "rate-limit-api", change.ProposalFile))
	require.NoError(t, err)
	assert.Equal(t, change.StatusProposed, proposal.Meta.Status, "a consult does not change the status")
}

func TestProposeConsultSavesDraftAndReopens(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	var atConsult string
	h.adapter = &fakeAdapter{onRun: func(req agent.Request) (agent.Result, error) {
		content, err := os.ReadFile(filepath.Join(req.Dir, "changes", "rate-limit-api", change.ProposalFile))
		if err != nil {
			return agent.Result{}, err
		}
		atConsult = string(content)
		return writeConsultNotes(req)
	}}
	var calls []tui.QuestionOptions
	h.interview = func(_ context.Context, opts tui.QuestionOptions) (*tui.Answer, error) {
		calls = append(calls, opts)
		if opts.Question.ID == "context" && opts.Notes == "" {
			return &tui.Answer{Outcome: tui.AnswerConsult, Text: "Draft context"}, nil
		}
		if opts.Question.ID == "amends" {
			return &tui.Answer{Outcome: tui.AnswerSaved, Text: "architecture"}, nil
		}
		return &tui.Answer{Outcome: tui.AnswerSaved, Text: "Answer for " + opts.Question.ID}, nil
	}

	out := h.mustRun("propose", "rate-limit-api")

	assert.Contains(t, out, "notes: changes/rate-limit-api/consults/01-")
	assert.Contains(t, atConsult, "Draft context", "the draft is saved before the consult runs")
	require.GreaterOrEqual(t, len(calls), 2, "the question reopens after the consult")
	assert.Equal(t, "context", calls[1].Question.ID)
	assert.Contains(t, calls[1].Notes, "changes/rate-limit-api/consults/01-")
	proposal, err := change.LoadProposal(h.path("changes", "rate-limit-api", change.ProposalFile))
	require.NoError(t, err)
	assert.Contains(t, proposal.Body, "Answer for context", "the reopened answer replaces the draft")
	assert.FileExists(t, h.path("changes", "rate-limit-api", "consults", filepath.Base(calls[1].Notes)))
}

func TestDesignConsultReopensQuestion(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.mustRun("propose", "rate-limit-api", "--no-prompt")
	fillProposal(t, h, "rate-limit-api")
	h.adapter = &fakeAdapter{onRun: writeConsultNotes}
	approachCalls := 0
	h.interview = func(_ context.Context, opts tui.QuestionOptions) (*tui.Answer, error) {
		if opts.Question.ID == "approach" {
			approachCalls++
			if approachCalls == 1 {
				return &tui.Answer{Outcome: tui.AnswerConsult, Text: "Draft approach"}, nil
			}
			assert.Contains(t, opts.Notes, "changes/rate-limit-api/consults/01-")
		}
		return &tui.Answer{Outcome: tui.AnswerSaved, Text: "Answer for " + opts.Question.ID}, nil
	}

	h.mustRun("design", "rate-limit-api")

	assert.Equal(t, 2, approachCalls, "the Key decisions question reopens after the consult")
	design, err := change.LoadDesign(h.path("changes", "rate-limit-api", change.DesignFile))
	require.NoError(t, err)
	assert.Contains(t, design.Body, "**Approach:** Answer for approach")
}
