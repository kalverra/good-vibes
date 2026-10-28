package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
)

// invocation is one adapter's resolved command line.
type invocation struct {
	bin  string
	args []string
	// capture copies stdout into Result so the adapter can read a session id
	// out of a JSON reply.
	capture bool
}

// run starts the invocation and maps its outcome onto Result. A missing binary
// and a timeout are errors; a non-zero exit is reported in Result.
func run(ctx context.Context, inv invocation, req Request) (Result, error) {
	cmd := exec.CommandContext(ctx, inv.bin, inv.args...) //nolint:gosec // argv, not a shell command
	cmd.Dir = req.Dir
	cmd.Stdin = req.Stdin

	var captured bytes.Buffer
	cmd.Stderr = req.Stderr
	if inv.capture {
		cmd.Stdout = &teeWriter{out: req.Stdout, copy: &captured}
	} else {
		cmd.Stdout = req.Stdout
	}

	err := cmd.Run()
	result := Result{}
	if inv.capture {
		result.Session = sessionFromJSON(captured.Bytes())
	}
	if err == nil {
		return result, nil
	}
	if ctx.Err() != nil {
		return Result{}, fmt.Errorf("%s stopped: %w", inv.bin, ctx.Err())
	}
	if errors.Is(err, exec.ErrNotFound) {
		return Result{}, fmt.Errorf(
			"%s is not installed; install it or pass --harness",
			inv.bin,
		)
	}
	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		result.ExitCode = exit.ExitCode()
		return result, nil
	}
	return Result{}, fmt.Errorf("start %s: %w", inv.bin, err)
}

// teeWriter copies stdout so an adapter can read a session id without hiding
// the raw output from the terminal or a transcript.
type teeWriter struct {
	out  io.Writer
	copy *bytes.Buffer
}

// Write records the bytes and forwards them when a destination exists.
func (w *teeWriter) Write(p []byte) (int, error) {
	w.copy.Write(p)
	if w.out != nil {
		if _, err := w.out.Write(p); err != nil {
			return 0, err
		}
	}
	return len(p), nil
}

// sessionKeys are the field names harnesses use for a session or conversation
// id. Probe order is stable.
var sessionKeys = []string{
	"session_id",
	"sessionId",
	"sessionID",
	"conversation_id",
	"conversationId",
	"conversationID",
	"id",
}

// sessionFromJSON reads a session id from a single JSON object or a stream of
// them. Empty or non-JSON output yields an empty id; a missing id is not an
// error because not every harness reports one.
func sessionFromJSON(data []byte) string {
	for line := range strings.SplitSeq(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var object map[string]any
		if err := json.Unmarshal([]byte(line), &object); err != nil {
			continue
		}
		for _, key := range sessionKeys {
			if value, ok := object[key].(string); ok && value != "" {
				return value
			}
		}
	}
	return ""
}
