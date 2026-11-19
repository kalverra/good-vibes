package gitx

import (
	"net/url"
	"path"
	"path/filepath"
	"strings"
)

// GitHubBaseURL parses the configured URL for remote (defaulting to "origin")
// into a canonical https://github.com/owner/repo base URL. It returns "", false
// outside a git repository, when the remote does not exist, or when the remote
// points to a non-GitHub host.
func (r *Repo) GitHubBaseURL(remote string) (string, bool) {
	if remote == "" {
		remote = "origin"
	}
	out, ok, err := r.runOptional("remote", "get-url", remote)
	if err != nil || !ok {
		return "", false
	}
	return parseGitHubRemoteURL(strings.TrimSpace(string(out)))
}

func parseGitHubRemoteURL(raw string) (string, bool) {
	if raw == "" {
		return "", false
	}
	var repoPath string
	if after, ok := strings.CutPrefix(raw, "git@github.com:"); ok {
		repoPath = after
	} else {
		u, err := url.Parse(raw)
		if err != nil {
			return "", false
		}
		if (u.Scheme != "https" && u.Scheme != "http" && u.Scheme != "ssh") ||
			!strings.EqualFold(u.Hostname(), "github.com") {
			return "", false
		}
		repoPath = strings.TrimPrefix(u.Path, "/")
	}

	repoPath = strings.TrimSuffix(repoPath, "/")
	repoPath = strings.TrimSuffix(repoPath, ".git")
	repoPath = strings.TrimSuffix(repoPath, "/")

	owner, repo, ok := strings.Cut(repoPath, "/")
	if !ok || owner == "" || repo == "" || strings.Contains(repo, "/") {
		return "", false
	}
	return "https://github.com/" + owner + "/" + repo, true
}

// LastCommitWithPath returns the full commit SHA of rev when relPath exists at
// rev, or the most recent commit in rev's history that added or modified
// relPath (e.g. before good-vibes done deleted it). It returns "", false, nil
// when rev does not exist or relPath never existed in rev's history.
func (r *Repo) LastCommitWithPath(rev, relPath string) (string, bool, error) {
	if rev == "" {
		rev = "HEAD"
	}
	slashPath := path.Clean(filepath.ToSlash(relPath))
	if slashPath == "" || slashPath == "." || slashPath == ".." || strings.HasPrefix(slashPath, "../") {
		return "", false, nil
	}

	revHash, ok, err := r.RefHash(rev)
	if err != nil || !ok {
		return "", false, err
	}

	blobPath := slashPath
	if prefix, err := r.projectPrefix(); err == nil && prefix != "" {
		blobPath = prefix + "/" + slashPath
	}
	if _, ok, err := r.BlobAt(revHash, blobPath); err != nil {
		return "", false, err
	} else if ok {
		return revHash, true, nil
	}

	out, ok, err := r.runOptional(
		"log", "-n", "1", "--diff-filter=AM", "--format=%H", revHash, "--", filepath.FromSlash(slashPath),
	)
	if err != nil || !ok {
		return "", false, err
	}
	sha := strings.TrimSpace(string(out))
	if sha == "" {
		return "", false, nil
	}
	return sha, true, nil
}
