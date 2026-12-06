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
	"unicode/utf8"

	"github.com/kalverra/good-vibes/internal/docshape"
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

// FinalFixNoteName is the note file name for a final-gate fix round.
func FinalFixNoteName() string {
	return "final-fix.md"
}

// IntegrateNoteName is the note file name for a parallel group integration round.
func IntegrateNoteName(group string) string {
	token := sanitizeNoteToken(group)
	if token == "" {
		token = "group"
	}
	return fmt.Sprintf("integrate-%s.md", token)
}

// sanitizeNoteToken normalizes a group name into a safe filename token.
func sanitizeNoteToken(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-', r == '_', r == '.':
			b.WriteRune(r)
		default:
			b.WriteRune('-')
		}
	}
	return strings.Trim(b.String(), "-.")
}

// ParseCommitNote extracts an optional commit subject and why-focused body from
// a worker note's ## Commit section. Missing or blank sections return "", "".
func ParseCommitNote(body string) (subject, commitBody string) {
	section, ok := markdown.SectionBody(body, "Commit")
	if !ok || strings.TrimSpace(section) == "" {
		return "", ""
	}
	lines := strings.Split(section, "\n")
	firstIdx := -1
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed != "" {
			subject = stripCommitSubjectPrefix(trimmed)
			firstIdx = i
			break
		}
	}
	if firstIdx == -1 || subject == "" {
		return "", ""
	}
	rest := lines[firstIdx+1:]
	for len(rest) > 0 && strings.TrimSpace(rest[0]) == "" {
		rest = rest[1:]
	}
	for len(rest) > 0 && strings.TrimSpace(rest[len(rest)-1]) == "" {
		rest = rest[:len(rest)-1]
	}
	return subject, strings.Join(rest, "\n")
}

// stripCommitSubjectPrefix removes leading markdown list, heading, and quote
// markers from a commit subject line.
func stripCommitSubjectPrefix(line string) string {
	s := strings.TrimSpace(line)
	for {
		switch {
		case strings.HasPrefix(s, "- "):
			s = strings.TrimSpace(strings.TrimPrefix(s, "- "))
		case strings.HasPrefix(s, "* "):
			s = strings.TrimSpace(strings.TrimPrefix(s, "* "))
		case strings.HasPrefix(s, "> "):
			s = strings.TrimSpace(strings.TrimPrefix(s, "> "))
		case strings.HasPrefix(s, "#"):
			trimmed := strings.TrimLeft(s, "#")
			if trimmed != s && strings.HasPrefix(trimmed, " ") {
				s = strings.TrimSpace(trimmed)
			} else {
				return s
			}
		default:
			return s
		}
	}
}

// PlaceholderNoteDone is the Done body the binary writes when a worker never
// wrote a task note. IsPlaceholderNote keeps these out of later prompts.
const PlaceholderNoteDone = "The worker wrote no notes."

// CheckTaskNote reports whether a task note has the one section the phase
// handoff needs. An empty body means the worker never wrote the file. The
// section names match ForwardHandoff, so the note can be cut the same way.
func CheckTaskNote(body string) error {
	if strings.TrimSpace(body) == "" {
		return errors.New("the note is missing")
	}
	done, ok := markdown.SectionBody(body, docshape.HandoffDone)
	if !ok {
		return errors.New("the note has no Done section")
	}
	if strings.TrimSpace(done) == "" {
		return errors.New("the note has an empty Done section")
	}
	return nil
}

// IsPlaceholderNote reports whether a note is the binary's placeholder for a
// worker that never wrote one. CheckTaskNote accepts a placeholder, so the
// fresh-task brief needs this separate check.
func IsPlaceholderNote(body string) bool {
	done, ok := markdown.SectionBody(body, docshape.HandoffDone)
	return ok && strings.EqualFold(strings.TrimSpace(done), PlaceholderNoteDone)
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

	b.WriteString("## " + docshape.HandoffDone + "\n\n")
	for _, note := range notes {
		fmt.Fprintf(&b, "### %s\n\n", noteDoneTitle(note))
		if noteIsDocsNone(note) {
			b.WriteString("No worker turn.\n\n")
			continue
		}
		if done := noteSection(note.Note, docshape.HandoffDone); done != "" {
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
			body := noteForwardSection(note.Note, heading)
			if body == "" {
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

// EarlierTasksBriefLimit is the byte cap on the earlier-task section of a
// fresh task worker's prompt.
const EarlierTasksBriefLimit = 6 * 1024

// briefEntry is one earlier task's prompt entry and its Done body, which the
// cap may drop before it drops the task.
type briefEntry struct {
	note TaskNote
	done string
}

// EarlierTasksBrief renders the notes of earlier tasks in one phase for a
// fresh task worker. It skips Docs: none tasks, placeholder notes, and notes
// without a Done. When the section passes EarlierTasksBriefLimit, it drops the
// oldest tasks' Done bodies first, then the oldest tasks whole.
func EarlierTasksBrief(notes []TaskNote) string {
	entries := make([]briefEntry, 0, len(notes))
	for _, note := range notes {
		if note.Fix || noteIsDocsNone(note) || IsPlaceholderNote(note.Note) || CheckTaskNote(note.Note) != nil {
			continue
		}
		entries = append(entries, briefEntry{note: note, done: noteSection(note.Note, docshape.HandoffDone)})
	}
	for len(entries) > 0 {
		brief := renderEarlierTasksBrief(entries)
		if len(brief) <= EarlierTasksBriefLimit {
			return brief
		}
		if !dropOldestDone(entries) {
			entries = entries[1:]
		}
	}
	return ""
}

// renderEarlierTasksBrief writes one entry per earlier task. The task line
// keeps its Docs: none wording out because those tasks never reach here.
func renderEarlierTasksBrief(entries []briefEntry) string {
	var b strings.Builder
	b.WriteString("## Earlier tasks in this phase\n\n")
	for _, entry := range entries {
		fmt.Fprintf(&b, "### %s\n\n", noteDoneTitle(entry.note))
		if entry.done != "" {
			b.WriteString(entry.done)
			b.WriteString("\n\n")
		}
		for _, heading := range forwardSections {
			body := noteForwardSection(entry.note.Note, heading)
			if body == "" {
				continue
			}
			fmt.Fprintf(&b, "#### %s\n\n%s\n\n", heading, body)
		}
	}
	return strings.TrimRight(b.String(), "\n") + "\n"
}

// dropOldestDone clears the oldest Done body the brief still carries and
// reports whether it dropped one.
func dropOldestDone(entries []briefEntry) bool {
	for i := range entries {
		if entries[i].done != "" {
			entries[i].done = ""
			return true
		}
	}
	return false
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

// noteForwardSection returns a forward section's body when it carries content.
// An empty section and the worker's "None." marker both add nothing, so the
// handoff and the fresh-task brief skip the same entries.
func noteForwardSection(body, heading string) string {
	section := noteSection(body, heading)
	if strings.EqualFold(section, "None.") {
		return ""
	}
	return section
}

// maxTaskHeadingLen caps a generated task heading title so that even a level-3
// Markdown heading ("### " + title) stays within 100 columns, safely under
// standard 100- and 120-column Markdown line-length rules.
const maxTaskHeadingLen = 96

// TaskHeading formats "Task <n>: <text>" for a generated Markdown heading
// (phase handoffs and placeholder notes). Short tasks keep their full text;
// long or wrapped TODO bullets are trimmed cleanly at a word boundary without
// leaving unclosed inline code spans.
func TaskHeading(global int, text string) string {
	base := fmt.Sprintf("Task %d", global)
	collapsed := strings.Join(strings.Fields(text), " ")
	if collapsed == "" {
		return base
	}
	prefix := base + ": "
	full := prefix + collapsed
	if utf8.RuneCountInString(full) <= maxTaskHeadingLen {
		return full
	}
	budget := maxTaskHeadingLen - utf8.RuneCountInString(prefix) - 1 // room for "…"
	if budget <= 0 {
		return base
	}
	cut := truncateHeadingText(collapsed, budget)
	if cut == "" {
		return base
	}
	return prefix + cut + "…"
}

// truncateHeadingText trims collapsed prose to at most budget runes, breaking
// on a word boundary when possible and dropping any unclosed backtick span.
func truncateHeadingText(text string, budget int) string {
	runes := []rune(text)
	if len(runes) <= budget {
		return text
	}
	cut := string(runes[:budget])
	// Prefer a word boundary unless the next rune is already a space.
	if runes[budget] != ' ' {
		if idx := strings.LastIndexByte(cut, ' '); idx > 0 {
			cut = cut[:idx]
		}
	}
	// Never leave an unclosed inline code span.
	if strings.Count(cut, "`")%2 == 1 {
		if idx := strings.LastIndexByte(cut, '`'); idx >= 0 {
			cut = cut[:idx]
		}
	}
	return strings.TrimRight(cut, " ,;:-([")
}

// noteDoneTitle is a task's heading under Done. A Docs: none task keeps its
// own text so a reader sees why no worker turn ran.
func noteDoneTitle(note TaskNote) string {
	if note.Fix {
		return "Phase review fix"
	}
	return TaskHeading(note.Global, note.Text)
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
