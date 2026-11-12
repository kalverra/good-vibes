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
