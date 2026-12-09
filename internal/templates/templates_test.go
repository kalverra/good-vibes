package templates_test

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/docs"
	"github.com/kalverra/good-vibes/internal/docshape"
	"github.com/kalverra/good-vibes/internal/frontmatter"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/interview"
	"github.com/kalverra/good-vibes/internal/lens"
	"github.com/kalverra/good-vibes/internal/markdown"
	"github.com/kalverra/good-vibes/internal/templates"
)

var data = templates.Data{
	Slug:          "rate-limit-api",
	Title:         "Rate limit the API",
	ID:            "rate-limit-api",
	Type:          "concept",
	Date:          "2026-10-28",
	ProposalHints: interview.QuestionHints(interview.ProposalQuestions(lens.New())),
	DesignHints:   interview.QuestionHints(interview.KeyDecisionQuestions(lens.New())),
}

func TestEveryTemplateRenders(t *testing.T) {
	t.Parallel()
	names := templates.Names()
	require.NotEmpty(t, names)
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for _, guide := range []bool{false, true} {
				d := data
				d.Guide = guide
				_, err := templates.Render(name, d)
				require.NoError(t, err)
			}
		})
	}
}

func TestTemplatesValidSyntax(t *testing.T) {
	t.Parallel()
	for _, name := range templates.Names() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			content, err := templates.Render(name, data)
			require.NoError(t, err)

			switch {
			case name == templates.TemplateConfig:
				_, err := config.LoadLayer(content, name)
				require.NoError(t, err)
			case strings.HasSuffix(name, ".toml"):
				var v any
				require.NoError(t, toml.Unmarshal(content, &v))
			case strings.HasSuffix(name, ".yml"), strings.HasSuffix(name, ".yaml"):
				var v any
				require.NoError(t, yaml.Unmarshal(content, &v))
			}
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
	for _, section := range docshape.ProposalSections() {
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

func TestDesignTemplateTodoHoldsTheStarters(t *testing.T) {
	t.Parallel()
	content, err := templates.Render(templates.TemplateDesign, data)
	require.NoError(t, err)

	todo, err := change.ParseTodo(string(content))
	require.NoError(t, err)
	require.Len(t, todo.Phases, 1, "the scaffold writes one starter phase")
	phase := todo.Phases[0]
	assert.Equal(t, "Phase 1: "+docshape.StarterPhase, phase.Name)
	require.Len(t, phase.Tasks, 1, "the scaffold writes one starter task")
	assert.Equal(t, docshape.StarterTask, phase.Tasks[0].Text)
	assert.True(t, todo.StarterTodo(), "the rule and the template agree")
}

func TestSkillNames(t *testing.T) {
	t.Parallel()
	var want []string
	for _, name := range templates.Names() {
		if rest, ok := strings.CutPrefix(name, "skills/"); ok {
			if skill, ok := strings.CutSuffix(rest, "/SKILL.md"); ok {
				want = append(want, skill)
			}
		}
	}
	slices.Sort(want)
	got := templates.SkillNames()
	require.NotEmpty(t, got)
	assert.Equal(t, want, got)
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

func TestHookSnippetsFixBeforeCheck(t *testing.T) {
	t.Parallel()
	for _, name := range templates.HookNames() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			file, ok := templates.HookFile(name)
			require.True(t, ok)
			content, err := templates.Render(file, templates.Data{})
			require.NoError(t, err)
			text := string(content)

			fixAt := strings.Index(text, "good-vibes fix --fast --stage")
			checkAt := strings.Index(text, "good-vibes check --fast")
			require.NotEqual(t, -1, fixAt, "the snippet runs fix before the fast check")
			require.NotEqual(t, -1, checkAt, "the snippet keeps the fast check")
			assert.Less(t, fixAt, checkAt, "fix runs first")
			assert.NotContains(t, text, "rumdl check --fix", "fix owns the Markdown rewrite")

			if name == templates.HookLefthook {
				var parsed struct {
					PreCommit struct {
						Commands map[string]struct {
							Run      string `yaml:"run"`
							Priority int    `yaml:"priority"`
						} `yaml:"commands"`
					} `yaml:"pre-commit"`
				}
				require.NoError(t, yaml.Unmarshal(content, &parsed))
				fix, ok := parsed.PreCommit.Commands["good-vibes-fix"]
				require.True(t, ok)
				check, ok := parsed.PreCommit.Commands["good-vibes-check"]
				require.True(t, ok)
				assert.Positive(t, fix.Priority)
				assert.Less(t, fix.Priority, check.Priority,
					"lefthook sorts commands by name unless priority orders fix before check")
			}
		})
	}
}

func TestSkillsRunFixBeforeCheckAndLeaveTheIndex(t *testing.T) {
	t.Parallel()
	for _, skill := range []string{"implement", "docs", "propose", "design"} {
		t.Run(skill, func(t *testing.T) {
			t.Parallel()
			body, err := templates.SkillBody(skill)
			require.NoError(t, err)
			text := string(body)
			fixAt := strings.Index(text, "good-vibes fix")
			checkAt := strings.Index(text, "good-vibes check <slug>")
			require.NotEqual(t, -1, fixAt, "the skill runs fix")
			require.NotEqual(t, -1, checkAt, "the skill still runs check")
			assert.Less(t, fixAt, checkAt, "fix runs before check")
			assert.Contains(t, text, "llms.txt", "the skill leaves the index to fix")
		})
	}

	body, err := templates.SkillBody("configure")
	require.NoError(t, err)
	text := string(body)
	assert.Contains(t, text, "gv-fix")
	assert.Contains(t, text, "second docs-index or Markdown fixer")
}

func TestConfigureSkillGuidesProjectConfig(t *testing.T) {
	t.Parallel()
	body, err := templates.SkillBody("configure")
	require.NoError(t, err)
	text := string(body)

	for _, want := range []string{
		"good-vibes config show",
		"good-vibes verify",
		"[implement.final.verify]",
	} {
		assert.Contains(t, text, want)
	}
	assert.NotContains(t, text, "golangci-lint", "the skill teaches inspection, not a language")
	assert.NotContains(t, text, "go test", "the skill teaches inspection, not a language")
}

func TestAnalyzeSkillRules(t *testing.T) {
	t.Parallel()
	body, err := templates.SkillBody("analyze")
	require.NoError(t, err)
	text := string(body)

	for _, want := range []string{
		"good-vibes analyze --json",
		".good-vibes/analysis/",
		"No id, no suggestion",
		"cluster-01",
		"guard-cluster:cluster-01",
		"repeated_next_round",
		"[lenses.",
		"thresholds.lens_guidance_short_bytes",
		"proposal",
		"design",
		"review",
	} {
		assert.Contains(t, text, want)
	}
}

func TestConfigureSkillDescriptionTriggersOnConfig(t *testing.T) {
	t.Parallel()
	description, err := templates.SkillDescription("configure")
	require.NoError(t, err)
	assert.Contains(t, description, "good-vibes")
	assert.Contains(t, description, "config")
}

func TestStarterConfigPointsToConfigureSkill(t *testing.T) {
	t.Parallel()
	content, err := templates.Render(templates.TemplateConfig, templates.Data{})
	require.NoError(t, err)
	text := string(content)

	assert.Contains(t, text, "gv-configure")
	assert.Contains(t, text, "docs/reference/config.md")
	for _, old := range []string{"golangci-lint", "go test", "cargo clippy", "npm run lint", "ruff check"} {
		assert.NotContains(t, text, old, "the starter must not prescribe a Go toolchain")
	}
	for _, active := range []string{
		"[change]\ndir = \"changes\"",
		"[flow]\n# Require accepted_by",
		"require_accept = false",
		"[docs]\nroot = \"docs\"",
	} {
		assert.Contains(t, text, active, "the active starter settings stay")
	}
}

func TestStarterConfigWritesMinVersion(t *testing.T) {
	t.Parallel()
	content, err := templates.Render(templates.TemplateConfig, templates.Data{MinVersion: "0.4.0"})
	require.NoError(t, err)
	text := string(content)

	assert.Contains(t, text, `min_version = "0.4.0"`)
	assert.NotContains(t, text, "# min_version")

	commented, err := templates.Render(templates.TemplateConfig, templates.Data{})
	require.NoError(t, err)
	assert.Contains(t, string(commented), `# min_version = "0.1.0"`)
	assert.NotContains(t, string(commented), "\nmin_version = ")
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
	assert.Contains(t, string(repo), ".agents/skills/gv-<step>/")
	assert.NotContains(t, string(repo), "good-vibes guide")

	guide, err := templates.Render(templates.TemplateAgents, templates.Data{Guide: true})
	require.NoError(t, err)
	assert.Contains(t, string(guide), "good-vibes guide <step>")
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

func TestArchitectureTemplateFitsTheEmbeddedProseCaps(t *testing.T) {
	t.Parallel()
	doc := data
	doc.ID = "architecture"
	doc.Title = "Architecture"
	doc.Type = "architecture"
	content, err := templates.Render("architecture.md", doc)
	require.NoError(t, err)

	root := t.TempDir()
	require.NoError(t, fsx.WriteFile(filepath.Join(root, "ARCHITECTURE.md"), content))
	loaded, err := config.Load(config.Options{
		Dir:            root,
		UserConfigPath: filepath.Join(root, "absent.toml"),
	})
	require.NoError(t, err)

	scan, err := docs.NewTree(root, loaded.Config.Docs).Scan()
	require.NoError(t, err)
	findings := scan.Lint(loaded.Config.Docs, docs.LintOptions{
		Changed: map[string]bool{"ARCHITECTURE.md": true},
	})
	for _, finding := range findings {
		assert.NotEqual(t, "prose", finding.Rule, finding.String())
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

func TestReadmeGuidanceInAgentsAndSkills(t *testing.T) {
	t.Parallel()
	normalize := func(b []byte) string {
		return strings.Join(strings.Fields(string(b)), " ")
	}
	for _, guide := range []bool{false, true} {
		agents, err := templates.Render(templates.TemplateAgents, templates.Data{Guide: guide})
		require.NoError(t, err)
		text := normalize(agents)
		assert.Contains(t, text, "README.md")
		assert.Contains(t, text, "amends `readme`")
		assert.Contains(t, text, "Diátaxis front door")
		assert.Contains(t, text, "inverted pyramid")
	}

	propose, err := templates.SkillBody("propose")
	require.NoError(t, err)
	assert.Contains(t, normalize(propose), "README.md")
	assert.Contains(t, normalize(propose), "Add `readme` only when")

	for _, skill := range []string{"implement", "docs"} {
		body, err := templates.SkillBody(skill)
		require.NoError(t, err)
		text := normalize(body)
		assert.Contains(t, text, "README.md")
		assert.Contains(t, text, "`readme`")
		assert.Contains(t, text, "Diátaxis front door")
		assert.Contains(t, text, "inverted pyramid")
	}
}

func TestDocsAndDocsPruneSkills(t *testing.T) {
	t.Parallel()
	assert.Contains(t, templates.SkillNames(), "docs-prune")

	docsBody, err := templates.SkillBody("docs")
	require.NoError(t, err)
	docsText := strings.Join(strings.Fields(string(docsBody)), " ")
	for _, want := range []string{
		"One home per fact",
		"Docs vs. code comments",
		"Code comment",
		"Living doc",
		"ADR",
		"Add a glossary term only when a reader will meet the word in docs, command output, or config; " +
			"a name that lives only in code belongs in a code comment.",
		"60-word cap",
	} {
		assert.Contains(t, docsText, want)
	}

	pruneStub, err := templates.StubSkill("docs-prune")
	require.NoError(t, err)
	assert.Contains(t, string(pruneStub), "name: gv-docs-prune")
	assert.Contains(t, string(pruneStub), "good-vibes guide gv-docs-prune")

	pruneBody, err := templates.SkillBody("docs-prune")
	require.NoError(t, err)
	pruneText := string(pruneBody)
	for _, want := range []string{
		"good-vibes docs lint --all",
		"covers-overlap",
		"root-doc",
		"good-vibes docs index",
		"amends",
	} {
		assert.Contains(t, pruneText, want)
	}
}

func TestAreasSkillWalksReorganizeFlow(t *testing.T) {
	t.Parallel()
	assert.Contains(t, templates.SkillNames(), "areas")

	body, err := templates.SkillBody("areas")
	require.NoError(t, err)
	text := string(body)
	for _, want := range []string{
		"good-vibes docs area",
		"good-vibes docs area set",
		"good-vibes docs area rename",
		"good-vibes docs index",
		"good-vibes docs lint",
		"docs.areas",
		"replaces",
	} {
		assert.Contains(t, text, want)
	}

	stub, err := templates.StubSkill("areas")
	require.NoError(t, err)
	assert.Contains(t, string(stub), "name: gv-areas")
	assert.Contains(t, string(stub), "good-vibes guide gv-areas")
}

func TestAdoptSkillWalksAdoptionFlow(t *testing.T) {
	t.Parallel()
	assert.Contains(t, templates.SkillNames(), "adopt")

	body, err := templates.SkillBody("adopt")
	require.NoError(t, err)
	text := string(body)
	for _, want := range []string{
		"good-vibes guide configure",
		"ARCHITECTURE.md",
		"GLOSSARY.md",
		"starter doc",
		"Commit the complete fill in one commit",
		"good-vibes docs adopt --dry-run",
		"good-vibes docs adopt",
		"good-vibes docs index",
		"good-vibes docs lint",
		"good-vibes check",
	} {
		assert.Contains(t, text, want)
	}

	stub, err := templates.StubSkill("adopt")
	require.NoError(t, err)
	assert.Contains(t, string(stub), "name: gv-adopt")
	assert.Contains(t, string(stub), "good-vibes guide gv-adopt")
}

func TestConfigureSkillPointsToAdopt(t *testing.T) {
	t.Parallel()
	body, err := templates.SkillBody("configure")
	require.NoError(t, err)
	text := string(body)

	assert.Contains(t, text, "gv-adopt")
	assert.Contains(t, text, "good-vibes guide adopt")
}
