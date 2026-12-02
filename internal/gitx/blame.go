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
