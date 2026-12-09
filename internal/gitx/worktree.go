package gitx

import (
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// Worktree is one linked worktree and its branch.
type Worktree struct {
	Dir    string
	Branch string

	repo *Repo
	// local is one Repo rooted at Dir, reused so the facts a stage learns, such
	// as whether the run folder can enter the index, survive to the next call.
	local     *Repo
	localOnce sync.Once
}

// localRepo returns the repo rooted at the worktree, creating it on first use.
// Staging through one Repo keeps a git call's findings from being relearned.
func (w *Worktree) localRepo() *Repo {
	w.localOnce.Do(func() {
		w.local = New(w.Dir)
	})
	return w.local
}

// EnsureWorktree returns a worktree at dir on branch, creating it or reusing
// an existing one. A new branch starts at base, which is how a lane begins at
// a group's checkpoint; an empty base means HEAD. An existing dir must be a
// worktree of this repo on the same branch, and its branch is left where it
// is so a lane can resume. A branch checked out in another worktree is an
// error.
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
	toplevel, err := existing.Root()
	if err != nil {
		return nil, err
	}
	if !SamePath(toplevel, worktree.Dir) {
		return nil, fmt.Errorf("%s exists and is not the worktree root", worktree.Dir)
	}
	wantDir, err := r.CommonDir()
	if err != nil {
		return nil, err
	}
	haveDir, err := existing.CommonDir()
	if err != nil {
		return nil, err
	}
	if !SamePath(wantDir, haveDir) {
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
	// Keep the Repo the checks already used, so the facts it learned survive
	// to the resumed worktree instead of being asked again.
	worktree.localOnce.Do(func() {
		worktree.local = existing
	})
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

// WorktreeTemp is the run temp folder for a worktree. It is a sibling of the
// worktree, so it is outside the module root. Go's test cache re-checks files
// under the module root, and a folder inside it would miss every run.
func WorktreeTemp(worktree string) string { return filepath.Clean(worktree) + ".tmp" }

// RemoveWorktree forces removal of a linked worktree directory and prunes
// stale worktree metadata. It removes the worktree's sibling temp folder too,
// so a closed change or a cleaned lane leaves nothing behind. A missing
// directory or temp folder is not an error.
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
	// The temp folder is a sibling, so nothing else removes it with the
	// worktree. A missing folder is fine: a run that never wrote temp files
	// leaves none.
	if err := os.RemoveAll(WorktreeTemp(dir)); err != nil {
		return fmt.Errorf("remove worktree temp folder: %w", err)
	}
	return nil
}

// RemoveLaneWorktrees removes the worktrees and branches for every lane of a
// run. Lane n lives at <worktreeDir>-p<n> on branch <branch>-p<n>, where n is
// the phase number. It clears leftovers from a crashed run or a group that
// stopped before landing; lanes that are already gone are not an error.
func (r *Repo) RemoveLaneWorktrees(worktreeDir, branch string) error {
	if !r.IsRepo() {
		return fmt.Errorf("not a git repository: %s", r.Dir)
	}
	if strings.TrimSpace(worktreeDir) == "" || strings.TrimSpace(branch) == "" {
		return errors.New("remove lane worktrees needs a worktree and a branch")
	}
	dirs, err := r.laneWorktreeDirs(worktreeDir, branch)
	if err != nil {
		return err
	}
	numbers, err := r.laneBranchNumbers(branch)
	if err != nil {
		return err
	}

	seen := make(map[int]bool, len(dirs)+len(numbers))
	for n := range dirs {
		seen[n] = true
	}
	for _, n := range numbers {
		seen[n] = true
	}
	for _, n := range slices.Sorted(maps.Keys(seen)) {
		laneBranch := fmt.Sprintf("%s-p%d", branch, n)
		if dir, ok := dirs[n]; ok {
			if err := r.RemoveWorktree(dir); err != nil {
				return fmt.Errorf("remove lane %d worktree: %w", n, err)
			}
		} else if path, ok, err := r.worktreeFor(laneBranch); err != nil {
			return err
		} else if ok {
			if err := r.RemoveWorktree(path); err != nil {
				return fmt.Errorf("remove lane %d worktree: %w", n, err)
			}
		}
		exists, err := r.refExists("refs/heads/" + laneBranch)
		if err != nil {
			return err
		}
		if !exists {
			continue
		}
		if _, err := r.run("branch", "-D", laneBranch); err != nil {
			return fmt.Errorf("delete lane %d branch %s: %w", n, laneBranch, err)
		}
	}
	return nil
}

// laneWorktreeDirs returns the registered lane worktrees for worktreeDir,
// keyed by phase number. A worktree counts only when its branch is the lane
// branch for the same number, so a sibling run whose folder happens to look
// like a lane is left alone.
func (r *Repo) laneWorktreeDirs(worktreeDir, branch string) (map[int]string, error) {
	out, err := r.run("worktree", "list", "--porcelain")
	if err != nil {
		return nil, err
	}
	dirs := map[int]string{}
	dirPrefix := filepath.Base(worktreeDir) + "-p"
	branchPrefix := "refs/heads/" + branch + "-p"
	var path, ref string
	flush := func() {
		if path == "" || ref == "" {
			return
		}
		n, ok := laneNumber(dirPrefix, filepath.Base(path))
		if !ok {
			return
		}
		branchNumber, ok := laneNumber(branchPrefix, ref)
		if !ok || branchNumber != n {
			return
		}
		dirs[n] = path
	}
	for line := range strings.SplitSeq(string(out), "\n") {
		switch {
		case strings.HasPrefix(line, "worktree "):
			flush()
			path = strings.TrimSpace(strings.TrimPrefix(line, "worktree "))
			ref = ""
		case strings.HasPrefix(line, "branch "):
			ref = strings.TrimSpace(strings.TrimPrefix(line, "branch "))
		}
	}
	flush()
	return dirs, nil
}

// laneBranchNumbers returns the phase numbers of branch's lane branches.
func (r *Repo) laneBranchNumbers(branch string) ([]int, error) {
	out, err := r.trimmed("for-each-ref", "--format=%(refname)", "refs/heads/")
	if err != nil {
		return nil, err
	}
	if out == "" {
		return nil, nil
	}
	prefix := "refs/heads/" + branch + "-p"
	var numbers []int
	for ref := range strings.SplitSeq(out, "\n") {
		if n, ok := laneNumber(prefix, ref); ok {
			numbers = append(numbers, n)
		}
	}
	return numbers, nil
}

// laneNumber reports the phase number in a lane name such as slug-p3.
func laneNumber(prefix, name string) (int, bool) {
	suffix, ok := strings.CutPrefix(name, prefix)
	if !ok || suffix == "" {
		return 0, false
	}
	for _, digit := range suffix {
		if digit < '0' || digit > '9' {
			return 0, false
		}
	}
	number, err := strconv.Atoi(suffix)
	if err != nil || number < 1 {
		return 0, false
	}
	return number, true
}

// Snapshot stages the worktree, writes its tree, and stores a snapshot commit
// under ref without moving the branch. It is how a checkpoint is recorded.
//
// Staging happens in a private copy of the index. Another process in the
// worktree, such as an agent running git status or a person staging by hand,
// may hold the worktree's index lock; the snapshot neither waits on it nor
// changes what that process sees.
func (w *Worktree) Snapshot(ref, message string) (Snapshot, error) {
	if !strings.HasPrefix(ref, "refs/good-vibes/") {
		return Snapshot{}, fmt.Errorf("snapshot ref %q must start with refs/good-vibes/", ref)
	}
	repo := w.localRepo()
	index, err := repo.privateIndex()
	if err != nil {
		return Snapshot{}, err
	}
	defer index.close()
	if err := repo.stageAll(index.env); err != nil {
		return Snapshot{}, err
	}
	tree, err := repo.trimmedEnv(index.env, "write-tree")
	if err != nil {
		return Snapshot{}, err
	}
	// commit-tree resolves the parent itself, so a snapshot needs no separate
	// HEAD lookup.
	commit, err := repo.trimmed("commit-tree", tree, "-p", "HEAD", "-m", message)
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

// runDir is the folder good-vibes keeps its own state in.
const runDir = ".good-vibes"

// StageAll stages every change in the worktree's own index, including untracked
// files, but never the run folder. Snapshot, Tree, and the diff readers stage
// into a private index instead, so they leave the real index alone.
func (r *Repo) StageAll() error {
	return r.stageAll(nil)
}

// stageAll stages every change into the index selected by env, including
// untracked files, but never the run folder. An empty env selects the
// worktree's own index.
func (r *Repo) stageAll(env []string) error {
	// Ask before staging: an ignored run folder that no commit tracks can only
	// reach the index through git add -f, so a plain add never picks it up and
	// the reset is not needed.
	probe := r.runDirProbe()
	args := []string{"add", "-A", "--", "."}
	// The exclude keeps run state out of the add itself, so a failed reset
	// cannot stage it. Git rejects an exclude pathspec that names an ignored
	// path, and an ignored or tracked folder already holds run state, so only
	// a folder neither rule nor HEAD knows can carry it.
	if !probe.tracked && !probe.ignored {
		args = append(args, ":(exclude)"+runDir)
	}
	if _, err := r.runEnv(env, args...); err != nil {
		return err
	}
	if !probe.needsReset() {
		return nil
	}
	// An unignored run folder, or one a commit tracks, can reach the index.
	// Reset it so a project that forgot its .gitignore never checkpoints run
	// state.
	_, _ = r.runEnv(env, "reset", "-q", "--", runDir)
	return nil
}

// privateIndex is a throwaway copy of the worktree index. A snapshot stages
// into it, so a git process another person or agent started can hold the real
// index lock without failing the run, and the run never changes the staged
// state someone else is looking at.
type privateIndex struct {
	dir string
	env []string
}

// privateIndex copies the worktree's index into a temporary folder. A missing
// index is not an error: git creates one on the first add. The caller closes
// the index when the staging operation ends.
func (r *Repo) privateIndex() (*privateIndex, error) {
	dir, err := os.MkdirTemp("", "good-vibes-index-")
	if err != nil {
		return nil, fmt.Errorf("create a private index: %w", err)
	}
	index := &privateIndex{
		dir: dir,
		env: []string{"GIT_INDEX_FILE=" + filepath.Join(dir, "index")},
	}
	indexPath, err := r.indexPath()
	if err != nil {
		index.close()
		return nil, err
	}
	src, err := os.Open(indexPath) //nolint:gosec // path is the worktree's own index file
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return index, nil
		}
		index.close()
		return nil, fmt.Errorf("copy the index: %w", err)
	}
	defer func() { _ = src.Close() }()
	info, err := src.Stat()
	if err != nil {
		index.close()
		return nil, fmt.Errorf("copy the index: %w", err)
	}
	target := filepath.Join(dir, "index")
	//nolint:gosec // temp file in a fresh private folder
	dst, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		index.close()
		return nil, fmt.Errorf("copy the index: %w", err)
	}
	if _, err := io.Copy(dst, src); err != nil {
		_ = dst.Close()
		index.close()
		return nil, fmt.Errorf("copy the index: %w", err)
	}
	if err := dst.Close(); err != nil {
		index.close()
		return nil, fmt.Errorf("copy the index: %w", err)
	}
	// Keep the original index's timestamp. Git treats an entry whose mtime is
	// not older than the index file as racy and re-hashes it. A fresh copy
	// would look newer than every entry, so a file rewritten in the same second
	// at the same size could be trusted as clean and its new content missed.
	if err := os.Chtimes(target, info.ModTime(), info.ModTime()); err != nil {
		index.close()
		return nil, fmt.Errorf("copy the index: %w", err)
	}
	return index, nil
}

// close removes the private index and its git lock files.
func (p *privateIndex) close() {
	_ = os.RemoveAll(p.dir)
}

// indexPath returns the worktree's index file. A snapshot runs at a worktree
// root, whose .git entry names the git dir, so the common case reads the file
// layout and starts no git. A project below the root, or a git environment that
// overrides discovery, falls back to git's own answer.
func (r *Repo) indexPath() (string, error) {
	if path := os.Getenv("GIT_INDEX_FILE"); path != "" {
		if !filepath.IsAbs(path) {
			path = filepath.Join(r.Dir, path)
		}
		return filepath.Clean(path), nil
	}
	if os.Getenv("GIT_DIR") == "" && os.Getenv("GIT_WORK_TREE") == "" {
		if gitDir, ok := r.gitDirAtRoot(); ok {
			return filepath.Join(gitDir, "index"), nil
		}
	}
	dirs, err := r.gitDirs()
	if err != nil {
		return "", err
	}
	return filepath.Join(dirs.git, "index"), nil
}

// gitDirAtRoot returns the git dir named by r.Dir's .git entry. ok is false for
// a directory that is not a worktree root or an entry this reader cannot parse,
// which leaves the answer to git.
func (r *Repo) gitDirAtRoot() (string, bool) {
	entry := filepath.Join(r.Dir, ".git")
	info, err := os.Stat(entry)
	if err != nil {
		return "", false
	}
	if info.IsDir() {
		return entry, true
	}
	content, err := os.ReadFile(entry) //nolint:gosec // entry is the worktree's own .git file
	if err != nil {
		return "", false
	}
	path, ok := strings.CutPrefix(strings.TrimSpace(string(content)), "gitdir:")
	if !ok {
		return "", false
	}
	path = strings.TrimSpace(path)
	if path == "" {
		return "", false
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(r.Dir, path)
	}
	return filepath.Clean(path), true
}

// runDirProbe is what Git says about the run folder: whether an ignore rule
// matches it and whether HEAD tracks a file under it.
type runDirProbe struct {
	ignored bool
	tracked bool
}

// needsReset reports whether the index could already hold run state, which is
// when Git can reach the folder without a force-add.
func (p runDirProbe) needsReset() bool {
	return !p.ignored || p.tracked
}

// runDirProbe asks Git about the run folder once per Repo and remembers the
// answer: the ignore rule and the tracked files stay put while the worktree is
// alive. A probe that fails keeps the reset, which is the safe choice.
func (r *Repo) runDirProbe() runDirProbe {
	r.probeStage.Do(func() {
		// A tracked folder can reach the index even when an ignore rule hides
		// it, so its files decide first.
		out, err := r.run("ls-tree", "-r", "--name-only", "HEAD", "--", runDir)
		r.stageProbe.tracked = err != nil || strings.TrimSpace(string(out)) != ""
		if r.stageProbe.tracked {
			return
		}
		// The trailing slash makes check-ignore match a directory rule even
		// before the folder exists.
		_, ignored, err := r.runOptional("check-ignore", "-q", "--", runDir+"/")
		r.stageProbe.ignored = err == nil && ignored
	})
	return r.stageProbe
}

// DiffSince returns the staged diff from base as project-relative paths. An
// empty base compares against HEAD, which shows only the worktree's uncommitted
// changes.
func (w *Worktree) DiffSince(base string) (string, error) {
	repo := w.localRepo()
	index, err := repo.privateIndex()
	if err != nil {
		return "", err
	}
	defer index.close()
	if err := repo.stageAll(index.env); err != nil {
		return "", err
	}
	if base == "" {
		base = "HEAD"
	}
	out, err := repo.runEnv(index.env, "diff", "--cached", "--no-color", "--relative", base)
	if err != nil {
		return "", err
	}
	return string(out), nil
}

// GeneratedAttributes are the git attributes that can mark a file generated.
// The diff packet asks for all three in one check-attr call.
var GeneratedAttributes = []string{"linguist-generated", "linguist-vendored", "gitlab-generated"}

// Attributes returns the value git gives each attribute name for each path.
// One check-attr call answers every path, reading .gitattributes,
// .git/info/attributes, and the user's core.attributesFile. A value is "set",
// "unset", "true", "false", "unspecified", or the attribute's string value.
// Paths are project-relative, like the paths in a staged diff.
func (w *Worktree) Attributes(paths, names []string) (map[string]map[string]string, error) {
	values := make(map[string]map[string]string)
	if len(names) == 0 {
		return values, nil
	}
	var input strings.Builder
	count := 0
	for _, path := range paths {
		if path == "" {
			continue
		}
		input.WriteString(path)
		input.WriteByte(0)
		count++
	}
	// An empty diff has no path to ask about, so the packet costs no git call.
	if count == 0 {
		return values, nil
	}
	args := append([]string{"check-attr", "-z", "--stdin"}, names...)
	out, err := w.localRepo().runEnvInput([]byte(input.String()), nil, args...)
	if err != nil {
		return nil, err
	}
	fields := strings.Split(string(out), "\x00")
	for i := 0; i+2 < len(fields); i += 3 {
		path, name, value := fields[i], fields[i+1], fields[i+2]
		if path == "" {
			continue
		}
		if values[path] == nil {
			values[path] = make(map[string]string, len(names))
		}
		values[path][name] = value
	}
	return values, nil
}

// ChangedSince returns project-relative paths staged from base.
func (w *Worktree) ChangedSince(base string) ([]string, error) {
	repo := w.localRepo()
	index, err := repo.privateIndex()
	if err != nil {
		return nil, err
	}
	defer index.close()
	if err := repo.stageAll(index.env); err != nil {
		return nil, err
	}
	if base == "" {
		base = "HEAD"
	}
	out, err := repo.trimmedEnv(index.env, "diff", "--cached", "--name-only", "--relative", base)
	if err != nil {
		return nil, err
	}
	if out == "" {
		return nil, nil
	}
	return strings.Split(out, "\n"), nil
}

// FileStat is one file's line counts between two trees. Binary is true when
// git reports no counts, as it does for a binary file.
type FileStat struct {
	Path    string
	Added   int
	Removed int
	Binary  bool
}

// DiffStatBetweenTrees returns each changed file's line counts between two
// trees. It detects renames and reads the trees directly, so it never touches
// the index or working tree. The NUL form keeps paths raw and unquoted, and a
// rename's empty path field is followed by the old and new names.
func (w *Worktree) DiffStatBetweenTrees(from, to string) ([]FileStat, error) {
	out, err := w.localRepo().run("diff-tree", "-r", "--numstat", "-M", "-z", from, to)
	if err != nil {
		return nil, err
	}
	fields := strings.Split(string(out), "\x00")
	var stats []FileStat
	for index := 0; index < len(fields); index++ {
		line := fields[index]
		if line == "" {
			continue
		}
		added, rest, ok := strings.Cut(line, "\t")
		if !ok {
			continue
		}
		removed, path, ok := strings.Cut(rest, "\t")
		if !ok {
			continue
		}
		if path == "" {
			// A rename's record has an empty path field, then the old name
			// and the new name as their own fields.
			if index+2 >= len(fields) {
				continue
			}
			index += 2
			path = fields[index]
		}
		stat := FileStat{Path: path}
		if added == "-" || removed == "-" {
			stat.Binary = true
		} else {
			stat.Added, err = strconv.Atoi(added)
			if err != nil {
				return nil, fmt.Errorf("parse added lines for %s: %w", path, err)
			}
			stat.Removed, err = strconv.Atoi(removed)
			if err != nil {
				return nil, fmt.Errorf("parse removed lines for %s: %w", path, err)
			}
		}
		stats = append(stats, stat)
	}
	return stats, nil
}

// ChangedPaths returns the paths that differ between two trees through the
// worktree's repo. It ignores renames and leaves paths raw, so it never touches
// the index or working tree.
func (w *Worktree) ChangedPaths(from, to string) ([]string, error) {
	return w.localRepo().ChangedPaths(from, to)
}

// ChangedBetweenTrees returns the paths that differ between two trees. It
// delegates to the repo's one reader, so a replay and a lane agree on the paths.
func (w *Worktree) ChangedBetweenTrees(from, to string) ([]string, error) {
	return w.localRepo().ChangedPaths(from, to)
}

// RefHash returns the commit a ref points at. ok is false for a missing ref.
// It reads the ref files directly, and asks git whenever the layout is not the
// plain files one.
func (r *Repo) RefHash(ref string) (hash string, ok bool, err error) {
	answer := r.readRef(ref)
	// A plain repo always has HEAD, so a miss there means the reader met a
	// layout it does not know and must ask git.
	if answer.decided && (answer.found || ref != "HEAD") {
		return answer.hash, answer.found, nil
	}
	out, ok, err := r.runOptional("rev-parse", "--verify", "--quiet", ref)
	if err != nil || !ok {
		return "", false, err
	}
	return strings.TrimSpace(string(out)), true, nil
}

// Head returns the commit the repository points at.
func (r *Repo) Head() (string, error) {
	hash, ok, err := r.RefHash("HEAD")
	if err != nil {
		return "", err
	}
	if !ok {
		return "", fmt.Errorf("resolve HEAD: %w", ErrNoCommits)
	}
	return hash, nil
}

// Head returns the commit the worktree branch points at.
func (w *Worktree) Head() (string, error) {
	return w.localRepo().Head()
}

// FileAt returns one tracked file's contents at a revision. Landing uses it to
// compare a lane's design with the group base without checking it out.
func (r *Repo) FileAt(rev, path string) ([]byte, error) {
	return r.run("show", rev+":"+path)
}

// Tree stages the worktree and returns its tree hash. Staging happens in a
// private index, so the worktree's own index and its lock stay untouched.
func (w *Worktree) Tree() (string, error) {
	repo := w.localRepo()
	index, err := repo.privateIndex()
	if err != nil {
		return "", err
	}
	defer index.close()
	if err := repo.stageAll(index.env); err != nil {
		return "", err
	}
	return repo.trimmedEnv(index.env, "write-tree")
}

// ResetToTree restores the index and working tree to a tree without moving the
// branch. It is how the loop undoes a reviewer's edits. Staging first puts a
// file the turn added in the index, so the reset removes it from the worktree
// too; read-tree alone leaves untracked files behind.
func (w *Worktree) ResetToTree(tree string) error {
	repo := w.localRepo()
	if err := repo.StageAll(); err != nil {
		return err
	}
	_, err := repo.run("read-tree", "--reset", "-u", tree)
	return err
}

// ResetMixed moves the branch to a commit and keeps the working tree. It is how
// the loop undoes a commit an agent made on its own.
func (w *Worktree) ResetMixed(commit string) error {
	_, err := w.localRepo().run("reset", "--mixed", commit)
	return err
}

// Replay replays plans on branch starting from base using the worktree's repo.
func (w *Worktree) Replay(branch, base string, plans []CommitPlan, sign bool) (string, error) {
	return w.localRepo().Replay(branch, base, plans, sign)
}

// CurrentBranch returns the checked-out branch name, or "" when detached.
func (r *Repo) CurrentBranch() (string, error) {
	if branch, ok := r.headBranch(); ok {
		return branch, nil
	}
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

// CommonDir returns the absolute shared git folder, which identifies the
// repository across linked worktrees.
func (r *Repo) CommonDir() (string, error) {
	dirs, err := r.gitDirs()
	if err != nil {
		return "", err
	}
	return dirs.common, nil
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

// SamePath reports whether two paths name the same location after resolving
// symlinks, because macOS temp folders live behind /var, which git reports as
// /private/var.
func SamePath(a, b string) bool {
	if resolved, err := filepath.EvalSymlinks(a); err == nil {
		a = resolved
	}
	if resolved, err := filepath.EvalSymlinks(b); err == nil {
		b = resolved
	}
	return filepath.Clean(a) == filepath.Clean(b)
}
