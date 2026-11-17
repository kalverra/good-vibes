package cli_test

import (
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/templates"
)

func TestGuideOverview(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	out := h.mustRun("guide")

	want, err := templates.Render(templates.TemplateAgents, templates.Data{Guide: true})
	require.NoError(t, err)
	assert.Equal(t, string(want), out)
	assert.Contains(t, out, "good-vibes guide <step>")
	assert.NotContains(t, out, "in `.agents/skills/`")
}

func TestGuideSteps(t *testing.T) {
	t.Parallel()
	for _, step := range templates.SkillNames() {
		t.Run(step, func(t *testing.T) {
			t.Parallel()
			h := newHarness(t)
			out := h.mustRun("guide", step)

			want, err := templates.SkillBody(step)
			require.NoError(t, err)
			assert.Equal(t, string(want), out)
			assert.NotContains(t, out, "name: "+step, "the guide must drop front matter")
		})
	}
}

func TestGuideConfigureSkill(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	out := h.mustRun("guide", "configure")

	assert.Contains(t, out, "good-vibes config show --origin")
	assert.Contains(t, out, "good-vibes verify")
	assert.NotContains(t, out, "name: configure", "the guide drops front matter")
}

func TestGuideAcceptsPrefixedSkillName(t *testing.T) {
	t.Parallel()
	for _, step := range templates.SkillNames() {
		t.Run(step, func(t *testing.T) {
			t.Parallel()
			h := newHarness(t)
			plain := h.mustRun("guide", step)
			prefixed := h.mustRun("guide", templates.SkillName(step))
			assert.Equal(t, plain, prefixed)
		})
	}
}

func TestGuideUnknownSkill(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	err := h.run("guide", "nope")
	require.Error(t, err)
	assert.Contains(t, err.Error(), `unknown skill "nope"`)
	for _, step := range templates.SkillNames() {
		assert.Contains(t, err.Error(), step)
	}
	assert.NotContains(t, err.Error(), templates.SkillPrefix, "the error lists bare names")
}

func TestGuideRepoOverride(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.git("init", "-q", "-b", "main")
	require.NoError(t, fsx.WriteFile(h.path(".agents/skills/gv-propose/SKILL.md"), []byte("# Our propose\n")))

	out := h.mustRun("guide", "propose")

	assert.Contains(t, out, "This repo has its own skill at .agents/skills/gv-propose/SKILL.md")
	assert.Contains(t, out, "takes precedence")
	assert.Contains(t, out, "# Propose a change")
	assert.Less(t, strings.Index(out, "takes precedence"), strings.Index(out, "# Propose a change"),
		"the override note comes before the embedded text")
}

func TestGuideConfigureRepoOverride(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.git("init", "-q", "-b", "main")
	require.NoError(t, fsx.WriteFile(
		h.path(".agents/skills/gv-configure/SKILL.md"), []byte("# Our configure\n")))

	out := h.mustRun("guide", "configure")

	assert.Contains(t, out, "This repo has its own skill at .agents/skills/gv-configure/SKILL.md")
	assert.Contains(t, out, "takes precedence")
	assert.Contains(t, out, "# Configure good-vibes", "the embedded text still follows the note")
}

func TestGuideBareRepoHasNoNote(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.git("init", "-q", "-b", "main")

	out := h.mustRun("guide", "propose")

	want, err := templates.SkillBody("propose")
	require.NoError(t, err)
	assert.Equal(t, string(want), out)
	assert.NoFileExists(t, h.path("good-vibes.toml"))
}

func TestGuideInitRepoHasNoNote(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")

	out := h.mustRun("guide")

	want, err := templates.Render(templates.TemplateAgents, templates.Data{Guide: true})
	require.NoError(t, err)
	assert.Equal(t, string(want), out)
}

func TestInitAgentsBlockUnchanged(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")

	content, err := os.ReadFile(h.path("AGENTS.md"))
	require.NoError(t, err)

	rendered, err := templates.Render(templates.TemplateAgents, templates.Data{})
	require.NoError(t, err)
	wantBlock := "<!-- good-vibes:begin -->\n" +
		"<!-- Managed by `good-vibes init`. Edits inside this block are overwritten. -->\n\n" +
		strings.TrimSpace(string(rendered)) + "\n<!-- good-vibes:end -->"
	assert.Contains(t, string(content), wantBlock)
	assert.NotContains(t, string(content), "good-vibes guide <step>",
		"init writes the repo-skill wording, not the guide wording")
}

func TestRootHelpPointsToGuide(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	out := h.mustRun("--help")

	assert.Contains(t, out, "Agents: run `good-vibes guide` first.")
	flow := out[strings.Index(out, "Change flow"):strings.Index(out, "Orchestrated runs")]
	assert.Contains(t, flow, "guide", "guide belongs to the change flow group")
}
