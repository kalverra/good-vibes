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

func TestProseSections(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		body string
		want []markdown.ProseSection
	}{
		{name: "empty doc", body: ""},
		{
			name: "text before the first heading",
			body: "Intro one two.\n\n# Title\n\nUnder.\n",
			want: []markdown.ProseSection{
				{Lines: 1, Words: 3},
				{Heading: "Title", Lines: 1, Words: 1},
			},
		},
		{
			name: "every heading level splits but does not count",
			body: "# One\n\nA.\n\n## Two\n\nB.\n\n### Three\n\nC.\n\n#### Four\n\nD.\n",
			want: []markdown.ProseSection{
				{Heading: "One", Lines: 1, Words: 1},
				{Heading: "Two", Lines: 1, Words: 1},
				{Heading: "Three", Lines: 1, Words: 1},
				{Heading: "Four", Lines: 1, Words: 1},
			},
		},
		{
			name: "fenced code does not count",
			body: "## Map\n\nBefore.\n\n```mermaid\nflowchart LR\n  A --> B\n```\n\nAfter.\n",
			want: []markdown.ProseSection{{Heading: "Map", Lines: 2, Words: 2}},
		},
		{
			name: "a comment spanning lines does not count",
			body: "## Notes\n\nBefore.\n<!-- hidden\ntoo\n-->\nAfter.\n",
			want: []markdown.ProseSection{{Heading: "Notes", Lines: 2, Words: 2}},
		},
		{
			name: "a comment sharing a line keeps the words around it",
			body: "## Notes\n\nBefore <!-- hidden --> after.\n",
			want: []markdown.ProseSection{{Heading: "Notes", Lines: 1, Words: 2}},
		},
		{
			name: "a generated region does not count",
			body: "## Notes\n\nBefore.\n<!-- good-vibes:generated demo -->\n`one`\n<!-- good-vibes:end demo -->\nAfter.\n",
			want: []markdown.ProseSection{{Heading: "Notes", Lines: 2, Words: 2}},
		},
		{
			name: "indented code does not count",
			body: "## Notes\n\nBefore.\n\n    code counts nothing\n\nAfter.\n",
			want: []markdown.ProseSection{{Heading: "Notes", Lines: 2, Words: 2}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, markdown.ProseSections(tt.body))
		})
	}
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
