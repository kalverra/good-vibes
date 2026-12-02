package cli_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDocsWhyCommand(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.mustRun("init")

	writeTestFile(t, h.path("pkg", "alpha", "alpha.go"), "package alpha\n\nconst Answer = 42\n")
	writeTestFile(t, h.path("changes", "line-change", "design.md"), "# Design\n\nThe parser needs one home.\n")
	h.git("init", "-q")
	h.git("config", "user.email", "test@example.com")
	h.git("config", "user.name", "Test")
	h.git("add", "-A")
	h.git("commit", "-q", "-m", "Add the answer\n\n"+
		"The parser needs one home.\n\n"+
		"Change: line-change\nADR: docs/decisions/line-change.md\n"+
		"Phase: 1 (Answer)\nTask: 4 (Read the line)\n")

	writeTestFile(t, h.path("docs", "decisions", "line-change.md"), `---
id: adr-line-change
title: Line change
type: decision
summary: Chose the line change.
closed: 2026-01-01
touched:
  - pkg/alpha
---

# Line change
`)
	writeTestFile(t, h.path("docs", "decisions", "next.md"), `---
id: adr-next
title: Next decision
type: decision
summary: Replaced the line change.
closed: 2026-02-01
replaces:
  - adr-line-change
---

# Next decision
`)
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
	h.git("add", "-A")
	h.git("commit", "-q", "-m", "Close the line change")

	out := h.mustRun("docs", "why", "pkg/alpha/alpha.go:3")
	assert.Contains(t, out, "pkg/alpha/alpha.go:3")
	assert.Contains(t, out, "Add the answer")
	assert.Contains(t, out, "The parser needs one home.")
	assert.Contains(t, out, "line-change")
	assert.Contains(t, out, "4 Read the line")
	assert.Contains(t, out, "adr-line-change")
	assert.Contains(t, out, "Chose the line change.")
	assert.Contains(t, out, "(adr-line-change, replaced by adr-next)")
	assert.Contains(t, out, "design   ")
	assert.Contains(t, out, "changes/line-change/design.md")
	assert.NotContains(t, out, "Change: line-change", "trailer lines are not repeated as prose")

	var parsed struct {
		Path   string `json:"path"`
		Line   int    `json:"line"`
		Commit struct {
			Hash    string `json:"hash"`
			Short   string `json:"short"`
			Subject string `json:"subject"`
			Why     string `json:"why"`
		} `json:"commit"`
		Changes []string `json:"changes"`
		Tasks   []struct {
			Number int    `json:"number"`
			Text   string `json:"text"`
		} `json:"tasks"`
		ADRs []struct {
			ID         string   `json:"id"`
			Path       string   `json:"path"`
			Summary    string   `json:"summary"`
			ReplacedBy []string `json:"replaced_by"`
		} `json:"adrs"`
		Design *struct {
			Commit string `json:"commit"`
			Path   string `json:"path"`
		} `json:"design"`
	}
	jsonOut := h.mustRun("docs", "why", "pkg/alpha/alpha.go:3", "--json")
	require.NoError(t, json.Unmarshal([]byte(jsonOut), &parsed))
	assert.Equal(t, "pkg/alpha/alpha.go", parsed.Path)
	assert.Equal(t, 3, parsed.Line)
	assert.Equal(t, "Add the answer", parsed.Commit.Subject)
	assert.Equal(t, "The parser needs one home.", parsed.Commit.Why)
	assert.Equal(t, []string{"line-change"}, parsed.Changes)
	require.Len(t, parsed.Tasks, 1)
	assert.Equal(t, 4, parsed.Tasks[0].Number)
	assert.Equal(t, "Read the line", parsed.Tasks[0].Text)
	require.Len(t, parsed.ADRs, 1)
	assert.Equal(t, "adr-line-change", parsed.ADRs[0].ID)
	assert.Equal(t, "docs/decisions/line-change.md", parsed.ADRs[0].Path)
	assert.Equal(t, "Chose the line change.", parsed.ADRs[0].Summary)
	assert.Equal(t, []string{"adr-next"}, parsed.ADRs[0].ReplacedBy)
	require.NotNil(t, parsed.Design)
	assert.Equal(t, "changes/line-change/design.md", parsed.Design.Path)
}

func TestDocsWhyFallsBackToDocsFor(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.mustRun("init")

	writeTestFile(t, h.path("pkg", "beta", "beta.go"), "package beta\n")
	writeTestFile(t, h.path("docs", "concepts", "beta.md"), `---
id: beta-doc
title: Beta
type: concept
summary: Describes beta.
covers:
  - pkg/beta
---

# Beta
`)
	writeTestFile(t, h.path("docs", "decisions", "beta.md"), `---
id: adr-beta
title: Beta decision
type: decision
summary: Chose beta.
touched:
  - pkg/beta
---

# Beta decision
`)
	h.git("init", "-q")
	h.git("config", "user.email", "test@example.com")
	h.git("config", "user.name", "Test")
	h.git("add", "-A")
	h.git("commit", "-q", "-m", "Add the beta endpoint\n\nIt serves the beta path.\n")

	out := h.mustRun("docs", "why", "pkg/beta/beta.go:1")
	assert.Contains(t, out, "Add the beta endpoint")
	assert.Contains(t, out, "It serves the beta path.")
	assert.Contains(t, out, "fallback docs for")
	assert.Contains(t, out, "beta-doc")
	assert.Contains(t, out, "adr-beta")
	assert.NotContains(t, out, "\nchange   ")

	var parsed struct {
		Changes []string `json:"changes"`
		ADRs    []struct {
			ID string `json:"id"`
		} `json:"adrs"`
		Design   *struct{} `json:"design"`
		Fallback *struct {
			Living []struct {
				ID string `json:"id"`
			} `json:"living"`
			Decisions []struct {
				ID string `json:"id"`
			} `json:"decisions"`
		} `json:"fallback"`
	}
	jsonOut := h.mustRun("docs", "why", "pkg/beta/beta.go:1", "--json")
	require.NoError(t, json.Unmarshal([]byte(jsonOut), &parsed))
	assert.Empty(t, parsed.Changes)
	assert.Empty(t, parsed.ADRs)
	assert.Nil(t, parsed.Design)
	require.NotNil(t, parsed.Fallback)
	require.Len(t, parsed.Fallback.Living, 1)
	assert.Equal(t, "beta-doc", parsed.Fallback.Living[0].ID)
	require.Len(t, parsed.Fallback.Decisions, 1)
	assert.Equal(t, "adr-beta", parsed.Fallback.Decisions[0].ID)
}

func TestDocsWhyDesignFromFirstParent(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.mustRun("init")

	writeTestFile(t, h.path("pkg", "gamma", "gamma.go"), "package gamma\n\nconst Value = 1\n")
	writeTestFile(t, h.path("changes", "gamma-change", "design.md"), "# Design\n")
	h.git("init", "-q")
	h.git("config", "user.email", "test@example.com")
	h.git("config", "user.name", "Test")
	h.git("add", "-A")
	h.git("commit", "-q", "-m", "Add gamma\n\nChange: gamma-change\nTask: 1 (Add gamma)\n")
	parent := strings.TrimSpace(gitIn(t, h.dir, "rev-parse", "HEAD"))

	writeTestFile(t, h.path("pkg", "gamma", "gamma.go"), "package gamma\n\nconst Value = 2\n")
	h.git("rm", "-rf", "changes/gamma-change")
	h.git("add", "-A")
	h.git("commit", "-q", "-m", "Change gamma\n\nChange: gamma-change\nTask: 1 (Add gamma)\n")

	out := h.mustRun("docs", "why", "pkg/gamma/gamma.go:3")
	assert.Contains(t, out, "design   "+parent[:7]+":changes/gamma-change/design.md")

	var parsed struct {
		Design *struct {
			Commit string `json:"commit"`
			Path   string `json:"path"`
		} `json:"design"`
	}
	jsonOut := h.mustRun("docs", "why", "pkg/gamma/gamma.go:3", "--json")
	require.NoError(t, json.Unmarshal([]byte(jsonOut), &parsed))
	require.NotNil(t, parsed.Design)
	assert.Equal(t, parent, parsed.Design.Commit)
	assert.Equal(t, "changes/gamma-change/design.md", parsed.Design.Path)
}

func TestDocsWhyRejectsBadTarget(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.mustRun("init")

	err := h.run("docs", "why", "pkg/alpha/alpha.go")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "use <path>:<line>")

	err = h.run("docs", "why", "pkg/alpha/alpha.go:zero")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "positive number")
}
