package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/gitx"
	"github.com/kalverra/good-vibes/internal/orchestrate"
)

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", args...) //nolint:gosec // test helper running git
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "git %s failed: %s", strings.Join(args, " "), string(out))
	return strings.TrimSpace(string(out))
}

func TestRenderPRForRevisionWithGitHubPermalinksWhileOnMain(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	runGit(t, dir, "init")
	runGit(t, dir, "config", "user.email", "test@example.com")
	runGit(t, dir, "config", "user.name", "Test")
	runGit(t, dir, "branch", "-M", "main")
	runGit(t, dir, "remote", "add", "origin", "https://github.com/acme/widget.git")
	// Cache the default branch so publish does not run ls-remote against the
	// fabricated GitHub URL.
	runGit(t, dir, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")

	require.NoError(t, fsx.WriteFile(filepath.Join(dir, "README.md"), []byte("# Widget\n")))
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-m", "Initial commit")
	// The remote-tracking branch mirrors main, which does not hold the ADR, so
	// the resolver must keep pinned links.
	runGit(t, dir, "update-ref", "refs/remotes/origin/main", "main")

	runGit(t, dir, "checkout", "-b", "gv/rate-limit", "main")
	require.NoError(
		t,
		fsx.WriteFile(filepath.Join(dir, "changes", "rate-limit", "proposal.md"), []byte("# Proposal\n")),
	)
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, "changes", "rate-limit", "design.md"), []byte("# Design\n")))
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-m", "Add change files")
	changeSHA := runGit(t, dir, "rev-parse", "HEAD")

	require.NoError(t, os.RemoveAll(filepath.Join(dir, "changes", "rate-limit")))
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, "docs", "decisions", "rate-limit.md"), []byte(`---
id: rate-limit
title: Rate limit API
type: decision
summary: Add token bucket rate limiting.
---

# Rate limit API

## Context

API endpoints lack throttling.

## Decision

Add token bucket middleware.
`)))
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-m", "Close rate-limit")
	adrSHA := runGit(t, dir, "rev-parse", "HEAD")
	runGit(t, dir, "checkout", "main")

	loaded, err := config.Load(config.Options{Dir: dir})
	require.NoError(t, err)
	cfg := loaded.Config

	// Empty rev reads from disk/HEAD (main), where rate-limit does not exist.
	_, err = change.ReadRecord(change.DirSource(dir), recordLayout(cfg, dir), "rate-limit")
	require.Error(t, err)

	// Revision-aware rendering reads ADR and resolves permalinks from gv/rate-limit.
	links := &fakeLinks{baseURL: "https://github.com/acme/widget", ok: true}
	title, body, err := renderPRForRevision(t.Context(), cfg, dir, "gv/rate-limit", "origin", links, "rate-limit", nil)
	require.NoError(t, err)
	assert.Equal(t, "Rate limit API", title)
	assert.Contains(t, body, "API endpoints lack throttling.")
	assert.Contains(t, body,
		"[Proposal](https://github.com/acme/widget/blob/"+changeSHA+"/changes/rate-limit/proposal.md)"+
			" · [Design](https://github.com/acme/widget/blob/"+changeSHA+"/changes/rate-limit/design.md)"+
			" · [ADR](https://github.com/acme/widget/blob/"+adrSHA+"/docs/decisions/rate-limit.md)",
	)
	assert.True(t, strings.HasSuffix(body, "Change: rate-limit\nADR: docs/decisions/rate-limit.md\n"),
		"publish should end the body with the provenance block:\n%s", body)

	run := &orchestrate.Run{
		Slug:    "rate-limit",
		ADRPath: "docs/decisions/rate-limit.md",
		Tickets: []string{"jira:ABC-1"},
	}
	_, body, err = renderPRForRevision(t.Context(), cfg, dir, "gv/rate-limit", "origin", links, "rate-limit", run)
	require.NoError(t, err)
	assert.True(t, strings.HasSuffix(body,
		"Change: rate-limit\nADR: docs/decisions/rate-limit.md\nTicket: jira:ABC-1\n",
	), "a run should supply the change, ADR, and tickets:\n%s", body)
}

func TestRenderPRForRevisionOmitsRelativeLinksWithoutGitHubRemote(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	runGit(t, dir, "init")
	runGit(t, dir, "config", "user.email", "test@example.com")
	runGit(t, dir, "config", "user.name", "Test")
	runGit(t, dir, "branch", "-M", "main")
	runGit(t, dir, "remote", "add", "origin", "https://example.com/acme/widget.git")

	require.NoError(t, fsx.WriteFile(filepath.Join(dir, "README.md"), []byte("# Widget\n")))
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-m", "Initial commit")

	runGit(t, dir, "checkout", "-b", "gv/no-gh", "main")
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, "docs", "decisions", "no-gh.md"), []byte(`---
id: no-gh
title: No GitHub remote
type: decision
summary: Omit relative links on publish.
---

# No GitHub remote

## Context

Publish runs without a resolved GitHub URL.

## Decision

Omit the Docs footer instead of emitting relative paths.
`)))
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-m", "Add no-gh ADR")
	runGit(t, dir, "checkout", "main")

	loaded, err := config.Load(config.Options{Dir: dir})
	require.NoError(t, err)

	title, body, err := renderPRForRevision(
		t.Context(), loaded.Config, dir, "gv/no-gh", "origin", &fakeLinks{}, "no-gh", nil,
	)
	require.NoError(t, err)
	assert.Equal(t, "No GitHub remote", title)
	assert.Contains(t, body, "Publish runs without a resolved GitHub URL.")
	assert.NotContains(t, body, "Docs:")
	assert.NotContains(t, body, "[ADR](")
	assert.True(t, strings.HasSuffix(body, "Change: no-gh\nADR: docs/decisions/no-gh.md\n"),
		"the trailer block keeps the ADR path even without a GitHub URL:\n%s", body)
}

func TestRenderPRForRevisionTypesTheTitleFromTheRun(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	runGit(t, dir, "init")
	runGit(t, dir, "config", "user.email", "test@example.com")
	runGit(t, dir, "config", "user.name", "Test")
	runGit(t, dir, "branch", "-M", "main")
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, "README.md"), []byte("# Widget\n")))
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-m", "Initial commit")

	runGit(t, dir, "checkout", "-b", "gv/typed")
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, "docs", "decisions", "typed.md"), []byte(`---
id: typed
title: Typed title
type: decision
summary: Type the pull request title.
---

# Typed title

## Context

Pull request titles carry no type.
`)))
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-m", "Add typed ADR")
	runGit(t, dir, "checkout", "main")

	loaded, err := config.Load(config.Options{Dir: dir})
	require.NoError(t, err)
	cfg := loaded.Config

	run := &orchestrate.Run{
		Slug: "typed",
		Checkpoints: []orchestrate.Checkpoint{
			{Name: "task-1", Task: 1, CommitSubject: "feat(publish): add typed titles"},
			{Name: "task-2", Task: 2, CommitSubject: "fix(publish): keep untyped fallback"},
		},
	}
	title, _, err := renderPRForRevision(t.Context(), cfg, dir, "gv/typed", "origin", &fakeLinks{}, "typed", run)
	require.NoError(t, err)
	assert.Equal(t, "feat(publish): Typed title", title)

	run.Checkpoints[1].CommitSubject = "Untyped task"
	title, _, err = renderPRForRevision(t.Context(), cfg, dir, "gv/typed", "origin", &fakeLinks{}, "typed", run)
	require.NoError(t, err)
	assert.Equal(t, "Typed title", title, "one untyped constituent keeps the plain title")
}

func TestReadRecordResolvesNestedADRFromWorktreeAndRevision(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	runGit(t, dir, "init")
	runGit(t, dir, "config", "user.email", "test@example.com")
	runGit(t, dir, "config", "user.name", "Test")
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, "README.md"), []byte("# Widget\n")))
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-m", "Initial commit")

	adrRel := "docs/decisions/api/rate-limit.md"
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, filepath.FromSlash(adrRel)), []byte(`---
id: rate-limit
title: Rate limit API
type: decision
---

# Rate limit API

## Context

API endpoints lack throttling.
`)))
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-m", "Add nested ADR")
	rev := runGit(t, dir, "rev-parse", "HEAD")

	loaded, err := config.Load(config.Options{Dir: dir})
	require.NoError(t, err)
	layout := recordLayout(loaded.Config, dir)

	for name, src := range map[string]change.FileSource{
		"working tree": change.DirSource(dir),
		"revision":     gitx.New(dir).FilesAt(rev),
	} {
		rec, err := change.ReadRecord(src, layout, "rate-limit")
		require.NoError(t, err, name)
		assert.True(t, rec.Closed, name)
		assert.Equal(t, adrRel, rec.Paths.ADR, "%s: the link follows the ADR's folder", name)
	}
}
