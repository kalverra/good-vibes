// Package change owns change folders: proposal and design files, lifecycle
// status, acceptance, and the design TODO grammar.
package change

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"

	"github.com/kalverra/good-vibes/internal/fsx"
)

// File and folder names inside a change directory.
const (
	ProposalFile = "proposal.md"
	DesignFile   = "design.md"
	HandoffsDir  = "handoffs"
	// NotesDir is the folder inside HandoffsDir where task and phase-fix notes
	// live. LatestHandoff ignores it.
	NotesDir = "notes"
	// SummaryFile is the run summary the binary writes into a change folder
	// when an orchestrated run ends.
	SummaryFile = "summary.md"
	// ArchiveDir is where older versions of `done` moved closed changes. List
	// still skips it so a leftover archive is not read as a broken change.
	ArchiveDir = "archive"

	maxSlugLength = 64
)

// ADRFile is the file name of the ADR a change produces.
func ADRFile(slug string) string {
	return slug + ".md"
}

// ADRPath is the ADR's path under a decisions folder.
func ADRPath(decisionsDir, slug string) string {
	return filepath.Join(decisionsDir, ADRFile(slug))
}

// Store is a folder of active changes, usually <project>/changes.
type Store struct {
	Root string
}

// Change is one active change folder.
type Change struct {
	Slug string
	Dir  string
}

var slugPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

// NewStore returns a store rooted at the given folder.
func NewStore(root string) *Store {
	return &Store{Root: root}
}

// ValidateSlug checks a change slug. Slugs are lowercase, hyphenated, and
// never prefixed with a number.
func ValidateSlug(slug string) error {
	switch {
	case slug == "":
		return errors.New("change slug is empty")
	case len(slug) > maxSlugLength:
		return fmt.Errorf("change slug %q is longer than %d characters", slug, maxSlugLength)
	case !slugPattern.MatchString(slug):
		return fmt.Errorf("change slug %q must be lowercase letters, digits, and single hyphens", slug)
	}
	return nil
}

// Dir returns the folder a slug would live in.
func (s *Store) Dir(slug string) string {
	return filepath.Join(s.Root, slug)
}

// Create makes a change folder and writes its proposal. The proposal bytes are
// written verbatim, usually from the embedded template.
func (s *Store) Create(slug string, proposal []byte) (*Change, error) {
	if err := ValidateSlug(slug); err != nil {
		return nil, err
	}
	dir := s.Dir(slug)
	if _, err := os.Stat(dir); err == nil {
		return nil, fmt.Errorf("change %q already exists at %s", slug, dir)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("check %s: %w", dir, err)
	}
	if err := fsx.MkdirAll(dir); err != nil {
		return nil, fmt.Errorf("create %s: %w", dir, err)
	}
	path := filepath.Join(dir, ProposalFile)
	if err := fsx.WriteFile(path, proposal); err != nil {
		_ = os.RemoveAll(dir)
		return nil, fmt.Errorf("write %s: %w", path, err)
	}
	return &Change{Slug: slug, Dir: dir}, nil
}

// Get returns an existing change.
func (s *Store) Get(slug string) (*Change, error) {
	if err := ValidateSlug(slug); err != nil {
		return nil, err
	}
	dir := s.Dir(slug)
	info, err := os.Stat(dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("change %q not found under %s", slug, s.Root)
		}
		return nil, fmt.Errorf("stat %s: %w", dir, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s is not a directory", dir)
	}
	return &Change{Slug: slug, Dir: dir}, nil
}

// List returns active changes, sorted by slug. A leftover archive and folders with
// invalid slugs are skipped.
func (s *Store) List() ([]*Change, error) {
	entries, err := os.ReadDir(s.Root)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("read %s: %w", s.Root, err)
	}
	changes := make([]*Change, 0, len(entries))
	for _, entry := range entries {
		slug := entry.Name()
		if !entry.IsDir() || slug == ArchiveDir || ValidateSlug(slug) != nil {
			continue
		}
		changes = append(changes, &Change{Slug: slug, Dir: filepath.Join(s.Root, slug)})
	}
	sort.Slice(changes, func(i, j int) bool { return changes[i].Slug < changes[j].Slug })
	return changes, nil
}

// ProposalPath is the proposal file for this change.
func (c *Change) ProposalPath() string {
	return filepath.Join(c.Dir, ProposalFile)
}

// DesignPath is the design file for this change.
func (c *Change) DesignPath() string {
	return filepath.Join(c.Dir, DesignFile)
}

// HandoffsDir is where phase handoffs are written.
func (c *Change) HandoffsDir() string {
	return filepath.Join(c.Dir, HandoffsDir)
}

// NotesDir is where task and phase-fix notes are written.
func (c *Change) NotesDir() string {
	return filepath.Join(c.HandoffsDir(), NotesDir)
}

// SummaryPath is the run summary file for this change. A change that has not
// run yet does not have one.
func (c *Change) SummaryPath() string {
	return filepath.Join(c.Dir, SummaryFile)
}
