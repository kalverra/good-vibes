package markdown_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/markdown"
)

const body = "# Title\n\nIntro.\n\n## Why\n\nBecause.\n\n### Detail\n\nMore.\n\n" +
	"## Problem\n\n```\n## Fake\n```\n\n## Decision\n\nDone.\n"

func TestParseHeading(t *testing.T) {
	t.Parallel()
	tests := []struct {
		line  string
		level int
		text  string
		ok    bool
	}{
		{line: "## TODO", level: 2, text: "TODO", ok: true},
		{line: "### Phase 1: Store", level: 3, text: "Phase 1: Store", ok: true},
		{line: "  # Indented\n", level: 1, text: "Indented", ok: true},
		{line: "#No space"},
		{line: "####### too deep"},
		{line: "## "},
		{line: "plain text"},
	}
	for _, tt := range tests {
		t.Run(tt.line, func(t *testing.T) {
			t.Parallel()
			level, text, ok := markdown.ParseHeading(tt.line)
			assert.Equal(t, tt.ok, ok)
			assert.Equal(t, tt.level, level)
			assert.Equal(t, tt.text, text)
		})
	}
}

func TestTitleAndSectionsIgnoreFences(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "Title", markdown.Title(body))
	assert.Equal(t, []string{"Why", "Problem", "Decision"}, markdown.Sections(body))
	assert.True(t, markdown.HasSection(body, "why"))
	assert.False(t, markdown.HasSection(body, "Fake"))
}

func TestSectionKeepsSubsections(t *testing.T) {
	t.Parallel()

	got, ok := markdown.Section(body, "why")
	assert.True(t, ok)
	assert.Equal(t, "## Why\n\nBecause.\n\n### Detail\n\nMore.", got)

	got, ok = markdown.Section(body, "Decision")
	assert.True(t, ok)
	assert.Equal(t, "## Decision\n\nDone.", got)

	_, ok = markdown.Section(body, "Fake")
	assert.False(t, ok, "a heading inside a fence is not a section")
}

func TestSectionBodyDropsHeading(t *testing.T) {
	t.Parallel()

	got, ok := markdown.SectionBody(body, "Problem")
	assert.True(t, ok)
	assert.Equal(t, "```\n## Fake\n```", got)

	_, ok = markdown.SectionBody(body, "Missing")
	assert.False(t, ok)
}

func TestSectionRunsToEnd(t *testing.T) {
	t.Parallel()

	got, ok := markdown.SectionBody("# T\n\n## Last\n\nOne.\nTwo.\n", "Last")
	assert.True(t, ok)
	assert.Equal(t, "One.\nTwo.", got)
}

func TestDropSection(t *testing.T) {
	t.Parallel()
	got, ok := markdown.DropSection(body, "Why")
	require.True(t, ok)
	assert.Equal(t, "# Title\n\nIntro.\n\n## Problem\n\n```\n## Fake\n```\n\n## Decision\n\nDone.\n", got,
		"the section and its subsection go; the next sibling stays")

	got, ok = markdown.DropSection(body, "Detail")
	require.True(t, ok)
	assert.Contains(t, got, "## Why\n\nBecause.\n\n## Problem", "only the subsection goes")

	got, ok = markdown.DropSection(body, "Decision")
	require.True(t, ok)
	assert.Equal(
		t,
		"# Title\n\nIntro.\n\n## Why\n\nBecause.\n\n### Detail\n\nMore.\n\n## Problem\n\n```\n## Fake\n```\n",
		got,
		"a last section leaves one trailing newline",
	)

	got, ok = markdown.DropSection(body, "Fake")
	assert.False(t, ok, "a heading inside a fence is not a section")
	assert.Equal(t, body, got)
}

func TestHasFence(t *testing.T) {
	t.Parallel()

	assert.True(t, markdown.HasFence("```mermaid\nflowchart LR\n```", "mermaid"))
	assert.True(t, markdown.HasFence("~~~mermaid\nflowchart LR\n~~~", "mermaid"))
	assert.True(t, markdown.HasFence("```Mermaid\ngraph TD\n```", "mermaid"))
	assert.False(t, markdown.HasFence("```go\nfunc main() {}\n```", "mermaid"))
	assert.False(t, markdown.HasFence("No code here.", "mermaid"))
}

func TestCodeSpans(t *testing.T) {
	t.Parallel()

	body := "# Title\n\n" +
		"Use `internal/cli/cli.go`.\n\n" +
		"```sh\n`fenced`\n```\n\n" +
		"<!-- `commented` -->\n" +
		"<!-- good-vibes:generated demo -->\n" +
		"`generated`\n" +
		"<!-- good-vibes:end demo -->\n\n" +
		"A ``span `with` ticks`` and `two`.\n"
	assert.Equal(t, []markdown.Span{
		{Line: 3, Text: "internal/cli/cli.go"},
		{Line: 14, Text: "span `with` ticks"},
		{Line: 14, Text: "two"},
	}, markdown.CodeSpans(body))
}

func TestCodeSpansJoinWrappedLines(t *testing.T) {
	t.Parallel()

	got := markdown.CodeSpans("One `path/\ncontinues.md` here.\n")
	assert.Equal(t, []markdown.Span{{Line: 1, Text: "path/ continues.md"}}, got)
}

func TestCodeSpansDropUnclosedSpan(t *testing.T) {
	t.Parallel()

	assert.Empty(t, markdown.CodeSpans("An `open span\n\nwith a new paragraph.\n"))
}

func TestProseLines(t *testing.T) {
	t.Parallel()

	body := "One.\n\n```mermaid\nflowchart LR\n  A --> B\n```\n\nTwo.\n\n   \n"
	assert.Equal(t, 2, markdown.ProseLines(body))
	assert.Equal(t, 0, markdown.ProseLines("```\ncode\n```"))
}

func TestWrittenLines(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		body string
		want int
	}{
		{name: "empty", body: "", want: 0},
		{name: "one line", body: "One.\n", want: 1},
		{name: "blank lines count", body: "One.\n\nTwo.\n", want: 3},
		{name: "fence lines count", body: "```mermaid\ngraph TD\n```\n", want: 3},
		{
			name: "generated body does not",
			body: "One.\n<!-- good-vibes:generated demo -->\n`a`\n`b`\n<!-- good-vibes:end demo -->\nTwo.\n",
			want: 4,
		},
		{
			name: "a marker in a fence is a sample",
			body: "One.\n```text\n<!-- good-vibes:generated demo -->\n```\nTwo.\n",
			want: 5,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, markdown.WrittenLines(tt.body))
		})
	}
}
