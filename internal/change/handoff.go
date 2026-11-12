package change

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/kalverra/good-vibes/internal/markdown"
)

// Handoff is one phase handoff file and its body.
type Handoff struct {
	// Name is the file name, for example phase-2.md.
	Name string
	// Path is the absolute path to the file.
	Path string
	// Phase is the phase number from the file name.
	Phase int
	// Body is the file content.
	Body string
}

// handoffFile matches the names the implement flow writes.
var handoffFile = regexp.MustCompile(`^phase-(\d+)\.md$`)

// TaskNoteName is the note file name for a run-wide task number.
func TaskNoteName(global int) string {
	return fmt.Sprintf("task-%d.md", global)
}

// PhaseFixNoteName is the note file name for a phase review fix round.
func PhaseFixNoteName(phase int) string {
	return fmt.Sprintf("phase-%d-fix.md", phase)
}

// CheckTaskNote reports whether a task note has the one section the phase
// handoff needs. An empty body means the worker never wrote the file. The
// section names match ForwardHandoff, so the note can be cut the same way.
func CheckTaskNote(body string) error {
	if strings.TrimSpace(body) == "" {
		return errors.New("the note is missing")
	}
	done, ok := markdown.SectionBody(body, "Done")
	if !ok {
		return errors.New("the note has no Done section")
	}
	if strings.TrimSpace(done) == "" {
		return errors.New("the note has an empty Done section")
	}
	return nil
}

// HandoffSection returns the body of one level-two section from a handoff,
// found by heading. The run summary copies the Done section through it. A
// missing heading reports false, and an empty section reports an empty body.
func HandoffSection(body, heading string) (string, bool) {
	return markdown.SectionBody(body, heading)
}

// TaskNote is one task's contribution to its phase handoff. A Docs: none task
// and a task that predates notes both carry an empty Note. Fix marks the phase
// review fix note, which has no task number.
type TaskNote struct {
	Global int
	Text   string
	Note   string
	Fix    bool
}

// AssembleHandoff builds the phase handoff from the phase's notes, the files it
// changed, and the run log. It is deterministic, so a resume that stopped
// anywhere in the phase end builds the same file again. Only the Done section
// is required; a task whose note lacks a forward section adds nothing to it.
func AssembleHandoff(phase Phase, notes []TaskNote, files []string, runLog string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Phase %d: %s\n\n", phase.Number, phase.Name)

	b.WriteString("## Done\n\n")
	for _, note := range notes {
		fmt.Fprintf(&b, "### %s\n\n", noteDoneTitle(note))
		if noteIsDocsNone(note) {
			b.WriteString("No worker turn.\n\n")
			continue
		}
		if done := noteSection(note.Note, "Done"); done != "" {
			b.WriteString(done)
			b.WriteString("\n\n")
		}
	}

	for _, heading := range forwardSections {
		fmt.Fprintf(&b, "## %s\n\n", heading)
		wrote := false
		for _, note := range notes {
			if noteIsDocsNone(note) {
				continue
			}
			body := noteSection(note.Note, heading)
			if body == "" || strings.EqualFold(body, "None.") {
				continue
			}
			fmt.Fprintf(&b, "### %s\n\n%s\n\n", noteTitle(note), body)
			wrote = true
		}
		if !wrote {
			b.WriteString("None.\n\n")
		}
	}

	b.WriteString(HandoffFilesSection(files))
	if log := strings.TrimSpace(runLog); log != "" {
		b.WriteString("\n")
		b.WriteString(log)
		b.WriteString("\n")
	}
	return b.String()
}

// HandoffFilesSection is the binary's Files touched section. It always comes
// from the files the phase changed, never from a worker's note.
func HandoffFilesSection(files []string) string {
	var b strings.Builder
	b.WriteString("## Files touched\n\n")
	if len(files) == 0 {
		b.WriteString("None.\n")
		return b.String()
	}
	for _, file := range files {
		fmt.Fprintf(&b, "- `%s`\n", file)
	}
	return b.String()
}

// noteSection returns a note's section body, or "" when the note has no such
// section or only an empty one.
func noteSection(body, heading string) string {
	section, ok := markdown.SectionBody(body, heading)
	if !ok {
		return ""
	}
	return strings.TrimSpace(section)
}

// noteDoneTitle is a task's heading under Done. A Docs: none task keeps its
// own text so a reader sees why no worker turn ran.
func noteDoneTitle(note TaskNote) string {
	if note.Fix {
		return "Phase review fix"
	}
	return fmt.Sprintf("Task %d: %s", note.Global, note.Text)
}

// noteTitle is a task's heading under a forward section.
func noteTitle(note TaskNote) string {
	if note.Fix {
		return "Phase review fix"
	}
	return fmt.Sprintf("Task %d", note.Global)
}

// noteIsDocsNone reports whether a note belongs to a Docs: none task, which
// never had a worker turn.
func noteIsDocsNone(note TaskNote) bool {
	return !note.Fix && Task{Text: note.Text}.IsDocsNone()
}

// forwardSections are the handoff sections a later turn acts on. Done, Files
// touched, and the run log are an audit trail the code already shows.
var forwardSections = []string{"Deviations", "Open issues", "Next-phase notes"}

// ForwardHandoff keeps only a handoff's forward-looking sections, in order,
// for an agent prompt. It returns "" when the handoff has none of them.
func ForwardHandoff(body string) string {
	var parts []string
	for _, name := range forwardSections {
		if section, ok := markdown.Section(body, name); ok {
			parts = append(parts, section)
		}
	}
	return strings.Join(parts, "\n\n")
}

// LatestHandoff returns the handoff with the highest phase number, or nil when
// the change has none. Files that are not named phase-<n>.md are ignored.
func (c *Change) LatestHandoff() (*Handoff, error) {
	dir := c.HandoffsDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("read %s: %w", dir, err)
	}

	var latest *Handoff
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		match := handoffFile.FindStringSubmatch(entry.Name())
		if match == nil {
			continue
		}
		phase, err := strconv.Atoi(match[1])
		if err != nil {
			// The pattern only matches digits, so this cannot happen.
			continue
		}
		if latest != nil && phase <= latest.Phase {
			continue
		}
		latest = &Handoff{Name: entry.Name(), Path: filepath.Join(dir, entry.Name()), Phase: phase}
	}
	if latest == nil {
		return nil, nil
	}
	content, err := os.ReadFile(latest.Path)
	if err != nil {
		return nil, fmt.Errorf("read handoff: %w", err)
	}
	latest.Body = string(content)
	return latest, nil
}
