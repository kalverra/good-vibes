package docs

import (
	"fmt"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/markdown"
)

// handListFloor is the fewest items a list needs before the rule treats it as
// a vocabulary list. Two names read fine by hand and change rarely.
const handListFloor = 3

// lintHandLists reports a hand-written bullet list whose items are names from
// one vocabulary. A generator can build such a list, so it belongs in a
// generated region. The rule uses the same patterns and exclusions as
// hand-table: a doc under docs.names.exclude is skipped, so ADRs never warn.
func lintHandLists(doc *Doc, cfg config.DocsConfig, rules []vocabRule, add func(rule, message string)) {
	if excludedPath(doc.Rel, cfg.Names.Exclude) {
		return
	}
	for _, list := range markdown.BulletLists(doc.Body) {
		if len(list.Items) < handListFloor {
			continue
		}
		vocab, ok := namesVocab(list.Items, rules)
		if !ok {
			continue
		}
		add("hand-list", fmt.Sprintf(
			"line %d: list holds %d %s names by hand; make it a generated region",
			fileLine(doc, list.Line),
			len(list.Items),
			vocab,
		))
	}
}
