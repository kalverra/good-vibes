package cli

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path"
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
	if err := change.ValidateSlug(slug); err != nil {
		return err
	}

	in, links, err := loadPRBodySource(loaded.Config, dir, slug)
	if err != nil {
		return err
	}
	in.Links = resolvePRBodyLinks(dir, remote, links)

	body, err := change.RenderPRBody(in)
	if err != nil {
		return err
	}
	writef(c.app.Stdout, "%s", body)
	return nil
}

type prBodyLinkPaths struct {
	proposal string
	design   string
	adr      string
}

func loadPRBodySource(cfg config.Config, dir, slug string) (change.PRBodyInput, prBodyLinkPaths, error) {
	return loadPRBodySourceAt(cfg, dir, "", slug)
}

func loadPRBodySourceAt(cfg config.Config, dir, rev, slug string) (change.PRBodyInput, prBodyLinkPaths, error) {
	in := change.PRBodyInput{Slug: slug}

	var repo *gitx.Repo
	if rev != "" {
		repo = gitx.New(dir)
	}

	changesRel := filepath.ToSlash(relative(dir, cfg.ChangesDir(dir)))
	links := prBodyLinkPaths{
		proposal: path.Join(changesRel, slug, "proposal.md"),
		design:   path.Join(changesRel, slug, "design.md"),
	}

	if decisionsDir, ok := cfg.DecisionsDir(dir); ok {
		decisionsRel := filepath.ToSlash(relative(dir, decisionsDir))
		links.adr = path.Join(decisionsRel, change.ADRFile(slug))

		adrPath := change.ADRPath(decisionsDir, slug)
		content, ok, err := readPRFileAt(repo, rev, adrPath, links.adr)
		if err != nil {
			return change.PRBodyInput{}, prBodyLinkPaths{}, fmt.Errorf("read ADR %s: %w", adrPath, err)
		}
		if ok {
			in.ADRBody = content
		}
	}

	if in.ADRBody == "" {
		changeDir := filepath.Join(cfg.ChangesDir(dir), slug)
		proposalPath := filepath.Join(changeDir, "proposal.md")
		content, ok, err := readPRFileAt(repo, rev, proposalPath, links.proposal)
		if err != nil {
			return change.PRBodyInput{}, prBodyLinkPaths{}, fmt.Errorf("read proposal %s: %w", proposalPath, err)
		}
		if !ok {
			return change.PRBodyInput{}, prBodyLinkPaths{}, fmt.Errorf("no ADR or active change found for %q", slug)
		}
		in.Proposal = content

		in.Closeout, _, err = readPRFileAt(
			repo,
			rev,
			filepath.Join(changeDir, "closeout.md"),
			path.Join(changesRel, slug, "closeout.md"),
		)
		if err != nil {
			return change.PRBodyInput{}, prBodyLinkPaths{}, err
		}
		in.Summary, _, err = readPRFileAt(
			repo,
			rev,
			filepath.Join(changeDir, "summary.md"),
			path.Join(changesRel, slug, "summary.md"),
		)
		if err != nil {
			return change.PRBodyInput{}, prBodyLinkPaths{}, err
		}
	}

	return in, links, nil
}

func readPRFileAt(repo *gitx.Repo, rev, diskPath, relPath string) (string, bool, error) {
	if rev == "" {
		return readPRFile(diskPath)
	}
	data, err := repo.ShowAt(rev, relPath)
	if err != nil {
		return "", false, err
	}
	if data == nil {
		return "", false, nil
	}
	return string(data), true, nil
}

func readPRFile(p string) (string, bool, error) {
	//nolint:gosec // p is built from a validated slug inside the configured project directory.
	data, err := os.ReadFile(p)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", false, nil
		}
		return "", false, fmt.Errorf("read %s: %w", p, err)
	}
	return string(data), true, nil
}

const ghRepoViewTimeout = 5 * time.Second

type prLinkOptions struct {
	requireAbsolute bool
	ghRepoURL       func(dir string) (string, bool)
}

func resolvePRBodyLinks(dir, remote string, paths prBodyLinkPaths) change.PRBodyLinks {
	return resolvePRBodyLinksAt(dir, remote, "", paths, prLinkOptions{})
}

func resolvePRBodyLinksAt(
	dir, remote, rev string,
	paths prBodyLinkPaths,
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
		Proposal: resolve(paths.proposal),
		Design:   resolve(paths.design),
		ADR:      resolve(paths.adr),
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
