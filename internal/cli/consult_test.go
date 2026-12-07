package cli_test

import (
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
