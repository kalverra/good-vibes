package docs_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/docs"
)

// areaConfig declares two ADR areas on top of the decision type.
func areaConfig() config.DocsConfig {
	cfg := decisionConfig()
	cfg.Areas = map[string]config.Area{
		"herdr": {Summary: "The Herdr desktop app and its core."},
		"runs":  {Summary: "Orchestrated runs and their worktrees."},
	}
	return cfg
}

// adr renders a decision doc with optional extra front matter lines.
func adr(id, extra string) string {
	return `---
id: ` + id + `
title: ` + id + `
type: decision
summary: One decision this change made.
` + extra + `---

# ` + id + `

## Context

The problem.

## Goals and non-goals

- A goal.

## Decision

Do the thing.
`
}

func TestLintAreas(t *testing.T) {
	t.Parallel()
	type wantFinding struct {
		rule    string
		message string
	}
	tests := []struct {
		name  string
		areas bool
		files map[string]string
		want  []wantFinding
	}{
		{
			name:  "declared area and resolved replaces",
			areas: true,
			files: map[string]string{
				"docs/decisions/base.md": adr("adr-base", "area: herdr\n"),
				"docs/decisions/next.md": adr("adr-next", "area: runs\nreplaces: [adr-base]\n"),
			},
		},
		{
			name:  "no declared areas skips every rule",
			areas: false,
			files: map[string]string{
				"docs/decisions/lone.md": adr("adr-lone", "replaces: [adr-missing]\n"),
			},
		},
		{
			name:  "missing area",
			areas: true,
			files: map[string]string{
				"docs/decisions/lone.md": adr("adr-lone", ""),
			},
			want: []wantFinding{{rule: "area", message: "no area; set one of herdr, runs"}},
		},
		{
			name:  "area is not declared",
			areas: true,
			files: map[string]string{
				"docs/decisions/lone.md": adr("adr-lone", "area: tools\n"),
			},
			want: []wantFinding{{rule: "area", message: `area "tools" is not declared; set one of herdr, runs`}},
		},
		{
			name:  "area on a living doc",
			areas: true,
			files: map[string]string{
				"docs/concepts/live.md": conceptDoc("live-doc", "area: herdr\n"),
			},
			want: []wantFinding{{rule: "area", message: "only decision docs carry an area"}},
		},
		{
			name:  "replaces a missing doc",
			areas: true,
			files: map[string]string{
				"docs/decisions/lone.md": adr("adr-lone", "area: herdr\nreplaces: [adr-gone]\n"),
			},
			want: []wantFinding{{rule: "replaces", message: `replaced doc "adr-gone" does not exist`}},
		},
		{
			name:  "replaces a living doc",
			areas: true,
			files: map[string]string{
				"docs/concepts/live.md":  conceptDoc("live-doc", ""),
				"docs/decisions/lone.md": adr("adr-lone", "area: herdr\nreplaces: [live-doc]\n"),
			},
			want: []wantFinding{{rule: "replaces", message: `replaced doc "live-doc" is not a decision`}},
		},
		{
			name:  "replaces itself",
			areas: true,
			files: map[string]string{
				"docs/decisions/lone.md": adr("adr-lone", "area: herdr\nreplaces: [adr-lone]\n"),
			},
			want: []wantFinding{{rule: "replaces", message: `doc "adr-lone" cannot replace itself`}},
		},
		{
			name:  "blank replaces id",
			areas: true,
			files: map[string]string{
				"docs/decisions/lone.md": adr("adr-lone", "area: herdr\nreplaces: [\"\"]\n"),
			},
			want: []wantFinding{{rule: "replaces", message: "replaces holds a blank id"}},
		},
		{
			name:  "replaces on a living doc",
			areas: true,
			files: map[string]string{
				"docs/decisions/base.md": adr("adr-base", "area: herdr\n"),
				"docs/concepts/live.md":  conceptDoc("live-doc", "replaces: [adr-base]\n"),
			},
			want: []wantFinding{{rule: "replaces", message: "only decision docs carry replaces"}},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cfg := decisionConfig()
			if tc.areas {
				cfg = areaConfig()
			}
			root := newProject(t, tc.files)

			findings := scanWith(t, root, cfg).Lint(cfg, docs.LintOptions{})
			got := make([]docs.Finding, 0, len(findings))
			for _, finding := range findings {
				if finding.Rule == "area" || finding.Rule == "replaces" {
					got = append(got, finding)
				}
			}

			require.Len(t, got, len(tc.want))
			for _, want := range tc.want {
				found := false
				for _, finding := range got {
					if finding.Rule == want.rule && strings.Contains(finding.Message, want.message) {
						found = true
						break
					}
				}
				assert.True(t, found, "want %s finding containing %q, got %v", want.rule, want.message, got)
			}
		})
	}
}

// TestLintAreaSize checks that one area over docs.lint.area_max_live warns
// once, that replaced ADRs do not count, and that a zero cap turns it off.
func TestLintAreaSize(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		cap  int
		want int
	}{
		{name: "over the cap", cap: 2, want: 1},
		{name: "at the cap", cap: 3, want: 0},
		{name: "cap off", cap: 0, want: 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cfg := areaConfig()
			cfg.Lint.AreaMaxLive = tc.cap
			root := newProject(t, map[string]string{
				"docs/decisions/a.md": adr("adr-a", "area: herdr\n"),
				"docs/decisions/b.md": adr("adr-b", "area: herdr\n"),
				"docs/decisions/c.md": adr("adr-c", "area: herdr\n"),
				"docs/decisions/d.md": adr("adr-d", "area: herdr\nreplaces: [adr-a]\n"),
			})

			findings := scanWith(t, root, cfg).Lint(cfg, docs.LintOptions{})
			got := make([]docs.Finding, 0, len(findings))
			for _, finding := range findings {
				if finding.Rule == "area-size" {
					got = append(got, finding)
				}
			}

			require.Len(t, got, tc.want)
			if tc.want == 0 {
				return
			}
			assert.Equal(t, "good-vibes.toml", got[0].Rel)
			assert.Equal(t, docs.SeverityWarn, got[0].Severity)
			assert.Contains(t, got[0].Message, `area "herdr" has 3 live ADRs`)
		})
	}
}

// conceptDoc renders a living concept doc with optional extra front matter.
func conceptDoc(id, extra string) string {
	return `---
id: ` + id + `
title: ` + id + `
type: concept
summary: A living doc.
` + extra + `---

# ` + id + `
`
}
