package herdr_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/herdr"
)

const installRecord = ".gv-install.json"

// installRecordData is the JSON shape the install record has on disk.
type installRecordData struct {
	Version string            `json:"version"`
	Files   map[string]string `json:"files"`
}

func sum(data []byte) string {
	digest := sha256.Sum256(data)
	return hex.EncodeToString(digest[:])
}

func TestModDirUsesHerdrAppHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HERDR_APP_HOME", home)

	dir, err := herdr.ModDir()

	require.NoError(t, err)
	assert.Equal(t, filepath.Join(home, "mods", "good-vibes"), dir)
}

func TestInstallMakesStateCurrent(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HERDR_APP_HOME", home)

	state, err := herdr.State()
	require.NoError(t, err)
	assert.Equal(t, herdr.StateMissing, state)

	require.NoError(t, herdr.Install("0.1.0", false))

	state, err = herdr.State()
	require.NoError(t, err)
	assert.Equal(t, herdr.StateCurrent, state)

	dir := filepath.Join(home, "mods", "good-vibes")
	for _, name := range []string{"main.js", "mod.json", installRecord} {
		assert.FileExists(t, filepath.Join(dir, name))
	}
	data, err := os.ReadFile(filepath.Join(dir, installRecord)) //nolint:gosec // temp folder
	require.NoError(t, err)
	var record installRecordData
	require.NoError(t, json.Unmarshal(data, &record))
	assert.Equal(t, "0.1.0", record.Version)
	assert.Len(t, record.Files, 8)
}

func TestInstallRefreshesOutdatedMod(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HERDR_APP_HOME", home)
	require.NoError(t, herdr.Install("0.1.0", false))
	dir := filepath.Join(home, "mods", "good-vibes")

	// Make the folder look like an older, unedited install: change a file and
	// keep a record that matches it but not this binary.
	oldMain := []byte("// an older panel\n")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "main.js"), oldMain, 0o600))
	recordPath := filepath.Join(dir, installRecord)
	data, err := os.ReadFile(recordPath) //nolint:gosec // temp folder
	require.NoError(t, err)
	var record installRecordData
	require.NoError(t, json.Unmarshal(data, &record))
	record.Version = "0.0.1"
	record.Files["main.js"] = sum(oldMain)
	data, err = json.Marshal(record)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(recordPath, data, 0o600))

	state, err := herdr.State()
	require.NoError(t, err)
	assert.Equal(t, herdr.StateOutdated, state)

	require.NoError(t, herdr.Install("0.1.0", false))

	state, err = herdr.State()
	require.NoError(t, err)
	assert.Equal(t, herdr.StateCurrent, state)
}

func TestInstallRefusesEditedMod(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HERDR_APP_HOME", home)
	require.NoError(t, herdr.Install("0.1.0", false))
	dir := filepath.Join(home, "mods", "good-vibes")
	mainPath := filepath.Join(dir, "main.js")
	require.NoError(t, os.WriteFile(mainPath, []byte("// hand edit\n"), 0o600))

	state, err := herdr.State()
	require.NoError(t, err)
	assert.Equal(t, herdr.StateEdited, state)

	err = herdr.Install("0.1.0", false)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "edited")
	assert.Contains(t, err.Error(), "--force")

	require.NoError(t, herdr.Install("0.1.0", true))
	state, err = herdr.State()
	require.NoError(t, err)
	assert.Equal(t, herdr.StateCurrent, state)
}

func TestInstallRefusesForeignFolder(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HERDR_APP_HOME", home)
	dir := filepath.Join(home, "mods", "good-vibes")
	require.NoError(t, os.MkdirAll(dir, 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "main.js"), []byte("// theirs\n"), 0o600))
	extraPath := filepath.Join(dir, "notes.js")
	require.NoError(t, os.WriteFile(extraPath, []byte("// not ours\n"), 0o600))

	state, err := herdr.State()
	require.NoError(t, err)
	assert.Equal(t, herdr.StateEdited, state)

	err = herdr.Install("0.1.0", false)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "edited")

	require.NoError(t, herdr.Install("0.1.0", true))
	assert.NoFileExists(t, extraPath)
	state, err = herdr.State()
	require.NoError(t, err)
	assert.Equal(t, herdr.StateCurrent, state)
}

func TestGeneratedFilesDoNotMakeModEdited(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HERDR_APP_HOME", home)
	require.NoError(t, herdr.Install("0.1.0", false))
	dir := filepath.Join(home, "mods", "good-vibes")
	for _, name := range []string{".DS_Store", "gpui-kit.d.ts", "herdr.d.ts", "jsconfig.json"} {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte("// generated\n"), 0o600))
	}

	state, err := herdr.State()

	require.NoError(t, err)
	assert.Equal(t, herdr.StateCurrent, state)
}

func TestInstallRemovesObsoleteFiles(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HERDR_APP_HOME", home)
	require.NoError(t, herdr.Install("0.1.0", false))
	dir := filepath.Join(home, "mods", "good-vibes")

	// Make the folder look like an older install that shipped one more file.
	obsolete := []byte("// removed in a later version\n")
	obsoletePath := filepath.Join(dir, "obsolete.js")
	require.NoError(t, os.WriteFile(obsoletePath, obsolete, 0o600))
	recordPath := filepath.Join(dir, installRecord)
	data, err := os.ReadFile(recordPath) //nolint:gosec // temp folder
	require.NoError(t, err)
	var record installRecordData
	require.NoError(t, json.Unmarshal(data, &record))
	record.Files["obsolete.js"] = sum(obsolete)
	data, err = json.Marshal(record)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(recordPath, data, 0o600))

	state, err := herdr.State()
	require.NoError(t, err)
	assert.Equal(t, herdr.StateOutdated, state)

	require.NoError(t, herdr.Install("0.1.0", false))

	assert.NoFileExists(t, obsoletePath)
	state, err = herdr.State()
	require.NoError(t, err)
	assert.Equal(t, herdr.StateCurrent, state)
}

func TestRemoveDeletesCurrentMod(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HERDR_APP_HOME", home)
	require.NoError(t, herdr.Install("0.1.0", false))

	require.NoError(t, herdr.Remove(false))

	state, err := herdr.State()
	require.NoError(t, err)
	assert.Equal(t, herdr.StateMissing, state)
}

func TestRemoveRefusesEditedMod(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HERDR_APP_HOME", home)
	require.NoError(t, herdr.Install("0.1.0", false))
	dir := filepath.Join(home, "mods", "good-vibes")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "main.js"), []byte("// hand edit\n"), 0o600))

	err := herdr.Remove(false)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "edited")
	assert.DirExists(t, dir)

	require.NoError(t, herdr.Remove(true))
	assert.NoDirExists(t, dir)
}

func TestRemoveMissingModIsNoop(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HERDR_APP_HOME", home)

	require.NoError(t, herdr.Remove(false))
}

func TestCheckEmbeddedMod(t *testing.T) {
	if os.Getenv("GOOD_VIBES_HERDR_CHECK") != "1" {
		t.Skip("skipping the herdr-app mod check; the `mod` verify check runs it when the mod changes")
	}
	if _, err := exec.LookPath("herdr-app"); err != nil {
		t.Skip("herdr-app is not on PATH")
	}
	home := t.TempDir()
	t.Setenv("HERDR_APP_HOME", home)
	require.NoError(t, herdr.Install("0.1.0", false))

	note, err := herdr.Check()

	// The check opens a hidden window through the app's GUI checker. A
	// headless or busy session can fail to start that checker, which says
	// nothing about the mod, so skip instead of reporting a mod error.
	if err != nil && strings.Contains(err.Error(), "isolated checker failed") {
		t.Skipf("herdr-app checker is unavailable: %v", err)
	}
	require.NoError(t, err)
	assert.Contains(t, note, "checked")
}
