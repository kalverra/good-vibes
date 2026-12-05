package docs

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"unicode"

	"gopkg.in/yaml.v3"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/frontmatter"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/markdown"
	"github.com/kalverra/good-vibes/internal/templates"
)

// Adopted is one doc `docs adopt` gave front matter. TypeReason says how the
// type was chosen: folder, keyword, or default. A reviewer checks every guess
// in the diff before committing.
type Adopted struct {
	Rel        string
	ID         string
	Title      string
	Type       string
	TypeReason string
	Summary    string
}

// Skipped is one doc `docs adopt` left alone, and why. A malformed block must
// be fixed by hand because prepending a second header would corrupt it.
type Skipped struct {
	Rel    string
	Reason string
}

// malformedFrontMatterReason is the skip message for a doc that opens a front
// matter block without closing it.
const malformedFrontMatterReason = "malformed front matter, fix by hand"

// adoptKeywordTypes are the doc-type names a file stem or heading can name
// when its folder says nothing. Decision is never guessed: an undated hand
// list is not an ADR.
var adoptKeywordTypes = []string{"runbook", "reference", "concept"}

// Adopt gives front matter to every doc under the docs root that has none. With
// paths, it limits the work to those files and folders, which must sit under
// the docs root. It never moves a file, never touches a doc that already has
// front matter, and skips high-level docs. write=false plans without writing.
// It returns the docs it adopted and the docs it left alone, such as one with
// malformed front matter that only a person can fix.
func (s Scan) Adopt(cfg config.DocsConfig, paths []string, write bool) ([]Adopted, []Skipped, error) {
	root := cfg.RootDir()
	filters, err := adoptFilters(s.ProjectDir, root, paths)
	if err != nil {
		return nil, nil, err
	}
	used := make(map[string]bool, len(s.Docs))
	for _, doc := range s.Docs {
		if doc.Meta.ID != "" {
			used[doc.Meta.ID] = true
		}
	}
	candidates := make([]Broken, 0)
	skipped := make([]Skipped, 0)
	for _, broken := range s.Broken {
		if !underDocsRoot(broken.Rel, root) {
			continue
		}
		if !matchesAdoptFilters(broken.Rel, filters) {
			continue
		}
		if errors.Is(broken.Err, ErrMalformedFrontMatter) {
			skipped = append(skipped, Skipped{Rel: broken.Rel, Reason: malformedFrontMatterReason})
			continue
		}
		if !errors.Is(broken.Err, ErrNoFrontMatter) {
			continue
		}
		candidates = append(candidates, broken)
	}
	sort.Slice(candidates, func(i, j int) bool { return candidates[i].Rel < candidates[j].Rel })

	adopted := make([]Adopted, 0, len(candidates))
	for _, broken := range candidates {
		absolute := filepath.Join(s.ProjectDir, filepath.FromSlash(broken.Rel))
		content, err := os.ReadFile(absolute) //nolint:gosec // path comes from the scanned docs tree
		if err != nil {
			return adopted, skipped, fmt.Errorf("read %s: %w", broken.Rel, err)
		}
		if _, _, ok := frontmatter.Split(content); ok {
			// The file gained front matter after the scan; leave it alone.
			continue
		}
		if frontmatter.Opens(content) {
			// An opening delimiter with no valid close is already a hand-made
			// block. Prepending a second one would corrupt the file.
			skipped = append(skipped, Skipped{Rel: broken.Rel, Reason: malformedFrontMatterReason})
			continue
		}
		docsRel := docsRelative(broken.Rel, root)
		stem := strings.TrimSuffix(path.Base(docsRel), path.Ext(docsRel))
		title := adoptTitle(content, stem)
		typeName, reason := adoptType(cfg, docsRel, stem, title)
		entry := Adopted{
			Rel:        broken.Rel,
			ID:         adoptID(stem, docsRel, used),
			Title:      title,
			Type:       typeName,
			TypeReason: reason,
			Summary:    adoptSummary(content, title, cfg.Lint.SummaryMax),
		}
		used[entry.ID] = true
		header, err := yaml.Marshal(FrontMatter{
			ID:      entry.ID,
			Title:   entry.Title,
			Type:    entry.Type,
			Summary: entry.Summary,
		})
		if err != nil {
			return adopted, skipped, fmt.Errorf("render %s front matter: %w", broken.Rel, err)
		}
		if write {
			if err := fsx.WriteFileAtomic(absolute, frontmatter.Join(header, content)); err != nil {
				return adopted, skipped, fmt.Errorf("write %s: %w", broken.Rel, err)
			}
		}
		adopted = append(adopted, entry)
	}
	sort.Slice(skipped, func(i, j int) bool { return skipped[i].Rel < skipped[j].Rel })
	return adopted, skipped, nil
}

// adoptFilters resolves the paths a caller named. An empty list means every doc
// under the root.
func adoptFilters(projectDir, root string, paths []string) ([]string, error) {
	if len(paths) == 0 {
		return nil, nil
	}
	filters := make([]string, 0, len(paths))
	for _, raw := range paths {
		rel := path.Clean(filepath.ToSlash(raw))
		if !underDocsRoot(rel, root) {
			return nil, fmt.Errorf("path %q is outside the docs root %s", raw, root)
		}
		absolute := filepath.Join(projectDir, filepath.FromSlash(rel))
		info, err := os.Stat(absolute)
		if errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("path %q does not exist", raw)
		}
		if err != nil {
			return nil, fmt.Errorf("check %s: %w", raw, err)
		}
		if info.IsDir() {
			filters = append(filters, strings.TrimSuffix(rel, "/")+"/")
		} else {
			filters = append(filters, rel)
		}
	}
	return filters, nil
}

// underDocsRoot reports whether rel is the docs root or a path below it.
func underDocsRoot(rel, root string) bool {
	if root == "." {
		return true
	}
	return rel == root || strings.HasPrefix(rel, root+"/")
}

// docsRelative returns rel with the docs root removed.
func docsRelative(rel, root string) string {
	if root == "." {
		return rel
	}
	return strings.TrimPrefix(rel, root+"/")
}

// matchesAdoptFilters reports whether rel matches one named file or folder. An
// empty filter list matches every file.
func matchesAdoptFilters(rel string, filters []string) bool {
	if len(filters) == 0 {
		return true
	}
	for _, filter := range filters {
		if strings.HasSuffix(filter, "/") {
			if strings.HasPrefix(rel, filter) {
				return true
			}
			continue
		}
		if rel == filter {
			return true
		}
	}
	return false
}

// adoptTitle returns the first level-one heading, else the stem in title case.
func adoptTitle(content []byte, stem string) string {
	if title := markdown.Title(string(content)); title != "" {
		return title
	}
	return templates.TitleFromSlug(slugify(stem))
}

// adoptID turns a file stem into a lowercase slug, prefixing parent folders on
// a clash with an existing or earlier adopted id.
func adoptID(stem, docsRel string, used map[string]bool) string {
	base := slugify(stem)
	if base == "" {
		base = "doc"
	}
	if !used[base] {
		return base
	}
	parent := path.Dir(docsRel)
	if parent == "." || parent == "/" {
		parent = ""
	}
	prefix := slugify(strings.ReplaceAll(parent, "/", "-"))
	candidate := base
	if prefix != "" {
		candidate = prefix + "-" + base
	}
	if !used[candidate] {
		return candidate
	}
	for i := 2; ; i++ {
		numbered := fmt.Sprintf("%s-%d", candidate, i)
		if !used[numbered] {
			return numbered
		}
	}
}

// slugify lowers text and turns every run outside letters and digits into one
// hyphen.
func slugify(text string) string {
	var out strings.Builder
	out.Grow(len(text))
	hyphen := false
	for _, r := range strings.ToLower(text) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if hyphen && out.Len() > 0 {
				out.WriteByte('-')
			}
			hyphen = false
			out.WriteRune(r)
			continue
		}
		hyphen = true
	}
	return out.String()
}

// adoptType picks the configured type whose folder holds the doc, else a type
// named by the stem or heading, else guide. It never picks decision.
func adoptType(cfg config.DocsConfig, docsRel, stem, title string) (string, string) {
	names := make([]string, 0, len(cfg.Types))
	for name := range cfg.Types {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if name == DecisionType {
			continue
		}
		dir := path.Clean(filepath.ToSlash(cfg.Types[name].Dir))
		if dir == "." || dir == "" {
			continue
		}
		if docsRel == dir || strings.HasPrefix(docsRel, dir+"/") {
			return name, "folder"
		}
	}
	haystack := strings.ToLower(stem + " " + title)
	for _, name := range adoptKeywordTypes {
		if _, ok := cfg.Types[name]; !ok {
			continue
		}
		if strings.Contains(haystack, name) {
			return name, "keyword"
		}
	}
	return "guide", "default"
}

// adoptSummary returns the first prose sentence that passes the summary rule,
// else the title as a sentence.
func adoptSummary(content []byte, title string, limit int) string {
	for _, paragraph := range proseParagraphs(string(content)) {
		for _, sentence := range sentenceCandidates(paragraph) {
			if sentence == "" {
				continue
			}
			if SummaryProblem(sentence, limit) == "" {
				return sentence
			}
		}
	}
	return title + "."
}

// proseParagraphs returns the body's prose paragraphs, skipping headings,
// fences, comments, lists, tables, and blockquotes.
func proseParagraphs(body string) []string {
	paragraphs := make([]string, 0)
	lines := make([]string, 0, 4)
	flush := func() {
		if len(lines) > 0 {
			paragraphs = append(paragraphs, strings.Join(lines, " "))
			lines = lines[:0]
		}
	}
	inFence, inComment := false, false
	for line := range strings.SplitSeq(body, "\n") {
		trimmed := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(trimmed, "```"), strings.HasPrefix(trimmed, "~~~"):
			inFence = !inFence
			flush()
		case inFence:
			continue
		case inComment:
			if strings.Contains(trimmed, "-->") {
				inComment = false
			}
		case strings.HasPrefix(trimmed, "<!--"):
			if !strings.Contains(trimmed, "-->") {
				inComment = true
			}
			flush()
		case trimmed == "":
			flush()
		default:
			if _, _, ok := markdown.ParseHeading(trimmed); ok || skipProseLine(trimmed) {
				flush()
				continue
			}
			lines = append(lines, trimmed)
		}
	}
	flush()
	return paragraphs
}

// skipProseLine reports whether a line is list, table, quote, rule, or
// directive syntax rather than a summary sentence.
func skipProseLine(line string) bool {
	switch {
	case strings.HasPrefix(line, "- "), strings.HasPrefix(line, "* "), strings.HasPrefix(line, "+ "):
		return true
	case strings.HasPrefix(line, ">"), strings.HasPrefix(line, "|"), strings.HasPrefix(line, "<"):
		return true
	case strings.HasPrefix(line, "---"), strings.HasPrefix(line, "___"), strings.HasPrefix(line, "***"):
		return true
	case strings.HasPrefix(line, "::"):
		return true
	}
	digits := 0
	for digits < len(line) && line[digits] >= '0' && line[digits] <= '9' {
		digits++
	}
	return digits > 0 && digits+1 < len(line) && line[digits] == '.' && line[digits+1] == ' '
}

// sentenceCandidates splits a paragraph into sentences, keeping the final tail
// even when it has no closing period.
func sentenceCandidates(paragraph string) []string {
	flat := strings.Join(strings.Fields(paragraph), " ")
	candidates := make([]string, 0, 2)
	start := 0
	for i := 0; i+1 < len(flat); i++ {
		if flat[i] != '.' || flat[i+1] != ' ' {
			continue
		}
		if listMarkerBefore(flat[start:i]) {
			continue
		}
		candidates = append(candidates, flat[start:i+1])
		start = i + 2
		i++
	}
	if start < len(flat) {
		candidates = append(candidates, flat[start:])
	}
	return candidates
}
