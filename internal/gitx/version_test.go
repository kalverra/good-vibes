package gitx_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/gitx"
)

func TestRequireGitVersion(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		have    string
		wantErr bool
	}{
		{name: "older patch", have: "2.39.5", wantErr: true},
		{name: "older minor", have: "2.39", wantErr: true},
		{name: "minimum", have: "2.40.0"},
		{name: "minimum without patch", have: "2.40"},
		{name: "newer", have: "2.56.0"},
		{name: "vendor suffix", have: "2.43.0.windows.1"},
		{name: "git version output", have: "git version 2.40.1"},
		{name: "apple signoff", have: "git version 2.39.5 (Apple Git-154)", wantErr: true},
		{name: "unparseable", have: "dev", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := gitx.RequireGitVersion(tt.have)
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
		})
	}
}

func TestRequireGitVersionReportsOldGit(t *testing.T) {
	t.Parallel()
	err := gitx.RequireGitVersion("2.39.5")
	require.ErrorIs(t, err, gitx.ErrGitTooOld)
	assert.Contains(t, err.Error(), gitx.MinGitVersion)
}

func TestGitVersion(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)

	version, err := gitx.New(dir).GitVersion()
	require.NoError(t, err)
	assert.Regexp(t, `^\d+\.\d+\.\d+$`, version)
	assert.NoError(t, gitx.RequireGitVersion(version))
}

func TestCheckMergeTreeSupport(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)

	// The test host may run an old git. Either it supports merge-tree or the
	// check reports ErrGitTooOld; it must never fail another way.
	err := gitx.New(dir).CheckMergeTreeSupport()
	if err != nil {
		require.ErrorIs(t, err, gitx.ErrGitTooOld)
	}
}
