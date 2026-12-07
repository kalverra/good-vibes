package cli_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/cli"
	"github.com/kalverra/good-vibes/internal/closing"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/discover"
	"github.com/kalverra/good-vibes/internal/docs"
	"github.com/kalverra/good-vibes/internal/docshape"
	"github.com/kalverra/good-vibes/internal/feed"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/gitx"
	agent "github.com/kalverra/good-vibes/internal/harness"
	"github.com/kalverra/good-vibes/internal/interview"
	"github.com/kalverra/good-vibes/internal/lens"
	"github.com/kalverra/good-vibes/internal/managed"
	"github.com/kalverra/good-vibes/internal/markdown"
	"github.com/kalverra/good-vibes/internal/orchestrate"
	"github.com/kalverra/good-vibes/internal/pricing"
	"github.com/kalverra/good-vibes/internal/publish"
	"github.com/kalverra/good-vibes/internal/quality"
	"github.com/kalverra/good-vibes/internal/ship"
	"github.com/kalverra/good-vibes/internal/templates"
	"github.com/kalverra/good-vibes/internal/tui"
)

var fixedNow = time.Date(2026, 10, 28, 12, 0, 0, 0, time.UTC)

// harness runs commands against a temp project with a fixed clock.
type harness struct {
	t       *testing.T
	dir     string
	home    string
	out     *bytes.Buffer
	version string
	// cwd overrides the directory commands resolve as the working directory.
	// Empty uses dir, the project root.
	cwd string
	// adapter, when set, replaces the built-in harness registry.
	adapter agent.Adapter
	// opts records the options the command passed to the registry.
	opts agent.Options
	// preview, when set, replaces the start screen and runs even without a TTY.
	preview func(context.Context, tui.PickOptions) (*tui.Selection, error)
	// interview, when set, answers the guided question form and runs even
	// without a TTY.
	interview func(context.Context, tui.QuestionOptions) (*tui.Answer, error)
	// land, when set, replaces the landing screen and runs even without a TTY.
	land func(context.Context, ship.ScreenOptions) (*ship.ScreenResult, error)
	// ask, when set, answers implement's yes/no questions.
	ask func(string) (bool, error)
	// env is the environment commands detect a host from.
	env []string
	// discover, when set, replaces model discovery.
	discover func(context.Context, discover.Options) ([]discover.HarnessInfo, error)
	// prices, when set, replaces models.dev pricing.
	prices func(context.Context, pricing.Options) (*pricing.Catalog, error)
	// quality, when set, replaces Artificial Analysis quality data.
	quality func(context.Context, quality.Options) (*quality.Catalog, error)
	// publishProvider, when set, replaces the forge provider for `pr`.
	publishProvider func(config.PublishConfig) (publish.Provider, error)
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	dir := t.TempDir()
	return &harness{
		t: t, dir: dir, home: t.TempDir(), out: &bytes.Buffer{}, version: "0.1.0", env: []string{},
		// Default to a fixed catalog so no test starts an installed harness
		// binary. A test that needs a failure or its own catalog overrides it.
		discover: func(context.Context, discover.Options) ([]discover.HarnessInfo, error) {
			return []discover.HarnessInfo{
				{Name: "claude", Installed: true, Models: []string{"sonnet", "opus"}},
				{Name: "opencode", Installed: true, Models: []string{"gpt-5"}},
			}, nil
		},
		prices: func(context.Context, pricing.Options) (*pricing.Catalog, error) {
			return pricing.New(nil), nil
		},
	}
}

func (h *harness) run(args ...string) error {
	h.t.Helper()
	h.out.Reset()
	dir := h.dir
	cwd := h.dir
	if h.cwd != "" {
		cwd = h.cwd
	}
	// Most command tests start orchestrated runs with no project checks. A test
	// that needs the gate on sets the variable in h.env, which wins here.
	environ := append([]string{"GOOD_VIBES_IMPLEMENT__REQUIRE_CHECKS=false"}, h.env...)
	app := cli.App{
		Version:       h.version,
		Stdout:        h.out,
		Stderr:        h.out,
		Environ:       environ,
		UserConfig:    filepath.Join(dir, "no-user-config.toml"),
		UserConfigDir: filepath.Join(h.home, ".config", "good-vibes"),
		UserCacheDir:  filepath.Join(h.home, ".cache", "good-vibes"),
		CachePath:     filepath.Join(dir, "cache", "models.json"),
		Getwd:         func() (string, error) { return cwd, nil },
		Home:          func() (string, error) { return h.home, nil },
		Now:           func() time.Time { return fixedNow },
		Discover:      h.discover,
		Prices:        h.prices,
		Quality:       h.quality,
	}
	if h.adapter != nil {
		app.Harnesses = func(_ string, opts agent.Options) (agent.Adapter, error) {
			h.opts = opts
			return h.adapter, nil
		}
	}
	app.Preview = h.preview
	app.Interview = h.interview
	app.Land = h.land
	app.Ask = h.ask
	app.PublishProvider = h.publishProvider
	root := cli.New(app)
	root.SetArgs(args)
	return root.Execute()
}

func (h *harness) mustRun(args ...string) string {
	h.t.Helper()
	require.NoError(h.t, h.run(args...))
	return h.out.String()
}

func (h *harness) path(parts ...string) string {
	return filepath.Join(append([]string{h.dir}, parts...)...)
}

// homePath resolves a path under the injected home directory.
func (h *harness) homePath(parts ...string) string {
	return filepath.Join(append([]string{h.home}, parts...)...)
}

func TestVersionFlag(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	out := h.mustRun("--version")
	assert.Contains(t, out, "good-vibes version 0.1.0")
}

func TestInitCreatesProject(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	out := h.mustRun("init", "--harness", "claude")

	assert.Contains(t, out, "created  good-vibes.toml")
	assert.Contains(t, out, "created  rumdl.toml")
	assert.Contains(t, out, "created  REVIEW.md")
	assert.Contains(t, out, "created  AGENTS.md")
	assert.Contains(t, out, "created  .agents/skills/gv-propose/SKILL.md")
	assert.Contains(t, out, "created  .agents/skills/gv-configure/SKILL.md")
	assert.Contains(t, out, "created  .agents/skills/gv-adopt/SKILL.md")
	assert.Contains(t, out, "linked   .claude/skills/gv-propose")
	assert.Contains(t, out, "linked   .claude/skills/gv-configure")
	assert.Contains(t, out, "linked   .claude/skills/gv-adopt")
	assert.Contains(t, out, "Optional: good-vibes hooks print")
	assert.FileExists(t, h.path("good-vibes.toml"))
	assert.FileExists(t, h.path("rumdl.toml"))
	assert.FileExists(t, h.path("REVIEW.md"))
	review, err := os.ReadFile(h.path("REVIEW.md"))
	require.NoError(t, err)
	assert.Contains(t, string(review), "## What counts as severe here")
	assert.Contains(t, string(review), "## What to skip")
	assert.Contains(t, string(review), "## What to always check")
	assert.FileExists(t, h.path("AGENTS.md"))
	agents, err := os.ReadFile(h.path("AGENTS.md"))
	require.NoError(t, err)
	assert.Contains(t, string(agents), "# Agents\n\n<!-- good-vibes:begin -->")
	assert.Contains(t, string(agents), "## good-vibes")
	assert.Contains(t, string(agents), "### The Flow")
	assert.Contains(t, string(agents), "`README.md`, `ARCHITECTURE.md`, and `GLOSSARY.md`")
	assert.NotContains(t, string(agents), "gv-configure", "configure is a utility skill, not a lifecycle step")
	assert.FileExists(t, h.path(".agents/skills/gv-docs/SKILL.md"))
	assert.FileExists(t, h.path(".agents/skills/gv-configure/SKILL.md"))
	assert.FileExists(t, h.path(".agents/skills/gv-adopt/SKILL.md"))
	assert.FileExists(t, h.path(".agents/skills/gv-analyze/SKILL.md"))
	assert.NoDirExists(t, h.path(".agents/skills/propose"), "skills carry the gv- prefix")
	propose, err := os.ReadFile(h.path(".agents/skills/gv-propose/SKILL.md"))
	require.NoError(t, err)
	assert.Contains(t, string(propose), "name: gv-propose")
	assert.NoDirExists(t, h.path("changes/archive"))
	assert.FileExists(t, h.path("docs/runbooks/.gitkeep"))

	architecture, err := os.ReadFile(h.path("ARCHITECTURE.md"))
	require.NoError(t, err)
	assert.Contains(t, string(architecture), "type: architecture")
	assert.Contains(t, string(architecture), "## Overview")
	glossary, err := os.ReadFile(h.path("GLOSSARY.md"))
	require.NoError(t, err)
	assert.Contains(t, string(glossary), "type: glossary")
	assert.Contains(t, h.mustRun("docs", "lint", "--all"), "ok")

	ignore, err := os.ReadFile(h.path(".gitignore"))
	require.NoError(t, err)
	assert.Contains(t, string(ignore), ".good-vibes/")
	assert.Contains(t, string(ignore), "good-vibes.local.toml")
	assert.Contains(t, string(ignore), ".rumdl_cache/")

	target, err := os.Readlink(h.path(".claude/skills/gv-propose"))
	require.NoError(t, err)
	assert.Equal(t, filepath.Join("..", "..", ".agents", "skills", "gv-propose"), target)

	target, err = os.Readlink(h.path(".claude/skills/gv-configure"))
	require.NoError(t, err)
	assert.Equal(t, filepath.Join("..", "..", ".agents", "skills", "gv-configure"), target)

	target, err = os.Readlink(h.path(".claude/skills/gv-adopt"))
	require.NoError(t, err)
	assert.Equal(t, filepath.Join("..", "..", ".agents", "skills", "gv-adopt"), target)
}

func TestInitWritesMinVersionFloor(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.version = "v0.4.2"

	h.mustRun("init")

	content, err := os.ReadFile(h.path("good-vibes.toml"))
	require.NoError(t, err)
	assert.Contains(t, string(content), `min_version = "0.4.0"`)
	assert.NotContains(t, string(content), `# min_version`)
}

func TestInitLeavesMinVersionCommentedForDevBuild(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.version = "dev"

	h.mustRun("init")

	content, err := os.ReadFile(h.path("good-vibes.toml"))
	require.NoError(t, err)
	assert.Contains(t, string(content), `# min_version = "0.1.0"`)
	assert.NotContains(t, string(content), "\nmin_version = ")
}

func TestInitForceRewritesMinVersion(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.version = "dev"
	h.mustRun("init")
	h.version = "v0.4.2"

	h.mustRun("init", "--force")

	content, err := os.ReadFile(h.path("good-vibes.toml"))
	require.NoError(t, err)
	assert.Contains(t, string(content), `min_version = "0.4.0"`)
}

func TestInitSkipsLinkWhenHarnessSkillsSymlinksAgentsSkills(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	require.NoError(t, os.MkdirAll(h.path(".agents", "skills"), 0o750))
	require.NoError(t, os.MkdirAll(h.path(".claude"), 0o750))
	if err := os.Symlink(filepath.Join("..", ".agents", "skills"), h.path(".claude", "skills")); err != nil {
		t.Skipf("symlinks unsupported: %v", err)
	}

	out := h.mustRun("init", "--harness", "claude", "--force")

	assert.Contains(t, out, "skipped  .claude/skills (links to .agents/skills)")
	assert.FileExists(t, h.path(".agents", "skills", "gv-propose", "SKILL.md"))
	assert.FileExists(t, h.path(".claude", "skills", "gv-propose", "SKILL.md"))

	info, err := os.Lstat(h.path(".agents", "skills", "gv-propose"))
	require.NoError(t, err)
	assert.True(t, info.IsDir(), ".agents/skills/gv-propose should remain a directory, not a symlink")
}

func TestInitSecondRunSkips(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")

	out := h.mustRun("init")
	assert.Contains(t, out, "skipped  good-vibes.toml (exists)")
	assert.Contains(t, out, "skipped  REVIEW.md (exists)")
	assert.Contains(t, out, "skipped  ARCHITECTURE.md (exists)")
	assert.Contains(t, out, "skipped  GLOSSARY.md (exists)")
	assert.Contains(t, out, "unchanged AGENTS.md")
}

func TestInitKeepsEditedReviewFile(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	require.NoError(t, fsx.WriteFile(h.path("REVIEW.md"), []byte("hand edited\n")))

	out := h.mustRun("init")

	assert.Contains(t, out, "skipped  REVIEW.md (exists)")
	content, err := os.ReadFile(h.path("REVIEW.md"))
	require.NoError(t, err)
	assert.Equal(t, "hand edited\n", string(content))
}

func TestInitKeepsEditedHighLevelDocs(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	require.NoError(t, fsx.WriteFile(h.path("GLOSSARY.md"), []byte("hand edited\n")))

	out := h.mustRun("init")

	assert.Contains(t, out, "skipped  GLOSSARY.md (exists)")
	content, err := os.ReadFile(h.path("GLOSSARY.md"))
	require.NoError(t, err)
	assert.Equal(t, "hand edited\n", string(content))
}

func TestInitWritesConfiguredHighLevelDocs(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	require.NoError(t, fsx.WriteFile(h.path("good-vibes.toml"), []byte(`
[docs.high_level.architecture]
path = "DESIGN.md"

[docs.high_level.glossary]
path = ""
`)))

	out := h.mustRun("init")

	assert.Contains(t, out, "created  DESIGN.md")
	assert.FileExists(t, h.path("DESIGN.md"))
	assert.NoFileExists(t, h.path("ARCHITECTURE.md"))
	assert.NoFileExists(t, h.path("GLOSSARY.md"))
}

func TestInitKeepsGitignore(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	require.NoError(t, fsx.WriteFile(h.path(".gitignore"), []byte("/dist/\n")))

	out := h.mustRun("init")

	assert.Contains(t, out, "updated  .gitignore")
	content, err := os.ReadFile(h.path(".gitignore"))
	require.NoError(t, err)
	assert.Contains(t, string(content), "/dist/")
	assert.Contains(t, string(content), ".good-vibes/")

	out = h.mustRun("init")
	assert.Contains(t, out, "unchanged .gitignore")
	content, err = os.ReadFile(h.path(".gitignore"))
	require.NoError(t, err)
	assert.Equal(t, 1, strings.Count(string(content), ".good-vibes/"))
}

func TestInitAppendsToExistingAgentsFile(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	require.NoError(t, fsx.WriteFile(h.path("AGENTS.md"), []byte("hand edited\n")))

	out := h.mustRun("init")

	assert.Contains(t, out, "updated  AGENTS.md")
	content, err := os.ReadFile(h.path("AGENTS.md"))
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(string(content), "hand edited\n"))
	assert.Equal(t, 1, strings.Count(string(content), "<!-- good-vibes:begin -->"))
	assert.Contains(t, string(content), "## good-vibes")
	assert.Contains(t, string(content), "### The Flow")
}

func TestInitForceKeepsAgentsTextOutsideBlock(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	require.NoError(t, fsx.WriteFile(h.path("AGENTS.md"), []byte(
		"# Hand edited\n\n<!-- good-vibes:begin -->\nOUTDATED BLOCK\n<!-- good-vibes:end -->\n",
	)))

	out := h.mustRun("init", "--force")

	assert.Contains(t, out, "updated  AGENTS.md")
	content, err := os.ReadFile(h.path("AGENTS.md"))
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(string(content), "# Hand edited\n\n"))
	assert.NotContains(t, string(content), "OUTDATED BLOCK")
	assert.Equal(t, 1, strings.Count(string(content), "<!-- good-vibes:begin -->"))
	assert.Contains(t, string(content), "## good-vibes")
	assert.Contains(t, string(content), "### The Flow")
	assert.NotContains(t, string(content), "Agent instructions")
}

func TestInitKeepsOneAgentsBlock(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")

	h.mustRun("init")

	content, err := os.ReadFile(h.path("AGENTS.md"))
	require.NoError(t, err)
	assert.Equal(t, 1, strings.Count(string(content), "<!-- good-vibes:begin -->"))
	assert.Equal(t, 1, strings.Count(string(content), "<!-- good-vibes:end -->"))
	assert.Contains(t, string(content), "## good-vibes")
	assert.Contains(t, string(content), "### The Flow")
}

func TestInitWrapsLegacyAgentsFile(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	legacy, err := templates.Render(templates.TemplateAgents, templates.Data{})
	require.NoError(t, err)
	require.NoError(t, fsx.WriteFile(h.path("AGENTS.md"), legacy))

	out := h.mustRun("init")

	assert.Contains(t, out, "updated  AGENTS.md")
	content, err := os.ReadFile(h.path("AGENTS.md"))
	require.NoError(t, err)
	assert.Equal(t, 1, strings.Count(string(content), "<!-- good-vibes:begin -->"))
	assert.Contains(t, string(content), "## good-vibes")
	assert.Contains(t, string(content), "### The Flow")
}

func TestInitRejectsBrokenAgentsBlock(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	require.NoError(t, fsx.WriteFile(h.path("AGENTS.md"), []byte("<!-- good-vibes:begin -->\ntext\n")))

	err := h.run("init")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "incomplete good-vibes block")
}

func TestInitRejectsUnknownHarness(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	err := h.run("init", "--harness", "jules")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unsupported harness")
}

func TestInitSiteMkdocs(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	out := h.mustRun("init", "--site", "mkdocs")

	assert.Contains(t, out, "created  mkdocs.yml")
	assert.Contains(t, out, "created  .github/workflows/docs.yml")
	assert.FileExists(t, h.path("mkdocs.yml"))

	config, err := os.ReadFile(h.path("mkdocs.yml"))
	require.NoError(t, err)
	assert.Contains(t, string(config), "docs_dir: docs")

	workflow, err := os.ReadFile(h.path(".github/workflows/docs.yml"))
	require.NoError(t, err)
	assert.Contains(t, string(workflow), "${{ steps.deployment.outputs.page_url }}")

	ignore, err := os.ReadFile(h.path(".gitignore"))
	require.NoError(t, err)
	assert.Contains(t, string(ignore), "site/")
}

func TestInitSiteHugo(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	out := h.mustRun("init", "--site", "hugo")

	assert.Contains(t, out, "created  hugo.toml")
	assert.Contains(t, out, "created  layouts/index.html")
	assert.Contains(t, out, "created  static/style.css")
	assert.FileExists(t, h.path(".github/workflows/docs.yml"))

	config, err := os.ReadFile(h.path("hugo.toml"))
	require.NoError(t, err)
	assert.Contains(t, string(config), filepath.Base(h.dir))
	assert.Contains(t, string(config), `contentDir = "docs"`)

	ignore, err := os.ReadFile(h.path(".gitignore"))
	require.NoError(t, err)
	assert.Contains(t, string(ignore), "public/")
	assert.Contains(t, string(ignore), ".hugo_build.lock")
}

func TestInitRejectsUnknownSite(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	err := h.run("init", "--site", "sphinx")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unknown site")
	assert.NoFileExists(t, h.path("good-vibes.toml"))
}

func TestInitSiteKeepsExistingConfig(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	require.NoError(t, fsx.WriteFile(h.path("mkdocs.yml"), []byte("hand edited\n")))

	out := h.mustRun("init", "--site", "mkdocs")

	assert.Contains(t, out, "skipped  mkdocs.yml (exists)")
	content, err := os.ReadFile(h.path("mkdocs.yml"))
	require.NoError(t, err)
	assert.Equal(t, "hand edited\n", string(content))
}

func TestPropose(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")

	out := h.mustRun("propose", "rate-limit-api")

	assert.Contains(t, out, "created changes/rate-limit-api/proposal.md")
	proposal, err := change.LoadProposal(h.path("changes/rate-limit-api/proposal.md"))
	require.NoError(t, err)
	assert.Equal(t, "Rate Limit Api", markdown.Title(proposal.Body))
	assert.Equal(t, "2026-10-28", proposal.Meta.Created)
	assert.Equal(t, change.StatusProposed, proposal.Meta.Status)
}

func TestProposeTitleAndDuplicate(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.mustRun("propose", "rate-limit-api", "--title", "Rate limit the API")

	proposal, err := change.LoadProposal(h.path("changes/rate-limit-api/proposal.md"))
	require.NoError(t, err)
	assert.Equal(t, "Rate limit the API", markdown.Title(proposal.Body))

	err = h.run("propose", "rate-limit-api")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "already exists")
}

// answerProposal fills every guided question through the injected form.
func answerProposal(h *harness, asked *[]string) {
	h.interview = func(_ context.Context, opts tui.QuestionOptions) (*tui.Answer, error) {
		*asked = append(*asked, opts.Question.ID)
		if opts.Question.Pick == interview.PickAmends {
			return &tui.Answer{Outcome: tui.AnswerSaved, Text: "architecture"}, nil
		}
		return &tui.Answer{Outcome: tui.AnswerSaved, Text: "Answer for " + opts.Question.ID}, nil
	}
}

// answerDesign fills every guided design question through the injected form.
func answerDesign(h *harness, asked *[]string) {
	h.interview = func(_ context.Context, opts tui.QuestionOptions) (*tui.Answer, error) {
		*asked = append(*asked, opts.Question.ID)
		return &tui.Answer{Outcome: tui.AnswerSaved, Text: "Answer for " + opts.Question.ID}, nil
	}
}

func TestProposeGuidedAnswers(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	var asked []string
	answerProposal(h, &asked)

	out := h.mustRun("propose", "rate-limit-api")

	assert.Contains(t, out, "created changes/rate-limit-api/proposal.md")
	assert.Contains(t, out, "Next: good-vibes check rate-limit-api")
	assert.Contains(t, out, "consult rate-limit-api --critique")
	assert.Contains(t, out, "accept rate-limit-api --by <names>")
	assert.Equal(t, []string{
		"context", "why-now", "goals", "non-goals", "direction", "amends",
	}, asked, "a repo with no areas and no other changes asks only the text questions and amends")

	proposal, err := change.LoadProposal(h.path("changes/rate-limit-api/proposal.md"))
	require.NoError(t, err)
	assert.Empty(t, proposal.UnfilledSections())
	assert.Equal(t, []string{"architecture"}, proposal.Meta.Amends)
	assert.Contains(t, proposal.Body, "## Context\n\nAnswer for context")
	assert.Contains(t, proposal.Body, "**Why now:** Answer for why-now")
	assert.Contains(t, h.mustRun("check", "rate-limit-api"), "ok")
}

func TestProposeNoPromptSkipsQuestions(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	var asked []string
	answerProposal(h, &asked)

	out := h.mustRun("propose", "rate-limit-api", "--no-prompt")

	assert.Contains(t, out, "created changes/rate-limit-api/proposal.md")
	assert.Empty(t, asked, "--no-prompt leaves the questions to the caller")
	assert.Contains(t, out, "Next: fill it in (good-vibes guide propose)")
	assert.NotContains(t, out, "consult --critique")
}

func TestProposeResumeGuided(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.mustRun("propose", "rate-limit-api")

	content, err := os.ReadFile(h.path("changes/rate-limit-api/proposal.md"))
	require.NoError(t, err)
	document, err := interview.Fill(string(content), interview.ProposalQuestions(lens.New())[0], "It hurts.")
	require.NoError(t, err)
	require.NoError(t, fsx.WriteFile(
		h.path("changes/rate-limit-api/proposal.md"),
		[]byte(document),
	))

	var asked []string
	answerProposal(h, &asked)

	out := h.mustRun("propose", "rate-limit-api")

	assert.Contains(t, out, "resumed changes/rate-limit-api/proposal.md")
	assert.NotContains(t, asked, "context", "the answered question is not asked again")
	assert.Contains(t, asked, "direction")
	proposal, err := change.LoadProposal(h.path("changes/rate-limit-api/proposal.md"))
	require.NoError(t, err)
	assert.Empty(t, proposal.UnfilledSections())
}

func TestProposeAcceptedChangeErrorsInEveryMode(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.mustRun("propose", "rate-limit-api")
	fillProposal(t, h, "rate-limit-api")
	h.mustRun("accept", "rate-limit-api", "--by", "adam")

	var asked []string
	answerProposal(h, &asked)

	err := h.run("propose", "rate-limit-api")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "already exists")
	assert.Empty(t, asked, "an accepted change is never reopened")

	err = h.run("propose", "rate-limit-api", "--no-prompt")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "already exists")
}

func TestProposeDependsOn(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.mustRun("propose", "a")
	h.mustRun("propose", "b")

	h.mustRun("propose", "c", "--depends-on", "a,b")

	proposal, err := change.LoadProposal(h.path("changes/c/proposal.md"))
	require.NoError(t, err)
	assert.Equal(t, []string{"a", "b"}, proposal.Meta.DependsOn)

	content, err := os.ReadFile(h.path("changes/c/proposal.md"))
	require.NoError(t, err)
	assert.Contains(t, string(content), "depends_on: [a, b]")

	fillProposal(t, h, "c")
	assert.Contains(t, h.mustRun("check", "c"), "ok")

	err = h.run("propose", "d", "--depends-on", "Bad_Slug")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "--depends-on")
}

func TestProposeWithoutDependsOnOmitsKey(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.mustRun("propose", "rate-limit-api")

	content, err := os.ReadFile(h.path("changes/rate-limit-api/proposal.md"))
	require.NoError(t, err)
	assert.NotContains(t, string(content), "depends_on")
}

func TestProposeAmends(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")

	h.mustRun("propose", "guarded", "--amends", "architecture,glossary", "--amends", "architecture")

	proposal, err := change.LoadProposal(h.path("changes/guarded/proposal.md"))
	require.NoError(t, err)
	assert.Equal(t, []string{"architecture", "glossary"}, proposal.Meta.Amends)

	content, err := os.ReadFile(h.path("changes/guarded/proposal.md"))
	require.NoError(t, err)
	assert.Contains(t, string(content), "amends: [architecture, glossary]")

	fillProposal(t, h, "guarded")
	assert.Contains(t, h.mustRun("check", "guarded"), "ok")
}

func TestProposeWithoutAmendsOmitsKey(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.mustRun("propose", "rate-limit-api")

	content, err := os.ReadFile(h.path("changes/rate-limit-api/proposal.md"))
	require.NoError(t, err)
	assert.NotContains(t, string(content), "amends")
}

func TestProposeAreaAndReplaces(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")

	h.mustRun("propose", "area-rename",
		"--area", "docs", "--replaces", "old-one,old-two", "--replaces", "old-one")

	proposal, err := change.LoadProposal(h.path("changes/area-rename/proposal.md"))
	require.NoError(t, err)
	assert.Equal(t, "docs", proposal.Meta.Area)
	assert.Equal(t, []string{"old-one", "old-two"}, proposal.Meta.Replaces)

	content, err := os.ReadFile(h.path("changes/area-rename/proposal.md"))
	require.NoError(t, err)
	assert.Contains(t, string(content), "area: docs")
	assert.Contains(t, string(content), "replaces: [old-one, old-two]")

	err = h.run("propose", "bad-area", "--area", "Bad_Area")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "--area")

	err = h.run("propose", "bad-replaces", "--replaces", "Bad_Slug")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "--replaces")
}

func TestProposeWithoutAreaOrReplacesOmitsKeys(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.mustRun("propose", "rate-limit-api")

	content, err := os.ReadFile(h.path("changes/rate-limit-api/proposal.md"))
	require.NoError(t, err)
	assert.NotContains(t, string(content), "area:")
	assert.NotContains(t, string(content), "replaces:")
}

func TestProposeBreaking(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")

	note := "Rename [review] to [reviews]: edit good-vibes.toml, or run good-vibes update."
	h.mustRun("propose", "review-rename", "--breaking", note)

	proposal, err := change.LoadProposal(h.path("changes/review-rename/proposal.md"))
	require.NoError(t, err)
	assert.Equal(t, note, proposal.Meta.Breaking)

	content, err := os.ReadFile(h.path("changes/review-rename/proposal.md"))
	require.NoError(t, err)
	assert.Contains(t, string(content), "breaking:")

	// A note with a colon must stay one YAML string when the scaffold writes it.
	assert.Contains(t, string(content), "Rename [review] to [reviews]")
}

func TestProposeWithoutBreakingOmitsKey(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.mustRun("propose", "rate-limit-api")

	content, err := os.ReadFile(h.path("changes/rate-limit-api/proposal.md"))
	require.NoError(t, err)
	assert.NotContains(t, string(content), "breaking")
}

func TestProposePrintsDeclaredAreas(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	writeTestFile(t, h.path("good-vibes.toml"),
		"[docs.areas.herdr]\nsummary = \"The Herdr app and its core.\"\n"+
			"[docs.areas.runs]\nsummary = \"Orchestrated runs and their worktrees.\"\n")

	out := h.mustRun("propose", "rate-limit-api")

	assert.Contains(t, out, "areas:")
	assert.Contains(t, out, "herdr")
	assert.Contains(t, out, "The Herdr app and its core.")
	assert.Contains(t, out, "runs")
	assert.Contains(t, out, "Orchestrated runs and their worktrees.")
}

func TestProposeAreaListOnlyWhenUndeclared(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	writeTestFile(t, h.path("good-vibes.toml"),
		"[docs.areas.herdr]\nsummary = \"The Herdr app and its core.\"\n"+
			"[docs.areas.runs]\nsummary = \"Orchestrated runs and their worktrees.\"\n")

	declared := h.mustRun("propose", "declared", "--area", "herdr")
	assert.NotContains(t, declared, "areas:")
	assert.NotContains(t, declared, "The Herdr app and its core.")

	undeclared := h.mustRun("propose", "undeclared", "--area", "nope")
	assert.Contains(t, undeclared, "areas:")
	assert.Contains(t, undeclared, "The Herdr app and its core.")
}

func TestProposeWithoutAreasPrintsNoList(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")

	out := h.mustRun("propose", "rate-limit-api")

	assert.NotContains(t, out, "areas:")
}

func TestProposeTickets(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")

	h.mustRun("propose", "billing-export",
		"--ticket", "jira:PLAT-123,linear:ENG-1", "--ticket", "jira:PLAT-123")

	proposal, err := change.LoadProposal(h.path("changes/billing-export/proposal.md"))
	require.NoError(t, err)
	assert.Equal(t, []string{"jira:PLAT-123", "linear:ENG-1"}, proposal.Meta.Tickets)

	content, err := os.ReadFile(h.path("changes/billing-export/proposal.md"))
	require.NoError(t, err)
	assert.Contains(t, string(content), "tickets: [jira:PLAT-123, linear:ENG-1]")

	out := h.mustRun("status", "billing-export")
	assert.Contains(t, out, "ticket: jira:PLAT-123")
	assert.Contains(t, out, "ticket: linear:ENG-1")

	// Configure a fetch for both systems so the links are not warnings.
	require.NoError(t, fsx.WriteFile(h.path("good-vibes.toml"), []byte(`
[tickets.jira]
fetch = ["echo", "{key}"]

[tickets.linear]
fetch = ["echo", "{key}"]
`)))
	fillProposal(t, h, "billing-export")
	assert.Contains(t, h.mustRun("check", "billing-export"), "ok")

	err = h.run("propose", "bad-ticket", "--ticket", "nope")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "--ticket")
}

func TestProposeWithoutTicketOmitsKey(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.mustRun("propose", "rate-limit-api")

	content, err := os.ReadFile(h.path("changes/rate-limit-api/proposal.md"))
	require.NoError(t, err)
	assert.NotContains(t, string(content), "tickets")
}

func TestTicketAddAndRemove(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.mustRun("propose", "billing-export")

	out := h.mustRun("ticket", "billing-export",
		"--add", "jira:PLAT-123,linear:ENG-1", "--add", "jira:PLAT-123")
	assert.Contains(t, out, "jira:PLAT-123")
	assert.Contains(t, out, "linear:ENG-1")

	proposal, err := change.LoadProposal(h.path("changes/billing-export/proposal.md"))
	require.NoError(t, err)
	assert.Equal(t, []string{"jira:PLAT-123", "linear:ENG-1"}, proposal.Meta.Tickets)

	// Adding a linked ticket is a no-op that keeps the list order.
	h.mustRun("ticket", "billing-export", "--add", "jira:PLAT-123")
	proposal, err = change.LoadProposal(h.path("changes/billing-export/proposal.md"))
	require.NoError(t, err)
	assert.Equal(t, []string{"jira:PLAT-123", "linear:ENG-1"}, proposal.Meta.Tickets)

	out = h.mustRun("ticket", "billing-export")
	assert.Contains(t, out, "## jira:PLAT-123")
	assert.Contains(t, out, "## linear:ENG-1")
	assert.Contains(t, out, "fetch failed:", "an unconfigured system prints in place")

	// A remove and an add in one run apply the remove first.
	h.mustRun("ticket", "billing-export",
		"--remove", "linear:ENG-1", "--add", "linear:ENG-1")
	proposal, err = change.LoadProposal(h.path("changes/billing-export/proposal.md"))
	require.NoError(t, err)
	assert.Equal(t, []string{"jira:PLAT-123", "linear:ENG-1"}, proposal.Meta.Tickets)

	err = h.run("ticket", "billing-export", "--add", "nope")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "--add")

	err = h.run("ticket", "billing-export", "--remove", "linear:ENG-2")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "--remove")

	proposal, err = change.LoadProposal(h.path("changes/billing-export/proposal.md"))
	require.NoError(t, err)
	assert.Equal(t, []string{"jira:PLAT-123", "linear:ENG-1"}, proposal.Meta.Tickets,
		"a failed edit must not write the list")

	// Removing the last link drops the key from the front matter.
	h.mustRun("ticket", "billing-export", "--remove", "jira:PLAT-123,linear:ENG-1")
	content, err := os.ReadFile(h.path("changes/billing-export/proposal.md"))
	require.NoError(t, err)
	assert.NotContains(t, string(content), "tickets")
}

func TestTicketFetchesContext(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	require.NoError(t, fsx.WriteFile(h.path("good-vibes.toml"), []byte(`
[tickets.fake]
fetch = ["echo", "body for {key}"]
url = "https://example.test/{key}"
`)))
	h.mustRun("propose", "billing-export", "--ticket", "fake:A-1,ghost:B-2")

	out := h.mustRun("ticket", "billing-export")
	assert.Contains(t, out, "data from external systems")
	assert.Contains(t, out, "## fake:A-1")
	assert.Contains(t, out, "https://example.test/A-1")
	assert.Contains(t, out, "body for A-1")
	assert.Contains(t, out, "## ghost:B-2")
	assert.Contains(t, out, "fetch failed:")
	assert.Contains(t, out, "not configured")

	// A failed fetch leaves the exit code at 0, so a skill can run the command.
	require.NoError(t, h.run("ticket", "billing-export"))

	// Status shows the configured URL and never fetches.
	status := h.mustRun("status", "billing-export")
	assert.Contains(t, status, "ticket: fake:A-1 (https://example.test/A-1)")
	assert.Contains(t, status, "ticket: ghost:B-2")

	h.mustRun("propose", "no-tickets")
	assert.Empty(t, h.mustRun("ticket", "no-tickets"), "no tickets prints nothing")
}

func TestProposeRejectsBadSlug(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")

	err := h.run("propose", "1-bad_slug")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "slug")
}

func TestAccept(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.mustRun("propose", "rate-limit-api")
	fillProposal(t, h, "rate-limit-api")

	out := h.mustRun("accept", "rate-limit-api", "--by", "adam,sam", "--in", "https://github.com/o/r/pull/3")
	assert.Contains(t, out, "accepted rate-limit-api by adam, sam")

	proposal, err := change.LoadProposal(h.path("changes/rate-limit-api/proposal.md"))
	require.NoError(t, err)
	assert.Equal(t, change.StatusAccepted, proposal.Meta.Status)
	assert.Equal(t, []string{"adam", "sam"}, proposal.Meta.AcceptedBy)
	assert.Equal(t, "https://github.com/o/r/pull/3", proposal.Meta.AcceptedIn)
	assert.Empty(t, proposal.Meta.AcceptanceProblems())
}

func TestAcceptWithoutLink(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.mustRun("propose", "rate-limit-api")
	fillProposal(t, h, "rate-limit-api")

	out := h.mustRun("accept", "rate-limit-api", "--by", "adam")
	assert.Equal(t, "accepted rate-limit-api by adam\n", out)

	proposal, err := change.LoadProposal(h.path("changes/rate-limit-api/proposal.md"))
	require.NoError(t, err)
	assert.Equal(t, change.StatusAccepted, proposal.Meta.Status)
	assert.Equal(t, []string{"adam"}, proposal.Meta.AcceptedBy)
	assert.Empty(t, proposal.Meta.AcceptedIn)
	assert.Empty(t, proposal.Meta.AcceptanceProblems())
}

func TestAcceptRequiresBy(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.mustRun("propose", "rate-limit-api")
	fillProposal(t, h, "rate-limit-api")

	err := h.run("accept", "rate-limit-api", "--in", "https://example.com/pr/1")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "--by")

	err = h.run("accept", "rate-limit-api", "--by", "adam", "--in", "pull/1")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "http(s) URL")
}

func TestAcceptRefusesUnfilledProposal(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.mustRun("propose", "rate-limit-api")

	err := h.run("accept", "rate-limit-api", "--by", "adam")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "changes/rate-limit-api/proposal.md is not filled in:")
	assert.Contains(t, err.Error(), docshape.Context)
	assert.Contains(t, err.Error(), docshape.Goals)
	assert.Contains(t, err.Error(), docshape.Decision)

	proposal, err := change.LoadProposal(h.path("changes/rate-limit-api/proposal.md"))
	require.NoError(t, err)
	assert.Equal(t, change.StatusProposed, proposal.Meta.Status, "a refusal writes nothing")

	fillProposal(t, h, "rate-limit-api")
	assert.Contains(t, h.mustRun("accept", "rate-limit-api", "--by", "adam"), "accepted rate-limit-api by adam")
}

func TestAcceptRefusesUnfilledProposalLens(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	require.NoError(t, fsx.WriteFile(h.path("lenses/proposal.md"), []byte("Name who can break this.\n")))
	require.NoError(t, fsx.WriteFile(h.path("good-vibes.toml"), []byte(`
[lenses.alpha]
title = "Alpha proposal"
guidance = "lenses/proposal.md"
stages = ["proposal"]
`)))
	h.mustRun("propose", "rate-limit-api")

	proposal, err := change.LoadProposal(h.path("changes/rate-limit-api/proposal.md"))
	require.NoError(t, err)
	proposal.Body = fillSections(proposal.Body, docshape.ProposalSections())
	require.NoError(t, proposal.Save())

	err = h.run("accept", "rate-limit-api", "--by", "adam")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "Alpha proposal")

	fillProposal(t, h, "rate-limit-api")
	assert.Contains(t, h.mustRun("accept", "rate-limit-api", "--by", "adam"), "accepted rate-limit-api")
}

func TestDesignScaffoldAndConfirm(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.mustRun("propose", "rate-limit-api")
	fillProposal(t, h, "rate-limit-api")

	out := h.mustRun("design", "rate-limit-api")
	assert.Contains(t, out, "created changes/rate-limit-api/design.md")

	proposal, err := change.LoadProposal(h.path("changes/rate-limit-api/proposal.md"))
	require.NoError(t, err)
	assert.Equal(t, change.StatusProposed, proposal.Meta.Status, "scaffolding must not advance status")

	fillDesign(t, h, "rate-limit-api")
	out = h.mustRun("design", "rate-limit-api")
	assert.Contains(t, out, "rate-limit-api is designed")

	proposal, err = change.LoadProposal(h.path("changes/rate-limit-api/proposal.md"))
	require.NoError(t, err)
	assert.Equal(t, change.StatusDesigned, proposal.Meta.Status)

	out = h.mustRun("design", "rate-limit-api")
	assert.Contains(t, out, "already designed")
}

func TestDesignPrintsSuggestedReviewPlan(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.mustRun("propose", "rate-limit-api")
	fillProposal(t, h, "rate-limit-api")
	h.mustRun("design", "rate-limit-api")
	require.NoError(t, fsx.WriteFile(h.path("changes/rate-limit-api/design.md"), []byte(`# Design: Rate limit the API

## Context

C.

## Approach

A.

## Verification

V.

## Risks

R.

## TODO

### Phase 1: Storage

Complexity: high (subtle state)

Risk: high (auth migration)

- [ ] Add the store
`)))

	out := h.mustRun("design", "rate-limit-api")
	assert.Contains(t, out, "suggested review plan:")
	assert.Contains(t, out,
		"Storage · review per task · suggested · risk high, complexity high")
}

func TestDesignConfirmRefusesUnfilledDesign(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.mustRun("propose", "rate-limit-api")
	fillProposal(t, h, "rate-limit-api")
	h.mustRun("design", "rate-limit-api")

	err := h.run("design", "rate-limit-api")
	require.Error(t, err)
	assert.Equal(t,
		"changes/rate-limit-api/design.md is not filled in: "+
			"Key decisions, Context, Approach, Verification, Risks; TODO still holds the starter phase",
		err.Error())

	proposal, err := change.LoadProposal(h.path("changes/rate-limit-api/proposal.md"))
	require.NoError(t, err)
	assert.Equal(t, change.StatusProposed, proposal.Meta.Status, "a refusal leaves the status alone")

	fillDesign(t, h, "rate-limit-api")
	assert.Contains(t, h.mustRun("design", "rate-limit-api"), "rate-limit-api is designed")
}

func TestDesignConfirmRefusesUnfilledDesignLens(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	require.NoError(t, fsx.WriteFile(h.path("lenses/design.md"), []byte("Check the blast radius.\n")))
	require.NoError(t, fsx.WriteFile(h.path("good-vibes.toml"), []byte(`
[lenses.alpha]
title = "Alpha design"
guidance = "lenses/design.md"
stages = ["design"]
`)))
	h.mustRun("propose", "rate-limit-api")
	fillProposal(t, h, "rate-limit-api")
	h.mustRun("design", "rate-limit-api")

	design := strings.Join([]string{
		"# Design: Rate limit the API",
		"",
		"## Context",
		"",
		"C.",
		"",
		"## Approach",
		"",
		"A.",
		"",
		"## Verification",
		"",
		"V.",
		"",
		"## Risks",
		"",
		"R.",
		"",
		"## Alpha design",
		"",
		"<!-- Check the blast radius. -->",
		"",
		"## TODO",
		"",
		"### Phase 1: Storage",
		"",
		"- [ ] Add the store",
		"",
	}, "\n")
	require.NoError(t, fsx.WriteFile(h.path("changes/rate-limit-api/design.md"), []byte(design)))

	err := h.run("design", "rate-limit-api")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "Alpha design")
}

func TestDesignGuidedAnswersKeyDecisions(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.mustRun("propose", "rate-limit-api")
	fillProposal(t, h, "rate-limit-api")
	var asked []string
	answerDesign(h, &asked)

	out := h.mustRun("design", "rate-limit-api")

	assert.Contains(t, out, "created changes/rate-limit-api/design.md")
	assert.Contains(t, out, "Next: fill the remaining design sections")
	assert.Equal(t, []string{"approach", "touches", "done-when"}, asked)

	design, err := change.LoadDesign(h.path("changes/rate-limit-api/design.md"))
	require.NoError(t, err)
	assert.Contains(t, design.Body, "**Approach:** Answer for approach")
	assert.Contains(t, design.Body, "**Touches:** Answer for touches")
	assert.Contains(t, design.Body, "**Done when:** Answer for done-when")
	assert.NotContains(t, design.Body, "What approach did you choose")

	proposal, err := change.LoadProposal(h.path("changes/rate-limit-api/proposal.md"))
	require.NoError(t, err)
	assert.Equal(t, change.StatusProposed, proposal.Meta.Status, "scaffolding must not advance status")
}

func TestDesignNoPromptSkipsKeyDecisions(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("propose", "rate-limit-api")
	fillProposal(t, h, "rate-limit-api")
	var asked []string
	answerDesign(h, &asked)

	out := h.mustRun("design", "rate-limit-api", "--no-prompt")

	assert.Contains(t, out, "created changes/rate-limit-api/design.md")
	assert.Empty(t, asked, "--no-prompt leaves the questions to the caller")
	assert.Contains(t, out, "Next: fill it in (good-vibes guide design)")
}

func TestDesignAsksPendingKeyDecisionsBeforeValidation(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.mustRun("propose", "rate-limit-api")
	fillProposal(t, h, "rate-limit-api")
	h.mustRun("design", "rate-limit-api", "--no-prompt")

	design := strings.Join([]string{
		"# Design: Rate limit the API",
		"",
		"## Key decisions",
		"",
		"**Approach:** A token bucket per client.",
		"",
		"**Touches:** The middleware; the response shape stays.",
		"",
		"## Context",
		"",
		"C.",
		"",
		"## Approach",
		"",
		"A.",
		"",
		"## Verification",
		"",
		"V.",
		"",
		"## Risks",
		"",
		"R.",
		"",
		"## TODO",
		"",
		"### Phase 1: Storage",
		"",
		"- [ ] Add the store",
		"",
	}, "\n")
	require.NoError(t, fsx.WriteFile(h.path("changes/rate-limit-api/design.md"), []byte(design)))

	var asked []string
	answerDesign(h, &asked)

	out := h.mustRun("design", "rate-limit-api")

	assert.Equal(t, []string{"done-when"}, asked, "only the open label is asked")
	assert.Contains(t, out, "rate-limit-api is designed")
	designFile, err := os.ReadFile(h.path("changes/rate-limit-api/design.md"))
	require.NoError(t, err)
	assert.Contains(t, string(designFile), "**Done when:** Answer for done-when")
	assert.Contains(t, string(designFile), "**Approach:** A token bucket per client.")
}

func TestProposeAndDesignScaffoldLenses(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	require.NoError(t, fsx.WriteFile(h.path("lenses/proposal.md"), []byte("Name who can break this.\n")))
	require.NoError(t, fsx.WriteFile(h.path("lenses/both.md"), []byte("Check the blast radius.\n")))
	require.NoError(t, fsx.WriteFile(h.path("good-vibes.toml"), []byte(`
[lenses.zeta-proposal]
title = "Zeta proposal"
guidance = "lenses/proposal.md"
stages = ["proposal"]

[lenses.beta-design]
title = "Beta design"
guidance = "lenses/both.md"
stages = ["design"]

[lenses.alpha-both]
title = "Alpha both"
guidance = "lenses/both.md"
stages = ["proposal", "design"]
`)))

	h.mustRun("propose", "rate-limit-api")
	proposal, err := os.ReadFile(h.path("changes/rate-limit-api/proposal.md"))
	require.NoError(t, err)
	proposalText := string(proposal)
	assert.Contains(t, proposalText, "## Alpha both")
	assert.Contains(t, proposalText, "<!-- Check the blast radius. -->")
	assert.Contains(t, proposalText, "## Zeta proposal")
	assert.Less(t, strings.Index(proposalText, "## Alpha both"),
		strings.Index(proposalText, "## Zeta proposal"), "lenses keep name order")
	assert.NotContains(t, proposalText, "## Beta design", "a design lens stays out of the proposal")

	h.mustRun("design", "rate-limit-api")
	design, err := os.ReadFile(h.path("changes/rate-limit-api/design.md"))
	require.NoError(t, err)
	designText := string(design)
	assert.Contains(t, designText, "## Alpha both")
	assert.Contains(t, designText, "## Beta design")
	assert.NotContains(t, designText, "## Zeta proposal", "a proposal lens stays out of the design")
	assert.Less(t, strings.Index(designText, "## Alpha both"),
		strings.Index(designText, "## Beta design"), "lenses keep name order")
	assert.Less(t, strings.Index(designText, "## Beta design"),
		strings.Index(designText, "## TODO"), "the TODO stays last")

	fillChange(t, h, "rate-limit-api")
	assert.Contains(t, h.mustRun("design", "rate-limit-api"), "rate-limit-api is designed",
		"the lens sections leave the TODO grammar valid")
}

func TestDesignRejectsBadTodo(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.mustRun("propose", "rate-limit-api")
	h.mustRun("design", "rate-limit-api")
	design := "# Design\n\n## Context\n\n## Approach\n\n## Risks\n\n## TODO\n\n### Phase 1: One\n- [ ] task\n- [ ] Docs: none\n"
	require.NoError(t, fsx.WriteFile(h.path("changes/rate-limit-api/design.md"), []byte(design)))

	err := h.run("design", "rate-limit-api")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "needs a reason")
}

func TestDesignHonorsAcceptGate(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.mustRun("propose", "rate-limit-api")
	require.NoError(t, fsx.WriteFile(h.path("good-vibes.toml"), []byte("[flow]\nrequire_accept = true\n")))

	err := h.run("design", "rate-limit-api")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not accepted")

	fillProposal(t, h, "rate-limit-api")
	h.mustRun("accept", "rate-limit-api", "--by", "adam", "--in", "https://example.com/pr/1")
	h.mustRun("design", "rate-limit-api")
}

func TestStatus(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")

	out := h.mustRun("status")
	assert.Contains(t, out, "no active changes")

	h.mustRun("propose", "rate-limit-api")
	h.mustRun("design", "rate-limit-api")

	out = h.mustRun("status")
	assert.Contains(t, out, "SLUG")
	assert.Contains(t, out, "rate-limit-api")
	assert.Contains(t, out, "proposed")
	assert.Contains(t, out, "0/1")

	out = h.mustRun("status", "rate-limit-api")
	assert.Contains(t, out, "rate-limit-api: proposed")
	assert.Contains(t, out, "1 phases, 0/1 tasks done")
	assert.Contains(t, out, "next: Phase 1")
}

func TestStatusShowsWaitingChanges(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChangeNamed("a")
	h.designedChangeNamed("b", "--depends-on", "a")

	table := h.mustRun("status")
	assert.Contains(t, table, "designed (waiting)")

	out := h.mustRun("status", "b")
	assert.Contains(t, out, "b: designed")
	assert.Contains(t, out, "depends on: a (designed)")

	h.mustRun("done", "a", "--force")

	table = h.mustRun("status")
	assert.NotContains(t, table, "(waiting)")

	out = h.mustRun("status", "b")
	assert.Contains(t, out, "depends on: a (done)")
}

func TestStatusJSON(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.mustRun("propose", "rate-limit-api")
	h.mustRun("design", "rate-limit-api")

	type document struct {
		Version int    `json:"version"`
		Project string `json:"project"`
		Changes []struct {
			Slug   string `json:"slug"`
			Status string `json:"status"`
			Files  struct {
				Proposal string `json:"proposal"`
				Design   string `json:"design"`
			} `json:"files"`
		} `json:"changes"`
	}

	var all document
	require.NoError(t, json.Unmarshal([]byte(h.mustRun("status", "--json")), &all))
	assert.Equal(t, feed.Version, all.Version)
	assert.Equal(t, h.dir, all.Project)
	require.Len(t, all.Changes, 1)
	assert.Equal(t, "rate-limit-api", all.Changes[0].Slug)
	assert.Equal(t, "proposed", all.Changes[0].Status)
	assert.Equal(t, h.path("changes", "rate-limit-api", "proposal.md"), all.Changes[0].Files.Proposal)
	assert.Equal(t, h.path("changes", "rate-limit-api", "design.md"), all.Changes[0].Files.Design)

	var one document
	require.NoError(t, json.Unmarshal([]byte(h.mustRun("status", "rate-limit-api", "--json")), &one))
	require.Len(t, one.Changes, 1)
	assert.Equal(t, "rate-limit-api", one.Changes[0].Slug)

	require.Error(t, h.run("status", "missing-change", "--json"))
}

func TestStatusPrintsBlockerQuestionAndOpenCommand(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()
	h.env = []string{"HERDR_ENV=1", "HERDR_PANE_ID=p1"}

	store := orchestrate.NewStore(h.dir)
	run, err := store.New("rate-limit-api", "careful", fixedNow)
	require.NoError(t, err)
	run.Status = orchestrate.Stopped
	run.StopReason = "reviewer-2 needs you: Should the check include generated files?"
	run.Pending = "reviewer-2"
	run.Blocker = &orchestrate.Blocker{
		Role:     "reviewer-2",
		Agent:    "rate-limit-api-reviewer-2-phase1",
		Question: "Should the check include generated files?",
		Remedy:   "Answer yes to include them.",
	}
	require.NoError(t, store.Save(run))

	out := h.mustRun("status", "rate-limit-api")
	assert.Contains(t, out, "stopped: reviewer-2 needs you: Should the check include generated files?")
	assert.Contains(t, out, "blocked: reviewer-2 in Herdr agent rate-limit-api-reviewer-2-phase1")
	assert.Contains(t, out, "question: Should the check include generated files?")
	assert.Contains(t, out, "remedy: Answer yes to include them.")
	assert.Contains(t, out, "next: Answer the reviewer, then resume.")
	assert.Contains(t, out, "open: herdr agent focus rate-limit-api-reviewer-2-phase1")
	assert.Contains(t, out, "resume: good-vibes implement rate-limit-api --run "+run.ID)
}

func TestStatusPrintsConflictForecast(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()

	store := orchestrate.NewStore(h.dir)
	run, err := store.New("rate-limit-api", "careful", fixedNow)
	require.NoError(t, err)
	run.BaseBranch = "main"
	run.Forecast = &orchestrate.Forecast{
		BaseTip:   "dddd4444",
		Conflicts: []string{"store.go", "store_test.go"},
	}
	require.NoError(t, store.Save(run))

	out := h.mustRun("status", "rate-limit-api")
	assert.Contains(t, out, "forecast: ⚠ conflicts with main in 2 files: store.go, store_test.go")
}

func TestStatusBlockerOmitsOpenOutsideTheMultiplexer(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()

	store := orchestrate.NewStore(h.dir)
	run, err := store.New("rate-limit-api", "careful", fixedNow)
	require.NoError(t, err)
	run.Status = orchestrate.Stopped
	run.Blocker = &orchestrate.Blocker{Role: "worker", Question: "Which target?"}
	require.NoError(t, store.Save(run))

	out := h.mustRun("status", "rate-limit-api")
	assert.Contains(t, out, "blocked: worker")
	assert.Contains(t, out, "question: Which target?")
	assert.NotContains(t, out, "open:")
}

func TestStatusBlockerFallsBackToPending(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()

	store := orchestrate.NewStore(h.dir)
	run, err := store.New("rate-limit-api", "careful", fixedNow)
	require.NoError(t, err)
	run.Status = orchestrate.Stopped
	run.StopReason = "worker is blocked"
	run.Pending = "worker"
	require.NoError(t, store.Save(run))

	out := h.mustRun("status", "rate-limit-api")
	assert.Contains(t, out, "stopped: worker is blocked")
	assert.Contains(t, out, "blocked: worker needs you")
	assert.NotContains(t, out, "question:")
	assert.NotContains(t, out, "open:")
}

func TestStatusPrintsLiveHoldWithoutResume(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()
	h.env = []string{"HERDR_ENV=1", "HERDR_PANE_ID=p1"}

	store := orchestrate.NewStore(h.dir)
	run, err := store.New("rate-limit-api", "careful", fixedNow)
	require.NoError(t, err)
	run.Status = orchestrate.Running
	run.Blocker = &orchestrate.Blocker{
		Role:     "worker",
		Agent:    "rate-limit-api-worker-phase1",
		Question: "Should this deploy to staging?",
		Remedy:   "Answer in the pane.",
	}
	run.Hold = &orchestrate.Hold{
		Kind:  orchestrate.HoldBlocked,
		Since: time.Now().Add(-2 * time.Minute),
		Until: time.Now().Add(30 * time.Minute),
	}
	require.NoError(t, store.Save(run))

	out := h.mustRun("status", "rate-limit-api")
	assert.Contains(t, out, "blocked: worker in Herdr agent rate-limit-api-worker-phase1 needs you · waiting 2m")
	assert.Contains(t, out, "next: Open the agent; the run continues by itself.")
	assert.Contains(t, out, "open: herdr agent focus rate-limit-api-worker-phase1")
	assert.NotContains(t, out, "resume:", "a live hold runs by itself")
	assert.NotContains(t, out, "stopped:")
}

func TestStatusExpiredHoldOffersResume(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()

	store := orchestrate.NewStore(h.dir)
	run, err := store.New("rate-limit-api", "careful", fixedNow)
	require.NoError(t, err)
	run.Status = orchestrate.Running
	run.Blocker = &orchestrate.Blocker{Role: "worker", Question: "Still there?"}
	run.Hold = &orchestrate.Hold{
		Kind:  orchestrate.HoldBlocked,
		Since: time.Now().Add(-40 * time.Minute),
		Until: time.Now().Add(-10 * time.Minute),
	}
	require.NoError(t, store.Save(run))

	out := h.mustRun("status", "rate-limit-api")
	assert.Contains(t, out, "blocked: worker")
	assert.Contains(t, out, "resume: good-vibes implement rate-limit-api --run "+run.ID,
		"an expired hold reads as a stop")
}

func TestStatusShowsTheCloseoutState(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()

	store := orchestrate.NewStore(h.dir)
	store.Now = func() time.Time { return fixedNow }
	run, err := store.New("rate-limit-api", "careful", fixedNow)
	require.NoError(t, err)
	run.Status = orchestrate.Running
	run.Closeout = &orchestrate.CloseoutState{
		Status: closing.CloseoutFailed,
		Reason: "the close-out turn timed out",
	}
	require.NoError(t, store.Save(run))

	out := h.mustRun("status", "rate-limit-api")
	assert.Contains(t, out, "close-out: not written (the close-out turn timed out)")
}

func TestStatusShowsCloseState(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		status orchestrate.Status
		close  *closing.State
		want   string
	}{
		{
			name:   "closed",
			status: orchestrate.Done,
			close:  &closing.State{Status: closing.CloseDone, ADRPath: "docs/decisions/rate-limit-api.md"},
			want:   "close: closed (docs/decisions/rate-limit-api.md)",
		},
		{
			name:   "skipped",
			status: orchestrate.Running,
			close:  &closing.State{Status: closing.CloseSkipped, Reason: "close-out not written"},
			want:   "close: skipped (close-out not written)",
		},
		{
			name:   "failed",
			status: orchestrate.Running,
			close:  &closing.State{Status: closing.CloseFailed, Reason: "adr exists"},
			want:   "close: failed (adr exists)",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			h := newHarness(t)
			h.mustRun("init")
			h.designedChange()

			store := orchestrate.NewStore(h.dir)
			store.Now = func() time.Time { return fixedNow }
			run, err := store.New("rate-limit-api", "careful", fixedNow)
			require.NoError(t, err)
			run.Status = tt.status
			run.Close = tt.close
			require.NoError(t, store.Save(run))

			out := h.mustRun("status", "rate-limit-api")
			assert.Contains(t, out, tt.want)
		})
	}
}

func TestStatusShowsLanePositionsAndTicks(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()

	worktree := h.path(".good-vibes", "worktrees", "rate-limit-api")
	proposal, err := os.ReadFile(h.path("changes", "rate-limit-api", "proposal.md"))
	require.NoError(t, err)
	require.NoError(t, fsx.WriteFile(
		filepath.Join(worktree, "changes", "rate-limit-api", "proposal.md"), proposal,
	))
	require.NoError(t, fsx.WriteFile(
		filepath.Join(worktree, "changes", "rate-limit-api", "design.md"), []byte(laneStatusDesign),
	))

	store := orchestrate.NewStore(h.dir)
	store.Now = func() time.Time { return fixedNow }
	run, err := store.New("rate-limit-api", "careful", fixedNow)
	require.NoError(t, err)
	run.Status = orchestrate.Running
	run.Worktree = worktree
	run.Roles = &orchestrate.Roles{
		Worker:    orchestrate.Role{Harness: "claude", Model: "sonnet"},
		MaxRounds: 3,
	}
	run.Group = &orchestrate.GroupState{
		Name:   "surfaces",
		Landed: 1,
		Lanes: []orchestrate.LaneState{
			{
				Phase: 1, Task: 2, Round: 1, Status: orchestrate.LaneDone,
				Checkpoints: []orchestrate.Checkpoint{{Name: "task-1", Task: 1}},
			},
			{
				Phase: 2, Task: 1, Round: 2, Status: orchestrate.LaneRunning,
				Checkpoints: []orchestrate.Checkpoint{{Name: "task-3", Task: 3}},
			},
		},
	}
	require.NoError(t, store.Save(run))

	out := h.mustRun("status", "rate-limit-api")
	assert.Contains(t, out, "design: 2 phases, 2/4 tasks done",
		"the unlanded lane's approved task adds to the run worktree's ticks")
	assert.Contains(t, out, "group: surfaces, 1/2 lanes landed")
	assert.Contains(t, out, "lane 1: done  Phase 1: One  task 2/2  round 1/3")
	assert.Contains(t, out, "lane 2: running  Phase 2: Two  task 1/2  round 2/3")

	table := h.mustRun("status")
	assert.Contains(t, table, "2/4")
}

func TestWatchStatusAgreementDuringParallelGroup(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()

	worktree := h.path(".good-vibes", "worktrees", "rate-limit-api")
	proposal, err := os.ReadFile(h.path("changes", "rate-limit-api", "proposal.md"))
	require.NoError(t, err)
	require.NoError(t, fsx.WriteFile(
		filepath.Join(worktree, "changes", "rate-limit-api", "proposal.md"), proposal,
	))
	require.NoError(t, fsx.WriteFile(
		filepath.Join(worktree, "changes", "rate-limit-api", "design.md"), []byte(laneStatusDesign),
	))

	store := orchestrate.NewStore(h.dir)
	store.Now = func() time.Time { return fixedNow }
	run, err := store.New("rate-limit-api", "careful", fixedNow)
	require.NoError(t, err)
	run.Status = orchestrate.Running
	run.Worktree = worktree
	run.Roles = &orchestrate.Roles{
		Worker:    orchestrate.Role{Harness: "claude", Model: "sonnet"},
		MaxRounds: 3,
	}
	run.Group = &orchestrate.GroupState{
		Name:   "surfaces",
		Landed: 1,
		Lanes: []orchestrate.LaneState{
			{
				Phase: 1, Task: 2, Round: 1, Status: orchestrate.LaneDone,
				Checkpoints: []orchestrate.Checkpoint{{Name: "task-1", Task: 1}},
			},
			{
				Phase: 2, Task: 1, Round: 2, Status: orchestrate.LaneRunning,
				Checkpoints: []orchestrate.Checkpoint{{Name: "task-3", Task: 3}},
			},
		},
	}
	require.NoError(t, store.Save(run))

	status := h.mustRun("status", "rate-limit-api")
	assert.Contains(t, status, "design: 2 phases, 2/4 tasks done")

	var document struct {
		Changes []struct {
			TasksDone  int `json:"tasks_done"`
			TasksTotal int `json:"tasks_total"`
		} `json:"changes"`
	}
	require.NoError(t, json.Unmarshal([]byte(h.mustRun("status", "--json")), &document))
	require.Len(t, document.Changes, 1)
	assert.Equal(t, 2, document.Changes[0].TasksDone)
	assert.Equal(t, 4, document.Changes[0].TasksTotal)

	frame := h.mustRun("watch", "rate-limit-api", "--once", "--width", "120")
	assert.Contains(t, frame, "task      2/4")
}

const laneStatusDesign = `# Design: Rate limit the API

## Context

Traffic is uneven.

## Approach

Count per key.

## Risks

Limits can be too tight.

## TODO

### Phase 1: One

- [x] First task
- [ ] Second task

### Phase 2: Two

- [ ] Third task
- [ ] Fourth task
`

func TestStatusReadsFinishedRunWorktreeUntilLanded(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	finishedWorktreeRun(t, h)

	out := h.mustRun("status", "rate-limit-api")
	assert.Contains(t, out, "rate-limit-api: implementing")
	assert.Contains(t, out, "design: 1 phases, 2/2 tasks done")
	assert.Contains(t, out, "land: good-vibes commit rate-limit-api --merge")

	table := h.mustRun("status")
	assert.Contains(t, table, "implementing (run)")
	assert.Contains(t, table, "2/2")

	h.mustRun("commit", "rate-limit-api", "--merge")

	out = h.mustRun("status", "rate-limit-api")
	assert.Contains(t, out, "design: 1 phases, 2/2 tasks done")
	assert.NotContains(t, out, "land:")
	table = h.mustRun("status")
	assert.NotContains(t, table, "(run)")
}

func TestCheckPasses(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.mustRun("propose", "rate-limit-api")
	fillProposal(t, h, "rate-limit-api")
	h.mustRun("accept", "rate-limit-api", "--by", "adam", "--in", "https://example.com/pr/1")
	h.mustRun("design", "rate-limit-api")
	fillDesign(t, h, "rate-limit-api")

	assert.Contains(t, h.mustRun("check", "rate-limit-api"), "ok")
	assert.Contains(t, h.mustRun("check"), "ok")
}

func TestCheckFindsProjectFromChangesSubdirectories(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	gitIn(t, h.dir, "init", "-q")
	h.mustRun("init")
	h.mustRun("propose", "rate-limit-api")
	fillProposal(t, h, "rate-limit-api")
	h.mustRun("accept", "rate-limit-api", "--by", "adam", "--in", "https://example.com/pr/1")
	h.mustRun("design", "rate-limit-api")
	fillDesign(t, h, "rate-limit-api")

	for _, rel := range []string{"changes", filepath.Join("changes", "rate-limit-api")} {
		h.cwd = h.path(rel)
		assert.Contains(t, h.mustRun("check", "rate-limit-api"), "ok", "from %s", rel)
	}
}

func TestCheckFallsBackToGitRootWithoutConfig(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	gitIn(t, h.dir, "init", "-q")
	h.mustRun("propose", "rate-limit-api")
	fillProposal(t, h, "rate-limit-api")
	h.mustRun("accept", "rate-limit-api", "--by", "adam", "--in", "https://example.com/pr/1")
	h.mustRun("design", "rate-limit-api")
	fillDesign(t, h, "rate-limit-api")

	h.cwd = h.path("changes")
	assert.Contains(t, h.mustRun("check", "rate-limit-api"), "ok")
}

func TestInitKeepsWorkingDirectoryInSubfolder(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	gitIn(t, h.dir, "init", "-q")
	h.mustRun("init")

	nested := h.path("nested")
	require.NoError(t, os.MkdirAll(nested, 0o750))
	h.cwd = nested
	h.mustRun("init")

	assert.FileExists(t, filepath.Join(nested, "good-vibes.toml"))
	assert.FileExists(t, filepath.Join(nested, "AGENTS.md"))
}

func TestCheckFails(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.mustRun("propose", "rate-limit-api")
	require.NoError(t, fsx.WriteFile(
		h.path("changes/rate-limit-api/proposal.md"),
		[]byte("---\nslug: rate-limit-api\nstatus: proposed\ncreated: 2026-10-28\n---\n# Title\n"),
	))

	err := h.run("check")
	require.ErrorIs(t, err, cli.ErrFindings)
	assert.Contains(t, h.out.String(), "missing \"## Context\" section")
}

func TestCheckGroupsDocWarningsEndToEnd(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.git("init", "-q")
	h.mustRun("init")
	for i := range 12 {
		rel := fmt.Sprintf("docs/notes/plain-%02d.md", i)
		require.NoError(t, fsx.WriteFile(
			h.path(rel),
			[]byte(fmt.Sprintf("# Plain %d\n\nNo header here.\n", i)),
		))
	}
	h.git("add", "-A")
	h.git("commit", "-q", "-m", "Add plain docs")
	require.NoError(t, fsx.WriteFile(
		h.path("docs/notes/changed.md"),
		[]byte("# Changed\n\nNo header here.\n"),
	))

	require.ErrorIs(t, h.run("check"), cli.ErrFindings)
	out := h.out.String()
	resolvedDir, err := filepath.EvalSymlinks(h.dir)
	require.NoError(t, err)
	assert.Contains(t, out,
		"warn: front-matter: 12 files: no YAML front matter "+
			"(fix: good-vibes docs adopt; --verbose lists them)")
	assert.Contains(t, out, "docs/notes/changed.md: error: front-matter: no YAML front matter")
	assert.Contains(t, out, "1 error(s), 12 warning(s)")
	assert.NotContains(t, out, h.dir)
	assert.NotContains(t, out, resolvedDir)
	assert.Equal(t, 3, strings.Count(out, "\n"))

	require.ErrorIs(t, h.run("check", "--verbose"), cli.ErrFindings)
	verbose := h.out.String()
	assert.Contains(t, verbose, "1 error(s), 12 warning(s)")
	assert.NotContains(t, verbose, h.dir)
	assert.NotContains(t, verbose, resolvedDir)
	assert.Equal(t, 14, strings.Count(verbose, "\n"), "12 warnings, one error, and the totals line")
}

// writeStaleManaged makes every repo copy differ from this binary and carry
// the given older stamp.
func writeStaleManaged(t *testing.T, dir, version string) {
	t.Helper()
	copies, err := managed.Copies()
	require.NoError(t, err)
	for _, entry := range copies {
		body := append(append([]byte{}, entry.Want...), []byte("old rule\n")...)
		content := managed.Stamp(body, version)
		full := filepath.Join(dir, filepath.FromSlash(entry.Path))
		require.NoError(t, fsx.MkdirAll(filepath.Dir(full)))
		if entry.Kind == managed.KindAgentsBlock {
			file := "# Agents\n\n" + string(managed.WrapBlock(content))
			require.NoError(t, fsx.WriteFile(full, []byte(file)))
			continue
		}
		require.NoError(t, fsx.WriteFile(full, content))
	}
}

func TestCheckWarnsOnOlderManagedCopies(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.version = "0.2.0"
	writeStaleManaged(t, h.dir, "0.1.0")

	out := h.mustRun("check")
	assert.Contains(t, out, "warn: managed-older:")
	assert.Contains(t, out, "older than this binary")
	assert.Contains(t, out, "run good-vibes update")
	assert.Contains(t, out, "warning(s)")

	fast := h.mustRun("check", "--fast")
	assert.Contains(t, fast, "warn: managed-older:")
}

func TestCheckWarnsOnManagedCopiesForOneChange(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.mustRun("propose", "rate-limit-api")
	fillProposal(t, h, "rate-limit-api")
	h.mustRun("accept", "rate-limit-api", "--by", "adam", "--in", "https://example.com/pr/1")
	h.mustRun("design", "rate-limit-api")
	fillDesign(t, h, "rate-limit-api")
	h.version = "0.2.0"
	writeStaleManaged(t, h.dir, "0.1.0")

	out := h.mustRun("check", "rate-limit-api")
	assert.Contains(t, out, "warn: managed-older:")
}

func TestCheckLintsChangeMarkdown(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("rumdl"); err != nil {
		t.Skip("rumdl is not on PATH; CI always has it")
	}
	h := newHarness(t)
	h.mustRun("init")
	h.mustRun("propose", "rate-limit-api")
	require.NoError(t, fsx.WriteFile(h.path("changes/rate-limit-api/proposal.md"), []byte(
		"---\nslug: rate-limit-api\nstatus: proposed\ncreated: 2026-10-28\n---\n"+
			"# Rate limit the API\n\n## Context\n\n"+
			strings.Repeat("long prose ", 20)+"\n\n"+
			"## Goals and non-goals\n\nB.\n\n## Decision\n\nC.\n",
	)))

	err := h.run("check", "rate-limit-api")
	require.ErrorIs(t, err, cli.ErrFindings)
	assert.Contains(t, h.out.String(), "markdown:")
	assert.Contains(t, h.out.String(), "MD013")
}

func TestCheckAcceptGate(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.mustRun("propose", "rate-limit-api")
	fillProposal(t, h, "rate-limit-api")
	h.mustRun("accept", "rate-limit-api", "--by", "adam", "--in", "https://example.com/pr/1")
	require.NoError(t, fsx.WriteFile(h.path("good-vibes.toml"), []byte("[flow]\nrequire_accept = true\n")))
	// Drop the audit fields to imitate a hand edit.
	proposal, err := change.LoadProposal(h.path("changes/rate-limit-api/proposal.md"))
	require.NoError(t, err)
	proposal.Meta.AcceptedBy = nil
	require.NoError(t, proposal.Save())

	err = h.run("check")
	require.ErrorIs(t, err, cli.ErrFindings)
	assert.Contains(t, h.out.String(), "accepted_by is empty")
}

// fillSections inserts prose under each named level-two heading, through its
// accepted headings such as the Goals alias. Unlike fillEmptySections it leaves
// every other section alone, so a test can keep a lens gap open.
func fillSections(body string, sections []string) string {
	lines := strings.Split(body, "\n")
	for _, section := range sections {
		names := docshape.Headings(section)
		for i, line := range lines {
			level, text, ok := markdown.ParseHeading(line)
			if !ok || level != 2 {
				continue
			}
			found := false
			for _, name := range names {
				if strings.EqualFold(text, name) {
					found = true
					break
				}
			}
			if !found {
				continue
			}
			filled := make([]string, 0, len(lines)+2)
			filled = append(filled, lines[:i+1]...)
			filled = append(filled, "", "Filled for the test.")
			filled = append(filled, lines[i+1:]...)
			lines = filled
			break
		}
	}
	return strings.Join(lines, "\n")
}

// fillEmptySections inserts prose under every level-two heading whose section
// holds only comments, skipping TODO because its phases carry the work. It also
// fills lens sections, which the scaffold writes from project config.
func fillEmptySections(body string) string {
	lines := strings.Split(body, "\n")
	filled := make([]string, 0, len(lines))
	for i, line := range lines {
		filled = append(filled, line)
		level, text, ok := markdown.ParseHeading(line)
		if !ok || level != 2 || strings.EqualFold(text, docshape.TODO) {
			continue
		}
		section, found := markdown.SectionBody(strings.Join(lines[i:], "\n"), text)
		if found && docshape.Empty(section) {
			filled = append(filled, "", "Filled for the test.")
		}
	}
	return strings.Join(filled, "\n")
}

// fillProposal puts prose in every core proposal section, after propose has
// written the template.
func fillProposal(t *testing.T, h *harness, slug string) {
	t.Helper()
	proposal, err := change.LoadProposal(h.path("changes", slug, change.ProposalFile))
	require.NoError(t, err)
	proposal.Body = fillEmptySections(proposal.Body)
	require.NoError(t, proposal.Save())
}

// fillDesign puts prose in every core design section and replaces the starter
// phase and task, after design has written the template.
func fillDesign(t *testing.T, h *harness, slug string) {
	t.Helper()
	path := h.path("changes", slug, change.DesignFile)
	design, err := change.LoadDesign(path)
	require.NoError(t, err)
	design.Body = fillEmptySections(design.Body)
	design.Body = strings.ReplaceAll(design.Body, docshape.StarterPhase, "Storage")
	design.Body = strings.ReplaceAll(design.Body, docshape.StarterTask, "Add the store")
	require.NoError(t, fsx.WriteFile(path, []byte(design.Body)))
}

// fillChange fills the proposal and, when it exists, the design. A fixture
// built from the templates calls this before a command that refuses an empty
// file.
func fillChange(t *testing.T, h *harness, slug string) {
	t.Helper()
	fillProposal(t, h, slug)
	if _, err := os.Stat(h.path("changes", slug, change.DesignFile)); err == nil {
		fillDesign(t, h, slug)
	}
}

func setDepends(t *testing.T, h *harness, slug string, depends ...string) {
	t.Helper()
	proposal, err := change.LoadProposal(h.path("changes", slug, change.ProposalFile))
	require.NoError(t, err)
	proposal.Meta.DependsOn = depends
	require.NoError(t, proposal.Save())
}

func TestCheckReportsMissingDependency(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.mustRun("propose", "rate-limit-api")
	setDepends(t, h, "rate-limit-api", "ghost")

	err := h.run("check", "rate-limit-api")
	require.ErrorIs(t, err, cli.ErrFindings)
	out := h.out.String()
	assert.Contains(t, out, "depends:")
	assert.Contains(t, out, `missing change "ghost"`)
}

func TestCheckReportsDependencyCycle(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.mustRun("propose", "a")
	h.mustRun("propose", "b")
	h.mustRun("propose", "c")
	setDepends(t, h, "a", "b")
	setDepends(t, h, "b", "a")
	setDepends(t, h, "c", "ghost")

	err := h.run("check")
	require.ErrorIs(t, err, cli.ErrFindings)
	out := h.out.String()
	assert.Contains(t, out, "depends:")
	assert.Contains(t, out, "a -> b -> a")

	err = h.run("check", "b")
	require.ErrorIs(t, err, cli.ErrFindings)
	out = h.out.String()
	assert.Contains(t, out, "b -> a -> b")
	assert.NotContains(t, out, `"ghost"`, "check b reports only b's problems")
}

func TestConfigShow(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")

	out := h.mustRun("config", "show")
	assert.Contains(t, out, "dir = 'changes'")

	out = h.mustRun("config", "show", "--origin")
	assert.Contains(t, out, `change.dir = "changes"`)
	assert.Contains(t, out, `implement.verify.max_fails = 5`)
	assert.Contains(t, out, `implement.verify.parallel = true`)
	assert.Contains(t, out, `implement.final.verify.max_fails = 0`)
	assert.Contains(t, out, "(project: good-vibes.toml)")
	assert.Contains(t, out, "(default)")
}

func TestConfigShowOriginReviewContextEntries(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	require.NoError(t, fsx.WriteFile(h.path("good-vibes.toml"), []byte(`
[implement]
review_context = ["@inherit", "docs/standards.md"]
`)))

	out := h.mustRun("config", "show", "--origin")

	assert.Contains(t, out, `implement.review_context = [@default docs/standards.md]`)
	assert.Contains(t, out, `1. "@default"`)
	assert.Contains(t, out, `2. "docs/standards.md"`)
	assert.Contains(t, out, "(default)")
	assert.Contains(t, out, "(project: good-vibes.toml)")
}

func TestConfigShowOriginProfileReviewContextEntries(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	require.NoError(t, fsx.WriteFile(h.path("good-vibes.toml"), []byte(`
[implement.profiles.careful]
review_context = ["@inherit", "x.md"]
`)))

	out := h.mustRun("config", "show", "--origin", "--profile", "careful")

	assert.Contains(t, out, `implement.profiles.careful.review_context = [@inherit x.md]`)
	assert.Contains(t, out, `1. "@inherit"`)
	assert.Contains(t, out, `2. "x.md"`)
}

func TestConfigShowPreChecks(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	require.NoError(t, fsx.WriteFile(h.path("good-vibes.toml"), []byte(`
[implement.pre_checks.tools]
run = "test -x ./tools/check"
remedy = "Install the repo tools."
timeout = "5s"
`)))

	out := h.mustRun("config", "show", "--origin")

	assert.Contains(t, out, `implement.pre_checks.tools.run = "test -x ./tools/check"`)
	assert.Contains(t, out, `implement.pre_checks.tools.remedy = "Install the repo tools."`)
	assert.Contains(t, out, `implement.pre_checks.tools.timeout = "5s"`)
	assert.Contains(t, out, "(project: good-vibes.toml)")
}

func TestConfigShowRedactsAPIKey(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")

	out := h.mustRun("config", "show", "--set", "quality.api_key=secret")
	assert.Contains(t, out, "api_key = '***'")
	assert.NotContains(t, out, "secret")

	out = h.mustRun("config", "show", "--origin", "--set", "quality.api_key=secret")
	assert.Contains(t, out, `quality.api_key = "***"`)
	assert.Contains(t, out, "(flag: quality.api_key)")
	assert.NotContains(t, out, "secret")
}

func TestConfigSetFlag(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")

	out := h.mustRun("config", "show", "--origin", "--set", "docs.root=vendor/docs")
	assert.Contains(t, out, `docs.root = "vendor/docs"`)
	assert.Contains(t, out, "(flag: docs.root)")
}

func TestMinVersionFails(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	require.NoError(t, fsx.WriteFile(h.path("good-vibes.toml"), []byte("min_version = \"9.0.0\"\n")))

	err := h.run("status")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "needs good-vibes 9.0.0 or newer")
	assert.Contains(t, err.Error(), "min_version in good-vibes.toml")
	assert.Contains(t, err.Error(), "run good-vibes update")
}

func TestUnknownConfigKeyFails(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	require.NoError(t, fsx.WriteFile(h.path("good-vibes.toml"), []byte("[flow]\nrequre_accept = true\n")))

	err := h.run("status")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unknown setting")
}

func TestFullLifecycle(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init", "--harness", "claude")
	h.mustRun("propose", "rate-limit-api", "--title", "Rate limit the API")
	fillProposal(t, h, "rate-limit-api")
	h.mustRun("accept", "rate-limit-api", "--by", "adam", "--in", "https://github.com/o/r/pull/3")
	h.mustRun("design", "rate-limit-api")

	require.NoError(t, fsx.WriteFile(h.path("changes/rate-limit-api/design.md"), []byte(
		"# Design: Rate limit the API\n\n## Key decisions\n\nD.\n\n## Context\n\nA.\n\n"+
			"## Approach\n\nB.\n\n## Verification\n\nV.\n\n## Risks\n\nC.\n\n"+
			"## TODO\n\n### Phase 1: Storage\n\n- [ ] Add the migration\n- [ ] Docs: update docs/reference/schema.md\n",
	)))

	h.mustRun("design", "rate-limit-api")
	out := h.mustRun("status", "rate-limit-api")

	assert.Contains(t, out, "rate-limit-api: designed")
	assert.Contains(t, out, "accepted by: adam")
	assert.Contains(t, out, "next: Phase 1: Storage - Add the migration")
	assert.Contains(t, h.mustRun("check"), "ok")
}

const cliDoc = `---
id: flow
title: The flow
type: concept
summary: How a change moves from proposal to ADR.
tags: [flow]
---
# The flow

## Overview

` + "```mermaid\nflowchart LR\n  P[Proposal] --> A[ADR]\n```\n" + `
A change moves from proposal to ADR.

## How it works

The binary does the deterministic work.
`

func TestDocsTemplate(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	out := h.mustRun("docs", "template", "runbook", "--id", "deploy-api", "--title", "Deploy: prod")

	assert.Contains(t, out, "id: deploy-api")
	assert.Contains(t, out, "title: 'Deploy: prod'")
	assert.Contains(t, out, "type: runbook")
	assert.NotContains(t, out, "last_verified")
	assert.Contains(t, out, `## Purpose`)
}

func TestDocsTemplateErrors(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	err := h.run("docs", "template", "widget", "--id", "x")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unknown doc type")

	err = h.run("docs", "template", "runbook")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "--id")
}

func TestDocsListAndGet(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	require.NoError(t, fsx.WriteFile(h.path("docs/concepts/flow.md"), []byte(cliDoc)))
	require.NoError(t, fsx.WriteFile(h.path("docs/runbooks/deploy.md"), []byte(`---
id: deploy-api
title: Deploy the API
type: runbook
summary: How to deploy the API.
---
# Deploy the API

## Purpose

Ship it.
`)))

	out := h.mustRun("docs", "list")
	assert.Contains(t, out, "ID")
	assert.Contains(t, out, "flow")
	assert.Contains(t, out, "docs/concepts/flow.md")
	assert.Contains(t, out, "How a change moves from proposal to ADR.")
	assert.Contains(t, out, "deploy-api")

	out = h.mustRun("docs", "list", "--type", "runbook")
	assert.Contains(t, out, "deploy-api")
	assert.NotContains(t, out, "flow")

	out = h.mustRun("docs", "list", "--tag", "flow")
	assert.Contains(t, out, "flow")
	assert.NotContains(t, out, "deploy-api")

	out = h.mustRun("docs", "get", "flow")
	assert.Contains(t, out, "# The flow")
	assert.NotContains(t, out, "last_verified")

	out = h.mustRun("docs", "get", "flow#how it works")
	assert.Contains(t, out, "## How it works")
	assert.Contains(t, out, "The binary does the deterministic work.")
	assert.NotContains(t, out, "## Overview")

	err := h.run("docs", "get", "flow#missing")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no \"missing\" section")

	err = h.run("docs", "get", "nope")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not found")
}

func TestDocsListArea(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	require.NoError(t, fsx.WriteFile(h.path("good-vibes.toml"), []byte(
		"[docs.areas.herdr]\nsummary = \"The Herdr app and its core.\"\n"+
			"[docs.areas.runs]\nsummary = \"Orchestrated runs and their worktrees.\"\n")))
	require.NoError(t, fsx.WriteFile(h.path("docs/decisions/base.md"), []byte(`---
id: adr-base
title: Base
type: decision
summary: Chose base.
area: herdr
---
# Base
`)))
	require.NoError(t, fsx.WriteFile(h.path("docs/decisions/run.md"), []byte(`---
id: adr-run
title: Run
type: decision
summary: Chose the run.
area: runs
---
# Run
`)))

	out := h.mustRun("docs", "list", "--area", "herdr")
	assert.Contains(t, out, "adr-base")
	assert.NotContains(t, out, "adr-run")

	out = h.mustRun("docs", "list", "--area", "runs", "--type", "decision")
	assert.Contains(t, out, "adr-run")
	assert.NotContains(t, out, "adr-base")

	out = h.mustRun("docs", "list", "--area", "nope")
	assert.Equal(t, "no docs\n", out)
}

const impactDoc = `---
id: living-docs
title: Living docs
type: concept
summary: The docs.
covers: [internal/docs]
---
# Living docs
`

func TestDocsImpact(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.git("init", "-q")
	require.NoError(t, fsx.WriteFile(h.path("internal/docs/lint.go"), []byte("package docs\n")))
	require.NoError(t, fsx.WriteFile(h.path("docs/concepts/living-docs.md"), []byte(impactDoc)))
	h.git("add", "-A")
	h.git("commit", "-q", "-m", "first")

	assert.Contains(t, h.mustRun("docs", "impact"), "no docs to check")

	require.NoError(t, fsx.WriteFile(h.path("internal/docs/lint.go"), []byte("package docs // edited\n")))
	out := h.mustRun("docs", "impact")
	assert.Contains(t, out, "docs/concepts/living-docs.md  internal/docs: lint.go")
	assert.Contains(t, out, "1 doc to check")

	require.NoError(t, fsx.WriteFile(h.path("internal/docs/names.go"), []byte("package docs\n")))
	out = h.mustRun("docs", "impact")
	assert.Contains(t, out, "internal/docs: lint.go, names.go")

	require.NoError(t, fsx.WriteFile(h.path("docs/concepts/living-docs.md"), []byte(impactDoc+"\nEdited.\n")))
	assert.Contains(t, h.mustRun("docs", "impact"), "no docs to check",
		"the diff edited the doc, so it falls off the list")
}

func TestDocsImpactBase(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.git("init", "-q")
	require.NoError(t, fsx.WriteFile(h.path("internal/docs/lint.go"), []byte("package docs\n")))
	require.NoError(t, fsx.WriteFile(h.path("docs/concepts/living-docs.md"), []byte(impactDoc)))
	h.git("add", "-A")
	h.git("commit", "-q", "-m", "first")

	require.NoError(t, fsx.WriteFile(h.path("internal/docs/lint.go"), []byte("package docs // edited\n")))
	h.git("add", "-A")
	h.git("commit", "-q", "-m", "second")

	assert.Contains(t, h.mustRun("docs", "impact"), "no docs to check")
	assert.Contains(t, h.mustRun("docs", "impact", "--base", "HEAD~1"),
		"docs/concepts/living-docs.md  internal/docs: lint.go")
}

func TestDocsImpactOutsideRepo(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	require.NoError(t, fsx.WriteFile(h.path("docs/concepts/living-docs.md"), []byte(impactDoc)))

	err := h.run("docs", "impact")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not a git repository")
}

func TestDocsCoverage(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.git("init", "-q")
	require.NoError(t, fsx.WriteFile(h.path("internal/docs/lint.go"), []byte("package docs\n")))
	require.NoError(t, fsx.WriteFile(h.path("internal/config/config.go"), []byte("package config\n")))
	require.NoError(t, fsx.WriteFile(h.path("internal/feed/feed.go"), []byte("package feed\n")))
	require.NoError(t, fsx.WriteFile(h.path("internal/pricing/pricing.go"), []byte("package pricing\n")))
	require.NoError(t, fsx.WriteFile(h.path("docs/concepts/living-docs.md"), []byte(`---
id: living-docs
title: Living docs
type: concept
summary: The docs.
covers: [internal/docs, internal/config/config.go]
---
# Living docs
`)))
	h.git("add", "-A")
	h.git("commit", "-q", "-m", "first")

	out := h.mustRun("docs", "coverage")
	assert.Contains(t, out, "internal/feed\ninternal/pricing\n")
	assert.Contains(t, out, "2 of 4 code directories have no doc")

	require.NoError(t, fsx.WriteFile(h.path("internal/feed/testdata/case.txt"), []byte("fixture\n")))
	require.NoError(t, fsx.WriteFile(h.path("docs/concepts/feed.md"), []byte(`---
id: feed
title: Feed
type: concept
summary: The feed.
covers: [internal/feed]
---
# Feed
`)))
	h.git("add", "-A")
	h.git("commit", "-q", "-m", "map feed")

	out = h.mustRun("docs", "coverage")
	assert.Contains(t, out, "internal/pricing\n")
	assert.Contains(t, out, "1 of 4 code directories has no doc")
	assert.NotContains(t, out, "testdata", "the default ignore covers test fixtures")
}

func TestDocsCoverageOutsideRepo(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	err := h.run("docs", "coverage")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not a git repository")
}

func TestDocsLint(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	require.NoError(t, fsx.WriteFile(h.path("docs/concepts/flow.md"), []byte(cliDoc)))

	assert.Contains(t, h.mustRun("docs", "lint"), "ok")
	assert.Contains(t, h.mustRun("docs", "lint", "--all"), "ok")

	require.NoError(t, fsx.WriteFile(h.path("docs/concepts/bad.md"), []byte(`---
id: bad
title: Bad
type: concept
---
# Bad
`)))
	out := h.mustRun("docs", "lint")
	assert.Contains(t, out, "warning")
	assert.Contains(t, out, "missing summary")

	err := h.run("docs", "lint", "--all")
	require.ErrorIs(t, err, cli.ErrFindings)
	assert.Contains(t, h.out.String(), "error")
}

func TestDocsAdopt(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	require.NoError(t, fsx.WriteFile(h.path("docs/setup.md"), []byte("# Setup\n\nInstall the service.\n")))

	out := h.mustRun("docs", "adopt", "--dry-run")
	assert.Contains(t, out, "would adopt docs/setup.md")
	assert.Contains(t, out, "type: guide (default)")
	assert.Contains(t, out, "Next: review types and summaries, then good-vibes docs index")

	content, err := os.ReadFile(h.path("docs/setup.md"))
	require.NoError(t, err)
	assert.Equal(t, "# Setup\n\nInstall the service.\n", string(content), "a dry run writes nothing")

	out = h.mustRun("docs", "adopt")
	assert.Contains(t, out, "adopted docs/setup.md")
	content, err = os.ReadFile(h.path("docs/setup.md"))
	require.NoError(t, err)
	assert.Contains(t, string(content), "id: setup")
	assert.Contains(t, string(content), "type: guide")
	assert.Contains(t, string(content), "summary: Install the service.")
	assert.Contains(t, string(content), "# Setup\n\nInstall the service.\n")

	out = h.mustRun("docs", "adopt")
	assert.Contains(t, out, "nothing to adopt")
}

func TestDocsAdoptReportsMalformedFrontMatter(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	original := "---\ntitle: Broken\n\n# Broken\n"
	require.NoError(t, fsx.WriteFile(h.path("docs/broken.md"), []byte(original)))
	require.NoError(t, fsx.WriteFile(
		h.path("docs/setup.md"),
		[]byte("# Setup\n\nInstall the service before anything else starts.\n"),
	))

	out := h.mustRun("docs", "adopt")
	assert.Contains(t, out, "adopted docs/setup.md")
	assert.Contains(t, out, "skipped docs/broken.md: malformed front matter, fix by hand")
	assert.NotContains(t, out, "nothing to adopt")

	content, err := os.ReadFile(h.path("docs/broken.md"))
	require.NoError(t, err)
	assert.Equal(t, original, string(content), "a malformed block is left for a person to fix")

	out = h.mustRun("docs", "lint")
	assert.Contains(t, out, "malformed front matter")
	assert.NotContains(t, out, "fix: good-vibes docs adopt")
}

func TestDocsLintGroupsAdoptedTypeWarnings(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	body := "# Concept %d\n\nInstall the service before it starts for real.\n\n" +
		"## Overview\n\n```mermaid\nflowchart LR\n  A --> B\n```\n"
	for i := range 6 {
		rel := fmt.Sprintf("docs/notes/concept-%d.md", i)
		require.NoError(t, fsx.WriteFile(h.path(rel), []byte(fmt.Sprintf(body, i))))
	}

	adopted := h.mustRun("docs", "adopt")
	assert.Equal(t, 6, strings.Count(adopted, "type: concept (keyword)"))

	out := h.mustRun("docs", "lint")
	assert.Contains(t, out,
		`warn: type: 6 files: type "concept" belongs under docs/concepts/ (--verbose lists them)`)
	assert.Equal(t, 1, strings.Count(out, "warn: type:"))
	assert.Equal(t, 2, strings.Count(out, "\n"), "one grouped warning and the totals line")
}

func TestAdoptDocsLintAfterCommit(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.git("init")
	h.git("config", "user.email", "test@example.com")
	h.git("config", "user.name", "Test")

	body := "# Concept %d\n\nInstall the service before it starts for real.\n\n" +
		"## Overview\n\n```mermaid\nflowchart LR\n  A --> B\n```\n"
	for i := range 6 {
		rel := fmt.Sprintf("docs/notes/concept-%d.md", i)
		require.NoError(t, fsx.WriteFile(h.path(rel), []byte(fmt.Sprintf(body, i))))
	}
	h.git("add", ".")
	h.git("commit", "-m", "Add docs")

	adopted := h.mustRun("docs", "adopt")
	assert.Equal(t, 6, strings.Count(adopted, "type: concept (keyword)"))

	err := h.run("docs", "lint")
	require.ErrorIs(t, err, cli.ErrFindings)
	assert.Contains(t, h.out.String(), ": error:")
	assert.NotContains(t, h.out.String(), "warn: type:", "changed docs make type findings errors")

	err = h.run("check")
	require.Error(t, err)
	assert.Contains(t, h.out.String(), ": error:")

	h.git("add", ".")
	h.git("commit", "-m", "Adopt front matter")

	out := h.mustRun("docs", "lint")
	assert.Contains(t, out,
		`warn: type: 6 files: type "concept" belongs under docs/concepts/ (--verbose lists them)`)
	assert.NotContains(t, out, ": error:", "committed docs count as existing")

	out = h.mustRun("check")
	assert.Contains(t, out,
		`warn: type: 6 files: type "concept" belongs under docs/concepts/ (--verbose lists them)`)
	assert.NotContains(t, out, ": error:", "committed docs count as existing")
}

func TestInitReportsDocsWithoutFrontMatter(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	require.NoError(t, fsx.WriteFile(h.path("docs/setup.md"), []byte("# Setup\n\nInstall the service.\n")))
	require.NoError(t, fsx.WriteFile(
		h.path("docs/broken.md"),
		[]byte("---\ntitle: Broken\n\n# Broken\n"),
	))

	out := h.mustRun("init")
	assert.Contains(t, out, "found 1 docs without front matter: good-vibes docs adopt")
}

func TestDocsLintRejectsRetiredKeys(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	doc := `---
# keep this comment
id: flow
title: The flow
type: concept
summary: How a change moves from proposal to ADR.
sources:
  - "internal/cli/*.go"
tags: [flow]
---
# The flow
`
	require.NoError(t, fsx.WriteFile(h.path("docs/concepts/flow.md"), []byte(doc)))

	out := h.mustRun("docs", "lint")
	assert.Contains(t, out, "front-matter")
	assert.Contains(t, out, "sources")

	err := h.run("docs", "lint", "--all")
	require.ErrorIs(t, err, cli.ErrFindings)
	assert.Contains(t, h.out.String(), "front-matter")
	assert.Contains(t, h.out.String(), "sources")
}

func TestDocsLintFixSummaries(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	require.NoError(t, fsx.WriteFile(h.path("good-vibes.toml"), []byte("[docs.lint]\nsummary_min = 0\n")))
	doc := `---
id: adr-flow
title: The flow
type: decision
summary: '` + "```mermaid" + ` flowchart LR A --> B` + "```" + `'
tags: [flow]
closed: 2026-11-25
---

# The flow

## Context

Why.

## Goals and non-goals

- One goal.

## Decision

Use the flow. It is simple.
`
	path := "docs/decisions/flow.md"
	require.NoError(t, fsx.WriteFile(h.path(path), []byte(doc)))

	out := h.mustRun("docs", "lint", "--fix")
	assert.Contains(t, out, "fixed "+path)
	assert.Contains(t, out, "ok")

	got, err := os.ReadFile(h.path(path))
	require.NoError(t, err)
	assert.Contains(t, string(got), "\nsummary: Use the flow.\n")
	assert.NotContains(t, string(got), "mermaid")

	out = h.mustRun("docs", "lint", "--fix")
	assert.NotContains(t, out, "fixed ")
	assert.Contains(t, out, "ok")
}

func TestDocsNames(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	require.NoError(t, fsx.WriteFile(h.path("good-vibes.toml"), []byte(`
[docs.names.vocab.flags]
pattern = '^(--[a-z][a-z0-9-]*)'
list = ["printf", "%s\n", "--all"]
`)))
	doc := cliDoc + "\nRun it with `--nope`.\n"
	require.NoError(t, fsx.WriteFile(h.path("docs/concepts/flow.md"), []byte(doc)))

	err := h.run("docs", "names")
	require.ErrorIs(t, err, cli.ErrFindings)
	assert.Contains(t, h.out.String(), "names-flags")
	assert.Contains(t, h.out.String(), "error")
	assert.Contains(t, h.out.String(), `name "--nope"`)

	fixed := cliDoc + "\nRun it with `--all`.\n"
	require.NoError(t, fsx.WriteFile(h.path("docs/concepts/flow.md"), []byte(fixed)))
	assert.Contains(t, h.mustRun("docs", "names"), "ok")
}

func TestDocsFences(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	require.NoError(t, fsx.WriteFile(h.path("good-vibes.toml"), []byte(`
[docs.fences.sh]
check = ["sh", "-c", "if grep -q bad; then echo 'line 1: bad sample' >&2; exit 1; fi"]
`)))
	doc := cliDoc + "\n```sh\nls bad\n```\n"
	require.NoError(t, fsx.WriteFile(h.path("docs/concepts/flow.md"), []byte(doc)))

	err := h.run("docs", "fences")
	require.ErrorIs(t, err, cli.ErrFindings)
	assert.Contains(t, h.out.String(), "fences-sh")
	assert.Contains(t, h.out.String(), "error")
	assert.Contains(t, h.out.String(), "line 24: bad sample")

	fixed := cliDoc + "\n```sh\nls -l\n```\n"
	require.NoError(t, fsx.WriteFile(h.path("docs/concepts/flow.md"), []byte(fixed)))
	assert.Contains(t, h.mustRun("docs", "fences"), "ok")
}

func TestDocsIndex(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	require.NoError(t, fsx.WriteFile(h.path("docs/concepts/flow.md"), []byte(cliDoc)))

	out := h.mustRun("docs", "index")
	assert.Contains(t, out, "wrote docs/llms.txt")
	index, err := os.ReadFile(h.path("docs/llms.txt"))
	require.NoError(t, err)
	assert.Contains(t, string(index), "# "+filepath.Base(h.dir))
	assert.Contains(t, string(index), "[The flow](concepts/flow.md)")

	require.NoError(t, fsx.WriteFile(h.path("good-vibes.toml"), []byte("[docs]\nnav = \"docs/nav.json\"\n")))
	out = h.mustRun("docs", "index")
	assert.Contains(t, out, "wrote docs/nav.json")
	assert.FileExists(t, h.path("docs/nav.json"))

	require.NoError(t, fsx.WriteFile(h.path("docs/decisions/one.md"), []byte(`---
id: one
title: One call
type: decision
summary: One call.
---
# One call
`)))
	out = h.mustRun("docs", "index")
	assert.Contains(t, out, "wrote docs/decisions/llms.txt")
	adr, err := os.ReadFile(h.path("docs/decisions/llms.txt"))
	require.NoError(t, err)
	assert.Contains(t, string(adr), "[One call](one.md): One call.")
	index, err = os.ReadFile(h.path("docs/llms.txt"))
	require.NoError(t, err)
	assert.Contains(t, string(index), "[Decision map](decisions/llms.txt): Listed in its own map.")
	assert.NotContains(t, string(index), "[One call]")
}

func TestDocsGenerate(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	require.NoError(t, fsx.WriteFile(h.path("good-vibes.toml"), []byte(`
[docs.generated.one]
run = ["sh", "-c", "echo fresh"]
`)))
	doc := cliDoc + `
<!-- good-vibes:generated one -->
stale
<!-- good-vibes:end one -->
`
	require.NoError(t, fsx.WriteFile(h.path("docs/concepts/flow.md"), []byte(doc)))

	err := h.run("docs", "generate", "--check")
	require.ErrorIs(t, err, cli.ErrFindings)
	assert.Contains(t, h.out.String(), "region \"one\" is out of date")
	assert.Contains(t, h.out.String(), "good-vibes docs generate one")
	stale, err := os.ReadFile(h.path("docs/concepts/flow.md"))
	require.NoError(t, err)
	assert.Contains(t, string(stale), "stale")

	out := h.mustRun("docs", "generate")
	assert.Contains(t, out, "wrote docs/concepts/flow.md")
	assert.Contains(t, out, "ok")

	generated, err := os.ReadFile(h.path("docs/concepts/flow.md"))
	require.NoError(t, err)
	assert.Contains(t, string(generated), "fresh")
	assert.NotContains(t, string(generated), "stale")

	out = h.mustRun("docs", "generate")
	assert.Contains(t, out, "ok")
	assert.NotContains(t, out, "wrote ")
}

func TestFixWritesGeneratedRegionAndIndex(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	require.NoError(t, fsx.WriteFile(h.path("good-vibes.toml"), []byte(`
[docs.generated.one]
run = ["sh", "-c", "echo fresh"]
`)))
	doc := cliDoc + `
<!-- good-vibes:generated one -->
stale
<!-- good-vibes:end one -->
`
	require.NoError(t, fsx.WriteFile(h.path("docs/concepts/flow.md"), []byte(doc)))
	require.NoError(t, fsx.WriteFile(h.path("docs/llms.txt"), []byte("stale index\n")))

	out := h.mustRun("fix")
	assert.Contains(t, out, "wrote docs/concepts/flow.md")
	assert.Contains(t, out, "wrote docs/llms.txt")
	generated, err := os.ReadFile(h.path("docs/concepts/flow.md"))
	require.NoError(t, err)
	assert.Contains(t, string(generated), "fresh")
	assert.NotContains(t, string(generated), "stale")

	out = h.mustRun("fix")
	assert.Contains(t, out, "ok")
	assert.NotContains(t, out, "wrote ")
}

func TestFixStageStagesDerivedFileAndLeavesUnstagedEdit(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.git("init", "-q")
	h.git("config", "user.email", "test@example.com")
	h.git("config", "user.name", "Test")
	require.NoError(t, fsx.WriteFile(h.path("good-vibes.toml"), []byte(`
[docs.generated.one]
run = ["sh", "-c", "echo fresh"]
`)))
	doc := cliDoc + `
<!-- good-vibes:generated one -->
stale
<!-- good-vibes:end one -->
`
	require.NoError(t, fsx.WriteFile(h.path("docs/concepts/flow.md"), []byte(doc)))
	require.NoError(t, fsx.WriteFile(h.path("docs/llms.txt"), []byte("stale index\n")))
	h.git("add", "-A")
	h.git("commit", "-q", "-m", "base")
	// The doc's hand edit is unstaged, so the fix must not sweep it into the
	// index; the derived index file is always safe to stage.
	require.NoError(t, fsx.WriteFile(h.path("docs/concepts/flow.md"), []byte(doc+"\nA hand edit.\n")))

	out := h.mustRun("fix", "--stage")
	assert.Contains(t, out, "wrote docs/concepts/flow.md")
	assert.Contains(t, out, "wrote docs/llms.txt")
	assert.Contains(t, out, "left unstaged: docs/concepts/flow.md")

	staged := h.gitOutput("diff", "--cached", "--name-only")
	assert.Contains(t, staged, "docs/llms.txt")
	assert.NotContains(t, staged, "docs/concepts/flow.md")
}

func TestDocsGenerateWritesOtherRegionsWhenAGeneratorFails(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	require.NoError(t, fsx.WriteFile(h.path("good-vibes.toml"), []byte(`
[docs.generated.fresh]
run = ["sh", "-c", "echo fresh"]

[docs.generated.broken]
run = ["sh", "-c", "echo boom >&2; exit 3"]
`)))
	doc := cliDoc + `
<!-- good-vibes:generated fresh -->
stale
<!-- good-vibes:end fresh -->

<!-- good-vibes:generated broken -->
still broken
<!-- good-vibes:end broken -->
`
	require.NoError(t, fsx.WriteFile(h.path("docs/concepts/flow.md"), []byte(doc)))

	err := h.run("docs", "generate")

	require.ErrorIs(t, err, cli.ErrFindings)
	assert.Contains(t, h.out.String(), "wrote docs/concepts/flow.md")
	assert.Contains(t, h.out.String(), `region "broken" could not render`)
	assert.Contains(t, h.out.String(), "boom")
	written, err := os.ReadFile(h.path("docs/concepts/flow.md"))
	require.NoError(t, err)
	assert.Contains(t, string(written), "fresh")
	assert.NotContains(t, string(written), "stale")
	assert.Contains(t, string(written), "still broken",
		"a failed generator leaves its region body alone")
}

func TestDocsGenerateNames(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	require.NoError(t, fsx.WriteFile(h.path("good-vibes.toml"), []byte(`
[docs.generated.one]
run = ["sh", "-c", "echo fresh"]

[docs.generated.two]
run = ["sh", "-c", "echo other"]
`)))
	doc := cliDoc + `
<!-- good-vibes:generated one -->
stale one
<!-- good-vibes:end one -->

<!-- good-vibes:generated two -->
stale two
<!-- good-vibes:end two -->
`
	require.NoError(t, fsx.WriteFile(h.path("docs/concepts/flow.md"), []byte(doc)))

	out := h.mustRun("docs", "generate", "one")
	assert.Contains(t, out, "wrote docs/concepts/flow.md")

	generated, err := os.ReadFile(h.path("docs/concepts/flow.md"))
	require.NoError(t, err)
	assert.Contains(t, string(generated), "fresh")
	assert.Contains(t, string(generated), "stale two")

	err = h.run("docs", "generate", "missing")
	require.Error(t, err)
	assert.Contains(t, err.Error(), `unknown generator "missing"`)
	assert.Contains(t, err.Error(), "one, two")
}

func TestCheckIncludesDocs(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	require.NoError(t, fsx.WriteFile(h.path("docs/concepts/flow.md"), []byte(cliDoc)))
	h.mustRun("docs", "index")

	assert.Contains(t, h.mustRun("check"), "ok")

	require.NoError(t, fsx.WriteFile(h.path("docs/concepts/bad.md"), []byte(`---
id: bad
title: Bad
type: concept
---
# Bad
`)))
	out := h.mustRun("check")
	assert.Contains(t, out, `missing summary`)
	assert.Contains(t, out, "llms.txt is out of date")
	assert.Contains(t, out, "3 warning(s)")
}

func TestCheckFailsOnChangedDoc(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	require.NoError(t, fsx.WriteFile(h.path("docs/concepts/bad.md"), []byte(cliDoc)))
	h.git("init", "-q", "-b", "main")
	h.git("add", "-A")
	h.git("commit", "-q", "-m", "base")

	require.NoError(t, fsx.WriteFile(h.path("docs/concepts/bad.md"), []byte(`---
id: bad
title: Bad
type: concept
---
# Bad
`)))

	err := h.run("check")
	require.ErrorIs(t, err, cli.ErrFindings)
	assert.Contains(t, h.out.String(), "missing summary")
	assert.Contains(t, h.out.String(), "error")
}

// git runs a git command in the harness project.
func (h *harness) git(args ...string) {
	h.t.Helper()
	h.gitOutput(args...)
}

// gitOutput runs a git command in the harness project and returns its trimmed
// output.
func (h *harness) gitOutput(args ...string) string {
	h.t.Helper()
	//nolint:gosec // test helper with fixed arguments
	cmd := exec.CommandContext(h.t.Context(), "git", args...)
	cmd.Dir = h.dir
	out, err := cmd.CombinedOutput()
	require.NoError(h.t, err, "git %s: %s", strings.Join(args, " "), out)
	return strings.TrimSpace(string(out))
}

func TestDone(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.mustRun("propose", "rate-limit-api")
	require.NoError(t, fsx.WriteFile(h.path("changes/rate-limit-api/proposal.md"), []byte(`---
slug: rate-limit-api
status: designed
created: 2026-10-20
---
# Rate limit the API

## Context

Clients hammer the API. One client can starve everyone else.

## Goals and non-goals

Add per-key limits. Start with a fixed window. Non-goal: distributed consensus.

## Decision

Add per-key limits. Start with a fixed window.
`)))
	require.NoError(t, fsx.WriteFile(h.path("changes/rate-limit-api/design.md"), []byte(
		"# Design\n\n## Context\n\nA.\n\n## Approach\n\nB.\n\n## Verification\n\nV.\n\n## Risks\n\nC.\n\n"+
			"## TODO\n\n### Phase 1: Storage\n- [x] Add the migration\n- [x] Docs: none (internal)\n",
	)))

	err := h.run("done", "rate-limit-api")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no closeout.md")
	require.NoError(t, fsx.WriteFile(h.path("changes/rate-limit-api/closeout.md"), []byte(
		"# Close-out\n\n## Overview\n\n```mermaid\nflowchart LR\n  A --> B\n```\n\n"+
			"## Consequences\n\nKeys need quotas.\n\n## Alternatives considered\n\nNone.\n\n"+
			"## Implementation notes\n\nNone.\n\n## Follow-ups\n\nNone.\n",
	)))

	out := h.mustRun("done", "rate-limit-api")
	assert.Contains(t, out, "wrote    docs/decisions/rate-limit-api.md")
	assert.Contains(t, out, "removed  changes/rate-limit-api")
	assert.FileExists(t, h.path("docs/decisions/rate-limit-api.md"))
	assert.NoDirExists(t, h.path("changes/rate-limit-api"))
	assert.NoDirExists(t, h.path("changes/archive"))

	adr, err := os.ReadFile(h.path("docs/decisions/rate-limit-api.md"))
	require.NoError(t, err)
	assert.Contains(t, string(adr), "id: adr-rate-limit-api")
	assert.Contains(t, string(adr), "type: decision")
	assert.Contains(t, string(adr), "summary: Add per-key limits.")
	assert.Contains(t, string(adr), "## Context")
	assert.Contains(t, string(adr), "## Consequences\n\nKeys need quotas.")
	assert.NotContains(t, string(adr), "last_verified")

	assert.Contains(t, h.mustRun("status"), "no active changes")
}

func TestDoneCleansUpRunState(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	_, run := finishedWorktreeRun(t, h)

	plans, err := orchestrate.CommitPlans(run, orchestrate.PerTask, nil)
	require.NoError(t, err)
	_, err = gitx.New(h.dir).Replay(run.Branch, run.Base, plans, false)
	require.NoError(t, err)
	h.git("merge", "--ff-only", run.Branch)

	require.NoError(t, fsx.WriteFile(
		h.path("changes", "rate-limit-api", "design.md"),
		[]byte(strings.ReplaceAll(landingDesign, "- [ ]", "- [x]")),
	))
	require.NoError(t, fsx.WriteFile(
		h.path("changes", "rate-limit-api", "closeout.md"),
		[]byte("# Close-out\n\n## Overview\n\n```mermaid\nflowchart LR\n  A --> B\n```\n\n"+
			"## Consequences\n\nA.\n\n## Alternatives considered\n\nB.\n\n"+
			"## Implementation notes\n\nC.\n\n## Follow-ups\n\nD.\n"),
	))

	h.mustRun("done", "rate-limit-api")

	assert.NoDirExists(t, run.Worktree, "the leftover worktree is removed")
	assert.Empty(
		t,
		gitIn(t, h.dir, "for-each-ref", "--format=%(refname)", "refs/good-vibes/rate-limit-api/"),
		"checkpoint refs are deleted",
	)
	assert.Empty(t, gitIn(t, h.dir, "branch", "--list", run.Branch), "the merged branch is deleted")
}

func TestDoneCleansUpLaneWorktreesAndBranches(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	base, run := finishedWorktreeRun(t, h)
	laneDir := h.path(".good-vibes", "worktrees", "rate-limit-api-p1")
	laneBranch := run.Branch + "-p1"
	_, err := gitx.New(h.dir).EnsureWorktree(laneDir, laneBranch, base)
	require.NoError(t, err)

	plans, err := orchestrate.CommitPlans(run, orchestrate.PerTask, nil)
	require.NoError(t, err)
	_, err = gitx.New(h.dir).Replay(run.Branch, run.Base, plans, false)
	require.NoError(t, err)
	h.git("merge", "--ff-only", run.Branch)

	require.NoError(t, fsx.WriteFile(
		h.path("changes", "rate-limit-api", "design.md"),
		[]byte(strings.ReplaceAll(landingDesign, "- [ ]", "- [x]")),
	))
	require.NoError(t, fsx.WriteFile(
		h.path("changes", "rate-limit-api", "closeout.md"),
		[]byte("# Close-out\n\n## Overview\n\n```mermaid\nflowchart LR\n  A --> B\n```\n\n"+
			"## Consequences\n\nA.\n\n## Alternatives considered\n\nB.\n\n"+
			"## Implementation notes\n\nC.\n\n## Follow-ups\n\nD.\n"),
	))

	h.mustRun("done", "rate-limit-api")

	assert.NoDirExists(t, laneDir, "the leftover lane worktree is removed")
	assert.Empty(t, gitIn(t, h.dir, "branch", "--list", laneBranch), "the lane branch is deleted")
}

func TestDoneRefusesUnfinished(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.mustRun("propose", "rate-limit-api")
	require.NoError(t, fsx.WriteFile(h.path("changes/rate-limit-api/design.md"), []byte(
		"# Design\n\n## Context\n\n## Approach\n\n## Risks\n\n"+
			"## TODO\n\n### Phase 1: One\n- [ ] task\n- [ ] Docs: none (n/a)\n",
	)))

	err := h.run("done", "rate-limit-api")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "tasks done")
	assert.NoFileExists(t, h.path("docs/decisions/rate-limit-api.md"))

	h.mustRun("done", "rate-limit-api", "--force")
	assert.FileExists(t, h.path("docs/decisions/rate-limit-api.md"))
}

func TestDoneClosesCloseoutWithDraftFrontMatter(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.mustRun("propose", "rate-limit-api")
	require.NoError(t, fsx.WriteFile(h.path("changes/rate-limit-api/design.md"), []byte(
		"# Design\n\n## Context\n\n## Approach\n\n## Risks\n\n"+
			"## TODO\n\n### Phase 1: One\n- [x] task\n- [x] Docs: none (n/a)\n",
	)))
	require.NoError(t, fsx.WriteFile(h.path("changes/rate-limit-api/closeout.md"), []byte(
		"---\ndraft: true\n---\n\n# Close-out\n\n## Overview\n\n```mermaid\nflowchart LR\n  A --> B\n```\n\n"+
			"## Consequences\n\nA.\n\n## Alternatives considered\n\nB.\n\n"+
			"## Implementation notes\n\nC.\n\n## Follow-ups\n\nD.\n",
	)))

	h.mustRun("done", "rate-limit-api")
	assert.NoDirExists(t, h.path("changes/rate-limit-api"))
	assert.FileExists(t, h.path("docs/decisions/rate-limit-api.md"))
	adr, err := os.ReadFile(h.path("docs/decisions/rate-limit-api.md"))
	require.NoError(t, err)
	assert.NotContains(t, string(adr), "draft: true")
}

func TestDoneRefusesUnapprovedGateAndOpenReviews(t *testing.T) {
	t.Parallel()

	setup := func(t *testing.T, design, gateStage string) *harness {
		t.Helper()
		h := newHarness(t)
		h.mustRun("init")
		h.mustRun("propose", "rate-limit-api")
		require.NoError(t, fsx.WriteFile(h.path("changes/rate-limit-api/design.md"), []byte(design)))
		require.NoError(t, fsx.WriteFile(h.path("changes/rate-limit-api/closeout.md"), []byte(
			"# Close-out\n\n## Overview\n\n```mermaid\nflowchart LR\n  A --> B\n```\n\n"+
				"## Consequences\n\nA.\n\n## Alternatives considered\n\nB.\n\n"+
				"## Implementation notes\n\nC.\n\n## Follow-ups\n\nD.\n",
		)))
		if gateStage != "" {
			store := orchestrate.NewStore(h.dir)
			run, err := store.New("rate-limit-api", "careful", fixedNow)
			require.NoError(t, err)
			run.Status = orchestrate.Done
			run.Gate = &orchestrate.GateState{Stage: gateStage}
			require.NoError(t, store.Save(run))
		}
		return h
	}

	doneDesign := "# Design\n\n## Context\n\n## Approach\n\n## Risks\n\n" +
		"## TODO\n\n### Phase 1: One\n- [x] task\n- [x] Docs: none (n/a)\n"

	t.Run("unapproved gate refuses without force", func(t *testing.T) {
		t.Parallel()
		h := setup(t, doneDesign, orchestrate.GateStageReview)
		err := h.run("done", "rate-limit-api")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "has not passed the final gate")
		assert.Contains(t, err.Error(), "good-vibes implement rate-limit-api --run ")
		assert.NoFileExists(t, h.path("docs/decisions/rate-limit-api.md"))

		h.mustRun("done", "rate-limit-api", "--force")
		assert.FileExists(t, h.path("docs/decisions/rate-limit-api.md"))
	})

	t.Run("open reviews refuse without force", func(t *testing.T) {
		t.Parallel()
		design := doneDesign + "\n## Reviews\n\n- [ ] Final review: claude\n"
		h := setup(t, design, orchestrate.GateStageApproved)
		err := h.run("done", "rate-limit-api")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "0 of 1 reviews passed")
		assert.NoFileExists(t, h.path("docs/decisions/rate-limit-api.md"))

		h.mustRun("done", "rate-limit-api", "--force")
		assert.FileExists(t, h.path("docs/decisions/rate-limit-api.md"))
	})

	t.Run("approved gate and passed reviews succeed", func(t *testing.T) {
		t.Parallel()
		design := doneDesign + "\n## Reviews\n\n- [x] Final review: claude\n"
		h := setup(t, design, orchestrate.GateStageApproved)
		h.mustRun("done", "rate-limit-api")
		assert.FileExists(t, h.path("docs/decisions/rate-limit-api.md"))
	})
}

func TestDoneRefusesADRIDCollision(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.mustRun("propose", "rate-limit-api")
	require.NoError(t, fsx.WriteFile(h.path("changes/rate-limit-api/design.md"), []byte(
		"# Design\n\n## Context\n\n## Approach\n\n## Risks\n\n"+
			"## TODO\n\n### Phase 1: One\n- [x] task\n- [x] Docs: none (n/a)\n",
	)))
	require.NoError(t, fsx.WriteFile(h.path("docs/concepts/other.md"), []byte(`---
id: adr-rate-limit-api
title: Other
type: concept
summary: A doc that already owns the ADR id.
---
# Other
`)))

	err := h.run("done", "rate-limit-api")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "already used by docs/concepts/other.md")
	assert.DirExists(t, h.path("changes/rate-limit-api"))
	assert.NoFileExists(t, h.path("docs/decisions/rate-limit-api.md"))
}

// doneChange writes a finished change with a close-out into the harness project.
func doneChange(t *testing.T, h *harness, slug string, depends ...string) {
	t.Helper()
	meta := "---\nslug: " + slug + "\nstatus: designed\ncreated: 2026-10-20\n"
	if len(depends) > 0 {
		meta += "depends_on: [" + strings.Join(depends, ", ") + "]\n"
	}
	meta += "---\n# " + slug + "\n\n## Context\n\nClients hammer the API.\n\n" +
		"## Goals and non-goals\n\nAdd limits.\n\n## Decision\n\nAdd per-key limits.\n"
	require.NoError(t, fsx.WriteFile(h.path("changes", slug, "proposal.md"), []byte(meta)))
	require.NoError(t, fsx.WriteFile(h.path("changes", slug, "design.md"), []byte(
		"# Design\n\n## Context\n\nA.\n\n## Approach\n\nB.\n\n## Verification\n\nV.\n\n## Risks\n\nC.\n\n"+
			"## TODO\n\n### Phase 1: One\n- [x] task\n- [x] Docs: none (n/a)\n",
	)))
	require.NoError(t, fsx.WriteFile(h.path("changes", slug, "closeout.md"), []byte(
		"# Close-out\n\n## Overview\n\n```mermaid\nflowchart LR\n  A --> B\n```\n\n"+
			"## Consequences\n\nA.\n\n## Alternatives considered\n\nB.\n\n"+
			"## Implementation notes\n\nC.\n\n## Follow-ups\n\nD.\n",
	)))
}

func TestDoneRefreshesExistingDocsIndex(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	doneChange(t, h, "rate-limit-api")
	require.NoError(t, fsx.WriteFile(h.path("docs", "llms.txt"), []byte("stale\n")))

	h.mustRun("done", "rate-limit-api")

	index, err := os.ReadFile(h.path("docs", "llms.txt"))
	require.NoError(t, err)
	assert.Contains(t, string(index), "decisions/llms.txt")
	assert.NotContains(t, string(index), "stale")
	decisionsIndex, err := os.ReadFile(h.path("docs", "decisions", "llms.txt"))
	require.NoError(t, err)
	assert.Contains(t, string(decisionsIndex), "rate-limit-api.md")
	assert.NotContains(t, string(decisionsIndex), "stale")

	loaded, err := config.Load(config.Options{
		Dir:            h.dir,
		UserConfigPath: filepath.Join(h.dir, "no-user-config.toml"),
		Environ:        []string{},
	})
	require.NoError(t, err)
	tree := docs.NewTree(h.dir, loaded.Config.Docs)
	scan, err := tree.Scan()
	require.NoError(t, err)
	assert.Empty(t, tree.StaleIndexes(scan, gitx.New(h.dir).ProjectName(), loaded.Config.Docs.Nav))
}

func TestDoneClosesBatchInDependencyOrder(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	doneChange(t, h, "a")
	doneChange(t, h, "b", "a")
	doneChange(t, h, "c")

	out := h.mustRun("done", "c", "b", "a")
	assert.Less(t, strings.Index(out, "removed  changes/c"),
		strings.Index(out, "removed  changes/a"), "unrelated changes keep argument order")
	assert.Less(t, strings.Index(out, "removed  changes/a"),
		strings.Index(out, "removed  changes/b"), "a dependency closes before its dependent")
	for _, slug := range []string{"a", "b", "c"} {
		assert.FileExists(t, h.path("docs/decisions", slug+".md"))
		assert.NoDirExists(t, h.path("changes", slug))
	}
}

func TestDoneBatchNamesEveryProblem(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	doneChange(t, h, "ready")
	doneChange(t, h, "unfinished")
	require.NoError(t, fsx.WriteFile(h.path("changes/unfinished/design.md"), []byte(
		"# Design\n\n## Context\n\nA.\n\n## Approach\n\nB.\n\n## Risks\n\nC.\n\n"+
			"## TODO\n\n### Phase 1: One\n- [ ] task\n- [ ] Docs: none (n/a)\n",
	)))
	doneChange(t, h, "no-closeout")
	require.NoError(t, os.Remove(h.path("changes/no-closeout/closeout.md")))
	doneChange(t, h, "unfinished-run")
	store := orchestrate.NewStore(h.dir)
	_, err := store.New("unfinished-run", "careful", fixedNow)
	require.NoError(t, err)
	doneChange(t, h, "id-clash")
	require.NoError(t, fsx.WriteFile(h.path("docs/concepts/other.md"), []byte(`---
id: adr-id-clash
title: Other
type: concept
summary: A doc that already owns the ADR id.
---
# Other
`)))

	err = h.run("done", "ready", "unfinished", "no-closeout", "unfinished-run", "id-clash")
	require.ErrorIs(t, err, cli.ErrNothingClosed)
	out := h.out.String()
	assert.Contains(t, out, "unfinished:\n  - unfinished-tasks: change \"unfinished\" has 0 of 2 tasks done")
	assert.Contains(t, out, "no-closeout:\n  - close-out: change \"no-closeout\" has no closeout.md")
	assert.Contains(t, out, "unfinished-run:\n  - unfinished-run: run ")
	assert.Contains(t, out, "is unfinished for \"unfinished-run\"")
	assert.Contains(
		t,
		out,
		"id-clash:\n  - doc-id-clash: doc id \"adr-id-clash\" is already used by docs/concepts/other.md",
	)
	assert.Contains(t, out, "nothing closed: 4 of 5 changes are not ready")
	assert.Less(t, strings.Index(out, "unfinished:\n"), strings.Index(out, "no-closeout:\n"),
		"blocks follow argument order")
	for _, slug := range []string{"ready", "unfinished", "no-closeout", "unfinished-run", "id-clash"} {
		assert.DirExists(t, h.path("changes", slug), "%s is still open", slug)
		assert.NoFileExists(t, h.path("docs/decisions", slug+".md"))
	}
}

func TestDoneBatchRefusesCycle(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	doneChange(t, h, "a", "b")
	doneChange(t, h, "b", "a")

	err := h.run("done", "a", "b")
	require.ErrorIs(t, err, cli.ErrNothingClosed)
	out := h.out.String()
	assert.Contains(t, out, "dependency cycle: a -> b -> a")
	assert.Contains(t, out, "nothing closed: 2 of 2 changes are not ready")
	assert.DirExists(t, h.path("changes/a"))
	assert.DirExists(t, h.path("changes/b"))
	assert.NoFileExists(t, h.path("docs/decisions/a.md"))
}

func TestDoneBatchRefusesDuplicateSlug(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	doneChange(t, h, "a")

	err := h.run("done", "a", "a")
	require.ErrorIs(t, err, cli.ErrNothingClosed)
	out := h.out.String()
	assert.Contains(t, out, `change "a" is listed twice; close it once`)
	assert.Contains(t, out, "nothing closed: 1 of 2 changes is not ready")
	assert.DirExists(t, h.path("changes/a"))
	assert.NoFileExists(t, h.path("docs/decisions/a.md"))
}

func TestDoneBatchForceClosesEveryChange(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	doneChange(t, h, "unfinished-tasks")
	require.NoError(t, fsx.WriteFile(h.path("changes/unfinished-tasks/design.md"), []byte(
		"# Design\n\n## Context\n\nA.\n\n## Approach\n\nB.\n\n## Risks\n\nC.\n\n"+
			"## TODO\n\n### Phase 1: One\n- [ ] task\n- [ ] Docs: none (n/a)\n",
	)))
	doneChange(t, h, "no-closeout")
	require.NoError(t, os.Remove(h.path("changes/no-closeout/closeout.md")))

	out := h.mustRun("done", "unfinished-tasks", "no-closeout", "--force")
	assert.Contains(
		t,
		out,
		"forced: skipped area, unfinished-tasks, open-reviews, missing close-out, existing-ADR, final-gate",
	)
	assert.FileExists(t, h.path("docs/decisions/unfinished-tasks.md"))
	assert.FileExists(t, h.path("docs/decisions/no-closeout.md"))
	assert.NoDirExists(t, h.path("changes/unfinished-tasks"))
	assert.NoDirExists(t, h.path("changes/no-closeout"))
}

func TestDoneReportsWhatClosedWhenAWriteFails(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	doneChange(t, h, "a")
	doneChange(t, h, "b", "a")
	// A folder where the ADR goes makes the write fail after planning passed.
	require.NoError(t, fsx.MkdirAll(h.path("docs/decisions/a.md")))

	err := h.run("done", "b", "a", "--force")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "closed: none; not closed: a, b")
	assert.DirExists(t, h.path("changes/a"))
	assert.DirExists(t, h.path("changes/b"))
}

func TestDoneBatchReportsCleanupErrorAndClosesTheRest(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.git("init", "-q", "-b", "main")
	doneChange(t, h, "a")
	doneChange(t, h, "b")

	// A run record whose worktree folder is not a real worktree makes cleanup
	// fail for a alone.
	worktree := h.path(".good-vibes", "worktrees", "a")
	require.NoError(t, fsx.MkdirAll(worktree))
	store := orchestrate.NewStore(h.dir)
	run, err := store.New("a", "careful", fixedNow)
	require.NoError(t, err)
	run.Status = orchestrate.Done
	run.Gate = &orchestrate.GateState{Stage: orchestrate.GateStageApproved}
	run.Worktree = worktree
	run.Branch = "change/a"
	require.NoError(t, store.Save(run))

	err = h.run("done", "a", "b")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "closed a, b, but cleanup failed")
	assert.Contains(t, err.Error(), "a: remove worktree")
	assert.FileExists(t, h.path("docs/decisions/a.md"))
	assert.FileExists(t, h.path("docs/decisions/b.md"))
	assert.NoDirExists(t, h.path("changes/a"))
	assert.NoDirExists(t, h.path("changes/b"))
}

func TestDoneCapturesProvenanceFromRunDiff(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.git("init", "-q", "-b", "main")
	require.NoError(t, fsx.WriteFile(h.path("docs/concepts/limits.md"), []byte(
		"---\nid: limits\ntitle: Limits\ntype: concept\nsummary: API limits.\n---\n\n# Limits\n",
	)))
	require.NoError(t, fsx.WriteFile(h.path("docs/reference/config.md"), []byte(
		"---\nid: config-ref\ntitle: Config\ntype: reference\nsummary: Config keys.\n---\n\n# Config\n",
	)))
	h.git("add", "-A")
	h.git("commit", "-m", "initial docs")
	base, err := gitx.New(h.dir).Head()
	require.NoError(t, err)

	h.git("checkout", "-b", "change/rate-limit-api")
	require.NoError(t, fsx.WriteFile(h.path("internal/api/handler.go"), []byte("package api\n")))
	require.NoError(t, fsx.WriteFile(h.path("internal/api/router.go"), []byte("package api\n")))
	require.NoError(t, fsx.WriteFile(h.path("go.mod"), []byte("module example.com/test\n")))
	require.NoError(t, fsx.WriteFile(h.path("docs/concepts/limits.md"), []byte(
		"---\nid: limits\ntitle: Limits\ntype: concept\nsummary: Updated API limits.\n---\n\n# Limits\n",
	)))
	require.NoError(t, fsx.WriteFile(h.path(".good-vibes/runs/note.txt"), []byte("run artifact\n")))
	doneChange(t, h, "rate-limit-api")
	require.NoError(t, fsx.WriteFile(h.path("changes/rate-limit-api/summary.md"), []byte(
		"---\nslug: rate-limit-api\noutcome: done\n---\n\n# Run summary\n\n## Docs checked\n\n"+
			"- docs/reference/config.md — still true: ok\n",
	)))
	h.git("add", "-A")
	h.git("commit", "-m", "implement rate-limit-api")
	h.git("checkout", "-")
	h.git("merge", "--ff-only", "change/rate-limit-api")

	store := orchestrate.NewStore(h.dir)
	run, err := store.New("rate-limit-api", "careful", fixedNow)
	require.NoError(t, err)
	run.Status = orchestrate.Done
	run.Base = base
	run.Branch = "change/rate-limit-api"
	run.Gate = &orchestrate.GateState{Stage: orchestrate.GateStageApproved}
	require.NoError(t, store.Save(run))

	h.mustRun("done", "rate-limit-api")

	doc, err := docs.Load(h.path("docs/decisions/rate-limit-api.md"))
	require.NoError(t, err)
	assert.Equal(t, []string{"go.mod", "internal/api"}, doc.Meta.Touched)
	assert.Equal(t, []string{"config-ref", "limits"}, doc.Meta.Related)
}

func TestDoneFallsBackToHandoffFilesTouched(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	require.NoError(t, fsx.WriteFile(h.path("docs/concepts/limits.md"), []byte(
		"---\nid: limits\ntitle: Limits\ntype: concept\nsummary: API limits.\n---\n\n# Limits\n",
	)))
	doneChange(t, h, "rate-limit-api")
	require.NoError(t, fsx.WriteFile(h.path("changes/rate-limit-api/handoffs/phase-1.md"), []byte(
		"# Phase 1\n\n## Done\n\n- Added store.\n\n## Files touched\n\n"+
			"- `internal/store/store.go`\n- `changes/rate-limit-api/design.md`\n",
	)))
	require.NoError(t, fsx.WriteFile(h.path("changes/rate-limit-api/handoffs/phase-2.md"), []byte(
		"# Phase 2\n\n**Done**\n- Updated docs.\n\n**Files touched**\n"+
			"- docs/concepts/limits.md — updated\n- internal/api/handler.go (new)\n\n**Next-phase notes**\nNone.\n",
	)))

	h.mustRun("done", "rate-limit-api")

	doc, err := docs.Load(h.path("docs/decisions/rate-limit-api.md"))
	require.NoError(t, err)
	assert.Equal(t, []string{"internal/api", "internal/store"}, doc.Meta.Touched)
	assert.Equal(t, []string{"limits"}, doc.Meta.Related)
}

func TestHooksPrintManagers(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		"lefthook":   "pre-commit:",
		"pre-commit": "repo: local",
		"husky":      ".husky/pre-push",
	}
	for name, marker := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := newHarness(t)
			out := h.mustRun("hooks", "print", name)
			assert.Contains(t, out, "good-vibes fix --fast --stage")
			assert.Contains(t, out, "good-vibes check --fast")
			assert.Contains(t, out, "good-vibes check")
			assert.Contains(t, out, marker)
		})
	}
}

func TestHooksPrintAll(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	out := h.mustRun("hooks", "print")

	assert.Contains(t, out, "# lefthook")
	assert.Contains(t, out, "# pre-commit")
	assert.Contains(t, out, "# husky")
}

func TestHooksPrintRejectsUnknownManager(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	err := h.run("hooks", "print", "overcommit")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unknown hook manager")
}

func TestDocsIndexInWorktreeUsesMainName(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	require.NoError(t, fsx.WriteFile(h.path("docs/concepts/flow.md"), []byte(cliDoc)))
	h.git("init", "-q", "-b", "main")
	h.git("add", "-A")
	h.git("commit", "-q", "-m", "base")

	mainDir := h.dir
	worktree := filepath.Join(t.TempDir(), "run")
	h.git("worktree", "add", "-b", "gv/test", worktree, "HEAD")
	h.dir = worktree

	h.mustRun("docs", "index")
	index, err := os.ReadFile(filepath.Join(worktree, "docs", "llms.txt")) //nolint:gosec // test temp dir
	require.NoError(t, err)
	assert.Contains(t, string(index), "# "+filepath.Base(mainDir))
	assert.NotContains(t, string(index), "# "+filepath.Base(worktree))

	out := h.mustRun("check")
	assert.NotContains(t, out, "llms.txt is out of date")
}

const watchDesign = `# Design: Rate limit the API

## Context

Traffic is uneven.

## Approach

Count per key.

## Risks

Limits can be too tight.

## TODO

### Phase 1: Storage

- [ ] First task
- [ ] Docs: none (test)
`

// writeWatchRun creates a run for watch tests.
func writeWatchRun(t *testing.T, h *harness, slug string, status orchestrate.Status) *orchestrate.Run {
	t.Helper()
	require.NoError(t, fsx.WriteFile(h.path("changes", slug, "design.md"), []byte(watchDesign)))
	store := orchestrate.NewStore(h.dir)
	run, err := store.New(slug, "careful", fixedNow)
	require.NoError(t, err)
	run.Status = status
	run.Branch = slug
	run.Verify = "passed"
	run.Checkpoints = []orchestrate.Checkpoint{{Name: "task-1"}}
	require.NoError(t, store.Save(run))
	require.NoError(t, fsx.WriteFile(
		filepath.Join(store.Dir(run.ID), "worker-p1-t1-r1.log"),
		[]byte("worker output\n"),
	))
	return run
}

func TestWatchOnce(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	writeWatchRun(t, h, "rate-limit-api", orchestrate.Running)

	out := h.mustRun("watch", "rate-limit-api", "--once")
	assert.Contains(t, out, "good-vibes watch  rate-limit-api")
	assert.Contains(t, out, "First task")
	assert.Contains(t, out, "verify    passed")
	assert.Contains(t, out, "1 checkpoint(s)")
	assert.Contains(t, out, "worker output")
	assert.NotContains(t, out, "\x1b[", "a non-terminal gets a plain frame")

	out = h.mustRun("watch", "rate-limit-api", "--once", "--width", "20")
	assert.Contains(t, out, "…")
}

func TestWatchWithoutSlug(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	writeWatchRun(t, h, "rate-limit-api", orchestrate.Running)

	out := h.mustRun("watch", "--once")
	assert.Contains(t, out, "rate-limit-api")

	writeWatchRun(t, h, "other-change", orchestrate.Stopped)
	err := h.run("watch", "--once")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "several runs are unfinished")
	assert.Contains(t, err.Error(), "pass a change slug")
	assert.Contains(t, err.Error(), "rate-limit-api")
	assert.Contains(t, err.Error(), "other-change")
}

func TestWatchNamedRun(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	older := writeWatchRun(t, h, "rate-limit-api", orchestrate.Stopped)
	newer := writeWatchRun(t, h, "rate-limit-api", orchestrate.Running)

	out := h.mustRun("watch", "--run", older.ID, "--once")
	assert.Contains(t, out, older.ID)
	assert.NotContains(t, out, newer.ID)

	out = h.mustRun("watch", "rate-limit-api", "--run", older.ID, "--once")
	assert.Contains(t, out, older.ID)

	err := h.run("watch", "other-change", "--run", older.ID, "--once")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "belongs to")
}

func TestWatchNoRun(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	err := h.run("watch", "missing", "--once")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "has no run")

	err = h.run("watch", "--once")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no unfinished runs")
}

func TestWatchDoneRunAndFlags(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	writeWatchRun(t, h, "rate-limit-api", orchestrate.Done)

	out := h.mustRun("watch", "rate-limit-api", "--once")
	assert.Contains(t, out, "done")

	out = h.mustRun("watch", "rate-limit-api", "--hold")
	assert.Contains(t, out, "done", "a still watcher prints one frame and returns even with hold")

	err := h.run("watch", "rate-limit-api", "--once", "--interval", "0s")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "--interval")

	err = h.run("watch", "rate-limit-api", "--once", "--lines", "0")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "--lines")

	err = h.run("watch", "rate-limit-api", "--once", "--width", "10")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "--width")
}

func TestStatusShowsReviewCounts(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()

	table := h.mustRun("status")
	assert.NotContains(t, table, "reviews")
	assert.NotContains(t, table, "gate: unapproved")

	detail := h.mustRun("status", "rate-limit-api")
	assert.NotContains(t, detail, "reviews:")

	designPath := h.path("changes", "rate-limit-api", "design.md")
	body, err := os.ReadFile(designPath) //nolint:gosec // test temp fixture
	require.NoError(t, err)
	withOpenReviews := string(body) + "\n## Reviews\n\n- [x] Phase 1 review: claude\n- [ ] Final review: opencode\n"
	require.NoError(t, fsx.WriteFile(designPath, []byte(withOpenReviews)))

	table = h.mustRun("status")
	assert.Contains(t, table, "(reviews 1/2)")

	detail = h.mustRun("status", "rate-limit-api")
	assert.Contains(t, detail, "reviews: 1/2 passed")

	withPassedReviews := string(body) + "\n## Reviews\n\n- [x] Phase 1 review: claude\n- [x] Final review: opencode\n"
	require.NoError(t, fsx.WriteFile(designPath, []byte(withPassedReviews)))

	table = h.mustRun("status")
	assert.NotContains(t, table, "(reviews")

	detail = h.mustRun("status", "rate-limit-api")
	assert.Contains(t, detail, "reviews: 2/2 passed")

	// Without ## Reviews, an unapproved final gate still surfaces in the table.
	require.NoError(t, fsx.WriteFile(designPath, body))
	run := writeWatchRun(t, h, "rate-limit-api", orchestrate.Stopped)
	run.Gate = &orchestrate.GateState{Stage: orchestrate.GateStageReview}
	store := orchestrate.NewStore(h.dir)
	require.NoError(t, store.Save(run))

	table = h.mustRun("status")
	assert.Contains(t, table, "(gate: unapproved)")
}
