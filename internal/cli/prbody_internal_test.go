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
	return setupPRLinkRepoOnBranch(t, remoteURL, "")
}

// setupPRLinkRepoOnBranch creates a repo whose change files live only at
// changeSHA and whose ADR lives at the tip, adrSHA. A non-empty branch makes
// that branch current and leaves refs/remotes/origin/HEAD unset.
func setupPRLinkRepoOnBranch(t *testing.T, remoteURL, branch string) (dir, changeSHA, adrSHA string) {
	t.Helper()
	dir = t.TempDir()
	runGit(t, dir, "init")
	runGit(t, dir, "config", "user.email", "test@example.com")
	runGit(t, dir, "config", "user.name", "Test")
	if branch != "" {
		runGit(t, dir, "checkout", "-b", branch)
	}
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
	if remoteURL != "" {
		branchName := runGit(t, dir, "symbolic-ref", "--short", "HEAD")
		runGit(t, dir, "update-ref", "refs/remotes/origin/"+branchName, adrSHA)
	}
	return dir, changeSHA, adrSHA
}

func setLocalDefaultBranch(t *testing.T, dir, remote, branch string) {
	t.Helper()
	runGit(t, dir, "symbolic-ref", "refs/remotes/"+remote+"/HEAD", "refs/remotes/"+remote+"/"+branch)
}

func TestResolvePRBodyLinksAt_LiveBranchWins(t *testing.T) {
	t.Parallel()

	dir, changeSHA, _ := setupPRLinkRepoOnBranch(t, "https://example.com/acme/widget.git", "main")
	setLocalDefaultBranch(t, dir, "origin", "main")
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
	// Proposal and design are gone from main, so they keep their pinned links.
	assert.Equal(t, "https://github.com/acme/widget/blob/"+changeSHA+"/changes/feat/proposal.md", got.Proposal)
	assert.Equal(t, "https://github.com/acme/widget/blob/"+changeSHA+"/changes/feat/design.md", got.Design)
	// The ADR is on main, so it follows later edits instead of the old commit.
	assert.Equal(t, "https://github.com/acme/widget/blob/main/docs/decisions/feat.md", got.ADR)

	// pr-body resolves the same live copy without contacting the network.
	assert.Equal(t, got, resolvePRBodyLinksAt(t.Context(), links, dir, "origin", "", paths, false))
}

func TestResolvePRBodyLinksAt_LiveRefReadsRemoteTrackingBranch(t *testing.T) {
	t.Parallel()

	dir, changeSHA, adrSHA := setupPRLinkRepoOnBranch(t, "https://example.com/acme/widget.git", "main")
	// The ADR merged on the remote, but the local main still sits on the
	// feature commit. The live link must come from origin/main.
	runGit(t, dir, "update-ref", "refs/remotes/origin/main", adrSHA)
	runGit(t, dir, "reset", "--hard", changeSHA)
	setLocalDefaultBranch(t, dir, "origin", "main")
	paths := change.RecordPaths{
		Proposal: "changes/feat/proposal.md",
		ADR:      "docs/decisions/feat.md",
	}
	links := &fakeLinks{baseURL: "https://github.com/acme/widget", ok: true}

	got := resolvePRBodyLinksAt(t.Context(), links, dir, "origin", "", paths, false)

	assert.Equal(t, "https://github.com/acme/widget/blob/main/docs/decisions/feat.md", got.ADR)
	assert.Equal(t, "https://github.com/acme/widget/blob/"+changeSHA+"/changes/feat/proposal.md", got.Proposal)
}

func TestResolvePRBodyLinksAt_LocalOnlyDefaultStaysPinned(t *testing.T) {
	t.Parallel()

	dir, changeSHA, adrSHA := setupPRLinkRepoOnBranch(t, "https://example.com/acme/widget.git", "main")
	// Only the local main holds the ADR. The remote-tracking branch is behind,
	// so a live link would 404 and the resolver keeps the pinned commit.
	runGit(t, dir, "update-ref", "refs/remotes/origin/main", changeSHA)
	setLocalDefaultBranch(t, dir, "origin", "main")
	paths := change.RecordPaths{ADR: "docs/decisions/feat.md"}
	links := &fakeLinks{baseURL: "https://github.com/acme/widget", ok: true}

	got := resolvePRBodyLinksAt(t.Context(), links, dir, "origin", "", paths, false)

	assert.Equal(t, "https://github.com/acme/widget/blob/"+adrSHA+"/docs/decisions/feat.md", got.ADR)
}

func TestResolvePRBodyLinksAt_PinnedWithoutLocalDefault(t *testing.T) {
	t.Parallel()

	dir, changeSHA, adrSHA := setupPRLinkRepoOnBranch(t, "https://example.com/acme/widget.git", "main")
	paths := change.RecordPaths{
		Proposal: "changes/feat/proposal.md",
		Design:   "changes/feat/design.md",
		ADR:      "docs/decisions/feat.md",
	}
	links := &fakeLinks{baseURL: "https://github.com/acme/widget", ok: true}

	// pr-body stays offline: with no cached default branch it keeps pinned links
	// and never asks the remote.
	got := resolvePRBodyLinksAt(t.Context(), links, dir, "origin", "", paths, false)

	assert.Equal(t, "https://github.com/acme/widget/blob/"+changeSHA+"/changes/feat/proposal.md", got.Proposal)
	assert.Equal(t, "https://github.com/acme/widget/blob/"+changeSHA+"/changes/feat/design.md", got.Design)
	assert.Equal(t, "https://github.com/acme/widget/blob/"+adrSHA+"/docs/decisions/feat.md", got.ADR)
}

func TestResolvePRBodyLinksAt_PublishUsesRemoteDefault(t *testing.T) {
	t.Parallel()

	bare := t.TempDir()
	runGit(t, bare, "init", "--bare")
	dir, changeSHA, adrSHA := setupPRLinkRepoOnBranch(t, bare, "trunk")
	runGit(t, dir, "push", "-u", "origin", "trunk")
	runGit(t, bare, "symbolic-ref", "HEAD", "refs/heads/trunk")
	paths := change.RecordPaths{
		Proposal: "changes/feat/proposal.md",
		ADR:      "docs/decisions/feat.md",
	}
	links := &fakeLinks{baseURL: "https://github.com/acme/widget", ok: true}

	// No cached default branch: pr-body stays pinned and offline.
	offline := resolvePRBodyLinksAt(t.Context(), links, dir, "origin", "", paths, false)
	assert.Equal(t, "https://github.com/acme/widget/blob/"+changeSHA+"/changes/feat/proposal.md", offline.Proposal)
	assert.Equal(t, "https://github.com/acme/widget/blob/"+adrSHA+"/docs/decisions/feat.md", offline.ADR)

	// Publish may ask the remote, so the ADR follows the remote default branch.
	published := resolvePRBodyLinksAt(t.Context(), links, dir, "origin", "", paths, true)
	assert.Equal(t, "https://github.com/acme/widget/blob/trunk/docs/decisions/feat.md", published.ADR)
	assert.Equal(t, "https://github.com/acme/widget/blob/"+changeSHA+"/changes/feat/proposal.md", published.Proposal)
}

func TestResolvePRBodyLinksAt_SlashDefaultBranch(t *testing.T) {
	t.Parallel()

	dir, changeSHA, _ := setupPRLinkRepoOnBranch(t, "https://example.com/acme/widget.git", "release/v1")
	setLocalDefaultBranch(t, dir, "origin", "release/v1")
	paths := change.RecordPaths{
		Proposal: "changes/feat/proposal.md",
		ADR:      "docs/decisions/feat.md",
	}
	links := &fakeLinks{baseURL: "https://github.com/acme/widget", ok: true}

	got := resolvePRBodyLinksAt(t.Context(), links, dir, "origin", "", paths, true)

	assert.Equal(t, "https://github.com/acme/widget/blob/release/v1/docs/decisions/feat.md", got.ADR)
	assert.Equal(t, "https://github.com/acme/widget/blob/"+changeSHA+"/changes/feat/proposal.md", got.Proposal)
}

func TestResolvePRBodyLinksAt_AbsoluteMissingPath(t *testing.T) {
	t.Parallel()

	dir, _, _ := setupPRLinkRepoOnBranch(t, "https://example.com/acme/widget.git", "main")
	setLocalDefaultBranch(t, dir, "origin", "main")
	paths := change.RecordPaths{ADR: "docs/decisions/missing.md"}
	links := &fakeLinks{baseURL: "https://github.com/acme/widget", ok: true}

	got := resolvePRBodyLinksAt(t.Context(), links, dir, "origin", "", paths, true)

	assert.Equal(t, change.PRBodyLinks{}, got)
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
