package cli

import (
	"context"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/gitx"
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

	writef(c.app.Stdout, "%s", change.RenderPRBody(rec, links))
	return nil
}

// recordLayout says where a project keeps changes and ADRs, as project-relative
// slash paths. DecisionsDir stays empty when no decision doc type is configured.
func recordLayout(cfg config.Config, dir string) change.Layout {
	layout := change.Layout{
		ChangesDir: filepath.ToSlash(relative(dir, cfg.ChangesDir(dir))),
	}
	if decisionsDir, ok := cfg.DecisionsDir(dir); ok {
		layout.DecisionsDir = filepath.ToSlash(relative(dir, decisionsDir))
	}
	return layout
}

// resolvePRBodyLinksAt resolves PR body links through links. A nil links value
// or a non-repo dir means no forge URL, so links fall back to repo-relative
// paths unless requireAbsolute asks for none.
func resolvePRBodyLinksAt(
	ctx context.Context,
	links publish.Links,
	dir, remote, rev string,
	paths change.RecordPaths,
	requireAbsolute bool,
) change.PRBodyLinks {
	repo := gitx.New(dir)
	var baseURL string
	var hasGitHub bool
	if links != nil && repo.IsRepo() {
		remoteURL, _ := repo.RemoteURL(remote)
		baseURL, hasGitHub = links.RepoURL(ctx, dir, remoteURL)
	}
	if !hasGitHub && requireAbsolute {
		return change.PRBodyLinks{}
	}
	linkRev := rev
	if linkRev == "" {
		linkRev = "HEAD"
	}

	resolve := func(relPath string) string {
		if relPath == "" {
			return ""
		}
		if hasGitHub {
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
