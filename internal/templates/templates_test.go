package templates_test

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/docs"
	"github.com/kalverra/good-vibes/internal/frontmatter"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/markdown"
	"github.com/kalverra/good-vibes/internal/templates"
)

var data = templates.Data{Slug: "rate-limit-api", Title: "Rate limit the API", Date: "2026-10-28"}

// update rewrites the golden files instead of comparing them.
var update = flag.Bool("update", false, "update golden files")

func TestTemplatesGolden(t *testing.T) {
	t.Parallel()
	golden := templates.Data{
		Slug:  "rate-limit-api",
		Title: "Rate limit the API",
		ID:    "rate-limit-api",
		Type:  "concept",
		Date:  "2026-10-28",
	}
	for _, name := range templates.Names() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			content, err := templates.Render(name, golden)
			require.NoError(t, err)
			path := filepath.Join("testdata", "golden", filepath.FromSlash(name))
			if *update {
				require.NoError(t, fsx.WriteFile(path, content))
				return
			}
			want, err := os.ReadFile(path) //nolint:gosec // fixed golden path
			require.NoError(t, err)
			assert.Equal(t, string(want), string(content))
		})
	}
}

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
	assert.Equal(t, "Rate limit the API", markdown.Title(proposal.Body))
	for _, section := range change.ProposalSections {
		assert.True(t, markdown.HasSection(proposal.Body, section), "missing %s", section)
	}
}

func TestDesignTemplatePassesTodoGrammar(t *testing.T) {
	t.Parallel()
	content, err := templates.Render(templates.TemplateDesign, data)
	require.NoError(t, err)
	body := string(content)

	for _, section := range []string{"Context", "Approach", "Verification", "Risks", "TODO"} {
		assert.True(t, markdown.HasSection(body, section), "missing %s", section)
	}
	todo, err := change.ParseTodo(body)
	require.NoError(t, err)
	assert.Empty(t, todo.Validate())
}

func TestSkillNames(t *testing.T) {
	t.Parallel()
	assert.Equal(t, []string{"close", "design", "docs", "implement", "propose"}, templates.SkillNames())
}

func TestSkillBodyDropsFrontMatter(t *testing.T) {
	t.Parallel()
	for _, skill := range templates.SkillNames() {
		t.Run(skill, func(t *testing.T) {
			t.Parallel()
			body, err := templates.SkillBody(skill)
			require.NoError(t, err)
			assert.False(t, strings.HasPrefix(string(body), "---"))
			assert.NotContains(t, string(body), "name: "+skill)
			assert.True(t, strings.HasPrefix(string(body), "# "))
		})
	}
}

func TestCloseSkillHoldsCloseoutGuide(t *testing.T) {
	t.Parallel()
	body, err := templates.SkillBody("close")
	require.NoError(t, err)
	assert.Contains(t, string(body), change.CloseoutGuide,
		"the close skill and the draft prompt share one guide")
}

func TestSkillDescription(t *testing.T) {
	t.Parallel()
	for _, skill := range templates.SkillNames() {
		t.Run(skill, func(t *testing.T) {
			t.Parallel()
			description, err := templates.SkillDescription(skill)
			require.NoError(t, err)
			assert.NotEmpty(t, description)
			assert.NotContains(t, description, "\n")
		})
	}
}

func TestEmbeddedSkillsCarryPrefix(t *testing.T) {
	t.Parallel()
	for _, skill := range templates.SkillNames() {
		t.Run(skill, func(t *testing.T) {
			t.Parallel()
			content, err := templates.Render(templates.SkillFile(skill), templates.Data{})
			require.NoError(t, err)
			header, _, ok := frontmatter.Split(content)
			require.True(t, ok, "a skill needs front matter")
			var meta struct {
				Name string `yaml:"name"`
			}
			require.NoError(t, yaml.Unmarshal(header, &meta))
			assert.Equal(t, templates.SkillName(skill), meta.Name)
		})
	}
}

func TestStubSkill(t *testing.T) {
	t.Parallel()
	for _, skill := range templates.SkillNames() {
		t.Run(skill, func(t *testing.T) {
			t.Parallel()
			content, err := templates.StubSkill(skill)
			require.NoError(t, err)
			text := string(content)

			assert.Equal(t, "gv-"+skill, templates.SkillName(skill))
			assert.Equal(t, "good-vibes-"+skill, templates.LegacyStubName(skill))
			assert.Contains(t, text, templates.StubMarker)
			assert.Contains(t, text, "good-vibes guide "+templates.SkillName(skill))
			assert.Contains(t, text, ".agents/skills/"+templates.SkillName(skill)+"/SKILL.md")

			header, _, ok := frontmatter.Split(content)
			require.True(t, ok, "a stub needs front matter")
			var meta struct {
				Name        string `yaml:"name"`
				Description string `yaml:"description"`
			}
			require.NoError(t, yaml.Unmarshal(header, &meta))
			description, err := templates.SkillDescription(skill)
			require.NoError(t, err)
			assert.Equal(t, templates.SkillName(skill), meta.Name)
			assert.Equal(t, description, meta.Description)
		})
	}
}

func TestAgentsGuideParagraph(t *testing.T) {
	t.Parallel()
	repo, err := templates.Render(templates.TemplateAgents, templates.Data{})
	require.NoError(t, err)
	assert.Contains(t, string(repo), "each with a skill\nin `.agents/skills/gv-<step>/`:")
	assert.NotContains(t, string(repo), "good-vibes guide")

	guide, err := templates.Render(templates.TemplateAgents, templates.Data{Guide: true})
	require.NoError(t, err)
	assert.Contains(t, string(guide), "Run\n`good-vibes guide <step>` for the rules of each step.")
	assert.NotContains(t, string(guide), ".agents/skills/")
}

func TestDocTemplatesLoad(t *testing.T) {
	t.Parallel()
	names := []string{"concept.md", "guide.md", "runbook.md", "reference.md", "decision.md"}
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			data := templates.Data{ID: "demo-doc", Title: "Demo: a doc", Type: "runbook", Date: "2026-10-28"}
			content, err := templates.Render(templates.DocFile(name), data)
			require.NoError(t, err)
			path := filepath.Join(t.TempDir(), name)
			require.NoError(t, fsx.WriteFile(path, content))

			doc, err := docs.Load(path)
			require.NoError(t, err)
			assert.Equal(t, "demo-doc", doc.Meta.ID)
			assert.Equal(t, "Demo: a doc", doc.Meta.Title)
			assert.NotEmpty(t, doc.Meta.Type)
			assert.NotContains(t, string(content), "last_verified", "doc templates do not date a doc")
			assert.NotContains(t, string(content), "sources:", "doc templates do not list sources")
		})
	}
}

func TestSkillsHaveFrontMatter(t *testing.T) {
	t.Parallel()
	for _, skill := range templates.SkillNames() {
		t.Run(skill, func(t *testing.T) {
			t.Parallel()
			content, err := templates.Render(templates.SkillFile(skill), templates.Data{})
			require.NoError(t, err)
			assert.Contains(t, string(content), "name: "+templates.SkillName(skill))
			assert.Contains(t, string(content), "description:")
		})
	}
}
