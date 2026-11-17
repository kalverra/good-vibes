package docs

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// stderrLines is how much of a failed command's stderr an error keeps.
const stderrLines = 20

// ArgvError is a configured command that failed, timed out, or never started.
// Its text is what RunArgv has always returned, so generated regions and name
// vocabularies print the same message. A caller that needs the parts, such as
// the fence check reading stderr positions, can take them apart.
type ArgvError struct {
	// Reason says what happened: "failed: exit status 1", "timed out after
	// 60s", or "stopped: context canceled".
	Reason string
	// Stderr is the tail of standard error, where the useful line usually is.
	Stderr string
	// Started is false when the process never ran, as for a missing binary.
	Started bool
}

// Error renders the reason and the stderr tail.
func (e *ArgvError) Error() string {
	if e.Stderr == "" {
		return e.Reason
	}
	return e.Reason + "\nstderr:\n" + e.Stderr
}

// RunArgv runs one configured argv command from dir and returns its stdout.
// timeout bounds the run. Generated regions and name vocabularies share it, so
// a project-configured command behaves the same in both places. Errors carry
// the end of stderr, where the useful line usually is.
func RunArgv(ctx context.Context, dir string, argv []string, timeout time.Duration) (string, error) {
	return RunArgvInput(ctx, dir, argv, "", timeout)
}

// RunArgvInput is RunArgv with standard input. A fence check reads one sample on
// stdin; every other caller passes none. Errors are *ArgvError so a caller can
// read the stderr tail and tell a command that never started from one that ran
// and failed.
func RunArgvInput(
	ctx context.Context,
	dir string,
	argv []string,
	stdin string,
	timeout time.Duration,
) (string, error) {
	if len(argv) == 0 {
		return "", &ArgvError{Reason: "command is empty"}
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	//nolint:gosec // the project's own configured command
	command := exec.CommandContext(runCtx, argv[0], argv[1:]...)
	command.Dir = dir
	command.Stdin = strings.NewReader(stdin)
	var stdout, stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	err := command.Run()
	if runCtx.Err() != nil {
		reason := fmt.Sprintf("stopped: %v", runCtx.Err())
		if errors.Is(runCtx.Err(), context.DeadlineExceeded) {
			reason = fmt.Sprintf("timed out after %s", timeout)
		}
		return "", &ArgvError{Reason: reason, Stderr: stderrTail(stderr.String()), Started: true}
	}
	if err != nil {
		// An ExitError means the process ran and returned non-zero. Anything
		// else, such as a missing binary, means it never started.
		var exitErr *exec.ExitError
		return "", &ArgvError{
			Reason:  fmt.Sprintf("failed: %v", err),
			Stderr:  stderrTail(stderr.String()),
			Started: errors.As(err, &exitErr),
		}
	}
	return stdout.String(), nil
}

// stderrTail keeps the end of stderr, where the useful line usually is.
func stderrTail(stderr string) string {
	trimmed := strings.TrimRight(stderr, "\n")
	if trimmed == "" {
		return ""
	}
	lines := strings.Split(trimmed, "\n")
	if len(lines) > stderrLines {
		lines = lines[len(lines)-stderrLines:]
	}
	return strings.Join(lines, "\n")
}
