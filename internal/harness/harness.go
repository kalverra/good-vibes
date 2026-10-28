// Package harness starts interactive agent sessions and hides how each
// harness takes its prompt.
package harness

import (
	"context"
	"errors"
	"fmt"
	"io"
)

// Request is one session request. Dir and Prompt are required. A nil stream
// leaves the harness attached to the terminal.
type Request struct {
	Dir    string
	Prompt string
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
}

// Result is how a session ended. ExitCode is zero for a clean exit.
type Result struct {
	ExitCode int
}

// Adapter starts sessions for one harness.
type Adapter interface {
	// Name is the configured name, for example "claude".
	Name() string
	// Run starts a session and blocks until it ends. A session that cannot
	// start returns an error; a non-zero exit is reported in Result.
	Run(ctx context.Context, req Request) (Result, error)
}

// ErrUnsupported reports a harness name this release does not know.
var ErrUnsupported = errors.New("unsupported harness")

// Lookup returns the adapter for a configured harness name.
func Lookup(name string) (Adapter, error) {
	switch name {
	case "claude":
		return claudeAdapter{}, nil
	default:
		return nil, fmt.Errorf("%w %q: supported harnesses are claude", ErrUnsupported, name)
	}
}
