package cli

import (
	"context"
	"io"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/orchestrate"
	"github.com/kalverra/good-vibes/internal/publish"
	"github.com/kalverra/good-vibes/internal/tui"
)

// LandForTest exposes applyLand to the external test package.
func LandForTest(
	dir string,
	cfg config.Config,
	run *orchestrate.Run,
	interactive bool,
	stdin io.Reader,
	stdout, stderr io.Writer,
) error {
	c := &command{app: App{Stdin: stdin, Stdout: stdout, Stderr: stderr}}
	return c.applyLand(dir, cfg, run, interactive)
}

// LandScreenForTest exposes applyLand with an injected landing screen.
func LandScreenForTest(
	dir string,
	cfg config.Config,
	run *orchestrate.Run,
	interactive bool,
	stdin io.Reader,
	stdout, stderr io.Writer,
	land func(context.Context, tui.LandOptions) (*tui.LandResult, error),
) error {
	c := &command{app: App{Stdin: stdin, Stdout: stdout, Stderr: stderr, Land: land}}
	return c.applyLand(dir, cfg, run, interactive)
}

// LandWithPublishForTest exposes applyLand with an injected publish provider
// and optional landing screen.
func LandWithPublishForTest(
	dir string,
	cfg config.Config,
	run *orchestrate.Run,
	interactive bool,
	stdin io.Reader,
	stdout, stderr io.Writer,
	provider func(config.PublishConfig) (publish.Provider, error),
	land func(context.Context, tui.LandOptions) (*tui.LandResult, error),
) error {
	c := &command{app: App{
		Stdin:           stdin,
		Stdout:          stdout,
		Stderr:          stderr,
		PublishProvider: provider,
		Land:            land,
	}}
	return c.applyLand(dir, cfg, run, interactive)
}

// AskLandForTest exposes askLand to the external test package.
func AskLandForTest(
	branch string,
	stdin io.Reader,
	stdout, stderr io.Writer,
) (string, error) {
	c := &command{app: App{Stdin: stdin, Stdout: stdout, Stderr: stderr}}
	return c.askLand(branch)
}

// CloseHintForTest exposes closeHint to the external test package.
func CloseHintForTest(dir, slug string) string {
	return closeHint(dir, slug)
}
