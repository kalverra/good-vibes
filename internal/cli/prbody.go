package cli

import (
	"context"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/docs"
	"github.com/kalverra/good-vibes/internal/gitx"
	"github.com/kalverra/good-vibes/internal/orchestrate"
	"github.com/kalverra/good-vibes/internal/provenance"
	"github.com/kalverra/good-vibes/internal/publish"
)

func (c *command) prBodyCmd() *cobra.Command {
	var remote string

	cmd := &cobra.Command{
		Use:   "pr-body <slug>",
		Short: "Draft a concise PR body from a change's ADR or active files",
		Long: "Drafts a GitHub-ready Markdown PR body from a closed change's ADR,\n" +
			"falling back to the active change's proposal, closeout, and summary.\n" +
			"Resolves GitHub permalinks when a GitHub remote is configured, and\n" +
			"falls back to repo-relative paths offline.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return c.runPRBody(cmd.Context(), args[0], remote)
		},
	}

	cmd.Flags().StringVar(&remote, "remote", "origin", "git remote to use for GitHub permalinks")
	return cmd
}

func (c *command) runPRBody(ctx context.Context, slug, remote string) error {
	loaded, dir, err := c.load()
	if err != nil {
		return err
	}

	rec, err := change.ReadRecord(change.DirSource(dir), recordLayout(loaded.Config, dir), slug)
	if err != nil {
		return err
	}
	links := resolvePRBodyLinksAt(ctx, c.forgeLinks(loaded.Config.Publish), dir, remote, "", rec.Paths, false)
	trailers, err := prBodyTrailers(change.DirSource(dir), rec, nil)
	if err != nil {
		return err
	}

	writef(c.app.Stdout, "%s", change.RenderPRBody(rec, links, trailers))
	return nil
}

// prBodyTrailers builds the trailer block that closes a PR body. A run owns the
// facts when one exists; a change with no run falls back to its record and the
// proposal front matter.
func prBodyTrailers(src change.FileSource, rec change.Record, run *orchestrate.Run) (provenance.Trailers, error) {
	meta, err := change.ReadProposalMeta(src, rec.Paths.Proposal)
	if err != nil {
		return provenance.Trailers{}, err
	}
	trailers := provenance.Trailers{
		Changes: []string{rec.Slug},
		ADRs:    []string{rec.Paths.ADR},
		Tickets: meta.Tickets,
	}
	if run != nil {
		if run.Slug != "" {
			trailers.Changes = []string{run.Slug}
		}
		if run.ADRPath != "" {
			trailers.ADRs = []string{run.ADRPath}
		}
		if len(run.Tickets) > 0 {
			trailers.Tickets = run.Tickets
		}
	}
	return trailers, nil
}

// recordLayout says where a project keeps changes and ADRs, as project-relative
// slash paths. Decisions has an empty root when no decision doc type is
// configured.
func recordLayout(cfg config.Config, dir string) change.Layout {
	layout := change.Layout{
		ChangesDir: filepath.ToSlash(relative(dir, cfg.ChangesDir(dir))),
	}
	if decisions, ok := docs.DecisionsFor(cfg, dir); ok {
		if rel, err := filepath.Rel(dir, decisions.Root); err == nil {
			decisions.Root = filepath.ToSlash(rel)
			layout.Decisions = decisions
		}
	}
	return layout
}

// forgeBaseURL resolves the web URL that forge links are built on for a
// project, through links and the named git remote. An empty remote means
// "origin", and a nil links or non-repo dir reports no forge URL.
func forgeBaseURL(ctx context.Context, links publish.Links, dir, remote string) (string, bool) {
	if links == nil {
		return "", false
	}
	repo := gitx.New(dir)
	if !repo.IsRepo() {
		return "", false
	}
	if remote == "" {
		remote = "origin"
	}
	remoteURL, _ := repo.RemoteURL(remote)
	return links.RepoURL(ctx, dir, remoteURL)
}

// resolvePRBodyLinksAt resolves PR body links through links. A nil links value
// or a non-repo dir means no forge URL, so links fall back to repo-relative
// paths unless requireAbsolute asks for none. A forge link points at the live
// default branch when that branch holds the file, so later edits keep the link
// current, and at the file's pinned revision otherwise.
func resolvePRBodyLinksAt(
	ctx context.Context,
	links publish.Links,
	dir, remote, rev string,
	paths change.RecordPaths,
	requireAbsolute bool,
) change.PRBodyLinks {
	repo := gitx.New(dir)
	baseURL, hasGitHub := forgeBaseURL(ctx, links, dir, remote)
	if !hasGitHub && requireAbsolute {
		return change.PRBodyLinks{}
	}
	linkRev := rev
	if linkRev == "" {
		linkRev = "HEAD"
	}
	var liveRef string
	if hasGitHub {
		liveRef = resolveLiveRef(repo, remote, requireAbsolute)
	}
	// The URL names a branch on the remote, so test the remote-tracking ref.
	// A local branch of the same name can be stale or absent in a feature
	// checkout, which would hide a merged document or link a missing one.
	trackingRemote := remote
	if trackingRemote == "" {
		trackingRemote = "origin"
	}

	resolve := func(relPath string) string {
		if relPath == "" {
			return ""
		}
		if hasGitHub {
			if liveRef != "" {
				if data, err := repo.ShowAt(trackingRemote+"/"+liveRef, relPath); err == nil && data != nil {
					return links.Permalink(baseURL, liveRef, relPath)
				}
			}
			sha, ok, err := repo.LastCommitWithPath(linkRev, relPath)
			if err == nil && ok {
				return links.Permalink(baseURL, sha, relPath)
			}
			return ""
		}
		if rev != "" {
			data, err := repo.ShowAt(rev, relPath)
			if err == nil && data != nil {
				return relPath
			}
			return ""
		}
		if info, err := os.Stat(filepath.Join(dir, filepath.FromSlash(relPath))); err == nil && !info.IsDir() {
			return relPath
		}
		return ""
	}

	return change.PRBodyLinks{
		Proposal: resolve(paths.Proposal),
		Design:   resolve(paths.Design),
		ADR:      resolve(paths.ADR),
	}
}

// resolveLiveRef returns the branch that holds the newest readable copy of a
// document. pr-body may only use the locally cached default branch, so it stays
// offline. Publish may also ask the remote, since it already needs the network
// to push and open the pull request.
func resolveLiveRef(repo *gitx.Repo, remote string, allowRemote bool) string {
	if branch, ok, err := repo.LocalDefaultBranch(remote); err == nil && ok {
		return branch
	}
	if !allowRemote {
		return ""
	}
	branch, err := repo.DefaultBranch(remote)
	if err != nil {
		return ""
	}
	return branch
}
