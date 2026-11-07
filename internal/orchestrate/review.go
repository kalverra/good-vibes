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
	// Approved is true only for a clean approve with no issues.
	Approved bool
	// Intent summarizes what the change does and whether it matches the design.
	Intent string
	// Good names patterns or decisions the worker should keep.
	Good []string
	// Issues are the findings the worker must fix. Any issue rejects approval.
	Issues []string
	// Path is the verdict file.
	Path string

	// Blockers and Nits keep the old two-tier findings for readers that have
	// not moved to Issues yet. New verdicts fill only Issues; legacy labeled
	// bullets also fill these so an older display still shows a count.
	Blockers []string
	Nits     []string
}

// Verdict section names. Every other section, including a legacy Findings
// heading, holds issue bullets.
const (
	verdictSectionIntent = "intent"
	verdictSectionGood   = "good"
)

// ParseVerdict reads a reviewer's verdict file. The front matter must say
// approve or changes. Findings are the bullets under Bad or, from an older
// prompt, lines labeled blocker or nit.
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
	result.Intent, result.Good, result.Issues, result.Blockers, result.Nits = parseVerdictBody(string(body))
	if verdict == "changes" && len(result.Issues) == 0 {
		result.Issues = append(result.Issues, "reviewer requested changes; see "+path)
	}
	result.Approved = verdict == "approve" && len(result.Issues) == 0
	return result, nil
}

// parseVerdictBody reads the body by level-two headings. Intent lines join
// into one sentence, Good holds bullets to keep, and Bad (or a legacy
// Findings) holds the issues. A legacy blocker or nit label under any section
// other than Good becomes an issue too.
func parseVerdictBody(body string) (string, []string, []string, []string, []string) {
	var intentLines, good, issues, blockers, nits []string
	section := ""
	inFence := false
	// current points at the list item an indented line continues: 0 none,
	// 1 good, 2 issues.
	current := 0
	for raw := range strings.SplitSeq(body, "\n") {
		line := strings.TrimRight(raw, "\r")
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			// A fence inside a finding is skipped, not treated as a new item
			// and not treated as a heading.
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		if heading, ok := levelTwoHeading(trimmed); ok {
			section = heading
			current = 0
			continue
		}
		if strings.HasPrefix(trimmed, "#") {
			section = ""
			current = 0
			continue
		}
		if trimmed == "" {
			current = 0
			continue
		}
		if section == verdictSectionIntent {
			intentLines = append(intentLines, trimmed)
			continue
		}
		if isBullet(trimmed) {
			text := strings.TrimSpace(trimmed[2:])
			current = 0
			if section == verdictSectionGood {
				if isPlaceholder(text) {
					continue
				}
				good = append(good, text)
				current = 1
				continue
			}
			switch {
			case hasLabel(text, "blocker"):
				text = trimLabel(text, "blocker")
				issues = append(issues, text)
				blockers = append(blockers, text)
			case hasLabel(text, "nit"):
				text = trimLabel(text, "nit")
				issues = append(issues, text)
				nits = append(nits, text)
			default:
				if isPlaceholder(text) {
					continue
				}
				issues = append(issues, text)
			}
			current = 2
			continue
		}
		if !isIndented(line) {
			current = 0
			continue
		}
		switch current {
		case 1:
			if len(good) > 0 {
				good[len(good)-1] += " " + trimmed
			}
		case 2:
			if len(issues) > 0 {
				issues[len(issues)-1] += " " + trimmed
			}
		}
	}
	return strings.Join(intentLines, " "), good, issues, blockers, nits
}

// levelTwoHeading returns a normalized level-two heading name.
func levelTwoHeading(line string) (string, bool) {
	if !strings.HasPrefix(line, "## ") {
		return "", false
	}
	return strings.ToLower(strings.TrimSpace(line[len("## "):])), true
}

// isPlaceholder reports a bullet that says there is nothing to list.
func isPlaceholder(text string) bool {
	value := strings.ToLower(strings.TrimSpace(lineWithoutTrailingPeriod(text)))
	return value == "none" || value == "n/a" || value == "na"
}

// lineWithoutTrailingPeriod drops one trailing period from a placeholder.
func lineWithoutTrailingPeriod(text string) string {
	return strings.TrimSuffix(strings.TrimSpace(text), ".")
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
			writeVerdictFeedback(&b, verdict)
		}
	}
	return strings.TrimSpace(b.String()) + "\n"
}

// writeVerdictFeedback renders one reviewer's intent, good patterns, and issues.
func writeVerdictFeedback(b *strings.Builder, verdict Verdict) {
	if intent := strings.TrimSpace(verdict.Intent); intent != "" {
		fmt.Fprintf(b, "\n**Intent:** %s\n", intent)
	}
	if len(verdict.Good) > 0 {
		b.WriteString("\n**Good, keep these:**\n")
		for _, good := range verdict.Good {
			fmt.Fprintf(b, "- %s\n", good)
		}
	}
	if len(verdict.Issues) == 0 {
		b.WriteString("\nApproved with no issues.\n")
		return
	}
	b.WriteString("\n### Issues to fix\n\n")
	for _, issue := range verdict.Issues {
		fmt.Fprintf(b, "- %s\n", issue)
	}
	b.WriteString("\nFix every issue above across the change. Keep the good patterns the reviewer named.\n")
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

// issues counts the findings that must be fixed.
func issues(verdicts []Verdict) []string {
	var found []string
	for _, verdict := range verdicts {
		found = append(found, verdict.Issues...)
	}
	return found
}

// requireVerdict reads a verdict or turns a missing or malformed file into an
// issue, so a task goes back instead of being approved on silence.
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
		Issues:   []string{reason},
		Path:     path,
	}
}
