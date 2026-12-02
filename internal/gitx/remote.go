package gitx

import (
	"errors"
	"fmt"
	"strings"
)

// RemoteURL returns the configured URL for remote, defaulting to "origin". It
// returns "", false outside a git repository, when the remote is missing, or
// when the remote has no URL.
func (r *Repo) RemoteURL(remote string) (string, bool) {
	if remote == "" {
		remote = "origin"
	}
	out, ok, err := r.runOptional("remote", "get-url", remote)
	if err != nil || !ok {
		return "", false
	}
	url := strings.TrimSpace(string(out))
	if url == "" {
		return "", false
	}
	return url, true
}

// Fetch updates the remote-tracking ref for branch on remote and returns its
// full ref, for example "refs/remotes/origin/main". It fetches only that branch,
// so a large remote stays cheap.
func (r *Repo) Fetch(remote, branch string) (string, error) {
	if remote == "" {
		remote = "origin"
	}
	if strings.TrimSpace(branch) == "" {
		return "", errors.New("fetch needs a branch")
	}
	ref := "refs/remotes/" + remote + "/" + branch
	refspec := "+refs/heads/" + branch + ":" + ref
	if _, err := r.run("fetch", "--quiet", remote, refspec); err != nil {
		return "", fmt.Errorf("fetch %s/%s: %w", remote, branch, err)
	}
	return ref, nil
}

// FetchRef fetches ref from remote into FETCH_HEAD and returns the fetched
// commit. It writes no local ref, so following a pull request head once does
// not leave a branch or remote-tracking ref behind.
func (r *Repo) FetchRef(remote, ref string) (string, error) {
	if remote == "" {
		remote = "origin"
	}
	if strings.TrimSpace(ref) == "" {
		return "", errors.New("fetch needs a ref")
	}
	if _, err := r.run("fetch", "--quiet", "--no-tags", remote, ref); err != nil {
		return "", fmt.Errorf("fetch %s %s: %w", remote, ref, err)
	}
	out, err := r.run("rev-parse", "--verify", "FETCH_HEAD^{commit}")
	if err != nil {
		return "", fmt.Errorf("read FETCH_HEAD after fetching %s: %w", ref, err)
	}
	commit := strings.TrimSpace(string(out))
	if commit == "" {
		return "", fmt.Errorf("read FETCH_HEAD after fetching %s: empty commit", ref)
	}
	return commit, nil
}

// RemoteBranchSHA returns the commit SHA of branch on remote, reporting false
// when the branch does not exist on the remote.
func (r *Repo) RemoteBranchSHA(remote, branch string) (string, bool, error) {
	if remote == "" {
		remote = "origin"
	}
	if branch == "" {
		return "", false, errors.New("branch is required")
	}
	ref := "refs/heads/" + branch
	out, err := r.run("ls-remote", "--heads", remote, ref)
	if err != nil {
		return "", false, err
	}
	for line := range strings.SplitSeq(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		sha, gotRef, ok := strings.Cut(line, "\t")
		if ok && gotRef == ref && sha != "" {
			return sha, true, nil
		}
	}
	return "", false, nil
}

// LocalDefaultBranch returns the locally cached default branch for remote from
// refs/remotes/<remote>/HEAD without making a network request.
func (r *Repo) LocalDefaultBranch(remote string) (string, bool, error) {
	if remote == "" {
		remote = "origin"
	}
	out, ok, err := r.runOptional("symbolic-ref", "--short", "refs/remotes/"+remote+"/HEAD")
	if err != nil {
		return "", false, err
	}
	if !ok {
		return "", false, nil
	}
	branch := strings.TrimPrefix(strings.TrimSpace(string(out)), remote+"/")
	if branch == "" {
		return "", false, nil
	}
	return branch, true, nil
}

// DefaultBranch returns the default branch name for remote, checking the
// local remote HEAD symref, then querying the remote HEAD symref, and falling
// back to "main" when unset.
func (r *Repo) DefaultBranch(remote string) (string, error) {
	if remote == "" {
		remote = "origin"
	}
	if branch, ok, err := r.LocalDefaultBranch(remote); err != nil {
		return "", err
	} else if ok {
		return branch, nil
	}

	if out, ok, err := r.runOptional("ls-remote", "--symref", remote, "HEAD"); err != nil {
		return "", err
	} else if ok {
		for line := range strings.SplitSeq(string(out), "\n") {
			line = strings.TrimSpace(line)
			if !strings.HasPrefix(line, "ref:") {
				continue
			}
			fields := strings.Fields(line)
			if len(fields) >= 3 && fields[2] == "HEAD" {
				if branch, ok := strings.CutPrefix(fields[1], "refs/heads/"); ok && branch != "" {
					return branch, nil
				}
			}
		}
	}

	return "main", nil
}

// UpstreamOf returns the remote-tracking branch that the given local branch
// pushes to, for example "origin/main". It reports false when the branch has no
// upstream.
func (r *Repo) UpstreamOf(branch string) (string, bool, error) {
	if branch == "" {
		return "", false, errors.New("branch is required")
	}
	out, ok, err := r.runOptional("rev-parse", "--abbrev-ref", "--symbolic-full-name", branch+"@{upstream}")
	if err != nil || !ok {
		return "", false, err
	}
	upstream := strings.TrimSpace(string(out))
	if upstream == "" {
		return "", false, nil
	}
	return upstream, true, nil
}

// PushBranch pushes branch to remote with upstream tracking. When leaseSHA is
// non-empty, it uses --force-with-lease to refuse overwriting a remote tip that
// moved past leaseSHA.
func (r *Repo) PushBranch(remote, branch, leaseSHA string) error {
	if remote == "" {
		remote = "origin"
	}
	if branch == "" {
		return errors.New("branch is required")
	}
	refspec := fmt.Sprintf("refs/heads/%s:refs/heads/%s", branch, branch)
	if leaseSHA == "" {
		_, err := r.run("push", "-u", remote, refspec)
		return err
	}
	lease := fmt.Sprintf("--force-with-lease=refs/heads/%s:%s", branch, leaseSHA)
	_, err := r.run("push", lease, "-u", remote, refspec)
	return err
}
