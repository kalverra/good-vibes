// Package publish pushes finished change branches safely and opens, updates,
// and stacks pull requests through a forge Provider.
package publish

import (
	"context"
	"errors"
)

// ErrStacksUnsupported reports that stack linking is unavailable on the
// target repository or CLI (for example, gh stack is missing or disabled).
var ErrStacksUnsupported = errors.New("stack linking is not supported on this repository")

// PR describes a pull request returned by a Provider.
type PR struct {
	Number int
	URL    string
	Head   string
	Base   string
	Draft  bool
	State  string // "OPEN", "MERGED", "CLOSED"
}

// PRRequest supplies the fields to create or update a pull request.
type PRRequest struct {
	Head  string
	Base  string
	Title string
	Body  string
	Draft bool
}

// Links answers read-only questions about where a repo lives on the forge.
type Links interface {
	// RepoURL returns the repo's web base URL (https://github.com/owner/repo).
	// remoteURL is the git remote's configured URL, or "" when the remote is
	// missing. ok is false when no source resolves a URL.
	RepoURL(ctx context.Context, dir, remoteURL string) (base string, ok bool)
	// Permalink returns the web URL of relPath at commit sha under base.
	Permalink(base, sha, relPath string) string
}

// SquashSettings describes how a forge turns a squash merge into one commit.
type SquashSettings struct {
	AllowSquash bool
	// Title and Message are the forge's squash commit title and message modes.
	// GitHub spells them PR_TITLE and PR_BODY.
	Title   string
	Message string
}

// SquashFixCommand leaves a squash merge with the pull request title and body,
// so the commit keeps the provenance block at the end of that body.
const SquashFixCommand = "gh api -X PATCH repos/{owner}/{repo} " +
	"-f squash_merge_commit_title=PR_TITLE -f squash_merge_commit_message=PR_BODY"

// SquashWarning returns the warning to print when a forge allows squash merges
// that would drop the pull request body, or "" when the settings keep it.
func SquashWarning(s SquashSettings) string {
	if !s.AllowSquash {
		return ""
	}
	if s.Title == "PR_TITLE" && s.Message == "PR_BODY" {
		return ""
	}
	return "squash merges will not use the pull request title and body and can drop the change record; " +
		"keep it with: " + SquashFixCommand
}

// Provider creates, updates, and links pull requests on a remote forge.
type Provider interface {
	Links
	Name() string
	EnsureReady(ctx context.Context, dir string) error
	FindPR(ctx context.Context, dir, head string) (*PR, error)
	CreatePR(ctx context.Context, dir string, req PRRequest) (*PR, error)
	// UpdatePR brings current in line with req. Implementations skip a field
	// when the request would not change it, since some forges reject no-op
	// updates such as sending an unchanged base for a stacked pull request.
	UpdatePR(ctx context.Context, dir string, current PR, req PRRequest) (*PR, error)
	LinkStack(ctx context.Context, dir, base string, prs []PR) error
	// SquashSettings reports the forge's squash merge settings. ok is false
	// when the forge or caller cannot answer; a read error is not fatal.
	SquashSettings(ctx context.Context, dir string) (settings SquashSettings, ok bool, err error)
}

// GitRepo is the subset of gitx.Repo needed by publish.
type GitRepo interface {
	RefHash(ref string) (string, bool, error)
	RemoteBranchSHA(remote, branch string) (string, bool, error)
	LocalDefaultBranch(remote string) (string, bool, error)
	DefaultBranch(remote string) (string, error)
	IsAncestor(commit, other string) (bool, error)
	PushBranch(remote, branch, leaseSHA string) error
}
