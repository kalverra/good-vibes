package docs

import (
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/docshape"
	"github.com/kalverra/good-vibes/internal/markdown"
)

// DefaultSummaryMax is the character cap docs.lint.summary_max ships with. It
// is far above a plain sentence, so only a pasted block trips it; the config's
// 0 turns the cap off.
const DefaultSummaryMax = 240

// DefaultSummaryMin is the length floor docs.lint.summary_min ships with. A
// summary under it is likely a phrase rather than a sentence; the config's 0
// turns the warning off.
const DefaultSummaryMin = 40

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
	// Fix is a command that clears the finding. It is empty when the rule has
	// no single command to run.
	Fix string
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
	// Decisions locates the ADRs, so the folder rule can compare a file with
	// the path its area and replaces fields call for. The zero value turns the
	// rule off.
	Decisions Decisions
}

// Lint checks every doc in the scan and every file that failed to parse.
func (s Scan) Lint(cfg config.DocsConfig, opts LintOptions) []Finding {
	findings := make([]Finding, 0)
	for _, broken := range s.Broken {
		finding := Finding{
			Path:     broken.Path,
			Rel:      broken.Rel,
			Rule:     "front-matter",
			Severity: severityFor(broken.Rel, cfg.Lint, opts.Changed),
			Message:  broken.Err.Error(),
		}
		if errors.Is(broken.Err, ErrNoFrontMatter) {
			finding.Fix = "good-vibes docs adopt"
		}
		findings = append(findings, finding)
	}
	ids := make(map[string][]string, len(s.Docs))
	idTypes := make(map[string][]string, len(s.Docs))
	for _, doc := range s.Docs {
		if doc.Meta.ID != "" {
			ids[doc.Meta.ID] = append(ids[doc.Meta.ID], doc.Rel)
			idTypes[doc.Meta.ID] = append(idTypes[doc.Meta.ID], doc.Meta.Type)
		}
	}
	// The hand-table rule reads the patterns only, so one compile serves every
	// doc without running a list command.
	vocabs := compileVocabs(cfg.Names.Vocab)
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
		lintDoc(doc, cfg, opts, s.ProjectDir, ids, idTypes, vocabs, add, addAt)
	}
	findings = append(findings, s.lintCoversOverlap(cfg)...)
	findings = append(findings, s.lintEntriesUnused(cfg, opts)...)
	findings = append(findings, s.lintRootDocs(cfg)...)
	findings = append(findings, s.lintAreaSizes(cfg)...)
	findings = append(findings, s.lintADRFolders(cfg, opts)...)
	findings = append(findings, s.lintAnchors(cfg, opts)...)
	return findings
}

// lintDoc applies the front matter, covers, section, and name rules to one doc.
func lintDoc(
	doc *Doc,
	cfg config.DocsConfig,
	opts LintOptions,
	projectDir string,
	ids map[string][]string,
	idTypes map[string][]string,
	vocabs []vocabRule,
	add func(rule, message string),
	addAt func(rule, message string, severity Severity),
) {
	if !doc.NoFrontMatter {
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
		lintSummary(doc.Meta.Summary, cfg.Lint.SummaryMax, cfg.Lint.SummaryMin, add, addAt)
	}

	highLevel, isHighLevel := cfg.HighLevel[doc.Meta.Type]
	docType, hasType := cfg.Types[doc.Meta.Type]
	switch {
	case isHighLevel:
		lintHighLevelDoc(doc, highLevel, add, addAt)
	case hasType:
		if want := typePrefix(cfg, docType.Dir); !strings.HasPrefix(doc.Rel, want) {
			// The printer adds the file's path, so the message stays path-free
			// and every doc of the same type shares one grouped warning.
			add("type", fmt.Sprintf("type %q belongs under %s", doc.Meta.Type, want))
		}
		lintSections(doc.Body, docType.RequiredSections, add)
		lintDiagrams(doc.Body, docType.RequiredSections, docType.DiagramSections, add)
		lintBudgets(doc, doc.Meta.Type, docType, add)
		lintGenerateFirst(doc, docType, add, addAt)
	default:
		add("type", fmt.Sprintf("type %q is not configured; known types: %s", doc.Meta.Type, typeList(cfg)))
	}

	if !doc.NoFrontMatter {
		if len(ids[doc.Meta.ID]) > 1 {
			add(
				"id",
				fmt.Sprintf(
					"id %q is also used by %s",
					doc.Meta.ID,
					strings.Join(others(ids[doc.Meta.ID], doc.Rel), ", "),
				),
			)
		}
		if !IsADR(doc) {
			for _, related := range doc.Meta.Related {
				if len(ids[related]) == 0 {
					add("related", fmt.Sprintf("related doc %q does not exist", related))
				}
			}
		}
		lintAreas(doc, cfg, idTypes, add)
		lintDecisionFields(doc, idTypes, add)
	}
	lintNames(doc, projectDir, cfg, opts.ChangeDir, add)
	lintHandTables(doc, cfg, vocabs, add)
	lintHandLists(doc, cfg, vocabs, add)
	lintGeneratedProse(doc, add)
	lintFenceMarkers(doc, add)
	if !doc.NoFrontMatter {
		lintCovers(doc, cfg, opts, projectDir, add, addAt)
		lintTouched(doc, add)
	}
}

// lintSummary reports a summary that is not one plain sentence, and warns when
// it is shorter than docs.lint.summary_min. The short rule is a separate
// warning because the fixer cannot write a better sentence than the one it has.
func lintSummary(
	summary string,
	maxLen, minLen int,
	add func(rule, message string),
	addAt func(rule, message string, severity Severity),
) {
	if problem := summaryProblem(summary, maxLen); problem != "" {
		add("summary", problem)
		return
	}
	if problem := SummaryShortProblem(summary, minLen); problem != "" {
		addAt("summary-short", problem, SeverityWarn)
	}
}

// SummaryProblem returns the finding for a summary that is not one plain
// sentence, or "" when it passes. check applies it to a proposal summary with
// the same rules docs lint applies to a doc summary.
func SummaryProblem(summary string, limit int) string {
	return summaryProblem(summary, limit)
}

// SummaryShortProblem returns the warning for a summary under min characters,
// or "" when it passes. A min of zero turns the warning off.
func SummaryShortProblem(summary string, minLen int) string {
	summary = strings.TrimSpace(summary)
	if minLen <= 0 || summary == "" {
		return ""
	}
	if length := utf8.RuneCountInString(summary); length < minLen {
		return fmt.Sprintf("summary is %d characters, shorter than %d; write a full sentence", length, minLen)
	}
	return ""
}

// summaryProblem returns the finding for a summary that is not one plain
// sentence, or "" when it passes. A fence, a second line, a trailing colon, or
// a trailing list marker is always wrong; docs.lint.summary_max sets the length
// cap, and 0 turns the cap off.
func summaryProblem(summary string, limit int) string {
	summary = strings.TrimSpace(summary)
	switch {
	case summary == "":
		return ""
	case strings.Contains(summary, "```"), strings.Contains(summary, "~~~"):
		return "summary holds a code fence; write one plain sentence"
	case strings.ContainsAny(summary, "\r\n"):
		return "summary spans more than one line"
	case strings.HasSuffix(summary, ":"):
		return "summary ends with a colon; finish the sentence"
	case endsWithListMarker(summary):
		return "summary ends with a list marker; finish the sentence"
	}
	length := utf8.RuneCountInString(summary)
	if limit > 0 && length > limit {
		return fmt.Sprintf("summary is %d characters, max %d", length, limit)
	}
	return ""
}

// endsWithListMarker reports whether summary ends in a list marker that starts
// a list, such as "ADRs: 1." or "a.". A number or single letter that ends a
// sentence, such as "Cap retries at 3.", is a value and does not count.
func endsWithListMarker(summary string) bool {
	if !strings.HasSuffix(summary, ".") {
		return false
	}
	return listMarkerBefore(summary[:len(summary)-1])
}

// listMarkerBefore reports whether text ends in a numbered or lettered marker
// that introduces a list: the marker is the whole text or follows a colon. That
// is the "…ADRs: 1." shape a cut-off first sentence leaves behind. Any other
// trailing number or single letter is part of the sentence.
func listMarkerBefore(text string) bool {
	word := lastWord(text)
	if !isListMarker(word) {
		return false
	}
	prefix := strings.TrimSpace(strings.TrimSuffix(text, word))
	return prefix == "" || strings.HasSuffix(prefix, ":")
}

// lintSections requires every named level-two section. A section's accepted
// headings come from docshape.Headings, so the Goals alias reads the same here
// as everywhere else.
func lintSections(body string, sections []string, add func(rule, message string)) {
	for _, section := range sections {
		found := false
		for _, heading := range docshape.Headings(section) {
			if markdown.HasSection(body, heading) {
				found = true
				break
			}
		}
		if !found {
			add("section", fmt.Sprintf(`missing "## %s" section`, section))
		}
	}
}

// lintDiagrams requires a Mermaid fence in each named section. A missing
// section is reported once: the section rule owns it when it is also required,
// and this rule reports it otherwise.
func lintDiagrams(body string, required, diagramSections []string, add func(rule, message string)) {
	for _, section := range diagramSections {
		sectionBody, ok := markdown.SectionBody(body, section)
		switch {
		case !ok:
			if !containsFold(required, section) {
				add("section", fmt.Sprintf(`missing "## %s" section`, section))
			}
		case !markdown.HasFence(sectionBody, "mermaid"):
			add("diagram", fmt.Sprintf(`section "%s" has no mermaid diagram`, section))
		}
	}
}

// budgetLimits is the effective line, span, and fence budget for one doc,
// after the type's table and any front matter override are merged.
type budgetLimits struct {
	maxLines            int
	maxSpansPer100Lines int
	allowedFences       []string
}

// budgetMeasure is what a doc costs: its written lines, its code spans, and
// its fences. One measurement answers both the type budget and an override.
type budgetMeasure struct {
	lines  int
	spans  int
	fences []markdown.Fence
}

// budgetFinding is one failed limit, kept apart from the add callback so the
// same measurement can be checked against two limit sets.
type budgetFinding struct {
	rule    string
	message string
}

// lintGeneratedProse checks a doc whose whole body is generator output. Its
// only hand-written line outside a generated region may be its H1; any other
// prose means the doc and its generator have drifted apart.
func lintGeneratedProse(doc *Doc, add func(rule, message string)) {
	if !doc.Meta.Generated {
		return
	}
	lines := markdown.WrittenOutsideGenerated(doc.Body)
	if len(lines) == 0 {
		return
	}
	add("generated-prose", fmt.Sprintf(
		"line %d is written outside a generated region; move it into the generator or drop generated: true",
		fileLine(doc, lines[0]),
	))
}

// lintGenerateFirst checks a generate-first doc type. A doc with no generated
// region and no generated: true flag warns, because its facts should come from
// a generator. A handwritten reason excuses it, and one the doc no longer needs
// is reported so it does not linger.
func lintGenerateFirst(
	doc *Doc,
	docType config.DocType,
	add func(rule, message string),
	addAt func(rule, message string, severity Severity),
) {
	if !docType.GenerateFirst {
		return
	}
	hasRegion := markdown.HasGeneratedRegion(doc.Body)
	if strings.TrimSpace(doc.Meta.Handwritten) != "" {
		if hasRegion || doc.Meta.Generated {
			add("handwritten", "the doc has a generated region; remove the handwritten reason")
		}
		return
	}
	if doc.Meta.Generated || hasRegion {
		return
	}
	addAt(
		"hand-reference",
		"no generated region: register a generator under docs.generated, or record why in handwritten",
		SeverityWarn,
	)
}

// lintBudgets applies the line, span, and fence limits from a doc type, then a
// front matter budget override. Each limit is off when it is zero or empty, as
// max_prose_lines is. An override the doc no longer needs, or one with no
// reason, is a budget-override finding instead of the limits it excuses. A
// generated doc skips budgets entirely: its generator owns its size.
func lintBudgets(
	doc *Doc,
	typeName string,
	docType config.DocType,
	add func(rule, message string),
) {
	if doc.Meta.Generated {
		return
	}
	override := doc.Meta.Budget
	measure := measureBudget(doc.Body)
	// The type's own limits decide whether the override still earns its place.
	typeFindings := measure.findings(doc, typeName, limitsFor(docType, nil))
	switch {
	case len(typeFindings) == 0:
		if override != nil {
			add("budget-override", "the doc fits its type budget; remove the override")
		}
	case override == nil:
		reportBudgetFindings(typeFindings, add)
	default:
		if problem := overrideProblem(override); problem != "" {
			add("budget-override", problem)
			return
		}
		reportBudgetFindings(measure.findings(doc, typeName, limitsFor(docType, override)), add)
	}
}

// measureBudget counts what a doc costs. Spans and fences are counted even
// when no limit uses them, because a later limit merge may.
func measureBudget(body string) budgetMeasure {
	fences, _ := markdown.Fences(body)
	return budgetMeasure{
		lines:  markdown.WrittenLines(body),
		spans:  len(markdown.CodeSpans(body)),
		fences: fences,
	}
}

// limitsFor merges a type's budget with a doc override. Each cap the override
// sets replaces the type's value, and 0 lifts it; ExtraFences adds to the
// allowed list, so the front matter shows only the exceptions.
func limitsFor(docType config.DocType, override *Budget) budgetLimits {
	limits := budgetLimits{
		maxLines:            docType.MaxLines,
		maxSpansPer100Lines: docType.MaxSpansPer100Lines,
		allowedFences:       docType.AllowedFences,
	}
	if override == nil {
		return limits
	}
	if override.MaxLines != nil {
		limits.maxLines = *override.MaxLines
	}
	if override.MaxSpansPer100Lines != nil {
		limits.maxSpansPer100Lines = *override.MaxSpansPer100Lines
	}
	if len(override.ExtraFences) > 0 && len(docType.AllowedFences) > 0 {
		// An empty type list allows any fence; adding to it can only restrict.
		limits.allowedFences = append(append([]string{}, docType.AllowedFences...), override.ExtraFences...)
	}
	return limits
}

// overrideProblem reports an override that cannot apply: no reason, a negative
// cap, or a blank fence language. A blank reason is the common case.
func overrideProblem(override *Budget) string {
	switch {
	case strings.TrimSpace(override.Reason) == "":
		return "a budget override needs a reason; say what the extra room is for"
	case override.MaxLines != nil && *override.MaxLines < 0:
		return "budget max_lines must not be negative"
	case override.MaxSpansPer100Lines != nil && *override.MaxSpansPer100Lines < 0:
		return "budget max_spans_per_100_lines must not be negative"
	}
	for _, lang := range override.ExtraFences {
		if strings.TrimSpace(lang) == "" {
			return "budget extra_fences holds a blank language"
		}
	}
	return ""
}

// findings checks one measurement against one limit set.
func (m budgetMeasure) findings(doc *Doc, typeName string, limits budgetLimits) []budgetFinding {
	var out []budgetFinding
	if limits.maxLines > 0 && m.lines > limits.maxLines {
		out = append(out, budgetFindingf(
			"budget-lines",
			"%d lines, max %d for %s docs; split it, move mechanics to a reference doc, or add a budget override with a reason",
			m.lines,
			limits.maxLines,
			typeName,
		))
	}
	if limits.maxSpansPer100Lines > 0 {
		density := m.spans * 100 / max(m.lines, 100)
		if density > limits.maxSpansPer100Lines {
			out = append(out, budgetFindingf(
				"budget-spans",
				"%d code spans per 100 lines, max %d for %s docs; move mechanics to a reference doc or add a budget override with a reason",
				density,
				limits.maxSpansPer100Lines,
				typeName,
			))
		}
	}
	if len(limits.allowedFences) == 0 {
		return out
	}
	for _, fence := range m.fences {
		if fence.Generated {
			continue
		}
		lang := fence.Lang
		if lang == "" {
			lang = "text"
		}
		if !fenceAllowed(limits.allowedFences, lang) {
			out = append(out, budgetFindingf(
				"budget-fences",
				"line %d: fence language %q is not allowed in %s docs (allowed: %s)",
				fileLine(doc, fence.Line),
				lang,
				typeName,
				strings.Join(limits.allowedFences, ", "),
			))
		}
	}
	return out
}

// budgetFindingf builds one failed limit.
func budgetFindingf(rule, format string, args ...any) budgetFinding {
	return budgetFinding{rule: rule, message: fmt.Sprintf(format, args...)}
}

// reportBudgetFindings emits each failed limit.
func reportBudgetFindings(findings []budgetFinding, add func(rule, message string)) {
	for _, finding := range findings {
		add(finding.rule, finding.message)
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
func lintHighLevelDoc(
	doc *Doc,
	cfg config.HighLevelDoc,
	add func(rule, message string),
	addAt func(rule, message string, severity Severity),
) {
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
	lintDiagrams(doc.Body, cfg.RequiredSections, cfg.DiagramSections, add)
	sections := markdown.ProseSections(doc.Body)
	if cfg.MaxProseLines > 0 {
		for _, section := range sections {
			if section.Lines <= cfg.MaxProseLines {
				continue
			}
			name := section.Heading
			if name == "" {
				name = "text before the first heading"
			}
			add("prose", fmt.Sprintf(
				`section "%s" has %d prose lines, max %d`,
				name,
				section.Lines,
				cfg.MaxProseLines,
			))
		}
	}
	if cfg.MaxProseWords > 0 {
		words := 0
		for _, section := range sections {
			words += section.Words
		}
		if words > cfg.MaxProseWords {
			add("prose", fmt.Sprintf(
				"doc has %d prose words, max %d",
				words,
				cfg.MaxProseWords,
			))
		}
	}
	if cfg.Guard == config.GuardEntries {
		lintEntries(doc.Body, add)
		lintEntriesLength(doc.Body, cfg.MaxEntryWords, addAt)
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

// lintEntriesLength warns once for each entry whose definition exceeds
// maxWords. The _Avoid:_ line is not part of the definition, and a maxWords of
// zero turns the rule off. It always warns: a long definition is advice, not a
// build failure.
func lintEntriesLength(body string, maxWords int, addAt func(rule, message string, severity Severity)) {
	if maxWords <= 0 {
		return
	}
	for _, entry := range Entries(body) {
		definition, _, _ := strings.Cut(entry.Body, "_Avoid:_")
		words := len(strings.Fields(definition))
		if words > maxWords {
			addAt(
				"entries-length",
				fmt.Sprintf("term %q has %d words, max %d", entry.Term, words, maxWords),
				SeverityWarn,
			)
		}
	}
}

// lintEntriesUnused reports each term in an entries-guarded doc that no living
// doc names and no doc links to. It reads every doc, so it runs once per scan
// rather than per doc. Skills are not docs and do not count as use: a term only
// a skill mentions is one readers never meet in the docs.
func (s Scan) lintEntriesUnused(cfg config.DocsConfig, opts LintOptions) []Finding {
	guarded := make(map[*Doc]string)
	for _, doc := range s.Docs {
		docConfig, ok := cfg.HighLevel[doc.Meta.Type]
		if !ok || docConfig.Guard != config.GuardEntries || docConfig.Path == "" {
			continue
		}
		if doc.Rel != path.Clean(filepath.ToSlash(docConfig.Path)) {
			continue
		}
		if severityFor(doc.Rel, cfg.Lint, opts.Changed) == SeverityOff {
			continue
		}
		guarded[doc] = doc.Meta.Type
	}
	if len(guarded) == 0 {
		return nil
	}
	useText := entryUseText(s.Docs, guarded)
	var findings []Finding
	for _, doc := range s.Docs {
		name, ok := guarded[doc]
		if !ok {
			continue
		}
		linked := entryAnchorUses(s.Docs, doc)
		seen := make(map[string]bool)
		for _, entry := range Entries(doc.Body) {
			key := strings.ToLower(entry.Term)
			if seen[key] {
				continue
			}
			seen[key] = true
			if pattern := entryUsePattern(entry.Term); pattern != nil && pattern.MatchString(useText) {
				continue
			}
			if linked[strings.ToLower(markdown.Slug(entry.Term))] {
				continue
			}
			findings = append(findings, Finding{
				Path:     doc.Path,
				Rel:      doc.Rel,
				Rule:     "entries-unused",
				Severity: SeverityWarn,
				Message: fmt.Sprintf(
					"term %q is not named in any living doc or linked from any doc; "+
						"name it where readers meet it, or remove it in a change that amends %s",
					entry.Term,
					name,
				),
			})
		}
	}
	return findings
}

// entryUseText joins the visible prose of every living doc that can name a
// term: not a decision doc, not a fully generated doc, and not one of the
// entries docs themselves. Whitespace is collapsed so a term wrapped across a
// line or a doc boundary stays one phrase. Link destinations are masked, so a
// term named in a link's text counts but a path or fragment into another file
// does not; only the anchor-link rule may count a destination.
func entryUseText(docs []*Doc, guarded map[*Doc]string) string {
	var text strings.Builder
	for _, doc := range docs {
		if _, ok := guarded[doc]; ok || doc.Meta.Generated || IsADR(doc) {
			continue
		}
		text.WriteString(markdown.VisibleText(maskLinkDestinations(doc.Body)))
		text.WriteByte('\n')
	}
	return strings.Join(strings.Fields(text.String()), " ")
}

// maskLinkDestinations replaces each link destination in body with spaces. The
// span comes from markdown.Links, so code, comments, and generated regions stay
// masked the same way the anchor rule reads them, and the link's visible text
// is left in place.
func maskLinkDestinations(body string) string {
	links := markdown.Links(body)
	if len(links) == 0 {
		return body
	}
	masked := []byte(body)
	for _, link := range links {
		for i := link.Start; i < link.End && i < len(masked); i++ {
			if masked[i] != '\n' {
				masked[i] = ' '
			}
		}
	}
	return string(masked)
}

// entryAnchorUses returns the lowercase fragments of links into the entries doc
// from any doc in the scan, decision docs included. The anchor rule and this
// rule both run anchorLink, so they resolve a destination the same way.
func entryAnchorUses(docs []*Doc, entriesDoc *Doc) map[string]bool {
	used := make(map[string]bool)
	for _, doc := range docs {
		for _, link := range markdown.Links(doc.Body) {
			target, fragment, ok := anchorLink(doc.Rel, doc.Body[link.Start:link.End])
			if !ok || target != entriesDoc.Rel {
				continue
			}
			used[strings.ToLower(fragment)] = true
		}
	}
	return used
}

// entryUsePattern builds the case-insensitive pattern that reports a term as
// named in use text. A hyphen and a space inside the term match each other, as
// in "Close-out" meeting "close out". The last word may take an s or es plural,
// so "Phase" meets "phases". Neither edge may sit inside a longer word, so
// "Run" meets neither "runner" nor "rerun".
func entryUsePattern(term string) *regexp.Regexp {
	words := strings.FieldsFunc(term, func(r rune) bool {
		return r == '-' || unicode.IsSpace(r)
	})
	if len(words) == 0 {
		return nil
	}
	var pattern strings.Builder
	pattern.WriteString(`(?i)(?:^|[^\p{L}\p{N}])`)
	for i, word := range words {
		if i > 0 {
			pattern.WriteString(`[- ]+`)
		}
		pattern.WriteString(regexp.QuoteMeta(word))
	}
	pattern.WriteString(`(?:e?s)?(?:[^\p{L}\p{N}]|$)`)
	return regexp.MustCompile(pattern.String())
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
	return lintSeverity(level)
}

// lintSeverity parses a configured lint level, defaulting empty or invalid
// values to warn.
func lintSeverity(level string) Severity {
	if level == "" {
		return SeverityWarn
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
	return path.Join(cfg.RootDir(), dir) + "/"
}
