// Package harness starts agent sessions and hides how each harness takes its
// prompt, model, permissions, and session id.
package harness

import (
	"context"
	"errors"
	"fmt"
	"io"
)

// Mode says whether the user watches the session or the caller waits for a
// turn to finish. The zero value leaves the terminal attached.
type Mode int

const (
	// Interactive attaches the terminal so a person can watch and step in.
	Interactive Mode = iota
	// Batch runs one turn without a terminal and exits when it ends.
	Batch
)

// String renders the mode as config and prompts spell it.
func (m Mode) String() string {
	if m == Batch {
		return "batch"
	}
	return "interactive"
}

// Permissions is what a role may do with files and shell commands. The zero
// value is the worker default: edits and shell, with the harness's own checks.
type Permissions int

const (
	// Edit allows file edits and shell commands.
	Edit Permissions = iota
	// ReadOnly allows reads and safe commands, but no edits.
	ReadOnly
	// Yolo skips the harness's permission checks. Callers opt in explicitly.
	Yolo
)

// String renders the level as config and prompts spell it.
func (p Permissions) String() string {
	switch p {
	case ReadOnly:
		return "read-only"
	case Yolo:
		return "yolo"
	default:
		return "edit"
	}
}

// Request is one session request. Dir and Prompt are required. A nil stream
// leaves the harness attached to the terminal.
type Request struct {
	Dir    string
	Prompt string
	// Mode selects an interactive session or a single batch turn.
	Mode Mode
	// Model overrides the harness default when non-empty.
	Model string
	// Session resumes an earlier conversation when non-empty.
	Session string
	// Permissions selects how much the session may do.
	Permissions Permissions
	Stdin       io.Reader
	Stdout      io.Writer
	Stderr      io.Writer
}

// Result is how a session ended. ExitCode is zero for a clean exit. Session is
// the id the harness reported, for the next request to resume.
type Result struct {
	ExitCode int
	Session  string
}

// Options are the per-harness settings from config.
type Options struct {
	// Tiers maps abstract tier names such as "top" to harness models.
	Tiers map[string]string
	// Command is the argv template for the generic adapter.
	Command []string
	// ReadOnlyAgent names the harness agent or mode a reviewer uses when the
	// harness has no read-only flag of its own.
	ReadOnlyAgent string
}

// Model resolves a tier name to a model. An unknown or empty tier returns an
// empty model, which adapters treat as "use the harness default".
func (o Options) Model(tier string) string {
	if tier == "" {
		return ""
	}
	return o.Tiers[tier]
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
func Lookup(name string, opts Options) (Adapter, error) {
	switch name {
	case "claude":
		return claudeAdapter{opts: opts}, nil
	case "opencode":
		return opencodeAdapter{opts: opts}, nil
	case "agy":
		return agyAdapter{opts: opts}, nil
	case "generic":
		return genericAdapter{command: opts.Command}, nil
	default:
		return nil, fmt.Errorf(
			"%w %q: supported harnesses are agy, claude, generic, opencode",
			ErrUnsupported,
			name,
		)
	}
}
