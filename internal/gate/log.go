package gate

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

// LogCheck is one check recovered from a verify log written by Result.Log.
// It holds only what the section header says; the command and output that
// follow are ignored.
type LogCheck struct {
	// Name is the check's configured name.
	Name string
	// Status is the check's outcome.
	Status Status
	// Duration is how long the check ran. A reused check reports zero because
	// it did not run this time; Reuse says where its pass came from.
	Duration time.Duration
	// Reuse is the note a reused pass printed, such as
	// "reused from gate at 19:18:03, ran 1m50s". It is empty for a live run.
	Reuse string
	// Mode is "fresh" or "cached" for an opted-in check, and empty otherwise.
	Mode string
}

// logHeaderPattern matches one check header Result.Log writes, such as
// "### test (passed, 4.1s)", "### race (passed, fresh, 1m40s)", or
// "### lint (passed, reused from gate at 19:18:03, ran 1m50s)". The name is
// greedy so a name that holds a parenthesis still splits at the status.
var logHeaderPattern = regexp.MustCompile(`^### (.+) \((passed|failed|skipped)(?:, (.+))?\)$`)

// logModes are the mode words a header prints before the duration or reuse note.
var logModes = []string{ModeFresh, ModeCached}

// ParseLog reads the check headers a verify log holds, in log order. A log
// written before the header format yields no checks rather than an error, and
// only a heading in the checks section that follows a blank line and matches
// the writer's strict shape is read, so ordinary output is skipped. A header
// with an unreadable duration fails the parse.
func ParseLog(log string) ([]LogCheck, error) {
	checks := make([]LogCheck, 0, strings.Count(log, "\n### "))
	inChecks := false
	afterBlank := false
	for raw := range strings.SplitSeq(log, "\n") {
		line := strings.TrimSuffix(raw, "\r")
		if line == "## Checks" {
			inChecks = true
			afterBlank = false
			continue
		}
		if line == "## Files changed by checks" {
			inChecks = false
			continue
		}
		if !inChecks {
			continue
		}
		blankBefore := afterBlank
		afterBlank = line == ""
		if !blankBefore {
			continue
		}
		match := logHeaderPattern.FindStringSubmatch(line)
		if match == nil {
			continue
		}
		check := LogCheck{
			Name:   match[1],
			Status: Status(match[2]),
		}
		if detail := match[3]; detail != "" {
			for _, mode := range logModes {
				if rest, ok := strings.CutPrefix(detail, mode+", "); ok {
					check.Mode = mode
					detail = rest
					break
				}
			}
			if strings.HasPrefix(detail, "reused") {
				check.Reuse = detail
			} else {
				duration, err := time.ParseDuration(detail)
				if err != nil {
					return nil, fmt.Errorf("parse verify log: check %q duration %q: %w", check.Name, detail, err)
				}
				check.Duration = duration
			}
		}
		checks = append(checks, check)
	}
	return checks, nil
}
