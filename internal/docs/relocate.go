package docs

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/markdown"
)

// Move is one ADR going from its current path to Place. Both paths are
// project-relative with forward slashes.
type Move struct {
	ID   string
	From string
	To   string
}

// PlanMoves compares each ADR in the scan, or only the ids when ids is not
// empty, with Place and returns the moves that would file it. A file already at
// its place is skipped. When a stale duplicate sits beside a placed copy that
// already holds the bytes Relocate would write, the stale one is the move source,
// so a rerun after a partial failure finishes the job. Moves are sorted by
// destination.
func (s Scan) PlanMoves(d Decisions, ids []string) []Move {
	if d.Root == "" {
		return nil
	}
	wanted := make(map[string]bool, len(ids))
	for _, id := range ids {
		wanted[strings.TrimSpace(id)] = true
	}
	replaced := s.ReplacedBy()
	placed := make(map[string]bool)
	type candidate struct {
		doc    *Doc
		target string
	}
	var candidates []candidate
	seen := make(map[string]bool)
	for _, doc := range s.ADRs() {
		if len(wanted) > 0 && !wanted[doc.Meta.ID] {
			continue
		}
		slug := strings.TrimSuffix(path.Base(doc.Rel), ".md")
		if slug == "" {
			continue
		}
		target, err := s.placeRel(d, slug, doc.Meta.Area, len(replaced[doc.Meta.ID]) > 0)
		if err != nil {
			continue
		}
		if doc.Rel == target {
			placed[slug] = true
			continue
		}
		if seen[slug] {
			continue
		}
		seen[slug] = true
		candidates = append(candidates, candidate{doc: doc, target: target})
	}
	// Rewriting a stale copy's links must match what Relocate would write, so
	// a partial failure that already wrote the new body still finishes.
	destinations := make(map[string]string, len(candidates))
	for _, candidate := range candidates {
		destinations[candidate.doc.Rel] = candidate.target
	}
	moves := make([]Move, 0, len(candidates))
	for _, candidate := range candidates {
		slug := strings.TrimSuffix(path.Base(candidate.doc.Rel), ".md")
		if placed[slug] {
			same, err := sameAfterMove(s.ProjectDir, candidate.doc.Rel, candidate.target, destinations)
			if err != nil || !same {
				continue
			}
		}
		moves = append(moves, Move{
			ID:   candidate.doc.Meta.ID,
			From: candidate.doc.Rel,
			To:   candidate.target,
		})
	}
	sort.Slice(moves, func(i, j int) bool {
		if moves[i].To != moves[j].To {
			return moves[i].To < moves[j].To
		}
		return moves[i].From < moves[j].From
	})
	return moves
}

// placeRel returns Place for slug as a project-relative slash path.
func (s Scan) placeRel(d Decisions, slug, area string, replaced bool) (string, error) {
	return projectRel(s.ProjectDir, d.Place(slug, area, replaced))
}

// projectRel turns a path from Place into a project-relative slash path. Place
// returns an absolute path for a working-tree resolver and a project-relative
// one for a listing resolver.
func projectRel(projectDir, target string) (string, error) {
	if target == "" {
		return "", nil
	}
	if filepath.IsAbs(target) {
		rel, err := relPath(projectDir, target)
		if err != nil {
			return "", err
		}
		return rel, nil
	}
	return path.Clean(filepath.ToSlash(target)), nil
}

// sameAfterMove reports whether Relocate would leave the placed file looking
// like a stale copy, link rewrites included. A partial failure can write the
// new body before the old path is removed, so comparing raw bytes alone would
// mistake a finished link rewrite for an edit a person must resolve.
func sameAfterMove(projectDir, from, to string, destinations map[string]string) (bool, error) {
	stalePath := filepath.Join(projectDir, filepath.FromSlash(from))
	stale, err := os.ReadFile(stalePath) //nolint:gosec // paths are planned ADR paths
	if err != nil {
		return false, err
	}
	placedPath := filepath.Join(projectDir, filepath.FromSlash(to))
	placed, err := os.ReadFile(placedPath) //nolint:gosec // paths are planned ADR paths
	if err != nil {
		return false, err
	}
	return bytes.Equal(rewriteLinks(stale, from, to, destinations), placed), nil
}

// RelocateSources lists the files whose links can point at a moved ADR: every
// docs file the scan read, every Markdown file under each extra folder, and the
// project's root-level Markdown files. Hidden folders are skipped. extraDirs are
// absolute paths; a missing one is skipped. The result is project-relative with
// forward slashes, sorted.
func (s Scan) RelocateSources(extraDirs ...string) ([]string, error) {
	seen := make(map[string]bool)
	sources := make([]string, 0, len(s.Docs)+len(s.Broken)+len(extraDirs)+16)
	add := func(rel string) {
		rel = path.Clean(filepath.ToSlash(rel))
		if rel == "" || rel == "." || seen[rel] {
			return
		}
		seen[rel] = true
		sources = append(sources, rel)
	}
	for _, doc := range s.Docs {
		add(doc.Rel)
	}
	for _, broken := range s.Broken {
		add(broken.Rel)
	}
	for _, dir := range extraDirs {
		if err := walkMarkdown(dir, s.ProjectDir, add); err != nil {
			return nil, err
		}
	}
	entries, err := os.ReadDir(s.ProjectDir)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", s.ProjectDir, err)
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".md") {
			continue
		}
		add(entry.Name())
	}
	sort.Strings(sources)
	return sources, nil
}

// walkMarkdown adds every Markdown file under root, skipping hidden folders.
func walkMarkdown(root, projectDir string, add func(string)) error {
	err := filepath.WalkDir(root, func(walked string, entry fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		if entry.IsDir() {
			if walked != root && strings.HasPrefix(entry.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(strings.ToLower(entry.Name()), ".md") {
			return nil
		}
		rel, relErr := filepath.Rel(projectDir, walked)
		if relErr != nil {
			return relErr
		}
		add(filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		return fmt.Errorf("read %s: %w", root, err)
	}
	return nil
}

// Relocate rewrites relative links, writes each moved file at its new path, and
// then removes the old paths and any folder left empty. Sources are the files
// whose inbound links may point at a moved file; a source that does not exist is
// skipped. Every path is project-relative with forward slashes, and the return
// value lists every path it wrote or removed in sorted order.
func Relocate(projectDir string, sources []string, moves []Move) ([]string, error) {
	destinations := make(map[string]string, len(moves))
	sourcesByTarget := make(map[string]string, len(moves))
	for _, move := range moves {
		from := path.Clean(filepath.ToSlash(move.From))
		to := path.Clean(filepath.ToSlash(move.To))
		if from == "" || from == "." || to == "" || to == "." || from == to {
			continue
		}
		if previous, ok := destinations[from]; ok && previous != to {
			return nil, fmt.Errorf("ADR %s has two destinations: %s and %s", move.ID, previous, to)
		}
		if previous, ok := sourcesByTarget[to]; ok && previous != from {
			return nil, fmt.Errorf("two ADRs share the destination %s: %s and %s", to, previous, from)
		}
		destinations[from] = to
		sourcesByTarget[to] = from
	}
	if len(destinations) == 0 {
		return nil, nil
	}

	bodies := make(map[string][]byte, len(destinations))
	for from := range destinations {
		content, err := os.ReadFile( //nolint:gosec // paths are planned ADR paths
			filepath.Join(projectDir, filepath.FromSlash(from)),
		)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", from, err)
		}
		bodies[from] = content
	}

	// Every file that could change: the move sources, which also write at their
	// destination, and the given sources, which only write when a link changed.
	jobs := make(map[string]string, len(sources)+len(destinations))
	for _, source := range sources {
		rel := path.Clean(filepath.ToSlash(source))
		if rel == "" || rel == "." {
			continue
		}
		jobs[rel] = rel
	}
	maps.Copy(jobs, destinations)

	updates := make(map[string][]byte, len(jobs))
	for oldPath, newPath := range jobs {
		original, ok := bodies[oldPath]
		if !ok {
			content, err := os.ReadFile( //nolint:gosec // paths are planned ADR paths
				filepath.Join(projectDir, filepath.FromSlash(oldPath)),
			)
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			if err != nil {
				return nil, fmt.Errorf("read %s: %w", oldPath, err)
			}
			original = content
		}
		updated := rewriteLinks(original, oldPath, newPath, destinations)
		if oldPath != newPath || !bytes.Equal(updated, original) {
			updates[newPath] = updated
		}
	}

	changed := make([]string, 0, len(updates)+len(destinations))
	for rel, content := range updates {
		if err := fsx.WriteFileAtomic(filepath.Join(projectDir, filepath.FromSlash(rel)), content); err != nil {
			return changed, fmt.Errorf("write %s: %w", rel, err)
		}
		changed = append(changed, rel)
	}

	for from := range destinations {
		full := filepath.Join(projectDir, filepath.FromSlash(from))
		if err := os.Remove(full); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return changed, fmt.Errorf("remove %s: %w", from, err)
		}
		changed = append(changed, from)
	}
	for from := range destinations {
		removed, err := removeEmptyParents(projectDir, path.Dir(from))
		if err != nil {
			return changed, err
		}
		changed = append(changed, removed...)
	}
	return uniqueSorted(changed), nil
}

// rewriteLinks points every relative link in content at the moved file's new
// path. A link inside a moving file is measured from the file's new folder; a
// link in a source only changes when its target moved.
func rewriteLinks(content []byte, oldPath, newPath string, destinations map[string]string) []byte {
	links := markdown.Links(string(content))
	if len(links) == 0 {
		return content
	}
	var out strings.Builder
	last := 0
	for _, link := range links {
		destination := string(content[link.Start:link.End])
		rewritten, changed := relocateLink(destination, oldPath, newPath, destinations)
		if !changed {
			continue
		}
		out.Write(content[last:link.Start])
		out.WriteString(rewritten)
		last = link.End
	}
	if last == 0 {
		return content
	}
	out.Write(content[last:])
	return []byte(out.String())
}

// relocateLink rewrites one relative destination. It keeps a query or fragment
// suffix and leaves URLs with a scheme, root-relative paths, and bare fragments
// alone.
func relocateLink(destination, oldPath, newPath string, destinations map[string]string) (string, bool) {
	if !relativeDestination(destination) {
		return "", false
	}
	linkPath, suffix := splitLinkSuffix(destination)
	if linkPath == "" {
		return "", false
	}
	target := path.Clean(path.Join(path.Dir(oldPath), linkPath))
	to, moved := destinations[target]
	if moved {
		target = to
	}
	if oldPath == newPath && !moved {
		return "", false
	}
	rel, err := filepath.Rel(
		filepath.FromSlash(path.Dir(newPath)),
		filepath.FromSlash(target),
	)
	if err != nil {
		return "", false
	}
	rewritten := filepath.ToSlash(rel) + suffix
	if rewritten == destination {
		return "", false
	}
	return rewritten, true
}

// relativeDestination reports whether a destination addresses a file relative
// to the doc. A scheme such as https:, a root-relative slash, and a bare
// fragment all address something else.
func relativeDestination(destination string) bool {
	if destination == "" || strings.HasPrefix(destination, "#") || strings.HasPrefix(destination, "/") {
		return false
	}
	colon := strings.IndexByte(destination, ':')
	if colon <= 0 {
		return true
	}
	scheme := destination[:colon]
	for i, char := range scheme {
		switch {
		case char >= 'a' && char <= 'z', char >= 'A' && char <= 'Z':
		case i > 0 && char >= '0' && char <= '9':
		case i > 0 && (char == '+' || char == '-' || char == '.'):
		default:
			return true
		}
	}
	return false
}

// splitLinkSuffix splits a destination into its path and any query or fragment
// suffix, keeping the suffix byte for byte.
func splitLinkSuffix(destination string) (string, string) {
	cut := len(destination)
	for _, marker := range []byte{'#', '?'} {
		if at := strings.IndexByte(destination, marker); at >= 0 && at < cut {
			cut = at
		}
	}
	return destination[:cut], destination[cut:]
}

// removeEmptyParents removes dir and its ancestors while they are empty,
// stopping at the project root or the first folder with a file in it. dir is
// project-relative with forward slashes.
func removeEmptyParents(projectDir, dir string) ([]string, error) {
	root := filepath.Clean(projectDir)
	var removed []string
	for dir != "" && dir != "." && dir != "/" {
		full := filepath.Join(projectDir, filepath.FromSlash(dir))
		clean := filepath.Clean(full)
		if clean == root || !strings.HasPrefix(clean, root+string(filepath.Separator)) {
			break
		}
		entries, err := os.ReadDir(full)
		if errors.Is(err, fs.ErrNotExist) {
			dir = path.Dir(dir)
			continue
		}
		if err != nil {
			return removed, fmt.Errorf("read %s: %w", dir, err)
		}
		if len(entries) > 0 {
			break
		}
		if err := os.Remove(full); err != nil {
			return removed, fmt.Errorf("remove empty folder %s: %w", dir, err)
		}
		removed = append(removed, dir)
		dir = path.Dir(dir)
	}
	return removed, nil
}

// uniqueSorted sorts paths and drops duplicates.
func uniqueSorted(paths []string) []string {
	sort.Strings(paths)
	out := paths[:0]
	for _, p := range paths {
		if len(out) > 0 && out[len(out)-1] == p {
			continue
		}
		out = append(out, p)
	}
	return out
}
