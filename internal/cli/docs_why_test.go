package cli_test

import (
	"encoding/json"
	"path/filepath"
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

// squashFixture holds a project whose squash commit and pull request head hold
// the same line at different numbers.
type squashFixture struct {
	h    *harness
	task string
}

// newSquashFixture builds a base, a task commit pushed to refs/pull/7/head on a
// local bare origin, a shifted base, and a squash commit with no trailers.
func newSquashFixture(t *testing.T, prFile, squashParent, squashFile string) *squashFixture {
	t.Helper()

	h := newHarness(t)
	h.mustRun("init")
	h.git("init", "-q")
	h.git("config", "user.email", "test@example.com")
	h.git("config", "user.name", "Test")

	writeTestFile(t, h.path("pkg", "alpha", "alpha.go"), "package alpha\n\nconst Answer = 1\n")
	h.git("add", "-A")
	h.git("commit", "-q", "-m", "Establish the base")
	base := strings.TrimSpace(gitIn(t, h.dir, "rev-parse", "HEAD"))

	writeTestFile(t, h.path("pkg", "alpha", "alpha.go"), prFile)
	writeTestFile(t, h.path("changes", "line-change", "design.md"), "# Design\n\nThe parser needs one home.\n")
	h.git("add", "-A")
	h.git("commit", "-q", "-m", "Add the answer\n\n"+
		"The parser needs one home.\n\n"+
		"Change: line-change\nADR: docs/decisions/line-change.md\n"+
		"Phase: 1 (Answer)\nTask: 4 (Read the line)\n")
	task := strings.TrimSpace(gitIn(t, h.dir, "rev-parse", "HEAD"))

	remote := filepath.Join(t.TempDir(), "remote.git")
	h.git("init", "-q", "--bare", remote)
	h.git("remote", "add", "origin", remote)
	h.git("push", "-q", "origin", "HEAD:refs/pull/7/head")

	// Move the base forward and squash the pull request onto it. The squash
	// message keeps no trailers, like GitHub's default message.
	h.git("reset", "--hard", base)
	writeTestFile(t, h.path("pkg", "alpha", "alpha.go"), squashParent)
	h.git("add", "-A")
	h.git("commit", "-q", "-m", "Shift the base")

	writeTestFile(t, h.path("pkg", "alpha", "alpha.go"), squashFile)
	writeTestFile(t, h.path("changes", "line-change", "design.md"), "# Design\n\nThe parser needs one home.\n")
	h.git("add", "-A")
	h.git("commit", "-q", "-m", "Add the answer (#7)\n\nThe parser needs one home.\n")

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
	h.git("add", "-A")
	h.git("commit", "-q", "-m", "Close the line change")

	return &squashFixture{h: h, task: task}
}

func TestDocsWhyFetchFollowsSquashToTask(t *testing.T) {
	t.Parallel()

	f := newSquashFixture(t,
		"package alpha\n\nconst Answer = 42\n",
		"package alpha\n\n// one\n// two\n// three\n// four\n\nconst Answer = 1\n",
		"package alpha\n\n// one\n// two\n// three\n// four\n\nconst Answer = 42\n",
	)

	offline := f.h.mustRun("docs", "why", "pkg/alpha/alpha.go:8")
	assert.Contains(t, offline, "Add the answer (#7)")
	assert.Contains(t, offline, "pr       #7: rerun with --fetch to find the task commit")
	assert.NotContains(t, offline, "4 Read the line")

	var offlineJSON struct {
		PR struct {
			Number int    `json:"number"`
			Hint   string `json:"hint"`
		} `json:"pr"`
	}
	offlineJSONOut := f.h.mustRun("docs", "why", "pkg/alpha/alpha.go:8", "--json")
	require.NoError(t, json.Unmarshal([]byte(offlineJSONOut), &offlineJSON))
	assert.Equal(t, 7, offlineJSON.PR.Number)
	assert.Contains(t, offlineJSON.PR.Hint, "--fetch")

	out := f.h.mustRun("docs", "why", "pkg/alpha/alpha.go:8", "--fetch", "--remote", "origin")
	assert.NotContains(t, out, "Add the answer (#7)", "the task commit replaces the squash commit")
	assert.NotContains(t, out, "rerun with --fetch", "a followed answer needs no hint")
	assert.Contains(t, out, "4 Read the line")
	assert.Contains(t, out, "adr-line-change")
	assert.Contains(t, out, "design   "+f.task[:7]+":changes/line-change/design.md")
	assert.NotContains(t, out, "\nfetch    ")

	// The fetch writes FETCH_HEAD only.
	assert.Equal(t, f.task, gitIn(t, f.h.dir, "rev-parse", "FETCH_HEAD"))
	assert.Empty(t, gitIn(t, f.h.dir, "for-each-ref", "refs/pull"))
	assert.Empty(t, gitIn(t, f.h.dir, "for-each-ref", "refs/remotes/origin/pull"))

	var parsed struct {
		Commit struct {
			Hash string `json:"hash"`
		} `json:"commit"`
		Tasks []struct {
			Number int `json:"number"`
		} `json:"tasks"`
		Fetch struct {
			PR     int    `json:"pr"`
			Remote string `json:"remote"`
			Commit string `json:"commit"`
			Task   string `json:"task"`
			Reason string `json:"reason"`
		} `json:"fetch"`
	}
	jsonOut := f.h.mustRun("docs", "why", "pkg/alpha/alpha.go:8", "--fetch", "--json")
	require.NoError(t, json.Unmarshal([]byte(jsonOut), &parsed))
	assert.Equal(t, f.task, parsed.Commit.Hash)
	require.Len(t, parsed.Tasks, 1)
	assert.Equal(t, 4, parsed.Tasks[0].Number)
	assert.Equal(t, 7, parsed.Fetch.PR)
	assert.Equal(t, "origin", parsed.Fetch.Remote)
	assert.Equal(t, f.task, parsed.Fetch.Commit)
	assert.Equal(t, f.task, parsed.Fetch.Task)
	assert.Empty(t, parsed.Fetch.Reason)
}

func TestDocsWhyFetchFallsBackWithReason(t *testing.T) {
	t.Parallel()

	shiftedParent := "package alpha\n\n// one\n// two\n// three\n// four\n\nconst Answer = 1\n"
	shiftedFile := "package alpha\n\n// one\n// two\n// three\n// four\n\nconst Answer = 42\n"

	var farParent, farFile strings.Builder
	farParent.WriteString("package alpha\n\n")
	farFile.WriteString("package alpha\n\n")
	for range 58 {
		farParent.WriteString("// note\n")
		farFile.WriteString("// note\n")
	}
	farParent.WriteString("\nconst Answer = 1\n")
	farFile.WriteString("\nconst Answer = 42\n")

	tests := []struct {
		name   string
		prFile string
		parent string
		squash string
		line   string
		args   []string
		reason string
	}{
		{
			name:   "duplicated line",
			prFile: "package alpha\n\nconst Answer = 42\nconst Answer = 42\n",
			parent: shiftedParent,
			squash: "package alpha\n\n// one\n// two\n// three\n// four\n\nconst Answer = 42\nconst Answer = 42\n",
			line:   "pkg/alpha/alpha.go:8",
			reason: "appears on 2 lines",
		},
		{
			name:   "line moved past the window",
			prFile: "package alpha\n\nconst Answer = 42\n",
			parent: farParent.String(),
			squash: farFile.String(),
			line:   "pkg/alpha/alpha.go:62",
			reason: "no line within 50 lines",
		},
		{
			name:   "fetch failure",
			prFile: "package alpha\n\nconst Answer = 42\n",
			parent: shiftedParent,
			squash: shiftedFile,
			line:   "pkg/alpha/alpha.go:8",
			args:   []string{"--remote", "missing"},
			reason: "fetch missing refs/pull/7/head",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			f := newSquashFixture(t, tt.prFile, tt.parent, tt.squash)
			args := append([]string{"docs", "why", tt.line, "--fetch"}, tt.args...)
			out := f.h.mustRun(args...)
			assert.Contains(t, out, "fetch    ")
			assert.Contains(t, out, tt.reason)
			assert.Contains(t, out, "Add the answer (#7)", "the offline answer still prints")
		})
	}
}

func TestDocsWhyFetchWithoutPullRequest(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.mustRun("init")
	writeTestFile(t, h.path("pkg", "alpha", "alpha.go"), "package alpha\n")
	h.git("init", "-q")
	h.git("config", "user.email", "test@example.com")
	h.git("config", "user.name", "Test")
	h.git("add", "-A")
	h.git("commit", "-q", "-m", "Add alpha")

	out := h.mustRun("docs", "why", "pkg/alpha/alpha.go:1", "--fetch")
	assert.Contains(t, out, "fetch    the blamed commit names no pull request")
	assert.Contains(t, out, "Add alpha")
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
