package herdr

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInstallWritesMainLast(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "mods", ModName)
	var wrote []string
	write := func(name string, data []byte) error {
		wrote = append(wrote, filepath.Base(name))
		return os.WriteFile(name, data, 0o600)
	}

	require.NoError(t, installInto(dir, "0.1.0", false, write))

	assert.Equal(
		t,
		[]string{
			"actions.js", "document.js", "feed.js", "icon.svg", "mod.json",
			"panel.js", "spaces.js", mainFile, recordFile,
		},
		wrote,
	)
	record, ok, err := readRecord(dir)
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, "0.1.0", record.Version)
	assert.Len(t, record.Files, 8)
}
