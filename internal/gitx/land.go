package gitx

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// BlockerKind classifies why a dirty main-tree file blocks landing.
type BlockerKind string

const (
	// BlockerSafe matches the run's start copy or the branch blob and can be
	// moved to main-backup automatically.
	BlockerSafe BlockerKind = "safe"
	// BlockerStaleChange is a dirty file inside changes/<slug>/ whose hash
	// differs from both the start copy and the branch.
	BlockerStaleChange BlockerKind = "stale-change"
	// BlockerDirtyFile is any other modified or untracked file in the main
	// tree that the branch also touches.
	BlockerDirtyFile BlockerKind = "dirty-file"
)

// LandMode is how a branch lands. It decides which revision range the preflight
// compares: a merge only touches what the branch changed since the merge base,
// while a checkout also replaces files that only the main checkout changed after
// the branch point, because the branch tree is older there.
type LandMode string

const (
	// LandMerge merges the branch into the current checkout.
	LandMerge LandMode = "merge"
	// LandCheckout switches the current checkout to the branch.
	LandCheckout LandMode = "checkout"
)

// rangeAgainst returns the revision range the mode compares with branch.
func (m LandMode) rangeAgainst(branch string) string {
	if m == LandCheckout {
		return "HEAD.." + branch
	}
	return "HEAD..." + branch
}

// LandBlocker is one main-tree file the landing would overwrite.
type LandBlocker struct {
	// Path is repo-relative, in slash form.
	Path string
	// Hash is the working tree file's blob hash.
	Hash string
	// Untracked reports a file git does not track yet.
	Untracked bool
	// Kind is why the file blocks landing. InspectLanding sets it; LandBlockers
	// leaves it empty because it does not compare against a start copy.
	Kind BlockerKind
}

// LandPreflight summarizes how branch will land into the main checkout.
type LandPreflight struct {
	CurrentBranch  string
	Branch         string
	FastForward    bool
	SafeBackups    []LandBlocker
	StaleChange    []LandBlocker
	DirtyConflicts []LandBlocker
	UnrelatedDirty int
}

// InspectLanding reports how branch would land with mode without touching the
// working tree. Files the landing touches are classified by whether moving them
// aside is safe, whether they are a person's edit in the change folder, or
// whether they are a conflicting edit to code. When cleanChange is true, dirty
// or untracked files under changePrefix are also classified even when neither
// HEAD nor branch contains them, so auto-closed runs can clean up main-tree
// copies. Dirty files the landing does not touch are counted but never moved,
// because git leaves them alone.
func (r *Repo) InspectLanding(
	branch, changePrefix string,
	startCopy map[string]string,
	mode LandMode,
	cleanChange bool,
) (LandPreflight, error) {
	if strings.TrimSpace(branch) == "" {
		return LandPreflight{}, errors.New("inspect landing needs a branch")
	}
	if !r.IsRepo() {
		return LandPreflight{}, fmt.Errorf("not a git repository: %s", r.Dir)
	}
	current, err := r.CurrentBranch()
	if err != nil {
		return LandPreflight{}, err
	}
	fastForward, err := r.IsAncestor("HEAD", branch)
	if err != nil {
		return LandPreflight{}, err
	}
	blockers, err := r.LandBlockers(branch, mode)
	if err != nil {
		return LandPreflight{}, err
	}
	changed, err := r.pathsBetween(mode.rangeAgainst(branch))
	if err != nil {
		return LandPreflight{}, err
	}
	dirty, err := r.dirtyPaths()
	if err != nil {
		return LandPreflight{}, err
	}
	changedSet := make(map[string]bool, len(changed))
	for _, path := range changed {
		changedSet[path] = true
	}
	if cleanChange {
		root, err := r.Root()
		if err != nil {
			return LandPreflight{}, err
		}
		added := false
		for path, untracked := range dirty {
			if changedSet[path] || !underPrefix(path, changePrefix) {
				continue
			}
			blocker, ok, err := r.blockerForPath(root, path, untracked)
			if err != nil {
				return LandPreflight{}, err
			}
			changedSet[path] = true
			if ok {
				blockers = append(blockers, blocker)
				added = true
			}
		}
		if added {
			slices.SortFunc(blockers, func(a, b LandBlocker) int {
				return strings.Compare(a.Path, b.Path)
			})
		}
	}

	preflight := LandPreflight{
		CurrentBranch: current,
		Branch:        branch,
		FastForward:   fastForward,
	}
	for _, blocker := range blockers {
		switch {
		case matchesStartCopy(r, branch, startCopy, blocker):
			blocker.Kind = BlockerSafe
			preflight.SafeBackups = append(preflight.SafeBackups, blocker)
		case underPrefix(blocker.Path, changePrefix):
			blocker.Kind = BlockerStaleChange
			preflight.StaleChange = append(preflight.StaleChange, blocker)
		default:
			blocker.Kind = BlockerDirtyFile
			preflight.DirtyConflicts = append(preflight.DirtyConflicts, blocker)
		}
	}
	for path := range dirty {
		if !changedSet[path] {
			preflight.UnrelatedDirty++
		}
	}
	return preflight, nil
}

// matchesStartCopy reports whether a blocker is the run's own copy: its hash
// equals the start-copy hash or the blob the branch brings.
func matchesStartCopy(
	repo *Repo,
	branch string,
	startCopy map[string]string,
	blocker LandBlocker,
) bool {
	if copied, ok := startCopy[blocker.Path]; ok && copied == blocker.Hash {
		return true
	}
	hash, ok, err := repo.BlobAt(branch, blocker.Path)
	return err == nil && ok && hash == blocker.Hash
}

// underPrefix reports whether path sits inside prefix, which may or may not
// carry a trailing slash. An empty prefix matches nothing, so a caller without
// a change folder treats every blocker as a code conflict.
func underPrefix(path, prefix string) bool {
	prefix = strings.TrimSuffix(prefix, "/")
	if prefix == "" {
		return false
	}
	return path == prefix || strings.HasPrefix(path, prefix+"/")
}

// StashPaths stashes the given repo-relative paths, including untracked files,
// under message. It leaves paths outside the list alone. Landing uses it to set
// aside a person's edits that conflict with the branch and restore them after.
func (r *Repo) StashPaths(message string, paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	args := []string{"stash", "push", "--include-untracked", "-m", message, "--"}
	args = append(args, paths...)
	if _, err := r.run(args...); err != nil {
		return fmt.Errorf("stash %d file(s): %w", len(paths), err)
	}
	return nil
}

// StashPop restores the most recent stash entry. A conflict leaves the entry in
// the stash list and returns an error, so the caller can report that the work is
// safe rather than lost.
func (r *Repo) StashPop() error {
	if _, err := r.run("stash", "pop"); err != nil {
		return fmt.Errorf("stash pop: %w", err)
	}
	return nil
}

// LandBlockers lists main-tree files that would stop landing branch with mode:
// untracked files the landing adds, and modified tracked files it changes. It
// hashes each one so the caller can compare it with the run's start copy or
// the branch's blob before deciding to move it aside.
func (r *Repo) LandBlockers(branch string, mode LandMode) ([]LandBlocker, error) {
	if strings.TrimSpace(branch) == "" {
		return nil, errors.New("land blockers needs a branch")
	}
	if !r.IsRepo() {
		return nil, fmt.Errorf("not a git repository: %s", r.Dir)
	}
	changed, err := r.pathsBetween(mode.rangeAgainst(branch))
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
		blocker, ok, err := r.blockerForPath(root, path, untracked)
		if err != nil {
			return nil, err
		}
		if ok {
			blockers = append(blockers, blocker)
		}
	}
	slices.SortFunc(blockers, func(a, b LandBlocker) int {
		return strings.Compare(a.Path, b.Path)
	})
	return blockers, nil
}

// blockerForPath stats and hashes one dirty main-tree file. Missing files and
// directories are skipped.
func (r *Repo) blockerForPath(root, path string, untracked bool) (LandBlocker, bool, error) {
	abs := filepath.Join(root, filepath.FromSlash(path))
	info, err := os.Stat(abs)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return LandBlocker{}, false, nil
		}
		return LandBlocker{}, false, fmt.Errorf("check main-tree file %s: %w", path, err)
	}
	if info.IsDir() {
		return LandBlocker{}, false, nil
	}
	hash, err := r.HashObject(abs)
	if err != nil {
		return LandBlocker{}, false, fmt.Errorf("hash main-tree file %s: %w", path, err)
	}
	return LandBlocker{Path: path, Hash: hash, Untracked: untracked}, true, nil
}

// HashObject returns the blob hash git would store for the file at path.
func (r *Repo) HashObject(path string) (string, error) {
	return r.trimmed("hash-object", "--", path)
}

// HashObjects returns the blob hashes git would store for paths, in the same
// order. It asks git once for the whole list, so hashing a folder costs one
// process instead of one per file. An empty list starts no process.
func (r *Repo) HashObjects(paths []string) ([]string, error) {
	if len(paths) == 0 {
		return nil, nil
	}
	args := make([]string, 0, len(paths)+2)
	args = append(args, "hash-object", "--")
	args = append(args, paths...)
	out, err := r.run(args...)
	if err != nil {
		return nil, err
	}
	hashes := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(hashes) != len(paths) {
		return nil, fmt.Errorf(
			"git hash-object returned %d hashes for %d paths",
			len(hashes),
			len(paths),
		)
	}
	return hashes, nil
}

// Root returns the repository's working tree root.
func (r *Repo) Root() (string, error) {
	return r.root.get(func() (string, error) {
		return r.trimmed("rev-parse", "--show-toplevel")
	})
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
// form. Three dots compare the branch against the merge base, so a merge does
// not mistake a file only main changed for one it would overwrite. Two dots
// compare the two trees directly, which is what a checkout replaces.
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
	// GIT_OPTIONAL_LOCKS=0 keeps the read from writing the index, so it never
	// fights another git process over the index lock.
	out, err := r.runEnv([]string{"GIT_OPTIONAL_LOCKS=0"}, "status", "--porcelain", "-z", "--untracked-files=all")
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
