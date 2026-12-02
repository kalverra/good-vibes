package change

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/kalverra/good-vibes/internal/docs"
	"github.com/kalverra/good-vibes/internal/docshape"
	"github.com/kalverra/good-vibes/internal/frontmatter"
	"github.com/kalverra/good-vibes/internal/markdown"
)

// recordSource is the active file that holds a record field.
type recordSource int

const (
	fromProposal recordSource = iota
	fromCloseout
	fromSummary
)

// recordField maps one Record field to its heading and the active file that
// holds it. A closed change reads every field but Phases from its ADR, which
// carries each section under the same heading.
type recordField struct {
	heading string
	active  recordSource
	closed  bool
	field   func(*Record) *string
}

var recordFields = []recordField{
	{
		heading: docshape.Context,
		active:  fromProposal,
		closed:  true,
		field:   func(r *Record) *string { return &r.Context },
	},
	{
		heading: docshape.Decision,
		active:  fromProposal,
		closed:  true,
		field:   func(r *Record) *string { return &r.Decision },
	},
	{
		heading: docshape.Overview,
		active:  fromCloseout,
		closed:  true,
		field:   func(r *Record) *string { return &r.Overview },
	},
	{
		heading: docshape.Consequences,
		active:  fromCloseout,
		closed:  true,
		field:   func(r *Record) *string { return &r.Consequences },
	},
	{
		heading: docshape.SummaryPhases,
		active:  fromSummary,
		field:   func(r *Record) *string { return &r.Phases },
	},
}

// FileSource reads and lists project-relative, slash-separated paths. A
// missing file returns ok == false and no error.
type FileSource interface {
	ReadFile(rel string) (data []byte, ok bool, err error)
	// List returns every file under dirRel, recursively, as sorted
	// project-relative slash paths. A missing folder lists nothing.
	List(dirRel string) (files []string, err error)
}

// dirSource reads files from a project's working tree.
type dirSource struct {
	root string
}

// MemSource reads files from memory. It is the test double for FileSource.
type MemSource map[string]string

// Layout says where changes and ADRs live, as project-relative slash paths.
// Decisions has an empty Root when no decision doc type is configured.
type Layout struct {
	ChangesDir string
	Decisions  docs.Decisions
}

// RecordPaths are project-relative slash paths for links. ADR is "" without a
// decisions folder. Paths are set whether or not the file exists.
type RecordPaths struct {
	Proposal string
	Design   string
	ADR      string
}

// Record is what a change says about itself, closed or active.
type Record struct {
	Slug   string
	Closed bool
	Title  string

	Context      string
	Decision     string
	Overview     string
	Consequences string
	Phases       string

	Paths RecordPaths
}

// ReadFile reads rel from the working tree. Only a missing file returns
// ok == false; every other failure is an error.
func (s dirSource) ReadFile(rel string) ([]byte, bool, error) {
	full := filepath.Join(s.root, filepath.FromSlash(rel))
	data, err := os.ReadFile(full) //nolint:gosec // rel comes from the change layer, not untrusted input
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, false, nil
		}
		return nil, false, err
	}
	return data, true, nil
}

// ReadFile returns the stored contents of rel.
func (m MemSource) ReadFile(rel string) ([]byte, bool, error) {
	data, ok := m[rel]
	if !ok {
		return nil, false, nil
	}
	return []byte(data), true, nil
}

// List returns the stored paths under dirRel, so a test source lists ADRs the
// same way the working tree does.
func (m MemSource) List(dirRel string) ([]string, error) {
	prefix := path.Clean(dirRel)
	if prefix == "." {
		prefix = ""
	}
	files := make([]string, 0, len(m))
	for file := range m {
		if prefix != "" && !strings.HasPrefix(file, prefix+"/") {
			continue
		}
		files = append(files, file)
	}
	sort.Strings(files)
	return files, nil
}

// List walks the working tree under dirRel. A missing folder lists nothing.
func (s dirSource) List(dirRel string) ([]string, error) {
	root := filepath.Join(s.root, filepath.FromSlash(dirRel))
	var files []string
	err := filepath.WalkDir(root, func(p string, entry fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		if entry.IsDir() {
			return nil
		}
		rel, relErr := filepath.Rel(s.root, p)
		if relErr != nil {
			return relErr
		}
		files = append(files, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	return files, nil
}

// DirSource reads files from a project's working tree.
func DirSource(projectDir string) FileSource {
	return dirSource{root: projectDir}
}

// ReadRecord reads what a change says about itself. A closed change reads its
// ADR; an active change reads its proposal, then its close-out and run summary
// when they exist. Section bodies stay raw, and a missing section is empty.
func ReadRecord(src FileSource, layout Layout, slug string) (Record, error) {
	if err := ValidateSlug(slug); err != nil {
		return Record{}, err
	}
	paths, err := recordPaths(src, layout, slug)
	if err != nil {
		return Record{}, err
	}
	rec := Record{Slug: slug, Paths: paths}

	if paths.ADR != "" {
		data, ok, err := src.ReadFile(paths.ADR)
		switch {
		case err != nil:
			return Record{}, fmt.Errorf("read ADR %s: %w", paths.ADR, err)
		case ok:
			_, body, _ := frontmatter.Split(data)
			rec.Closed = true
			rec.Title = recordTitle(body)
			fillRecord(&rec, string(body), func(f recordField) bool { return f.closed })
			return rec, nil
		}
	}

	data, ok, err := src.ReadFile(rec.Paths.Proposal)
	switch {
	case err != nil:
		return Record{}, fmt.Errorf("read proposal %s: %w", rec.Paths.Proposal, err)
	case !ok:
		return Record{}, fmt.Errorf("no ADR or active change found for %q", slug)
	}
	_, body, _ := frontmatter.Split(data)
	rec.Title = recordTitle(body)
	fillRecord(&rec, string(body), func(f recordField) bool { return f.active == fromProposal })

	changeDir := path.Join(layout.ChangesDir, slug)
	if err := readRecordFile(src, path.Join(changeDir, CloseoutFile), func(body string) {
		fillRecord(&rec, body, func(f recordField) bool { return f.active == fromCloseout })
	}); err != nil {
		return Record{}, fmt.Errorf("read close-out %s: %w", path.Join(changeDir, CloseoutFile), err)
	}
	if err := readRecordFile(src, path.Join(changeDir, SummaryFile), func(body string) {
		fillRecord(&rec, body, func(f recordField) bool { return f.active == fromSummary })
	}); err != nil {
		return Record{}, fmt.Errorf("read run summary %s: %w", path.Join(changeDir, SummaryFile), err)
	}
	return rec, nil
}

// recordPaths returns the paths a record's links use. The ADR path is the one
// the source resolves to, so a nested ADR links to where it sits, and Place
// predicts the path when the ADR does not exist yet.
func recordPaths(src FileSource, layout Layout, slug string) (RecordPaths, error) {
	changeDir := path.Join(layout.ChangesDir, slug)
	paths := RecordPaths{
		Proposal: path.Join(changeDir, ProposalFile),
		Design:   path.Join(changeDir, DesignFile),
	}
	if layout.Decisions.Root == "" {
		return paths, nil
	}
	files, err := src.List(layout.Decisions.Root)
	if err != nil {
		return RecordPaths{}, fmt.Errorf("list ADRs under %s: %w", layout.Decisions.Root, err)
	}
	adr, ok, err := layout.Decisions.FindIn(files, slug)
	if err != nil {
		return RecordPaths{}, err
	}
	if !ok {
		area := ""
		// A record reads only a proposal's body, so a proposal without front
		// matter is not an error here; it places as unsorted.
		if meta, err := ReadProposalMeta(src, paths.Proposal); err == nil {
			area = meta.Area
		}
		adr = layout.Decisions.Place(slug, area, false)
	}
	paths.ADR = filepath.ToSlash(adr)
	return paths, nil
}

// readRecordFile reads one optional record file and calls apply with its body.
// A missing file is skipped.
func readRecordFile(src FileSource, rel string, apply func(body string)) error {
	data, ok, err := src.ReadFile(rel)
	if err != nil || !ok {
		return err
	}
	_, body, _ := frontmatter.Split(data)
	apply(string(body))
	return nil
}

// fillRecord copies every wanted section body from body into rec.
func fillRecord(rec *Record, body string, want func(recordField) bool) {
	for _, f := range recordFields {
		if !want(f) {
			continue
		}
		if section, ok := markdown.SectionBody(body, f.heading); ok {
			*f.field(rec) = section
		}
	}
}

// recordTitle returns the first H1 in a record body.
func recordTitle(body []byte) string {
	return strings.TrimSpace(markdown.Title(string(body)))
}
