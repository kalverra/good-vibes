package docs_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/docs"
)

func TestRunArgvErrorTextIsUnchanged(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	_, err := docs.RunArgv(t.Context(), dir, []string{"sh", "-c", "echo out; echo bad >&2; exit 3"}, time.Second)
	require.Error(t, err)
	assert.Equal(t, "failed: exit status 3\nstderr:\nbad", err.Error())

	var argvErr *docs.ArgvError
	require.ErrorAs(t, err, &argvErr)
	assert.Equal(t, "failed: exit status 3", argvErr.Reason)
	assert.Equal(t, "bad", argvErr.Stderr)
	assert.True(t, argvErr.Started)
}

func TestRunArgvTimeoutTextIsUnchanged(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	_, err := docs.RunArgv(t.Context(), dir, []string{"sh", "-c", "sleep 5"}, 50*time.Millisecond)
	require.Error(t, err)
	assert.Equal(t, "timed out after 50ms", err.Error())

	var argvErr *docs.ArgvError
	require.ErrorAs(t, err, &argvErr)
	assert.True(t, argvErr.Started)
}

func TestRunArgvInputReachesStdin(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	out, err := docs.RunArgvInput(t.Context(), dir, []string{"cat"}, "line one\nline two\n", time.Second)

	require.NoError(t, err)
	assert.Equal(t, "line one\nline two\n", out)
}

func TestRunArgvInputReportsMissingBinary(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	_, err := docs.RunArgvInput(t.Context(), dir, []string{"good-vibes-no-such-binary"}, "", time.Second)

	require.Error(t, err)
	var argvErr *docs.ArgvError
	require.ErrorAs(t, err, &argvErr)
	assert.False(t, argvErr.Started, "a missing binary never starts")
	assert.Contains(t, argvErr.Reason, "failed:")
}
