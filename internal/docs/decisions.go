package docs

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/kalverra/good-vibes/internal/config"
)

// Folders inside a decisions folder with a meaning of their own. The generated
// area maps are not a place for ADRs, so Find and FindIn skip them. An ADR
// without a declared area lands in unsorted, and a superseded one moves into
// its area's replaced folder.
const (
	areaMapFolder  = "areas"
	unsortedFolder = "unsorted"
	replacedFolder = "replaced"
)

// Decisions is the decisions folder and its layout. Root is absolute for a
// working tree and project-relative slash for a git listing.
type Decisions struct {
	Root  string
	Areas []string // declared area names; empty means the flat layout
}

// DecisionsFor builds the resolver from config. ok is false when no decision
// type is configured.
func DecisionsFor(cfg config.Config, projectDir string) (Decisions, bool) {
	root, ok := cfg.DecisionsDir(projectDir)
	if !ok {
		return Decisions{}, false
	}
	return Decisions{Root: root, Areas: cfg.Docs.AreaNames()}, true
}

// Find walks Root for <slug>.md. Two files with one slug are an error, so a
// half-finished move never hides behind the first match. Hidden folders and the
// generated map folder are skipped.
func (d Decisions) Find(slug string) (string, bool, error) {
	if d.Root == "" {
		return "", false, nil
	}
	var found []string
	err := filepath.WalkDir(d.Root, func(p string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if p != d.Root && !adrFolder(entry.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.Name() == slug+".md" {
			found = append(found, p)
		}
		return nil
	})
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", false, nil
		}
		return "", false, fmt.Errorf("read %s: %w", d.Root, err)
	}
	return oneADR(slug, found)
}

// FindIn does the same over a listing, such as `git ls-tree` at a revision.
// Root and files are project-relative slash paths.
func (d Decisions) FindIn(files []string, slug string) (string, bool, error) {
	if d.Root == "" {
		return "", false, nil
	}
	var found []string
	for _, file := range files {
		if path.Base(file) != slug+".md" || !adrInRoot(d.Root, file) {
			continue
		}
		found = append(found, file)
	}
	return oneADR(slug, found)
}

// Place returns where an ADR belongs: Root/slug.md when no areas are declared,
// otherwise Root/<area>/[replaced/]slug.md. An empty or undeclared area lands
// in Root/unsorted/.
func (d Decisions) Place(slug, area string, replaced bool) string {
	if len(d.Areas) == 0 {
		return filepath.Join(d.Root, slug+".md")
	}
	folder := unsortedFolder
	area = strings.TrimSpace(area)
	if slices.Contains(d.Areas, area) {
		folder = area
	}
	parts := []string{d.Root, folder}
	if replaced {
		parts = append(parts, replacedFolder)
	}
	parts = append(parts, slug+".md")
	return filepath.Join(parts...)
}

// oneADR returns the single path for slug, or an error naming both when the
// slug has more than one.
func oneADR(slug string, found []string) (string, bool, error) {
	switch len(found) {
	case 0:
		return "", false, nil
	case 1:
		return found[0], true, nil
	default:
		sort.Strings(found)
		return "", false, fmt.Errorf("ADR %q is in more than one place: %s", slug, strings.Join(found, ", "))
	}
}

// adrFolder reports whether a folder can hold an ADR: not hidden and not the
// generated map folder.
func adrFolder(name string) bool {
	return !strings.HasPrefix(name, ".") && name != areaMapFolder
}

// adrInRoot reports whether the slash path file sits directly under root or in
// a folder Find would walk.
func adrInRoot(root, file string) bool {
	rel, err := filepath.Rel(filepath.FromSlash(root), filepath.FromSlash(file))
	if err != nil {
		return false
	}
	rel = filepath.ToSlash(rel)
	if rel == "." || rel == ".." || strings.HasPrefix(rel, "../") {
		return false
	}
	dir := path.Dir(rel)
	if dir == "." {
		return true
	}
	for part := range strings.SplitSeq(dir, "/") {
		if !adrFolder(part) {
			return false
		}
	}
	return true
}
