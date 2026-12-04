// Command good-vibes runs the light change flow: propose, design, implement,
// and document.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime/debug"

	"charm.land/fang/v2"

	"github.com/kalverra/good-vibes/internal/cli"
)

// version is set by goreleaser at build time.
var version = "dev"

func main() {
	info, ok := debug.ReadBuildInfo()
	resolved := resolveVersion(version, info, ok)
	root := cli.New(cli.App{
		Version: resolved,
		// Only the binary reads the real environment. Library and test
		// callers that leave it nil never report to a Herdr terminal.
		Environ: os.Environ(),
		Stdout:  os.Stdout,
		Stderr:  os.Stderr,
	})
	err := fang.Execute(
		context.Background(),
		root,
		fang.WithVersion(resolved),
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

// resolveVersion picks the version to print. stamped is the ldflags value from
// GoReleaser, which wins whenever it is set. A build without one reads the
// module version Go stamped into its build info, then the VCS revision, then
// falls back to dev.
func resolveVersion(stamped string, info *debug.BuildInfo, ok bool) string {
	if stamped != "" && stamped != "dev" {
		return stamped
	}
	if !ok || info == nil {
		return "dev"
	}
	if info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	revision := ""
	modified := false
	for _, setting := range info.Settings {
		switch setting.Key {
		case "vcs.revision":
			revision = setting.Value
		case "vcs.modified":
			modified = setting.Value == "true"
		}
	}
	if revision == "" {
		return "dev"
	}
	if len(revision) > 12 {
		revision = revision[:12]
	}
	if modified {
		return "dev-" + revision + "-dirty"
	}
	return "dev-" + revision
}

// printError reports one failure. Findings and a refused batch `done` are
// already printed, so they exit quietly.
func printError(w io.Writer, _ fang.Styles, err error) {
	if errors.Is(err, cli.ErrFindings) || errors.Is(err, cli.ErrNothingClosed) {
		return
	}
	_, _ = fmt.Fprintf(w, "good-vibes: %v\n", err)
}
