package change_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/docs"
	"github.com/kalverra/good-vibes/internal/docshape"
	"github.com/kalverra/good-vibes/internal/markdown"
)

const finishedDesign = "# Design\n\n## Context\n\nA.\n\n## Approach\n\nB.\n\n## Verification\n\nV.\n\n## Risks\n\nC.\n\n" +
	"## TODO\n\n### Phase 1: One\n- [x] task\n- [x] Docs: none (n/a)\n"

// forceSkips is the skip set the closing package builds from --force.
var forceSkips = map[string]bool{
	change.CheckUnfinishedTasks: true,
	change.CheckOpenReviews:     true,
	change.CheckCloseout:        true,
	change.CheckExistingADR:     true,
}

const closeoutText = "# Close-out\n\n## Overview\n\n```mermaid\nflowchart LR\n  API --> Limiter\n```\n\n" +
	"## Consequences\n\nKeys need quotas.\n\n" +
	"## Alternatives considered\n\nA global limit.\n\n" +
	"## Implementation notes\n\n<!-- hint -->\nThe limiter is per process.\n\n" +
	"## Follow-ups\n\nNone.\n"

// doneFixture creates a store with one finished change and its close-out.
func doneFixture(t *testing.T, design string) (*change.Store, *change.Change, string) {
	t.Helper()
	root := t.TempDir()
	store := change.NewStore(root)
	c, err := store.Create("rate-limit-api", []byte(proposalText))
	require.NoError(t, err)
	if design != "" {
		writeFile(t, c.DesignPath(), design)
	}
	writeFile(t, c.CloseoutPath(), closeoutText)
	return store, c, filepath.Join(root, "docs", "decisions", "rate-limit-api.md")
}

func TestDoneWritesADRAndRemovesChange(t *testing.T) {
	t.Parallel()
	store, c, adrPath := doneFixture(t, finishedDesign)

	result, err := store.Done("rate-limit-api", change.DoneOptions{ADRPath: adrPath})
	require.NoError(t, err)

	assert.Equal(t, adrPath, result.ADRPath)
	assert.Equal(t, c.Dir, result.Removed)
	assert.NoDirExists(t, c.Dir)
	assert.NoDirExists(t, filepath.Join(store.Root, change.ArchiveDir))

	doc, err := docs.Load(adrPath)
	require.NoError(t, err)
	assert.Equal(t, change.ADRID("rate-limit-api"), doc.Meta.ID)
	assert.Equal(t, "Rate limit the API", doc.Meta.Title)
	assert.Equal(t, "decision", doc.Meta.Type)
	assert.Equal(t, "Add per-key limits.", doc.Meta.Summary)
	assert.NotEmpty(t, doc.Meta.Closed, "a close writes the date it ran")
	assert.Empty(t, doc.Meta.Tickets)
	assert.Empty(t, doc.Meta.BuildsOn)
	assert.True(t, markdown.HasSection(doc.Body, "Context"))
	assert.True(t, markdown.HasSection(doc.Body, "Goals and non-goals"))
	assert.True(t, markdown.HasSection(doc.Body, "Decision"))
	contextBody, ok := markdown.SectionBody(doc.Body, "Context")
	require.True(t, ok)
	assert.Equal(t, "Clients hammer the API. One client can starve everyone else.", contextBody)
	assert.Equal(t, []string{
		"Context",
		"Goals and non-goals",
		"Decision",
		"Overview",
		"Consequences",
		"Alternatives considered",
		"Implementation notes",
		"Follow-ups",
	}, markdown.Sections(doc.Body))
	notes, ok := markdown.SectionBody(doc.Body, "Implementation notes")
	require.True(t, ok)
	assert.Equal(t, "The limiter is per process.", notes)
}

func TestDoneCarriesAreaAndReplacesIntoADR(t *testing.T) {
	t.Parallel()
	store, c, adrPath := doneFixture(t, finishedDesign)
	proposal, err := c.LoadProposal()
	require.NoError(t, err)
	proposal.Meta.Area = "api"
	proposal.Meta.Replaces = []string{"old-limits", "older-limits"}
	proposal.Meta.Breaking = "  Rename the limits flag to --max-requests.  "
	require.NoError(t, proposal.Save())

	_, err = store.Done("rate-limit-api", change.DoneOptions{
		ADRPath: adrPath,
		Areas:   []string{"api", "docs"},
	})
	require.NoError(t, err)

	doc, err := docs.Load(adrPath)
	require.NoError(t, err)
	assert.Equal(t, "api", doc.Meta.Area)
	assert.Equal(t, []string{"adr-old-limits", "adr-older-limits"}, doc.Meta.Replaces)
	assert.Equal(t, "Rename the limits flag to --max-requests.", doc.Meta.Breaking)
}

func TestDoneAreaCheck(t *testing.T) {
	t.Parallel()
	store, c, adrPath := doneFixture(t, finishedDesign)

	_, err := store.Done("rate-limit-api", change.DoneOptions{
		ADRPath: adrPath,
		Areas:   []string{"api", "docs"},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), change.CheckArea+": no area; set one of api, docs; --force skips this check")
	assert.NoFileExists(t, adrPath)

	proposal, err := c.LoadProposal()
	require.NoError(t, err)
	proposal.Meta.Area = "nope"
	require.NoError(t, proposal.Save())

	_, err = store.Done("rate-limit-api", change.DoneOptions{
		ADRPath: adrPath,
		Areas:   []string{"api", "docs"},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), `area: area "nope" is not declared; set one of api, docs; --force skips this check`)
	assert.NoFileExists(t, adrPath)

	_, err = store.Done("rate-limit-api", change.DoneOptions{
		ADRPath: adrPath,
		Areas:   []string{"api", "docs"},
		Skips:   map[string]bool{change.CheckArea: true},
	})
	require.NoError(t, err)
}

func TestDoneCarriesDocsCheckedIntoADR(t *testing.T) {
	t.Parallel()
	store, c, adrPath := doneFixture(t, finishedDesign)
	writeFile(t, c.SummaryPath(), "---\nslug: rate-limit-api\nrun: 20261028-120000\noutcome: done\n---\n\n"+
		"# Run summary: rate-limit-api\n\n## Final gate\n\n- Open issues: none\n\n"+
		"## Docs checked\n\n"+
		"- docs/concepts/living-docs.md — updated\n"+
		"- docs/reference/config.md — still true: no key changed (top)\n")

	_, err := store.Done("rate-limit-api", change.DoneOptions{ADRPath: adrPath})
	require.NoError(t, err)

	doc, err := docs.Load(adrPath)
	require.NoError(t, err)
	assert.Equal(t, []string{
		"Context",
		"Goals and non-goals",
		"Decision",
		"Overview",
		"Consequences",
		"Alternatives considered",
		"Implementation notes",
		"Follow-ups",
		"Docs checked",
	}, markdown.Sections(doc.Body), "the doc verdicts are the ADR's last section")
	body, ok := markdown.SectionBody(doc.Body, "Docs checked")
	require.True(t, ok)
	assert.Equal(t, "- docs/concepts/living-docs.md — updated\n"+
		"- docs/reference/config.md — still true: no key changed (top)", body)
}

func TestDoneCarriesCloseoutDocsCheckedIntoADR(t *testing.T) {
	t.Parallel()
	store, c, adrPath := doneFixture(t, finishedDesign)
	writeFile(t, c.CloseoutPath(), closeoutText+"\n## Docs checked\n\n"+
		"- docs/concepts/living-docs.md — updated\n"+
		"- docs/reference/config.md — still true: no key changed (top)\n")

	_, err := store.Done("rate-limit-api", change.DoneOptions{ADRPath: adrPath})
	require.NoError(t, err)

	doc, err := docs.Load(adrPath)
	require.NoError(t, err)
	assert.Equal(t, []string{
		"Context",
		"Goals and non-goals",
		"Decision",
		"Overview",
		"Consequences",
		"Alternatives considered",
		"Implementation notes",
		"Follow-ups",
		"Docs checked",
	}, markdown.Sections(doc.Body), "a session change's verdicts are the ADR's last section")
	body, ok := markdown.SectionBody(doc.Body, "Docs checked")
	require.True(t, ok)
	assert.Equal(t, "- docs/concepts/living-docs.md — updated\n"+
		"- docs/reference/config.md — still true: no key changed (top)", body)
}

func TestDoneLeavesADRAloneWhenTheSummaryJudgedNoDocs(t *testing.T) {
	t.Parallel()
	store, c, adrPath := doneFixture(t, finishedDesign)
	writeFile(t, c.SummaryPath(), "---\nslug: rate-limit-api\noutcome: done\n---\n\n# Run summary\n\n## Final gate\n\n")

	_, err := store.Done("rate-limit-api", change.DoneOptions{ADRPath: adrPath})
	require.NoError(t, err)

	doc, err := docs.Load(adrPath)
	require.NoError(t, err)
	assert.NotContains(t, markdown.Sections(doc.Body), "Docs checked")
}

func TestDoneWritesProvenanceToADR(t *testing.T) {
	t.Parallel()
	store, _, adrPath := doneFixture(t, finishedDesign)

	_, err := store.Done("rate-limit-api", change.DoneOptions{
		ADRPath: adrPath,
		Provenance: change.DoneProvenance{
			Touched: []string{"internal/api", "internal/store"},
			Related: []string{"api-limits", "living-docs"},
		},
	})
	require.NoError(t, err)

	doc, err := docs.Load(adrPath)
	require.NoError(t, err)
	assert.Equal(t, []string{"internal/api", "internal/store"}, doc.Meta.Touched)
	assert.Equal(t, []string{"api-limits", "living-docs"}, doc.Meta.Related)
}

func TestDoneWritesClosedTicketsAndBuildsOn(t *testing.T) {
	t.Parallel()
	store, c, adrPath := doneFixture(t, finishedDesign)
	proposal, err := c.LoadProposal()
	require.NoError(t, err)
	proposal.Meta.Tickets = []string{"gh:12", "jira:ABC-1"}
	require.NoError(t, proposal.Save())

	// The clock reads local evening; the ADR records the UTC day.
	clock := time.Date(2026, 11, 25, 23, 30, 0, 0, time.FixedZone("evening", -7*60*60))
	_, err = store.Done("rate-limit-api", change.DoneOptions{
		ADRPath: adrPath,
		Now:     func() time.Time { return clock },
		Provenance: change.DoneProvenance{
			BuildsOn: []string{"adr-base"},
		},
	})
	require.NoError(t, err)

	doc, err := docs.Load(adrPath)
	require.NoError(t, err)
	assert.Equal(t, "2026-11-26", doc.Meta.Closed, "closed is the UTC date")
	assert.Equal(t, []string{"gh:12", "jira:ABC-1"}, doc.Meta.Tickets)
	assert.Equal(t, []string{"adr-base"}, doc.Meta.BuildsOn)
}

func TestDoneUsesProposalSummary(t *testing.T) {
	t.Parallel()
	store, c, adrPath := doneFixture(t, finishedDesign)
	proposal, err := c.LoadProposal()
	require.NoError(t, err)
	proposal.Meta.Summary = "Limits are keyed by client."
	require.NoError(t, proposal.Save())

	_, err = store.Done("rate-limit-api", change.DoneOptions{ADRPath: adrPath})
	require.NoError(t, err)

	doc, err := docs.Load(adrPath)
	require.NoError(t, err)
	assert.Equal(t, "Limits are keyed by client.", doc.Meta.Summary)
}

func TestDoneRequiresCloseout(t *testing.T) {
	t.Parallel()
	store, c, adrPath := doneFixture(t, finishedDesign)
	require.NoError(t, os.Remove(c.CloseoutPath()))

	_, err := store.Done("rate-limit-api", change.DoneOptions{ADRPath: adrPath})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no closeout.md")
	assert.Contains(t, err.Error(), "close skill")
	assert.DirExists(t, c.Dir)
	assert.NoFileExists(t, adrPath)

	_, err = store.Done("rate-limit-api", change.DoneOptions{ADRPath: adrPath, Skips: forceSkips})
	require.NoError(t, err)
	doc, err := docs.Load(adrPath)
	require.NoError(t, err)
	assert.Equal(t, []string{"Context", "Goals and non-goals", "Decision"}, markdown.Sections(doc.Body))
}

func TestDoneClosesCloseoutWithDraftFrontMatter(t *testing.T) {
	t.Parallel()
	store, c, adrPath := doneFixture(t, finishedDesign)
	writeFile(t, c.CloseoutPath(), "---\ndraft: true\n---\n\n"+closeoutText)

	// An older closeout.md carrying draft: true closes without --force, and the
	// ADR never carries the marker.
	_, err := store.Done("rate-limit-api", change.DoneOptions{ADRPath: adrPath})
	require.NoError(t, err)
	doc, err := docs.Load(adrPath)
	require.NoError(t, err)
	assert.NotContains(t, doc.Body, "draft: true")
	assert.Equal(t, []string{
		"Context",
		"Goals and non-goals",
		"Decision",
		"Overview",
		"Consequences",
		"Alternatives considered",
		"Implementation notes",
		"Follow-ups",
	}, markdown.Sections(doc.Body))
}

func TestDoneRejectsIncompleteCloseout(t *testing.T) {
	t.Parallel()
	store, c, adrPath := doneFixture(t, finishedDesign)
	writeFile(t, c.CloseoutPath(), "# Close-out\n\n## Consequences\n\n<!-- todo -->\n\n## Follow-ups\n\nNone.\n")

	_, err := store.Done("rate-limit-api", change.DoneOptions{ADRPath: adrPath, Skips: forceSkips})
	require.Error(t, err)
	assert.Contains(t, err.Error(), `missing "## Overview"`)
	assert.Contains(t, err.Error(), `"## Consequences" is empty`)
	assert.Contains(t, err.Error(), `missing "## Alternatives considered"`)
	assert.Contains(t, err.Error(), `missing "## Implementation notes"`)
	assert.NotContains(t, err.Error(), "Follow-ups")
	assert.DirExists(t, c.Dir)
	assert.NoFileExists(t, adrPath)
}

func TestCloseoutSectionsRequiresOverviewMermaid(t *testing.T) {
	t.Parallel()
	const tail = "## Consequences\n\nNone.\n\n## Alternatives considered\n\nNone.\n\n" +
		"## Implementation notes\n\nNone.\n\n## Follow-ups\n\nNone.\n"

	tests := []struct {
		name    string
		body    string
		wantErr string
	}{
		{
			name:    "missing overview",
			body:    "# Close-out\n\n" + tail,
			wantErr: `missing "## Overview"`,
		},
		{
			name:    "empty overview",
			body:    "# Close-out\n\n## Overview\n\n<!-- hint -->\n\n" + tail,
			wantErr: `"## Overview" is empty; include a mermaid diagram visualizing the overall changes`,
		},
		{
			name:    "unclosed hint counts as empty",
			body:    "# Close-out\n\n## Overview\n\n<!-- hint runs on\nand on\n\n" + tail,
			wantErr: `"## Overview" is empty; include a mermaid diagram visualizing the overall changes`,
		},
		{
			name:    "overview without mermaid fence",
			body:    "# Close-out\n\n## Overview\n\nPlain prose without a diagram.\n\n" + tail,
			wantErr: `"## Overview" must include a mermaid diagram visualizing the overall changes`,
		},
		{
			name:    "overview with non-mermaid fence",
			body:    "# Close-out\n\n## Overview\n\n```go\nfunc f() {}\n```\n\n" + tail,
			wantErr: `"## Overview" must include a mermaid diagram visualizing the overall changes`,
		},
		{
			name: "valid overview with mermaid fence",
			body: "# Close-out\n\n## Overview\n\n```mermaid\nflowchart LR\n  A --> B\n```\n\n" + tail,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			c := &change.Closeout{Path: "changes/feat/closeout.md", Body: tt.body}
			sections, err := c.Sections()
			if tt.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)
				assert.NotContains(t, err.Error(), `"None."`)
				return
			}
			require.NoError(t, err)
			require.Len(t, sections, len(docshape.CloseoutSections()))
			assert.Contains(t, sections[0], "```mermaid")
		})
	}
}

func TestDoneRefusesUnfinishedTasks(t *testing.T) {
	t.Parallel()
	design := "# Design\n\n## Context\n\n## Approach\n\n## Risks\n\n" +
		"## TODO\n\n### Phase 1: One\n- [ ] task\n- [ ] Docs: none (n/a)\n"
	store, c, adrPath := doneFixture(t, design)

	_, err := store.Done("rate-limit-api", change.DoneOptions{ADRPath: adrPath})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "0 of 2 tasks done")
	assert.DirExists(t, c.Dir)
	assert.NoFileExists(t, adrPath)
}

func TestDoneForceClosesUnfinished(t *testing.T) {
	t.Parallel()
	design := "# Design\n\n## Context\n\n## Approach\n\n## Risks\n\n" +
		"## TODO\n\n### Phase 1: One\n- [ ] task\n- [ ] Docs: none (n/a)\n"
	store, c, adrPath := doneFixture(t, design)

	_, err := store.Done("rate-limit-api", change.DoneOptions{ADRPath: adrPath, Skips: forceSkips})
	require.NoError(t, err)
	assert.NoDirExists(t, c.Dir)
	assert.FileExists(t, adrPath)
}

func TestDoneRequiresDesign(t *testing.T) {
	t.Parallel()
	store, _, adrPath := doneFixture(t, "")

	_, err := store.Done("rate-limit-api", change.DoneOptions{ADRPath: adrPath})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no design.md")
}

func TestDoneRejectsRejectedChange(t *testing.T) {
	t.Parallel()
	store, c, adrPath := doneFixture(t, finishedDesign)
	proposal, err := c.LoadProposal()
	require.NoError(t, err)
	proposal.Meta.Status = change.StatusRejected
	require.NoError(t, proposal.Save())

	_, err = store.Done("rate-limit-api", change.DoneOptions{ADRPath: adrPath})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "rejected")
}

func TestDoneRefusesExistingADR(t *testing.T) {
	t.Parallel()
	store, c, adrPath := doneFixture(t, finishedDesign)
	writeFile(t, adrPath, "# existing\n")

	_, err := store.Done("rate-limit-api", change.DoneOptions{ADRPath: adrPath})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "already exists")
	assert.DirExists(t, c.Dir)

	_, err = store.Done("rate-limit-api", change.DoneOptions{ADRPath: adrPath, Skips: forceSkips})
	require.NoError(t, err)
}

func TestDoneRequiresProposalSections(t *testing.T) {
	t.Parallel()
	store, _, adrPath := doneFixture(t, finishedDesign)
	c, err := store.Get("rate-limit-api")
	require.NoError(t, err)
	writeFile(t, c.ProposalPath(), "---\nslug: rate-limit-api\nstatus: proposed\ncreated: 2026-10-28\n---\n"+
		"# Title\n\n## Context\n\nA.\n\n## Goals and non-goals\n\nB.\n")

	_, err = store.Done("rate-limit-api", change.DoneOptions{ADRPath: adrPath})
	require.Error(t, err)
	assert.Contains(t, err.Error(), `missing the "Decision" section`)
	assert.NoFileExists(t, adrPath)
}

func TestDoneCarriesExtraProposalSectionsIntoADR(t *testing.T) {
	t.Parallel()
	t.Run("keeps an extra section after the standard ones", func(t *testing.T) {
		t.Parallel()
		store, c, adrPath := doneFixture(t, finishedDesign)
		proposal, err := c.LoadProposal()
		require.NoError(t, err)
		proposal.Body = strings.Replace(
			proposal.Body,
			"## Decision",
			"## Threat model\n\nA stolen key reaches one tenant.\n\n## Decision",
			1,
		)
		require.NoError(t, proposal.Save())

		_, err = store.Done("rate-limit-api", change.DoneOptions{ADRPath: adrPath})
		require.NoError(t, err)

		doc, err := docs.Load(adrPath)
		require.NoError(t, err)
		assert.Equal(t, []string{
			"Context",
			"Goals and non-goals",
			"Decision",
			"Threat model",
			"Overview",
			"Consequences",
			"Alternatives considered",
			"Implementation notes",
			"Follow-ups",
		}, markdown.Sections(doc.Body))
		body, ok := markdown.SectionBody(doc.Body, "Threat model")
		require.True(t, ok)
		assert.Equal(t, "A stolen key reaches one tenant.", body)

		// An extra section must not trip the decision type's lint.
		cfg := config.DocsConfig{
			Root: "docs",
			Lint: config.LintConfig{Existing: "error", Changed: "error", SummaryMax: docs.DefaultSummaryMax},
			Types: map[string]config.DocType{
				"decision": {Dir: "decisions", RequiredSections: docshape.ProposalSections()},
			},
		}
		scan, err := docs.NewTree(store.Root, cfg).Scan()
		require.NoError(t, err)
		assert.Empty(t, scan.Lint(cfg, docs.LintOptions{}))
	})

	t.Run("writes only the standard sections without one", func(t *testing.T) {
		t.Parallel()
		store, _, adrPath := doneFixture(t, finishedDesign)

		_, err := store.Done("rate-limit-api", change.DoneOptions{ADRPath: adrPath})
		require.NoError(t, err)

		doc, err := docs.Load(adrPath)
		require.NoError(t, err)
		assert.Equal(t, []string{
			"Context",
			"Goals and non-goals",
			"Decision",
			"Overview",
			"Consequences",
			"Alternatives considered",
			"Implementation notes",
			"Follow-ups",
		}, markdown.Sections(doc.Body))
	})
}

func TestDoneStripsHintsFromCopiedProposalSections(t *testing.T) {
	t.Parallel()
	store, c, adrPath := doneFixture(t, finishedDesign)
	proposal, err := c.LoadProposal()
	require.NoError(t, err)
	proposal.Body = strings.Replace(
		proposal.Body,
		"Clients hammer the API.",
		"<!-- a hint left in the proposal -->\nClients hammer the API.",
		1,
	)
	proposal.Body = strings.Replace(
		proposal.Body,
		"## Decision",
		"## Threat model\n\n<!-- lens guidance: who can reach what? -->\nA stolen key reaches one tenant.\n\n## Decision",
		1,
	)
	require.NoError(t, proposal.Save())

	_, err = store.Done("rate-limit-api", change.DoneOptions{ADRPath: adrPath})
	require.NoError(t, err)

	doc, err := docs.Load(adrPath)
	require.NoError(t, err)
	assert.NotContains(t, doc.Body, "<!--", "no hint comment reaches the ADR")
	assert.NotContains(t, doc.Body, "a hint left in the proposal")
	assert.NotContains(t, doc.Body, "lens guidance")
	context, ok := markdown.SectionBody(doc.Body, "Context")
	require.True(t, ok)
	assert.Equal(t, "Clients hammer the API. One client can starve everyone else.", context)
	lens, ok := markdown.SectionBody(doc.Body, "Threat model")
	require.True(t, ok)
	assert.Equal(t, "A stolen key reaches one tenant.", lens)
}

func TestDoneMergesAProposalSectionIntoItsCloseoutSection(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name         string
		heading      string
		body         string
		closeoutBody string
		wantJoined   string
		want         string
	}{
		{
			name:    "same heading",
			heading: "Alternatives considered",
			body:    "A token bucket.",
			want:    "A token bucket.\n\nA global limit.",
		},
		{
			name:    "case-only difference",
			heading: "Alternatives Considered",
			body:    "A token bucket.",
			want:    "A token bucket.\n\nA global limit.",
		},
		{
			name:    "comments only",
			heading: "Alternatives considered",
			body:    "<!-- hint -->",
			want:    "A global limit.",
		},
		{
			name:         "held prose and close-out list",
			heading:      "Alternatives considered",
			body:         "A token bucket.",
			closeoutBody: "- A global limit.\n- A regional limit.",
			want:         "A token bucket.\n\n- A global limit.\n- A regional limit.",
		},
		{
			name:         "lists join without a blank line",
			heading:      "Alternatives considered",
			body:         "- A token bucket.\n- A leaky bucket.",
			closeoutBody: "- A global limit.",
			want:         "- A token bucket.\n- A leaky bucket.\n- A global limit.",
		},
		{
			name:         "wrapped bullet joins a close-out list",
			heading:      "Alternatives considered",
			body:         "- **A:** a bucket per tenant that wraps\n  onto a continuation line.",
			closeoutBody: "- A global limit.",
			wantJoined:   "onto a continuation line.\n- A global limit.",
			want:         "- **A:** a bucket per tenant that wraps\n  onto a continuation line.\n- A global limit.",
		},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			store, c, adrPath := doneFixture(t, finishedDesign)
			if tt.closeoutBody != "" {
				closeout, err := os.ReadFile(c.CloseoutPath())
				require.NoError(t, err)
				writeFile(t, c.CloseoutPath(), strings.Replace(
					string(closeout),
					"A global limit.",
					tt.closeoutBody,
					1,
				))
			}
			proposal, err := c.LoadProposal()
			require.NoError(t, err)
			proposal.Body = strings.Replace(
				proposal.Body,
				"## Decision",
				"## "+tt.heading+"\n\n"+tt.body+"\n\n## Decision",
				1,
			)
			require.NoError(t, proposal.Save())

			_, err = store.Done("rate-limit-api", change.DoneOptions{ADRPath: adrPath})
			require.NoError(t, err)

			doc, err := docs.Load(adrPath)
			require.NoError(t, err)
			assert.Equal(t, []string{
				"Context",
				"Goals and non-goals",
				"Decision",
				"Overview",
				"Consequences",
				"Alternatives considered",
				"Implementation notes",
				"Follow-ups",
			}, markdown.Sections(doc.Body), "the merged section sits at the close-out's position")
			body, ok := markdown.SectionBody(doc.Body, "Alternatives considered")
			require.True(t, ok)
			assert.Equal(t, tt.want, body, "the proposal's text comes first")
			if tt.wantJoined != "" {
				assert.Contains(t, body, tt.wantJoined, "the continuation line joins the next bullet directly")
			}
		})
	}
}

func TestDoneMergesAProposalSectionIntoDocsChecked(t *testing.T) {
	t.Parallel()
	store, c, adrPath := doneFixture(t, finishedDesign)
	proposal, err := c.LoadProposal()
	require.NoError(t, err)
	proposal.Body = strings.Replace(
		proposal.Body,
		"## Decision",
		"## Docs checked\n\n- docs/concepts/proposal.md — read\n\n## Decision",
		1,
	)
	require.NoError(t, proposal.Save())
	writeFile(t, c.SummaryPath(), "---\nslug: rate-limit-api\noutcome: done\n---\n\n# Run summary\n\n"+
		"## Docs checked\n\n- docs/concepts/living-docs.md — updated\n")

	_, err = store.Done("rate-limit-api", change.DoneOptions{ADRPath: adrPath})
	require.NoError(t, err)

	doc, err := docs.Load(adrPath)
	require.NoError(t, err)
	assert.Equal(t, []string{
		"Context",
		"Goals and non-goals",
		"Decision",
		"Overview",
		"Consequences",
		"Alternatives considered",
		"Implementation notes",
		"Follow-ups",
		"Docs checked",
	}, markdown.Sections(doc.Body))
	body, ok := markdown.SectionBody(doc.Body, "Docs checked")
	require.True(t, ok)
	assert.Equal(t, "- docs/concepts/proposal.md — read\n- docs/concepts/living-docs.md — updated", body,
		"two lists join without the blank line MD076 flags")
}

func TestDoneForceWithoutCloseoutKeepsAProposalSection(t *testing.T) {
	t.Parallel()
	store, c, adrPath := doneFixture(t, finishedDesign)
	require.NoError(t, os.Remove(c.CloseoutPath()))
	proposal, err := c.LoadProposal()
	require.NoError(t, err)
	proposal.Body = strings.Replace(
		proposal.Body,
		"## Decision",
		"## Alternatives considered\n\nA token bucket.\n\n## Decision",
		1,
	)
	require.NoError(t, proposal.Save())

	_, err = store.Done("rate-limit-api", change.DoneOptions{ADRPath: adrPath, Skips: forceSkips})
	require.NoError(t, err)

	doc, err := docs.Load(adrPath)
	require.NoError(t, err)
	assert.Equal(t, []string{
		"Context",
		"Goals and non-goals",
		"Decision",
		"Alternatives considered",
	}, markdown.Sections(doc.Body), "a proposal section no later step writes stays put")
	body, ok := markdown.SectionBody(doc.Body, "Alternatives considered")
	require.True(t, ok)
	assert.Equal(t, "A token bucket.", body)
}

func TestDoneRefusesARepeatedProposalHeading(t *testing.T) {
	t.Parallel()
	store, c, adrPath := doneFixture(t, finishedDesign)
	proposal, err := c.LoadProposal()
	require.NoError(t, err)
	proposal.Body = strings.Replace(
		proposal.Body,
		"## Decision",
		"## Threat model\n\nA stolen key reaches one tenant.\n\n"+
			"## Threat model\n\nA stolen key reaches another.\n\n## Decision",
		1,
	)
	require.NoError(t, proposal.Save())

	_, err = store.Done("rate-limit-api", change.DoneOptions{ADRPath: adrPath})
	require.Error(t, err)
	assert.Contains(t, err.Error(), `the ADR would have two "Threat model" sections`)
	assert.Contains(t, err.Error(), c.ProposalPath())
	assert.DirExists(t, c.Dir, "a refused close deletes nothing")
	assert.NoFileExists(t, adrPath, "a refused close writes no ADR")
}

func TestDoneRefusesARepeatedSectionThatWouldMerge(t *testing.T) {
	t.Parallel()
	store, c, adrPath := doneFixture(t, finishedDesign)
	proposal, err := c.LoadProposal()
	require.NoError(t, err)
	proposal.Body = strings.Replace(
		proposal.Body,
		"## Decision",
		"## Alternatives considered\n\nA token bucket.\n\n"+
			"## Alternatives Considered\n\nA leaky bucket.\n\n## Decision",
		1,
	)
	require.NoError(t, proposal.Save())

	_, err = store.Done("rate-limit-api", change.DoneOptions{ADRPath: adrPath})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "would have two")
	assert.Contains(t, err.Error(), c.ProposalPath())
	assert.DirExists(t, c.Dir)
	assert.NoFileExists(t, adrPath)
}

func TestDoneRefusesOpenReviews(t *testing.T) {
	t.Parallel()
	design := finishedDesign + "\n## Reviews\n\n- [x] Phase 1 review: opencode\n- [ ] Final review: claude\n"
	store, c, adrPath := doneFixture(t, design)

	_, err := store.Done("rate-limit-api", change.DoneOptions{ADRPath: adrPath})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "1 of 2 reviews passed")
	assert.Contains(t, err.Error(), "next: Final review: claude")
	assert.DirExists(t, c.Dir)
	assert.NoFileExists(t, adrPath)

	// --force bypasses open reviews.
	_, err = store.Done("rate-limit-api", change.DoneOptions{ADRPath: adrPath, Skips: forceSkips})
	require.NoError(t, err)
	assert.NoDirExists(t, c.Dir)
	assert.FileExists(t, adrPath)
}

func TestDoneSucceedsWithPassedReviews(t *testing.T) {
	t.Parallel()
	design := finishedDesign + "\n## Reviews\n\n- [x] Phase 1 review: opencode\n- [x] Final review: claude\n"
	store, c, adrPath := doneFixture(t, design)

	_, err := store.Done("rate-limit-api", change.DoneOptions{ADRPath: adrPath})
	require.NoError(t, err)
	assert.NoDirExists(t, c.Dir)
	assert.FileExists(t, adrPath)
}

func TestPlanDoneWritesNothingUntilApplied(t *testing.T) {
	t.Parallel()
	store, c, adrPath := doneFixture(t, finishedDesign)

	plan, err := store.PlanDone("rate-limit-api", change.DoneOptions{ADRPath: adrPath})
	require.NoError(t, err)
	assert.DirExists(t, c.Dir, "planning keeps the change folder")
	assert.NoFileExists(t, adrPath, "planning writes no ADR")

	result, err := plan.Apply()
	require.NoError(t, err)
	assert.Equal(t, adrPath, result.ADRPath)
	assert.Equal(t, c.Dir, result.Removed)
	assert.NoDirExists(t, c.Dir)
	assert.FileExists(t, adrPath)
}

func TestPlanDoneNamesEveryProblem(t *testing.T) {
	t.Parallel()
	design := "# Design\n\n## Context\n\n## Approach\n\n## Risks\n\n" +
		"## TODO\n\n### Phase 1: One\n- [ ] task\n- [ ] Docs: none (n/a)\n"
	store, c, adrPath := doneFixture(t, design)
	require.NoError(t, os.Remove(c.CloseoutPath()))
	writeFile(t, adrPath, "# existing\n")

	_, err := store.PlanDone("rate-limit-api", change.DoneOptions{ADRPath: adrPath})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "0 of 2 tasks done")
	assert.Contains(t, err.Error(), "no closeout.md")
	assert.Contains(t, err.Error(), "already exists")
	assert.DirExists(t, c.Dir)
	doc, readErr := os.ReadFile(adrPath) //nolint:gosec // test fixture path
	require.NoError(t, readErr)
	assert.Equal(t, "# existing\n", string(doc), "the existing ADR is untouched")
}

func TestPlanDoneNamesEachProblemCheck(t *testing.T) {
	t.Parallel()
	design := "# Design\n\n## Context\n\n## Approach\n\n## Risks\n\n" +
		"## TODO\n\n### Phase 1: One\n- [ ] task\n- [ ] Docs: none (n/a)\n"
	store, c, adrPath := doneFixture(t, design)
	require.NoError(t, os.Remove(c.CloseoutPath()))

	_, err := store.PlanDone("rate-limit-api", change.DoneOptions{ADRPath: adrPath})
	require.Error(t, err)
	assert.Contains(t, err.Error(), change.CheckUnfinishedTasks+": change")
	assert.Contains(t, err.Error(), change.CheckCloseout+": change")
	assert.DirExists(t, c.Dir)
	assert.NoFileExists(t, adrPath)
}

func TestPlanDoneSkipsForceableChecks(t *testing.T) {
	t.Parallel()
	store, c, adrPath := doneFixture(t, finishedDesign)
	writeFile(t, adrPath, "# existing\n")

	_, err := store.PlanDone("rate-limit-api", change.DoneOptions{
		ADRPath: adrPath,
		Skips:   forceSkips,
	})
	require.NoError(t, err)
	assert.DirExists(t, c.Dir, "planning keeps the change folder")
	assert.FileExists(t, adrPath)
}

// orderFixture adds a change with the given depends_on entries.
func orderFixture(t *testing.T, store *change.Store, slug string, depends ...string) {
	t.Helper()
	meta := "---\nslug: " + slug + "\nstatus: designed\ncreated: 2026-10-28\n"
	if len(depends) > 0 {
		meta += "depends_on: [" + strings.Join(depends, ", ") + "]\n"
	}
	c, err := store.Create(slug, []byte(meta+"---\n# "+slug+"\n\n## Context\n\nA.\n\n"+
		"## Goals and non-goals\n\nB.\n\n## Decision\n\nC.\n"))
	require.NoError(t, err)
	writeFile(t, c.DesignPath(), finishedDesign)
	writeFile(t, c.CloseoutPath(), closeoutText)
}

func TestOrderDonePutsDependenciesFirst(t *testing.T) {
	t.Parallel()
	store := change.NewStore(t.TempDir())
	orderFixture(t, store, "a")
	orderFixture(t, store, "b", "a")
	orderFixture(t, store, "c")

	order, err := change.OrderDone(store, []string{"c", "b", "a"})
	require.NoError(t, err)
	assert.Equal(t, []string{"c", "a", "b"}, order, "unrelated changes keep argument order")
}

func TestOrderDoneKeepsArgumentOrderWithoutDependencies(t *testing.T) {
	t.Parallel()
	store := change.NewStore(t.TempDir())
	for _, slug := range []string{"a", "b", "c"} {
		orderFixture(t, store, slug)
	}

	order, err := change.OrderDone(store, []string{"c", "a", "b"})
	require.NoError(t, err)
	assert.Equal(t, []string{"c", "a", "b"}, order)
}

func TestOrderDoneIgnoresDependenciesOutsideTheBatch(t *testing.T) {
	t.Parallel()
	store := change.NewStore(t.TempDir())
	orderFixture(t, store, "a")
	orderFixture(t, store, "b", "a")

	order, err := change.OrderDone(store, []string{"b"})
	require.NoError(t, err)
	assert.Equal(t, []string{"b"}, order, "a dependency outside the batch does not hold a close back")
}

func TestOrderDoneRefusesCycle(t *testing.T) {
	t.Parallel()
	store := change.NewStore(t.TempDir())
	orderFixture(t, store, "a", "b")
	orderFixture(t, store, "b", "a")

	_, err := change.OrderDone(store, []string{"a", "b"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "dependency cycle: a -> b -> a")
}

func TestOrderDoneRefusesDuplicate(t *testing.T) {
	t.Parallel()
	store := change.NewStore(t.TempDir())
	orderFixture(t, store, "a")

	_, err := change.OrderDone(store, []string{"a", "a"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), `change "a" is listed twice`)
}
