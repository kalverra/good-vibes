package gitx

import (
	"context"
	"net/url"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"time"
)

const sshResolveTimeout = 5 * time.Second

// GitHubBaseURL parses the configured URL for remote (defaulting to "origin")
// into a canonical https://github.com/owner/repo base URL. It resolves SSH host
// aliases locally via `ssh -G <host>` when the remote is an SSH URL with a
// non-literal host. It returns "", false outside a git repository, when the
// remote does not exist, or when the remote points to a non-GitHub host.
func (r *Repo) GitHubBaseURL(remote string) (string, bool) {
	if remote == "" {
		remote = "origin"
	}
	out, ok, err := r.runOptional("remote", "get-url", remote)
	if err != nil || !ok {
		return "", false
	}
	raw := strings.TrimSpace(string(out))
	if base, ok := parseGitHubRemoteURL(raw); ok {
		return base, true
	}

	host, owner, repo, ok := parseSSHRemote(raw)
	if !ok {
		return "", false
	}
	resolve := r.resolveSSHHost
	if resolve == nil {
		resolve = resolveSSHHostname
	}
	resolved, ok := resolve(host)
	if !ok || !strings.EqualFold(resolved, "github.com") {
		return "", false
	}
	return "https://github.com/" + owner + "/" + repo, true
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

	owner, repo, ok := cleanOwnerRepo(repoPath)
	if !ok {
		return "", false
	}
	return "https://github.com/" + owner + "/" + repo, true
}

func parseSSHRemote(raw string) (host, owner, repo string, ok bool) {
	if raw == "" {
		return "", "", "", false
	}
	var repoPath string
	if strings.Contains(raw, "://") {
		u, err := url.Parse(raw)
		if err != nil || u.Scheme != "ssh" {
			return "", "", "", false
		}
		host = u.Hostname()
		repoPath = strings.TrimPrefix(u.Path, "/")
	} else {
		before, after, hasColon := strings.Cut(raw, ":")
		if !hasColon || before == "" || strings.ContainsAny(before, "/\\") {
			return "", "", "", false
		}
		host = before
		if _, h, hasAt := strings.Cut(before, "@"); hasAt {
			host = h
		}
		repoPath = after
	}
	if host == "" {
		return "", "", "", false
	}
	owner, repo, ok = cleanOwnerRepo(repoPath)
	if !ok {
		return "", "", "", false
	}
	return host, owner, repo, true
}

func cleanOwnerRepo(repoPath string) (string, string, bool) {
	repoPath = strings.TrimSuffix(repoPath, "/")
	repoPath = strings.TrimSuffix(repoPath, ".git")
	repoPath = strings.TrimSuffix(repoPath, "/")

	owner, repo, ok := strings.Cut(repoPath, "/")
	if !ok || owner == "" || repo == "" || strings.Contains(repo, "/") {
		return "", "", false
	}
	return owner, repo, true
}

func resolveSSHHostname(host string) (string, bool) {
	if host == "" || strings.HasPrefix(host, "-") {
		return "", false
	}
	ctx, cancel := context.WithTimeout(context.Background(), sshResolveTimeout)
	defer cancel()
	cmd := exec.CommandContext( //nolint:gosec // host is validated not to start with '-' and passed without shell
		ctx,
		"ssh",
		"-G",
		host,
	)
	out, err := cmd.Output()
	if err != nil {
		return "", false
	}
	return parseSSHConfigHostname(out)
}

func parseSSHConfigHostname(out []byte) (string, bool) {
	for line := range strings.SplitSeq(string(out), "\n") {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) >= 2 && strings.EqualFold(fields[0], "hostname") {
			return fields[1], true
		}
	}
	return "", false
}

// LastCommitWithPath returns the full commit SHA of rev when relPath exists at
// rev, or the most recent commit in rev's history that touched relPath without
// deleting it (e.g. before good-vibes done deleted it). It returns "", false,
// nil when rev does not exist or relPath never existed in rev's history.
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
		"log", "-n", "1", "--diff-filter=d", "--format=%H", revHash, "--", filepath.FromSlash(slashPath),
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
