package markdown_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/markdown"
)

func TestBulletListsReadsItems(t *testing.T) {
	t.Parallel()

	body := "Intro.\n\n" +
		"- `a`\n" +
		"- `b`\n" +
		"* `c`\n" +
		"\n" +
		"+ `d`\n" +
		"+ `e`\n"

	lists := markdown.BulletLists(body)

	require.Len(t, lists, 2)
	assert.Equal(t, 3, lists[0].Line)
	assert.Equal(t, []string{"`a`", "`b`", "`c`"}, lists[0].Items)
	assert.Equal(t, 7, lists[1].Line)
	assert.Equal(t, []string{"`d`", "`e`"}, lists[1].Items)
}

func TestBulletListsIgnoresExamplesAndProse(t *testing.T) {
	t.Parallel()

	body := "- `visible`\n" +
		"continued text ends the list\n" +
		"```markdown\n- `fenced`\n- `fenced`\n- `fenced`\n```\n" +
		"<!-- good-vibes:generated demo -->\n" +
		"- `generated`\n- `generated`\n- `generated`\n" +
		"<!-- good-vibes:end demo -->\n" +
		"<!--\n- `comment`\n- `comment`\n- `comment`\n-->\n" +
		"---\n" +
		"*emphasis*\n"

	lists := markdown.BulletLists(body)

	require.Len(t, lists, 1)
	assert.Equal(t, []string{"`visible`"}, lists[0].Items)
}

func TestHasGeneratedRegionIgnoresFences(t *testing.T) {
	t.Parallel()

	assert.True(
		t,
		markdown.HasGeneratedRegion("<!-- good-vibes:generated one -->\nbody\n<!-- good-vibes:end one -->\n"),
	)
	assert.False(t, markdown.HasGeneratedRegion("```markdown\n<!-- good-vibes:generated one -->\n```\n"))
}
