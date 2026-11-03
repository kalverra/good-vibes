package herdr

import (
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode/utf8"
)

// The desktop app's status protocol is OSC 7501, the Program Status Protocol
// (https://www.superlogical.com/rex/docs/build/program-status). Confirmed by
// hand against herdr-core 0.1.17 (`hc 0.1.17`) on 2026-11-02:
//
//   - A report is ESC ] 7501 ; key=value(:key=value)* ESC \. `state` is
//     required and is one of idle, working, done, blocked, or error. Fields
//     are separated by `:`; `msg` and `title` are standard base64 of UTF-8.
//     Bad base64 drops the report whole (confirmed live), as does the
//     protocol for a control character in decoded text; unknown keys are
//     ignored. `hc get <t> --json` shows the decoded fields under `status`.
//   - Every report replaces its record whole (the protocol says so), so each
//     record here repeats app and title.
//   - The record ends when the terminal's program exits: `status` is null
//     afterwards for every state, `done` included (`reported` stays true).
//     The app fires its own note and sound at the blocked transition, so a
//     stop still announces itself even though good-vibes exits right after.
//     The badge does not outlive the process; docs/guides/herdr.md says so.
//   - Records belong to the terminal, not the screen, so writing them beside
//     a full-screen dashboard is safe.
//   - `hc label <t> k=v...` sets terminal labels, which `hc get` returns.
//
// Limits that discard a report whole: 4096 bytes for the whole sequence,
// 2732 encoded and 2048 decoded bytes for msg, and 256 encoded and 192
// decoded bytes for title. app is A-Za-z0-9_.+- and at most 32 bytes.

// appName identifies good-vibes records in the desktop app.
const appName = "good-vibes"

// Protocol caps for decoded free text.
const (
	coreMsgLimit   = 2048
	coreTitleLimit = 192
)

// CoreOptions configures a CoreDisplay.
type CoreOptions struct {
	// Terminal is the desktop app's terminal address (HC_TERMINAL_ID). Empty
	// makes the display inert.
	Terminal string
	// Project is the absolute project directory. The run terminal carries it so
	// a Herdr panel can find projects with live runs.
	Project string
	// Write sends one record to the controlling terminal. Nil writes to
	// /dev/tty. Every record is one Write call.
	Write io.Writer
	// Command runs hc with one argument list. Nil execs the hc binary.
	Command func(args ...string) error
	// Stderr receives a one-time warning when a report fails. Nil is silent.
	Stderr io.Writer
}

// CoreDisplay reports run state to the Herdr desktop app through OSC 7501
// records on the run's own terminal. Outside the app its methods do nothing.
type CoreDisplay struct {
	terminal string
	project  string
	write    io.Writer
	command  func(args ...string) error
	stderr   io.Writer
	warned   bool
	labeled  bool
}

// NewCore builds a desktop-app display. It is inert when opts.Terminal is
// empty, so callers can construct it unconditionally.
func NewCore(opts CoreOptions) *CoreDisplay {
	display := &CoreDisplay{
		terminal: opts.Terminal,
		project:  opts.Project,
		write:    opts.Write,
		command:  opts.Command,
		stderr:   opts.Stderr,
	}
	if display.terminal == "" {
		return display
	}
	if display.write == nil {
		display.write = ttyWriter{}
	}
	if display.command == nil {
		display.command = execHCCommand
	}
	return display
}

// Progress shows the current phase, task, and round as a working record.
func (d *CoreDisplay) Progress(event Event) {
	if !d.active() {
		return
	}
	d.send(oscRecord(
		"state=working",
		"app="+appName,
		textPair("title", "gv "+event.Change, coreTitleLimit),
		textPair("msg", coreProgressLabel(event), coreMsgLimit),
	))
	d.labelOnce(event)
}

// coreProgressLabel names the phase and task in the run's status message. The
// record limit applies to the whole message, so textPair clips it.
func coreProgressLabel(event Event) string {
	if event.Phase == 0 {
		return "starting"
	}
	parts := make([]string, 0, 3)
	phase := fmt.Sprintf("p%d", event.Phase)
	if name := singleLine(event.PhaseName); name != "" {
		phase += " " + name
	}
	parts = append(parts, phase)

	task := fmt.Sprintf("t%d", event.Task)
	if text := singleLine(event.TaskText); text != "" {
		task += " " + text
	}
	parts = append(parts, task)

	round := fmt.Sprintf("r%d", event.Round)
	if event.MaxRounds > 0 {
		round += fmt.Sprintf("/%d", event.MaxRounds)
	}
	parts = append(parts, round)
	return strings.Join(parts, " · ")
}

// Stopped marks the run blocked with the reason. The app raises its own note
// and sound for the transition; good-vibes adds none.
func (d *CoreDisplay) Stopped(event Event, reason string) {
	if !d.active() {
		return
	}
	reason = cleanLine(reason)
	if reason == "" {
		reason = "stopped"
	}
	d.send(oscRecord(
		"state=blocked",
		"app="+appName,
		textPair("title", "gv "+event.Change, coreTitleLimit),
		textPair("msg", reason, coreMsgLimit),
	))
	d.labelOnce(event)
}

// Done marks the run complete.
func (d *CoreDisplay) Done(event Event) {
	if !d.active() {
		return
	}
	d.send(oscRecord(
		"state=done",
		"app="+appName,
		textPair("title", "gv "+event.Change, coreTitleLimit),
	))
	d.labelOnce(event)
}

// labelOnce names the run on its terminal so a Herdr panel can find it. One
// attempt is enough; a failure warns instead of repeating on every event.
func (d *CoreDisplay) labelOnce(event Event) {
	if d.labeled || event.Change == "" {
		return
	}
	d.labeled = true
	labels := []string{"gv.change=" + event.Change, "gv.run=" + event.Run}
	if d.project != "" {
		labels = append(labels, "gv.project="+d.project)
	}
	if err := d.command(append([]string{"label", d.terminal}, labels...)...); err != nil {
		d.warn(err)
	}
}

// active reports whether the display has a terminal to talk to.
func (d *CoreDisplay) active() bool {
	return d.terminal != ""
}

// send writes one record to the terminal and warns once if it keeps failing.
func (d *CoreDisplay) send(data []byte) {
	written, err := d.write.Write(data)
	if err == nil && written < len(data) {
		err = io.ErrShortWrite
	}
	if err != nil {
		d.warn(err)
	}
}

// warn reports the first failure and stays quiet after it.
func (d *CoreDisplay) warn(err error) {
	if d.warned {
		return
	}
	d.warned = true
	if d.stderr != nil {
		_, _ = fmt.Fprintf(d.stderr, "warning: herdr app report failed: %v\n", err)
	}
}

// oscRecord builds one OSC 7501 report.
func oscRecord(pairs ...string) []byte {
	return []byte("\x1b]7501;" + strings.Join(pairs, ":") + "\x1b\\")
}

// textPair encodes free text as a base64 pair value. A report's limit applies
// to the decoded text, so clean and clip before encoding.
func textPair(key, text string, limit int) string {
	return key + "=" + base64.StdEncoding.EncodeToString([]byte(clip(cleanLine(text), limit)))
}

// cleanLine makes text safe for one record: control characters become spaces,
// then whitespace collapses to single spaces. The protocol drops a whole
// report whose decoded text has a control character.
func cleanLine(text string) string {
	text = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f) {
			return ' '
		}
		return r
	}, text)
	return singleLine(text)
}

// clip limits text to a byte cap without splitting a rune and marks the cut
// with an ellipsis.
func clip(text string, limit int) string {
	if limit <= 0 {
		return ""
	}
	if len(text) <= limit {
		return text
	}
	cut := limit - len("…")
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	return text[:cut] + "…"
}

// ttyWriter sends records to the controlling terminal, never to stdout, so a
// dashboard's renderer never sees the escape bytes.
type ttyWriter struct{}

// Write opens the controlling terminal, sends one record, and closes it.
func (ttyWriter) Write(data []byte) (int, error) {
	file, err := os.OpenFile("/dev/tty", os.O_WRONLY, 0)
	if err != nil {
		return 0, err
	}
	defer func() { _ = file.Close() }()
	return file.Write(data)
}
