package herdr_test

import (
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/herdr"
)

// recordWriter captures OSC records, one Write call each.
type recordWriter struct {
	records [][]byte
	err     error
}

func (w *recordWriter) Write(data []byte) (int, error) {
	if w.err != nil {
		return 0, w.err
	}
	w.records = append(w.records, append([]byte(nil), data...))
	return len(data), nil
}

// hcRecorder captures hc argument lists.
type hcRecorder struct {
	calls [][]string
	err   error
}

func (r *hcRecorder) run(args ...string) error {
	r.calls = append(r.calls, args)
	return r.err
}

func newCore(t *testing.T) (*herdr.CoreDisplay, *recordWriter, *hcRecorder) {
	t.Helper()
	writer := &recordWriter{}
	command := &hcRecorder{}
	display := herdr.NewCore(herdr.CoreOptions{
		Terminal: "t16",
		Project:  "/tmp/project",
		Write:    writer,
		Command:  command.run,
	})
	return display, writer, command
}

// decodeReport turns one OSC 7501 record into its fields, decoding free text.
func decodeReport(t *testing.T, data []byte) map[string]string {
	t.Helper()
	body, ok := strings.CutPrefix(string(data), "\x1b]7501;")
	require.True(t, ok, "record has no OSC 7501 prefix: %q", data)
	body, ok = strings.CutSuffix(body, "\x1b\\")
	require.True(t, ok, "record has no string terminator: %q", data)
	fields := map[string]string{}
	for pair := range strings.SplitSeq(body, ":") {
		key, value, found := strings.Cut(pair, "=")
		require.True(t, found, "pair %q has no value", pair)
		if key == "msg" || key == "title" {
			decoded, err := base64.StdEncoding.DecodeString(value)
			require.NoError(t, err, "pair %q is not base64", pair)
			fields[key] = string(decoded)
			continue
		}
		fields[key] = value
	}
	return fields
}

func TestCoreProgressReportsWorking(t *testing.T) {
	t.Parallel()
	display, writer, command := newCore(t)

	display.Progress(event())

	require.Len(t, writer.records, 1)
	fields := decodeReport(t, writer.records[0])
	assert.Equal(t, "working", fields["state"])
	assert.Equal(t, "good-vibes", fields["app"])
	assert.Equal(t, "gv rate-limit-api", fields["title"])
	assert.Equal(t, "p2 Storage · t3 Add the store · r1/2", fields["msg"])

	require.Len(t, command.calls, 1)
	assert.Equal(t, []string{
		"label", "t16",
		"gv.change=rate-limit-api", "gv.run=20261028-120000", "gv.project=/tmp/project",
	}, command.calls[0])
}

func TestCoreProgressBeforeFirstTask(t *testing.T) {
	t.Parallel()
	display, writer, _ := newCore(t)

	display.Progress(herdr.Event{Change: "demo", Run: "1"})

	require.Len(t, writer.records, 1)
	assert.Equal(t, "starting", decodeReport(t, writer.records[0])["msg"])
}

func TestCoreLabelsOnce(t *testing.T) {
	t.Parallel()
	display, _, command := newCore(t)

	display.Progress(event())
	display.Progress(event())
	display.Done(event())

	assert.Len(t, command.calls, 1)
}

func TestCoreStoppedReportsBlocked(t *testing.T) {
	t.Parallel()
	display, writer, _ := newCore(t)

	display.Stopped(event(), "max rounds (3) reached for task 4:\nfix the tests")

	require.Len(t, writer.records, 1)
	fields := decodeReport(t, writer.records[0])
	assert.Equal(t, "blocked", fields["state"])
	assert.Equal(t, "good-vibes", fields["app"])
	assert.Equal(t, "gv rate-limit-api", fields["title"])
	assert.Equal(t, "max rounds (3) reached for task 4: fix the tests", fields["msg"])
	assert.NotContains(t, fields, "kind")
}

func TestCoreStoppedWithoutReason(t *testing.T) {
	t.Parallel()
	display, writer, _ := newCore(t)

	display.Stopped(event(), " \n\t ")

	require.Len(t, writer.records, 1)
	assert.Equal(t, "stopped", decodeReport(t, writer.records[0])["msg"])
}

func TestCoreDoneReportsDone(t *testing.T) {
	t.Parallel()
	display, writer, _ := newCore(t)

	display.Done(event())

	require.Len(t, writer.records, 1)
	fields := decodeReport(t, writer.records[0])
	assert.Equal(t, "done", fields["state"])
	assert.Equal(t, "good-vibes", fields["app"])
	assert.Equal(t, "gv rate-limit-api", fields["title"])
}

func TestCoreStripsControlCharacters(t *testing.T) {
	t.Parallel()
	display, writer, _ := newCore(t)

	display.Stopped(herdr.Event{Change: "rate\x1b-limit", Run: "1"}, "build failed\x1b[31m in red\x07")

	fields := decodeReport(t, writer.records[0])
	assert.Equal(t, "build failed [31m in red", fields["msg"])
	assert.Equal(t, "gv rate -limit", fields["title"])
	for _, text := range []string{fields["msg"], fields["title"]} {
		assert.False(t, hasControl(text), "record text still has a control character: %q", text)
	}
}

func TestCoreProgressClipLongTask(t *testing.T) {
	t.Parallel()
	display, writer, _ := newCore(t)

	display.Progress(herdr.Event{
		Change: "demo", Run: "1", Phase: 3,
		PhaseName: strings.Repeat("long phase ", 100),
		Task:      2,
		TaskText:  strings.Repeat("task ", 600),
		Round:     1, MaxRounds: 2,
	})

	require.Len(t, writer.records, 1)
	msg := decodeReport(t, writer.records[0])["msg"]
	assert.LessOrEqual(t, len(msg), 2048)
	assert.True(t, strings.HasPrefix(msg, "p3 long phase"))
	assert.Contains(t, msg, " · t2 task")
	assert.True(t, strings.HasSuffix(msg, "…"))
	assert.True(t, utf8.ValidString(msg))
}

func TestCoreLongTextFitsProtocolLimits(t *testing.T) {
	t.Parallel()
	display, writer, _ := newCore(t)

	display.Stopped(herdr.Event{Change: strings.Repeat("slug", 100)}, strings.Repeat("long reason ", 400))

	require.Len(t, writer.records, 1)
	fields := decodeReport(t, writer.records[0])
	assert.LessOrEqual(t, len(fields["msg"]), 2048)
	assert.LessOrEqual(t, len(fields["title"]), 192)
	assert.True(t, utf8.ValidString(fields["msg"]))
	assert.True(t, utf8.ValidString(fields["title"]))

	// The encoded limits follow from the decoded ones; check both as the
	// protocol discards a report that exceeds either.
	for _, key := range []string{"msg", "title"} {
		encoded := encodedField(t, string(writer.records[0]), key)
		if key == "msg" {
			assert.LessOrEqual(t, len(encoded), 2732)
		} else {
			assert.LessOrEqual(t, len(encoded), 256)
		}
	}
}

func TestCoreFailedWriteWarnsOnce(t *testing.T) {
	t.Parallel()
	writer := &recordWriter{err: errors.New("no controlling terminal")}
	var stderr strings.Builder
	display := herdr.NewCore(herdr.CoreOptions{
		Terminal: "t16",
		Write:    writer,
		Command:  (&hcRecorder{}).run,
		Stderr:   &stderr,
	})

	display.Progress(event())
	display.Progress(event())
	display.Done(event())

	assert.Equal(t, 1, strings.Count(stderr.String(), "warning: herdr app report failed"))
}

func TestCoreLabelFailureWarnsOnce(t *testing.T) {
	t.Parallel()
	writer := &recordWriter{}
	command := &hcRecorder{err: errors.New("hc is not running")}
	var stderr strings.Builder
	display := herdr.NewCore(herdr.CoreOptions{
		Terminal: "t16",
		Write:    writer,
		Command:  command.run,
		Stderr:   &stderr,
	})

	display.Progress(event())
	display.Progress(event())

	assert.Len(t, writer.records, 2)
	assert.Len(t, command.calls, 1)
	assert.Equal(t, 1, strings.Count(stderr.String(), "warning: herdr app report failed"))
}

func TestCoreInertWithoutTerminal(t *testing.T) {
	t.Parallel()
	writer := &recordWriter{}
	command := &hcRecorder{}
	display := herdr.NewCore(herdr.CoreOptions{Write: writer, Command: command.run})

	display.Progress(event())
	display.Stopped(event(), "boom")
	display.Done(event())

	assert.Empty(t, writer.records)
	assert.Empty(t, command.calls)
}

// encodedField returns one pair's raw value from a record.
func encodedField(t *testing.T, record, key string) string {
	t.Helper()
	body := strings.TrimSuffix(strings.TrimPrefix(record, "\x1b]7501;"), "\x1b\\")
	for pair := range strings.SplitSeq(body, ":") {
		name, value, found := strings.Cut(pair, "=")
		if found && name == key {
			return value
		}
	}
	t.Fatalf("record has no %s field: %q", key, record)
	return ""
}

// hasControl reports whether text has a character the protocol refuses.
func hasControl(text string) bool {
	for _, r := range text {
		if r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f) {
			return true
		}
	}
	return false
}
