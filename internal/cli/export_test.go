package cli

import (
	"context"
	"io"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/orchestrate"
	"github.com/kalverra/good-vibes/internal/publish"
	"github.com/kalverra/good-vibes/internal/ship"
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

// ShipRecipeForTest runs the ship recipe without the resync or landing replay,
// so a test can start from the state a base that moved after the last sync
// leaves behind.
func ShipRecipeForTest(
	dir string,
	cfg config.Config,
	run *orchestrate.Run,
	interactive bool,
	stdout, stderr io.Writer,
) error {
	c := &command{app: App{Stdout: stdout, Stderr: stderr}}
	outcome, err := c.shipRecipe(dir, cfg, run, interactive)
	if err == nil {
		c.renderShipOutcome(dir, cfg, run, outcome)
	}
	c.recordShip(dir, cfg, run, outcome)
	return err
}

// ShipScreenForTest exposes ship with an injected landing screen.
func ShipScreenForTest(
	dir string,
	cfg config.Config,
	run *orchestrate.Run,
	interactive bool,
	stdin io.Reader,
	stdout, stderr io.Writer,
	land func(context.Context, ship.ScreenOptions) (*ship.ScreenResult, error),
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
	land func(context.Context, ship.ScreenOptions) (*ship.ScreenResult, error),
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
