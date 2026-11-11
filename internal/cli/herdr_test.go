package cli_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/herdr"
)

// withoutHerdrApp hides herdr-app so setup skips its optional mod check. The
// check opens a hidden window through the app's GUI checker, which test runs
// do not have.
func withoutHerdrApp(t *testing.T) {
	t.Helper()
	t.Setenv("PATH", t.TempDir())
}

func TestHerdrSetupInstallsModAndTurnsItOn(t *testing.T) {
	h := newHarness(t)
	home := t.TempDir()
	t.Setenv("HERDR_APP_HOME", home)
	withoutHerdrApp(t)
	modDir := filepath.Join(home, "mods", "good-vibes")

	out := h.mustRun("herdr", "setup")

	assert.Contains(t, out, "installed  "+modDir)
	assert.FileExists(t, filepath.Join(modDir, "main.js"))
	assert.FileExists(t, filepath.Join(modDir, "mod.json"))
	state, err := herdr.State()
	require.NoError(t, err)
	assert.Equal(t, herdr.StateCurrent, state)

	programs, err := os.ReadFile(filepath.Join(home, "programs.json")) //nolint:gosec // temp folder
	require.NoError(t, err)
	assert.Contains(t, string(programs), `"good-vibes"`)
	assert.Contains(t, string(programs), `"icon": "mods/good-vibes/icon.svg"`)

	userConfig, err := os.ReadFile(h.path("no-user-config.toml"))
	require.NoError(t, err)
	assert.Contains(t, string(userConfig), `app = "on"`)
}

func TestHerdrSetupWarnsAboutInvalidProgramsFile(t *testing.T) {
	h := newHarness(t)
	home := t.TempDir()
	t.Setenv("HERDR_APP_HOME", home)
	withoutHerdrApp(t)
	programsPath := filepath.Join(home, "programs.json")
	original := []byte("{ not json")
	require.NoError(t, os.WriteFile(programsPath, original, 0o600))

	out := h.mustRun("herdr", "setup")

	assert.Contains(t, out, "programs.json")
	assert.Contains(t, out, "not valid JSON")
	state, err := herdr.State()
	require.NoError(t, err)
	assert.Equal(t, herdr.StateCurrent, state)
	data, err := os.ReadFile(programsPath) //nolint:gosec // temp folder
	require.NoError(t, err)
	assert.Equal(t, original, data)
}

func TestHerdrSetupRefusesEditedMod(t *testing.T) {
	h := newHarness(t)
	home := t.TempDir()
	t.Setenv("HERDR_APP_HOME", home)
	withoutHerdrApp(t)
	modDir := filepath.Join(home, "mods", "good-vibes")
	h.mustRun("herdr", "setup")
	mainPath := filepath.Join(modDir, "main.js")
	require.NoError(t, os.WriteFile(mainPath, []byte("// hand edit\n"), 0o600))

	err := h.run("herdr", "setup")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "edited")

	out := h.mustRun("herdr", "setup", "--force")
	assert.Contains(t, out, "installed  "+modDir)
}

func TestHerdrRemoveDeletesModAndTurnsItOff(t *testing.T) {
	h := newHarness(t)
	home := t.TempDir()
	t.Setenv("HERDR_APP_HOME", home)
	withoutHerdrApp(t)
	modDir := filepath.Join(home, "mods", "good-vibes")
	h.mustRun("herdr", "setup")

	out := h.mustRun("herdr", "remove")

	assert.Contains(t, out, "removed  "+modDir)
	assert.NoDirExists(t, modDir)
	programs, err := os.ReadFile(filepath.Join(home, "programs.json")) //nolint:gosec // temp folder
	require.NoError(t, err)
	assert.NotContains(t, string(programs), `"good-vibes"`)
	userConfig, err := os.ReadFile(h.path("no-user-config.toml"))
	require.NoError(t, err)
	assert.Contains(t, string(userConfig), `app = "off"`)
}

func TestHerdrRemoveWhenMissing(t *testing.T) {
	h := newHarness(t)
	home := t.TempDir()
	t.Setenv("HERDR_APP_HOME", home)

	out := h.mustRun("herdr", "remove")

	assert.Contains(t, out, "not installed")
	userConfig, err := os.ReadFile(h.path("no-user-config.toml"))
	require.NoError(t, err)
	assert.Contains(t, string(userConfig), `app = "off"`)
}

func TestHerdrRemoveRefusesEditedMod(t *testing.T) {
	h := newHarness(t)
	home := t.TempDir()
	t.Setenv("HERDR_APP_HOME", home)
	withoutHerdrApp(t)
	modDir := filepath.Join(home, "mods", "good-vibes")
	h.mustRun("herdr", "setup")
	mainPath := filepath.Join(modDir, "main.js")
	require.NoError(t, os.WriteFile(mainPath, []byte("// hand edit\n"), 0o600))

	err := h.run("herdr", "remove")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "edited")
	assert.FileExists(t, mainPath)

	h.mustRun("herdr", "remove", "--force")
	assert.NoDirExists(t, modDir)
}

// inApp marks the test as running inside the Herdr desktop app.
func inApp(h *harness) {
	h.env = []string{"HC_TERMINAL_ID=t16"}
}

// userApp writes herdr.app into the harness user config.
func userApp(t *testing.T, h *harness, value string) {
	t.Helper()
	require.NoError(t, os.WriteFile(
		h.path("no-user-config.toml"),
		[]byte("[herdr]\napp = \""+value+"\"\n"),
		0o600,
	))
}

// userAppValue reads herdr.app back, or reports an empty value when the file
// does not exist.
func userAppValue(t *testing.T, h *harness) string {
	t.Helper()
	data, err := os.ReadFile(h.path("no-user-config.toml"))
	if err != nil {
		require.ErrorIs(t, err, os.ErrNotExist)
		return ""
	}
	text := string(data)
	switch {
	case containsLine(text, `app = "on"`):
		return "on"
	case containsLine(text, `app = "off"`):
		return "off"
	case containsLine(text, `app = "ask"`):
		return "ask"
	}
	return ""
}

// containsLine reports whether text holds a line equal to line.
func containsLine(text, line string) bool {
	return slices.Contains(strings.Split(text, "\n"), line)
}

// oldMod makes the installed mod look like an older, unedited copy: change a
// file and write a record that matches every file on disk but not this binary.
func oldMod(t *testing.T, home string) {
	t.Helper()
	require.NoError(t, herdr.Install("0.0.1", false))
	dir := filepath.Join(home, "mods", "good-vibes")
	oldMain := []byte("// an older panel\n")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "main.js"), oldMain, 0o600))
	files := map[string]string{}
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	for _, entry := range entries {
		if entry.IsDir() || entry.Name() == ".gv-install.json" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, entry.Name())) //nolint:gosec // temp folder
		require.NoError(t, err)
		files[entry.Name()] = hashOf(data)
	}
	record := struct {
		Version string            `json:"version"`
		Files   map[string]string `json:"files"`
	}{
		Version: "0.0.1",
		Files:   files,
	}
	data, err := json.Marshal(record)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".gv-install.json"), data, 0o600))
}

// hashOf returns a SHA-256 hex digest of data.
func hashOf(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func TestImplementAsksForHerdrSetupAndRemembersYes(t *testing.T) {
	h := newHarness(t)
	home := t.TempDir()
	t.Setenv("HERDR_APP_HOME", home)
	t.Setenv("PATH", t.TempDir())
	h.mustRun("init")
	h.designedChange()
	fake := &fakeAdapter{}
	h.adapter = fake
	inApp(h)
	var asked string
	h.ask = func(question string) (bool, error) {
		asked = question
		return true, nil
	}

	out := h.mustRun("implement", "rate-limit-api", "--no-pick")

	assert.Contains(t, asked, "Set up good-vibes for the Herdr app?")
	assert.Contains(t, out, "installed  "+filepath.Join(home, "mods", "good-vibes"))
	state, err := herdr.State()
	require.NoError(t, err)
	assert.Equal(t, herdr.StateCurrent, state)
	assert.Equal(t, "on", userAppValue(t, h))
	assert.Contains(t, fake.req.Prompt, "Add the rate_limits table", "the run must still start")
}

func TestImplementAsksForHerdrSetupAndRemembersNo(t *testing.T) {
	h := newHarness(t)
	home := t.TempDir()
	t.Setenv("HERDR_APP_HOME", home)
	t.Setenv("PATH", t.TempDir())
	h.mustRun("init")
	h.designedChange()
	fake := &fakeAdapter{}
	h.adapter = fake
	inApp(h)
	h.ask = func(string) (bool, error) { return false, nil }

	h.mustRun("implement", "rate-limit-api", "--no-pick")

	state, err := herdr.State()
	require.NoError(t, err)
	assert.Equal(t, herdr.StateMissing, state)
	assert.Equal(t, "off", userAppValue(t, h))
	assert.Contains(t, fake.req.Prompt, "Add the rate_limits table", "the run must still start")
}

func TestImplementPrintsHerdrSetupWhenNotInteractive(t *testing.T) {
	h := newHarness(t)
	home := t.TempDir()
	t.Setenv("HERDR_APP_HOME", home)
	t.Setenv("PATH", t.TempDir())
	h.mustRun("init")
	h.designedChange()
	h.adapter = &fakeAdapter{}
	inApp(h)

	out := h.mustRun("implement", "rate-limit-api", "--no-pick")

	assert.Contains(t, out, "good-vibes herdr setup")
	state, err := herdr.State()
	require.NoError(t, err)
	assert.Equal(t, herdr.StateMissing, state)
	assert.Empty(t, userAppValue(t, h), "the offer must not record an answer")
}

func TestImplementRefreshesOutdatedHerdrModWhenOn(t *testing.T) {
	h := newHarness(t)
	home := t.TempDir()
	t.Setenv("HERDR_APP_HOME", home)
	t.Setenv("PATH", t.TempDir())
	h.mustRun("init")
	h.designedChange()
	h.adapter = &fakeAdapter{}
	inApp(h)
	userApp(t, h, "on")
	oldMod(t, home)
	h.ask = func(string) (bool, error) {
		t.Fatal("herdr.app = on must refresh without asking")
		return false, nil
	}

	out := h.mustRun("implement", "rate-limit-api", "--no-pick")

	assert.Contains(t, out, "refreshed  "+filepath.Join(home, "mods", "good-vibes"))
	state, err := herdr.State()
	require.NoError(t, err)
	assert.Equal(t, herdr.StateCurrent, state)
}

func TestImplementWarnsAboutEditedHerdrModWhenOn(t *testing.T) {
	h := newHarness(t)
	home := t.TempDir()
	t.Setenv("HERDR_APP_HOME", home)
	t.Setenv("PATH", t.TempDir())
	h.mustRun("init")
	h.designedChange()
	fake := &fakeAdapter{}
	h.adapter = fake
	inApp(h)
	userApp(t, h, "on")
	require.NoError(t, herdr.Install("0.1.0", false))
	mainPath := filepath.Join(home, "mods", "good-vibes", "main.js")
	require.NoError(t, os.WriteFile(mainPath, []byte("// hand edit\n"), 0o600))
	h.ask = func(string) (bool, error) {
		t.Fatal("herdr.app = on must not ask")
		return false, nil
	}

	out := h.mustRun("implement", "rate-limit-api", "--no-pick")

	assert.Contains(t, out, "edited")
	state, err := herdr.State()
	require.NoError(t, err)
	assert.Equal(t, herdr.StateEdited, state)
	assert.Contains(t, fake.req.Prompt, "Add the rate_limits table", "the run must still start")
}

func TestImplementDoesNotOfferHerdrSetupWhenOff(t *testing.T) {
	h := newHarness(t)
	home := t.TempDir()
	t.Setenv("HERDR_APP_HOME", home)
	t.Setenv("PATH", t.TempDir())
	h.mustRun("init")
	h.designedChange()
	h.adapter = &fakeAdapter{}
	inApp(h)
	userApp(t, h, "off")
	h.ask = func(string) (bool, error) {
		t.Fatal("herdr.app = off must never ask")
		return false, nil
	}

	out := h.mustRun("implement", "rate-limit-api", "--no-pick")

	assert.NotContains(t, out, "Herdr app?")
	state, err := herdr.State()
	require.NoError(t, err)
	assert.Equal(t, herdr.StateMissing, state)
	assert.Equal(t, "off", userAppValue(t, h))
}

func TestImplementSkipsHerdrSetupOutsideTheApp(t *testing.T) {
	h := newHarness(t)
	home := t.TempDir()
	t.Setenv("HERDR_APP_HOME", home)
	t.Setenv("PATH", t.TempDir())
	h.mustRun("init")
	h.designedChange()
	h.adapter = &fakeAdapter{}
	h.ask = func(string) (bool, error) {
		t.Fatal("the offer only appears inside the Herdr app")
		return false, nil
	}

	out := h.mustRun("implement", "rate-limit-api", "--no-pick")

	assert.NotContains(t, out, "Herdr app?")
	state, err := herdr.State()
	require.NoError(t, err)
	assert.Equal(t, herdr.StateMissing, state)
}

func TestImplementPlainRunInsideAppPointsAtPanel(t *testing.T) {
	h := newHarness(t)
	home := t.TempDir()
	t.Setenv("HERDR_APP_HOME", home)
	h.mustRun("init")
	h.designedChange()
	h.adapter = &fakeAdapter{}
	inApp(h)
	userApp(t, h, "on")
	require.NoError(t, herdr.Install("0.1.0", false))

	err := h.run("implement", "rate-limit-api", "--style", "orchestrated", "--no-pick", "--ui", "plain")

	require.Error(t, err, "the temp project is not a git repository")
	assert.Contains(t, h.out.String(), "Agents and checks are in the run's worktree space.")
}

func TestImplementPlainRunOutsideAppOmitsPanelPointer(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()
	h.adapter = &fakeAdapter{}

	err := h.run("implement", "rate-limit-api", "--style", "orchestrated", "--no-pick", "--ui", "plain")

	require.Error(t, err, "the temp project is not a git repository")
	assert.NotContains(t, h.out.String(), "Agents and checks are in the run's worktree space.")
}
