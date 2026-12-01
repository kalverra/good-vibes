package cli_test

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDocsDatesSkipsEveryADROutsideGitRepo(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	writeTestFile(t, h.path("docs", "decisions", "lone.md"), `---
id: adr-lone
title: Lone
type: decision
summary: Chose nothing at all.
---
# Lone
`)

	out := h.mustRun("docs", "dates")
	assert.Equal(t, "skipped docs/decisions/lone.md: no git history\n", out)
	assertFileHasNoLine(t, h.path("docs", "decisions", "lone.md"), "closed:")

	out = h.mustRun("docs", "dates", "--check")
	assert.Equal(t, "skipped docs/decisions/lone.md: no git history\n", out)
}

func assertFileHasNoLine(t *testing.T, path, line string) {
	t.Helper()
	content, err := os.ReadFile(path) //nolint:gosec // path is a file the test wrote
	require.NoError(t, err)
	assert.NotContains(t, string(content), line+"\n")
}
