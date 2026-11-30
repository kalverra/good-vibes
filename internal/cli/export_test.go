package cli

import (
	"io"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/orchestrate"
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
	return c.shipRun(dir, cfg, run, interactive)
}
