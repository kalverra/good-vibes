package orchestrate

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/kalverra/good-vibes/internal/docs"
	"github.com/kalverra/good-vibes/internal/frontmatter"
	"github.com/kalverra/good-vibes/internal/gate"
)

// DocVerdict is one final reviewer's answer for a doc on the impact list.
type DocVerdict struct {
	// Path is the project-relative doc path.
	Path string `json:"path"`
	// Stale is true when the diff makes the doc wrong.
	Stale bool `json:"stale,omitempty"`
	// Reason says why the doc still holds, or what is wrong and the fix.
	Reason string `json:"reason,omitempty"`
}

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
	// Docs are the final reviewer's verdicts for docs on the impact list.
	Docs []DocVerdict
	// Path is the verdict file.
	Path string
}

// Verdict section names. Every other section, including a legacy Findings
// heading, holds issue bullets.
const (
	verdictSectionIntent = "intent"
	verdictSectionGood   = "good"
	verdictSectionDocs   = "docs checked"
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
	result.Intent, result.Good, result.Issues, result.Docs = parseVerdictBody(string(body))
	if verdict == "changes" && len(result.Issues) == 0 {
		result.Issues = append(result.Issues, "reviewer requested changes; see "+path)
	}
	result.Approved = verdict == "approve" && len(result.Issues) == 0
	return result, nil
}

// parseVerdictBody reads the body by level-two headings. Intent lines join
// into one sentence, Good holds bullets to keep, Bad (or a legacy Findings)
// holds the issues, and Docs checked holds doc verdicts. A legacy blocker or
// nit label under any section other than Good and Docs checked becomes an issue
// too.
func parseVerdictBody(body string) (string, []string, []string, []DocVerdict) {
	var intentLines, good, issues []string
	var docs []DocVerdict
	section := ""
	inFence := false
	// current points at the list item an indented line continues: 0 none,
	// 1 good, 2 issues, 3 docs.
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
			if section == verdictSectionDocs {
				doc, ok := parseDocVerdict(text)
				if !ok {
					continue
				}
				docs = append(docs, doc)
				current = 3
				continue
			}
			switch {
			case hasLabel(text, "blocker"):
				text = trimLabel(text, "blocker")
				issues = append(issues, text)
			case hasLabel(text, "nit"):
				text = trimLabel(text, "nit")
				issues = append(issues, text)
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
		case 3:
			if len(docs) > 0 {
				docs[len(docs)-1].Reason += " " + trimmed
			}
		}
	}
	return strings.Join(intentLines, " "), good, issues, docs
}

// parseDocVerdict reads one `## Docs checked` bullet. The path may be in
// backticks, a dash or colon separates it from `still true` or `stale`, and the
// reason follows a colon. An unreadable bullet reports false so the reviewer is
// asked again instead of the doc being judged on a guess.
func parseDocVerdict(text string) (DocVerdict, bool) {
	text = strings.TrimSpace(text)
	if text == "" {
		return DocVerdict{}, false
	}
	var pathText, rest string
	if strings.HasPrefix(text, "`") {
		end := strings.Index(text[1:], "`")
		if end < 0 {
			return DocVerdict{}, false
		}
		pathText = text[1 : 1+end]
		rest = text[1+end+1:]
	} else {
		spaceCut := strings.IndexAny(text, " \t")
		sepCut := strings.IndexAny(text, ":—–")
		cut := spaceCut
		if sepCut >= 0 && (cut < 0 || sepCut < cut) {
			cut = sepCut
		}
		if cut < 0 {
			return DocVerdict{}, false
		}
		pathText = text[:cut]
		rest = text[cut:]
	}
	pathText = path.Clean(strings.TrimSpace(pathText))
	if pathText == "" || pathText == "." {
		return DocVerdict{}, false
	}
	rest = strings.TrimLeft(strings.TrimSpace(rest), "-—–:. \t")
	lower := strings.ToLower(rest)
	var stale bool
	switch {
	case strings.HasPrefix(lower, "still true"):
		rest = rest[len("still true"):]
	case strings.HasPrefix(lower, "stale"):
		stale = true
		rest = rest[len("stale"):]
	default:
		return DocVerdict{}, false
	}
	reason := strings.TrimLeft(strings.TrimSpace(rest), "-—–:. \t")
	if reason == "" {
		return DocVerdict{}, false
	}
	return DocVerdict{Path: pathText, Stale: stale, Reason: reason}, true
}

// parseDocVerdictFile reads a doc re-ask file. It keeps only `## Docs checked`
// and drops everything else, so a re-ask that also writes a verdict or `## Bad`
// bullets cannot change the reviewer's approve or changes answer.
func parseDocVerdictFile(path, reviewer string) Verdict {
	verdict := Verdict{Reviewer: reviewer, Path: path}
	content, err := os.ReadFile(path) //nolint:gosec // path is built from the run folder
	if err != nil {
		return verdict
	}
	_, body, _ := frontmatter.Split(content)
	_, _, _, verdict.Docs = parseVerdictBody(string(body))
	return verdict
}

// applyDocVerdicts keeps the doc verdicts for docs on the impact list and
// turns a stale one into a `[Docs]` issue. When the final reviewer template
// does not render .ImpactDocs, the reviewer was never asked for doc verdicts,
// so its docs are left unjudged and a stale line cannot reject the change.
func applyDocVerdicts(verdicts []Verdict, impact []docs.ImpactDoc, asked bool) {
	if !asked {
		for i := range verdicts {
			verdicts[i].Docs = nil
		}
		return
	}
	listed := make(map[string]bool, len(impact))
	for _, doc := range impact {
		listed[doc.Rel] = true
	}
	for i := range verdicts {
		verdict := &verdicts[i]
		byPath := make(map[string]DocVerdict, len(verdict.Docs))
		order := make([]string, 0, len(verdict.Docs))
		for _, doc := range verdict.Docs {
			if !listed[doc.Path] {
				continue
			}
			if _, ok := byPath[doc.Path]; !ok {
				order = append(order, doc.Path)
			}
			byPath[doc.Path] = doc
		}
		sort.Strings(order)
		kept := make([]DocVerdict, 0, len(order))
		stale := false
		for _, rel := range order {
			doc := byPath[rel]
			kept = append(kept, doc)
			if !doc.Stale {
				continue
			}
			stale = true
			verdict.Issues = append(verdict.Issues, "[Docs] "+doc.Path+" — "+doc.Reason)
		}
		verdict.Docs = kept
		if stale {
			verdict.Approved = false
		}
	}
}

// missingImpactDocs returns the impact docs that have no readable verdict in
// the list, in impact order.
func missingImpactDocs(verdicts []DocVerdict, impact []docs.ImpactDoc) []docs.ImpactDoc {
	given := make(map[string]bool, len(verdicts))
	for _, doc := range verdicts {
		given[doc.Path] = true
	}
	var missing []docs.ImpactDoc
	for _, doc := range impact {
		if given[doc.Rel] {
			continue
		}
		missing = append(missing, doc)
	}
	return missing
}

// missingDocIssues adds one issue per reviewer whose docs are still without a
// readable verdict after the re-ask. The doc stays out of the reviewer's Doc
// verdicts, so the record marks it not judged. The issue names the verdict's
// own reviewer, so a docs pass reads as docs:<spec> rather than a code
// reviewer's number.
func missingDocIssues(verdicts []Verdict, impact []docs.ImpactDoc) {
	for i := range verdicts {
		verdict := &verdicts[i]
		missing := missingImpactDocs(verdict.Docs, impact)
		if len(missing) == 0 {
			continue
		}
		paths := make([]string, 0, len(missing))
		for _, doc := range missing {
			paths = append(paths, doc.Rel)
		}
		label := verdict.Reviewer
		if label == "" {
			label = fmt.Sprintf("reviewer %d", i+1)
		}
		verdict.Issues = append(verdict.Issues, fmt.Sprintf(
			"[Docs] %s gave no verdict for %s; check them against the diff",
			label,
			strings.Join(paths, ", "),
		))
		verdict.Approved = false
	}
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
// task, phase, or integration, and note adds the note for a failure that came
// back unchanged or followed a turn that changed nothing.
func mergeFeedback(label string, verification gate.Result, verdicts []Verdict, note failureNote) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Feedback for %s\n", label)
	if !verification.Passed() {
		b.WriteString("\n## Verify failed\n\n")
		switch note {
		case failureRepeated:
			b.WriteString("This is the same failure as your last attempt. Your last change did not fix it.\n\n")
		case failureUnchanged:
			b.WriteString("Your last turn changed nothing, so this is still the same failure. " +
				"Change something that addresses it, or write the blocker request if you cannot.\n\n")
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

// writeFeedbackExtras adds the one-line notes for skipped checks and the paths
// each fixing check's original run changed.
func writeFeedbackExtras(b *strings.Builder, verification gate.Result) {
	if skipped := verification.Skipped(); len(skipped) > 0 {
		names := make([]string, 0, len(skipped))
		for _, check := range skipped {
			names = append(names, check.Name+" (no matching files)")
		}
		fmt.Fprintf(b, "\nSkipped: %s\n", strings.Join(names, ", "))
	}
	for _, check := range verification.Checks {
		if len(check.Changed) > 0 {
			fmt.Fprintf(b, "\n%s changed: %s\n", check.Name, strings.Join(check.Changed, ", "))
		}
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
