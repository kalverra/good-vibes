// Command good-vibes runs the light change flow: propose, design, implement,
// and document.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"charm.land/fang/v2"

	"github.com/kalverra/good-vibes/internal/cli"
)

// version is set by goreleaser at build time.
var version = "dev"

func main() {
	root := cli.New(cli.App{
		Version: version,
		// Only the binary reads the real environment. Library and test
		// callers that leave it nil never report to a Herdr terminal.
		Environ: os.Environ(),
		Stdout:  os.Stdout,
		Stderr:  os.Stderr,
	})
	err := fang.Execute(
		context.Background(),
		root,
		fang.WithVersion(version),
		fang.WithErrorHandler(printError),
	)
	switch {
	case err == nil:
	case errors.Is(err, cli.ErrFindings):
		os.Exit(1)
	default:
		os.Exit(1)
	}
}

// printError reports one failure. Findings and a refused batch `done` are
// already printed, so they exit quietly.
func printError(w io.Writer, _ fang.Styles, err error) {
	if errors.Is(err, cli.ErrFindings) || errors.Is(err, cli.ErrNothingClosed) {
		return
	}
	_, _ = fmt.Fprintf(w, "good-vibes: %v\n", err)
}
