package docs

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/markdown"
	"github.com/kalverra/good-vibes/internal/templates"
)

// Entry is one term in an entries-guarded doc. Body is the definition with
// surrounding space trimmed and runs of internal whitespace collapsed, so a
// reflow is not an edit.
type Entry struct {
	Term string
	Body string
}

// Entries reads the level-two headings of an entries-guarded doc, in document
// order. Fenced code blocks do not define terms, so a heading inside one is
// ignored.
func Entries(body string) []Entry {
	var entries []Entry
	inFence := false
	for line := range strings.SplitSeq(body, "\n") {
		if markdown.IsFence(line) {
			inFence = !inFence
		}
		if !inFence {
			if level, text, ok := markdown.ParseHeading(line); ok && level == 2 {
				entries = append(entries, Entry{Term: text})
				continue
			}
		}
		if len(entries) > 0 {
			entries[len(entries)-1].Body += "\n" + line
		}
	}
	for i := range entries {
		entries[i].Body = normalizeEntryBody(entries[i].Body)
	}
	return entries
}

// normalizeEntryBody trims a definition and collapses its internal whitespace,
// so wrapping or indenting a sentence is not an amendment.
func normalizeEntryBody(body string) string {
	return strings.Join(strings.Fields(body), " ")
}

// AmendedEntries returns the terms whose definition changed or that were
// removed, comparing before and after. A new term is an addition, not an
// amendment. A rename shows up as a removal of the old term.
func AmendedEntries(before, after []Entry) []string {
	afterBodies := make(map[string]string, len(after))
	for _, entry := range after {
		afterBodies[entry.Term] = entry.Body
	}
	var terms []string
	for _, entry := range before {
		body, ok := afterBodies[entry.Term]
		if !ok || body != entry.Body {
			terms = append(terms, entry.Term)
		}
	}
	return terms
}

// Violation describes an edit to a high-level doc that no accepted change
// declared.
type Violation struct {
	// Doc is the configured name, such as architecture or glossary.
	Doc string
	// Path is the project-relative file.
	Path string
	// Terms are the changed or removed entries for an entries guard. It is
	// empty for a file guard.
	Terms []string
}

// Guard compares a high-level doc before and after and reports a violation
// unless an allowed change amends it. allowed means some change lists the doc
// in amends and has acceptable acceptance fields. The same function backs
// `check` and the final gate, so they cannot disagree.
func Guard(name string, cfg config.HighLevelDoc, before, after []byte, allowed bool) (Violation, bool) {
	if bytes.Equal(before, after) {
		return Violation{}, false
	}
	switch cfg.Guard {
	case config.GuardOff:
		return Violation{}, false
	case config.GuardEntries:
		if allowed {
			return Violation{}, false
		}
		terms := AmendedEntries(Entries(string(before)), Entries(string(after)))
		if len(terms) == 0 {
			return Violation{}, false
		}
		return Violation{Doc: name, Path: cfg.Path, Terms: terms}, true
	default:
		// An unset guard behaves like file, the config default.
		if allowed {
			return Violation{}, false
		}
		return Violation{Doc: name, Path: cfg.Path}, true
	}
}

// IsStarter reports whether before is absent or still holds the starter its
// doc template renders, once whitespace is ignored. A rumdl reflow or CRLF line
// endings leave the doc a starter; any real content ends the exemption.
func IsStarter(before, starter []byte) bool {
	if len(before) == 0 {
		return true
	}
	return slices.EqualFunc(bytes.Fields(before), bytes.Fields(starter), bytes.Equal)
}

// GuardOnDisk applies a configured guard to a doc whose after copy lives on
// disk. The caller reads before from the revision it is comparing against. A
// starter doc is skipped until its first real fill: before is absent or still
// matches the configured template once whitespace is ignored. A doc with no
// template has no starter and is always guarded. A missing after copy counts as
// empty content, so a deleted doc compares as all removals. Reading both sides
// here keeps check and the final gate on one load path as well as one rule.
func GuardOnDisk(
	name string,
	cfg config.HighLevelDoc,
	before []byte,
	afterPath string,
	allowed bool,
) (Violation, bool, error) {
	if cfg.Template != "" {
		starter, err := templates.HighLevelStarter(name, cfg.Template)
		if err != nil {
			return Violation{}, false, fmt.Errorf(
				"render docs.high_level.%s starter: %w",
				name,
				err,
			)
		}
		if IsStarter(before, starter) {
			return Violation{}, false, nil
		}
	}
	after, err := os.ReadFile(afterPath) //nolint:gosec // path comes from config
	if errors.Is(err, fs.ErrNotExist) {
		after = nil
	} else if err != nil {
		if pathErr, ok := errors.AsType[*fs.PathError](err); ok {
			err = pathErr.Err
		}
		return Violation{}, false, fmt.Errorf("read %s: %w", cfg.Path, err)
	}
	violation, blocked := Guard(name, cfg, before, after, allowed)
	return violation, blocked, nil
}

// Message renders a violation for a check finding or a final gate issue.
func (v Violation) Message() string {
	if len(v.Terms) == 0 {
		return fmt.Sprintf(
			"%s is guarded; an accepted change must list %s in amends",
			v.Path,
			v.Doc,
		)
	}
	return fmt.Sprintf(
		"%s terms %s changed or removed; an accepted change must list %s in amends",
		v.Path,
		strings.Join(v.Terms, ", "),
		v.Doc,
	)
}
