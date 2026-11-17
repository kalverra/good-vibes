package markdown_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/markdown"
)

func TestFencesTreatsNestedShorterFenceAsBody(t *testing.T) {
	t.Parallel()

	body := "Intro.\n\n" +
		"````markdown\n" +
		"```go\n" +
		"func main() {}\n" +
		"```\n" +
		"````\n"

	fences, stray := markdown.Fences(body)

	require.Len(t, fences, 1)
	assert.Equal(t, 3, fences[0].Line)
	assert.Equal(t, "markdown", fences[0].Lang)
	assert.Equal(t, "markdown", fences[0].Info)
	assert.Equal(t, "```go\nfunc main() {}\n```", fences[0].Body)
	assert.False(t, fences[0].Generated)
	assert.Nil(t, fences[0].Marker)
	assert.Empty(t, stray)
}

func TestFencesTildeFenceIgnoresBackticks(t *testing.T) {
	t.Parallel()

	fences, stray := markdown.Fences("~~~text\n```go\nnot a close\n~~~\n")

	require.Len(t, fences, 1)
	assert.Equal(t, 1, fences[0].Line)
	assert.Equal(t, "text", fences[0].Lang)
	assert.Equal(t, "```go\nnot a close", fences[0].Body)
	assert.Empty(t, stray)
}

func TestFencesUnclosedRunsToEnd(t *testing.T) {
	t.Parallel()

	fences, stray := markdown.Fences("```sh\none\ntwo\n")

	require.Len(t, fences, 1)
	assert.Equal(t, 1, fences[0].Line)
	assert.Equal(t, "sh", fences[0].Lang)
	assert.Equal(t, "one\ntwo\n", fences[0].Body)
	assert.Empty(t, stray)
}

func TestFencesRemoveListIndent(t *testing.T) {
	t.Parallel()

	fences, stray := markdown.Fences("- item\n\n  ```sh\n  echo hi\n  ```\n")

	require.Len(t, fences, 1)
	assert.Equal(t, 3, fences[0].Line)
	assert.Equal(t, "echo hi", fences[0].Body)
	assert.Empty(t, stray)
}

func TestFencesSkipIndentedCode(t *testing.T) {
	t.Parallel()

	for name, body := range map[string]string{
		"five spaces": "     ```sh\n     echo hi\n     ```\n",
		"tab":         "\t```sh\n\techo hi\n\t```\n",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			fences, stray := markdown.Fences(body)
			assert.Empty(t, fences)
			assert.Empty(t, stray)
		})
	}
}

func TestFencesMarkGeneratedRegions(t *testing.T) {
	t.Parallel()

	body := "<!-- good-vibes:generated demo -->\n\n" +
		"```go\nx\n```\n" +
		"<!-- good-vibes:end demo -->\n"

	fences, stray := markdown.Fences(body)

	require.Len(t, fences, 1)
	assert.Equal(t, 3, fences[0].Line)
	assert.True(t, fences[0].Generated)
	assert.Equal(t, "x", fences[0].Body)
	assert.Empty(t, stray)
}

func TestFencesSplitInfoString(t *testing.T) {
	t.Parallel()

	fences, stray := markdown.Fences("```TOML title=\"x\"\nkey = 1\n```\n")

	require.Len(t, fences, 1)
	assert.Equal(t, "toml", fences[0].Lang)
	assert.Equal(t, `TOML title="x"`, fences[0].Info)
	assert.Equal(t, "key = 1", fences[0].Body)
	assert.Empty(t, stray)
}

func TestFencesAttachMarkerAcrossBlankLines(t *testing.T) {
	t.Parallel()

	body := "<!-- good-vibes:unchecked a mise.toml, not good-vibes config -->\n\n" +
		"```toml\n[tools]\n```\n"

	fences, stray := markdown.Fences(body)

	require.Len(t, fences, 1)
	require.NotNil(t, fences[0].Marker)
	assert.Equal(t, 1, fences[0].Marker.Line)
	assert.Equal(t, "a mise.toml, not good-vibes config", fences[0].Marker.Reason)
	assert.Empty(t, stray)
}

func TestFencesReportStrayMarker(t *testing.T) {
	t.Parallel()

	body := "<!-- good-vibes:unchecked because -->\n\n" +
		"Prose.\n\n" +
		"```sh\nx\n```\n"

	fences, stray := markdown.Fences(body)

	require.Len(t, fences, 1)
	assert.Nil(t, fences[0].Marker, "prose between the marker and the fence makes it stray")
	require.Len(t, stray, 1)
	assert.Equal(t, 1, stray[0].Line)
	assert.Equal(t, "because", stray[0].Reason)
}

func TestFencesKeepMarkerWithoutReason(t *testing.T) {
	t.Parallel()

	fences, stray := markdown.Fences("<!-- good-vibes:unchecked -->\n```sh\nx\n```\n")

	require.Len(t, fences, 1)
	require.NotNil(t, fences[0].Marker)
	assert.Empty(t, fences[0].Marker.Reason)
	assert.Empty(t, stray)
}

func TestFencesIgnoreMarkerInCode(t *testing.T) {
	t.Parallel()

	fences, stray := markdown.Fences("```markdown\n<!-- good-vibes:unchecked -->\n```\n")

	require.Len(t, fences, 1)
	assert.Nil(t, fences[0].Marker)
	assert.Empty(t, stray)

	fences, stray = markdown.Fences(
		"<!-- good-vibes:generated demo -->\n<!-- good-vibes:unchecked -->\n<!-- good-vibes:end demo -->\n",
	)
	assert.Empty(t, fences)
	assert.Empty(t, stray, "a marker in a generated region is generated output")

	fences, stray = markdown.Fences("    <!-- good-vibes:unchecked -->\n\n```sh\nx\n```\n")
	require.Len(t, fences, 1)
	assert.Nil(t, fences[0].Marker, "an indented marker is code")
	assert.Empty(t, stray)
}
