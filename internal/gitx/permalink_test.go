package gitx_test

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/gitx"
)

func TestGitHubBaseURL(t *testing.T) {
	t.Parallel()

	nonRepo := gitx.New(t.TempDir())
	base, ok := nonRepo.GitHubBaseURL("origin")
	assert.False(t, ok)
	assert.Empty(t, base)

	tests := []struct {
		name      string
		remoteURL string
		want      string
		wantOK    bool
	}{
		{
			name:      "ssh scp with .git",
			remoteURL: "git@github.com:kalverra/good-vibes.git",
			want:      "https://github.com/kalverra/good-vibes",
			wantOK:    true,
		},
		{
			name:      "ssh scp without .git",
			remoteURL: "git@github.com:kalverra/good-vibes",
			want:      "https://github.com/kalverra/good-vibes",
			wantOK:    true,
		},
		{
			name:      "ssh url with .git",
			remoteURL: "ssh://git@github.com/kalverra/good-vibes.git",
			want:      "https://github.com/kalverra/good-vibes",
			wantOK:    true,
		},
		{
			name:      "https with .git",
			remoteURL: "https://github.com/kalverra/good-vibes.git",
			want:      "https://github.com/kalverra/good-vibes",
			wantOK:    true,
		},
		{
			name:      "https without .git",
			remoteURL: "https://github.com/kalverra/good-vibes",
			want:      "https://github.com/kalverra/good-vibes",
			wantOK:    true,
		},
		{
			name:      "non-github gitlab",
			remoteURL: "git@gitlab.com:kalverra/good-vibes.git",
			wantOK:    false,
		},
		{
			name:      "non-github https",
			remoteURL: "https://bitbucket.org/kalverra/good-vibes.git",
			wantOK:    false,
		},
		{
			name:      "local path",
			remoteURL: "/tmp/bare-repo.git",
			wantOK:    false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := newRepo(t)
			git(t, dir, "remote", "add", "origin", tt.remoteURL)
			repo := gitx.New(dir)

			got, ok := repo.GitHubBaseURL("")
			assert.Equal(t, tt.wantOK, ok)
			assert.Equal(t, tt.want, got)

			git(t, dir, "remote", "add", "upstream", tt.remoteURL)
			got, ok = repo.GitHubBaseURL("upstream")
			assert.Equal(t, tt.wantOK, ok)
			assert.Equal(t, tt.want, got)
		})
	}

	t.Run("missing remote", func(t *testing.T) {
		t.Parallel()
		dir := newRepo(t)
		repo := gitx.New(dir)
		got, ok := repo.GitHubBaseURL("origin")
		assert.False(t, ok)
		assert.Empty(t, got)
	})
}

func TestLastCommitWithPath(t *testing.T) {
	t.Parallel()

	// Non-repo returns false without error.
	nonRepo := gitx.New(t.TempDir())
	sha, ok, err := nonRepo.LastCommitWithPath("HEAD", "docs/decisions/x.md")
	require.NoError(t, err)
	assert.False(t, ok)
	assert.Empty(t, sha)

	dir := newRepo(t)
	git(t, dir, "config", "user.email", "test@example.com")
	git(t, dir, "config", "user.name", "Test")
	repo := gitx.New(dir)

	// Unborn HEAD returns false without error.
	sha, ok, err = repo.LastCommitWithPath("HEAD", "changes/feat/proposal.md")
	require.NoError(t, err)
	assert.False(t, ok)
	assert.Empty(t, sha)

	// Commit 1: add proposal and design.
	write(t, filepath.Join(dir, "changes", "feat", "proposal.md"), "# Proposal v1\n")
	write(t, filepath.Join(dir, "changes", "feat", "design.md"), "# Design v1\n")
	commitAll(t, dir, "2026-01-01T00:00:00Z", "Propose and design feat")
	commit1, err := repo.Head()
	require.NoError(t, err)

	// Commit 2: modify proposal.
	write(t, filepath.Join(dir, "changes", "feat", "proposal.md"), "# Proposal v2\n")
	commitAll(t, dir, "2026-01-02T00:00:00Z", "Update proposal")
	commit2, err := repo.Head()
	require.NoError(t, err)

	// Commit 3: simulate `good-vibes done` — delete change dir and add ADR.
	git(t, dir, "rm", "-rf", "changes/feat")
	write(t, filepath.Join(dir, "docs", "decisions", "feat.md"), "# ADR\n")
	commitAll(t, dir, "2026-01-03T00:00:00Z", "Close feat")
	commit3, err := repo.Head()
	require.NoError(t, err)

	// Existing ADR resolves to HEAD.
	sha, ok, err = repo.LastCommitWithPath("HEAD", "docs/decisions/feat.md")
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, commit3, sha)

	// Deleted proposal resolves to commit2 (last modification before deletion).
	sha, ok, err = repo.LastCommitWithPath("HEAD", "changes/feat/proposal.md")
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, commit2, sha)

	// Deleted design resolves to commit1 (only commit that touched it).
	sha, ok, err = repo.LastCommitWithPath("HEAD", "changes/feat/design.md")
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, commit1, sha)

	// Never-committed file returns false without error.
	sha, ok, err = repo.LastCommitWithPath("HEAD", "changes/feat/never.md")
	require.NoError(t, err)
	assert.False(t, ok)
	assert.Empty(t, sha)
}
