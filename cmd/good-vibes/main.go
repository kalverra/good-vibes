// Command good-vibes runs the light change flow: propose, design, implement,
// and document.
package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/kalverra/good-vibes/internal/cli"
)

// version is set by goreleaser at build time.
var version = "dev"

func main() {
	root := cli.New(cli.App{
		Version: version,
		Stdout:  os.Stdout,
		Stderr:  os.Stderr,
	})
	err := root.Execute()
	switch {
	case err == nil:
	case errors.Is(err, cli.ErrFindings):
		os.Exit(1)
	default:
		fmt.Fprintf(os.Stderr, "good-vibes: %v\n", err)
		os.Exit(1)
	}
}
