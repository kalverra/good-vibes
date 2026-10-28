package cli_test

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/cli"
	"github.com/kalverra/good-vibes/internal/fsx"
)

var fixedNow = time.Date(2026, 10, 28, 12, 0, 0, 0, time.UTC)

// harness runs commands against a temp project with a fixed clock.
type harness struct {
	t       *testing.T
	dir     string
	out     *bytes.Buffer
	version string
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	dir := t.TempDir()
	return &harness{t: t, dir: dir, out: &bytes.Buffer{}, version: "0.1.0"}
}

func (h *harness) run(args ...string) error {
	h.t.Helper()
	h.out.Reset()
	dir := h.dir
	root := cli.New(cli.App{
		Version:    h.version,
		Stdout:     h.out,
		Stderr:     h.out,
		Environ:    []string{},
		UserConfig: filepath.Join(dir, "no-user-config.toml"),
		Getwd:      func() (string, error) { return dir, nil },
		Now:        func() time.Time { return fixedNow },
	})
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

func TestInitCreatesProject(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	out := h.mustRun("init", "--harness", "claude")

	assert.Contains(t, out, "created  good-vibes.toml")
	assert.Contains(t, out, "created  AGENTS.md")
	assert.Contains(t, out, "created  .agents/skills/propose/SKILL.md")
	assert.Contains(t, out, "linked   .claude/skills/propose")
	assert.FileExists(t, h.path("good-vibes.toml"))
	assert.FileExists(t, h.path("AGENTS.md"))
	assert.FileExists(t, h.path(".agents/skills/docs/SKILL.md"))
	assert.FileExists(t, h.path("changes/archive/.gitkeep"))
	assert.FileExists(t, h.path("docs/runbooks/.gitkeep"))

	target, err := os.Readlink(h.path(".claude/skills/propose"))
	require.NoError(t, err)
	assert.Equal(t, filepath.Join("..", "..", ".agents", "skills", "propose"), target)
}

func TestInitSecondRunSkips(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")

	out := h.mustRun("init")
	assert.Contains(t, out, "skipped  good-vibes.toml (exists)")
	assert.Contains(t, out, "skipped  AGENTS.md (exists)")
}

func TestInitForceOverwrites(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	require.NoError(t, fsx.WriteFile(h.path("AGENTS.md"), []byte("hand edited\n")))

	out := h.mustRun("init", "--force")

	assert.Contains(t, out, "created  AGENTS.md")
	content, err := os.ReadFile(h.path("AGENTS.md"))
	require.NoError(t, err)
	assert.NotEqual(t, "hand edited\n", string(content))
}

func TestInitRejectsUnknownHarness(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	err := h.run("init", "--harness", "jules")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unsupported harness")
}

func TestPropose(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")

	out := h.mustRun("propose", "rate-limit-api")

	assert.Contains(t, out, "created changes/rate-limit-api/proposal.md")
	proposal, err := change.LoadProposal(h.path("changes/rate-limit-api/proposal.md"))
	require.NoError(t, err)
	assert.Equal(t, "Rate Limit Api", change.Title(proposal.Body))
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
	assert.Equal(t, "Rate limit the API", change.Title(proposal.Body))

	err = h.run("propose", "rate-limit-api")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "already exists")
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

	out := h.mustRun("accept", "rate-limit-api", "--by", "adam,sam", "--in", "https://github.com/o/r/pull/3")
	assert.Contains(t, out, "accepted rate-limit-api by adam, sam")

	proposal, err := change.LoadProposal(h.path("changes/rate-limit-api/proposal.md"))
	require.NoError(t, err)
	assert.Equal(t, change.StatusAccepted, proposal.Meta.Status)
	assert.Equal(t, []string{"adam", "sam"}, proposal.Meta.AcceptedBy)
	assert.Equal(t, "https://github.com/o/r/pull/3", proposal.Meta.AcceptedIn)
	assert.Empty(t, proposal.Meta.AcceptanceProblems())
}

func TestAcceptRequiresFlags(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.mustRun("propose", "rate-limit-api")

	err := h.run("accept", "rate-limit-api", "--by", "adam")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "--in")

	err = h.run("accept", "rate-limit-api", "--in", "https://example.com/pr/1")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "--by")
}

func TestDesignScaffoldAndConfirm(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.mustRun("propose", "rate-limit-api")

	out := h.mustRun("design", "rate-limit-api")
	assert.Contains(t, out, "created changes/rate-limit-api/design.md")

	proposal, err := change.LoadProposal(h.path("changes/rate-limit-api/proposal.md"))
	require.NoError(t, err)
	assert.Equal(t, change.StatusProposed, proposal.Meta.Status, "scaffolding must not advance status")

	out = h.mustRun("design", "rate-limit-api")
	assert.Contains(t, out, "rate-limit-api is designed")

	proposal, err = change.LoadProposal(h.path("changes/rate-limit-api/proposal.md"))
	require.NoError(t, err)
	assert.Equal(t, change.StatusDesigned, proposal.Meta.Status)

	out = h.mustRun("design", "rate-limit-api")
	assert.Contains(t, out, "already designed")
}

func TestDesignRejectsBadTodo(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.mustRun("propose", "rate-limit-api")
	h.mustRun("design", "rate-limit-api")
	design := "# Design\n\n## Context\n\n## Approach\n\n## Risks\n\n## TODO\n\n### Phase 1: One\n- [ ] task\n"
	require.NoError(t, fsx.WriteFile(h.path("changes/rate-limit-api/design.md"), []byte(design)))

	err := h.run("design", "rate-limit-api")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "Docs:")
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
	assert.Contains(t, out, "0/2")

	out = h.mustRun("status", "rate-limit-api")
	assert.Contains(t, out, "rate-limit-api: proposed")
	assert.Contains(t, out, "1 phases, 0/2 tasks done")
	assert.Contains(t, out, "next: Phase 1")
}

func TestCheckPasses(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.mustRun("propose", "rate-limit-api")
	h.mustRun("accept", "rate-limit-api", "--by", "adam", "--in", "https://example.com/pr/1")
	h.mustRun("design", "rate-limit-api")

	assert.Contains(t, h.mustRun("check", "rate-limit-api"), "ok")
	assert.Contains(t, h.mustRun("check"), "ok")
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
	assert.Contains(t, h.out.String(), "missing \"## Why\" section")
}

func TestCheckAcceptGate(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.mustRun("propose", "rate-limit-api")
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

func TestConfigShow(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")

	out := h.mustRun("config", "show")
	assert.Contains(t, out, "dir = 'changes'")

	out = h.mustRun("config", "show", "--origin")
	assert.Contains(t, out, `change.dir = "changes"`)
	assert.Contains(t, out, "(project: good-vibes.toml)")
	assert.Contains(t, out, "(default)")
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
	assert.Contains(t, err.Error(), "min_version 9.0.0")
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
	h.mustRun("accept", "rate-limit-api", "--by", "adam", "--in", "https://github.com/o/r/pull/3")
	h.mustRun("design", "rate-limit-api")

	require.NoError(t, fsx.WriteFile(h.path("changes/rate-limit-api/design.md"), []byte(
		"# Design: Rate limit the API\n\n## Context\n\nA.\n\n## Approach\n\nB.\n\n## Risks\n\nC.\n\n"+
			"## TODO\n\n### Phase 1: Storage\n- [ ] Add the migration\n- [ ] Docs: update docs/reference/schema.md\n",
	)))

	h.mustRun("design", "rate-limit-api")
	out := h.mustRun("status", "rate-limit-api")

	assert.Contains(t, out, "rate-limit-api: designed")
	assert.Contains(t, out, "accepted by: adam")
	assert.Contains(t, out, "next: Phase 1: Storage - Add the migration")
	assert.Contains(t, h.mustRun("check"), "ok")
}
