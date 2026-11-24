package cli

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/gitx"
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
		RunE: func(_ *cobra.Command, args []string) error {
			return c.runPRBody(args[0], remote)
		},
	}

	cmd.Flags().StringVar(&remote, "remote", "origin", "git remote to use for GitHub permalinks")
	return cmd
}

func (c *command) runPRBody(slug, remote string) error {
	loaded, dir, err := c.load()
	if err != nil {
		return err
	}

	rec, err := change.ReadRecord(change.DirSource(dir), recordLayout(loaded.Config, dir), slug)
	if err != nil {
		return err
	}
	links := resolvePRBodyLinks(dir, remote, rec.Paths)

	body, err := change.RenderPRBody(rec, links)
	if err != nil {
		return err
	}
	writef(c.app.Stdout, "%s", body)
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

const ghRepoViewTimeout = 5 * time.Second

type prLinkOptions struct {
	requireAbsolute bool
	ghRepoURL       func(dir string) (string, bool)
}

func resolvePRBodyLinks(dir, remote string, paths change.RecordPaths) change.PRBodyLinks {
	return resolvePRBodyLinksAt(dir, remote, "", paths, prLinkOptions{})
}

func resolvePRBodyLinksAt(
	dir, remote, rev string,
	paths change.RecordPaths,
	opts prLinkOptions,
) change.PRBodyLinks {
	repo := gitx.New(dir)
	baseURL, hasGitHub := repo.GitHubBaseURL(remote)
	if !hasGitHub {
		ghLookup := opts.ghRepoURL
		if ghLookup == nil && repo.IsRepo() {
			ghLookup = ghRepoViewURL
		}
		if ghLookup != nil {
			baseURL, hasGitHub = ghLookup(dir)
		}
	}
	if !hasGitHub && opts.requireAbsolute {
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
				return fmt.Sprintf("%s/blob/%s/%s", baseURL, sha, relPath)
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

func ghRepoViewURL(dir string) (string, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), ghRepoViewTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "gh", "repo", "view", "--json", "url", "-q", ".url")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return "", false
	}
	raw := strings.TrimRight(strings.TrimSpace(string(out)), "/")
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || strings.Trim(u.Path, "/") == "" {
		return "", false
	}
	return raw, true
}
