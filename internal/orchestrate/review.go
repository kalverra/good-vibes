package orchestrate

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/kalverra/good-vibes/internal/frontmatter"
	"github.com/kalverra/good-vibes/internal/gate"
)

// Verdict is one reviewer's answer, read from its verdict file.
type Verdict struct {
	// Reviewer names the role that wrote the file.
	Reviewer string
	// Approved is true only for a clean approve with no blockers.
	Approved bool
	// Blockers send the task back to the worker.
	Blockers []string
	// Nits are recorded on the handoff, not acted on.
	Nits []string
	// Path is the verdict file.
	Path string
}

// ParseVerdict reads a reviewer's verdict file. The front matter must say
// approve or changes; findings are lines labeled blocker or nit.
func ParseVerdict(path, fallbackReviewer string) (Verdict, error) {
	content, err := os.ReadFile(path) //nolint:gosec // path is built from the run folder
	if err != nil {
		return Verdict{}, fmt.Errorf("read verdict: %w", err)
	}
	header, body, ok := frontmatter.Split(content)
	if !ok {
		return Verdict{}, fmt.Errorf("%s has no YAML front matter with a verdict", path)
	}
	var meta struct {
		Verdict  string `yaml:"verdict"`
		Reviewer string `yaml:"reviewer"`
	}
	if err := yaml.NewDecoder(bytes.NewReader(header)).Decode(&meta); err != nil {
		return Verdict{}, fmt.Errorf("%s: parse verdict front matter: %w", path, err)
	}
	verdict := strings.ToLower(strings.TrimSpace(meta.Verdict))
	if verdict != "approve" && verdict != "changes" {
		return Verdict{}, fmt.Errorf("%s: verdict must be approve or changes, got %q", path, meta.Verdict)
	}
	reviewer := strings.TrimSpace(meta.Reviewer)
	if reviewer == "" {
		reviewer = fallbackReviewer
	}
	result := Verdict{Reviewer: reviewer, Path: path}
	inFence := false
	// current is the finding that indented lines continue. It is nil after any
	// line that cannot continue a finding.
	var current *string
	for raw := range strings.SplitSeq(string(body), "\n") {
		line := strings.TrimRight(raw, "\r")
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
			current = nil
			continue
		}
		if inFence {
			continue
		}
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			current = nil
			continue
		}
		bullet := isBullet(trimmed)
		if bullet {
			// A bullet starts a new item, so it cannot continue the last one.
			current = nil
		}
		text := trimmed
		if bullet {
			text = strings.TrimSpace(text[2:])
		}
		switch {
		case hasLabel(text, "blocker"):
			result.Blockers = append(result.Blockers, trimLabel(text, "blocker"))
			current = &result.Blockers[len(result.Blockers)-1]
			continue
		case hasLabel(text, "nit"):
			result.Nits = append(result.Nits, trimLabel(text, "nit"))
			current = &result.Nits[len(result.Nits)-1]
			continue
		}
		if current != nil && isIndented(line) {
			*current += " " + trimmed
			continue
		}
		current = nil
	}
	if verdict == "changes" && len(result.Blockers) == 0 {
		result.Blockers = append(result.Blockers, "reviewer requested changes; see "+path)
	}
	result.Approved = verdict == "approve" && len(result.Blockers) == 0
	return result, nil
}

// isBullet reports whether a trimmed line starts a Markdown bullet.
func isBullet(line string) bool {
	if len(line) < 2 || line[1] != ' ' {
		return false
	}
	return line[0] == '-' || line[0] == '*' || line[0] == '+'
}

// isIndented reports whether a line starts with a space or a tab.
func isIndented(line string) bool {
	return line != "" && (line[0] == ' ' || line[0] == '\t')
}

// hasLabel reports whether a line starts with a finding label.
func hasLabel(line, label string) bool {
	return strings.HasPrefix(strings.ToLower(line), label+":")
}

// trimLabel returns the text after a finding label.
func trimLabel(line, label string) string {
	rest := strings.TrimSpace(line[len(label)+1:])
	if rest == "" {
		return "(no detail)"
	}
	return rest
}

// mergeFeedback writes the worker's next prompt feedback from verification and
// review. It is also the file the worker can read directly. label names the
// task, phase, or integration, and repeated adds the note for a failure that
// came back unchanged.
func mergeFeedback(label string, verification gate.Result, verdicts []Verdict, repeated bool) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Feedback for %s\n", label)
	if !verification.Passed() {
		b.WriteString("\n## Verify failed\n\n")
		if repeated {
			b.WriteString("This is the same failure as your last attempt. Your last change did not fix it.\n\n")
		}
		b.WriteString(verification.Feedback(0))
		writeFeedbackExtras(&b, verification)
	}
	if len(verdicts) > 0 {
		b.WriteString("\n## Review\n")
		for i, verdict := range verdicts {
			fmt.Fprintf(&b, "\n### Reviewer %d: %s\n", i+1, verdict.Reviewer)
			for _, blocker := range verdict.Blockers {
				fmt.Fprintf(&b, "- blocker: %s\n", blocker)
			}
			for _, nit := range verdict.Nits {
				fmt.Fprintf(&b, "- nit: %s\n", nit)
			}
			if len(verdict.Blockers) == 0 && len(verdict.Nits) == 0 {
				b.WriteString("Approved with no findings.\n")
			}
		}
	}
	return strings.TrimSpace(b.String()) + "\n"
}

// writeFeedbackExtras adds the one-line notes for skipped checks and files the
// fix step changed.
func writeFeedbackExtras(b *strings.Builder, verification gate.Result) {
	if skipped := verification.Skipped(); len(skipped) > 0 {
		names := make([]string, 0, len(skipped))
		for _, check := range skipped {
			names = append(names, check.Name+" (no matching files)")
		}
		fmt.Fprintf(b, "\nSkipped: %s\n", strings.Join(names, ", "))
	}
	if len(verification.Fixed) > 0 {
		fmt.Fprintf(b, "\nFix changed: %s\n", strings.Join(verification.Fixed, ", "))
	}
}

// blockers counts the findings that must be fixed.
func blockers(verdicts []Verdict) []string {
	var found []string
	for _, verdict := range verdicts {
		found = append(found, verdict.Blockers...)
	}
	return found
}

// requireVerdict reads a verdict or turns a missing or malformed file into a
// blocker, so a task goes back instead of being approved on silence.
func requireVerdict(path, reviewer string) Verdict {
	verdict, err := ParseVerdict(path, reviewer)
	if err == nil {
		return verdict
	}
	reason := "reviewer wrote no verdict file"
	if !errors.Is(err, os.ErrNotExist) {
		reason = "reviewer wrote an unreadable verdict: " + err.Error()
	}
	return Verdict{
		Reviewer: reviewer,
		Blockers: []string{reason},
		Path:     path,
	}
}
