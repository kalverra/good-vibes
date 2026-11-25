package cli

import (
	"context"
	"io"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/orchestrate"
	"github.com/kalverra/good-vibes/internal/publish"
	"github.com/kalverra/good-vibes/internal/tui"
)

// ShipForTest exposes ship to the external test package.
func ShipForTest(
	dir string,
	cfg config.Config,
	run *orchestrate.Run,
	interactive bool,
	stdin io.Reader,
	stdout, stderr io.Writer,
) error {
	c := &command{app: App{Stdin: stdin, Stdout: stdout, Stderr: stderr}}
	return c.ship(dir, cfg, run, interactive)
}

// ShipScreenForTest exposes ship with an injected landing screen.
func ShipScreenForTest(
	dir string,
	cfg config.Config,
	run *orchestrate.Run,
	interactive bool,
	stdin io.Reader,
	stdout, stderr io.Writer,
	land func(context.Context, tui.LandOptions) (*tui.LandResult, error),
) error {
	c := &command{app: App{Stdin: stdin, Stdout: stdout, Stderr: stderr, Land: land}}
	return c.ship(dir, cfg, run, interactive)
}

// ShipWithPublishForTest exposes ship with an injected publish provider and
// optional landing screen.
func ShipWithPublishForTest(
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
	return c.ship(dir, cfg, run, interactive)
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
