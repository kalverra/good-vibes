package markdown_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kalverra/good-vibes/internal/markdown"
)

// destinations reads the spans Links returns back into strings.
func destinations(body string) []string {
	spans := markdown.Links(body)
	out := make([]string, 0, len(spans))
	for _, span := range spans {
		out = append(out, body[span.Start:span.End])
	}
	return out
}

func TestLinksFindsInlineAndReferenceDestinations(t *testing.T) {
	t.Parallel()

	body := "Read [the guide](../guides/markdown.md#links), ![a picture](pic.png \"Title\"),\n" +
		"and [spaced](<a b.md>).\n\n" +
		"[reference]: ../reference/commands.md \"Commands\"\n"
	assert.Equal(t, []string{
		"../guides/markdown.md#links",
		"pic.png",
		"a b.md",
		"../reference/commands.md",
	}, destinations(body))
}

func TestLinksSkipsCodeAndComments(t *testing.T) {
	t.Parallel()

	body := "`[inline](code.md)` and [real](real.md).\n\n" +
		"```markdown\n[fenced](fenced.md)\n```\n\n" +
		"<!-- [hidden](comment.md) -->\n\n" +
		"<!--\n[hidden](comment.md)\n-->\n\n" +
		"<!-- good-vibes:generated sample -->\n[generated](generated.md)\n<!-- good-vibes:end sample -->\n"
	assert.Equal(t, []string{"real.md"}, destinations(body))
}

func TestLinksKeepsEveryDestinationKind(t *testing.T) {
	t.Parallel()

	body := "[anchor](#turn) [site](https://example.com/a) [root](/docs/a.md) [empty]()\n"
	assert.Equal(t, []string{"#turn", "https://example.com/a", "/docs/a.md"}, destinations(body))
}

func TestLinksSkipsCodeSpanAcrossLines(t *testing.T) {
	t.Parallel()

	body := "A `span\nwith [fake](fake.md)` and [real](real.md).\n"
	assert.Equal(t, []string{"real.md"}, destinations(body))
}
