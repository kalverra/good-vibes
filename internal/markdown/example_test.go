package markdown_test

import (
	"fmt"

	"github.com/kalverra/good-vibes/internal/markdown"
)

// ExampleCodeSpans shows the spans the name rules read. A fence and an HTML
// comment are skipped, and a span that wraps keeps its first line.
func ExampleCodeSpans() {
	body := "Use `internal/cli/cli.go` and a `span\nthat wraps`.\n\n" +
		"```sh\n`fenced`\n```\n\n" +
		"<!-- `commented` -->\n"
	for _, span := range markdown.CodeSpans(body) {
		fmt.Printf("%d: %s\n", span.Line, span.Text)
	}
	// Output:
	// 1: internal/cli/cli.go
	// 1: span that wraps
}
