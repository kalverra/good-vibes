package change_test

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/change"
)

func TestLatestHandoffMissing(t *testing.T) {
	t.Parallel()
	store := change.NewStore(t.TempDir())
	c, err := store.Create("rate-limit-api", []byte(proposalText))
	require.NoError(t, err)

	handoff, err := c.LatestHandoff()
	require.NoError(t, err)
	assert.Nil(t, handoff)

	writeHandoff(t, c, "notes.md", "not a handoff")
	handoff, err = c.LatestHandoff()
	require.NoError(t, err)
	assert.Nil(t, handoff)
}

func TestLatestHandoffUsesPhaseNumber(t *testing.T) {
	t.Parallel()
	store := change.NewStore(t.TempDir())
	c, err := store.Create("rate-limit-api", []byte(proposalText))
	require.NoError(t, err)
	writeHandoff(t, c, "phase-1.md", "first")
	writeHandoff(t, c, "phase-10.md", "tenth")
	writeHandoff(t, c, "phase-2.md", "second")

	handoff, err := c.LatestHandoff()
	require.NoError(t, err)
	require.NotNil(t, handoff)
	assert.Equal(t, 10, handoff.Phase)
	assert.Equal(t, "phase-10.md", handoff.Name)
	assert.Equal(t, "tenth", handoff.Body)
	assert.Equal(t, filepath.Join(c.HandoffsDir(), "phase-10.md"), handoff.Path)
}

func TestHandoffSectionReturnsDone(t *testing.T) {
	t.Parallel()
	body := "# Phase 1: Storage\n\n## Done\n\nAdded storage.\n\n## Next\n\nKeep going.\n"

	done, ok := change.HandoffSection(body, "Done")
	require.True(t, ok)
	assert.Equal(t, "Added storage.", done)

	_, ok = change.HandoffSection(body, "Missing")
	assert.False(t, ok)

	empty, ok := change.HandoffSection("# Phase 1\n\n## Done\n\n## Next\n\nLater.\n", "Done")
	require.True(t, ok)
	assert.Empty(t, empty)
}

// writeHandoff writes one file into the change's handoff folder.
func writeHandoff(t *testing.T, c *change.Change, name, body string) {
	t.Helper()
	writeFile(t, filepath.Join(c.HandoffsDir(), name), body)
}
