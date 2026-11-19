package docs

import (
	"fmt"
	"path"
	"slices"
	"sort"
	"strings"

	"github.com/kalverra/good-vibes/internal/config"
)

type coveredDoc struct {
	doc    *Doc
	covers []string
}

// lintCoversOverlap reports non-ADR docs whose covers entries overlap. Same-type
// overlaps always emit a finding; cross-type overlaps emit only when neither doc
// names the other in related.
func (s Scan) lintCoversOverlap(cfg config.DocsConfig) []Finding {
	severity := lintSeverity(cfg.Lint.CoversOverlap)
	if severity == SeverityOff {
		return nil
	}
	eligible := make([]coveredDoc, 0, len(s.Docs))
	for _, doc := range s.Docs {
		if doc.Meta.Type == "decision" || len(doc.Meta.Covers) == 0 {
			continue
		}
		covers := cleanCovers(doc.Meta.Covers)
		if len(covers) == 0 {
			continue
		}
		eligible = append(eligible, coveredDoc{doc: doc, covers: covers})
	}
	if len(eligible) < 2 {
		return nil
	}
	sort.Slice(eligible, func(i, j int) bool {
		return eligible[i].doc.Rel < eligible[j].doc.Rel
	})
	var findings []Finding
	for i := range eligible {
		earlier := eligible[i]
		for j := i + 1; j < len(eligible); j++ {
			later := eligible[j]
			sameType := earlier.doc.Meta.Type == later.doc.Meta.Type
			if !sameType && docsLinked(earlier.doc, later.doc) {
				continue
			}
			earlierCover, laterCover, ok := findOverlappingCover(earlier.covers, later.covers)
			if !ok {
				continue
			}
			var msg string
			if sameType {
				msg = fmt.Sprintf(
					"covers %q overlaps with %s doc %s (%q); consolidate into one doc",
					laterCover, earlier.doc.Meta.Type, earlier.doc.Rel, earlierCover,
				)
			} else {
				msg = fmt.Sprintf(
					"covers %q overlaps with %s doc %s (%q) without a related link; link them via related or consolidate",
					laterCover,
					earlier.doc.Meta.Type,
					earlier.doc.Rel,
					earlierCover,
				)
			}
			findings = append(findings, Finding{
				Path:     later.doc.Path,
				Rel:      later.doc.Rel,
				Rule:     "covers-overlap",
				Severity: severity,
				Message:  msg,
			})
		}
	}
	return findings
}

func cleanCovers(raw []string) []string {
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		entry := strings.TrimSpace(item)
		if entry == "" || coversProblem(entry) != "" {
			continue
		}
		out = append(out, path.Clean(entry))
	}
	return out
}

func docsLinked(a, b *Doc) bool {
	return (a.Meta.ID != "" && slices.Contains(b.Meta.Related, a.Meta.ID)) ||
		(b.Meta.ID != "" && slices.Contains(a.Meta.Related, b.Meta.ID))
}

func findOverlappingCover(earlier, later []string) (string, string, bool) {
	for _, lc := range later {
		for _, ec := range earlier {
			if pathUnder(ec, lc) || pathUnder(lc, ec) {
				return ec, lc, true
			}
		}
	}
	return "", "", false
}
