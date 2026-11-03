package cli

import (
	"bytes"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/herdr"
)

// askCommand builds a command that runs inside the app with a temp user config.
func askCommand(t *testing.T, answer func(string) (bool, error)) *command {
	t.Helper()
	out := &bytes.Buffer{}
	return &command{app: App{
		Version:    "0.1.0",
		Stdout:     out,
		Stderr:     out,
		Environ:    []string{"HC_TERMINAL_ID=t16"},
		UserConfig: filepath.Join(t.TempDir(), "config.toml"),
		Ask:        answer,
	}}
}

func TestOfferHerdrSetupEnablesTheAutoRunner(t *testing.T) {
	t.Setenv("HERDR_APP_HOME", t.TempDir())
	t.Setenv("PATH", t.TempDir())
	c := askCommand(t, func(string) (bool, error) { return true, nil })
	cfg := config.Config{
		Herdr:     config.HerdrConfig{App: config.HerdrAppAsk},
		Implement: config.ImplementConfig{Runner: config.RunnerAuto},
	}

	c.maybeOfferHerdrSetup(&cfg)

	assert.Equal(t, config.HerdrAppOn, cfg.Herdr.App)
	assert.Equal(t, config.RunnerHerdr, resolveRunner(cfg, c.app.Environ))
	state, err := herdr.State()
	require.NoError(t, err)
	assert.Equal(t, herdr.StateCurrent, state)
}

func TestOfferHerdrSetupKeepsAutoHeadlessOnNo(t *testing.T) {
	t.Setenv("HERDR_APP_HOME", t.TempDir())
	t.Setenv("PATH", t.TempDir())
	c := askCommand(t, func(string) (bool, error) { return false, nil })
	cfg := config.Config{
		Herdr:     config.HerdrConfig{App: config.HerdrAppAsk},
		Implement: config.ImplementConfig{Runner: config.RunnerAuto},
	}

	c.maybeOfferHerdrSetup(&cfg)

	assert.Equal(t, config.HerdrAppOff, cfg.Herdr.App)
	assert.Equal(t, config.RunnerHeadless, resolveRunner(cfg, c.app.Environ))
	state, err := herdr.State()
	require.NoError(t, err)
	assert.Equal(t, herdr.StateMissing, state)
}
