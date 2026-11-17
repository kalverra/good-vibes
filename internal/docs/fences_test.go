package docs_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/docs"
)

// fenceDoc is a valid concept doc with a sh fence at body line 3. Its front
// matter and blank separator take seven file lines, so the body starts at line
// 8 and the fence opens at line 10.
func fenceDoc(id, body string) string {
	return `---
id: ` + id + `
title: Demo
type: concept
summary: A doc.
---

# Demo

` + "```sh\n" + body + "\n```\n"
}

func TestCheckFencesMapsStderrLineToFile(t *testing.T) {
	t.Parallel()
	cfg := testConfig()
	cfg.Fences = map[string]config.FenceCheck{
		"sh": {Check: []string{"sh", "-c", "cat >/dev/null; echo 'line 2: bad sample' >&2; exit 1"}},
	}
	root := newProject(t, map[string]string{
		"docs/concepts/demo.md": fenceDoc("demo", "one\ntwo"),
	})

	findings := scanWith(t, root, cfg).CheckFences(t.Context(), cfg, docs.LintOptions{
		Changed: map[string]bool{"docs/concepts/demo.md": true},
	})

	require.Len(t, findings, 1)
	assert.Equal(t, "fences-sh", findings[0].Rule)
	assert.Equal(t, docs.SeverityError, findings[0].Severity)
	// Sample line 2 is the body's fifth line, which is file line 12.
	assert.Equal(t, "line 12: bad sample", findings[0].Message)
}

func TestCheckFencesSeverityFollowsChangeSet(t *testing.T) {
	t.Parallel()
	cfg := testConfig()
	cfg.Fences = map[string]config.FenceCheck{
		"sh": {Check: []string{"sh", "-c", "cat >/dev/null; exit 1"}},
	}
	root := newProject(t, map[string]string{
		"docs/concepts/demo.md": fenceDoc("demo", "one"),
	})

	unchanged := scanWith(t, root, cfg).CheckFences(t.Context(), cfg, docs.LintOptions{})
	require.Len(t, unchanged, 1)
	assert.Equal(t, docs.SeverityWarn, unchanged[0].Severity)
}

func TestCheckFencesUnpositionedFailureNamesOpeningFence(t *testing.T) {
	t.Parallel()
	cfg := testConfig()
	cfg.Fences = map[string]config.FenceCheck{
		"sh": {Check: []string{"sh", "-c", "cat >/dev/null; echo broken >&2; exit 1"}},
	}
	root := newProject(t, map[string]string{
		"docs/concepts/demo.md": fenceDoc("demo", "one"),
	})

	findings := scanWith(t, root, cfg).CheckFences(t.Context(), cfg, docs.LintOptions{
		Changed: map[string]bool{"docs/concepts/demo.md": true},
	})

	require.Len(t, findings, 1)
	assert.Equal(t, "line 10: failed: exit status 1\nstderr:\nbroken", findings[0].Message)
}

func TestCheckFencesMissingBinaryIsOneFinding(t *testing.T) {
	t.Parallel()
	cfg := testConfig()
	cfg.Fences = map[string]config.FenceCheck{
		"sh": {Check: []string{"good-vibes-no-such-binary"}},
	}
	root := newProject(t, map[string]string{
		"docs/concepts/one.md": fenceDoc("one", "one"),
		"docs/concepts/two.md": fenceDoc("two", "two"),
	})

	findings := scanWith(t, root, cfg).CheckFences(t.Context(), cfg, docs.LintOptions{
		Changed: map[string]bool{"docs/concepts/one.md": true, "docs/concepts/two.md": true},
	})

	require.Len(t, findings, 1, "a command that cannot start reports once, not once per sample")
	assert.Equal(t, "fences-sh", findings[0].Rule)
	assert.Equal(t, docs.SeverityError, findings[0].Severity)
	assert.Equal(t, filepath.Join(root, config.ProjectFile), findings[0].Path)
	assert.Contains(t, findings[0].Message, "command failed")
}

func TestCheckFencesTimeoutFailsOneSample(t *testing.T) {
	t.Parallel()
	cfg := testConfig()
	// The passing sample gets a timeout no loaded machine can exceed while
	// starting a process, so only the hanging sample reports. Giving both
	// samples the short timeout made the test race its own process startup
	// under `go test -race ./...`.
	cfg.Fences = map[string]config.FenceCheck{
		"fast": {Check: []string{"sh", "-c", "cat >/dev/null"}, Timeout: "30s"},
		"slow": {Check: []string{"sh", "-c", "exec sleep 30"}, Timeout: "500ms"},
	}
	doc := `---
id: demo
title: Demo
type: concept
summary: A doc.
---

# Demo

` + "```fast\nfast\n```" + `

` + "```slow\nslow\n```" + `
`
	root := newProject(t, map[string]string{"docs/concepts/demo.md": doc})

	findings := scanWith(t, root, cfg).CheckFences(t.Context(), cfg, docs.LintOptions{
		Changed: map[string]bool{"docs/concepts/demo.md": true},
	})

	require.Len(t, findings, 1)
	assert.Contains(t, findings[0].Message, "timed out after 500ms")
}

func TestCheckFencesRunsIdenticalSamplesOnce(t *testing.T) {
	t.Parallel()
	cfg := testConfig()
	cfg.Fences = map[string]config.FenceCheck{
		"sh": {Check: []string{"sh", "-c", "echo run >> runs.txt; cat >/dev/null"}},
	}
	root := newProject(t, map[string]string{
		"docs/concepts/one.md": fenceDoc("one", "echo hi"),
		"docs/concepts/two.md": fenceDoc("two", "echo hi"),
	})

	findings := scanWith(t, root, cfg).CheckFences(t.Context(), cfg, docs.LintOptions{})

	assert.Empty(t, findings)
	runs, err := os.ReadFile(filepath.Join(root, "runs.txt")) //nolint:gosec // the test reads the counter it wrote
	require.NoError(t, err)
	assert.Equal(t, 1, strings.Count(string(runs), "run"), "identical samples share one run")
}

func TestCheckFencesSkipsMarkedGeneratedAndDecisionFences(t *testing.T) {
	t.Parallel()
	cfg := testConfig()
	cfg.Fences = map[string]config.FenceCheck{
		"sh": {Check: []string{"sh", "-c", "echo run >> runs.txt; cat >/dev/null"}},
	}
	doc := `---
id: demo
title: Demo
type: concept
summary: A doc.
---

# Demo

` + "```go\nnot configured\n```" + `

<!-- good-vibes:unchecked foreign sample -->

` + "```sh\nmarked\n```" + `

<!-- good-vibes:generated demo -->
` + "```sh\ngenerated\n```" + `
<!-- good-vibes:end demo -->
`
	decision := fenceDoc("history", "old")
	decision = strings.Replace(decision, "type: concept", "type: decision", 1)
	root := newProject(t, map[string]string{
		"docs/concepts/demo.md":     doc,
		"docs/decisions/history.md": decision,
	})

	findings := scanWith(t, root, cfg).CheckFences(t.Context(), cfg, docs.LintOptions{})

	assert.Empty(t, findings)
	_, err := os.Stat(filepath.Join(root, "runs.txt"))
	assert.ErrorIs(t, err, os.ErrNotExist, "no skipped fence may run")
}
