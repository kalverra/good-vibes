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

	"github.com/kalverra/good-vibes/internal/config"
)

// reviewMetaFile is a repo's review rules. It is not a living doc, so the docs
// tree skips it wherever it sits.
const reviewMetaFile = "REVIEW.md"

// Tree is the docs folder plus the configured doc types.
type Tree struct {
	ProjectDir string
	Root       string
	Config     config.DocsConfig
}

// NewTree returns the docs tree for a project.
func NewTree(projectDir string, cfg config.DocsConfig) *Tree {
	root := cfg.RootDir()
	return &Tree{
		ProjectDir: projectDir,
		Root:       filepath.Join(projectDir, root),
		Config:     cfg,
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
	// HighLevel holds the configured high-level docs by type name, so the index
	// can list them first.
	HighLevel map[string]config.HighLevelDoc
	// Types holds the configured doc types, so the index can give a type its own
	// map.
	Types map[string]config.DocType
	// Areas holds the declared ADR areas, so the index can render the top map
	// and one map per area.
	Areas map[string]config.Area
	// AreaMaxLive is the configured cap on live ADRs per area, so the area
	// status can flag an area over it. Zero turns the cap off.
	AreaMaxLive int
}

// Scan reads every Markdown file under the docs root, plus each configured
// high-level doc that exists, sorted by path. Hidden files and folders are
// skipped. A high-level doc outside the docs root keeps its project-relative
// path; a missing one is skipped, not reported.
func (t *Tree) Scan() (Scan, error) {
	scan := Scan{
		ProjectDir:  t.ProjectDir,
		HighLevel:   t.Config.HighLevel,
		Types:       t.Config.Types,
		Areas:       t.Config.Areas,
		AreaMaxLive: t.Config.Lint.AreaMaxLive,
	}
	highLevel := highLevelPaths(t.Config)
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
		if name == reviewMetaFile {
			return nil
		}
		rel, relErr := relPath(t.ProjectDir, path)
		if relErr != nil {
			return relErr
		}
		if highLevel[rel] {
			// The high-level pass loads this file with its configured type.
			return nil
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
		if !errors.Is(err, fs.ErrNotExist) {
			return Scan{}, fmt.Errorf("read docs: %w", err)
		}
	}
	if err := t.scanHighLevel(&scan, highLevel); err != nil {
		return Scan{}, err
	}
	sort.Slice(scan.Docs, func(i, j int) bool { return scan.Docs[i].Rel < scan.Docs[j].Rel })
	return scan, nil
}

// scanHighLevel loads each configured file that exists. A missing file is not a
// finding: a project may delete one and clear its path.
func (t *Tree) scanHighLevel(scan *Scan, configured map[string]bool) error {
	loaded := make(map[string]bool, len(configured))
	for _, name := range t.Config.HighLevelNames() {
		docConfig := t.Config.HighLevel[name]
		if docConfig.Path == "" {
			continue
		}
		rel := path.Clean(filepath.ToSlash(docConfig.Path))
		if loaded[rel] {
			continue
		}
		full := filepath.Join(t.ProjectDir, filepath.FromSlash(rel))
		if _, err := os.Stat(full); err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			return fmt.Errorf("read %s: %w", rel, err)
		}
		doc, err := LoadHighLevel(full, name)
		if err != nil {
			scan.Broken = append(scan.Broken, Broken{Path: full, Rel: rel, Err: err})
			continue
		}
		docsRel, err := relPath(t.Root, full)
		if err != nil {
			return err
		}
		doc.Rel = rel
		doc.DocsRel = docsRel
		scan.Docs = append(scan.Docs, doc)
		loaded[rel] = true
	}
	return nil
}

// highLevelPaths returns the configured high-level paths, cleaned for
// comparison with walk paths.
func highLevelPaths(cfg config.DocsConfig) map[string]bool {
	paths := make(map[string]bool, len(cfg.HighLevel))
	for _, doc := range cfg.HighLevel {
		if doc.Path == "" {
			continue
		}
		paths[path.Clean(filepath.ToSlash(doc.Path))] = true
	}
	return paths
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
