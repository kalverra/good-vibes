package cli_test

import (
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/publish"
)

func initTestGitRepo(t *testing.T, dir string) {
	t.Helper()
	gitIn(t, dir, "init")
	gitIn(t, dir, "config", "user.email", "test@example.com")
	gitIn(t, dir, "config", "user.name", "Test")
}

func TestPRBodyClosedChangeWithGitHubPermalinks(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.mustRun("init")
	initTestGitRepo(t, h.dir)
	gitIn(t, h.dir, "remote", "add", "origin", "git@github.com:acme/widget.git")
	gitIn(t, h.dir, "remote", "add", "upstream", "https://github.com/other/fork.git")

	require.NoError(t, fsx.WriteFile(h.path("changes/rate-limit/proposal.md"), []byte("# Proposal\n")))
	require.NoError(t, fsx.WriteFile(h.path("changes/rate-limit/design.md"), []byte("# Design\n")))
	gitIn(t, h.dir, "add", ".")
	gitIn(t, h.dir, "commit", "-m", "Add change files")
	changeSHA := gitIn(t, h.dir, "rev-parse", "HEAD")

	require.NoError(t, os.RemoveAll(h.path("changes/rate-limit")))
	require.NoError(t, fsx.WriteFile(h.path("docs/decisions/rate-limit.md"), []byte(`---
id: rate-limit
title: Rate limit API
type: decision
summary: Add token bucket rate limiting.
touched:
  - internal/api/limit.go
---

# Rate limit API

## Context

API endpoints had no per-tenant throttling.

## Decision

Add a token bucket middleware in the gateway.

Before:

`+"```mermaid"+`
flowchart LR
  C[Client] --> H[Handler]
`+"```"+`

## Consequences

- **What got easier:** Per-tenant quotas are enforced consistently.
- **What got harder:** Requires Redis connectivity in production.
`)))
	gitIn(t, h.dir, "add", "-A")
	gitIn(t, h.dir, "commit", "-m", "Close rate-limit")
	adrSHA := gitIn(t, h.dir, "rev-parse", "HEAD")

	out := h.mustRun("pr-body", "rate-limit")
	assert.Contains(t, out, "## Intent")
	assert.Contains(t, out, "API endpoints had no per-tenant throttling.")
	assert.Contains(t, out, "## Changes")
	assert.Contains(t, out, "```mermaid")
	assert.Contains(t, out, "- Per-tenant quotas are enforced consistently.")
	assert.NotContains(t, out, "<details>")
	assert.NotContains(t, out, "Touched areas")
	assert.Contains(t, out, "## Notes")
	assert.Contains(t, out, "Requires Redis connectivity in production.")
	assert.Contains(t, out,
		"[Proposal](https://github.com/acme/widget/blob/"+changeSHA+"/changes/rate-limit/proposal.md)"+
			" · [Design](https://github.com/acme/widget/blob/"+changeSHA+"/changes/rate-limit/design.md)"+
			" · [ADR](https://github.com/acme/widget/blob/"+adrSHA+"/docs/decisions/rate-limit.md)",
	)
	assert.True(t, strings.HasSuffix(out,
		"Change: rate-limit\nADR: docs/decisions/rate-limit.md\n",
	), "the body should end with the provenance block:\n%s", out)

	upstreamOut := h.mustRun("pr-body", "rate-limit", "--remote", "upstream")
	assert.Contains(t, upstreamOut,
		"[Proposal](https://github.com/other/fork/blob/"+changeSHA+"/changes/rate-limit/proposal.md)"+
			" · [Design](https://github.com/other/fork/blob/"+changeSHA+"/changes/rate-limit/design.md)"+
			" · [ADR](https://github.com/other/fork/blob/"+adrSHA+"/docs/decisions/rate-limit.md)",
	)
}

func TestPRBodyActiveChangeOfflineFallback(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.mustRun("init")

	require.NoError(t, fsx.WriteFile(h.path("changes/active-feat/proposal.md"), []byte(`---
slug: active-feat
tickets:
  - jira:ABC-1
---

# Proposal

## Context

Users cannot export reports.

## Decision

Stream CSV rows directly from the query cursor.
`)))
	require.NoError(t, fsx.WriteFile(h.path("changes/active-feat/design.md"), []byte("# Design\n")))
	require.NoError(t, fsx.WriteFile(h.path("changes/active-feat/closeout.md"), []byte(`## Consequences

- **What got easier:** Large exports use constant memory.
`)))

	out := h.mustRun("pr-body", "active-feat")
	assert.Contains(t, out, "## Intent")
	assert.Contains(t, out, "Users cannot export reports.")
	assert.Contains(t, out, "- Large exports use constant memory.")
	assert.NotContains(t, out, "<details>")
	assert.Contains(t, out,
		"[Proposal](changes/active-feat/proposal.md) · [Design](changes/active-feat/design.md)",
	)
	assert.NotContains(t, out, "[ADR]")
	assert.True(t,
		strings.HasSuffix(out, "Change: active-feat\nADR: docs/decisions/active-feat.md\nTicket: jira:ABC-1\n"),
		"an active change should end with its record and proposal tickets:\n%s", out,
	)
}

func TestPRBodyClosedChangeOfflineWithoutRemote(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.mustRun("init")
	h.publishProvider = func(config.PublishConfig) (publish.Provider, error) {
		return newFakePublishProvider(), nil
	}
	initTestGitRepo(t, h.dir)

	require.NoError(t, fsx.WriteFile(h.path("docs/decisions/offline-feat.md"), []byte(`---
id: offline-feat
title: Offline feat
type: decision
summary: Works without remotes.
---

# Offline feat

## Context

Offline repos have no remotes.

## Decision

Link only files present on disk.
`)))
	gitIn(t, h.dir, "add", ".")
	gitIn(t, h.dir, "commit", "-m", "Add offline-feat ADR")

	out := h.mustRun("pr-body", "offline-feat")
	assert.Contains(t, out, "## Intent")
	assert.Contains(t, out, "[ADR](docs/decisions/offline-feat.md)")
	assert.NotContains(t, out, "[Proposal]")
	assert.NotContains(t, out, "[Design]")
}

// setOriginsDefaultBranch caches the remote's default branch so link
// resolution can read it without a network request. The remote-tracking ref
// points at HEAD, which holds the ADR these tests just landed.
func setOriginsDefaultBranch(t *testing.T, dir, branch string) {
	t.Helper()
	gitIn(t, dir, "update-ref", "refs/remotes/origin/"+branch, "HEAD")
	gitIn(t, dir, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/"+branch)
}

func TestPRBodyLiveADRLinkAfterClose(t *testing.T) {
	t.Parallel()

	h, _ := setupPublishRepo(t)
	prov := newFakePublishProvider()
	prov.repoURL = "https://github.com/acme/widget"
	h.publishProvider = func(config.PublishConfig) (publish.Provider, error) {
		return prov, nil
	}

	require.NoError(t, fsx.WriteFile(h.path("changes/rate-limit/proposal.md"), []byte("# Proposal\n")))
	require.NoError(t, fsx.WriteFile(h.path("changes/rate-limit/design.md"), []byte("# Design\n")))
	gitIn(t, h.dir, "add", ".")
	gitIn(t, h.dir, "commit", "-m", "Add change files")
	changeSHA := gitIn(t, h.dir, "rev-parse", "HEAD")

	require.NoError(t, os.RemoveAll(h.path("changes/rate-limit")))
	require.NoError(t, fsx.WriteFile(h.path("docs/decisions/rate-limit.md"), []byte(`---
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
	gitIn(t, h.dir, "add", "-A")
	gitIn(t, h.dir, "commit", "-m", "Close rate-limit")
	gitIn(t, h.dir, "push", "origin", "main")
	setOriginsDefaultBranch(t, h.dir, "main")

	out := h.mustRun("pr-body", "rate-limit")

	// The ADR is on the default branch, so it follows later edits there.
	assert.Contains(
		t,
		out,
		"[ADR](https://github.com/acme/widget/blob/main/docs/decisions/rate-limit.md)",
	)
	// Close deleted the change folder, so these keep their pinned commits.
	assert.Contains(
		t,
		out,
		"[Proposal](https://github.com/acme/widget/blob/"+changeSHA+"/changes/rate-limit/proposal.md)",
	)
	assert.Contains(
		t,
		out,
		"[Design](https://github.com/acme/widget/blob/"+changeSHA+"/changes/rate-limit/design.md)",
	)
}

func TestPRBodyPermalinksWithPublishProviderDisabled(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.mustRun("init")
	require.NoError(
		t,
		fsx.WriteFile(h.path("good-vibes.toml"), []byte("[publish]\nprovider = \"\"\n")),
	)
	initTestGitRepo(t, h.dir)
	gitIn(t, h.dir, "remote", "add", "origin", "https://github.com/acme/widget.git")

	require.NoError(t, fsx.WriteFile(h.path("docs/decisions/disabled-feat.md"), []byte(`---
id: disabled-feat
title: Disabled publish
type: decision
summary: Links still resolve.
---

# Disabled publish

## Context

Publishing is turned off.

## Decision

Keep GitHub links in the PR body.
`)))
	gitIn(t, h.dir, "add", ".")
	gitIn(t, h.dir, "commit", "-m", "Add disabled-feat ADR")
	adrSHA := gitIn(t, h.dir, "rev-parse", "HEAD")

	out := h.mustRun("pr-body", "disabled-feat")
	assert.Contains(
		t,
		out,
		"[ADR](https://github.com/acme/widget/blob/"+adrSHA+"/docs/decisions/disabled-feat.md)",
	)
}

func TestPRBodyErrors(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.mustRun("init")

	err := h.run("pr-body", "does-not-exist")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "does-not-exist")

	err = h.run("pr-body", "Bad_Slug")
	require.Error(t, err)
}
