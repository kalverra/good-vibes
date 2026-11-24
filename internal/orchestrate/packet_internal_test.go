package orchestrate

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/diffpacket"
)

// testDiffView is a packet view built the way a reviewer turn builds one, so a
// prompt test carries the same index a real turn sends.
func testDiffView() diffView {
	packet := diffpacket.Parse("diff --git a/main.go b/main.go\n" +
		"--- a/main.go\n" +
		"+++ b/main.go\n" +
		"@@ -0,0 +1 @@\n" +
		"+package main\n")
	view := diffViewFor(packet, diffpacket.Layout{
		Dir:    "/tmp/diffs/review-t1-a1",
		Index:  "/tmp/diffs/review-t1-a1/index.md",
		Source: "/tmp/diffs/review-t1-a1/source.diff",
	})
	view.PromptPath = "/tmp/diffs/review-t1-a1-1.prompt.md"
	return view
}

// TestDiffViewCapsIndexAt250 checks the prompt index keeps its first 250 lines,
// with every source file ahead of the generated ones it does show.
func TestDiffViewCapsIndexAt250(t *testing.T) {
	t.Parallel()
	packet := diffpacket.Packet{}
	for i := range 300 {
		file := diffpacket.File{
			Path:   fmt.Sprintf("src/file-%03d.go", i),
			Status: diffpacket.StatusModified,
			Added:  1,
		}
		if i >= 100 {
			file.Generated = diffpacket.ReasonLockfile
		}
		packet.Files = append(packet.Files, file)
	}

	view := diffViewFor(packet, diffpacket.Layout{
		Dir:    "/tmp/diffs/review",
		Index:  "/tmp/diffs/review/index.md",
		Source: "/tmp/diffs/review/source.diff",
	})

	assert.Equal(t, 300, view.Files)
	assert.Equal(t, 200, view.Generated)
	assert.Equal(t, 50, view.More, "the index shows 250 of 300 lines")
	lines := strings.Split(view.Index, "\n")
	assert.Len(t, lines, 250)
	for i, line := range lines {
		if i < 100 {
			assert.NotContains(t, line, "generated: ", "source lines come first")
			continue
		}
		assert.Contains(t, line, "generated: ", "generated lines fill the rest")
	}

	tmpl, _, err := loadPromptTemplate(reviewerTemplate, "", t.TempDir())
	require.NoError(t, err)
	prompt, err := renderPrompt(tmpl, reviewerPrompt{
		Slug:        "rate-limit-api",
		Reviewer:    "fake",
		Number:      1,
		Task:        "First task",
		Diff:        view,
		Scope:       reviewScopeTask,
		VerdictPath: "/tmp/review.md",
	})
	require.NoError(t, err)
	assert.Contains(t, prompt, "50 more files are listed in /tmp/diffs/review/index.md")
	assert.Contains(t, prompt, "src/file-000.go")
	assert.Contains(t, prompt, "src/file-249.go", "the 250th line is shown")
	assert.NotContains(t, prompt, "src/file-299.go", "a generated line past 250 is cut")
}
