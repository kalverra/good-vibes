package analyze

import (
	"fmt"
	"path"
	"regexp"
	"strconv"
	"strings"

	"github.com/kalverra/good-vibes/internal/frontmatter"
	"github.com/kalverra/good-vibes/internal/orchestrate"
)

// Review scopes. They match the scopes the orchestrate package writes in prompt
// names.
const (
	scopeTask    = "task"
	scopePhase   = "phase"
	scopeHandoff = "handoff"
	scopeFinal   = "final"
)

// Finding is one reviewer issue split into the parts the analysis can count.
type Finding struct {
	Run      string `json:"run"`
	Change   string `json:"change"`
	File     string `json:"file"`
	Reviewer string `json:"reviewer,omitempty"`
	Scope    string `json:"scope"`
	Phase    int    `json:"phase,omitempty"`
	Task     int    `json:"task,omitempty"`
	Round    int    `json:"round,omitempty"`
	Category string `json:"category,omitempty"`
	Path     string `json:"path,omitempty"`
	Line     int    `json:"line,omitempty"`
	Rule     string `json:"rule"`
	Fix      string `json:"fix,omitempty"`
	At       string `json:"at,omitempty"`

	// tokens is the normalized rule text used for clustering.
	tokens map[string]bool
	// taskKey names the work unit a round belongs to.
	taskKey string
}

// reviewMeta is the part of a review file's name that says what was reviewed.
type reviewMeta struct {
	name     string
	scope    string
	phase    int
	task     int
	round    int
	reviewer int
}

// reviewerName is the fallback name when the verdict omits its reviewer.
func (m reviewMeta) reviewerName() string {
	if m.reviewer > 0 {
		return fmt.Sprintf("reviewer-%d", m.reviewer)
	}
	return "reviewer"
}

// phaseForTask fills a task review's phase from the run's checkpoints.
func (m reviewMeta) phaseForTask(taskPhase map[int]int) int {
	if m.phase != 0 || m.task == 0 {
		return m.phase
	}
	return taskPhase[m.task]
}

// parseFinding splits one issue bullet. The current grammar starts with a
// bracketed category and an em dash before the rule; the legacy grammar starts
// with a blocker or nit label that ParseVerdict already removed. A bullet that
// does not fit keeps its whole text as the rule and reports no path.
func parseFinding(text, label string, meta reviewMeta, run *orchestrate.Run, reviewer, at string) Finding {
	finding := Finding{
		Run:      run.ID,
		Change:   run.Slug,
		Reviewer: reviewer,
		Scope:    meta.scope,
		Phase:    meta.phase,
		Task:     meta.task,
		Round:    meta.round,
		At:       at,
		File:     run.ID + "/" + meta.name,
	}
	text = strings.TrimSpace(text)
	var body string
	if match := currentFindingPattern.FindStringSubmatch(text); match != nil {
		finding.Category = strings.TrimSpace(match[1])
		body = strings.TrimSpace(match[2])
		if location, rest, ok := splitLocation(body); ok {
			finding.Path, finding.Line = splitPathLine(location)
			body = rest
		}
	} else {
		finding.Category = label
		body = text
		if found, line, ok := findPathInText(text); ok {
			finding.Path = found
			finding.Line = line
		}
	}
	finding.Rule, finding.Fix = splitFix(body)
	if finding.Rule == "" {
		finding.Rule = text
	}
	finding.tokens = normalizeRule(finding.Rule)
	finding.taskKey = taskKey(meta)
	return finding
}

// taskKey names the work unit a finding belongs to, so a later round of the
// same task can be found.
func taskKey(meta reviewMeta) string {
	switch meta.scope {
	case scopeTask:
		return taskWorkKey(meta.phase, meta.task)
	case scopePhase:
		return fmt.Sprintf("p%d/review", meta.phase)
	case scopeHandoff:
		return fmt.Sprintf("p%d/handoff", meta.phase)
	case scopeFinal:
		return "final"
	default:
		return meta.scope
	}
}

var (
	// currentFindingPattern matches `[Category] rest` at the start of an issue.
	currentFindingPattern = regexp.MustCompile(`^\[([^\]]+)\]\s+(.+)$`)
	// fixPattern finds the `Fix:` marker that separates the rule from the fix.
	fixPattern = regexp.MustCompile(`(?i)\bfix:\s*`)
	// pathWithLinePattern finds a path and its line anywhere in legacy prose.
	pathWithLinePattern = regexp.MustCompile(`(?:[\w.@+-]+/)*[\w.@+-]+\.[A-Za-z0-9]+:\d+(?:-\d+)?`)
	// slashedPathPattern finds a path without a line number.
	slashedPathPattern = regexp.MustCompile(`(?:[\w.@+-]+/)+[\w.@+-]+\.[A-Za-z0-9]+`)
	// reviewFilePattern matches the two review-file grammars orchestrate writes.
	reviewFilePattern = regexp.MustCompile(`^review-(?:p(\d+)-)?(?:t(\d+)-)?[ar](\d+)(?:-(\d+))?\.md$`)
	// handoffFilePattern matches a handoff review verdict.
	handoffFilePattern = regexp.MustCompile(`^handoff-p(\d+)(?:-(\d+))?\.md$`)
	// finalFilePattern matches one final reviewer's verdict. A legacy name has
	// no round, so it reports 0 and stays out of the repeat count.
	finalFilePattern = regexp.MustCompile(`^final-review-(?:r(\d+)-)?(\d+)\.md$`)
	// finalDocsFilePattern matches the docs pass verdict. It has no numbered
	// reviewer, so it reports 0 and its round stays on its own.
	finalDocsFilePattern = regexp.MustCompile(`^final-docs-r(\d+)\.md$`)
	// lineRangePattern reports a bare line or line range.
	lineRangePattern = regexp.MustCompile(`^\d+(?:-\d+)?$`)
	// labelPattern matches a legacy blocker or nit label at the start of a bullet.
	labelPattern = regexp.MustCompile(`(?i)^(blocker|nit):`)
)

// parseReviewName reads what a verdict file name says. Files that are prompts,
// logs, docs re-asks, or unrelated markdown report false.
func parseReviewName(name string) (reviewMeta, bool) {
	if match := finalDocsFilePattern.FindStringSubmatch(name); match != nil {
		return reviewMeta{scope: scopeFinal, round: atoi(match[1])}, true
	}
	if match := finalFilePattern.FindStringSubmatch(name); match != nil {
		return reviewMeta{scope: scopeFinal, round: atoi(match[1]), reviewer: atoi(match[2])}, true
	}
	if match := handoffFilePattern.FindStringSubmatch(name); match != nil {
		return reviewMeta{
			scope:    scopeHandoff,
			phase:    atoi(match[1]),
			reviewer: atoi(match[2]),
		}, true
	}
	match := reviewFilePattern.FindStringSubmatch(name)
	if match == nil {
		return reviewMeta{}, false
	}
	meta := reviewMeta{
		phase:    atoi(match[1]),
		task:     atoi(match[2]),
		round:    atoi(match[3]),
		reviewer: atoi(match[4]),
	}
	if meta.task > 0 {
		meta.scope = scopeTask
	} else {
		meta.scope = scopePhase
	}
	return meta, true
}

// atoi reads a regexp capture that may be empty.
func atoi(value string) int {
	number, _ := strconv.Atoi(value)
	return number
}

// splitLocation splits the `path:line — rule` form a current finding uses. A
// left side that does not look like a location leaves the whole text as the
// rule, so a rule with an em dash is not mistaken for a path.
func splitLocation(body string) (string, string, bool) {
	index := strings.IndexAny(body, "—–")
	if index < 0 {
		return "", "", false
	}
	location := strings.TrimSpace(body[:index])
	rest := strings.TrimSpace(body[index:])
	rest = strings.TrimSpace(strings.TrimLeft(rest, "—–"))
	if location == "" || rest == "" || !looksLikeLocation(location) {
		return "", "", false
	}
	return location, rest, true
}

// looksLikeLocation reports whether text before an em dash is a file location
// rather than the start of a rule.
func looksLikeLocation(text string) bool {
	if len(text) > 200 {
		return false
	}
	token := firstField(text)
	token = strings.Trim(token, "`*_()[],;")
	if strings.Contains(token, "/") {
		return true
	}
	if index := strings.LastIndex(token, ":"); index > 0 && lineRangePattern.MatchString(token[index+1:]) {
		return true
	}
	base := path.Base(token)
	extension := strings.ToLower(path.Ext(base))
	return extension != "" && pathExtensions[extension]
}

// pathExtensions are the file suffixes the analysis treats as a path when the
// text has no slash to make it obvious.
var pathExtensions = map[string]bool{
	".c": true, ".cc": true, ".cpp": true, ".css": true, ".csv": true,
	".go": true, ".h": true, ".hpp": true, ".html": true, ".java": true,
	".js": true, ".json": true, ".jsx": true, ".kt": true, ".lock": true,
	".md": true, ".mod": true, ".php": true, ".py": true, ".rb": true,
	".rs": true, ".sh": true, ".sql": true, ".sum": true, ".toml": true,
	".ts": true, ".tsx": true, ".txt": true, ".xml": true, ".yaml": true,
	".yml": true,
}

// splitPathLine reads `path`, `path:12`, or `path:12-14`.
func splitPathLine(location string) (string, int) {
	token := firstField(location)
	token = strings.Trim(token, "`*_()[],;.")
	token = strings.TrimPrefix(token, "./")
	if index := strings.LastIndex(token, ":"); index > 0 && lineRangePattern.MatchString(token[index+1:]) {
		return path.Clean(token[:index]), atoi(strings.SplitN(token[index+1:], "-", 2)[0])
	}
	return path.Clean(token), 0
}

// firstField returns the first whitespace-delimited value.
func firstField(text string) string {
	fields := strings.Fields(text)
	if len(fields) == 0 {
		return ""
	}
	return fields[0]
}

// findPathInText finds the first file path in legacy prose and its line.
func findPathInText(text string) (string, int, bool) {
	best := ""
	for _, match := range []string{
		pathWithLinePattern.FindString(text),
		slashedPathPattern.FindString(text),
	} {
		if match == "" {
			continue
		}
		if best == "" || strings.Index(text, match) < strings.Index(text, best) ||
			(strings.Index(text, match) == strings.Index(text, best) && len(match) > len(best)) {
			best = match
		}
	}
	if best == "" {
		return "", 0, false
	}
	found, line := splitPathLine(best)
	return found, line, true
}

// splitFix separates the rule from the fix that follows the `Fix:` marker.
func splitFix(body string) (string, string) {
	body = strings.TrimSpace(body)
	match := fixPattern.FindStringIndex(body)
	if match == nil {
		return body, ""
	}
	rule := strings.TrimSpace(body[:match[0]])
	fix := strings.TrimSpace(body[match[1]:])
	return rule, fix
}

// legacyLabels maps a legacy issue's joined text to its blocker or nit label.
// ParseVerdict drops the label, and the analysis keeps it as the category.
func legacyLabels(content []byte) map[string]string {
	_, body, ok := frontmatter.Split(content)
	if !ok {
		return nil
	}
	labels := make(map[string]string)
	current := ""
	var text strings.Builder
	flush := func() {
		if current == "" {
			return
		}
		value := strings.TrimSpace(text.String())
		if value == "" {
			value = "(no detail)"
		}
		labels[value] = current
		current = ""
		text.Reset()
	}
	for raw := range strings.SplitSeq(string(body), "\n") {
		line := strings.TrimRight(raw, "\r")
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			flush()
			continue
		}
		if strings.HasPrefix(trimmed, "- ") || strings.HasPrefix(trimmed, "* ") || strings.HasPrefix(trimmed, "+ ") {
			flush()
			item := strings.TrimSpace(trimmed[2:])
			if match := labelPattern.FindStringSubmatch(item); match != nil {
				current = strings.ToLower(match[1])
				text.WriteString(strings.TrimSpace(item[len(match[0]):]))
			}
			continue
		}
		if current != "" && (line[0] == ' ' || line[0] == '\t') {
			text.WriteString(" ")
			text.WriteString(trimmed)
			continue
		}
		flush()
	}
	flush()
	return labels
}
