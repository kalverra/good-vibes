package docs

import (
	"fmt"
	"path"
	"slices"
	"sort"
	"strings"
)

// OtherArea is the heading for ADRs whose area is empty or undeclared. It
// always prints last.
const OtherArea = "Other"

// ReleaseEntry is one ADR in a release and the ADRs it replaces.
type ReleaseEntry struct {
	Doc      *Doc
	Replaced []*Doc // ADRs at the release revision that Doc.Meta.Replaces names
}

// ReleaseArea is one area's ADRs in a release. Name is empty for the unsorted
// bucket, which renders as OtherArea.
type ReleaseArea struct {
	Name    string
	Entries []ReleaseEntry
}

// ReleaseNotes holds the ADRs that closed in a release. Breaking holds every
// ADR with a breaking note and no other section repeats them.
type ReleaseNotes struct {
	Breaking []ReleaseEntry
	Areas    []ReleaseArea
	Warnings []string
}

// PlanRelease selects the ADRs present at toFiles whose slug was not present in
// fromSlugs. toFiles is keyed by project-relative slash path; a missing folder
// is an empty map. Areas is the declared area order. A file that fails to parse
// becomes a warning, so one bad ADR never blocks a release.
func PlanRelease(fromSlugs map[string]bool, toFiles map[string][]byte, areas []string) ReleaseNotes {
	rels := make([]string, 0, len(toFiles))
	for rel := range toFiles {
		rels = append(rels, rel)
	}
	sort.Strings(rels)

	var notes ReleaseNotes
	byID := make(map[string]*Doc)
	seen := make(map[string]bool)
	entries := make([]ReleaseEntry, 0, len(rels))
	for _, rel := range rels {
		if !strings.HasSuffix(strings.ToLower(rel), ".md") {
			continue
		}
		doc, err := ParseDoc(rel, toFiles[rel])
		if err != nil {
			notes.Warnings = append(notes.Warnings, fmt.Sprintf("%s: %v", rel, err))
			continue
		}
		if !IsADR(doc) {
			continue
		}
		slug := ADRSlug(rel)
		if slug == "" {
			continue
		}
		if seen[slug] {
			notes.Warnings = append(
				notes.Warnings,
				fmt.Sprintf("%s: duplicate ADR slug %q", rel, slug),
			)
			continue
		}
		seen[slug] = true
		byID[doc.Meta.ID] = doc
		if fromSlugs[slug] {
			continue
		}
		entries = append(entries, ReleaseEntry{Doc: doc})
	}

	for i := range entries {
		entries[i].Replaced = replacedDocs(entries[i].Doc, byID)
	}
	sortEntries(entries)

	breaking := make([]ReleaseEntry, 0)
	buckets := make(map[string][]ReleaseEntry)
	for _, entry := range entries {
		if strings.TrimSpace(entry.Doc.Meta.Breaking) != "" {
			breaking = append(breaking, entry)
			continue
		}
		area := strings.TrimSpace(entry.Doc.Meta.Area)
		if !slices.Contains(areas, area) || area == "" {
			area = ""
		}
		buckets[area] = append(buckets[area], entry)
	}
	notes.Breaking = breaking
	for _, area := range areas {
		if entries := buckets[area]; len(entries) > 0 {
			notes.Areas = append(notes.Areas, ReleaseArea{Name: area, Entries: entries})
			delete(buckets, area)
		}
	}
	if other := buckets[""]; len(other) > 0 {
		notes.Areas = append(notes.Areas, ReleaseArea{Name: "", Entries: other})
	}
	return notes
}

// Markdown renders the notes for a release body. link turns a project-relative
// path into a URL; when it returns "", the entry prints without a link.
func (n ReleaseNotes) Markdown(link func(rel string) string) string {
	if len(n.Breaking) == 0 && len(n.Areas) == 0 {
		return "No changes closed in this release.\n"
	}
	var body strings.Builder
	if len(n.Breaking) > 0 {
		writeReleaseSection(&body, "Breaking changes", n.Breaking, link)
	}
	for _, area := range n.Areas {
		name := area.Name
		if name == "" {
			name = OtherArea
		}
		writeReleaseSection(&body, name, area.Entries, link)
	}
	return body.String()
}

// writeReleaseSection writes one heading and its entries, with a blank line
// before every heading after the first.
func writeReleaseSection(body *strings.Builder, heading string, entries []ReleaseEntry, link func(rel string) string) {
	if body.Len() > 0 {
		body.WriteByte('\n')
	}
	fmt.Fprintf(body, "## %s\n\n", heading)
	for _, entry := range entries {
		writeReleaseEntry(body, entry, link)
	}
}

// writeReleaseEntry writes one bullet, then its Replaces line. A breaking entry
// prints its breaking note, which says what broke and what to do, in place of
// the summary.
func writeReleaseEntry(body *strings.Builder, entry ReleaseEntry, link func(rel string) string) {
	doc := entry.Doc
	title := releaseTitle(doc)
	fmt.Fprintf(body, "- **%s**", title)
	if detail := releaseDetail(doc); detail != "" {
		fmt.Fprintf(body, " - %s", detail)
	}
	if ref := releaseLink(doc, link); ref != "" {
		fmt.Fprintf(body, " ([ADR](%s))", ref)
	}
	body.WriteByte('\n')
	if len(entry.Replaced) == 0 {
		return
	}
	links := make([]string, 0, len(entry.Replaced))
	for _, replaced := range entry.Replaced {
		label := releaseTitle(replaced)
		if ref := releaseLink(replaced, link); ref != "" {
			label = fmt.Sprintf("[%s](%s)", label, ref)
		}
		links = append(links, label)
	}
	fmt.Fprintf(body, "  - Replaces: %s\n", strings.Join(links, ", "))
}

// releaseDetail returns the breaking note when set, so the Breaking section
// tells a reader what to do, then the summary.
func releaseDetail(doc *Doc) string {
	if breaking := strings.TrimSpace(doc.Meta.Breaking); breaking != "" {
		return breaking
	}
	return strings.TrimSpace(doc.Meta.Summary)
}

// releaseLink asks link for the doc's URL and returns "" when the callback does.
func releaseLink(doc *Doc, link func(rel string) string) string {
	if link == nil {
		return ""
	}
	return link(doc.Rel)
}

// releaseTitle returns the title, then the id, then the slug.
func releaseTitle(doc *Doc) string {
	switch {
	case strings.TrimSpace(doc.Meta.Title) != "":
		return strings.TrimSpace(doc.Meta.Title)
	case strings.TrimSpace(doc.Meta.ID) != "":
		return strings.TrimSpace(doc.Meta.ID)
	default:
		return ADRSlug(doc.Rel)
	}
}

// replacedDocs resolves the ids in doc's replaces field. A missing id is
// skipped, so a note never fails on a stale reference.
func replacedDocs(doc *Doc, byID map[string]*Doc) []*Doc {
	var replaced []*Doc
	for _, id := range doc.Meta.Replaces {
		if target, ok := byID[strings.TrimSpace(id)]; ok {
			replaced = append(replaced, target)
		}
	}
	return replaced
}

// sortEntries orders ADRs by closed date, then slug, so a release reads in the
// order changes landed and a rerun prints the same bytes.
func sortEntries(entries []ReleaseEntry) {
	sort.SliceStable(entries, func(i, j int) bool {
		left := strings.TrimSpace(entries[i].Doc.Meta.Closed)
		right := strings.TrimSpace(entries[j].Doc.Meta.Closed)
		if left != right {
			return left < right
		}
		return ADRSlug(entries[i].Doc.Rel) < ADRSlug(entries[j].Doc.Rel)
	})
}

// ADRSlug returns a Markdown path's file stem, the slug an ADR is keyed by, or
// "" when the path is not Markdown. The release command and PlanRelease both
// use it, so the from and to sides of the comparison cannot drift apart.
func ADRSlug(rel string) string {
	if !strings.HasSuffix(strings.ToLower(rel), ".md") {
		return ""
	}
	return strings.TrimSuffix(path.Base(rel), ".md")
}
