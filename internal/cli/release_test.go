package cli_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/publish"
)

// offlineLinks keeps release notes on repo-relative links without starting gh
// or ssh. The unimplemented Provider methods are never called.
type offlineLinks struct {
	publish.Provider
}

func (offlineLinks) RepoURL(context.Context, string, string) (string, bool) { return "", false }

func (offlineLinks) Permalink(base, sha, relPath string) string {
	return base + "/blob/" + sha + "/" + relPath
}

// setupReleaseRepo builds a project with a v0.1.0 ADR, a v0.2.0 range that adds
// a breaking ADR and a calm one, and moves the old ADR into a replaced folder.
func setupReleaseRepo(t *testing.T, h *harness, remote string) {
	t.Helper()
	h.mustRun("init")
	configPath := h.path("good-vibes.toml")
	data, err := os.ReadFile(configPath) //nolint:gosec // the test's own project
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(configPath, append(data, //nolint:gosec // the test's own project
		"\n[docs.areas.docs]\nsummary = \"Docs behavior.\"\n"...), 0o600))

	writeADR := func(rel, content string) {
		t.Helper()
		full := h.path(rel)
		require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o750))
		require.NoError(t, os.WriteFile(full, []byte(content), 0o600))
	}

	writeADR("docs/decisions/docs/old.md", `---
id: adr-old
title: Old
type: decision
summary: The old way.
area: docs
closed: 2025-01-01
---

# Old

## Decision

The old way.
`)
	// An ADR at the old tag with a field this build rejects must not break the
	// command: the old tree is listed for paths and never parsed.
	writeADR("docs/decisions/docs/gone.md", `---
id: adr-gone
title: Gone
type: decision
summary: A doc deleted before the release.
area: docs
closed: 2024-01-01
future_field: unknown
---

# Gone

## Decision

A doc deleted before the release.
`)
	h.git("init", "-q")
	if remote != "" {
		h.git("remote", "add", "origin", remote)
	} else {
		h.publishProvider = func(config.PublishConfig) (publish.Provider, error) {
			return offlineLinks{}, nil
		}
	}
	h.git("add", "-A")
	h.git("commit", "-q", "-m", "first")
	h.git("tag", "v0.1.0")

	h.git("rm", "-q", "docs/decisions/docs/gone.md")

	writeADR("docs/decisions/docs/new.md", `---
id: adr-new
title: New
type: decision
summary: The new way.
area: docs
closed: 2026-10-01
breaking: Run the migration before upgrading.
replaces: [adr-old]
---

# New

## Decision

The new way.
`)
	writeADR("docs/decisions/docs/calm.md", `---
id: adr-calm
title: Calm
type: decision
summary: The calm way.
area: docs
closed: 2026-10-02
---

# Calm

## Decision

The calm way.
`)
	require.NoError(t, os.MkdirAll(h.path("docs/decisions/docs/replaced"), 0o750))
	h.git("mv", "docs/decisions/docs/old.md", "docs/decisions/docs/replaced/old.md")
	h.git("add", "-A")
	h.git("commit", "-q", "-m", "second")
	h.git("tag", "-a", "v0.2.0", "-m", "release")
}

func TestReleaseNotesWithForgeLinks(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	setupReleaseRepo(t, h, "https://github.com/acme/repo.git")

	out := h.mustRun("release", "notes", "--to", "v0.2.0")
	assert.Equal(t, "## Breaking changes\n\n"+
		"- **New** - Run the migration before upgrading. ([ADR](https://github.com/acme/repo/blob/v0.2.0/docs/decisions/docs/new.md))\n"+
		"  - Replaces: [Old](https://github.com/acme/repo/blob/v0.2.0/docs/decisions/docs/replaced/old.md)\n\n"+
		"## docs\n\n"+
		"- **Calm** - The calm way. ([ADR](https://github.com/acme/repo/blob/v0.2.0/docs/decisions/docs/calm.md))\n",
		out)
	assert.NotContains(t, out, "- **Old**", "the moved ADR is not new")
	assert.NotContains(t, out, "warning:", "the old tree is never parsed")
	assert.NotContains(t, out, "Gone")
}

func TestReleaseNotesFallsBackToRelativeLinks(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.publishProvider = func(config.PublishConfig) (publish.Provider, error) {
		return offlineLinks{}, nil
	}
	setupReleaseRepo(t, h, "")

	out := h.mustRun("release", "notes", "--to", "v0.2.0")
	assert.Contains(t, out, "([ADR](docs/decisions/docs/new.md))")
	assert.Contains(t, out, "  - Replaces: [Old](docs/decisions/docs/replaced/old.md)\n")
	assert.Contains(t, out, "([ADR](docs/decisions/docs/calm.md))")
}

func TestReleaseNotesUnknownRef(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	setupReleaseRepo(t, h, "")

	err := h.run("release", "notes", "--to", "v9.9.9")
	require.Error(t, err)
	assert.Contains(t, err.Error(), `unknown ref "v9.9.9"`)
}

func TestReleaseNotesEmptyRange(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	setupReleaseRepo(t, h, "")

	out := h.mustRun("release", "notes", "--from", "v0.2.0", "--to", "v0.2.0")
	assert.Equal(t, "No changes closed in this release.\n", out)
}

func TestReleaseNotesPinsLinksToCommitWhenToIsNotATag(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	setupReleaseRepo(t, h, "https://github.com/acme/repo.git")
	sha := h.gitOutput("rev-parse", "HEAD")

	out := h.mustRun("release", "notes", "--from", "v0.1.0", "--to", "HEAD")
	assert.Contains(t, out, "([ADR](https://github.com/acme/repo/blob/"+sha+"/docs/decisions/docs/new.md))")
	assert.NotContains(t, out, "/blob/v0.2.0/", "HEAD names no tag, so the link pins the commit")
}

func TestReleaseNotesWarnsOnMalformedADR(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	setupReleaseRepo(t, h, "")

	require.NoError(t, os.WriteFile(
		h.path("docs/decisions/docs/bad.md"), []byte("no front matter\n"), 0o600))
	h.git("add", "-A")
	h.git("commit", "-q", "-m", "bad ADR")

	out := h.mustRun("release", "notes", "--from", "v0.2.0", "--to", "HEAD")
	assert.Contains(t, out, "warning: docs/decisions/docs/bad.md", "the warning prints while the release still renders")
	assert.Contains(t, out, "No changes closed in this release.")
}
