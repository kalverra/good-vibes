package gitx

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// LandBlocker is one main-tree file the merge would overwrite.
type LandBlocker struct {
	// Path is repo-relative, in slash form.
	Path string
	// Hash is the working tree file's blob hash.
	Hash string
	// Untracked reports a file git does not track yet.
	Untracked bool
}

// LandBlockers lists main-tree files that would stop merging branch: untracked
// files the branch adds, and modified tracked files the branch changes. It
// hashes each one so the caller can compare it with the run's start copy or
// the branch's blob before deciding to move it aside.
func (r *Repo) LandBlockers(branch string) ([]LandBlocker, error) {
	if strings.TrimSpace(branch) == "" {
		return nil, errors.New("land blockers needs a branch")
	}
	if !r.IsRepo() {
		return nil, fmt.Errorf("not a git repository: %s", r.Dir)
	}
	changed, err := r.pathsBetween("HEAD..." + branch)
	if err != nil {
		return nil, err
	}
	if len(changed) == 0 {
		return nil, nil
	}
	dirty, err := r.dirtyPaths()
	if err != nil {
		return nil, err
	}
	root, err := r.Root()
	if err != nil {
		return nil, err
	}

	blockers := make([]LandBlocker, 0, len(changed))
	for _, path := range changed {
		untracked, ok := dirty[path]
		if !ok {
			continue
		}
		abs := filepath.Join(root, filepath.FromSlash(path))
		info, err := os.Stat(abs)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return nil, fmt.Errorf("check main-tree file %s: %w", path, err)
		}
		if info.IsDir() {
			continue
		}
		hash, err := r.HashObject(abs)
		if err != nil {
			return nil, fmt.Errorf("hash main-tree file %s: %w", path, err)
		}
		blockers = append(blockers, LandBlocker{Path: path, Hash: hash, Untracked: untracked})
	}
	slices.SortFunc(blockers, func(a, b LandBlocker) int {
		return strings.Compare(a.Path, b.Path)
	})
	return blockers, nil
}

// HashObject returns the blob hash git would store for the file at path.
func (r *Repo) HashObject(path string) (string, error) {
	return r.trimmed("hash-object", "--", path)
}

// Root returns the repository's working tree root.
func (r *Repo) Root() (string, error) {
	return r.trimmed("rev-parse", "--show-toplevel")
}

// BlobAt returns the blob hash of path at rev. ok is false when the revision
// does not have that file.
func (r *Repo) BlobAt(rev, path string) (hash string, ok bool, err error) {
	out, ok, err := r.runOptional("rev-parse", "--verify", "--quiet", rev+":"+path)
	if err != nil || !ok {
		return "", false, err
	}
	return strings.TrimSpace(string(out)), true, nil
}

// RestorePath resets one tracked path in the index and working tree to HEAD.
// A path staged for add but absent from HEAD is removed from the index instead,
// because there is no HEAD version to check out. Landing uses it after moving a
// modified file aside so the merge can apply.
func (r *Repo) RestorePath(path string) error {
	if _, ok, err := r.BlobAt("HEAD", path); err != nil {
		return fmt.Errorf("check HEAD for %s: %w", path, err)
	} else if !ok {
		if _, err := r.run("rm", "--cached", "--", path); err != nil {
			return fmt.Errorf("unstage %s: %w", path, err)
		}
		return nil
	}
	if _, err := r.run("checkout", "HEAD", "--", path); err != nil {
		return fmt.Errorf("restore %s: %w", path, err)
	}
	return nil
}

// pathsBetween returns the repo-relative paths in a revision range, in slash
// form. Three dots compare the branch against the merge base, so a file only
// main changed is not mistaken for one the branch would overwrite.
func (r *Repo) pathsBetween(revisionRange string) ([]string, error) {
	out, err := r.run("diff", "--name-only", "-z", revisionRange, "--")
	if err != nil {
		return nil, err
	}
	var paths []string
	for field := range strings.SplitSeq(string(out), "\x00") {
		if field != "" {
			paths = append(paths, field)
		}
	}
	return paths, nil
}

// dirtyPaths returns the repo-relative paths with staged, unstaged, or
// untracked changes, and whether each one is untracked.
func (r *Repo) dirtyPaths() (map[string]bool, error) {
	out, err := r.run("status", "--porcelain", "-z", "--untracked-files=all")
	if err != nil {
		return nil, err
	}
	dirty := map[string]bool{}
	fields := strings.Split(string(out), "\x00")
	for i := 0; i < len(fields); i++ {
		entry := fields[i]
		if len(entry) < 4 {
			continue
		}
		status, path := entry[:2], entry[3:]
		dirty[path] = status == "??"
		// A rename or copy carries the other path in the next field.
		if strings.ContainsAny(status, "RC") && i+1 < len(fields) {
			i++
			dirty[fields[i]] = false
		}
	}
	return dirty, nil
}
