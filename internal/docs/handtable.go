package docs

import (
	"fmt"
	"strings"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/markdown"
)

// handTableFloor is the fewest body rows a table needs before the rule treats
// it as a vocabulary list. Two names read fine by hand and change rarely.
const handTableFloor = 3

// lintHandTables reports a hand-written table whose first column lists names
// from one vocabulary. A generator can build such a table, so it belongs in a
// generated region. The rule needs only the vocabulary patterns, never a list
// command, so docs lint and check --fast see it. A doc under
// docs.names.exclude is skipped, so ADRs never warn.
func lintHandTables(doc *Doc, cfg config.DocsConfig, rules []vocabRule, add func(rule, message string)) {
	if excludedPath(doc.Rel, cfg.Names.Exclude) {
		return
	}
	for _, table := range markdown.Tables(doc.Body) {
		if len(table.First) < handTableFloor {
			continue
		}
		vocab, ok := tableVocab(table.First, rules)
		if !ok {
			continue
		}
		add("hand-table", fmt.Sprintf(
			"line %d: table lists %d %s names by hand; make it a generated region",
			fileLine(doc, table.Line),
			len(table.First),
			vocab,
		))
	}
}

// tableVocab returns the one vocabulary that owns every first-column cell of a
// table. The bool is false when a cell is not exactly one code span or when the
// cells belong to different vocabularies, an unconfigured pattern, or none.
func tableVocab(cells []string, rules []vocabRule) (string, bool) {
	owner := ""
	for _, cell := range cells {
		name, ok := soleSpan(cell)
		if !ok {
			return "", false
		}
		rule := spanOwner(name, rules)
		switch {
		case rule == "":
			return "", false
		case owner == "":
			owner = rule
		case rule != owner:
			return "", false
		}
	}
	return owner, owner != ""
}

// spanOwner returns the name of the first vocabulary whose pattern matches a
// span, in sorted name order, the same order LintVocab uses.
func spanOwner(span string, rules []vocabRule) string {
	for _, rule := range rules {
		if rule.re != nil && rule.re.MatchString(span) {
			return rule.name
		}
	}
	return ""
}

// soleSpan returns the text of a cell that holds one code span and nothing
// else. Prose around a span, or two spans, is not a name cell.
func soleSpan(cell string) (string, bool) {
	cell = strings.TrimSpace(cell)
	spans := markdown.CodeSpans(cell)
	if len(spans) != 1 {
		return "", false
	}
	ticks := 0
	for ticks < len(cell) && cell[ticks] == '`' {
		ticks++
	}
	if ticks == 0 || !strings.HasSuffix(cell, strings.Repeat("`", ticks)) {
		return "", false
	}
	return spans[0].Text, true
}
