package cli_test

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/cli"
)

func TestDocsDatesBackfillsAndChecks(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.git("init", "-q")

	writeTestFile(t, h.path("docs", "decisions", "a.md"), `---
id: adr-a
title: Already dated
type: decision
summary: Chose the first thing.
closed: 2025-12-01
---
# Already dated
`)
	writeTestFile(t, h.path("docs", "decisions", "b.md"), `---
id: adr-b
title: Added in January
type: decision
summary: Chose the second thing.
---
# Added in January
`)
	writeTestFile(t, h.path("docs", "decisions", "c.md"), `---
id: adr-c
title: Added in February
type: decision
summary: Chose the third thing.
---
# Added in February
`)

	h.git("add", "docs/decisions/b.md")
	h.git("commit", "-q", "--date=2026-01-02T12:00:00Z", "-m", "Add b")
	h.git("add", "docs/decisions/c.md")
	h.git("commit", "-q", "--date=2026-02-03T12:00:00Z", "-m", "Add c")
	writeTestFile(t, h.path("docs", "decisions", "d.md"), `---
id: adr-d
title: Uncommitted
type: decision
summary: Chose the fourth thing.
---
# Uncommitted
`)

	// --check reports the dates it would write and fails before writing.
	err := h.run("docs", "dates", "--check")
	require.ErrorIs(t, err, cli.ErrFindings)
	out := h.out.String()
	assert.Contains(t, out, "would date docs/decisions/b.md 2026-01-02")
	assert.Contains(t, out, "would date docs/decisions/c.md 2026-02-03")
	assert.Contains(t, out, "skipped docs/decisions/d.md: no git history")
	assert.NotContains(t, out, "docs/decisions/a.md")
	before, err := os.ReadFile(h.path("docs", "decisions", "b.md"))
	require.NoError(t, err)
	assert.NotContains(t, string(before), "closed:")

	// The write run dates both committed ADRs and skips the uncommitted one.
	out = h.mustRun("docs", "dates")
	assert.Contains(t, out, "dated docs/decisions/b.md")
	assert.Contains(t, out, "dated docs/decisions/c.md")
	assert.Contains(t, out, "skipped docs/decisions/d.md: no git history")

	assertFileHasLine(t, h.path("docs", "decisions", "b.md"), `closed: "2026-01-02"`)
	assertFileHasLine(t, h.path("docs", "decisions", "c.md"), `closed: "2026-02-03"`)
	assertFileHasLine(t, h.path("docs", "decisions", "a.md"), "closed: 2025-12-01")
	assertFileHasNoLine(t, h.path("docs", "decisions", "d.md"), "closed:")

	// After the backfill only the ADR with no history is left, and it is not a
	// failure because no command can date it.
	out = h.mustRun("docs", "dates", "--check")
	assert.NotContains(t, out, "would date")
	assert.Contains(t, out, "skipped docs/decisions/d.md: no git history")

	out = h.mustRun("docs", "dates")
	assert.NotContains(t, out, "dated")
	assert.Contains(t, out, "skipped docs/decisions/d.md: no git history")
}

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

func assertFileHasLine(t *testing.T, path, line string) {
	t.Helper()
	content, err := os.ReadFile(path) //nolint:gosec // path is a file the test wrote
	require.NoError(t, err)
	assert.Contains(t, string(content), line+"\n")
}

func assertFileHasNoLine(t *testing.T, path, line string) {
	t.Helper()
	content, err := os.ReadFile(path) //nolint:gosec // path is a file the test wrote
	require.NoError(t, err)
	assert.NotContains(t, string(content), line+"\n")
}
