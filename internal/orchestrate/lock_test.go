package orchestrate_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/orchestrate"
)

func TestLockRefusesSecondClaim(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t)

	first, err := store.Lock("rate-limit-api")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, first.Release()) })

	_, err = store.Lock("rate-limit-api")
	require.Error(t, err)
	require.ErrorIs(t, err, orchestrate.ErrLocked)
	assert.Contains(t, err.Error(), fmt.Sprintf("pid %d", os.Getpid()))
	assert.Contains(t, err.Error(), "rate-limit-api")
}

func TestLockReleaseLetsNextClaimIn(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t)

	first, err := store.Lock("rate-limit-api")
	require.NoError(t, err)
	require.NoError(t, first.Release())
	require.NoError(t, first.Release(), "release is idempotent")

	second, err := store.Lock("rate-limit-api")
	require.NoError(t, err, "lock root %s", store.Root)
	t.Cleanup(func() { require.NoError(t, second.Release()) })
}

func TestLockReusesLeftoverFile(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t)
	stale := `{"pid":999999,"host":"gone","started":"2020-01-01T00:00:00Z"}` + "\n"
	require.NoError(t, fsx.WriteFile(filepath.Join(store.Root, "rate-limit-api.lock"), []byte(stale)))

	lock, err := store.Lock("rate-limit-api")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, lock.Release()) })

	content, err := os.ReadFile(filepath.Join(store.Root, "rate-limit-api.lock"))
	require.NoError(t, err)
	assert.Contains(t, string(content), fmt.Sprintf(`"pid":%d`, os.Getpid()))
	assert.NotContains(t, string(content), "999999")
}

func TestLockRejectsUnsafeSlug(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t)

	_, err := store.Lock("../escape")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid run slug")
}
