package change_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/docshape"
	"github.com/kalverra/good-vibes/internal/frontmatter"
	"github.com/kalverra/good-vibes/internal/templates"
)

// renderedProposalBody renders the proposal template and returns its body
// without front matter.
func renderedProposalBody(t *testing.T) string {
	t.Helper()
	content, err := templates.Render(templates.TemplateProposal, templates.Data{
		Slug:  "demo",
		Title: "Demo",
		Date:  "2026-10-28",
	})
	require.NoError(t, err)
	_, body, ok := frontmatter.Split(content)
	require.True(t, ok)
	return string(body)
}

func TestProposalUnfilledSectionsFromTemplate(t *testing.T) {
	t.Parallel()
	proposal := &change.Proposal{Body: renderedProposalBody(t)}

	assert.Equal(t,
		[]string{docshape.Context, docshape.Goals, docshape.Decision},
		proposal.UnfilledSections(),
		"every rendered section holds only its guidance comment")
}

func TestDesignUnfilledSectionsFromTemplate(t *testing.T) {
	t.Parallel()
	content, err := templates.Render(templates.TemplateDesign, templates.Data{Title: "Demo"})
	require.NoError(t, err)
	design := &change.Design{Body: string(content)}

	assert.Equal(t,
		[]string{docshape.KeyDecisions, docshape.Context, docshape.Approach, docshape.Verification, docshape.Risks},
		design.UnfilledSections(),
		"the TODO is left to StarterTodo")
}

func TestUnfilledSectionsSkipsFilledAndMissingSections(t *testing.T) {
	t.Parallel()
	body := "## Context\n\nA real problem.\n\n" +
		"## Goals\n\n<!-- Why solve it now. -->\n\n" +
		"## Decision\n\n<!-- An unclosed hint runs on\nand on"
	proposal := &change.Proposal{Body: body}

	assert.Equal(t, []string{docshape.Goals, docshape.Decision}, proposal.UnfilledSections(),
		"a filled section drops out, the Goals alias counts, and an unclosed comment is empty")

	missing := &change.Proposal{Body: "## Context\n\nA real problem.\n"}
	assert.Empty(t, missing.UnfilledSections(), "a missing section is check's missing-section finding")
}

func TestUnfilledSectionsCountsCommentsAndWhitespace(t *testing.T) {
	t.Parallel()
	body := "## Context\n\n<!-- hint -->\n\n   \n\n## Approach\n\nVisible text.\n"
	design := &change.Design{Body: body}

	assert.Equal(t, []string{docshape.Context}, design.UnfilledSections())
}

func TestStarterTodo(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		body string
		want bool
	}{
		{
			name: "starter phase name",
			body: "## TODO\n\n### Phase 1: " + docshape.StarterPhase + "\n\n- [ ] Add the store\n",
			want: true,
		},
		{
			name: "starter phase name at another number",
			body: "## TODO\n\n### Phase 2: " + docshape.StarterPhase + "\n\n- [ ] Add the store\n",
			want: true,
		},
		{
			name: "starter task text",
			body: "## TODO\n\n### Phase 1: Storage\n\n- [ ] " + docshape.StarterTask + "\n",
			want: true,
		},
		{
			name: "renamed phase with real tasks",
			body: "## TODO\n\n### Phase 1: Storage\n\n- [ ] Add the rate_limits migration\n",
			want: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			todo, err := change.ParseTodo(tt.body)
			require.NoError(t, err)
			assert.Equal(t, tt.want, todo.StarterTodo())
		})
	}
}

func TestUnfilledError(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		sections []string
		starter  bool
		want     string
	}{
		{
			name:     "sections and starter",
			sections: []string{docshape.Context, docshape.Approach},
			starter:  true,
			want:     "changes/x/design.md is not filled in: Context, Approach; TODO still holds the starter phase",
		},
		{
			name:     "sections only",
			sections: []string{docshape.Context},
			want:     "changes/x/design.md is not filled in: Context",
		},
		{
			name:    "starter only",
			starter: true,
			want:    "changes/x/design.md is not filled in: TODO still holds the starter phase",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := change.UnfilledError("changes/x/design.md", tt.sections, tt.starter)
			require.Error(t, err)
			assert.Equal(t, tt.want, err.Error())
		})
	}

	assert.NoError(t, change.UnfilledError("changes/x/design.md", nil, false))
}
