// Package provenance owns the commit trailer vocabulary that writers and
// readers of history share. It imports nothing from the rest of the project.
package provenance

import (
	"path"
	"regexp"
	"strconv"
	"strings"
)

// Trailer keys. Every key names one fact about the change a commit belongs to.
const (
	KeyChange = "Change"
	KeyADR    = "ADR"
	KeyPhase  = "Phase"
	KeyTask   = "Task"
	KeyTicket = "Ticket"
)

// Trailers is what a commit says about its change. Each slice keeps the order
// values were added and drops duplicates.
type Trailers struct {
	Changes []string // slugs, deduped, in order
	ADRs    []string // paths as written
	Phases  []string
	Tasks   []Task
	Tickets []string
}

// Task names one task in a change. Number is the 1-based task number across the
// whole change, and Text is the first sentence of the task, capped.
type Task struct {
	Number int
	Text   string
}

var (
	trailerLineRe = regexp.MustCompile(`^(Change|ADR|Phase|Task|Ticket):[ \t]+(.+)$`)
	listMarkerRe  = regexp.MustCompile(`^(?:[-*+]|[0-9]+[.)])[ \t]+`)
	taskValueRe   = regexp.MustCompile(`^([0-9]+)(?:[ \t]*\((.*)\))?$`)
	prNumberRe    = regexp.MustCompile(`\(#([0-9]+)\)[ \t]*$`)
)

// Format renders a trailer block, one keyed line per value, in key order. Empty
// values are skipped and duplicates are dropped. It returns no trailing newline
// so a caller can place the block wherever the message needs it.
func Format(t Trailers) string {
	var lines []string
	seenValues := make(map[string]map[string]bool)
	addValues := func(key string, values []string) {
		seen := seenValues[key]
		if seen == nil {
			seen = make(map[string]bool, len(values))
			seenValues[key] = seen
		}
		for _, value := range values {
			value = strings.TrimSpace(value)
			if value == "" || seen[value] {
				continue
			}
			seen[value] = true
			lines = append(lines, key+": "+value)
		}
	}

	addValues(KeyChange, t.Changes)
	addValues(KeyADR, t.ADRs)
	addValues(KeyPhase, t.Phases)

	seenTasks := make(map[int]bool, len(t.Tasks))
	for _, task := range t.Tasks {
		if seenTasks[task.Number] {
			continue
		}
		seenTasks[task.Number] = true
		line := KeyTask + ": " + strconv.Itoa(task.Number)
		if text := strings.TrimSpace(task.Text); text != "" {
			line += " (" + text + ")"
		}
		lines = append(lines, line)
	}

	addValues(KeyTicket, t.Tickets)
	return strings.Join(lines, "\n")
}

// Parse reads every line of a message, not only git's final trailer block, so
// it understands GitHub's default squash message as well as one git wrote. A
// leading list marker is allowed. Values are deduped in order; tasks are keyed
// by number.
func Parse(message string) Trailers {
	var trailers Trailers
	seenValues := make(map[string]map[string]bool)
	addValue := func(key, value string, dest *[]string) {
		seen := seenValues[key]
		if seen == nil {
			seen = make(map[string]bool)
			seenValues[key] = seen
		}
		if value == "" || seen[value] {
			return
		}
		seen[value] = true
		*dest = append(*dest, value)
	}
	taskIndexes := make(map[int]int)

	for line := range strings.SplitSeq(message, "\n") {
		line = listMarkerRe.ReplaceAllString(strings.TrimSpace(line), "")
		match := trailerLineRe.FindStringSubmatch(line)
		if match == nil {
			continue
		}
		key := match[1]
		value := strings.TrimSpace(match[2])
		switch key {
		case KeyChange:
			addValue(key, value, &trailers.Changes)
		case KeyADR:
			addValue(key, value, &trailers.ADRs)
		case KeyPhase:
			addValue(key, value, &trailers.Phases)
		case KeyTicket:
			addValue(key, value, &trailers.Tickets)
		case KeyTask:
			task, ok := parseTask(value)
			if !ok {
				continue
			}
			if index, found := taskIndexes[task.Number]; found {
				if trailers.Tasks[index].Text == "" {
					trailers.Tasks[index].Text = task.Text
				}
				continue
			}
			taskIndexes[task.Number] = len(trailers.Tasks)
			trailers.Tasks = append(trailers.Tasks, task)
		}
	}
	return trailers
}

// IsTrailerLine reports whether line is a provenance trailer line: one of the
// keys followed by a non-empty value, optionally after a list marker. It is the
// same test Parse uses, so a reader that hides trailers keeps exactly the lines
// Parse consumes.
func IsTrailerLine(line string) bool {
	line = listMarkerRe.ReplaceAllString(strings.TrimSpace(line), "")
	return trailerLineRe.MatchString(line)
}

// Slugs returns the ADR slugs a commit's trailers name: its Change values, then
// the .md file stem of each ADR path. The stem is the key because a moved ADR
// keeps it while its path changes. Values are deduped in order.
func (t Trailers) Slugs() []string {
	slugs := make([]string, 0, len(t.Changes)+len(t.ADRs))
	seen := make(map[string]bool, cap(slugs))
	add := func(slug string) {
		slug = strings.TrimSpace(slug)
		if slug == "" || seen[slug] {
			return
		}
		seen[slug] = true
		slugs = append(slugs, slug)
	}
	for _, change := range t.Changes {
		add(change)
	}
	for _, adr := range t.ADRs {
		if !strings.HasSuffix(adr, ".md") {
			continue
		}
		add(strings.TrimSuffix(path.Base(adr), ".md"))
	}
	return slugs
}

// parseTask reads "4 (Scan commit bodies)" or a bare "4".
func parseTask(value string) (Task, bool) {
	match := taskValueRe.FindStringSubmatch(value)
	if match == nil {
		return Task{}, false
	}
	number, err := strconv.Atoi(match[1])
	if err != nil {
		return Task{}, false
	}
	return Task{Number: number, Text: strings.TrimSpace(match[2])}, true
}

// PRNumber returns the number in a trailing "(#123)" on a squash subject. It
// reads the last one when the subject carries more than one.
func PRNumber(subject string) (int, bool) {
	match := prNumberRe.FindStringSubmatch(subject)
	if match == nil {
		return 0, false
	}
	number, err := strconv.Atoi(match[1])
	if err != nil {
		return 0, false
	}
	return number, true
}
