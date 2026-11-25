package cli

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/fsx"
)

// fakeLinks answers link questions without touching gh or ssh.
type fakeLinks struct {
	baseURL      string
	ok           bool
	repoURLCalls int
	gotDir       string
	gotRemoteURL string
}

func (f *fakeLinks) RepoURL(_ context.Context, dir, remoteURL string) (string, bool) {
	f.repoURLCalls++
	f.gotDir = dir
	f.gotRemoteURL = remoteURL
	return f.baseURL, f.ok
}

func (f *fakeLinks) Permalink(base, sha, relPath string) string {
	return base + "/blob/" + sha + "/" + relPath
}

func setupPRLinkRepo(t *testing.T, remoteURL string) (dir, changeSHA, adrSHA string) {
	t.Helper()
	dir = t.TempDir()
	runGit(t, dir, "init")
	runGit(t, dir, "config", "user.email", "test@example.com")
	runGit(t, dir, "config", "user.name", "Test")
	if remoteURL != "" {
		runGit(t, dir, "remote", "add", "origin", remoteURL)
	}

	require.NoError(t, fsx.WriteFile(filepath.Join(dir, "changes", "feat", "proposal.md"), []byte("# Proposal\n")))
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, "changes", "feat", "design.md"), []byte("# Design\n")))
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-m", "Add change files")
	changeSHA = runGit(t, dir, "rev-parse", "HEAD")

	require.NoError(t, os.RemoveAll(filepath.Join(dir, "changes", "feat")))
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, "docs", "decisions", "feat.md"), []byte("# ADR\n")))
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-m", "Close feat")
	adrSHA = runGit(t, dir, "rev-parse", "HEAD")
	return dir, changeSHA, adrSHA
}

func TestResolvePRBodyLinksAt_AbsoluteLinks(t *testing.T) {
	t.Parallel()

	dir, changeSHA, adrSHA := setupPRLinkRepo(t, "https://example.com/acme/widget.git")
	paths := change.RecordPaths{
		Proposal: "changes/feat/proposal.md",
		Design:   "changes/feat/design.md",
		ADR:      "docs/decisions/feat.md",
	}
	links := &fakeLinks{baseURL: "https://github.com/acme/widget", ok: true}

	got := resolvePRBodyLinksAt(t.Context(), links, dir, "origin", "", paths, true)

	assert.Equal(t, 1, links.repoURLCalls)
	assert.Equal(t, dir, links.gotDir)
	assert.Equal(t, "https://example.com/acme/widget.git", links.gotRemoteURL)
	assert.Equal(t, "https://github.com/acme/widget/blob/"+changeSHA+"/changes/feat/proposal.md", got.Proposal)
	assert.Equal(t, "https://github.com/acme/widget/blob/"+changeSHA+"/changes/feat/design.md", got.Design)
	assert.Equal(t, "https://github.com/acme/widget/blob/"+adrSHA+"/docs/decisions/feat.md", got.ADR)
}

func TestResolvePRBodyLinksAt_RelativeFallback(t *testing.T) {
	t.Parallel()

	dir, changeSHA, _ := setupPRLinkRepo(t, "https://example.com/acme/widget.git")
	paths := change.RecordPaths{
		Proposal: "changes/feat/proposal.md",
		Design:   "changes/feat/design.md",
		ADR:      "docs/decisions/feat.md",
	}
	offline := &fakeLinks{}

	// No forge URL reads paths from disk. The closed proposal is gone, so only
	// the ADR is a link a reader can open.
	current := resolvePRBodyLinksAt(t.Context(), offline, dir, "origin", "", paths, false)
	assert.Empty(t, current.Proposal)
	assert.Empty(t, current.Design)
	assert.Equal(t, "docs/decisions/feat.md", current.ADR)

	// A revision reads paths from that revision instead of disk.
	atRev := resolvePRBodyLinksAt(t.Context(), offline, dir, "origin", changeSHA, paths, false)
	assert.Equal(t, "changes/feat/proposal.md", atRev.Proposal)
	assert.Equal(t, "changes/feat/design.md", atRev.Design)
	assert.Empty(t, atRev.ADR)

	// Publishing needs absolute links, so a missing URL means no links at all.
	absolute := resolvePRBodyLinksAt(t.Context(), offline, dir, "origin", "", paths, true)
	assert.Equal(t, change.PRBodyLinks{}, absolute)
}

func TestResolvePRBodyLinksAt_NilLinks(t *testing.T) {
	t.Parallel()

	dir, _, _ := setupPRLinkRepo(t, "")
	paths := change.RecordPaths{ADR: "docs/decisions/feat.md"}

	relative := resolvePRBodyLinksAt(t.Context(), nil, dir, "origin", "", paths, false)
	assert.Equal(t, "docs/decisions/feat.md", relative.ADR)

	absolute := resolvePRBodyLinksAt(t.Context(), nil, dir, "origin", "", paths, true)
	assert.Equal(t, change.PRBodyLinks{}, absolute)
}

func TestResolvePRBodyLinksAt_NonRepoSkipsLinks(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	links := &fakeLinks{baseURL: "https://github.com/acme/widget", ok: true}
	paths := change.RecordPaths{ADR: "docs/decisions/feat.md"}

	got := resolvePRBodyLinksAt(t.Context(), links, dir, "origin", "", paths, true)

	assert.Equal(t, 0, links.repoURLCalls)
	assert.Equal(t, change.PRBodyLinks{}, got)
}
