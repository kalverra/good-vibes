package gate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/bmatcuk/doublestar/v4"

	"github.com/kalverra/good-vibes/internal/change"
)

// inputDigest hashes every tracked and untracked, non-ignored file whose path
// matches one of the patterns. No patterns match the whole tree, so a check
// without paths keys on everything. Clean tracked files use their index blob
// id; changed and untracked files use their content digest, so the digest is
// cheap on a large repo.
func inputDigest(ctx context.Context, dir string, patterns []string) (string, error) {
	files, err := worktreeInputs(ctx, dir)
	if err != nil {
		return "", err
	}
	names := make([]string, 0, len(files))
	for path := range files {
		if len(patterns) > 0 && !matchesPaths(patterns, path) {
			continue
		}
		names = append(names, path)
	}
	sort.Strings(names)
	hash := sha256.New()
	for _, path := range names {
		_, _ = fmt.Fprintf(hash, "%s\x00%s\n", path, files[path])
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

// worktreeInputs maps every file git would commit to its identity: the index
// blob id while the file is clean, and the content digest once status reports
// it changed or untracked.
func worktreeInputs(ctx context.Context, dir string) (map[string]string, error) {
	files := map[string]string{}
	index, err := gitOutput(ctx, dir, "ls-files", "-s", "-z")
	if err != nil {
		return nil, err
	}
	for entry := range strings.SplitSeq(string(index), "\x00") {
		if entry == "" {
			continue
		}
		meta, path, ok := strings.Cut(entry, "\t")
		if !ok || path == "" {
			continue
		}
		fields := strings.Fields(meta)
		if len(fields) < 2 {
			continue
		}
		if isChangeNote(path) {
			continue
		}
		files[path] = "index:" + fields[1]
	}

	status, err := gitOutput(ctx, dir, "status", "--porcelain=v1", "-z", "--untracked-files=all")
	if err != nil {
		return nil, err
	}
	tokens := strings.Split(string(status), "\x00")
	for i := 0; i < len(tokens); i++ {
		entry := tokens[i]
		if len(entry) < 4 {
			continue
		}
		state := entry[:2]
		path := entry[3:]
		// Identity is the content alone, so staging a file does not move its
		// key. An agent runs checks before the gate stages the worktree, and
		// the same bytes must keep the pass across that difference.
		if !isChangeNote(path) {
			files[path] = fileDigest(filepath.Join(dir, filepath.FromSlash(path)))
		}
		// A rename or copy is followed by the original path, which is gone.
		if strings.ContainsAny(state, "RC") {
			i++
		}
	}
	return files, nil
}

// isChangeNote reports whether path is a task or phase-fix note the binary
// writes under a change folder. No check reads them, and every task adds one,
// so hashing them would turn off check reuse for a check without paths.
func isChangeNote(path string) bool {
	return strings.Contains("/"+path, "/"+change.HandoffsDir+"/"+change.NotesDir+"/")
}

// gitOutput runs one read-only git command in the worktree and returns stdout.
func gitOutput(ctx context.Context, dir string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", args...) //nolint:gosec // read-only git commands with fixed arguments
	cmd.Dir = dir
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	return output, nil
}

// resultKey names one check pass. It covers the check name, command, the
// pinned environment values that move tool caches, and the inputs the check
// reads, so any change to an input is a miss rather than a stale hit.
func resultKey(name, command string, env []string, inputs string) string {
	hash := sha256.New()
	_, _ = fmt.Fprintf(hash, "check\x00%s\ncommand\x00%s\ninputs\x00%s\n", name, command, inputs)
	for _, entry := range canonicalEnv(env) {
		_, _ = fmt.Fprintf(hash, "env\x00%s\n", entry)
	}
	return hex.EncodeToString(hash.Sum(nil))
}

// fixResultKey names one fix step's tree. The next gate on the same tree, with
// the same fix commands and environment, skips the fix step.
func fixResultKey(commands, env []string, tree string) string {
	hash := sha256.New()
	for _, command := range commands {
		_, _ = fmt.Fprintf(hash, "fix\x00%s\n", command)
	}
	for _, entry := range canonicalEnv(env) {
		_, _ = fmt.Fprintf(hash, "env\x00%s\n", entry)
	}
	_, _ = fmt.Fprintf(hash, "tree\x00%s\n", tree)
	return hex.EncodeToString(hash.Sum(nil))
}

// canonicalEnv renders an environment as sorted KEY=value entries with the
// last value for a name winning, the way a child process reads it. Sorting
// keeps the key stable when the caller's order changes.
func canonicalEnv(env []string) []string {
	values := make(map[string]string, len(env))
	for _, entry := range env {
		name, value, ok := strings.Cut(entry, "=")
		if !ok || name == "" {
			continue
		}
		values[name] = value
	}
	names := make([]string, 0, len(values))
	for name := range values {
		names = append(names, name)
	}
	sort.Strings(names)
	canonical := make([]string, 0, len(names))
	for _, name := range names {
		canonical = append(canonical, name+"="+values[name])
	}
	return canonical
}

// matchesPaths reports whether a path matches one of the doublestar patterns.
func matchesPaths(patterns []string, path string) bool {
	for _, pattern := range patterns {
		if ok, err := doublestar.Match(pattern, path); err == nil && ok {
			return true
		}
	}
	return false
}
