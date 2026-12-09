package docs_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/docs"
)

// glossaryTermsDoc renders an entries-guarded glossary with one heading per
// term, each carrying a short definition.
func glossaryTermsDoc(terms ...string) string {
	var doc strings.Builder
	doc.WriteString("---\nid: glossary\ntitle: Glossary\ntype: glossary\nsummary: The words.\n---\n\n# Glossary\n")
	for _, term := range terms {
		doc.WriteString("\n## " + term + "\n\nOne meaning.\n")
	}
	return doc.String()
}

// useDoc renders a living concept doc with the given body.
func useDoc(id, body string) string {
	return "---\nid: " + id + "\ntitle: " + id + "\ntype: concept\nsummary: A living doc.\n---\n\n# " +
		id + "\n\n" + body + "\n"
}

// generatedUseDoc renders a fully generated concept doc with the given body.
func generatedUseDoc(id, body string) string {
	return "---\nid: " + id + "\ntitle: " + id + "\ntype: concept\nsummary: A generated doc.\n" +
		"generated: true\n---\n\n# " + id + "\n\n" + body + "\n"
}

// decisionUseDoc renders a decision doc with the given body.
func decisionUseDoc(id, body string) string {
	return "---\nid: " + id + "\ntitle: " + id + "\ntype: decision\nsummary: A decision.\n---\n\n# " +
		id + "\n\n" + body + "\n"
}

// lintEntriesUnused scans files and returns only the entries-unused findings.
func lintEntriesUnused(
	t *testing.T,
	files map[string]string,
	cfg config.DocsConfig,
	changed map[string]bool,
) []docs.Finding {
	t.Helper()
	root := newProject(t, files)
	return findingsForRule(scanWith(t, root, cfg).Lint(cfg, docs.LintOptions{Changed: changed}), "entries-unused")
}

func TestLintEntriesUnusedUseText(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		term       string
		file       string
		body       string
		generated  bool
		wantUnused bool
	}{
		{
			name: "named in prose",
			term: "Phase",
			file: "docs/concepts/use.md",
			body: "Each phase ends.",
		},
		{
			name: "case ignored",
			term: "Phase",
			file: "docs/concepts/use.md",
			body: "Each PHASE ends.",
		},
		{
			name: "hyphen matches a space",
			term: "Close-out",
			file: "docs/concepts/use.md",
			body: "The close out writes a note.",
		},
		{
			name: "space matches a hyphen",
			term: "Close out",
			file: "docs/concepts/use.md",
			body: "The close-out writes a note.",
		},
		{
			name: "plural matches",
			term: "Phase",
			file: "docs/concepts/use.md",
			body: "Two phases end.",
		},
		{
			name: "es plural matches",
			term: "Batch",
			file: "docs/concepts/use.md",
			body: "Two batches run.",
		},
		{
			name:       "a longer word does not match",
			term:       "Run",
			file:       "docs/concepts/use.md",
			body:       "The runner reruns.",
			wantUnused: true,
		},
		{
			name: "inline code counts",
			term: "Fix",
			file: "docs/concepts/use.md",
			body: "Run `fix` now.",
		},
		{
			name:       "a fenced block does not count",
			term:       "Phase",
			file:       "docs/concepts/use.md",
			body:       "```text\nphase\n```",
			wantUnused: true,
		},
		{
			name:       "an HTML comment does not count",
			term:       "Phase",
			file:       "docs/concepts/use.md",
			body:       "<!-- phase -->",
			wantUnused: true,
		},
		{
			name:       "a generated region does not count",
			term:       "Phase",
			file:       "docs/concepts/use.md",
			body:       "<!-- good-vibes:generated sample -->\nphase\n<!-- good-vibes:end sample -->",
			wantUnused: true,
		},
		{
			name:       "a decision doc does not count",
			term:       "Phase",
			file:       "docs/decisions/use.md",
			body:       "Each phase ends.",
			wantUnused: true,
		},
		{
			name:       "a generated doc does not count",
			term:       "Phase",
			file:       "docs/concepts/use.md",
			body:       "Each phase ends.",
			generated:  true,
			wantUnused: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			cfg := highLevelConfig()
			cfg.Types["decision"] = config.DocType{Dir: "decisions"}
			var doc string
			switch {
			case tt.file == "docs/decisions/use.md":
				doc = decisionUseDoc("use", tt.body)
			case tt.generated:
				doc = generatedUseDoc("use", tt.body)
			default:
				doc = useDoc("use", tt.body)
			}
			findings := lintEntriesUnused(t, map[string]string{
				"GLOSSARY.md": glossaryTermsDoc(tt.term),
				tt.file:       doc,
			}, cfg, nil)
			if tt.wantUnused {
				require.Len(t, findings, 1)
				assert.Contains(t, findings[0].Message, `term "`+tt.term+`" is not named`)
				assert.Equal(t, "GLOSSARY.md", findings[0].Rel)
				return
			}
			assert.Empty(t, findings)
		})
	}
}

func TestLintEntriesUnusedAnchorLinks(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		files      map[string]string
		wantUnused bool
	}{
		{
			name: "a link from a living doc counts",
			files: map[string]string{
				"docs/concepts/use.md": useDoc("use", "See [the note](../../GLOSSARY.md#lane-recorder)."),
			},
		},
		{
			name: "a link from a decision doc counts",
			files: map[string]string{
				"docs/decisions/use.md": decisionUseDoc("use", "See [the note](../../GLOSSARY.md#lane-recorder)."),
			},
		},
		{
			name: "a link fragment ignores case",
			files: map[string]string{
				"docs/concepts/use.md": useDoc("use", "See [the note](../../GLOSSARY.md#Lane-Recorder)."),
			},
		},
		{
			name: "a percent-encoded fragment decodes",
			files: map[string]string{
				"docs/concepts/use.md": useDoc("use", "See [the note](../../GLOSSARY.md#lane%2Drecorder)."),
			},
		},
		{
			name: "a link to another file does not count",
			files: map[string]string{
				"docs/concepts/use.md":   useDoc("use", "See [the note](other.md#lane-recorder)."),
				"docs/concepts/other.md": useDoc("other", "Another doc."),
			},
			wantUnused: true,
		},
		{
			name: "a link without a fragment does not count",
			files: map[string]string{
				"docs/concepts/use.md": useDoc("use", "See [the note](../../GLOSSARY.md)."),
			},
			wantUnused: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			cfg := highLevelConfig()
			cfg.Types["decision"] = config.DocType{Dir: "decisions"}
			tt.files["GLOSSARY.md"] = glossaryTermsDoc("Lane recorder")
			findings := lintEntriesUnused(t, tt.files, cfg, nil)
			if tt.wantUnused {
				require.Len(t, findings, 1)
				assert.Contains(t, findings[0].Message, `term "Lane recorder" is not named`)
				return
			}
			assert.Empty(t, findings)
		})
	}
}

func TestLintEntriesUnusedAlwaysWarns(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		existing string
		changed  string
		want     int
	}{
		{name: "a changed doc warns instead of erroring", existing: "warn", changed: "error", want: 1},
		{name: "an unchanged doc warns instead of erroring", existing: "error", changed: "error", want: 1},
		{name: "a doc level of off skips the rule", existing: "warn", changed: "off"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			cfg := highLevelConfig()
			cfg.Lint.Existing = tt.existing
			cfg.Lint.Changed = tt.changed
			findings := lintEntriesUnused(t,
				map[string]string{"GLOSSARY.md": glossaryTermsDoc("Phase")},
				cfg,
				map[string]bool{"GLOSSARY.md": true},
			)
			require.Len(t, findings, tt.want)
			if tt.want == 0 {
				return
			}
			assert.Equal(t, docs.SeverityWarn, findings[0].Severity)
		})
	}
}

func TestLintEntriesUnusedWarnsOncePerTerm(t *testing.T) {
	t.Parallel()
	cfg := highLevelConfig()
	findings := lintEntriesUnused(t,
		map[string]string{"GLOSSARY.md": glossaryTermsDoc("Phase", "Phase")},
		cfg,
		nil,
	)
	require.Len(t, findings, 1)
	assert.Contains(t, findings[0].Message, `term "Phase" is not named`)
}

func TestLintEntriesUnusedSkipsFileGuard(t *testing.T) {
	t.Parallel()
	cfg := highLevelConfig()
	cfg.HighLevel["glossary"] = config.HighLevelDoc{Path: "GLOSSARY.md", Guard: config.GuardFile}
	findings := lintEntriesUnused(t,
		map[string]string{"GLOSSARY.md": glossaryTermsDoc("Phase")},
		cfg,
		nil,
	)
	assert.Empty(t, findings)
}

func TestLintEntriesUnusedPretrimGlossary(t *testing.T) {
	t.Parallel()
	glossary, err := os.ReadFile(filepath.Join("testdata", "glossary-pretrim", "glossary.txt"))
	require.NoError(t, err)
	use, err := os.ReadFile(filepath.Join("testdata", "glossary-pretrim", "use.txt"))
	require.NoError(t, err)

	cfg := highLevelConfig()
	findings := lintEntriesUnused(t, map[string]string{
		"GLOSSARY.md":          string(glossary),
		"docs/concepts/use.md": string(use),
	}, cfg, nil)

	want := []string{
		"Turn guard",
		"May-touch policy",
		"Whole-run test",
		"Failure fingerprint",
		"Checkpoint kind",
		"Materialize",
		"In-flight",
		"Review plan",
		"Time ledger",
		"Usage rollup",
		"Run policy",
		"Phase state",
	}
	var got []string
	for _, finding := range findings {
		_, after, ok := strings.Cut(finding.Message, `term "`)
		require.True(t, ok, finding.Message)
		term, _, ok := strings.Cut(after, `"`)
		require.True(t, ok, finding.Message)
		got = append(got, term)
	}
	assert.ElementsMatch(t, want, got)
}
