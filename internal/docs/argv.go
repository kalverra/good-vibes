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

// RunArgv runs one configured argv command from dir and returns its stdout.
// timeout bounds the run. Generated regions and name vocabularies share it, so
// a project-configured command behaves the same in both places. Errors carry
// the end of stderr, where the useful line usually is.
func RunArgv(ctx context.Context, dir string, argv []string, timeout time.Duration) (string, error) {
	if len(argv) == 0 {
		return "", errors.New("command is empty")
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	//nolint:gosec // the project's own configured command
	command := exec.CommandContext(runCtx, argv[0], argv[1:]...)
	command.Dir = dir
	var stdout, stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	err := command.Run()
	if runCtx.Err() != nil {
		message := fmt.Sprintf("stopped: %v", runCtx.Err())
		if errors.Is(runCtx.Err(), context.DeadlineExceeded) {
			message = fmt.Sprintf("timed out after %s", timeout)
		}
		if tail := stderrTail(stderr.String()); tail != "" {
			message += "\nstderr:\n" + tail
		}
		return "", errors.New(message)
	}
	if err != nil {
		if tail := stderrTail(stderr.String()); tail != "" {
			return "", fmt.Errorf("failed: %w\nstderr:\n%s", err, tail)
		}
		return "", fmt.Errorf("failed: %w", err)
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
