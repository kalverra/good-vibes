package cli

import (
	"io"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/orchestrate"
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

// AskLandForTest exposes askLand to the external test package.
func AskLandForTest(
	branch string,
	stdin io.Reader,
	stdout, stderr io.Writer,
) (string, error) {
	c := &command{app: App{Stdin: stdin, Stdout: stdout, Stderr: stderr}}
	return c.askLand(branch)
}
