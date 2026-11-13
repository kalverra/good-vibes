package check_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/check"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/fsx"
)

const (
	validDesign = "# Design: Demo\n\n## Context\n\nA.\n\n## Approach\n\nB.\n\n## Verification\n\nV.\n\n## Risks\n\nC.\n\n" +
		"## TODO\n\n### Phase 1: One\n- [ ] task\n- [ ] Docs: none (n/a)\n"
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
	return change.NewDependencies(change.NewStore(filepath.Dir(c.Dir)), "")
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

	assert.Empty(t, check.Change(c, config.Config{}, noDependencies(c)))
}

func TestChangeSlugMismatch(t *testing.T) {
	t.Parallel()
	text := "---\nslug: other\nstatus: proposed\ncreated: 2026-10-28\n---\n# Demo\n\n## Context\n\n## Goals and non-goals\n\n## Decision\n"
	c := newChange(t, text, "")

	findings := check.Change(c, config.Config{}, noDependencies(c))
	require.Len(t, findings, 1)
	assert.Contains(t, findings[0].Message, "does not match")
}

func TestChangeMissingSections(t *testing.T) {
	t.Parallel()
	text := "---\nslug: demo\nstatus: proposed\ncreated: 2026-10-28\n---\n# Demo\n\n## Context\n\nA.\n"
	c := newChange(t, text, "")

	got := messages(check.Change(c, config.Config{}, noDependencies(c)))
	assert.Contains(t, got, `proposal: missing "## Goals and non-goals" section`)
	assert.Contains(t, got, `proposal: missing "## Decision" section`)
}

func TestChangeInvalidStatusAndDate(t *testing.T) {
	t.Parallel()
	text := "---\nslug: demo\nstatus: thinking\ncreated: someday\n---\n# Demo\n\n## Context\n\n## Goals and non-goals\n\n## Decision\n"
	c := newChange(t, text, "")

	got := messages(check.Change(c, config.Config{}, noDependencies(c)))
	require.Len(t, got, 2)
	assert.Contains(t, got[0], "status")
	assert.Contains(t, got[1], "created")
}

func TestChangeRequiresDesignWhenDesigned(t *testing.T) {
	t.Parallel()
	c := newChange(t, proposal("designed", ""), "")

	findings := check.Change(c, config.Config{}, noDependencies(c))
	require.Len(t, findings, 1)
	assert.Contains(t, findings[0].Message, "is missing")
}

func TestChangeValidDesign(t *testing.T) {
	t.Parallel()
	c := newChange(t, proposal("designed", ""), validDesign)

	assert.Empty(t, check.Change(c, config.Config{}, noDependencies(c)))
}

func TestChangeBadProposalEffort(t *testing.T) {
	t.Parallel()
	text := proposal("proposed", "effort: extreme\n")
	c := newChange(t, text, "")

	findings := check.Change(c, config.Config{}, noDependencies(c))
	require.Len(t, findings, 1)
	assert.Equal(t, "effort", findings[0].Rule)
	assert.Equal(t, c.ProposalPath(), findings[0].Path)
	assert.Equal(t, fmt.Sprintf("line %d: effort %q is not easy, medium, or hard",
		lineOf(text, "effort:"), "extreme"), findings[0].Message)
}

func TestChangeBadDesignEffort(t *testing.T) {
	t.Parallel()
	design := "# Design: Demo\n\n## Context\n\nA.\n\n## Approach\n\nB.\n\n## Verification\n\nV.\n\n" +
		"## Risks\n\nC.\n\n## TODO\n\nEffort: extreme (too much)\n\n" +
		"### Phase 1: One\n- [ ] task\n- [ ] Docs: none (n/a)\n"
	c := newChange(t, proposal("proposed", ""), design)

	findings := check.Change(c, config.Config{}, noDependencies(c))
	require.Len(t, findings, 1)
	assert.Equal(t, "effort", findings[0].Rule)
	assert.Equal(t, c.DesignPath(), findings[0].Path)
	assert.Equal(t, fmt.Sprintf("line %d: effort %q is not easy, medium, or hard",
		lineOf(design, "Effort:"), "extreme"), findings[0].Message)
}

func TestChangeBadPhaseEffort(t *testing.T) {
	t.Parallel()
	design := "# Design: Demo\n\n## Context\n\nA.\n\n## Approach\n\nB.\n\n## Verification\n\nV.\n\n" +
		"## Risks\n\nC.\n\n## TODO\n\n### Phase 1: One\nEffort: EPIC (too much)\n" +
		"- [ ] task\n- [ ] Docs: none (n/a)\n"
	c := newChange(t, proposal("proposed", ""), design)

	findings := check.Change(c, config.Config{}, noDependencies(c))
	require.Len(t, findings, 1)
	assert.Equal(t, "effort", findings[0].Rule)
	assert.Equal(t, c.DesignPath(), findings[0].Path)
	assert.Equal(t, fmt.Sprintf("line %d: effort %q is not easy, medium, or hard",
		lineOf(design, "Effort:"), "EPIC"), findings[0].Message)
}

func TestChangeUnratedEffortPasses(t *testing.T) {
	t.Parallel()
	c := newChange(t, proposal("designed", ""), validDesign)

	assert.Empty(t, check.Change(c, config.Config{}, noDependencies(c)))
}

func TestChangeAcceptsRunSummary(t *testing.T) {
	t.Parallel()
	c := newChange(t, proposal("designed", ""), validDesign)
	summary := "---\nslug: demo\nrun: 20261028-120000-demo\noutcome: done\ngenerated: 2026-10-28T12:00:00Z\n---\n" +
		"# Run summary: demo\n\n## Outcome\n\nDone.\n"
	require.NoError(t, fsx.WriteFile(c.SummaryPath(), []byte(summary)))

	assert.Empty(t, check.Change(c, config.Config{}, noDependencies(c)),
		"the run summary lives in the change folder and is not a design or proposal")
}

func TestChangeDesignMissingSection(t *testing.T) {
	t.Parallel()
	design := "## TODO\n\n### Phase 1: One\n- [ ] task\n- [ ] Docs: none (n/a)\n"
	c := newChange(t, proposal("proposed", ""), design)

	got := messages(check.Change(c, config.Config{}, noDependencies(c)))
	assert.Contains(t, got, `design: missing "## Context" section`)
	assert.Contains(t, got, `design: missing "## Approach" section`)
	assert.Contains(t, got, `design: missing "## Verification" section`)
	assert.Contains(t, got, `design: missing "## Risks" section`)
}

func TestChangeDesignTodoProblems(t *testing.T) {
	t.Parallel()
	design := "# Design\n\n## Context\n\n## Approach\n\n## Verification\n\n## Risks\n\n## TODO\n\n### Phase 1: Empty\n"
	c := newChange(t, proposal("proposed", ""), design)

	got := messages(check.Change(c, config.Config{}, noDependencies(c)))
	require.Len(t, got, 1)
	assert.Contains(t, got[0], "todo: phase")
	assert.Contains(t, got[0], "no tasks")
}

func TestChangeTickets(t *testing.T) {
	t.Parallel()
	c := newChange(t, proposal("proposed", "tickets: [jira:PLAT-123]\n"), "")

	// A link to an unconfigured system stays valid but cannot be fetched.
	findings := check.Change(c, config.Config{}, noDependencies(c))
	require.Len(t, findings, 1)
	assert.Equal(t, "tickets", findings[0].Rule)
	assert.Equal(t, check.Warn, findings[0].Severity)
	assert.Contains(t, findings[0].Message, `ticket system "jira" is not configured`)
	assert.Contains(t, findings[0].Message, "[tickets.jira]")

	configured := config.Config{Tickets: map[string]config.TicketSystem{
		"jira": {Fetch: []string{"twg", "context", "jira", "workitem", "{key}"}},
	}}
	assert.Empty(t, check.Change(c, configured, noDependencies(c)))

	// A table without a fetch command is a warning, not an error.
	noFetch := config.Config{Tickets: map[string]config.TicketSystem{"jira": {}}}
	findings = check.Change(c, noFetch, noDependencies(c))
	require.Len(t, findings, 1)
	assert.Equal(t, check.Warn, findings[0].Severity)
	assert.Contains(t, findings[0].Message, "has no fetch command")

	// A malformed reference stays an error, and is not also warned about.
	bad := newChange(t, proposal("proposed", "tickets: [\"not a ref\"]\n"), "")
	findings = check.Change(bad, config.Config{}, noDependencies(bad))
	require.Len(t, findings, 1)
	assert.Equal(t, "tickets", findings[0].Rule)
	assert.Equal(t, check.Error, findings[0].Severity)
	assert.Contains(t, findings[0].Message, "not a ref")
}

func TestChangeTicketsWarnsOncePerSystem(t *testing.T) {
	t.Parallel()
	c := newChange(t, proposal("proposed", "tickets: [jira:PLAT-123, jira:PLAT-124]\n"), "")

	findings := check.Change(c, config.Config{}, noDependencies(c))
	require.Len(t, findings, 1, "one warning covers every ticket in a system")
	assert.Equal(t, check.Warn, findings[0].Severity)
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

			findings := check.Change(c, cfg, noDependencies(c))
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

func TestDocsFastSkipsIndexAndStale(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	cfg := config.Config{Docs: config.DocsConfig{
		Root:  "docs",
		Types: map[string]config.DocType{"guide": {Dir: "guides"}},
	}}
	doc := "---\nid: demo\ntitle: Demo\ntype: guide\nsummary: A doc.\nlast_verified: 2026-10-28\n---\n# Demo\n"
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
