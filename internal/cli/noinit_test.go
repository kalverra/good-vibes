package cli_test

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/fsx"
)

// noInitDesign is a complete design for the no-init loop test.
const noInitDesign = `# Design: Rate limit the API

## Key decisions

D.

## Context

Clients hammer the API.

## Approach

Count per key.

## Verification

Run the tests.

## Risks

Limits can be too tight.

## TODO

### Phase 1: Storage

- [ ] Add the rate_limits table
- [ ] Docs: none (internal only)
`

// TestNoInitLoop runs the whole flow in a git repo with no good-vibes
// scaffolding. Every command must work from embedded defaults, and nothing may
// appear outside changes/ and docs/.
func TestNoInitLoop(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.git("init", "-q", "-b", "main")

	out := h.mustRun("propose", "rate-limit-api")
	assert.Contains(t, out, "created changes/rate-limit-api/proposal.md")

	fillProposal(t, h, "rate-limit-api")
	out = h.mustRun("check", "rate-limit-api")
	assert.Contains(t, out, "ok")

	out = h.mustRun("accept", "rate-limit-api", "--by", "adam", "--in", "https://example.com/pr/1")
	assert.Contains(t, out, "accepted rate-limit-api by adam")

	out = h.mustRun("design", "rate-limit-api")
	assert.Contains(t, out, "created changes/rate-limit-api/design.md")

	require.NoError(t, fsx.WriteFile(h.path("changes/rate-limit-api/design.md"), []byte(noInitDesign)))

	out = h.mustRun("design", "rate-limit-api")
	assert.Contains(t, out, "rate-limit-api is designed")

	out = h.mustRun("check", "rate-limit-api")
	assert.Contains(t, out, "ok")

	out = h.mustRun("docs", "lint")
	assert.Contains(t, out, "ok")

	out = h.mustRun("docs", "index")
	assert.Contains(t, out, "wrote docs/llms.txt")

	out = h.mustRun("implement", "rate-limit-api", "--print")
	assert.Contains(t, out, "Implement phase 1 of the change")
	assert.Contains(t, out, "Add the rate_limits table")
	assert.Contains(t, out, "good-vibes guide implement",
		"the prompt must offer the embedded rules when the repo has no skill file")

	// Do the work, then close the change.
	require.NoError(t, fsx.WriteFile(
		h.path("changes/rate-limit-api/design.md"),
		[]byte(strings.ReplaceAll(noInitDesign, "- [ ]", "- [x]")),
	))
	require.NoError(t, fsx.WriteFile(h.path("changes/rate-limit-api/closeout.md"), []byte(
		"# Close-out\n\n## Overview\n\n```mermaid\nflowchart LR\n  A --> B\n```\n\n"+
			"## Consequences\n\nKeys need quotas.\n\n## Alternatives considered\n\nNone.\n\n"+
			"## Implementation notes\n\nNone.\n\n## Follow-ups\n\nNone.\n",
	)))

	out = h.mustRun("done", "rate-limit-api")
	assert.Contains(t, out, "wrote    docs/decisions/rate-limit-api.md")
	assert.Contains(t, out, "removed  changes/rate-limit-api")

	assert.FileExists(t, h.path("docs/llms.txt"))
	assert.FileExists(t, h.path("docs/decisions/rate-limit-api.md"))
	assert.NoDirExists(t, h.path("changes/rate-limit-api"))
	assertNoUnexpectedWrites(t, h.dir)
	assert.NoFileExists(t, h.path("good-vibes.toml"))
	assert.NoFileExists(t, h.path("AGENTS.md"))
	assert.NoDirExists(t, h.path(".agents"))
}

// assertNoUnexpectedWrites fails when the project holds a path outside the
// folders the flow owns.
func assertNoUnexpectedWrites(t *testing.T, dir string) {
	t.Helper()
	var unexpected []string
	err := filepath.WalkDir(dir, func(path string, _ os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		top, _, _ := strings.Cut(rel, string(filepath.Separator))
		switch top {
		case ".git", "changes", "docs":
			return nil
		}
		unexpected = append(unexpected, rel)
		return nil
	})
	require.NoError(t, err)
	sort.Strings(unexpected)
	assert.Empty(t, unexpected, "commands wrote outside changes/ and docs/")
}
