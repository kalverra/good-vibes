package gitx

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// maxSymrefDepth bounds a symbolic ref chain. Git refuses a longer chain, so
// the reader hands one it cannot follow back to git.
const maxSymrefDepth = 5

// reftableDir is the folder git keeps a reftable ref stack in. The reader does
// not parse that format, so its presence sends every lookup to git.
const reftableDir = "reftable"

// gitDirs are the two folders a repository keeps refs in. A linked worktree has
// its own git dir for HEAD and the other per-worktree refs, while every shared
// ref lives in the common dir.
type gitDirs struct {
	git    string
	common string
}

// gitDirs returns the repo's git dir and common dir, resolved to absolute
// paths. The shape of the work tree is fixed while it lives, so one git call
// answers both for the life of the Repo.
func (r *Repo) gitDirs() (gitDirs, error) {
	return r.dirs.get(func() (gitDirs, error) {
		out, err := r.run("rev-parse", "--git-dir", "--git-common-dir")
		if err != nil {
			return gitDirs{}, err
		}
		lines := strings.Split(strings.TrimSpace(string(out)), "\n")
		if len(lines) != 2 {
			return gitDirs{}, fmt.Errorf(
				"git rev-parse --git-dir --git-common-dir: got %d lines, want 2",
				len(lines),
			)
		}
		return gitDirs{
			git:    r.absolutePath(lines[0]),
			common: r.absolutePath(lines[1]),
		}, nil
	})
}

// absolutePath resolves a path git printed, which may be relative to the
// project directory when the project sits in a subfolder of the work tree.
func (r *Repo) absolutePath(path string) string {
	if filepath.IsAbs(path) {
		return filepath.Clean(path)
	}
	return filepath.Join(r.Dir, path)
}

// refRead is the ref reader's answer. decided is false when the reader cannot
// answer from the plain files layout, so the caller must ask git instead.
type refRead struct {
	hash    string
	found   bool
	decided bool
}

// readRef answers what hash ref points at by reading the git directory's ref
// files, without starting git. It handles the plain files layout: a loose ref,
// then packed-refs, following symbolic refs. Anything else leaves decided
// false so the caller asks git, including a reftable repo, a per-worktree ref,
// a revision expression, and an unreadable file.
func (r *Repo) readRef(ref string) refRead {
	if !isPlainRefName(ref) || isPerWorktreeRef(ref) {
		return refRead{}
	}
	dirs, err := r.gitDirs()
	if err != nil || usesReftable(dirs) {
		return refRead{}
	}
	if ref == "HEAD" {
		content, ok := readHeadFile(dirs.git)
		if !ok {
			return refRead{}
		}
		return r.resolveRefContent(dirs, content, 1)
	}
	return r.resolveRef(dirs, dirs.common, ref, 0)
}

// resolveRef follows ref under root until it reaches a hash. A loose ref wins
// over a packed one, which is the order git reads them in.
func (r *Repo) resolveRef(dirs gitDirs, root, ref string, depth int) refRead {
	if depth > maxSymrefDepth {
		return refRead{}
	}
	//nolint:gosec // reads a validated ref name under the repo's git dir
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(ref)))
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return refRead{}
		}
		return packedRef(dirs.common, ref)
	}
	return r.resolveRefContent(dirs, strings.TrimSpace(string(data)), depth)
}

// resolveRefContent turns one ref file's content into an answer, following a
// symbolic ref and accepting only a full object name as a hash.
func (r *Repo) resolveRefContent(dirs gitDirs, content string, depth int) refRead {
	if target, ok := symrefTarget(content); ok {
		// A symbolic ref that points at HEAD or a per-worktree ref needs the
		// worktree's own git dir, which the shared lookup cannot answer.
		if !isPlainRefName(target) || isPerWorktreeRef(target) || target == "HEAD" {
			return refRead{}
		}
		return r.resolveRef(dirs, dirs.common, target, depth+1)
	}
	if !isHash(content) {
		return refRead{}
	}
	return refRead{hash: content, found: true, decided: true}
}

// packedRef looks ref up in the common dir's packed-refs. Header and peeled
// lines carry no ref of their own, so they are skipped.
func packedRef(commonDir, ref string) refRead {
	data, err := os.ReadFile(filepath.Join(commonDir, "packed-refs")) //nolint:gosec // fixed name in the repo's git dir
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return refRead{decided: true}
		}
		return refRead{}
	}
	for line := range strings.SplitSeq(string(data), "\n") {
		if line == "" || line[0] == '#' || line[0] == '^' {
			continue
		}
		hash, name, ok := strings.Cut(line, " ")
		if !ok || name != ref {
			continue
		}
		if !isHash(hash) {
			return refRead{}
		}
		return refRead{hash: hash, found: true, decided: true}
	}
	return refRead{decided: true}
}

// usesReftable reports whether either git dir keeps refs in a reftable stack,
// which the reader cannot parse.
func usesReftable(dirs gitDirs) bool {
	for _, dir := range []string{dirs.git, dirs.common} {
		if info, err := os.Stat(filepath.Join(dir, reftableDir)); err == nil && info.IsDir() {
			return true
		}
	}
	return false
}

// readHeadFile returns the trimmed content of the worktree's HEAD file.
func readHeadFile(gitDir string) (string, bool) {
	data, err := os.ReadFile(filepath.Join(gitDir, "HEAD")) //nolint:gosec // fixed name in the repo's git dir
	if err != nil {
		return "", false
	}
	return strings.TrimSpace(string(data)), true
}

// headBranch returns the branch HEAD names. ok is false when the reader cannot
// tell, which includes an unborn branch: git reports no revision for it, so
// that shape goes back to git.
func (r *Repo) headBranch() (string, bool) {
	dirs, err := r.gitDirs()
	if err != nil || usesReftable(dirs) {
		return "", false
	}
	content, ok := readHeadFile(dirs.git)
	if !ok {
		return "", false
	}
	// A hash means a detached HEAD, which has no branch name.
	if isHash(content) {
		return "", true
	}
	target, ok := symrefTarget(content)
	if !ok {
		return "", false
	}
	branch, ok := strings.CutPrefix(target, "refs/heads/")
	if !ok || branch == "" || !isPlainRefName(target) || isPerWorktreeRef(target) {
		return "", false
	}
	answer := r.resolveRef(dirs, dirs.common, target, 0)
	if !answer.decided || !answer.found {
		return "", false
	}
	return branch, true
}

// symrefTarget returns the ref a symbolic ref's content points at.
func symrefTarget(content string) (string, bool) {
	target, ok := strings.CutPrefix(content, "ref:")
	if !ok {
		return "", false
	}
	target = strings.TrimSpace(target)
	return target, target != ""
}

// isPlainRefName reports whether ref is a name git could write as a file.
// Revision expressions such as HEAD~1 or main^{commit} are rejected so they go
// to git.
func isPlainRefName(ref string) bool {
	if ref == "HEAD" {
		return true
	}
	if !strings.HasPrefix(ref, "refs/") || strings.HasSuffix(ref, "/") || strings.Contains(ref, "//") {
		return false
	}
	if strings.ContainsAny(ref, "~^:?*[\\") || strings.Contains(ref, "..") || strings.Contains(ref, "@{") {
		return false
	}
	for _, c := range ref {
		// No control characters, spaces, or DEL, which git's ref grammar bans.
		if c <= ' ' || c == 0x7f {
			return false
		}
	}
	for part := range strings.SplitSeq(ref, "/") {
		if part == "" || strings.HasPrefix(part, ".") || strings.HasSuffix(part, ".lock") {
			return false
		}
	}
	return true
}

// isPerWorktreeRef reports a ref git keeps in the worktree's own git dir rather
// than the common dir.
func isPerWorktreeRef(ref string) bool {
	for _, prefix := range []string{"refs/bisect/", "refs/worktree/", "refs/rewritten/"} {
		if strings.HasPrefix(ref, prefix) {
			return true
		}
	}
	return false
}

// isHash reports whether value is a full object name, which is what a loose ref
// file holds: 40 hex digits on SHA-1 or 64 on SHA-256.
func isHash(value string) bool {
	if len(value) != 40 && len(value) != 64 {
		return false
	}
	for _, c := range value {
		switch {
		case c >= '0' && c <= '9', c >= 'a' && c <= 'f', c >= 'A' && c <= 'F':
		default:
			return false
		}
	}
	return true
}
