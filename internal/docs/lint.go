package docs

import (
	"fmt"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/markdown"
)

// DefaultSummaryMax is the character cap docs.lint.summary_max ships with. It
// is far above a plain sentence, so only a pasted block trips it; the config's
// 0 turns the cap off.
const DefaultSummaryMax = 240

// Severity ranks a lint finding.
type Severity string

// Lint levels. Off skips a rule; warn reports it; error fails the command.
const (
	SeverityOff   Severity = "off"
	SeverityWarn  Severity = "warn"
	SeverityError Severity = "error"
)

// ParseSeverity reads a configured lint level.
func ParseSeverity(value string) (Severity, error) {
	switch Severity(value) {
	case SeverityOff, SeverityWarn, SeverityError:
		return Severity(value), nil
	default:
		return "", fmt.Errorf("unknown lint level %q: want off, warn, or error", value)
	}
}

// Finding is one lint problem.
type Finding struct {
	Path     string
	Rel      string
	Rule     string
	Severity Severity
	Message  string
}

// String renders a finding for a terminal: path, rule, then message.
func (f Finding) String() string {
	return fmt.Sprintf("%s: %s: %s", f.Rel, f.Rule, f.Message)
}

// LintOptions tunes the checks.
type LintOptions struct {
	// Changed holds project-relative slash paths this change touched. Changed
	// docs use docs.lint.changed; the rest use docs.lint.existing.
	Changed map[string]bool
	// ChangeDir is the configured change folder. The path rule's default
	// ignores cover it. Empty means "changes".
	ChangeDir string
}

// Lint checks every doc in the scan and every file that failed to parse.
func (s Scan) Lint(cfg config.DocsConfig, opts LintOptions) []Finding {
	findings := make([]Finding, 0)
	for _, broken := range s.Broken {
		findings = append(findings, Finding{
			Path:     broken.Path,
			Rel:      broken.Rel,
			Rule:     "front-matter",
			Severity: severityFor(broken.Rel, cfg.Lint, opts.Changed),
			Message:  broken.Err.Error(),
		})
	}
	ids := make(map[string][]string, len(s.Docs))
	for _, doc := range s.Docs {
		if doc.Meta.ID != "" {
			ids[doc.Meta.ID] = append(ids[doc.Meta.ID], doc.Rel)
		}
	}
	for _, doc := range s.Docs {
		severity := severityFor(doc.Rel, cfg.Lint, opts.Changed)
		if severity == SeverityOff {
			continue
		}
		add := func(rule, message string) {
			findings = append(findings, Finding{
				Path:     doc.Path,
				Rel:      doc.Rel,
				Rule:     rule,
				Severity: severity,
				Message:  message,
			})
		}
		addAt := func(rule, message string, severity Severity) {
			findings = append(findings, Finding{
				Path:     doc.Path,
				Rel:      doc.Rel,
				Rule:     rule,
				Severity: severity,
				Message:  message,
			})
		}
		lintDoc(doc, cfg, opts, s.ProjectDir, ids, add, addAt)
	}
	return findings
}

// lintDoc applies the front matter, covers, section, and name rules to one doc.
func lintDoc(
	doc *Doc,
	cfg config.DocsConfig,
	opts LintOptions,
	projectDir string,
	ids map[string][]string,
	add func(rule, message string),
	addAt func(rule, message string, severity Severity),
) {
	var missing []string
	for _, field := range []struct {
		name  string
		value string
	}{
		{name: "id", value: doc.Meta.ID},
		{name: "title", value: doc.Meta.Title},
		{name: "type", value: doc.Meta.Type},
		{name: "summary", value: doc.Meta.Summary},
	} {
		if strings.TrimSpace(field.value) == "" {
			missing = append(missing, field.name)
		}
	}
	if len(missing) > 0 {
		add("front-matter", "missing "+strings.Join(missing, ", "))
	}
	lintSummary(doc.Meta.Summary, cfg.Lint.SummaryMax, add)

	highLevel, isHighLevel := cfg.HighLevel[doc.Meta.Type]
	docType, hasType := cfg.Types[doc.Meta.Type]
	switch {
	case isHighLevel:
		lintHighLevelDoc(doc, highLevel, add)
	case hasType:
		if want := typePrefix(cfg, docType.Dir); !strings.HasPrefix(doc.Rel, want) {
			add("type", fmt.Sprintf("type %q belongs under %s, got %s", doc.Meta.Type, want, doc.Rel))
		}
		lintSections(doc.Body, docType.RequiredSections, add)
		lintBudgets(doc, doc.Meta.Type, docType, add)
	default:
		add("type", fmt.Sprintf("type %q is not configured; known types: %s", doc.Meta.Type, typeList(cfg)))
	}

	if len(ids[doc.Meta.ID]) > 1 {
		add(
			"id",
			fmt.Sprintf("id %q is also used by %s", doc.Meta.ID, strings.Join(others(ids[doc.Meta.ID], doc.Rel), ", ")),
		)
	}
	for _, related := range doc.Meta.Related {
		if len(ids[related]) == 0 {
			add("related", fmt.Sprintf("related doc %q does not exist", related))
		}
	}
	lintNames(doc, projectDir, cfg, opts.ChangeDir, add)
	lintFenceMarkers(doc, add)
	lintCovers(doc, cfg, opts, projectDir, add, addAt)
}

// lintSummary reports a summary that is not one plain sentence.
func lintSummary(summary string, limit int, add func(rule, message string)) {
	if problem := summaryProblem(summary, limit); problem != "" {
		add("summary", problem)
	}
}

// summaryProblem returns the finding for a summary that is not one plain
// sentence, or "" when it passes. A fence or a second line is always wrong;
// docs.lint.summary_max sets the length cap, and 0 turns the cap off.
func summaryProblem(summary string, limit int) string {
	summary = strings.TrimSpace(summary)
	switch {
	case summary == "":
		return ""
	case strings.Contains(summary, "```"), strings.Contains(summary, "~~~"):
		return "summary holds a code fence; write one plain sentence"
	case strings.ContainsAny(summary, "\r\n"):
		return "summary spans more than one line"
	}
	length := utf8.RuneCountInString(summary)
	if limit > 0 && length > limit {
		return fmt.Sprintf("summary is %d characters, max %d", length, limit)
	}
	return ""
}

// lintSections requires every named level-two section.
func lintSections(body string, sections []string, add func(rule, message string)) {
	for _, section := range sections {
		if section == "Goals and non-goals" {
			if !markdown.HasSection(body, "Goals and non-goals") && !markdown.HasSection(body, "Goals") {
				add("section", `missing "## Goals and non-goals" section`)
			}
			continue
		}
		if !markdown.HasSection(body, section) {
			add("section", fmt.Sprintf(`missing "## %s" section`, section))
		}
	}
}

// lintBudgets applies the line, span, and fence limits from a doc type. Each
// limit is off when it is zero or empty, as max_prose_lines is.
func lintBudgets(
	doc *Doc,
	typeName string,
	docType config.DocType,
	add func(rule, message string),
) {
	lines := markdown.WrittenLines(doc.Body)
	if docType.MaxLines > 0 && lines > docType.MaxLines {
		add("budget-lines", fmt.Sprintf(
			"%d lines, max %d for %s docs; split it, move mechanics to a reference doc, or add a budget override with a reason",
			lines,
			docType.MaxLines,
			typeName,
		))
	}
	if docType.MaxSpansPer100Lines > 0 {
		spans := len(markdown.CodeSpans(doc.Body))
		density := spans * 100 / max(lines, 100)
		if density > docType.MaxSpansPer100Lines {
			add("budget-spans", fmt.Sprintf(
				"%d code spans per 100 lines, max %d for %s docs; move mechanics to a reference doc or add a budget override with a reason",
				density,
				docType.MaxSpansPer100Lines,
				typeName,
			))
		}
	}
	if len(docType.AllowedFences) == 0 {
		return
	}
	fences, _ := markdown.Fences(doc.Body)
	for _, fence := range fences {
		if fence.Generated {
			continue
		}
		lang := fence.Lang
		if lang == "" {
			lang = "text"
		}
		if !fenceAllowed(docType.AllowedFences, lang) {
			add("budget-fences", fmt.Sprintf(
				"line %d: fence language %q is not allowed in %s docs (allowed: %s)",
				fileLine(doc, fence.Line),
				lang,
				typeName,
				strings.Join(docType.AllowedFences, ", "),
			))
		}
	}
}

// fenceAllowed reports whether a fence language is in a type's allowed list,
// ignoring case and surrounding space.
func fenceAllowed(allowed []string, lang string) bool {
	for _, candidate := range allowed {
		if strings.EqualFold(strings.TrimSpace(candidate), lang) {
			return true
		}
	}
	return false
}

// lintHighLevelDoc applies the per-doc shape rules from docs.high_level.<name>.
// There is no folder rule: the file lives at its configured path.
func lintHighLevelDoc(doc *Doc, cfg config.HighLevelDoc, add func(rule, message string)) {
	if cfg.Path == "" {
		add(
			"type",
			fmt.Sprintf(
				"type %q is turned off; set docs.high_level.%s.path or drop the type",
				doc.Meta.Type,
				doc.Meta.Type,
			),
		)
		return
	}
	want := path.Clean(filepath.ToSlash(cfg.Path))
	if doc.Rel != want {
		add("type", fmt.Sprintf("type %q belongs at %s, got %s", doc.Meta.Type, want, doc.Rel))
		return
	}
	lintSections(doc.Body, cfg.RequiredSections, add)
	for _, section := range cfg.DiagramSections {
		body, ok := markdown.SectionBody(doc.Body, section)
		switch {
		case !ok:
			if !containsFold(cfg.RequiredSections, section) {
				add("section", fmt.Sprintf(`missing "## %s" section`, section))
			}
		case !markdown.HasFence(body, "mermaid"):
			add("diagram", fmt.Sprintf(`section "%s" has no mermaid diagram`, section))
		}
	}
	if cfg.MaxProseLines > 0 {
		for _, section := range markdown.Sections(doc.Body) {
			body, ok := markdown.SectionBody(doc.Body, section)
			if !ok {
				continue
			}
			if lines := markdown.ProseLines(body); lines > cfg.MaxProseLines {
				add("prose", fmt.Sprintf(
					`section "%s" has %d prose lines, max %d`,
					section,
					lines,
					cfg.MaxProseLines,
				))
			}
		}
	}
	if cfg.Guard == config.GuardEntries {
		lintEntries(doc.Body, add)
	}
}

// lintEntries checks the one-heading-per-term format behind an entries guard:
// terms are unique ignoring case, and each carries a definition.
func lintEntries(body string, add func(rule, message string)) {
	entries := Entries(body)
	seen := make(map[string]string, len(entries))
	for _, entry := range entries {
		key := strings.ToLower(entry.Term)
		if other, ok := seen[key]; ok {
			add("entries", fmt.Sprintf("term %q is defined twice (also %q)", entry.Term, other))
		} else {
			seen[key] = entry.Term
		}
		if entry.Body == "" {
			add("entries", fmt.Sprintf("term %q has no definition", entry.Term))
		}
	}
}

// containsFold reports whether list holds value, ignoring case.
func containsFold(list []string, value string) bool {
	for _, item := range list {
		if strings.EqualFold(item, value) {
			return true
		}
	}
	return false
}

// severityFor picks the lint level for one path.
func severityFor(rel string, cfg config.LintConfig, changed map[string]bool) Severity {
	existing, changedLevel := cfg.Existing, cfg.Changed
	if existing == "" {
		existing = string(SeverityWarn)
	}
	if changedLevel == "" {
		changedLevel = string(SeverityError)
	}
	level := existing
	if changed[rel] {
		level = changedLevel
	}
	severity, err := ParseSeverity(level)
	if err != nil {
		// Config.Validate rejects bad levels, so this only guards zero configs.
		return SeverityWarn
	}
	return severity
}

// changedSeverity returns the lint level a changed path uses. The covers rule
// needs it for a missing entry the diff deleted, even when the doc itself did
// not change.
func changedSeverity(cfg config.LintConfig) Severity {
	return severityFor("", cfg, map[string]bool{"": true})
}

// typeList lists configured doc types for error messages.
func typeList(cfg config.DocsConfig) string {
	seen := make(map[string]bool, len(cfg.Types)+len(cfg.HighLevel))
	for name := range cfg.Types {
		seen[name] = true
	}
	for name, doc := range cfg.HighLevel {
		if doc.Path != "" {
			seen[name] = true
		}
	}
	names := make([]string, 0, len(seen))
	for name := range seen {
		names = append(names, name)
	}
	sort.Strings(names)
	if len(names) == 0 {
		return "none"
	}
	return strings.Join(names, ", ")
}

// others returns the paths for an id except the doc itself.
func others(paths []string, self string) []string {
	out := make([]string, 0, len(paths))
	for _, path := range paths {
		if path != self {
			out = append(out, path)
		}
	}
	return out
}

// typePrefix returns the project-relative folder a doc type expects, with a
// trailing slash.
func typePrefix(cfg config.DocsConfig, dir string) string {
	root := cfg.Root
	if root == "" {
		root = "docs"
	}
	return path.Join(root, dir) + "/"
}
