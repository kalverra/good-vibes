package cli

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestPrintFindingsGroupsMatchingWarnings(t *testing.T) {
	t.Parallel()
	findings := make([]findingLine, 0, 6)
	for _, rel := range []string{
		"docs/a.md",
		"docs/b.md",
		"docs/c.md",
		"docs/d.md",
		"docs/e.md",
	} {
		findings = append(findings, findingLine{
			Path:     "/project/" + rel,
			Rel:      rel,
			Rule:     "front-matter",
			Severity: "warn",
			Message:  "no YAML front matter",
			Fix:      "good-vibes docs adopt",
		})
	}
	findings = append(findings, findingLine{
		Path:     "/project/docs/changed.md",
		Rel:      "docs/changed.md",
		Rule:     "front-matter",
		Severity: "error",
		Message:  "no YAML front matter",
	})

	var out bytes.Buffer
	errorsFound, warnings := printFindings(&out, "/project", findings, false)
	assert.Equal(t, 1, errorsFound)
	assert.Equal(t, 5, warnings)
	assert.Contains(t, out.String(),
		"warn: front-matter: 5 docs have no YAML front matter "+
			"(fix: good-vibes docs adopt; --verbose lists them)")
	assert.Contains(t, out.String(),
		"docs/changed.md: error: front-matter: no YAML front matter")
	assert.NotContains(t, out.String(), "docs/a.md")

	out.Reset()
	errorsFound, warnings = printFindings(&out, "/project", findings, true)
	assert.Equal(t, 1, errorsFound)
	assert.Equal(t, 5, warnings)
	assert.Contains(t, out.String(), "docs/a.md: warn: front-matter: no YAML front matter")
	assert.Equal(t, 6, bytes.Count(out.Bytes(), []byte("\n")))
}

func TestPrintFindingsKeepsSmallGroups(t *testing.T) {
	t.Parallel()
	findings := make([]findingLine, 0, 4)
	for _, rel := range []string{"docs/a.md", "docs/b.md", "docs/c.md", "docs/d.md"} {
		findings = append(findings, findingLine{
			Rel:      rel,
			Rule:     "front-matter",
			Severity: "warn",
			Message:  "no YAML front matter",
		})
	}

	var out bytes.Buffer
	_, warnings := printFindings(&out, ".", findings, false)
	assert.Equal(t, 4, warnings)
	assert.Contains(t, out.String(), "docs/a.md: warn: front-matter: no YAML front matter")
	assert.Equal(t, 4, bytes.Count(out.Bytes(), []byte("\n")))
}

func TestPrintFindingsRelativePaths(t *testing.T) {
	t.Parallel()
	findings := []findingLine{{
		Path:     "/project/docs/decisions/x.md",
		Rule:     "area",
		Severity: "error",
		Message:  "no area",
	}}

	var out bytes.Buffer
	printFindings(&out, "/project", findings, false)
	assert.Equal(t, "docs/decisions/x.md: error: area: no area\n", out.String())
}
