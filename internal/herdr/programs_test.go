package herdr_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/herdr"
)

// programsFile is the part of programs.json these tests read.
type programsFile struct {
	Programs map[string]programsEntry `json:"programs"`
	Shells   []string                 `json:"shells"`
}

type programsEntry struct {
	Name  string   `json:"name"`
	Icon  string   `json:"icon"`
	Tint  bool     `json:"tint"`
	Match []string `json:"match"`
}

func readProgramsFile(t *testing.T, home string) programsFile {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(home, "programs.json")) //nolint:gosec // temp folder
	require.NoError(t, err)
	var file programsFile
	require.NoError(t, json.Unmarshal(data, &file))
	return file
}

func TestMergeProgramsCreatesFile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HERDR_APP_HOME", home)

	warning, err := herdr.MergePrograms()

	require.NoError(t, err)
	assert.Empty(t, warning)
	file := readProgramsFile(t, home)
	assert.Equal(t, programsEntry{
		Name:  "good-vibes",
		Icon:  "mods/good-vibes/icon.svg",
		Tint:  true,
		Match: []string{"good-vibes"},
	}, file.Programs["good-vibes"])
}

func TestMergeProgramsKeepsOtherEntries(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HERDR_APP_HOME", home)
	path := filepath.Join(home, "programs.json")
	original := `{
  "programs": {
    "lazygit": { "name": "Git", "tile": "#f05032" },
    "good-vibes": { "name": "stale", "icon": "old.svg" }
  },
  "shells": ["xonsh"]
}`
	require.NoError(t, os.WriteFile(path, []byte(original), 0o600))

	warning, err := herdr.MergePrograms()

	require.NoError(t, err)
	assert.Empty(t, warning)
	file := readProgramsFile(t, home)
	assert.Equal(t, []string{"xonsh"}, file.Shells)
	assert.JSONEq(t, `{"name":"Git","tile":"#f05032"}`, rawEntry(t, path, "lazygit"))
	assert.Equal(t, "good-vibes", file.Programs["good-vibes"].Name)
	assert.Equal(t, "mods/good-vibes/icon.svg", file.Programs["good-vibes"].Icon)
}

func TestMergeProgramsSkipsInvalidJSON(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HERDR_APP_HOME", home)
	path := filepath.Join(home, "programs.json")
	original := []byte("{ not json")
	require.NoError(t, os.WriteFile(path, original, 0o600))

	warning, err := herdr.MergePrograms()

	require.NoError(t, err)
	assert.Contains(t, warning, "not valid JSON")
	assert.Contains(t, warning, path)
	data, err := os.ReadFile(path) //nolint:gosec // temp folder
	require.NoError(t, err)
	assert.Equal(t, original, data)
}

func TestMergeProgramsSkipsUnexpectedShape(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HERDR_APP_HOME", home)
	path := filepath.Join(home, "programs.json")
	original := []byte(`{"programs": ["not", "a", "table"]}`)
	require.NoError(t, os.WriteFile(path, original, 0o600))

	warning, err := herdr.MergePrograms()

	require.NoError(t, err)
	assert.Contains(t, warning, "unexpected programs value")
	data, err := os.ReadFile(path) //nolint:gosec // temp folder
	require.NoError(t, err)
	assert.Equal(t, original, data)
}

func TestRemoveProgramsDeletesOnlyEntry(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HERDR_APP_HOME", home)
	path := filepath.Join(home, "programs.json")
	original := `{
  "programs": {
    "lazygit": { "name": "Git" },
    "good-vibes": { "name": "good-vibes" }
  },
  "shells": ["xonsh"]
}`
	require.NoError(t, os.WriteFile(path, []byte(original), 0o600))

	warning, err := herdr.RemovePrograms()

	require.NoError(t, err)
	assert.Empty(t, warning)
	file := readProgramsFile(t, home)
	assert.NotContains(t, file.Programs, "good-vibes")
	assert.Contains(t, file.Programs, "lazygit")
	assert.Equal(t, []string{"xonsh"}, file.Shells)
}

func TestRemoveProgramsMissingIsNoop(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HERDR_APP_HOME", home)

	warning, err := herdr.RemovePrograms()

	require.NoError(t, err)
	assert.Empty(t, warning)
	_, err = os.Stat(filepath.Join(home, "programs.json"))
	assert.ErrorIs(t, err, os.ErrNotExist)
}

func TestRemoveProgramsSkipsInvalidJSON(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HERDR_APP_HOME", home)
	path := filepath.Join(home, "programs.json")
	original := []byte("{ not json")
	require.NoError(t, os.WriteFile(path, original, 0o600))

	warning, err := herdr.RemovePrograms()

	require.NoError(t, err)
	assert.Contains(t, warning, "not valid JSON")
	data, err := os.ReadFile(path) //nolint:gosec // temp folder
	require.NoError(t, err)
	assert.Equal(t, original, data)
}

// rawEntry returns one programs entry as JSON text for a structural compare.
func rawEntry(t *testing.T, path, name string) string {
	t.Helper()
	data, err := os.ReadFile(path) //nolint:gosec // temp folder
	require.NoError(t, err)
	var doc struct {
		Programs map[string]json.RawMessage `json:"programs"`
	}
	require.NoError(t, json.Unmarshal(data, &doc))
	return string(doc.Programs[name])
}
