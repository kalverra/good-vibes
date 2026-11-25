package publish

import (
	"context"
	"net/url"
	"strings"
	"time"
)

// linkCommandTimeout bounds each external lookup RepoURL makes.
const linkCommandTimeout = 5 * time.Second

var _ Links = (*GitHubProvider)(nil)

// RepoURL parses remoteURL into the repo's web base URL. It tries a literal
// github.com URL first, then resolves an SSH host alias with `ssh -G`, and
// finally asks `gh repo view` about dir. remoteURL is the git remote's
// configured URL, or "" when the remote is missing.
func (p *GitHubProvider) RepoURL(ctx context.Context, dir, remoteURL string) (string, bool) {
	if base, ok := parseGitHubRemoteURL(remoteURL); ok {
		return base, true
	}

	host, owner, repo, ok := parseSSHRemote(remoteURL)
	if ok && !strings.HasPrefix(host, "-") {
		resolved, ok := p.resolveSSHHost(ctx, dir, host)
		if ok && strings.EqualFold(resolved, "github.com") {
			return "https://github.com/" + owner + "/" + repo, true
		}
	}

	return p.repoURLFromGH(ctx, dir)
}

// Permalink returns the web URL of relPath at commit sha under base.
func (*GitHubProvider) Permalink(base, sha, relPath string) string {
	return base + "/blob/" + sha + "/" + relPath
}

func (p *GitHubProvider) resolveSSHHost(ctx context.Context, dir, host string) (string, bool) {
	ctx, cancel := context.WithTimeout(ctx, linkCommandTimeout)
	defer cancel()
	stdout, _, err := p.runCommand(ctx, dir, "", "ssh", "-G", host)
	if err != nil {
		return "", false
	}
	return parseSSHConfigHostname(stdout)
}

func (p *GitHubProvider) repoURLFromGH(ctx context.Context, dir string) (string, bool) {
	ctx, cancel := context.WithTimeout(ctx, linkCommandTimeout)
	defer cancel()
	stdout, _, err := p.runCommand(ctx, dir, "", "gh", "repo", "view", "--json", "url", "-q", ".url")
	if err != nil {
		return "", false
	}
	return parseGHRepoURL(stdout)
}

// parseGitHubRemoteURL parses a literal github.com remote into a canonical
// https base URL. SSH aliases fall through to parseSSHRemote.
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

// parseSSHRemote splits an SSH remote into its host and owner/repo, whether it
// uses scp syntax or an ssh:// URL. The host may be an SSH config alias.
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

func parseSSHConfigHostname(out string) (string, bool) {
	for line := range strings.SplitSeq(out, "\n") {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) >= 2 && strings.EqualFold(fields[0], "hostname") {
			return fields[1], true
		}
	}
	return "", false
}

// parseGHRepoURL checks `gh repo view` output for an http(s) URL with an owner
// path, trimming a trailing slash.
func parseGHRepoURL(out string) (string, bool) {
	raw := strings.TrimRight(strings.TrimSpace(out), "/")
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") ||
		u.Host == "" || strings.Trim(u.Path, "/") == "" {
		return "", false
	}
	return raw, true
}
