package gitx

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Worktree is one linked worktree and its branch.
type Worktree struct {
	Dir    string
	Branch string

	repo *Repo
}

// EnsureWorktree returns a worktree at dir on branch, creating it or reusing
// an existing one. An existing dir must be a worktree of this repo on the same
// branch. A branch checked out in another worktree is an error.
func (r *Repo) EnsureWorktree(dir, branch, base string) (*Worktree, error) {
	if !r.IsRepo() {
		return nil, fmt.Errorf("not a git repository: %s", r.Dir)
	}
	if _, err := r.run("rev-parse", "--verify", "--quiet", "HEAD"); err != nil {
		return nil, fmt.Errorf("%w: create a commit before an orchestrated run", ErrNoCommits)
	}
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("resolve worktree path: %w", err)
	}
	worktree := &Worktree{Dir: absDir, Branch: branch, repo: r}

	if _, err := os.Stat(absDir); err == nil {
		return r.reuseWorktree(worktree)
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("check worktree %s: %w", absDir, err)
	}

	if path, ok, err := r.worktreeFor(branch); err != nil {
		return nil, err
	} else if ok {
		return nil, fmt.Errorf("branch %q is already checked out at %s", branch, path)
	}

	exists, err := r.refExists("refs/heads/" + branch)
	if err != nil {
		return nil, err
	}
	if exists {
		if _, err := r.run("worktree", "add", absDir, branch); err != nil {
			return nil, fmt.Errorf("check out %s: %w", branch, err)
		}
		return worktree, nil
	}
	if base == "" {
		base = "HEAD"
	}
	if _, err := r.run("worktree", "add", "-b", branch, absDir, base); err != nil {
		return nil, fmt.Errorf("create worktree on %s: %w", branch, err)
	}
	return worktree, nil
}

// ErrNoCommits reports a repository that has no commit to branch from.
var ErrNoCommits = errors.New("repository has no commits")

// reuseWorktree validates an existing directory and returns it when it is the
// worktree this run expects.
func (r *Repo) reuseWorktree(worktree *Worktree) (*Worktree, error) {
	existing := New(worktree.Dir)
	if !existing.IsRepo() {
		return nil, fmt.Errorf("%s exists and is not a git worktree", worktree.Dir)
	}
	toplevel, err := existing.trimmed("rev-parse", "--show-toplevel")
	if err != nil {
		return nil, err
	}
	if !samePath(toplevel, worktree.Dir) {
		return nil, fmt.Errorf("%s exists and is not the worktree root", worktree.Dir)
	}
	wantDir, err := r.gitCommonDir()
	if err != nil {
		return nil, err
	}
	haveDir, err := existing.gitCommonDir()
	if err != nil {
		return nil, err
	}
	if !samePath(wantDir, haveDir) {
		return nil, fmt.Errorf("%s belongs to another repository", worktree.Dir)
	}
	current, err := existing.CurrentBranch()
	if err != nil {
		return nil, err
	}
	if current != worktree.Branch {
		return nil, fmt.Errorf(
			"%s is on branch %q, not %q; remove it or resume the run that owns it",
			worktree.Dir,
			current,
			worktree.Branch,
		)
	}
	return worktree, nil
}

// Remove deletes the worktree and, when asked, its branch.
func (w *Worktree) Remove(deleteBranch bool) error {
	if w.repo == nil {
		return errors.New("remove worktree: no repository")
	}
	if err := w.repo.RemoveWorktree(w.Dir); err != nil {
		return err
	}
	if deleteBranch {
		if _, err := w.repo.run("branch", "-D", w.Branch); err != nil {
			return err
		}
	}
	return nil
}

// RemoveWorktree forces removal of a linked worktree directory and prunes
// stale worktree metadata. A missing directory is not an error.
func (r *Repo) RemoveWorktree(dir string) error {
	if !r.IsRepo() {
		return fmt.Errorf("not a git repository: %s", r.Dir)
	}
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(r.Dir, dir)
	}
	if _, err := os.Stat(dir); err == nil {
		if _, err := r.run("worktree", "remove", "--force", dir); err != nil {
			return fmt.Errorf("remove worktree %s: %w", dir, err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("check worktree %s: %w", dir, err)
	}
	if _, err := r.run("worktree", "prune"); err != nil {
		return fmt.Errorf("prune worktrees: %w", err)
	}
	return nil
}

// Snapshot stages the worktree, writes its tree, and stores a snapshot commit
// under ref without moving the branch. It is how a checkpoint is recorded.
func (w *Worktree) Snapshot(ref, message string) (Snapshot, error) {
	if !strings.HasPrefix(ref, "refs/good-vibes/") {
		return Snapshot{}, fmt.Errorf("snapshot ref %q must start with refs/good-vibes/", ref)
	}
	repo := New(w.Dir)
	if err := repo.StageAll(); err != nil {
		return Snapshot{}, err
	}
	tree, err := repo.trimmed("write-tree")
	if err != nil {
		return Snapshot{}, err
	}
	parent, err := repo.trimmed("rev-parse", "--verify", "HEAD")
	if err != nil {
		return Snapshot{}, fmt.Errorf("find snapshot parent: %w", err)
	}
	commit, err := repo.trimmed(
		"commit-tree", tree, "-p", parent, "-m", message,
	)
	if err != nil {
		return Snapshot{}, err
	}
	if _, err := repo.run("update-ref", ref, commit); err != nil {
		return Snapshot{}, err
	}
	return Snapshot{Ref: ref, Commit: commit, Tree: tree}, nil
}

// Snapshot is one tree saved under a hidden ref.
type Snapshot struct {
	Ref    string
	Commit string
	Tree   string
}

// StageAll stages every change, including untracked files, but never the run
// folder. Staging is the only mutation snapshots and diffs make.
func (r *Repo) StageAll() error {
	if _, err := r.run("add", "-A", "--", "."); err != nil {
		return err
	}
	// Ignore rules usually keep .good-vibes out. Reset it anyway so a project
	// that forgot its .gitignore never checkpoints run state.
	_, _ = r.run("reset", "-q", "--", ".good-vibes")
	return nil
}

// DiffSince returns the staged diff from base. An empty base compares against
// HEAD, which shows only the worktree's uncommitted changes.
func (w *Worktree) DiffSince(base string) (string, error) {
	repo := New(w.Dir)
	if err := repo.StageAll(); err != nil {
		return "", err
	}
	if base == "" {
		base = "HEAD"
	}
	out, err := repo.run("diff", "--cached", "--no-color", base)
	if err != nil {
		return "", err
	}
	return string(out), nil
}

// ChangedSince returns project-relative paths staged from base.
func (w *Worktree) ChangedSince(base string) ([]string, error) {
	repo := New(w.Dir)
	if err := repo.StageAll(); err != nil {
		return nil, err
	}
	if base == "" {
		base = "HEAD"
	}
	out, err := repo.trimmed("diff", "--cached", "--name-only", base)
	if err != nil {
		return nil, err
	}
	if out == "" {
		return nil, nil
	}
	return strings.Split(out, "\n"), nil
}

// RefHash returns the commit a ref points at. ok is false for a missing ref.
func (r *Repo) RefHash(ref string) (hash string, ok bool, err error) {
	out, ok, err := r.runOptional("rev-parse", "--verify", "--quiet", ref)
	if err != nil || !ok {
		return "", false, err
	}
	return strings.TrimSpace(string(out)), true, nil
}

// Head returns the commit the repository points at.
func (r *Repo) Head() (string, error) {
	return r.trimmed("rev-parse", "--verify", "HEAD")
}

// Head returns the commit the worktree branch points at.
func (w *Worktree) Head() (string, error) {
	return New(w.Dir).Head()
}

// Tree stages the worktree and returns its tree hash.
func (w *Worktree) Tree() (string, error) {
	repo := New(w.Dir)
	if err := repo.StageAll(); err != nil {
		return "", err
	}
	return repo.trimmed("write-tree")
}

// ResetToTree restores the index and working tree to a tree without moving the
// branch. It is how the loop undoes a reviewer's edits.
func (w *Worktree) ResetToTree(tree string) error {
	_, err := New(w.Dir).run("read-tree", "--reset", "-u", tree)
	return err
}

// ResetMixed moves the branch to a commit and keeps the working tree. It is how
// the loop undoes a commit an agent made on its own.
func (w *Worktree) ResetMixed(commit string) error {
	_, err := New(w.Dir).run("reset", "--mixed", commit)
	return err
}

// CurrentBranch returns the checked-out branch name, or "" when detached.
func (r *Repo) CurrentBranch() (string, error) {
	out, err := r.trimmed("rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return "", err
	}
	if out == "HEAD" {
		return "", nil
	}
	return out, nil
}

// ProjectName returns the folder name of the main worktree. Inside a linked
// worktree it names the checkout a person cloned, not the worktree folder, so
// generated docs keep one title everywhere.
func (r *Repo) ProjectName() string {
	out, err := r.run("worktree", "list", "--porcelain")
	if err == nil {
		for line := range strings.SplitSeq(string(out), "\n") {
			path, ok := strings.CutPrefix(line, "worktree ")
			if !ok {
				continue
			}
			name := filepath.Base(strings.TrimSpace(path))
			if name != "" && name != "." && name != string(filepath.Separator) {
				return name
			}
			break
		}
	}
	return filepath.Base(r.Dir)
}

// worktreeFor returns the folder where branch is checked out, if any.
func (r *Repo) worktreeFor(branch string) (string, bool, error) {
	out, err := r.run("worktree", "list", "--porcelain")
	if err != nil {
		return "", false, err
	}
	var path string
	for line := range strings.SplitSeq(string(out), "\n") {
		switch {
		case strings.HasPrefix(line, "worktree "):
			path = strings.TrimPrefix(line, "worktree ")
		case strings.HasPrefix(line, "branch "):
			if strings.TrimPrefix(line, "branch ") == "refs/heads/"+branch {
				return path, true, nil
			}
		}
	}
	return "", false, nil
}

// refExists reports whether a ref resolves.
func (r *Repo) refExists(ref string) (bool, error) {
	_, ok, err := r.RefHash(ref)
	return ok, err
}

// gitCommonDir returns the absolute shared git folder, which identifies the
// repository across linked worktrees.
func (r *Repo) gitCommonDir() (string, error) {
	value, err := r.trimmed("rev-parse", "--git-common-dir")
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(value) {
		value = filepath.Join(r.Dir, value)
	}
	return filepath.Clean(value), nil
}

// trimmed runs git and returns its output without surrounding whitespace.
func (r *Repo) trimmed(args ...string) (string, error) {
	return r.trimmedEnv(nil, args...)
}

// trimmedEnv runs git with extra environment entries and trims its output.
func (r *Repo) trimmedEnv(extra []string, args ...string) (string, error) {
	out, err := r.runEnv(extra, args...)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// samePath compares two paths after resolving symlinks, because macOS temp
// folders live behind /var, which git reports as /private/var.
func samePath(a, b string) bool {
	if resolved, err := filepath.EvalSymlinks(a); err == nil {
		a = resolved
	}
	if resolved, err := filepath.EvalSymlinks(b); err == nil {
		b = resolved
	}
	return filepath.Clean(a) == filepath.Clean(b)
}
