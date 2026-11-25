package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func writeTestFile(t *testing.T, p, content string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o750))
	require.NoError(t, os.WriteFile(p, []byte(content), 0o600))
}

func TestDocsForCommand(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.mustRun("init")

	writeTestFile(t, h.path("pkg", "alpha", "alpha.go"), "package alpha\n")
	writeTestFile(t, h.path("pkg", "beta", "beta.go"), "package beta\n")

	writeTestFile(t, h.path("docs", "concepts", "alpha.md"), `---
id: alpha-doc
title: Alpha
type: concept
summary: Describes alpha.
covers:
  - pkg/alpha
---

# Alpha
`)
	writeTestFile(t, h.path("docs", "decisions", "adr-alpha.md"), `---
id: adr-alpha
title: Alpha decision
type: decision
summary: Chose alpha.
touched:
  - pkg/alpha
related:
  - alpha-doc
---

# Alpha decision
`)
	writeTestFile(t, h.path("docs", "decisions", "adr-transitive.md"), `---
id: adr-transitive
title: Transitive decision
type: decision
summary: Touched old code, related to alpha-doc.
touched:
  - pkg/old-alpha
related:
  - alpha-doc
---

# Transitive decision
`)

	// Default table output for a file inside pkg/alpha.
	out := h.mustRun("docs", "for", "pkg/alpha/alpha.go")
	assert.Contains(t, out, "Living docs")
	assert.Contains(t, out, "alpha-doc")
	assert.Contains(t, out, "covers pkg/alpha")
	assert.Contains(t, out, "Decisions")
	assert.Contains(t, out, "adr-alpha")
	assert.Contains(t, out, "touched pkg/alpha")
	assert.Contains(t, out, "adr-transitive")
	assert.Contains(t, out, "related alpha-doc")

	// Absolute path inside the project works identically.
	absOut := h.mustRun("docs", "for", h.path("pkg", "alpha", "alpha.go"))
	assert.Equal(t, out, absOut)

	// --type filters living vs decision.
	livingOnly := h.mustRun("docs", "for", "pkg/alpha", "--type", "living")
	assert.Contains(t, livingOnly, "alpha-doc")
	assert.NotContains(t, livingOnly, "adr-alpha")

	decisionOnly := h.mustRun("docs", "for", "pkg/alpha", "--type", "decision")
	assert.NotContains(t, decisionOnly, "Living docs")
	assert.NotContains(t, decisionOnly, "docs/concepts/alpha.md")
	assert.Contains(t, decisionOnly, "adr-alpha")

	// --json produces structured output.
	jsonOut := h.mustRun("docs", "for", "pkg/alpha", "--json")
	var parsed struct {
		Living []struct {
			ID    string `json:"id"`
			Path  string `json:"path"`
			Type  string `json:"type"`
			Match string `json:"match"`
		} `json:"living"`
		Decisions []struct {
			ID    string `json:"id"`
			Path  string `json:"path"`
			Type  string `json:"type"`
			Match string `json:"match"`
		} `json:"decisions"`
	}
	require.NoError(t, json.Unmarshal([]byte(jsonOut), &parsed))
	require.Len(t, parsed.Living, 1)
	assert.Equal(t, "alpha-doc", parsed.Living[0].ID)
	require.Len(t, parsed.Decisions, 2)

	// Unmatched path prints no docs match.
	emptyOut := h.mustRun("docs", "for", "pkg/beta/beta.go")
	assert.Equal(t, "no docs match\n", emptyOut)

	// Outside-project path returns an error.
	err := h.run("docs", "for", "../outside")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "outside the project")

	// Invalid --type returns an error.
	err = h.run("docs", "for", "pkg/alpha", "--type", "bogus")
	require.Error(t, err)
}

func TestDocsForAreaAndReplacedBy(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	writeTestFile(t, h.path("good-vibes.toml"), "[docs.areas.herdr]\nsummary = \"The Herdr app and its core.\"\n")
	writeTestFile(t, h.path("pkg", "alpha", "alpha.go"), "package alpha\n")
	writeTestFile(t, h.path("docs", "concepts", "alpha.md"), `---
id: alpha-doc
title: Alpha
type: concept
summary: Describes alpha.
covers:
  - pkg/alpha
---

# Alpha
`)
	writeTestFile(t, h.path("docs", "decisions", "base.md"), `---
id: adr-base
title: Base
type: decision
summary: Chose base.
area: herdr
touched:
  - pkg/alpha
---

# Base
`)
	writeTestFile(t, h.path("docs", "decisions", "next.md"), `---
id: adr-next
title: Next
type: decision
summary: Replaced base.
area: herdr
touched:
  - pkg/alpha
replaces:
  - adr-base
---

# Next
`)

	out := h.mustRun("docs", "for", "pkg/alpha", "--type", "decision")
	assert.Contains(t, out, "AREA")
	baseLine, nextLine := lookupLine(out, "adr-base"), lookupLine(out, "adr-next")
	require.NotEmpty(t, baseLine)
	require.NotEmpty(t, nextLine)
	assert.Contains(t, baseLine, "herdr")
	assert.Contains(t, baseLine, "(replaced by adr-next)")
	assert.Contains(t, nextLine, "herdr")
	assert.NotContains(t, nextLine, "replaced by")

	jsonOut := h.mustRun("docs", "for", "pkg/alpha", "--json")
	var parsed struct {
		Living []struct {
			ID   string `json:"id"`
			Area string `json:"area"`
		} `json:"living"`
		Decisions []struct {
			ID         string   `json:"id"`
			Area       string   `json:"area"`
			ReplacedBy []string `json:"replaced_by"`
		} `json:"decisions"`
	}
	require.NoError(t, json.Unmarshal([]byte(jsonOut), &parsed))
	require.Len(t, parsed.Living, 1)
	assert.Empty(t, parsed.Living[0].Area, "living docs carry no area")
	require.Len(t, parsed.Decisions, 2)
	assert.Equal(t, "adr-base", parsed.Decisions[0].ID)
	assert.Equal(t, "herdr", parsed.Decisions[0].Area)
	assert.Equal(t, []string{"adr-next"}, parsed.Decisions[0].ReplacedBy)
	assert.Equal(t, "adr-next", parsed.Decisions[1].ID)
	assert.Empty(t, parsed.Decisions[1].ReplacedBy)
}

// lookupLine returns the table row for id, or "" when no row starts with it.
func lookupLine(out, id string) string {
	for line := range strings.SplitSeq(out, "\n") {
		if strings.HasPrefix(line, id+" ") {
			return line
		}
	}
	return ""
}

func TestDocsForGitHistory(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.mustRun("init")

	writeTestFile(t, h.path("pkg", "legacy", "legacy.go"), "package legacy\n")
	writeTestFile(t, h.path("docs", "decisions", "legacy-change.md"), `---
id: adr-legacy-change
title: Legacy change
type: decision
summary: Legacy ADR without touched front matter.
---

# Legacy change
`)
	h.git("init", "-q")
	h.git("config", "user.email", "test@example.com")
	h.git("config", "user.name", "Test")
	h.git("add", "-A")
	h.git("commit", "-q", "-m", "Add legacy-change")

	// Without --git, legacy ADR is not matched.
	noGitOut := h.mustRun("docs", "for", "pkg/legacy/legacy.go")
	assert.Equal(t, "no docs match\n", noGitOut)

	// With --git, legacy ADR surfaces with git history match.
	gitOut := h.mustRun("docs", "for", "pkg/legacy/legacy.go", "--git")
	assert.Contains(t, gitOut, "adr-legacy-change")
	assert.Contains(t, gitOut, "git history")
}
