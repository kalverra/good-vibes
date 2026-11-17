package orchestrate

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/harness"
)

// verifyLogName names a verify log by phase, task, and attempt. A phase fix
// round has no task, so it uses "review" in the task slot. No step overwrites
// another step's log.
func verifyLogName(phase, task, attempt int, scope string) string {
	if scope == reviewScopePhase {
		return fmt.Sprintf("verify-p%d-review-a%d.log", phase, attempt)
	}
	return fmt.Sprintf("verify-p%d-t%d-a%d.log", phase, task, attempt)
}

// Review scopes tell a reviewer prompt what it covers.
const (
	reviewScopeTask  = "task"
	reviewScopePhase = "phase"
)

// shouldSkipReview reports whether a passing diff holds only tests and docs, so
// a reviewer turn would add nothing. The caller must have a passing verify.
func (r *runner) shouldSkipReview(diff string) bool {
	paths := diffPaths(diff)
	if len(paths) == 0 {
		return false
	}
	docsRoot := filepath.ToSlash(filepath.Clean(r.opts.Config.Docs.Root))
	// The change folder holds the proposal, design, and handoffs. Approving a
	// task ticks its box there, so those edits must not force a review of a
	// phase whose code changes are only tests or docs.
	changeRoot := filepath.ToSlash(filepath.Join(r.opts.Config.Change.Dir, r.opts.Slug))
	for _, path := range paths {
		if isTestPath(path) || withinDir(path, docsRoot) || withinDir(path, changeRoot) {
			continue
		}
		return false
	}
	return true
}

// isTestPath reports whether a changed path is a test file.
func isTestPath(path string) bool {
	return strings.HasSuffix(path, "_test.go") ||
		path == "test" ||
		strings.HasPrefix(path, "test/")
}

// withinDir reports whether a path is a folder or lives under it.
func withinDir(path, dir string) bool {
	if dir == "" || dir == "." {
		return false
	}
	return path == dir || strings.HasPrefix(path, dir+"/")
}

// diffPaths returns the project paths a unified diff touches. It reads the
// --- and +++ headers plus rename lines, so added, deleted, and renamed files
// all count. A header-only window keeps added lines that start with +++ from
// looking like a path.
func diffPaths(diff string) []string {
	var paths []string
	seen := make(map[string]bool)
	header := false
	add := func(path string) {
		path = trimDiffPrefix(strings.Trim(path, `"`))
		if path == "" || path == "/dev/null" || seen[path] {
			return
		}
		seen[path] = true
		paths = append(paths, path)
	}
	for line := range strings.SplitSeq(diff, "\n") {
		switch {
		case strings.HasPrefix(line, "diff --git "):
			header = true
		case strings.HasPrefix(line, "@@"):
			header = false
		case strings.HasPrefix(line, "rename from "):
			add(strings.TrimPrefix(line, "rename from "))
		case strings.HasPrefix(line, "rename to "):
			add(strings.TrimPrefix(line, "rename to "))
		case header && strings.HasPrefix(line, "+++ "):
			add(strings.TrimPrefix(line, "+++ "))
		case header && strings.HasPrefix(line, "--- "):
			add(strings.TrimPrefix(line, "--- "))
		}
	}
	return paths
}

// trimDiffPrefix strips git's single-letter path prefix, which is a/, b/, or a
// mnemonic pair such as c/ and i/ under a custom diff.mnemonicPrefix.
func trimDiffPrefix(path string) string {
	if len(path) > 2 && path[1] == '/' {
		return path[2:]
	}
	return path
}

// reviewerTurn is one reviewer request.
type reviewerTurn struct {
	adapter     harness.Adapter
	reviewer    string
	role        Role
	roleKey     string
	path        string
	archivePath string
	sessionKey  string
	logName     string
	prompt      string
	model       string
	step        harness.Step
	// agent numbers the turn in events and logs. Zero means the turn's position
	// in the batch. A doc re-ask keeps its reviewer's number.
	agent int
	// docsOnly marks a doc re-ask turn. Its file holds only `## Docs checked`,
	// so the batch reads doc verdicts from it and ignores everything else.
	docsOnly bool
}

// agentNumber is the number that names this turn in events and logs.
func (t reviewerTurn) agentNumber(index int) int {
	if t.agent > 0 {
		return t.agent
	}
	return index + 1
}

// reviewerOutcome is one reviewer's result.
type reviewerOutcome struct {
	verdict  Verdict
	session  string
	blocked  bool
	prompted bool
	agent    string
	err      error
}

// turn is one harness turn plus the display metadata around it.
type turn struct {
	adapter harness.Adapter
	req     harness.Request
	// role names the turn in logs and errors, for example reviewer-1.
	role string
	// spec is the role's harness and model, for a display.
	spec Role
	// agent is 0 for the worker and 1..N for reviewers.
	agent int
	// logName is the transcript file inside the run folder.
	logName string
	// stream copies the worker's output to the terminal when no observer is
	// present. Reviewer streams go to transcripts only.
	stream bool
	// reviewer marks a turn that runs in a parallel reviewer batch. The batch
	// saves the shared step once, before its goroutines start, because saving
	// from several reviewers at once races with their usage writes.
	reviewer bool
}

// narratorFor asks an adapter for a per-turn stream decoder.
func narratorFor(adapter harness.Adapter, dir string) harness.LineNarrator {
	narrator, ok := adapter.(harness.Narrator)
	if !ok {
		return nil
	}
	return narrator.Narrator(dir)
}

// logWriter turns a harness stream into activity events for the live display.
// The full stream still goes to the transcript file.
type logWriter struct {
	runner *runner
	// lane collects the turn's usage. A writer built without one falls back to
	// the sequential lane.
	lane    *lane
	role    string
	agent   int
	spec    Role
	narrate harness.LineNarrator
	session string
	buf     []byte
}

// activeLane returns the lane whose usage this stream feeds.
func (w *logWriter) activeLane() *lane {
	if w.lane != nil {
		return w.lane
	}
	return w.runner.lane()
}

// Write buffers a chunk and emits each complete line.
func (w *logWriter) Write(p []byte) (int, error) {
	w.buf = append(w.buf, p...)
	for {
		index := bytes.IndexByte(w.buf, '\n')
		if index < 0 {
			break
		}
		line := strings.TrimRight(string(w.buf[:index]), "\r")
		w.buf = w.buf[index+1:]
		w.emit(line)
	}
	return len(p), nil
}

// Flush emits a final line without a newline.
func (w *logWriter) Flush() {
	if len(w.buf) > 0 {
		w.emit(string(w.buf))
		w.buf = nil
	}
}

// emit sends one non-empty line to the observer as a compact note. Usage is
// collected even when no observer is attached, so plain mode and Herdr panes
// keep accurate totals.
func (w *logWriter) emit(line string) {
	line = strings.TrimRight(line, "\r")
	if strings.TrimSpace(line) == "" {
		return
	}
	if session := harness.SessionID([]byte(line)); session != "" && session != w.session {
		w.session = session
		w.notify(EventSession, func(event *Event) {
			event.Agent = w.agent
			event.AgentRole = w.spec
			event.Session = session
			event.Dir = w.activeLane().worktree.Dir
		})
	}

	notes := []harness.Note{{Kind: harness.NotePlain, Text: truncateRunes(line, 240)}}
	if w.narrate != nil {
		if parsed, ok := w.narrate([]byte(line)); ok {
			notes = parsed
		}
	}
	for _, note := range notes {
		if note.Usage != nil {
			w.activeLane().recordUsage(w.role, w.agent, w.spec, *note.Usage)
		}
		if note.Text == "" {
			continue
		}
		w.notify(EventLog, func(event *Event) {
			event.Detail = w.role
			event.Agent = w.agent
			event.AgentRole = w.spec
			event.Note = note.Kind
			event.Log = note.Text
		})
	}
}

// notify sends one activity event when a display is attached. Usage and
// session tracking stay independent of the observer, so plain runs still
// collect the same totals.
func (w *logWriter) notify(kind EventKind, mutate func(*Event)) {
	if w.runner.opts.Observer == nil {
		return
	}
	w.activeLane().observe(kind, mutate)
}

// truncateRunes cuts text to a rune limit.
func truncateRunes(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit-1]) + "…"
}

// archiveVerdict copies a reviewer's file into the run folder, where it
// survives the worktree. Reviewers write inside the worktree because a harness
// sandbox will not let them write outside it.
func archiveVerdict(source, target string) {
	content, err := os.ReadFile(source) //nolint:gosec // run folder path
	if err != nil {
		return
	}
	_ = fsx.WriteFile(target, content)
}

// openLog creates one run transcript.
func (r *runner) openLog(name string) (*os.File, error) {
	path := filepath.Join(r.runs.Dir(r.run.ID), name)
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600) //nolint:gosec // run folder
	if err != nil {
		return nil, fmt.Errorf("open transcript %s: %w", path, err)
	}
	return file, nil
}
