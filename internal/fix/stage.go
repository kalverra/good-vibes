package fix

import (
	"os"
	"path/filepath"
	"sort"

	"github.com/kalverra/good-vibes/internal/gitx"
)

// Stager decides which of a run's writes may join the index. Create one before
// Run, because Stage needs to know which paths held unstaged edits beforehand,
// then hand it the run's steps. The zero value and a nil Stager stage nothing,
// so a caller without --stage never pays for the snapshot.
type Stager struct {
	dir      string
	repo     *gitx.Repo
	unstaged map[string]bool
	tracked  map[string]bool
}

// NewStager records the index state a --stage run must preserve: the paths with
// worktree edits the index does not hold, and the paths git tracks. A project
// that is not a git repository gets a Stager that stages nothing.
func NewStager(dir string) (*Stager, error) {
	s := &Stager{dir: dir, repo: gitx.New(dir)}
	if !s.repo.IsRepo() {
		return s, nil
	}
	unstaged, err := s.repo.UnstagedFiles()
	if err != nil {
		return nil, err
	}
	s.unstaged = unstaged
	tracked, err := s.repo.TrackedFiles()
	if err != nil {
		return nil, err
	}
	s.tracked = make(map[string]bool, len(tracked))
	for _, path := range tracked {
		s.tracked[path] = true
	}
	return s, nil
}

// Stage adds each written path that the run may safely stage and returns the
// paths it left alone, sorted. A write is safe when the path had no unstaged
// edit before the run, or when the step that wrote it is the index step, whose
// whole-file outputs are derived and owned by the binary. A moved ADR whose
// source had an unstaged edit is left out on both sides: its new path holds the
// unstaged work, so staging the removal would split one file's edits across the
// index and the worktree.
func (s *Stager) Stage(steps []Step) ([]string, error) {
	if s == nil || !s.repo.IsRepo() {
		return nil, nil
	}
	derived := make(map[string]bool)
	for _, step := range steps {
		if step.Name != "index" {
			continue
		}
		for _, path := range step.Wrote {
			derived[path] = true
		}
	}
	// A step that removes a path with unstaged edits moved that work to a path
	// the run created. Every new path in the same step is its target, so it
	// must stay out of the index too.
	blocked := make(map[string]bool)
	for _, step := range steps {
		if !s.hasUnstagedRemoval(step) {
			continue
		}
		for _, path := range step.Wrote {
			if !s.tracked[path] {
				blocked[path] = true
			}
		}
	}
	staged := make(map[string]bool)
	for _, step := range steps {
		for _, path := range step.Wrote {
			switch {
			case derived[path]:
				staged[path] = true
			case blocked[path], s.unstaged[path]:
				// Left for a person who staged only part of the file.
			default:
				staged[path] = true
			}
		}
	}
	paths := make([]string, 0, len(staged))
	for path := range staged {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	if err := s.repo.StagePaths(paths); err != nil {
		return nil, err
	}
	var left []string
	for _, step := range steps {
		for _, path := range step.Wrote {
			if !staged[path] {
				left = append(left, path)
			}
		}
	}
	sort.Strings(left)
	return uniqueStrings(left), nil
}

// hasUnstagedRemoval reports whether the step removed a tracked path that held
// unstaged edits before the run.
func (s *Stager) hasUnstagedRemoval(step Step) bool {
	for _, path := range step.Wrote {
		if !s.tracked[path] || !s.unstaged[path] {
			continue
		}
		if _, err := os.Stat(filepath.Join(s.dir, filepath.FromSlash(path))); err != nil {
			return true
		}
	}
	return false
}
