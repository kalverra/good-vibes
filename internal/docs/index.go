package docs

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/fsx"
)

// IndexFile is the generated docs map inside the docs root.
const IndexFile = "llms.txt"

// group is one doc type and its docs.
type group struct {
	name string
	docs []*Doc
}

// groups returns the docs-tree docs grouped by type, with groups and docs in
// stable order. High-level docs are left out: they live outside the docs root
// and have their own place in llms.txt.
func (s Scan) groups() []group {
	byType := map[string][]*Doc{}
	for _, doc := range s.Docs {
		name := doc.Meta.Type
		if name == "" {
			name = "other"
		}
		if s.isHighLevel(name) {
			continue
		}
		byType[name] = append(byType[name], doc)
	}
	names := make([]string, 0, len(byType))
	for name := range byType {
		names = append(names, name)
	}
	sort.Strings(names)
	groups := make([]group, 0, len(names))
	for _, name := range names {
		docs := byType[name]
		if name == DecisionType {
			sort.Slice(docs, func(i, j int) bool { return newestFirst(docs[i], docs[j]) })
		}
		groups = append(groups, group{name: name, docs: docs})
	}
	return groups
}

// newestFirst orders decision docs by close date, newest first. Two docs on
// the same day sort by id, and a doc with no close date sorts last.
func newestFirst(a, b *Doc) bool {
	aDate := strings.TrimSpace(a.Meta.Closed)
	bDate := strings.TrimSpace(b.Meta.Closed)
	if aDate != bDate {
		switch {
		case aDate == "":
			return false
		case bDate == "":
			return true
		default:
			return aDate > bDate
		}
	}
	if a.Meta.ID != b.Meta.ID {
		return a.Meta.ID < b.Meta.ID
	}
	return a.Rel < b.Rel
}

// isHighLevel reports whether a type names a configured high-level doc.
func (s Scan) isHighLevel(name string) bool {
	doc, ok := s.HighLevel[name]
	return ok && doc.Path != ""
}

// highLevelDocs returns the scanned high-level docs in configured name order.
func (s Scan) highLevelDocs() []*Doc {
	byType := make(map[string]*Doc, len(s.HighLevel))
	for _, doc := range s.Docs {
		if doc.NoFrontMatter {
			continue
		}
		if s.isHighLevel(doc.Meta.Type) {
			byType[doc.Meta.Type] = doc
		}
	}
	names := make([]string, 0, len(byType))
	for name := range byType {
		names = append(names, name)
	}
	sort.Strings(names)
	docs := make([]*Doc, 0, len(names))
	for _, name := range names {
		docs = append(docs, byType[name])
	}
	return docs
}

// Map is one generated docs map.
type Map struct {
	// Rel is the path relative to the docs root: "llms.txt",
	// "decisions/llms.txt", or "decisions/areas/herdr.txt".
	Rel  string
	Body []byte
}

// unsortedArea is the bucket for decision docs that name no area. It sorts last
// and only exists while such a doc does.
const unsortedArea = "unsorted"

// Maps renders every docs map: the main map first, then one map per type that
// sets own_map. When areas are declared, the decision type's own map becomes a
// top map with one link per area plus one map per area. A type with no docs gets
// no map, because it has nothing to move out of the main map.
func (s Scan) Maps(projectName string) []Map {
	maps := []Map{{Rel: IndexFile, Body: s.mainMap(projectName)}}
	for _, group := range s.groups() {
		docType, ok := s.Types[group.name]
		if !ok || !docType.OwnMap || docType.Dir == "" {
			continue
		}
		if group.name == DecisionType && len(s.Areas) > 0 {
			maps = append(maps, s.areaMaps(projectName, group, docType.Dir)...)
			continue
		}
		rel := path.Join(docType.Dir, IndexFile)
		maps = append(maps, Map{Rel: rel, Body: s.typeMap(projectName, group, docType.Dir)})
	}
	return maps
}

// areaBucket holds one area's docs split by whether a newer ADR replaces them.
type areaBucket struct {
	live     []*Doc
	replaced []*Doc
}

// areaMaps renders the top map and one map per area that has an ADR. Areas sort
// by name, with the unsorted bucket last.
func (s Scan) areaMaps(projectName string, group group, dir string) []Map {
	replacedBy := replacedBy(group.docs)
	buckets, names := s.areaBuckets(group, replacedBy)
	maps := []Map{{
		Rel:  path.Join(dir, IndexFile),
		Body: s.areaTopMap(projectName, buckets, names),
	}}
	for _, name := range names {
		maps = append(maps, Map{
			Rel:  path.Join(areaMapDir(dir), name+".txt"),
			Body: s.areaMap(projectName, dir, buckets[name], replacedBy),
		})
	}
	return maps
}

// areaBuckets groups a type's docs by area and returns the groups in map order:
// declared or undeclared names by name, then unsorted last.
func (s Scan) areaBuckets(group group, replaced map[string][]*Doc) (map[string]*areaBucket, []string) {
	buckets := make(map[string]*areaBucket)
	for _, doc := range group.docs {
		name := strings.TrimSpace(doc.Meta.Area)
		if name == "" || !config.ValidAreaName(name) {
			name = unsortedArea
		}
		bucket, ok := buckets[name]
		if !ok {
			bucket = &areaBucket{}
			buckets[name] = bucket
		}
		if len(replaced[doc.Meta.ID]) > 0 {
			bucket.replaced = append(bucket.replaced, doc)
			continue
		}
		bucket.live = append(bucket.live, doc)
	}
	names := make([]string, 0, len(buckets))
	for name := range buckets {
		names = append(names, name)
	}
	sort.Slice(names, func(i, j int) bool {
		iUnsorted := names[i] == unsortedArea
		jUnsorted := names[j] == unsortedArea
		if iUnsorted != jUnsorted {
			return jUnsorted
		}
		return names[i] < names[j]
	})
	for _, bucket := range buckets {
		sort.Slice(bucket.live, func(i, j int) bool { return newestFirst(bucket.live[i], bucket.live[j]) })
		sort.Slice(bucket.replaced, func(i, j int) bool {
			return newestFirst(bucket.replaced[i], bucket.replaced[j])
		})
	}
	return buckets, names
}

// replacedBy maps a replaced ADR id to the ADRs that name it in replaces.
func replacedBy(docs []*Doc) map[string][]*Doc {
	replacedBy := make(map[string][]*Doc)
	for _, doc := range docs {
		for _, id := range doc.Meta.Replaces {
			replacedBy[id] = append(replacedBy[id], doc)
		}
	}
	for id := range replacedBy {
		sort.Slice(replacedBy[id], func(i, j int) bool {
			return replacedBy[id][i].Meta.ID < replacedBy[id][j].Meta.ID
		})
	}
	return replacedBy
}

// areaTopMap renders one line per area: title, summary, live count, and link.
func (s Scan) areaTopMap(projectName string, buckets map[string]*areaBucket, names []string) []byte {
	var out strings.Builder
	writeMapHeader(&out, projectName)
	out.WriteString("\n## Areas\n\n")
	for _, name := range names {
		bucket := buckets[name]
		fmt.Fprintf(&out, "- [%s](%s): %s %s\n",
			titleCase(name),
			path.Join("areas", name+".txt"),
			sentence(s.areaSummary(name)),
			areaCount(len(bucket.live), len(bucket.replaced)),
		)
	}
	return []byte(out.String())
}

// areaSummary returns the declared summary, with a bucket-specific fallback.
func (s Scan) areaSummary(name string) string {
	if name == unsortedArea {
		return "Decisions that name no area yet."
	}
	if area, ok := s.Areas[name]; ok {
		return area.Summary
	}
	return "(no summary)"
}

// areaCount renders the live and replaced counts one top-map line ends with.
func areaCount(live, replaced int) string {
	count := fmt.Sprintf("%d live", live)
	if replaced > 0 {
		count += fmt.Sprintf(", %d replaced", replaced)
	}
	return count + "."
}

// areaMap renders one area's map, live ADRs first, then replaced ones. Links
// resolve from the area folder, one level below the decisions folder.
func (s Scan) areaMap(projectName, dir string, bucket *areaBucket, replacedBy map[string][]*Doc) []byte {
	var out strings.Builder
	writeMapHeader(&out, projectName)
	if len(bucket.live) > 0 {
		out.WriteString("\n## Live\n\n")
		for _, doc := range bucket.live {
			writeAreaDoc(&out, doc, dir, "")
		}
	}
	if len(bucket.replaced) > 0 {
		out.WriteString("\n## Replaced\n\n")
		for _, doc := range bucket.replaced {
			writeAreaDoc(&out, doc, dir, replacedClause(doc, dir, replacedBy))
		}
	}
	return []byte(out.String())
}

// writeAreaDoc writes one ADR line, with the date and the replaced clause when
// it has them.
func writeAreaDoc(out *strings.Builder, doc *Doc, dir, clause string) {
	summary := doc.summaryOrFallback()
	if clause != "" {
		summary = sentence(summary)
		clause = " " + clause
	}
	fmt.Fprintf(out, "- [%s](%s)%s: %s%s\n", doc.titleOrFallback(), areaLink(doc, dir), mapDate(doc), summary, clause)
}

// mapDate returns the close date a map line shows, or "" for an undated doc.
func mapDate(doc *Doc) string {
	closed := strings.TrimSpace(doc.Meta.Closed)
	if closed == "" {
		return ""
	}
	return " (" + closed + ")"
}

// replacedClause names the ADRs that replace doc, or returns "" for a live one.
func replacedClause(doc *Doc, dir string, replacedBy map[string][]*Doc) string {
	replacers := replacedBy[doc.Meta.ID]
	if len(replacers) == 0 {
		return ""
	}
	links := make([]string, 0, len(replacers))
	for _, replacer := range replacers {
		links = append(links, fmt.Sprintf("[%s](%s)", replacer.titleOrFallback(), areaLink(replacer, dir)))
	}
	return "Replaced by " + strings.Join(links, ", ") + "."
}

// areaLink returns doc's path relative to the area map's folder.
func areaLink(doc *Doc, dir string) string {
	rel, err := filepath.Rel(
		filepath.FromSlash(areaMapDir(dir)),
		filepath.FromSlash(doc.DocsRel),
	)
	if err != nil {
		return doc.DocsRel
	}
	return filepath.ToSlash(rel)
}

// areaMapDir returns the folder holding one type's area maps.
func areaMapDir(dir string) string {
	return path.Join(dir, "areas")
}

// sentence ends text with a period unless it already ends a sentence.
func sentence(text string) string {
	text = strings.TrimSpace(text)
	if text == "" || strings.ContainsAny(text[len(text)-1:], ".!?") {
		return text
	}
	return text + "."
}

// LLMSTxt renders the main docs map that agents read first.
func (s Scan) LLMSTxt(projectName string) []byte {
	return s.Maps(projectName)[0].Body
}

// mainMap renders the project, the high-level docs, and one section per doc
// type. A type with its own map gets one link line in place of its docs.
func (s Scan) mainMap(projectName string) []byte {
	var out strings.Builder
	writeMapHeader(&out, projectName)
	if highLevel := s.highLevelDocs(); len(highLevel) > 0 {
		out.WriteString("\n## High-level\n\n")
		for _, doc := range highLevel {
			fmt.Fprintf(&out, "- [%s](%s): %s\n", doc.titleOrFallback(), doc.DocsRel, doc.summaryOrFallback())
		}
	}
	for _, group := range s.groups() {
		fmt.Fprintf(&out, "\n## %s\n\n", titleCase(group.name))
		docType, ok := s.Types[group.name]
		if ok && docType.OwnMap && docType.Dir != "" {
			rel := path.Join(docType.Dir, IndexFile)
			fmt.Fprintf(&out, "- [%s map](%s): Listed in its own map.\n", titleCase(group.name), rel)
			continue
		}
		for _, doc := range group.docs {
			fmt.Fprintf(
				&out,
				"- [%s](%s)%s: %s\n",
				doc.titleOrFallback(),
				doc.DocsRel,
				mapDate(doc),
				doc.summaryOrFallback(),
			)
		}
	}
	return []byte(out.String())
}

// typeMap renders one type's own map. Links resolve from the map's folder.
func (s Scan) typeMap(projectName string, group group, dir string) []byte {
	var out strings.Builder
	writeMapHeader(&out, projectName)
	fmt.Fprintf(&out, "\n## %s\n\n", titleCase(group.name))
	for _, doc := range group.docs {
		link := strings.TrimPrefix(doc.DocsRel, strings.TrimSuffix(dir, "/")+"/")
		fmt.Fprintf(&out, "- [%s](%s)%s: %s\n", doc.titleOrFallback(), link, mapDate(doc), doc.summaryOrFallback())
	}
	return []byte(out.String())
}

// writeMapHeader writes the header every docs map carries.
func writeMapHeader(out *strings.Builder, projectName string) {
	fmt.Fprintf(out, "# %s\n\n", projectName)
	out.WriteString("> Docs map generated by `good-vibes docs index`. Edit the docs, then regenerate this file.\n")
}

// navFile is the generated site nav. It is JSON so any static site generator
// can read it without good-vibes knowing the generator.
type navFile struct {
	Groups []navGroup `json:"groups"`
}

type navGroup struct {
	Type  string   `json:"type"`
	Title string   `json:"title"`
	Docs  []navDoc `json:"docs"`
}

type navDoc struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Path    string `json:"path"`
	Summary string `json:"summary"`
}

// NavJSON renders the docs tree as site nav. High-level docs are left out:
// they live outside the docs root, so a site rooted there cannot resolve their
// paths. LLMSTxt lists them instead.
func (s Scan) NavJSON() ([]byte, error) {
	nav := navFile{Groups: make([]navGroup, 0)}
	for _, group := range s.groups() {
		entry := navGroup{Type: group.name, Title: titleCase(group.name), Docs: make([]navDoc, 0, len(group.docs))}
		for _, doc := range group.docs {
			entry.Docs = append(entry.Docs, navDoc{
				ID:      doc.Meta.ID,
				Title:   doc.titleOrFallback(),
				Path:    doc.DocsRel,
				Summary: doc.Meta.Summary,
			})
		}
		nav.Groups = append(nav.Groups, entry)
	}
	encoded, err := json.MarshalIndent(nav, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode nav: %w", err)
	}
	return append(encoded, '\n'), nil
}

// WriteIndex writes every docs map and, when navPath is set, the nav file. It
// deletes area maps no longer in the set, so a removed or renamed area leaves
// nothing behind. Paths are relative to the project root. It returns the files
// it changed, so a second run on the same tree reports nothing.
func (t *Tree) WriteIndex(projectName, navPath string) ([]string, error) {
	scan, err := t.Scan()
	if err != nil {
		return nil, err
	}
	maps := scan.Maps(projectName)
	wanted := make(map[string]bool, len(maps))
	written := make([]string, 0, len(maps))
	for _, docMap := range maps {
		indexPath := filepath.Join(t.Root, filepath.FromSlash(docMap.Rel))
		wrote, err := writeIndexFile(indexPath, docMap.Body)
		if err != nil {
			return nil, fmt.Errorf("write %s: %w", indexPath, err)
		}
		wanted[docMap.Rel] = true
		if wrote {
			written = append(written, indexPath)
		}
	}
	orphans, err := t.orphanAreaMaps(scan, wanted)
	if err != nil {
		return nil, err
	}
	for _, rel := range orphans {
		orphanPath := filepath.Join(t.Root, filepath.FromSlash(rel))
		if err := os.Remove(orphanPath); err != nil {
			return nil, fmt.Errorf("remove orphan map %s: %w", rel, err)
		}
		written = append(written, orphanPath)
	}
	if navPath != "" {
		nav, err := scan.NavJSON()
		if err != nil {
			return nil, err
		}
		navFile := filepath.Join(t.ProjectDir, navPath)
		wrote, err := writeIndexFile(navFile, nav)
		if err != nil {
			return nil, fmt.Errorf("write %s: %w", navFile, err)
		}
		if wrote {
			written = append(written, navFile)
		}
	}
	rels := make([]string, 0, len(written))
	for _, path := range written {
		rel, err := relPath(t.ProjectDir, path)
		if err != nil {
			return nil, err
		}
		rels = append(rels, rel)
	}
	return rels, nil
}

// writeIndexFile writes body only when path does not already hold it. A
// generated map that matches leaves its bytes and mtime alone, so a repeated
// index refresh writes nothing.
func writeIndexFile(path string, body []byte) (bool, error) {
	have, err := os.ReadFile(path) //nolint:gosec // path is a generated map under the docs root
	if err == nil {
		if bytes.Equal(have, body) {
			return false, nil
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return false, err
	}
	if err := fsx.WriteFile(path, body); err != nil {
		return false, err
	}
	return true, nil
}

// orphanAreaMaps returns every generated area map on disk that the current scan
// would not write, relative to the docs root. It is the one rule for what counts
// as an orphan: WriteIndex deletes this list and StaleIndexes reports it.
func (t *Tree) orphanAreaMaps(scan Scan, wanted map[string]bool) ([]string, error) {
	var orphans []string
	for _, docType := range scan.Types {
		if !docType.OwnMap || docType.Dir == "" {
			continue
		}
		relDir := areaMapDir(docType.Dir)
		folder := filepath.Join(t.Root, filepath.FromSlash(relDir))
		entries, err := os.ReadDir(folder)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", folder, err)
		}
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".txt") {
				continue
			}
			rel := path.Join(relDir, entry.Name())
			if wanted[rel] {
				continue
			}
			orphans = append(orphans, rel)
		}
	}
	sort.Strings(orphans)
	return orphans, nil
}

// KeepsIndex reports whether a project maintains generated docs maps: it has
// the main index on disk or it configures a nav file. A writer must not add an
// index a project never kept, and a reader must not report one.
func (t *Tree) KeepsIndex(navPath string) bool {
	return navPath != "" || t.mainIndexExists()
}

// mainIndexExists reports whether the main docs map is on disk.
func (t *Tree) mainIndexExists() bool {
	_, err := os.Stat(filepath.Join(t.Root, IndexFile))
	return err == nil
}

// StaleIndexes returns the generated files that are missing or differ,
// relative to the project root. An orphan area map comes first. A missing main
// map means the project opted out of generated maps, so no map is reported. A
// missing own map is reported when the main map exists, because the main map
// links it. A configured nav file is always reported when missing.
func (t *Tree) StaleIndexes(scan Scan, projectName, navPath string) []string {
	if !t.KeepsIndex(navPath) {
		return nil
	}
	var stale []string
	if t.mainIndexExists() {
		maps := scan.Maps(projectName)
		wanted := make(map[string]bool, len(maps))
		for _, docMap := range maps {
			wanted[docMap.Rel] = true
		}
		orphans, err := t.orphanAreaMaps(scan, wanted)
		if err == nil {
			for _, orphan := range orphans {
				if projectRel, relErr := relPath(
					t.ProjectDir,
					filepath.Join(t.Root, filepath.FromSlash(orphan)),
				); relErr == nil {
					orphan = projectRel
				}
				stale = append(stale, orphan)
			}
		}
		for _, docMap := range maps {
			full := filepath.Join(t.Root, filepath.FromSlash(docMap.Rel))
			have, readErr := os.ReadFile(full) //nolint:gosec // path is built from the docs root
			if readErr == nil && bytes.Equal(have, docMap.Body) {
				continue
			}
			rel, relErr := relPath(t.ProjectDir, full)
			if relErr != nil {
				rel = docMap.Rel
			}
			stale = append(stale, rel)
		}
	}
	if navPath == "" {
		return stale
	}
	wantNav, err := scan.NavJSON()
	if err != nil {
		return append(stale, navPath)
	}
	haveNav, err := os.ReadFile(filepath.Join(t.ProjectDir, navPath)) //nolint:gosec // path comes from config
	if err != nil || !bytes.Equal(haveNav, wantNav) {
		stale = append(stale, navPath)
	}
	return stale
}

// titleCase upper-cases the first letter of a type name for group headings.
func titleCase(name string) string {
	if name == "" {
		return name
	}
	return strings.ToUpper(name[:1]) + name[1:]
}
