package docs

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/bmatcuk/doublestar/v4"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/markdown"
)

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
		lintDoc(doc, cfg, ids, s.ProjectDir, add)
	}
	return findings
}

// lintDoc applies the front matter and section rules to one doc.
func lintDoc(
	doc *Doc,
	cfg config.DocsConfig,
	ids map[string][]string,
	projectDir string,
	add func(rule, message string),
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
	if doc.Meta.LastVerified != "" && !ValidDate(doc.Meta.LastVerified) {
		add("front-matter", fmt.Sprintf("last_verified %q is not a %s date", doc.Meta.LastVerified, DateLayout))
	}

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
	for _, pattern := range doc.Meta.Sources {
		files, err := matchSource(projectDir, pattern)
		if err != nil {
			add("sources", err.Error())
			continue
		}
		if len(files) == 0 {
			add("sources", fmt.Sprintf("source pattern %q matches no files", pattern))
		}
	}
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
	type entry struct {
		term  string
		lines []string
	}
	var entries []entry
	inFence := false
	for line := range strings.SplitSeq(body, "\n") {
		if markdown.IsFence(line) {
			inFence = !inFence
		}
		if !inFence {
			if level, text, ok := markdown.ParseHeading(line); ok && level == 2 {
				entries = append(entries, entry{term: text})
				continue
			}
		}
		if len(entries) > 0 {
			entries[len(entries)-1].lines = append(entries[len(entries)-1].lines, line)
		}
	}
	seen := make(map[string]string, len(entries))
	for _, entry := range entries {
		key := strings.ToLower(entry.term)
		if other, ok := seen[key]; ok {
			add("entries", fmt.Sprintf("term %q is defined twice (also %q)", entry.term, other))
		} else {
			seen[key] = entry.term
		}
		if markdown.ProseLines(strings.Join(entry.lines, "\n")) == 0 {
			add("entries", fmt.Sprintf("term %q has no definition", entry.term))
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

// matchSource expands one sources pattern, which must stay inside the project.
func matchSource(projectDir, pattern string) ([]string, error) {
	cleaned := path.Clean(filepath.ToSlash(pattern))
	if cleaned == "." || path.IsAbs(cleaned) || cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return nil, fmt.Errorf("source pattern %q must be a relative path inside the project", pattern)
	}
	matches, err := doublestar.Glob(os.DirFS(projectDir), cleaned, doublestar.WithFilesOnly())
	if err != nil {
		return nil, fmt.Errorf("source pattern %q: %w", pattern, err)
	}
	sort.Strings(matches)
	return matches, nil
}

// sourceFiles returns the union of every source pattern that resolved, sorted.
// Patterns that fail or match nothing are ignored; lint reports those.
func sourceFiles(projectDir string, patterns []string) []string {
	seen := map[string]bool{}
	var files []string
	for _, pattern := range patterns {
		matches, err := matchSource(projectDir, pattern)
		if err != nil {
			continue
		}
		for _, match := range matches {
			if seen[match] {
				continue
			}
			seen[match] = true
			files = append(files, match)
		}
	}
	sort.Strings(files)
	return files
}
