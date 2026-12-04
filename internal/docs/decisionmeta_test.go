package docs_test

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/docs"
	"github.com/kalverra/good-vibes/internal/fsx"
)

// TestLintDecisionFields checks the decision-only close fields: closed must be
// a valid date on a decision doc, builds_on must resolve to another decision,
// and a living doc may carry none of them.
func TestLintDecisionFields(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		files   map[string]string
		want    []string
		absent  []string
		wantMsg string
	}{
		{
			name: "missing closed",
			files: map[string]string{
				"docs/decisions/lone.md": adr("adr-lone", ""),
			},
			want:    []string{"closed"},
			wantMsg: "missing closed date",
		},
		{
			name: "malformed closed",
			files: map[string]string{
				"docs/decisions/lone.md": adr("adr-lone", "closed: November 25\n"),
			},
			want:    []string{"closed"},
			wantMsg: "is not a YYYY-MM-DD date",
		},
		{
			name: "closed on a living doc",
			files: map[string]string{
				"docs/concepts/live.md": conceptDoc("live-doc", "closed: 2026-11-25\n"),
			},
			want:    []string{"closed"},
			wantMsg: "only decision docs carry a closed date",
		},
		{
			name: "tickets on a living doc",
			files: map[string]string{
				"docs/concepts/live.md": conceptDoc("live-doc", "tickets: [gh:12]\n"),
			},
			want:    []string{"tickets"},
			wantMsg: "only decision docs carry tickets",
		},
		{
			name: "builds_on on a living doc",
			files: map[string]string{
				"docs/concepts/live.md": conceptDoc("live-doc", "builds_on: [adr-base]\n"),
			},
			want:    []string{"builds_on"},
			wantMsg: "only decision docs carry builds_on",
		},
		{
			name: "breaking on a living doc",
			files: map[string]string{
				"docs/concepts/live.md": conceptDoc("live-doc", "breaking: Remove the old flag.\n"),
			},
			want:    []string{"breaking"},
			wantMsg: "only decision docs carry breaking",
		},
		{
			name: "builds_on a missing doc",
			files: map[string]string{
				"docs/decisions/lone.md": adr("adr-lone", "closed: 2026-11-25\nbuilds_on: [adr-gone]\n"),
			},
			want:    []string{"builds_on"},
			wantMsg: `built-on doc "adr-gone" does not exist`,
		},
		{
			name: "builds_on a living doc",
			files: map[string]string{
				"docs/concepts/live.md":  conceptDoc("live-doc", ""),
				"docs/decisions/lone.md": adr("adr-lone", "closed: 2026-11-25\nbuilds_on: [live-doc]\n"),
			},
			want:    []string{"builds_on"},
			wantMsg: `built-on doc "live-doc" is not a decision`,
		},
		{
			name: "builds_on itself",
			files: map[string]string{
				"docs/decisions/lone.md": adr("adr-lone", "closed: 2026-11-25\nbuilds_on: [adr-lone]\n"),
			},
			want:    []string{"builds_on"},
			wantMsg: `doc "adr-lone" cannot build on itself`,
		},
		{
			name: "breaking on a decision doc",
			files: map[string]string{
				"docs/decisions/lone.md": adr(
					"adr-lone",
					"closed: 2026-11-25\nbreaking: Rename [review] to [reviews].\n",
				),
			},
			absent: []string{"breaking"},
		},
		{
			name: "valid fields",
			files: map[string]string{
				"docs/decisions/base.md": adr("adr-base", "closed: 2026-11-01\n"),
				"docs/decisions/next.md": adr(
					"adr-next",
					"closed: 2026-11-25\ntickets: [gh:12]\nbuilds_on: [adr-base]\n",
				),
			},
			absent: []string{"closed", "tickets", "builds_on", "breaking"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cfg := decisionConfig()
			root := newProject(t, tc.files)
			findings := scanWith(t, root, cfg).Lint(cfg, docs.LintOptions{})

			var got []docs.Finding
			for _, finding := range findings {
				switch finding.Rule {
				case "closed", "tickets", "builds_on", "breaking":
					got = append(got, finding)
				}
			}
			for _, rule := range tc.absent {
				assert.Empty(t, findingsForRule(got, rule), "unexpected %s finding", rule)
			}
			for _, rule := range tc.want {
				ruleFindings := findingsForRule(got, rule)
				require.Len(t, ruleFindings, 1, "want one %s finding, got %v", rule, got)
				if tc.wantMsg != "" {
					assert.Contains(t, ruleFindings[0].Message, tc.wantMsg)
				}
			}
		})
	}
}

// TestRenderDecisionCarriesCloseFields checks the renderer writes the three
// new fields when the close supplies them.
func TestRenderDecisionCarriesCloseFields(t *testing.T) {
	t.Parallel()
	content, err := docs.RenderDecision(docs.Decision{
		ID:       "adr-flow",
		Title:    "The flow",
		Closed:   "2026-11-25",
		Tickets:  []string{"gh:12", "jira:ABC-1"},
		BuildsOn: []string{"adr-base"},
		Breaking: "Rename [review] to [reviews].",
		Sections: []docs.Section{{Heading: "Decision", Body: "Use the flow."}},
	})
	require.NoError(t, err)

	path := filepath.Join(t.TempDir(), "flow.md")
	require.NoError(t, fsx.WriteFile(path, content))
	doc, err := docs.Load(path)
	require.NoError(t, err)
	assert.Equal(t, "2026-11-25", doc.Meta.Closed)
	assert.Equal(t, []string{"gh:12", "jira:ABC-1"}, doc.Meta.Tickets)
	assert.Equal(t, []string{"adr-base"}, doc.Meta.BuildsOn)
	assert.Equal(t, "Rename [review] to [reviews].", doc.Meta.Breaking)
}
