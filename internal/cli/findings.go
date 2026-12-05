package cli

import (
	"fmt"
	"io"
)

// findingLine is one finding ready to print. Rel is preferred over Path when
// both are set, so a docs finding that already knows its project-relative path
// does not resolve it again.
type findingLine struct {
	Path     string
	Rel      string
	Rule     string
	Severity string
	Message  string
	Fix      string
}

// groupThreshold is how many warnings must share a rule and message before
// they collapse into one count line.
const groupThreshold = 5

// printFindings writes findings and returns the error and warning counts.
// Errors always print one per file, because each one blocks. Warnings sharing
// a rule and message collapse into one count line when there are at least
// groupThreshold and verbose is false; verbose prints every finding.
func printFindings(w io.Writer, dir string, findings []findingLine, verbose bool) (int, int) {
	counts := make(map[string]int, len(findings))
	fixes := make(map[string]string, len(findings))
	if !verbose {
		for _, finding := range findings {
			if finding.Severity == "error" {
				continue
			}
			key := findingGroupKey(finding)
			counts[key]++
			if _, ok := fixes[key]; !ok {
				fixes[key] = finding.Fix
			}
		}
	}

	errorsFound, warnings := 0, 0
	printed := make(map[string]bool, len(counts))
	for _, finding := range findings {
		if finding.Severity == "error" {
			errorsFound++
			writef(w, "%s: error: %s: %s\n", findingPlace(dir, finding), finding.Rule, finding.Message)
			continue
		}
		warnings++
		key := findingGroupKey(finding)
		if verbose || counts[key] < groupThreshold {
			writef(w, "%s: warn: %s: %s\n", findingPlace(dir, finding), finding.Rule, finding.Message)
			continue
		}
		if printed[key] {
			continue
		}
		printed[key] = true
		writef(w, "warn: %s: %d docs have %s%s\n",
			finding.Rule,
			counts[key],
			finding.Message,
			groupedFix(fixes[key]),
		)
	}
	return errorsFound, warnings
}

// findingGroupKey names the warnings that can collapse into one line.
func findingGroupKey(finding findingLine) string {
	return finding.Rule + "\x00" + finding.Message
}

// findingPlace prints the relative path a finding points at.
func findingPlace(dir string, finding findingLine) string {
	if finding.Rel != "" {
		return finding.Rel
	}
	return relative(dir, finding.Path)
}

// groupedFix names the command a grouped warning line says clears it.
func groupedFix(fix string) string {
	if fix == "" {
		return " (--verbose lists them)"
	}
	return fmt.Sprintf(" (fix: %s; --verbose lists them)", fix)
}
