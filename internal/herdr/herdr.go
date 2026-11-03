// Package herdr reports run progress to Herdr: OSC 7501 records in the
// desktop app, pane metadata in the older multiplexer. It is a display only:
// a missing binary or a failed report never changes a run's result.
package herdr

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// source identifies good-vibes metadata in Herdr. Herdr allows letters, digits,
// colon, dot, underscore, and hyphen.
const source = "good-vibes"

// reportTimeout bounds one herdr call so a stuck server cannot hold a run.
const reportTimeout = 5 * time.Second

// metadataTextLimit is Herdr's cap for titles, state labels, and token values.
const metadataTextLimit = 80

// Event is the run state a report shows.
type Event struct {
	Change    string
	Run       string
	Mode      string
	Phase     int
	PhaseName string
	Task      int
	TaskText  string
	Round     int
	MaxRounds int
}

// Display receives run progress. A nil Display is never called; orchestrate
// substitutes one. Implementations must not block for long.
type Display interface {
	Progress(Event)
	Stopped(Event, string)
	Done(Event)
}

// Options configures a Reporter.
type Options struct {
	// Environ supplies HERDR_ENV and HERDR_PANE_ID, and the HC_TERMINAL_ID
	// that makes the desktop app win. Nil reads os.Environ.
	Environ []string
	// Command runs herdr with one argument list. Nil execs the binary.
	Command func(args ...string) error
	// Stderr receives a one-time warning when a report fails. Nil is silent.
	Stderr io.Writer
}

// Reporter writes pane metadata and stop notifications when it runs inside
// Herdr. Outside a Herdr pane its methods do nothing.
type Reporter struct {
	paneID  string
	command func(args ...string) error
	stderr  io.Writer
	warned  bool
}

// New builds a reporter. It is inert unless the environment is the legacy
// multiplexer (HERDR_ENV is 1, HERDR_PANE_ID is set, and HC_TERMINAL_ID is
// absent), so callers can construct it unconditionally.
func New(opts Options) *Reporter {
	env := os.Environ()
	if opts.Environ != nil {
		env = opts.Environ
	}
	values := environMap(env)
	reporter := &Reporter{command: opts.Command, stderr: opts.Stderr}
	if detect(values).Kind != TargetLegacy {
		return reporter
	}
	reporter.paneID = values["HERDR_PANE_ID"]
	if reporter.command == nil {
		reporter.command = execCommand
	}
	return reporter
}

// Progress shows the current phase, task, and round in the pane sidebar.
func (r *Reporter) Progress(event Event) {
	if !r.active() {
		return
	}
	r.clearLabels()
	r.run(
		"pane", "report-metadata", r.paneID,
		"--source", source,
		"--title", shorten("gv "+event.Change),
		"--state-label", shorten("working="+progressLabel(event)),
		"--token", shorten("change="+event.Change),
		"--token", shorten("run="+event.Run),
		"--token", shorten("mode="+event.Mode),
		"--token", shorten("phase="+strconv.Itoa(event.Phase)),
		"--token", shorten("task="+strconv.Itoa(event.Task)),
		"--token", shorten("round="+strconv.Itoa(event.Round)),
	)
}

// Stopped marks the pane blocked and raises a notification with the reason.
func (r *Reporter) Stopped(event Event, reason string) {
	if !r.active() {
		return
	}
	reason = singleLine(reason)
	if reason == "" {
		reason = "stopped"
	}
	r.clearLabels()
	r.run(
		"pane", "report-metadata", r.paneID,
		"--source", source,
		"--state-label", shorten("blocked="+reason),
	)
	r.run(
		"notification", "show", "good-vibes: "+event.Change+" stopped",
		"--body", shorten(reason),
		"--sound", "request",
	)
}

// Done marks the pane complete.
func (r *Reporter) Done(Event) {
	if !r.active() {
		return
	}
	r.clearLabels()
	r.run(
		"pane", "report-metadata", r.paneID,
		"--source", source,
		"--state-label", "done=complete",
	)
}

// clearLabels drops the labels from the previous state. Herdr rejects a call
// that both clears and sets state labels, so clearing is its own report.
func (r *Reporter) clearLabels() {
	r.run("pane", "report-metadata", r.paneID, "--source", source, "--clear-state-labels")
}

// active reports whether the reporter has a pane to talk to.
func (r *Reporter) active() bool {
	return r.paneID != ""
}

// run calls herdr and warns once if it keeps failing.
func (r *Reporter) run(args ...string) {
	if err := r.command(args...); err != nil && !r.warned {
		r.warned = true
		if r.stderr != nil {
			_, _ = fmt.Fprintf(r.stderr, "warning: herdr report failed: %v\n", err)
		}
	}
}

// progressLabel is the short state label beside the pane.
func progressLabel(event Event) string {
	if event.Phase == 0 {
		return "starting"
	}
	return fmt.Sprintf("p%d t%d r%d", event.Phase, event.Task, event.Round)
}

// environMap turns KEY=VALUE entries into a map. Later entries win.
func environMap(environ []string) map[string]string {
	values := make(map[string]string, len(environ))
	for _, entry := range environ {
		key, value, ok := strings.Cut(entry, "=")
		if ok {
			values[key] = value
		}
	}
	return values
}

// shorten collapses whitespace and fits text in Herdr's limit.
func shorten(text string) string {
	return truncate(singleLine(text), metadataTextLimit)
}

// singleLine collapses whitespace so a multi-line reason stays one label.
func singleLine(text string) string {
	return strings.Join(strings.Fields(text), " ")
}

// truncate limits runes and marks the cut with an ellipsis.
func truncate(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	if limit <= 0 {
		return ""
	}
	if limit == 1 {
		return string(runes[:1])
	}
	return string(runes[:limit-1]) + "…"
}

// execCommand runs the herdr binary with a bounded timeout.
func execCommand(args ...string) error {
	return runCommand("herdr", args...)
}

// execHCCommand runs the desktop app's hc binary with a bounded timeout.
func execHCCommand(args ...string) error {
	return runCommand("hc", args...)
}

// runCommand runs one Herdr binary with a bounded timeout.
func runCommand(binary string, args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), reportTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary, args...) //nolint:gosec // fixed binary and constructed args
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		message := strings.TrimSpace(stderr.String())
		if message == "" {
			return err
		}
		return fmt.Errorf("%w: %s", err, message)
	}
	return nil
}
