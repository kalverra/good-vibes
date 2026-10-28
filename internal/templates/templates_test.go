package templates_test

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/templates"
)

var data = templates.Data{Slug: "rate-limit-api", Title: "Rate limit the API", Date: "2026-10-28"}

func TestEveryTemplateRenders(t *testing.T) {
	t.Parallel()
	names := templates.Names()
	require.NotEmpty(t, names)
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, err := templates.Render(name, data)
			require.NoError(t, err)
		})
	}
}

func TestProposalTemplateIsAValidProposal(t *testing.T) {
	t.Parallel()
	content, err := templates.Render(templates.TemplateProposal, data)
	require.NoError(t, err)
	path := filepath.Join(t.TempDir(), change.ProposalFile)
	require.NoError(t, fsx.WriteFile(path, content))

	proposal, err := change.LoadProposal(path)
	require.NoError(t, err)
	assert.Equal(t, "rate-limit-api", proposal.Meta.Slug)
	assert.Equal(t, change.StatusProposed, proposal.Meta.Status)
	assert.Equal(t, "2026-10-28", proposal.Meta.Created)
	assert.Equal(t, "Rate limit the API", change.Title(proposal.Body))
	for _, section := range change.ProposalSections {
		assert.True(t, change.HasSection(proposal.Body, section), "missing %s", section)
	}
}

func TestDesignTemplatePassesTodoGrammar(t *testing.T) {
	t.Parallel()
	content, err := templates.Render(templates.TemplateDesign, data)
	require.NoError(t, err)
	body := string(content)

	for _, section := range []string{"Context", "Approach", "Risks", "TODO"} {
		assert.True(t, change.HasSection(body, section), "missing %s", section)
	}
	todo, err := change.ParseTodo(body)
	require.NoError(t, err)
	assert.Empty(t, todo.Validate())
}

func TestSkillNames(t *testing.T) {
	t.Parallel()
	assert.Equal(t, []string{"design", "docs", "implement", "propose"}, templates.SkillNames())
}

func TestSkillsHaveFrontMatter(t *testing.T) {
	t.Parallel()
	for _, skill := range templates.SkillNames() {
		t.Run(skill, func(t *testing.T) {
			t.Parallel()
			content, err := templates.Render(templates.SkillFile(skill), templates.Data{})
			require.NoError(t, err)
			assert.Contains(t, string(content), "name: "+skill)
			assert.Contains(t, string(content), "description:")
		})
	}
}
