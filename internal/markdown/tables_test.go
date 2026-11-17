package markdown_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/markdown"
)

func TestTablesReadsBodyRows(t *testing.T) {
	t.Parallel()

	body := "Intro.\n\n" +
		"| Key | Meaning |\n" +
		"|---|:---:|\n" +
		"| `docs.root` | Root |\n" +
		"| `docs.nav` | Nav |\n"

	tables := markdown.Tables(body)

	require.Len(t, tables, 1)
	assert.Equal(t, 3, tables[0].Line, "the header line starts the table")
	assert.Equal(t, []string{"`docs.root`", "`docs.nav`"}, tables[0].First)
}

func TestTablesWithoutOuterPipes(t *testing.T) {
	t.Parallel()

	tables := markdown.Tables("Key | Meaning\n--- | ---\n`docs.root` | Root\n")

	require.Len(t, tables, 1)
	assert.Equal(t, []string{"`docs.root`"}, tables[0].First)
}

func TestTablesKeepsEscapedPipeInCell(t *testing.T) {
	t.Parallel()

	tables := markdown.Tables("| Name |\n|---|\n| `a\\|b` |\n")

	require.Len(t, tables, 1)
	assert.Equal(t, []string{"`a\\|b`"}, tables[0].First)
}

func TestTablesNeedsDelimiterRow(t *testing.T) {
	t.Parallel()

	assert.Empty(t, markdown.Tables("Key | Meaning\n`docs.root` | Root\n"))
}

func TestTablesStopsAtBlankLine(t *testing.T) {
	t.Parallel()

	body := "| Key |\n|---|\n| `one` |\n\n| Key |\n|---|\n| `two` |\n"

	tables := markdown.Tables(body)

	require.Len(t, tables, 2)
	assert.Equal(t, []string{"`one`"}, tables[0].First)
	assert.Equal(t, []string{"`two`"}, tables[1].First)
}

func TestTablesSkipsExamplesAndGeneratedOutput(t *testing.T) {
	t.Parallel()

	body := "```markdown\n| Key |\n|---|\n| `fenced` |\n```\n\n" +
		"<!--\n| Key |\n|---|\n| `commented` |\n-->\n\n" +
		"<!-- good-vibes:generated demo -->\n| Key |\n|---|\n| `generated` |\n<!-- good-vibes:end demo -->\n\n" +
		"| Key |\n|---|\n| `kept` |\n"

	tables := markdown.Tables(body)

	require.Len(t, tables, 1)
	assert.Equal(t, []string{"`kept`"}, tables[0].First)
}

func TestTablesIgnoresIndentedCode(t *testing.T) {
	t.Parallel()

	tables := markdown.Tables("Intro.\n\n    | Key |\n    |---|\n    | `code` |\n")

	assert.Empty(t, tables)
}
