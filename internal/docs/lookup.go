package docs

import (
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// LookupMatch is a doc matched by Scan.ForPaths together with the reason it
// matched.
type LookupMatch struct {
	Doc   *Doc
	Match string
}

// LookupResult groups living docs and decision docs matched by Scan.ForPaths.
type LookupResult struct {
	Living    []LookupMatch
	Decisions []LookupMatch
}

// ForPaths returns living docs whose covers overlap paths and decision docs
// whose touched paths overlap paths or whose related IDs reference a matched
// living doc. Living matches are sorted by doc path, and decisions newest
// first with undated ones last.
func (s Scan) ForPaths(paths []string) LookupResult {
	queries := cleanQueryPaths(paths)
	if len(queries) == 0 {
		return LookupResult{}
	}

	var result LookupResult
	matchedLivingIDs := make(map[string]bool)

	for _, doc := range s.Docs {
		if doc.NoFrontMatter || doc.Meta.Type == "decision" {
			continue
		}
		if entry, ok := matchAnyPath(doc.Meta.Covers, queries); ok {
			result.Living = append(result.Living, LookupMatch{
				Doc:   doc,
				Match: "covers " + entry,
			})
			if doc.Meta.ID != "" {
				matchedLivingIDs[doc.Meta.ID] = true
			}
		}
	}

	for _, doc := range s.Docs {
		if doc.NoFrontMatter || doc.Meta.Type != "decision" {
			continue
		}
		if entry, ok := matchAnyPath(doc.Meta.Touched, queries); ok {
			result.Decisions = append(result.Decisions, LookupMatch{
				Doc:   doc,
				Match: "touched " + entry,
			})
			continue
		}
		if relID, ok := firstMatchingID(doc.Meta.Related, matchedLivingIDs); ok {
			result.Decisions = append(result.Decisions, LookupMatch{
				Doc:   doc,
				Match: "related " + relID,
			})
		}
	}

	sort.Slice(result.Living, func(i, j int) bool { return result.Living[i].Doc.Rel < result.Living[j].Doc.Rel })
	SortDecisions(result.Decisions)
	return result
}

// SortDecisions orders decision matches newest first, ties by id, and a match
// with no close date last. The map lists use the same order.
func SortDecisions(matches []LookupMatch) {
	sort.SliceStable(matches, func(i, j int) bool {
		return newestFirst(matches[i].Doc, matches[j].Doc)
	})
}

// ReplacedBy maps an ADR id to the decision docs that name it in replaces. It
// is the same live/replaced rule the maps use, so a read surface can mark a
// replaced ADR as history without editing it.
func (s Scan) ReplacedBy() map[string][]*Doc {
	decisions := make([]*Doc, 0, len(s.Docs))
	for _, doc := range s.Docs {
		if doc.NoFrontMatter || doc.Meta.Type != "decision" {
			continue
		}
		decisions = append(decisions, doc)
	}
	return replacedBy(decisions)
}

// cleanQueryPaths normalizes query paths to unique, sorted project-relative
// slash paths.
func cleanQueryPaths(paths []string) []string {
	seen := make(map[string]bool, len(paths))
	for _, raw := range paths {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		clean := path.Clean(filepath.ToSlash(trimmed))
		if clean == "" || clean == "." || escapesRoot(clean) {
			continue
		}
		seen[clean] = true
	}
	out := make([]string, 0, len(seen))
	for p := range seen {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

// matchAnyPath returns the first cleaned entry in entries that overlaps any
// path in queries (either query is under entry or entry is under query).
func matchAnyPath(entries, queries []string) (string, bool) {
	for _, raw := range entries {
		entry := path.Clean(filepath.ToSlash(strings.TrimSpace(raw)))
		if entry == "" || entry == "." {
			continue
		}
		for _, q := range queries {
			if pathUnder(q, entry) || pathUnder(entry, q) {
				return entry, true
			}
		}
	}
	return "", false
}

// firstMatchingID returns the first ID in ids present in set.
func firstMatchingID(ids []string, set map[string]bool) (string, bool) {
	for _, id := range ids {
		if set[id] {
			return id, true
		}
	}
	return "", false
}
