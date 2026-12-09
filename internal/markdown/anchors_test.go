package markdown_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kalverra/good-vibes/internal/markdown"
)

func TestSlug(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		text string
		want string
	}{
		{name: "plain words", text: "Ship recipe", want: "ship-recipe"},
		{name: "code span", text: "`good-vibes consult`", want: "good-vibes-consult"},
		{name: "hyphen kept", text: "Close-out", want: "close-out"},
		{name: "two words", text: "Pre-check", want: "pre-check"},
		{name: "ampersand dropped", text: "Cost & Stats", want: "cost--stats"},
		{name: "spaces not collapsed", text: "A - b", want: "a---b"},
		{name: "emoji dropped", text: "Emoji 🚀 Launch", want: "emoji--launch"},
		{name: "case ignored", text: "Turn", want: "turn"},
		{name: "intraword underscore kept", text: "Snake_case Name", want: "snake_case-name"},
		{name: "underscore emphasis dropped", text: "Use _emphasis_ here", want: "use-emphasis-here"},
		{name: "strong dropped", text: "Use **strong** here", want: "use-strong-here"},
		{name: "code span inline", text: "A `code` thing", want: "a-code-thing"},
		// rumdl accepts #__init__-and-_meta, #a_b_, and #_meta for these and
		// rejects #init-and-meta, so a code span keeps its underscores literal.
		{name: "code span keeps edge underscores", text: "`__init__`", want: "__init__"},
		{name: "code span keeps leading underscore", text: "`_meta`", want: "_meta"},
		{name: "code span keeps trailing underscore", text: "`a_b_`", want: "a_b_"},
		{
			name: "underscores inside two code spans",
			text: "`__init__` and `_meta`",
			want: "__init__-and-_meta",
		},
		{name: "html tag dropped", text: "Inline <b>bold</b> tag", want: "inline-bold-tag"},
		{name: "link to its text", text: "Link [text](https://example.com) here", want: "link-text-here"},
		{
			name: "number and parens",
			text: "2. Run a change (no `init` required)",
			want: "2-run-a-change-no-init-required",
		},
		{name: "two code spans", text: "`complexity` and `risk`", want: "complexity-and-risk"},
		{name: "percent dropped", text: "100% Done", want: "100-done"},
		{name: "hash dropped", text: "C#", want: "c"},
		{name: "non-ASCII kept", text: "Ünïcode Héading", want: "ünïcode-héading"},
		{name: "empty", text: "", want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, markdown.Slug(tt.text))
		})
	}
}

func TestAnchors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		body string
		want []string
	}{
		{
			name: "every level in order",
			body: "# Title\n\nIntro.\n\n## Ship recipe\n\n### Cost & Stats\n\n#### Deep\n",
			want: []string{"title", "ship-recipe", "cost--stats", "deep"},
		},
		{
			name: "repeats numbered",
			body: "# Usage\n\n## Usage\n\n## Usage\n",
			want: []string{"usage", "usage-1", "usage-2"},
		},
		{
			name: "numbering follows rumdl, not GitHub",
			// rumdl counts a repeated base slug without checking whether a
			// heading already claims the suffixed form, so the second Usage
			// repeats the literal Usage-1 anchor. Matching it keeps the
			// check in step with the linter that owns same-file links.
			body: "## Usage\n\n## Usage-1\n\n## Usage\n",
			want: []string{"usage", "usage-1", "usage-1"},
		},
		{
			name: "heading in a fence ignored",
			body: "## Real\n\n```\n## Fake\n```\n\n~~~\n## Also fake\n~~~\n\n## Real\n",
			want: []string{"real", "real-1"},
		},
		{
			name: "closing hashes stripped",
			body: "## Closing hashes ##\n\n## C#\n",
			want: []string{"closing-hashes", "c"},
		},
		{
			name: "emoji-only heading has no anchor",
			body: "## 🚀\n\n## 🚀\n\n## Real\n",
			want: []string{"real"},
		},
		{
			name: "setext heading ignored",
			body: "Title\n=====\n\nSection\n-------\n",
			want: nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, markdown.Anchors(tt.body))
		})
	}
}
