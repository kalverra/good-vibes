package gitx_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/gitx"
)

func TestSignProbeFailsWithoutAKey(t *testing.T) {
	t.Parallel()
	dir := newCommittedRepo(t, "main")
	script := filepath.Join(t.TempDir(), "fake-gpg")
	require.NoError(t, os.WriteFile( //nolint:gosec // the fake signer must be executable
		script,
		[]byte("#!/bin/sh\necho 'no signing key' >&2\nexit 1\n"),
		0o700,
	))
	git(t, dir, "config", "gpg.program", script)

	err := gitx.New(dir).SignProbe(t.Context())

	require.Error(t, err)
	assert.Contains(t, err.Error(), "no signing key")
}

func TestUpstreamOf(t *testing.T) {
	t.Parallel()
	_, workDir := newBareRemote(t)
	repo := gitx.New(workDir)

	upstream, ok, err := repo.UpstreamOf("main")
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, "origin/main", upstream)

	local := newCommittedRepo(t, "main")
	upstream, ok, err = gitx.New(local).UpstreamOf("main")
	require.NoError(t, err)
	assert.False(t, ok)
	assert.Empty(t, upstream)
}
