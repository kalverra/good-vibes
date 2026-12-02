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

// TestLintADRFolder checks that an ADR's file must sit where its area and
// replaces fields put it, and that the finding names the expected path.
func TestLintADRFolder(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		areas    bool
		files    map[string]string
		severity docs.Severity
		want     []string
	}{
		{
			name:     "area folder matches",
			areas:    true,
			severity: docs.SeverityError,
			files: map[string]string{
				"docs/decisions/runs/lone.md": adr("adr-lone", "area: runs\n"),
			},
		},
		{
			name:     "wrong area folder",
			areas:    true,
			severity: docs.SeverityError,
			files: map[string]string{
				"docs/decisions/herdr/lone.md": adr("adr-lone", "area: runs\n"),
			},
			want: []string{
				`ADR "adr-lone" belongs at docs/decisions/runs/lone.md; run good-vibes docs area sync`,
			},
		},
		{
			name:     "flat ADR with a declared area warns before the migration",
			areas:    true,
			severity: docs.SeverityWarn,
			files: map[string]string{
				"docs/decisions/lone.md": adr("adr-lone", "area: herdr\n"),
			},
			want: []string{
				`ADR "adr-lone" belongs at docs/decisions/herdr/lone.md; run good-vibes docs area sync`,
			},
		},
		{
			name:     "undeclared area belongs in unsorted",
			areas:    true,
			severity: docs.SeverityError,
			files: map[string]string{
				"docs/decisions/herdr/lone.md": adr("adr-lone", "area: tools\n"),
			},
			want: []string{
				`ADR "adr-lone" belongs at docs/decisions/unsorted/lone.md; run good-vibes docs area sync`,
			},
		},
		{
			name:     "replaced ADR in its replaced folder",
			areas:    true,
			severity: docs.SeverityError,
			files: map[string]string{
				"docs/decisions/runs/replaced/old.md": adr("adr-old", "area: runs\n"),
				"docs/decisions/runs/next.md":         adr("adr-next", "area: runs\nreplaces: [adr-old]\n"),
			},
		},
		{
			name:     "live ADR in the replaced folder",
			areas:    true,
			severity: docs.SeverityError,
			files: map[string]string{
				"docs/decisions/runs/replaced/next.md": adr("adr-next", "area: runs\n"),
			},
			want: []string{
				`ADR "adr-next" belongs at docs/decisions/runs/next.md; run good-vibes docs area sync`,
			},
		},
		{
			name:     "flat repo keeps ADRs at the root",
			areas:    false,
			severity: docs.SeverityError,
			files: map[string]string{
				"docs/decisions/lone.md": adr("adr-lone", ""),
			},
		},
		{
			name:     "flat repo rejects a nested ADR",
			areas:    false,
			severity: docs.SeverityError,
			files: map[string]string{
				"docs/decisions/nested/lone.md": adr("adr-lone", ""),
			},
			want: []string{
				`ADR "adr-lone" belongs at docs/decisions/lone.md; run good-vibes docs area sync`,
			},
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
			decisions, ok := docs.DecisionsFor(config.Config{Docs: cfg}, root)
			require.True(t, ok)

			findings := scanWith(t, root, cfg).Lint(cfg, docs.LintOptions{
				Decisions: decisions,
				Changed:   changedFiles(tc.files),
			})
			got := make([]string, 0, len(findings))
			for _, finding := range findings {
				if finding.Rule != "adr-folder" {
					continue
				}
				assert.Equal(t, tc.severity, finding.Severity)
				got = append(got, finding.Message)
			}

			assert.ElementsMatch(t, tc.want, got)
		})
	}
}

// changedFiles marks every fixture file as changed, so the folder rule uses the
// error level the way a run does for the file it just moved.
func changedFiles(files map[string]string) map[string]bool {
	changed := make(map[string]bool, len(files))
	for rel := range files {
		changed[rel] = true
	}
	return changed
}

// TestLintADRFolderWrongFolderErrors checks a misfiled ADR is an error even
// when the path is not in the changed set, so check fails on a hand move.
func TestLintADRFolderWrongFolderErrors(t *testing.T) {
	t.Parallel()
	cfg := areaConfig()
	root := newProject(t, map[string]string{
		"docs/decisions/herdr/lone.md": adr("adr-lone", "area: runs\n"),
	})
	decisions, ok := docs.DecisionsFor(config.Config{Docs: cfg}, root)
	require.True(t, ok)

	findings := scanWith(t, root, cfg).Lint(cfg, docs.LintOptions{Decisions: decisions})
	var folder []docs.Finding
	for _, finding := range findings {
		if finding.Rule == "adr-folder" {
			folder = append(folder, finding)
		}
	}
	require.Len(t, folder, 1)
	assert.Equal(t, docs.SeverityError, folder[0].Severity)
}

// TestLintADRFolderOff checks that turning the existing level off silences the
// folder rule too, including for a changed flat ADR that uses the changed level
// until the pre-migration exception lowers it.
func TestLintADRFolderOff(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		changed map[string]bool
	}{
		{name: "unchanged", changed: nil},
		{name: "changed", changed: map[string]bool{"docs/decisions/lone.md": true}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cfg := areaConfig()
			cfg.Lint.Existing = "off"
			root := newProject(t, map[string]string{
				"docs/decisions/lone.md": adr("adr-lone", "area: runs\n"),
			})
			decisions, ok := docs.DecisionsFor(config.Config{Docs: cfg}, root)
			require.True(t, ok)

			findings := scanWith(t, root, cfg).Lint(cfg, docs.LintOptions{
				Decisions: decisions,
				Changed:   tc.changed,
			})
			for _, finding := range findings {
				assert.NotEqual(t, "adr-folder", finding.Rule)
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
