package docs

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"sort"
	"strings"

	"github.com/kalverra/good-vibes/internal/config"
)

// Tree is the docs folder plus the configured doc types.
type Tree struct {
	ProjectDir string
	Root       string
	Types      map[string]config.DocType
}

// NewTree returns the docs tree for a project.
func NewTree(projectDir string, cfg config.DocsConfig) *Tree {
	root := cfg.Root
	if root == "" {
		root = "docs"
	}
	return &Tree{
		ProjectDir: projectDir,
		Root:       filepath.Join(projectDir, root),
		Types:      cfg.Types,
	}
}

// Broken is a doc file that could not be read or parsed.
type Broken struct {
	Path string
	Rel  string
	Err  error
}

// Scan is the result of reading the docs tree. Broken files are kept separate
// so one bad doc does not hide the rest.
type Scan struct {
	Docs       []*Doc
	Broken     []Broken
	ProjectDir string
}

// Scan reads every Markdown file under the docs root, sorted by path. Hidden
// files and folders are skipped.
func (t *Tree) Scan() (Scan, error) {
	scan := Scan{ProjectDir: t.ProjectDir}
	err := filepath.WalkDir(t.Root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := entry.Name()
		if entry.IsDir() {
			if path != t.Root && strings.HasPrefix(name, ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasPrefix(name, ".") || !strings.HasSuffix(strings.ToLower(name), ".md") {
			return nil
		}
		rel, relErr := relPath(t.ProjectDir, path)
		if relErr != nil {
			return relErr
		}
		docsRel, relErr := relPath(t.Root, path)
		if relErr != nil {
			return relErr
		}
		doc, loadErr := Load(path)
		if loadErr != nil {
			scan.Broken = append(scan.Broken, Broken{Path: path, Rel: rel, Err: loadErr})
			return nil //nolint:nilerr // a broken doc is reported, not fatal
		}
		doc.Rel = rel
		doc.DocsRel = docsRel
		scan.Docs = append(scan.Docs, doc)
		return nil
	})
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return scan, nil
		}
		return Scan{}, fmt.Errorf("read docs: %w", err)
	}
	sort.Slice(scan.Docs, func(i, j int) bool { return scan.Docs[i].Rel < scan.Docs[j].Rel })
	return scan, nil
}

// Find returns the doc with this id. Duplicate ids are an error.
func (s Scan) Find(id string) (*Doc, error) {
	var found []*Doc
	for _, doc := range s.Docs {
		if doc.Meta.ID == id {
			found = append(found, doc)
		}
	}
	switch len(found) {
	case 0:
		return nil, fmt.Errorf("doc %q not found", id)
	case 1:
		return found[0], nil
	default:
		paths := make([]string, 0, len(found))
		for _, doc := range found {
			paths = append(paths, doc.Rel)
		}
		return nil, fmt.Errorf("doc id %q is used by %s", id, strings.Join(paths, ", "))
	}
}

// relPath returns a forward-slash path relative to base.
func relPath(base, path string) (string, error) {
	rel, err := filepath.Rel(base, path)
	if err != nil {
		return "", fmt.Errorf("make %s relative to %s: %w", path, base, err)
	}
	return filepath.ToSlash(rel), nil
}
