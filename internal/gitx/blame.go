package gitx

import (
	"fmt"
	"path"
	"path/filepath"
	"strconv"
	"strings"
)

// BlameHit names the commit that last changed one line, with the path and line
// number that commit holds.
type BlameHit struct {
	Commit string
	Path   string // project-relative slash path
	Line   int    // line number in the blamed commit
	Text   string // the line without its newline
}

// BlameLine blames one line of relPath at rev using git's porcelain format. An
// empty rev reads HEAD. The path must stay inside the project. A moved line
// reports the path and line the blamed commit holds, not the queried pair.
func (r *Repo) BlameLine(rev, relPath string, line int) (BlameHit, error) {
	if line < 1 {
		return BlameHit{}, fmt.Errorf("blame %s: line %d is not positive", relPath, line)
	}
	if rev == "" {
		rev = "HEAD"
	}
	slashPath := path.Clean(filepath.ToSlash(relPath))
	if slashPath == "" || slashPath == "." || slashPath == ".." ||
		strings.HasPrefix(slashPath, "../") {
		return BlameHit{}, fmt.Errorf("blame %q: path is outside the project", relPath)
	}

	out, err := r.runEnv(
		[]string{"GIT_OPTIONAL_LOCKS=0"},
		"blame", "--porcelain", "-L", fmt.Sprintf("%d,%d", line, line), rev, "--",
		filepath.FromSlash(slashPath),
	)
	if err != nil {
		return BlameHit{}, err
	}

	prefix, err := r.projectPrefix()
	if err != nil {
		return BlameHit{}, err
	}
	hit := BlameHit{Path: slashPath, Line: line}
	seenHeader := false
	for raw := range strings.SplitSeq(string(out), "\n") {
		if !seenHeader {
			fields := strings.Fields(raw)
			if len(fields) < 3 {
				continue
			}
			hit.Commit = strings.TrimPrefix(fields[0], "^")
			if original, err := strconv.Atoi(fields[1]); err == nil {
				hit.Line = original
			}
			seenHeader = true
			continue
		}
		if after, ok := strings.CutPrefix(raw, "filename "); ok {
			if rel, ok := trimPrefix(prefix, strings.TrimSpace(after)); ok {
				hit.Path = rel
			}
			continue
		}
		if text, ok := strings.CutPrefix(raw, "\t"); ok {
			hit.Text = strings.TrimSuffix(text, "\r")
			break
		}
	}
	if hit.Commit == "" {
		return BlameHit{}, fmt.Errorf("blame %s:%d: unexpected empty output", relPath, line)
	}
	return hit, nil
}

// BlameNear finds the line in relPath at tip whose text equals text and whose
// number is within window lines of line, then blames it. base bounds the pull
// request range: a line that still belongs to base or to an earlier commit is
// a miss, not a task commit. It reports a miss when the text is absent, appears
// more than once in the window, or resolves outside (base, tip].
func (r *Repo) BlameNear(base, tip, relPath string, line int, text string, window int) (BlameHit, error) {
	if window < 0 {
		return BlameHit{}, fmt.Errorf("blame near %s:%d: window %d is negative", relPath, line, window)
	}
	if strings.TrimSpace(text) == "" {
		return BlameHit{}, fmt.Errorf("blame near %s:%d: the line text is empty", relPath, line)
	}
	data, err := r.ShowAt(tip, relPath)
	if err != nil {
		return BlameHit{}, err
	}
	if data == nil {
		return BlameHit{}, fmt.Errorf("blame near %s:%d: the path is not in %s", relPath, line, tip)
	}

	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	low := max(1, line-window)
	high := min(len(lines), line+window)
	var matches []int
	for n := low; n <= high; n++ {
		if strings.TrimSuffix(lines[n-1], "\r") == text {
			matches = append(matches, n)
		}
	}
	switch len(matches) {
	case 0:
		return BlameHit{}, fmt.Errorf(
			"blame near %s:%d: no line within %d lines matches %q", relPath, line, window, text,
		)
	case 1:
	default:
		return BlameHit{}, fmt.Errorf(
			"blame near %s:%d: %q appears on %d lines within %d of line %d",
			relPath, line, text, len(matches), window, line,
		)
	}

	hit, err := r.BlameLine(tip, relPath, matches[0])
	if err != nil {
		return BlameHit{}, err
	}
	inRange, err := r.IsAncestor(base, hit.Commit)
	if err != nil {
		return BlameHit{}, err
	}
	if hit.Commit == base || !inRange {
		return BlameHit{}, fmt.Errorf(
			"blame near %s:%d: %q resolves to %s, outside %s..%s",
			relPath, line, text, shortHash(hit.Commit), shortHash(base), shortHash(tip),
		)
	}
	return hit, nil
}

// shortHash trims a commit hash to the seven characters most output shows.
func shortHash(hash string) string {
	if len(hash) > 7 {
		return hash[:7]
	}
	return hash
}

// CommitMessage returns a commit's subject and body. The body excludes the
// subject, so a caller can print the prose and parse the trailers separately.
func (r *Repo) CommitMessage(hash string) (subject, body string, err error) {
	if hash == "" {
		hash = "HEAD"
	}
	out, err := r.run("show", "-s", "--format=%s%x00%b", hash)
	if err != nil {
		return "", "", err
	}
	subject, body, ok := strings.Cut(string(out), "\x00")
	if !ok {
		return "", "", fmt.Errorf("show %s: unexpected output", hash)
	}
	return strings.TrimRight(subject, "\r\n"), strings.TrimRight(body, "\r\n"), nil
}
