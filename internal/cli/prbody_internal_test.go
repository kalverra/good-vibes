package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/fsx"
)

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

func TestResolvePRBodyLinksAt_GHFallback(t *testing.T) {
	t.Parallel()

	dir, changeSHA, adrSHA := setupPRLinkRepo(t, "https://example.com/acme/widget.git")
	paths := change.RecordPaths{
		Proposal: "changes/feat/proposal.md",
		Design:   "changes/feat/design.md",
		ADR:      "docs/decisions/feat.md",
	}

	called := false
	links := resolvePRBodyLinksAt(dir, "origin", "", paths, prLinkOptions{
		requireAbsolute: true,
		ghRepoURL: func(gotDir string) (string, bool) {
			called = true
			assert.Equal(t, dir, gotDir)
			return "https://github.com/acme/widget", true
		},
	})

	assert.True(t, called)
	assert.Equal(t, "https://github.com/acme/widget/blob/"+changeSHA+"/changes/feat/proposal.md", links.Proposal)
	assert.Equal(t, "https://github.com/acme/widget/blob/"+changeSHA+"/changes/feat/design.md", links.Design)
	assert.Equal(t, "https://github.com/acme/widget/blob/"+adrSHA+"/docs/decisions/feat.md", links.ADR)
}

func TestResolvePRBodyLinksAt_RequireAbsoluteOmitsRelative(t *testing.T) {
	t.Parallel()

	dir, _, _ := setupPRLinkRepo(t, "https://example.com/acme/widget.git")
	paths := change.RecordPaths{
		Proposal: "changes/feat/proposal.md",
		Design:   "changes/feat/design.md",
		ADR:      "docs/decisions/feat.md",
	}
	noGH := func(string) (string, bool) { return "", false }

	offline := resolvePRBodyLinksAt(dir, "origin", "", paths, prLinkOptions{
		requireAbsolute: false,
		ghRepoURL:       noGH,
	})
	assert.Empty(t, offline.Proposal)
	assert.Empty(t, offline.Design)
	assert.Equal(t, "docs/decisions/feat.md", offline.ADR)

	publishLinks := resolvePRBodyLinksAt(dir, "origin", "", paths, prLinkOptions{
		requireAbsolute: true,
		ghRepoURL:       noGH,
	})
	assert.Empty(t, publishLinks.Proposal)
	assert.Empty(t, publishLinks.Design)
	assert.Empty(t, publishLinks.ADR)
}

func TestResolvePRBodyLinksAt_GitHubRemoteSkipsGHFallback(t *testing.T) {
	t.Parallel()

	dir, changeSHA, adrSHA := setupPRLinkRepo(t, "https://github.com/acme/widget.git")
	paths := change.RecordPaths{
		Proposal: "changes/feat/proposal.md",
		Design:   "changes/feat/design.md",
		ADR:      "docs/decisions/feat.md",
	}

	links := resolvePRBodyLinksAt(dir, "origin", "", paths, prLinkOptions{
		requireAbsolute: true,
		ghRepoURL: func(string) (string, bool) {
			t.Fatal("ghRepoURL should not be called when git remote resolves")
			return "", false
		},
	})

	assert.Equal(t, "https://github.com/acme/widget/blob/"+changeSHA+"/changes/feat/proposal.md", links.Proposal)
	assert.Equal(t, "https://github.com/acme/widget/blob/"+changeSHA+"/changes/feat/design.md", links.Design)
	assert.Equal(t, "https://github.com/acme/widget/blob/"+adrSHA+"/docs/decisions/feat.md", links.ADR)
}
