package check_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/check"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/docs"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/gitx"
	"github.com/kalverra/good-vibes/internal/lens"
	"github.com/kalverra/good-vibes/internal/managed"
	"github.com/kalverra/good-vibes/internal/templates"
)

const (
	validDesign = "# Design: Demo\n\n## Key decisions\n\nD.\n\n## Context\n\nA.\n\n## Approach\n\nB.\n\n## Verification\n\nV.\n\n## Risks\n\nC.\n\n" +
		"## TODO\n\n### Phase 1: One\n- [ ] task\n- [ ] Docs: none (n/a)\n"
	// scaffoldedProposal is the template's shape: every section holds only its
	// guidance comment.
	scaffoldedProposal = "---\nslug: demo\nstatus: proposed\ncreated: 2026-10-28\n---\n# Demo\n\n" +
		"## Context\n\n<!-- What happens today? -->\n\n" +
		"## Goals and non-goals\n\n<!-- Why solve it now? -->\n\n" +
		"## Decision\n\n<!-- How and why? -->\n"
	// scaffoldedDesign is the template's shape: comment-only sections and the
	// starter phase and task.
	scaffoldedDesign = "# Design: Demo\n\n" +
		"## Key decisions\n\n<!-- Approach: What approach? -->\n\n" +
		"## Context\n\n<!-- Codebase context. -->\n\n" +
		"## Approach\n\n<!-- How it works. -->\n\n" +
		"## Verification\n\n<!-- How it is proven. -->\n\n" +
		"## Risks\n\n<!-- What could break. -->\n\n" +
		"## TODO\n\n### Phase 1: Name the first phase\n\n- [ ] Describe the first task\n"
	acceptedMeta = "accepted_by:\n  - adam\naccepted_at: 2026-10-28T00:00:00Z\naccepted_in: https://github.com/o/r/pull/1\n"
	linklessMeta = "accepted_by:\n  - adam\naccepted_at: 2026-10-28T00:00:00Z\n"
	badLinkMeta  = "accepted_by:\n  - adam\naccepted_at: 2026-10-28T00:00:00Z\naccepted_in: pull/1\n"
)

func proposal(status, extra string) string {
	return "---\nslug: demo\nstatus: " + status + "\ncreated: 2026-10-28\n" + extra + "---\n" +
		"# Demo\n\n## Context\n\nA.\n\n## Goals and non-goals\n\nB.\n\n## Decision\n\nC.\n"
}

// newChange writes a change folder.
func newChange(t *testing.T, proposalText, designText string) *change.Change {
	t.Helper()
	root := t.TempDir()
	store := change.NewStore(root)
	c, err := store.Create("demo", []byte(proposalText))
	require.NoError(t, err)
	if designText != "" {
		require.NoError(t, fsx.WriteFile(c.DesignPath(), []byte(designText)))
	}
	return c
}

// noDependencies resolves against the change's own store with no decisions
// folder, which is enough for changes without depends_on.
func noDependencies(c *change.Change) change.Dependencies {
	return change.NewDependencies(change.NewStore(filepath.Dir(c.Dir)), docs.Decisions{})
}

// dependenciesWithADRs resolves against the change's own store and a decisions
// folder holding one ADR per slug.
func dependenciesWithADRs(t *testing.T, c *change.Change, slugs ...string) change.Dependencies {
	t.Helper()
	root := filepath.Dir(c.Dir)
	decisions := filepath.Join(root, "docs", "decisions")
	for _, slug := range slugs {
		require.NoError(t, fsx.WriteFile(
			filepath.Join(decisions, slug+".md"),
			[]byte("---\nid: adr-"+slug+"\ntitle: Old\ntype: decision\nsummary: Old.\n---\n# Old\n"),
		))
	}
	return change.NewDependencies(change.NewStore(root), docs.Decisions{Root: decisions})
}

func messages(findings []check.Finding) []string {
	out := make([]string, 0, len(findings))
	for _, finding := range findings {
		out = append(out, finding.Rule+": "+finding.Message)
	}
	return out
}

// lineOf returns the 1-based line where needle first appears.
func lineOf(text, needle string) int {
	before, _, ok := strings.Cut(text, needle)
	if !ok {
		return 0
	}
	return strings.Count(before, "\n") + 1
}

func TestChangeValidProposal(t *testing.T) {
	t.Parallel()
	c := newChange(t, proposal("proposed", ""), "")

	assert.Empty(t, check.Change(c, config.Config{}, noDependencies(c), lens.New()))
}

func TestChangeArea(t *testing.T) {
	t.Parallel()
	cfg := config.Config{Docs: config.DocsConfig{Areas: map[string]config.Area{
		"api":  {Summary: "The HTTP API."},
		"docs": {Summary: "The living docs."},
	}}}
	tests := []struct {
		name string
		area string
		want string
	}{
		{name: "declared", area: "api"},
		{
			name: "missing",
			want: "area: no area; set one of api, docs",
		},
		{
			name: "undeclared",
			area: "other",
			want: `area: area "other" is not declared; set one of api, docs`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			extra := ""
			if tt.area != "" {
				extra = "area: " + tt.area + "\n"
			}
			c := newChange(t, proposal("proposed", extra), "")

			got := messages(check.Change(c, cfg, noDependencies(c), lens.New()))
			if tt.want == "" {
				assert.NotContains(t, got, "area")
				return
			}
			assert.Contains(t, got, tt.want)
		})
	}
}

func TestChangeAreaIsOffWhenNoneAreDeclared(t *testing.T) {
	t.Parallel()
	c := newChange(t, proposal("proposed", "area: other\n"), "")

	got := messages(check.Change(c, config.Config{}, noDependencies(c), lens.New()))
	assert.NotContains(t, got, "area")
}

func TestChangeReplaces(t *testing.T) {
	t.Parallel()
	c := newChange(t, proposal("proposed", "replaces: [old-one, demo, missing]\n"), "")
	deps := dependenciesWithADRs(t, c, "old-one")

	got := messages(check.Change(c, config.Config{}, deps, lens.New()))
	assert.Contains(t, got, `replaces: change "demo" replaces itself`)
	assert.Contains(t, got, `replaces: replaces names "missing", which has no ADR in the decisions folder`)
	assert.Len(t, got, 2)
}

func TestChangeReplacesNeedsADecisionsFolder(t *testing.T) {
	t.Parallel()
	c := newChange(t, proposal("proposed", "replaces: [old-one]\n"), "")

	got := messages(check.Change(c, config.Config{}, noDependencies(c), lens.New()))
	assert.Contains(t, got, `replaces: replaces names "old-one", but no decisions folder is configured`)
}

func TestChangeSlugMismatch(t *testing.T) {
	t.Parallel()
	text := "---\nslug: other\nstatus: proposed\ncreated: 2026-10-28\n---\n# Demo\n\n## Context\n\nA.\n\n## Goals and non-goals\n\nB.\n\n## Decision\n\nC.\n"
	c := newChange(t, text, "")

	findings := check.Change(c, config.Config{}, noDependencies(c), lens.New())
	require.Len(t, findings, 1)
	assert.Contains(t, findings[0].Message, "does not match")
}

func TestChangeMissingSections(t *testing.T) {
	t.Parallel()
	text := "---\nslug: demo\nstatus: proposed\ncreated: 2026-10-28\n---\n# Demo\n\n## Context\n\nA.\n"
	c := newChange(t, text, "")

	got := messages(check.Change(c, config.Config{}, noDependencies(c), lens.New()))
	assert.Contains(t, got, `proposal: missing "## Goals and non-goals" section`)
	assert.Contains(t, got, `proposal: missing "## Decision" section`)
}

func TestChangeInvalidStatusAndDate(t *testing.T) {
	t.Parallel()
	text := "---\nslug: demo\nstatus: thinking\ncreated: someday\n---\n# Demo\n\n## Context\n\nA.\n\n## Goals and non-goals\n\nB.\n\n## Decision\n\nC.\n"
	c := newChange(t, text, "")

	got := messages(check.Change(c, config.Config{}, noDependencies(c), lens.New()))
	require.Len(t, got, 2)
	assert.Contains(t, got[0], "status")
	assert.Contains(t, got[1], "created")
}

func TestChangeRequiresDesignWhenDesigned(t *testing.T) {
	t.Parallel()
	c := newChange(t, proposal("designed", ""), "")

	findings := check.Change(c, config.Config{}, noDependencies(c), lens.New())
	require.Len(t, findings, 1)
	assert.Contains(t, findings[0].Message, "is missing")
}

func TestChangeValidDesign(t *testing.T) {
	t.Parallel()
	c := newChange(t, proposal("designed", ""), validDesign)

	assert.Empty(t, check.Change(c, config.Config{}, noDependencies(c), lens.New()))
}

func TestChangeReportsUnfilledProposal(t *testing.T) {
	t.Parallel()
	c := newChange(t, scaffoldedProposal, "")

	got := messages(check.Change(c, config.Config{}, noDependencies(c), lens.New()))
	assert.Equal(t, []string{
		`unfilled: "## Context" holds only its guidance comment`,
		`unfilled: "## Goals and non-goals" holds only its guidance comment`,
		`unfilled: "## Decision" holds only its guidance comment`,
	}, got)
}

func TestChangeReportsScaffoldedDesign(t *testing.T) {
	t.Parallel()
	c := newChange(t, proposal("proposed", ""), scaffoldedDesign)

	got := messages(check.Change(c, config.Config{}, noDependencies(c), lens.New()))
	assert.Equal(t, []string{
		`unfilled: "## Key decisions" holds only its guidance comment`,
		`unfilled: "## Context" holds only its guidance comment`,
		`unfilled: "## Approach" holds only its guidance comment`,
		`unfilled: "## Verification" holds only its guidance comment`,
		`unfilled: "## Risks" holds only its guidance comment`,
		`unfilled: TODO still holds the starter phase`,
	}, got)
}

func TestChangeBadProposalRatings(t *testing.T) {
	t.Parallel()
	text := proposal("proposed", "complexity: extreme\nrisk: EPIC\n")
	c := newChange(t, text, "")

	findings := check.Change(c, config.Config{}, noDependencies(c), lens.New())
	require.Len(t, findings, 2)
	assert.Equal(t, "complexity", findings[0].Rule)
	assert.Equal(t, c.ProposalPath(), findings[0].Path)
	assert.Equal(t, fmt.Sprintf("line %d: complexity %q is not low, medium, or high",
		lineOf(text, "complexity:"), "extreme"), findings[0].Message)
	assert.Equal(t, "risk", findings[1].Rule)
	assert.Equal(t, c.ProposalPath(), findings[1].Path)
	assert.Equal(t, fmt.Sprintf("line %d: risk %q is not low, medium, or high",
		lineOf(text, "risk:"), "EPIC"), findings[1].Message)
}

func TestChangeDesignLevelRatingsRejected(t *testing.T) {
	t.Parallel()
	design := "# Design: Demo\n\n## Key decisions\n\nD.\n\n## Context\n\nA.\n\n## Approach\n\nB.\n\n## Verification\n\nV.\n\n" +
		"## Risks\n\nC.\n\n## TODO\n\nComplexity: medium (overall)\nRisk: high (overall)\n\n" +
		"### Phase 1: One\n- [ ] task\n- [ ] Docs: none (n/a)\n"
	c := newChange(t, proposal("proposed", ""), design)

	findings := check.Change(c, config.Config{}, noDependencies(c), lens.New())
	require.Len(t, findings, 2)
	assert.Equal(t, "todo", findings[0].Rule)
	assert.Equal(t, c.DesignPath(), findings[0].Path)
	assert.Equal(t, fmt.Sprintf("line %d: design-level ratings are not allowed; rate each phase instead",
		lineOf(design, "Complexity:")), findings[0].Message)
	assert.Equal(t, "todo", findings[1].Rule)
	assert.Equal(t, fmt.Sprintf("line %d: design-level ratings are not allowed; rate each phase instead",
		lineOf(design, "Risk:")), findings[1].Message)
}

func TestChangeBadPhaseRatings(t *testing.T) {
	t.Parallel()
	design := "# Design: Demo\n\n## Key decisions\n\nD.\n\n## Context\n\nA.\n\n## Approach\n\nB.\n\n## Verification\n\nV.\n\n" +
		"## Risks\n\nC.\n\n## TODO\n\n### Phase 1: One\nComplexity: extreme (too much)\nRisk: EPIC (also too much)\n" +
		"- [ ] task\n- [ ] Docs: none (n/a)\n"
	c := newChange(t, proposal("proposed", ""), design)

	findings := check.Change(c, config.Config{}, noDependencies(c), lens.New())
	require.Len(t, findings, 2)
	assert.Equal(t, "complexity", findings[0].Rule)
	assert.Equal(t, c.DesignPath(), findings[0].Path)
	assert.Equal(t, fmt.Sprintf("line %d: complexity %q is not low, medium, or high",
		lineOf(design, "Complexity:"), "extreme"), findings[0].Message)
	assert.Equal(t, "risk", findings[1].Rule)
	assert.Equal(t, c.DesignPath(), findings[1].Path)
	assert.Equal(t, fmt.Sprintf("line %d: risk %q is not low, medium, or high",
		lineOf(design, "Risk:"), "EPIC"), findings[1].Message)
}

func TestChangeValidRatingsPass(t *testing.T) {
	t.Parallel()
	prop := proposal("designed", "complexity: LOW\nrisk: Medium\n")
	design := "# Design: Demo\n\n## Key decisions\n\nD.\n\n## Context\n\nA.\n\n## Approach\n\nB.\n\n## Verification\n\nV.\n\n" +
		"## Risks\n\nC.\n\n## TODO\n\n### Phase 1: One\nComplexity: medium (reason)\nRisk: high (reason)\n" +
		"- [ ] task\n- [ ] Docs: none (n/a)\n"
	c := newChange(t, prop, design)

	assert.Empty(t, check.Change(c, config.Config{}, noDependencies(c), lens.New()))
}

func TestChangeAcceptsRunSummary(t *testing.T) {
	t.Parallel()
	c := newChange(t, proposal("designed", ""), validDesign)
	summary := "---\nslug: demo\nrun: 20261028-120000-demo\noutcome: done\ngenerated: 2026-10-28T12:00:00Z\n---\n" +
		"# Run summary: demo\n\n## Outcome\n\nDone.\n"
	require.NoError(t, fsx.WriteFile(c.SummaryPath(), []byte(summary)))

	assert.Empty(t, check.Change(c, config.Config{}, noDependencies(c), lens.New()),
		"the run summary lives in the change folder and is not a design or proposal")
}

func TestChangeDesignMissingSection(t *testing.T) {
	t.Parallel()
	design := "## TODO\n\n### Phase 1: One\n- [ ] task\n- [ ] Docs: none (n/a)\n"
	c := newChange(t, proposal("proposed", ""), design)

	got := messages(check.Change(c, config.Config{}, noDependencies(c), lens.New()))
	assert.Contains(t, got, `design: missing "## Context" section`)
	assert.Contains(t, got, `design: missing "## Approach" section`)
	assert.Contains(t, got, `design: missing "## Verification" section`)
	assert.Contains(t, got, `design: missing "## Risks" section`)
}

func TestChangeDesignTodoProblems(t *testing.T) {
	t.Parallel()
	design := "# Design\n\n## Key decisions\n\nD.\n\n## Context\n\nA.\n\n## Approach\n\nB.\n\n## Verification\n\nV.\n\n" +
		"## Risks\n\nC.\n\n## TODO\n\n### Phase 1: Empty\n"
	c := newChange(t, proposal("proposed", ""), design)

	got := messages(check.Change(c, config.Config{}, noDependencies(c), lens.New()))
	require.Len(t, got, 1)
	assert.Contains(t, got[0], "todo: phase")
	assert.Contains(t, got[0], "no tasks")
}

func TestChangeTickets(t *testing.T) {
	t.Parallel()
	c := newChange(t, proposal("proposed", "tickets: [jira:PLAT-123]\n"), "")

	// A link to an unconfigured system stays valid but cannot be fetched.
	findings := check.Change(c, config.Config{}, noDependencies(c), lens.New())
	require.Len(t, findings, 1)
	assert.Equal(t, "tickets", findings[0].Rule)
	assert.Equal(t, check.Warn, findings[0].Severity)
	assert.Contains(t, findings[0].Message, `ticket system "jira" is not configured`)
	assert.Contains(t, findings[0].Message, "[tickets.jira]")

	configured := config.Config{Tickets: map[string]config.TicketSystem{
		"jira": {Fetch: []string{"twg", "context", "jira", "workitem", "{key}"}},
	}}
	assert.Empty(t, check.Change(c, configured, noDependencies(c), lens.New()))

	// A table without a fetch command is a warning, not an error.
	noFetch := config.Config{Tickets: map[string]config.TicketSystem{"jira": {}}}
	findings = check.Change(c, noFetch, noDependencies(c), lens.New())
	require.Len(t, findings, 1)
	assert.Equal(t, check.Warn, findings[0].Severity)
	assert.Contains(t, findings[0].Message, "has no fetch command")

	// A malformed reference stays an error, and is not also warned about.
	bad := newChange(t, proposal("proposed", "tickets: [\"not a ref\"]\n"), "")
	findings = check.Change(bad, config.Config{}, noDependencies(bad), lens.New())
	require.Len(t, findings, 1)
	assert.Equal(t, "tickets", findings[0].Rule)
	assert.Equal(t, check.Error, findings[0].Severity)
	assert.Contains(t, findings[0].Message, "not a ref")
}

func TestChangeTicketsWarnsOncePerSystem(t *testing.T) {
	t.Parallel()
	c := newChange(t, proposal("proposed", "tickets: [jira:PLAT-123, jira:PLAT-124]\n"), "")

	findings := check.Change(c, config.Config{}, noDependencies(c), lens.New())
	require.Len(t, findings, 1, "one warning covers every ticket in a system")
	assert.Equal(t, check.Warn, findings[0].Severity)
}

func TestChangeProposalSummary(t *testing.T) {
	t.Parallel()
	c := newChange(t, proposal("proposed", "summary: \"The ADRs need provenance:\"\n"), "")

	findings := check.Change(c, config.Config{}, noDependencies(c), lens.New())
	require.Len(t, findings, 1)
	assert.Equal(t, "summary", findings[0].Rule)
	assert.Equal(t, check.Error, findings[0].Severity)
	assert.Contains(t, findings[0].Message, "summary ends with a colon")

	good := newChange(t, proposal("proposed", "summary: The ADRs need provenance.\n"), "")
	assert.Empty(t, check.Change(good, config.Config{}, noDependencies(good), lens.New()))

	// A summary over the configured cap fails like a doc summary does.
	cfg := config.Config{Docs: config.DocsConfig{Lint: config.LintConfig{SummaryMax: 20}}}
	over := newChange(t, proposal("proposed", "summary: This proposal summary is far too long.\n"), "")
	findings = check.Change(over, cfg, noDependencies(over), lens.New())
	require.Len(t, findings, 1)
	assert.Equal(t, "summary", findings[0].Rule)
	assert.Contains(t, findings[0].Message, "max 20")

	short := newChange(t, proposal("proposed", "summary: Short.\n"), "")
	cfg = config.Config{Docs: config.DocsConfig{Lint: config.LintConfig{SummaryMin: 40}}}
	findings = check.Change(short, cfg, noDependencies(short), lens.New())
	require.Len(t, findings, 1)
	assert.Equal(t, "summary-short", findings[0].Rule)
	assert.Equal(t, check.Warn, findings[0].Severity)
	assert.Contains(t, findings[0].Message, "shorter than 40")
}

func TestChangeProposalBreaking(t *testing.T) {
	t.Parallel()
	c := newChange(t, proposal("proposed", "breaking: \"Rename [review] to [reviews]:\"\n"), "")

	findings := check.Change(c, config.Config{}, noDependencies(c), lens.New())
	require.Len(t, findings, 1)
	assert.Equal(t, "breaking", findings[0].Rule)
	assert.Equal(t, check.Error, findings[0].Severity)
	assert.Contains(t, findings[0].Message, "summary ends with a colon")

	good := newChange(t, proposal("proposed", "breaking: Rename [review] to [reviews].\n"), "")
	assert.Empty(t, check.Change(good, config.Config{}, noDependencies(good), lens.New()))

	// The note uses the summary cap, so a long one fails the same way.
	cfg := config.Config{Docs: config.DocsConfig{Lint: config.LintConfig{SummaryMax: 20}}}
	over := newChange(t, proposal("proposed", "breaking: This breaking note is far too long.\n"), "")
	findings = check.Change(over, cfg, noDependencies(over), lens.New())
	require.Len(t, findings, 1)
	assert.Equal(t, "breaking", findings[0].Rule)
	assert.Contains(t, findings[0].Message, "max 20")
}

func TestChangeAcceptanceGate(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		gated     bool
		meta      string
		wantCount int
	}{
		{name: "gate off", gated: false, meta: "", wantCount: 0},
		{name: "gate on missing fields", gated: true, meta: "", wantCount: 2},
		{name: "gate on with fields", gated: true, meta: acceptedMeta, wantCount: 0},
		{name: "gate on without link", gated: true, meta: linklessMeta, wantCount: 0},
		{name: "gate on with bad link", gated: true, meta: badLinkMeta, wantCount: 1},
		{name: "proposed skips gate", gated: true, meta: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			status := "accepted"
			if tt.name == "proposed skips gate" {
				status = "proposed"
			}
			c := newChange(t, proposal(status, tt.meta), "")
			cfg := config.Config{Flow: config.FlowConfig{RequireAccept: tt.gated}}

			findings := check.Change(c, cfg, noDependencies(c), lens.New())
			assert.Len(t, findings, tt.wantCount)
			for _, finding := range findings {
				assert.Equal(t, "acceptance", finding.Rule)
			}
		})
	}
}

func TestAll(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	store := change.NewStore(root)
	_, err := store.Create("good", []byte(strings.Replace(proposal("proposed", ""), "slug: demo", "slug: good", 1)))
	require.NoError(t, err)
	bad, err := store.Create("bad", []byte(proposal("proposed", "")))
	require.NoError(t, err)
	require.NoError(t, fsx.WriteFile(bad.ProposalPath(), []byte("# no front matter\n")))

	findings, err := check.All(store, check.Options{ProjectDir: root, Config: config.Config{}})
	require.NoError(t, err)
	require.Len(t, findings, 1)
	assert.Equal(t, filepath.Join(root, "bad", change.ProposalFile), findings[0].Path)
	assert.Equal(t, check.Error, findings[0].Severity)
}

// writeManagedCopy writes one managed copy into dir, wrapping the AGENTS.md
// block in its markers.
func writeManagedCopy(t *testing.T, dir string, entry managed.Copy, content []byte) {
	t.Helper()
	full := filepath.Join(dir, filepath.FromSlash(entry.Path))
	require.NoError(t, fsx.MkdirAll(filepath.Dir(full)))
	if entry.Kind == managed.KindAgentsBlock {
		file := "# Agents\n\n" + string(managed.WrapBlock(content))
		require.NoError(t, fsx.WriteFile(full, []byte(file)))
		return
	}
	require.NoError(t, fsx.WriteFile(full, content))
}

// writeCurrentManaged writes every managed copy as this binary would.
func writeCurrentManaged(t *testing.T, dir string) []managed.Copy {
	t.Helper()
	copies, err := managed.Copies()
	require.NoError(t, err)
	for _, entry := range copies {
		writeManagedCopy(t, dir, entry, managed.Stamp(entry.Want, "v0.5.0"))
	}
	return copies
}

// proposeManagedCopy finds the propose skill copy.
func proposeManagedCopy(t *testing.T, copies []managed.Copy) managed.Copy {
	t.Helper()
	const target = ".agents/skills/gv-propose/SKILL.md"
	for _, entry := range copies {
		if entry.Path == target {
			return entry
		}
	}
	require.FailNow(t, "no managed copy at "+target)
	return managed.Copy{}
}

// changedCopy returns a copy whose body differs from this binary's text.
func changedCopy(t *testing.T, entry managed.Copy, stamp string) []byte {
	t.Helper()
	body := append(append([]byte{}, entry.Want...), []byte("old rule\n")...)
	return managed.Stamp(body, stamp)
}

func TestManagedStates(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		binary  string
		rule    string
		message string
		mutate  func(t *testing.T, dir string, copies []managed.Copy)
	}{
		{
			name:    "older",
			binary:  "v0.5.0",
			rule:    "managed-older",
			message: "older than this binary (v0.4.0 < v0.5.0)",
			mutate: func(t *testing.T, dir string, copies []managed.Copy) {
				t.Helper()
				entry := proposeManagedCopy(t, copies)
				writeManagedCopy(t, dir, entry, changedCopy(t, entry, "v0.4.0"))
			},
		},
		{
			name:    "newer",
			binary:  "v0.5.0",
			rule:    "managed-newer",
			message: "newer than this binary (v0.6.0 > v0.5.0)",
			mutate: func(t *testing.T, dir string, copies []managed.Copy) {
				t.Helper()
				entry := proposeManagedCopy(t, copies)
				writeManagedCopy(t, dir, entry, changedCopy(t, entry, "v0.6.0"))
			},
		},
		{
			name:    "differs",
			binary:  "v0.5.0",
			rule:    "managed-differs",
			message: "not comparable with this binary",
			mutate: func(t *testing.T, dir string, copies []managed.Copy) {
				t.Helper()
				entry := proposeManagedCopy(t, copies)
				writeManagedCopy(t, dir, entry, changedCopy(t, entry, "dev"))
			},
		},
		{
			name:    "edited",
			binary:  "v0.5.0",
			rule:    "managed-edited",
			message: "edited since this binary wrote it",
			mutate: func(t *testing.T, dir string, copies []managed.Copy) {
				t.Helper()
				entry := proposeManagedCopy(t, copies)
				writeManagedCopy(t, dir, entry, changedCopy(t, entry, "v0.5.0"))
			},
		},
		{
			name:    "block older",
			binary:  "v0.5.0",
			rule:    "managed-older",
			message: "the AGENTS.md block is older than this binary",
			mutate: func(t *testing.T, dir string, copies []managed.Copy) {
				t.Helper()
				for _, entry := range copies {
					if entry.Kind != managed.KindAgentsBlock {
						continue
					}
					writeManagedCopy(t, dir, entry, changedCopy(t, entry, "v0.4.0"))
				}
			},
		},
		{
			name:    "missing",
			binary:  "v0.5.0",
			rule:    "managed-missing",
			message: "missing",
			mutate: func(t *testing.T, dir string, copies []managed.Copy) {
				t.Helper()
				entry := proposeManagedCopy(t, copies)
				require.NoError(t,
					os.Remove(filepath.Join(dir, filepath.FromSlash(entry.Path))))
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			copies := writeCurrentManaged(t, dir)
			tc.mutate(t, dir, copies)

			findings, err := check.Managed(check.Options{ProjectDir: dir, Version: tc.binary})
			require.NoError(t, err)
			require.Len(t, findings, 1)
			assert.Equal(t, check.Warn, findings[0].Severity)
			assert.Equal(t, tc.rule, findings[0].Rule)
			assert.Contains(t, findings[0].Message, tc.message)
		})
	}
}

func TestManagedAbsentAndCurrentAreQuiet(t *testing.T) {
	t.Parallel()

	absent, err := check.Managed(check.Options{ProjectDir: t.TempDir(), Version: "v0.5.0"})
	require.NoError(t, err)
	assert.Empty(t, absent)

	dir := t.TempDir()
	writeCurrentManaged(t, dir)
	current, err := check.Managed(check.Options{ProjectDir: dir, Version: "v0.5.0"})
	require.NoError(t, err)
	assert.Empty(t, current)
}

func TestManagedOlderOneLine(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	copies := writeCurrentManaged(t, dir)
	for _, entry := range copies {
		writeManagedCopy(t, dir, entry, changedCopy(t, entry, "v0.4.2"))
	}

	findings, err := check.Managed(check.Options{ProjectDir: dir, Version: "v0.5.0"})
	require.NoError(t, err)
	require.Len(t, findings, 1)
	finding := findings[0]
	assert.Equal(t, filepath.Join(dir, filepath.FromSlash(copies[0].Path)), finding.Path)
	assert.Contains(t, finding.Message,
		"10 skills and the AGENTS.md block are older than this binary (v0.4.2 < v0.5.0)")
	assert.Contains(t, finding.Message, "run good-vibes update")
	assert.Contains(t, finding.Message, "and 5 more")
}

func TestManagedOlderWithoutStamp(t *testing.T) {
	t.Parallel()

	writeStale := func(t *testing.T, dir string, copies []managed.Copy) {
		t.Helper()
		for _, entry := range copies {
			body := append(append([]byte{}, entry.Want...), []byte("old rule\n")...)
			writeManagedCopy(t, dir, entry, body)
		}
	}

	t.Run("every copy unstamped", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		copies := writeCurrentManaged(t, dir)
		writeStale(t, dir, copies)

		findings, err := check.Managed(check.Options{ProjectDir: dir, Version: "v0.5.0"})
		require.NoError(t, err)
		require.Len(t, findings, 1)
		assert.Contains(t, findings[0].Message,
			"10 skills and the AGENTS.md block are older than this binary (no stamp < v0.5.0)")
	})

	t.Run("first stamped copy names the version", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		copies := writeCurrentManaged(t, dir)
		writeStale(t, dir, copies[:len(copies)-1])
		block := copies[len(copies)-1]
		body := append(append([]byte{}, block.Want...), []byte("old rule\n")...)
		writeManagedCopy(t, dir, block, managed.Stamp(body, "v0.4.2"))

		findings, err := check.Managed(check.Options{ProjectDir: dir, Version: "v0.5.0"})
		require.NoError(t, err)
		require.Len(t, findings, 1)
		assert.Contains(t, findings[0].Message,
			"older than this binary (v0.4.2 < v0.5.0)")
	})
}

func TestManagedHarnessCopyAdvice(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	copies := writeCurrentManaged(t, dir)
	entry := proposeManagedCopy(t, copies)
	body := append(append([]byte{}, entry.Want...), []byte("old harness rule\n")...)
	harness := filepath.Join(".claude", "skills", "gv-propose", "SKILL.md")
	full := filepath.Join(dir, harness)
	require.NoError(t, fsx.MkdirAll(filepath.Dir(full)))
	require.NoError(t, fsx.WriteFile(full, managed.Stamp(body, "v0.4.0")))

	findings, err := check.Managed(check.Options{ProjectDir: dir, Version: "v0.5.0"})
	require.NoError(t, err)
	require.Len(t, findings, 1)
	assert.Equal(t, "managed-older", findings[0].Rule)
	assert.Equal(t, filepath.Join(dir, harness), findings[0].Path)
	assert.Contains(t, findings[0].Message, "run good-vibes update --harness claude")
}

func TestDocsADRFolderRule(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	cfg := config.Config{Docs: config.DocsConfig{
		Root:  "docs",
		Types: map[string]config.DocType{"decision": {Dir: "decisions"}},
		Areas: map[string]config.Area{
			"herdr": {Summary: "The Herdr app."},
			"runs":  {Summary: "Runs and their worktrees."},
		},
		Lint: config.LintConfig{Existing: "warn", Changed: "error"},
	}}
	adr := "---\nid: adr-one\ntitle: One\ntype: decision\nsummary: One call.\nclosed: 2026-11-25\n" +
		"area: runs\n---\n# One\n"
	require.NoError(t, fsx.WriteFile(filepath.Join(root, "docs", "decisions", "herdr", "one.md"), []byte(adr)))
	opts := check.Options{
		ProjectDir: root,
		Config:     cfg,
		Fast:       true,
		Changed:    map[string]bool{"docs/decisions/herdr/one.md": true},
	}

	findings, err := check.Docs(opts)
	require.NoError(t, err)
	folder := findingsByRule(findings, "adr-folder")
	require.Len(t, folder, 1)
	assert.Equal(t, check.Error, folder[0].Severity)
	assert.Contains(t, folder[0].Message, "docs/decisions/runs/one.md")
	assert.Contains(t, folder[0].Message, "good-vibes docs area sync")

	require.NoError(t, fsx.WriteFile(filepath.Join(root, "docs", "decisions", "runs", "one.md"), []byte(adr)))
	require.NoError(t, os.Remove(filepath.Join(root, "docs", "decisions", "herdr", "one.md")))
	findings, err = check.Docs(opts)
	require.NoError(t, err)
	assert.Empty(t, findingsByRule(findings, "adr-folder"))
}

func TestDocsFastSkipsIndex(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	cfg := config.Config{Docs: config.DocsConfig{
		Root:  "docs",
		Types: map[string]config.DocType{"guide": {Dir: "guides"}},
	}}
	doc := "---\nid: demo\ntitle: Demo\ntype: guide\nsummary: A doc.\n---\n# Demo\n"
	require.NoError(t, fsx.WriteFile(filepath.Join(root, "docs", "guides", "demo.md"), []byte(doc)))
	require.NoError(t, fsx.WriteFile(filepath.Join(root, "docs", "llms.txt"), []byte("stale\n")))

	full, err := check.Docs(check.Options{ProjectDir: root, Config: cfg})
	require.NoError(t, err)
	require.Len(t, full, 1)
	assert.Equal(t, "index", full[0].Rule)

	fast, err := check.Docs(check.Options{ProjectDir: root, Config: cfg, Fast: true})
	require.NoError(t, err)
	assert.Empty(t, fast)
}

func TestDocsIndexOwnMap(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	cfg := config.Config{Docs: config.DocsConfig{
		Root:  "docs",
		Types: map[string]config.DocType{"decision": {Dir: "decisions", OwnMap: true}},
	}}
	adr := "---\nid: one\ntitle: One\ntype: decision\nsummary: One call.\nclosed: 2026-11-25\n---\n# One\n"
	require.NoError(t, fsx.WriteFile(filepath.Join(root, "docs", "decisions", "one.md"), []byte(adr)))

	findings, err := check.Docs(check.Options{ProjectDir: root, Config: cfg})
	require.NoError(t, err)
	assert.Empty(t, findings, "a missing main map means the project opted out")

	_, err = docs.NewTree(root, cfg.Docs).WriteIndex(gitx.New(root).ProjectName(), "")
	require.NoError(t, err)
	findings, err = check.Docs(check.Options{ProjectDir: root, Config: cfg})
	require.NoError(t, err)
	assert.Empty(t, findings)

	require.NoError(t, fsx.WriteFile(filepath.Join(root, "docs", "decisions", "two.md"), []byte(
		"---\nid: two\ntitle: Two\ntype: decision\nsummary: Two call.\nclosed: 2026-11-25\n---\n# Two\n")))

	findings, err = check.Docs(check.Options{ProjectDir: root, Config: cfg})
	require.NoError(t, err)
	require.Len(t, findings, 1)
	assert.Equal(t, "index", findings[0].Rule)
	assert.Equal(t, filepath.Join(root, "docs", "decisions", "llms.txt"), findings[0].Path)
	assert.Contains(t, findings[0].Message, "docs/decisions/llms.txt is out of date")

	require.NoError(t, os.Remove(filepath.Join(root, "docs", "decisions", "llms.txt")))
	findings, err = check.Docs(check.Options{ProjectDir: root, Config: cfg})
	require.NoError(t, err)
	require.Len(t, findings, 1)
	assert.Contains(t, findings[0].Message, "docs/decisions/llms.txt is out of date")
}

func TestDocsGeneratedRegions(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	cfg := config.Config{Docs: config.DocsConfig{
		Root:  "docs",
		Types: map[string]config.DocType{"concept": {Dir: "concepts"}},
		Generated: map[string]config.Generated{
			"demo": {Run: []string{"sh", "-c", "echo fresh"}},
		},
	}}
	doc := "---\nid: demo\ntitle: Demo\ntype: concept\nsummary: A doc.\n---\n# Demo\n\n" +
		"<!-- good-vibes:generated demo -->\nstale\n<!-- good-vibes:end demo -->\n"
	path := filepath.Join(root, "docs", "concepts", "demo.md")
	require.NoError(t, fsx.WriteFile(path, []byte(doc)))

	findings, err := check.Docs(check.Options{ProjectDir: root, Config: cfg})
	require.NoError(t, err)
	generated := findingsByRule(findings, "generated")
	require.Len(t, generated, 1)
	assert.Equal(t, check.Error, generated[0].Severity)
	assert.Equal(t, path, generated[0].Path)
	assert.Contains(t, generated[0].Message, "out of date")
	assert.Contains(t, generated[0].Message, "good-vibes docs generate demo")

	fast, err := check.Docs(check.Options{ProjectDir: root, Config: cfg, Fast: true})
	require.NoError(t, err)
	assert.Empty(t, findingsByRule(fast, "generated"))

	require.NoError(t, fsx.WriteFile(path, []byte(strings.Replace(doc, "stale", "fresh", 1))))
	findings, err = check.Docs(check.Options{ProjectDir: root, Config: cfg})
	require.NoError(t, err)
	assert.Empty(t, findingsByRule(findings, "generated"))
}

func TestDocsVocabRule(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	cfg := config.Config{Docs: config.DocsConfig{
		Root:  "docs",
		Types: map[string]config.DocType{"concept": {Dir: "concepts"}},
		Lint:  config.LintConfig{Existing: "warn", Changed: "error"},
		Names: config.NamesConfig{Vocab: map[string]config.Vocab{
			"flags": {
				Pattern: `^(--[a-z][a-z0-9-]*)`,
				List:    []string{"printf", "%s\n", "--all"},
			},
		}},
	}}
	doc := "---\nid: demo\ntitle: Demo\ntype: concept\nsummary: A doc.\n---\n# Demo\n\n`--nope` is stale. `internal/nope.go` is missing.\n"
	require.NoError(t, fsx.WriteFile(filepath.Join(root, "docs", "concepts", "demo.md"), []byte(doc)))
	require.NoError(t, fsx.WriteFile(filepath.Join(root, "internal", "keep.go"), []byte("package internal\n")))
	opts := check.Options{
		ProjectDir: root,
		Config:     cfg,
		Changed:    map[string]bool{"docs/concepts/demo.md": true},
	}

	findings, err := check.Docs(opts)
	require.NoError(t, err)
	vocab := findingsByRule(findings, "names-flags")
	require.Len(t, vocab, 1)
	assert.Equal(t, check.Error, vocab[0].Severity)
	assert.Contains(t, vocab[0].Message, `name "--nope"`)
	assert.Len(t, findingsByRule(findings, "names-path"), 1)

	opts.Fast = true
	findings, err = check.Docs(opts)
	require.NoError(t, err)
	assert.Empty(t, findingsByRule(findings, "names-flags"), "--fast must skip the vocabulary rule")
	assert.Len(t, findingsByRule(findings, "names-path"), 1, "--fast still runs the path rule")
}

func TestDocsFenceMarkerRule(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	cfg := config.Config{Docs: config.DocsConfig{
		Root:  "docs",
		Types: map[string]config.DocType{"concept": {Dir: "concepts"}},
		Lint:  config.LintConfig{Existing: "warn", Changed: "error"},
	}}
	doc := "---\nid: demo\ntitle: Demo\ntype: concept\nsummary: A doc.\n---\n# Demo\n\n" +
		"<!-- good-vibes:unchecked -->\n\n```sh\necho hi\n```\n"
	require.NoError(t, fsx.WriteFile(filepath.Join(root, "docs", "concepts", "demo.md"), []byte(doc)))
	opts := check.Options{
		ProjectDir: root,
		Config:     cfg,
		Changed:    map[string]bool{"docs/concepts/demo.md": true},
	}

	for _, fast := range []bool{false, true} {
		opts.Fast = fast
		findings, err := check.Docs(opts)
		require.NoError(t, err)
		markers := findingsByRule(findings, "fence-marker")
		require.Len(t, markers, 1, "fast=%v", fast)
		assert.Equal(t, check.Error, markers[0].Severity)
		assert.Contains(t, markers[0].Message, "has no reason")
	}
}

func TestDocsFenceCheck(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	cfg := config.Config{Docs: config.DocsConfig{
		Root:  "docs",
		Types: map[string]config.DocType{"concept": {Dir: "concepts"}},
		Lint:  config.LintConfig{Existing: "warn", Changed: "error"},
		Fences: map[string]config.FenceCheck{
			"sh": {Check: []string{"sh", "-c", "cat >/dev/null; echo 'line 1: bad' >&2; exit 1"}},
		},
	}}
	doc := "---\nid: demo\ntitle: Demo\ntype: concept\nsummary: A doc.\n---\n# Demo\n\n" +
		"```sh\nbad\n```\n"
	require.NoError(t, fsx.WriteFile(filepath.Join(root, "docs", "concepts", "demo.md"), []byte(doc)))
	opts := check.Options{
		ProjectDir: root,
		Config:     cfg,
		Changed:    map[string]bool{"docs/concepts/demo.md": true},
	}

	findings, err := check.Docs(opts)
	require.NoError(t, err)
	fences := findingsByRule(findings, "fences-sh")
	require.Len(t, fences, 1)
	assert.Equal(t, check.Error, fences[0].Severity)
	assert.Contains(t, fences[0].Message, "bad")

	opts.Fast = true
	findings, err = check.Docs(opts)
	require.NoError(t, err)
	assert.Empty(t, findingsByRule(findings, "fences-sh"), "--fast must skip the fence check")
}

// findingsByRule keeps the findings from one rule.
func findingsByRule(findings []check.Finding, rule string) []check.Finding {
	kept := make([]check.Finding, 0, len(findings))
	for _, finding := range findings {
		if finding.Rule == rule {
			kept = append(kept, finding)
		}
	}
	return kept
}

// initGitRepo creates a repository with no commits.
func initGitRepo(t *testing.T, dir string) {
	t.Helper()
	_, err := exec.LookPath("git")
	require.NoError(t, err)
	gitCommand(t, dir, "init", "-q")
}

// gitCommand runs one git command with a fixed author so a test commit works
// on any machine.
func gitCommand(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", args...) //nolint:gosec // test helper runs fixed git subcommands
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_OPTIONAL_LOCKS=0",
		"GIT_AUTHOR_NAME=Test",
		"GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=Test",
		"GIT_COMMITTER_EMAIL=test@example.com",
	)
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "git %v: %s", args, out)
}

// commitAll stages and commits every file in dir.
func commitAll(t *testing.T, dir string) {
	t.Helper()
	gitCommand(t, dir, "add", "-A")
	gitCommand(t, dir, "commit", "-q", "-m", "init")
}

// highLevelConfig configures one architecture and one glossary guard.
func highLevelConfig() config.Config {
	return config.Config{Docs: config.DocsConfig{
		Root: "docs",
		HighLevel: map[string]config.HighLevelDoc{
			"architecture": {Path: "ARCHITECTURE.md", Guard: config.GuardFile},
			"glossary":     {Path: "GLOSSARY.md", Guard: config.GuardEntries},
		},
	}}
}

// highLevelFindings keeps only the guard findings.
func highLevelFindings(findings []check.Finding) []check.Finding {
	out := make([]check.Finding, 0, len(findings))
	for _, finding := range findings {
		if finding.Rule == "high-level" {
			out = append(out, finding)
		}
	}
	return out
}

const architectureV1 = `---
id: architecture
title: Architecture
type: architecture
summary: How the parts fit.
---

# Architecture

## Overview

v1
`

const glossaryV1 = `---
id: glossary
title: Glossary
type: glossary
summary: The words.
---

# Glossary

## Run

One execution.
`

func TestCheckHighLevelArchitectureGuard(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	initGitRepo(t, root)
	require.NoError(t, fsx.WriteFile(filepath.Join(root, "ARCHITECTURE.md"), []byte(architectureV1)))
	commitAll(t, root)

	cfg := highLevelConfig()
	store := change.NewStore(filepath.Join(root, "changes"))
	proposed := proposal("proposed", "amends:\n  - architecture\n")
	_, err := store.Create("guarded", []byte(proposed))
	require.NoError(t, err)
	require.NoError(t, fsx.WriteFile(filepath.Join(root, "ARCHITECTURE.md"),
		[]byte(strings.Replace(architectureV1, "v1", "v2", 1))))

	opts := check.Options{
		ProjectDir: root,
		Config:     cfg,
		Changed:    map[string]bool{"ARCHITECTURE.md": true},
	}
	findings, err := check.All(store, opts)
	require.NoError(t, err)
	blocked := highLevelFindings(findings)
	require.Len(t, blocked, 1, "a proposed change must not unlock the doc")
	assert.Contains(t, blocked[0].Message, "architecture")

	opts.Fast = true
	findings, err = check.All(store, opts)
	require.NoError(t, err)
	assert.Len(t, highLevelFindings(findings), 1, "--fast must enforce the guard")

	require.NoError(t, fsx.WriteFile(
		filepath.Join(root, "changes", "guarded", change.ProposalFile),
		[]byte(proposal("accepted", "amends:\n  - architecture\n"+acceptedMeta)),
	))
	findings, err = check.All(store, opts)
	require.NoError(t, err)
	assert.Empty(t, highLevelFindings(findings), "an accepted amending change unlocks the doc")
}

func TestCheckHighLevelStarterGuard(t *testing.T) {
	t.Parallel()
	starter, err := templates.HighLevelStarter("architecture", "architecture.md")
	require.NoError(t, err)
	root := t.TempDir()
	initGitRepo(t, root)
	require.NoError(t, fsx.WriteFile(filepath.Join(root, "ARCHITECTURE.md"), starter))
	commitAll(t, root)

	cfg := config.Config{Docs: config.DocsConfig{
		Root: "docs",
		HighLevel: map[string]config.HighLevelDoc{
			"architecture": {
				Path:     "ARCHITECTURE.md",
				Template: "architecture.md",
				Guard:    config.GuardFile,
			},
		},
	}}
	store := change.NewStore(filepath.Join(root, "changes"))
	_, err = store.Create("fill", []byte(proposal("proposed", "")))
	require.NoError(t, err)

	opts := check.Options{
		ProjectDir: root,
		Config:     cfg,
		Changed:    map[string]bool{"ARCHITECTURE.md": true},
	}
	fill := []byte("# Architecture\n\n## Overview\n\nThe real system.\n")
	require.NoError(t, fsx.WriteFile(filepath.Join(root, "ARCHITECTURE.md"), fill))
	findings, err := check.All(store, opts)
	require.NoError(t, err)
	assert.Empty(t, highLevelFindings(findings), "the first fill of a starter is free")

	commitAll(t, root)
	require.NoError(t, fsx.WriteFile(filepath.Join(root, "ARCHITECTURE.md"),
		[]byte("# Architecture\n\n## Overview\n\nv2\n")))
	findings, err = check.All(store, opts)
	require.NoError(t, err)
	blocked := highLevelFindings(findings)
	require.Len(t, blocked, 1, "an edit after the fill is committed is guarded")
	assert.Contains(t, blocked[0].Message, "architecture")

	require.NoError(t, fsx.WriteFile(
		filepath.Join(root, "changes", "fill", change.ProposalFile),
		[]byte(proposal("accepted", "amends:\n  - architecture\n"+acceptedMeta)),
	))
	findings, err = check.All(store, opts)
	require.NoError(t, err)
	assert.Empty(t, highLevelFindings(findings), "an accepted amending change unlocks the fill")

	require.NoError(t, fsx.WriteFile(
		filepath.Join(root, "changes", "fill", change.ProposalFile),
		[]byte(proposal("proposed", "")),
	))
	require.NoError(t, os.Remove(filepath.Join(root, "ARCHITECTURE.md")))
	findings, err = check.All(store, opts)
	require.NoError(t, err)
	assert.Len(t, highLevelFindings(findings), 1, "deleting a committed fill is guarded")
}

func TestCheckHighLevelStarterMissingAtHead(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	initGitRepo(t, root)
	require.NoError(t, fsx.WriteFile(filepath.Join(root, "README.md"), []byte("# Demo\n")))
	commitAll(t, root)

	cfg := config.Config{Docs: config.DocsConfig{
		Root: "docs",
		HighLevel: map[string]config.HighLevelDoc{
			"architecture": {
				Path:     "ARCHITECTURE.md",
				Template: "architecture.md",
				Guard:    config.GuardFile,
			},
		},
	}}
	store := change.NewStore(filepath.Join(root, "changes"))
	_, err := store.Create("fill", []byte(proposal("proposed", "")))
	require.NoError(t, err)
	require.NoError(t, fsx.WriteFile(
		filepath.Join(root, "ARCHITECTURE.md"),
		[]byte("# Architecture\n\n## Overview\n\nThe real system.\n"),
	))

	findings, err := check.All(store, check.Options{
		ProjectDir: root,
		Config:     cfg,
		Changed:    map[string]bool{"ARCHITECTURE.md": true},
	})
	require.NoError(t, err)
	assert.Empty(t, highLevelFindings(findings), "a file missing at HEAD is a starter")
}

func TestCheckHighLevelReadmeGuard(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	initGitRepo(t, root)
	require.NoError(t, fsx.WriteFile(filepath.Join(root, "README.md"), []byte("# Demo\n\nv1\n")))
	commitAll(t, root)

	cfg := highLevelConfig()
	cfg.Docs.HighLevel["readme"] = config.HighLevelDoc{
		Path:  "README.md",
		Guard: config.GuardFile,
	}
	store := change.NewStore(filepath.Join(root, "changes"))
	proposed := proposal("proposed", "amends:\n  - readme\n")
	_, err := store.Create("update-readme", []byte(proposed))
	require.NoError(t, err)
	require.NoError(t, fsx.WriteFile(filepath.Join(root, "README.md"), []byte("# Demo\n\nv2\n")))

	opts := check.Options{
		ProjectDir: root,
		Config:     cfg,
		Changed:    map[string]bool{"README.md": true},
	}
	findings, err := check.All(store, opts)
	require.NoError(t, err)
	blocked := highLevelFindings(findings)
	require.Len(t, blocked, 1, "a proposed change must not unlock README.md")
	assert.Contains(t, blocked[0].Message, "README.md")
	assert.Contains(t, blocked[0].Message, "readme")

	require.NoError(t, fsx.WriteFile(
		filepath.Join(root, "changes", "update-readme", change.ProposalFile),
		[]byte(proposal("accepted", "amends:\n  - readme\n"+acceptedMeta)),
	))
	findings, err = check.All(store, opts)
	require.NoError(t, err)
	assert.Empty(t, highLevelFindings(findings), "an accepted change amending readme unlocks README.md")
}

func TestCheckHighLevelGlossaryGuard(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	initGitRepo(t, root)
	require.NoError(t, fsx.WriteFile(filepath.Join(root, "GLOSSARY.md"), []byte(glossaryV1)))
	commitAll(t, root)

	cfg := highLevelConfig()
	store := change.NewStore(filepath.Join(root, "changes"))
	opts := check.Options{
		ProjectDir: root,
		Config:     cfg,
		Changed:    map[string]bool{"GLOSSARY.md": true},
	}

	require.NoError(t, fsx.WriteFile(filepath.Join(root, "GLOSSARY.md"),
		[]byte(glossaryV1+"\n## Lane\n\nOne phase's worktree.\n")))
	findings, err := check.All(store, opts)
	require.NoError(t, err)
	assert.Empty(t, highLevelFindings(findings), "adding a term is free")

	require.NoError(t, fsx.WriteFile(filepath.Join(root, "GLOSSARY.md"),
		[]byte(strings.Replace(glossaryV1, "One execution.", "Two executions.", 1))))
	findings, err = check.All(store, opts)
	require.NoError(t, err)
	blocked := highLevelFindings(findings)
	require.Len(t, blocked, 1)
	assert.Contains(t, blocked[0].Message, "Run")
}

func TestCheckHighLevelNewGlossaryPasses(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	initGitRepo(t, root)
	require.NoError(t, fsx.WriteFile(filepath.Join(root, "README.md"), []byte("init\n")))
	commitAll(t, root)
	require.NoError(t, fsx.WriteFile(filepath.Join(root, "GLOSSARY.md"), []byte(glossaryV1)))

	findings, err := check.All(change.NewStore(filepath.Join(root, "changes")), check.Options{
		ProjectDir: root,
		Config:     highLevelConfig(),
		Changed:    map[string]bool{"GLOSSARY.md": true},
	})
	require.NoError(t, err)
	assert.Empty(t, highLevelFindings(findings), "a file new at HEAD is all additions")
}

func TestCheckRejectsUnknownAmends(t *testing.T) {
	t.Parallel()
	c := newChange(t, proposal("proposed", "amends:\n  - nonsense\n"), "")
	findings := check.Change(c, highLevelConfig(), noDependencies(c), lens.New())
	require.Len(t, findings, 1)
	assert.Equal(t, "amends", findings[0].Rule)
	assert.Contains(t, findings[0].Message, "nonsense")
}

func TestChangeDesignReviewsValidation(t *testing.T) {
	t.Parallel()
	base := "# Design: Demo\n\n## Key decisions\n\nD.\n\n## Context\n\nA.\n\n## Approach\n\nB.\n\n## Verification\n\nV.\n\n## Risks\n\nC.\n\n"
	doneTodo := "## TODO\n\n### Phase 1: One\n- [x] task\n- [x] Docs: none (n/a)\n"
	openTodo := "## TODO\n\n### Phase 1: One\n- [ ] task\n- [ ] Docs: none (n/a)\n"

	t.Run("syntax error", func(t *testing.T) {
		t.Parallel()
		design := base + doneTodo + "\n## Reviews\n\n### Bad heading\nnot a checkbox\n"
		c := newChange(t, proposal("implementing", ""), design)
		findings := check.Change(c, config.Config{}, noDependencies(c), lens.New())
		require.Len(t, findings, 2)
		assert.Equal(t, "reviews", findings[0].Rule)
		assert.Equal(t, check.Error, findings[0].Severity)
		assert.Contains(t, findings[0].Message, "unexpected heading")
		assert.Equal(t, "reviews", findings[1].Rule)
		assert.Equal(t, check.Error, findings[1].Severity)
		assert.Contains(t, findings[1].Message, "expected checkbox item")
	})

	t.Run("status done with open todo", func(t *testing.T) {
		t.Parallel()
		c := newChange(t, proposal("done", ""), base+openTodo)
		findings := check.Change(c, config.Config{}, noDependencies(c), lens.New())
		require.Len(t, findings, 1)
		assert.Equal(t, "todo", findings[0].Rule)
		assert.Equal(t, check.Error, findings[0].Severity)
		assert.Contains(t, findings[0].Message, "0 of 2 tasks done")
	})

	t.Run("status done with open reviews", func(t *testing.T) {
		t.Parallel()
		design := base + doneTodo + "\n## Reviews\n\n- [ ] Final review: claude\n- [x] Phase 1 review: codex\n"
		c := newChange(t, proposal("done", ""), design)
		findings := check.Change(c, config.Config{}, noDependencies(c), lens.New())
		require.Len(t, findings, 1)
		assert.Equal(t, "reviews", findings[0].Rule)
		assert.Equal(t, check.Error, findings[0].Severity)
		assert.Contains(t, findings[0].Message, "1 of 2 reviews passed")
	})

	t.Run("implementing all tasks done with open reviews warns", func(t *testing.T) {
		t.Parallel()
		design := base + doneTodo + "\n## Reviews\n\n- [ ] Final review: claude\n- [x] Phase 1 review: codex\n"
		c := newChange(t, proposal("implementing", ""), design)
		findings := check.Change(c, config.Config{}, noDependencies(c), lens.New())
		require.Len(t, findings, 1)
		assert.Equal(t, "reviews", findings[0].Rule)
		assert.Equal(t, check.Warn, findings[0].Severity)
		assert.Contains(t, findings[0].Message, "1 of 2 reviews still open")
	})

	t.Run("implementing open tasks with open reviews does not warn", func(t *testing.T) {
		t.Parallel()
		design := base + openTodo + "\n## Reviews\n\n- [ ] Phase 1 review: codex\n"
		c := newChange(t, proposal("implementing", ""), design)
		assert.Empty(t, check.Change(c, config.Config{}, noDependencies(c), lens.New()))
	})

	t.Run("status done with all tasks and reviews passed", func(t *testing.T) {
		t.Parallel()
		design := base + doneTodo + "\n## Reviews\n\n- [x] Final review: claude\n"
		c := newChange(t, proposal("done", ""), design)
		assert.Empty(t, check.Change(c, config.Config{}, noDependencies(c), lens.New()))
	})
}

// testLenses returns one lens with the given stages. The guidance body never
// matters to check, only the title and the configured name.
func testLenses(stages ...lens.Stage) lens.Set {
	return lens.New(lens.Lens{
		Name:     "threat-model",
		Title:    "Threat model",
		Guidance: "Name each attacker.",
		Stages:   stages,
	})
}

// designWithSection inserts a section before the design TODO, where the
// scaffold writes design-stage lenses.
func designWithSection(section string) string {
	return strings.Replace(validDesign, "## TODO", section+"\n## TODO", 1)
}

func TestLensProposalSection(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		section string
		want    string
	}{
		{name: "missing", want: `lens: missing "## Threat model" section for lens "threat-model"`},
		{
			name:    "comment only",
			section: "## Threat model\n\n<!-- Name each attacker. -->\n",
			want:    `lens: "## Threat model" section for lens "threat-model" has no prose outside its guidance comment`,
		},
		{
			name:    "multiline comment only",
			section: "## Threat model\n\n<!-- Name each attacker\nand what they can reach. -->\n",
			want:    `lens: "## Threat model" section for lens "threat-model" has no prose outside its guidance comment`,
		},
		{
			name:    "filled",
			section: "## Threat model\n\nA burglar can read the audit log.\n",
		},
		{
			name:    "not relevant",
			section: "## Threat model\n\nNot relevant: the change adds no input.\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			c := newChange(t, proposal("proposed", "")+"\n"+tt.section, "")
			got := messages(check.Change(c, config.Config{}, noDependencies(c), testLenses(lens.StageProposal)))
			if tt.want == "" {
				assert.Empty(t, got)
				return
			}
			require.Len(t, got, 1)
			assert.Equal(t, tt.want, got[0])
		})
	}
}

func TestLensProposalSectionSkippedAfterProposal(t *testing.T) {
	t.Parallel()
	for _, status := range []change.Status{change.StatusAccepted, change.StatusImplementing} {
		t.Run(string(status), func(t *testing.T) {
			t.Parallel()
			c := newChange(t, proposal(string(status), ""), validDesign)
			assert.Empty(t, check.Change(
				c,
				config.Config{},
				noDependencies(c),
				testLenses(lens.StageProposal),
			))
		})
	}
}

func TestLensDesignSection(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		status  change.Status
		section string
		want    string
	}{
		{
			name:   "missing at accepted",
			status: change.StatusAccepted,
			want:   `lens: missing "## Threat model" section for lens "threat-model"`,
		},
		{
			name:    "comment only at accepted",
			status:  change.StatusAccepted,
			section: "## Threat model\n\n<!-- Name each attacker. -->\n",
			want:    `lens: "## Threat model" section for lens "threat-model" has no prose outside its guidance comment`,
		},
		{
			name:   "missing at designed",
			status: change.StatusDesigned,
			want:   `lens: missing "## Threat model" section for lens "threat-model"`,
		},
		{
			name:    "filled at designed",
			status:  change.StatusDesigned,
			section: "## Threat model\n\nA burglar can read the audit log.\n",
		},
		{
			name:   "missing at implementing",
			status: change.StatusImplementing,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			c := newChange(t, proposal(string(tt.status), ""), designWithSection(tt.section))
			got := messages(check.Change(c, config.Config{}, noDependencies(c), testLenses(lens.StageDesign)))
			if tt.want == "" {
				assert.Empty(t, got)
				return
			}
			require.Len(t, got, 1)
			assert.Equal(t, tt.want, got[0])
		})
	}
}

func TestLensBrokenGuidanceIsOneConfigFinding(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	store := change.NewStore(root)
	_, err := store.Create("one", []byte(strings.Replace(proposal("proposed", ""), "slug: demo", "slug: one", 1)))
	require.NoError(t, err)
	_, err = store.Create("two", []byte(strings.Replace(proposal("proposed", ""), "slug: demo", "slug: two", 1)))
	require.NoError(t, err)

	cfg := config.Config{Lenses: map[string]config.LensConfig{
		"threat-model": {Title: "Threat model", Guidance: "docs/lenses/missing.md"},
	}}
	findings, err := check.All(store, check.Options{ProjectDir: root, Config: cfg})
	require.NoError(t, err)

	var lensFindings []check.Finding
	for _, finding := range findings {
		if finding.Rule == "lens" {
			lensFindings = append(lensFindings, finding)
		}
	}
	require.Len(t, lensFindings, 1)
	assert.Equal(t, filepath.Join(root, config.ProjectFile), lensFindings[0].Path)
	assert.Equal(t, check.Error, lensFindings[0].Severity)
	assert.Contains(t, lensFindings[0].Message, "threat-model")
}
