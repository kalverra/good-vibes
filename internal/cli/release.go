package cli

import (
	"fmt"
	"path"
	"strings"

	"github.com/spf13/cobra"

	"github.com/kalverra/good-vibes/internal/docs"
	"github.com/kalverra/good-vibes/internal/gitx"
)

func (c *command) releaseCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "release",
		Short: "Build release artifacts",
		Long: "Builds the text a release publishes. `release notes` reads the ADRs at a\n" +
			"revision and lists the ones that were not present at the previous tag.",
		Example: `good-vibes release notes
good-vibes release notes --to v0.4.0`,
	}
	cmd.AddCommand(c.releaseNotesCmd())
	return cmd
}

func (c *command) releaseNotesCmd() *cobra.Command {
	var from, to string
	cmd := &cobra.Command{
		Use:   "notes [--from <ref>] [--to <ref>]",
		Short: "Print release notes from the ADRs closed in a range",
		Long: "Prints Markdown for a release body: a Breaking changes section, then one\n" +
			"section per area, with each ADR's title, summary, and link. A release holds\n" +
			"the ADRs present at --to whose slug was absent at --from, so moving a file\n" +
			"does not make it new. --to defaults to HEAD and --from to the nearest tag\n" +
			"reachable from its first parent. With no earlier tag, every ADR at --to is\n" +
			"listed. Links point at the tag when --to names one, else at the commit, and\n" +
			"fall back to repo-relative paths when no forge URL resolves. Parse warnings\n" +
			"print on stderr, and an empty range prints one line.",
		Example: `good-vibes release notes
good-vibes release notes --to v0.4.0
good-vibes release notes --from v0.3.0 --to v0.4.0
good-vibes release notes --to HEAD > notes.md`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return c.runReleaseNotes(cmd, from, to)
		},
	}
	cmd.Flags().StringVar(&from, "from", "", "start after this ref (default: the tag before --to)")
	cmd.Flags().StringVar(&to, "to", "", "end at this ref (default: HEAD)")
	return cmd
}

// runReleaseNotes reads the ADR paths at both revisions and prints the notes
// for the slugs that are new at to.
func (c *command) runReleaseNotes(cmd *cobra.Command, from, to string) error {
	loaded, dir, err := c.load()
	if err != nil {
		return err
	}
	decisions, ok := docs.DecisionsFor(loaded.Config, dir)
	if !ok {
		return docs.ErrNoDecisionType
	}
	repo := gitx.New(dir)
	if !repo.IsRepo() {
		return fmt.Errorf("not a git repository: %s", dir)
	}
	toRef := strings.TrimSpace(to)
	if toRef == "" {
		toRef = "HEAD"
	}
	toSHA, ok, err := repo.RefHash(toRef)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("unknown ref %q", toRef)
	}

	fromRef := strings.TrimSpace(from)
	if fromRef == "" {
		tag, ok, err := repo.PreviousTag(toRef)
		if err != nil {
			return err
		}
		if ok {
			fromRef = tag
		}
	}
	fromSlugs := map[string]bool{}
	if fromRef != "" {
		fromSHA, ok, err := repo.RefHash(fromRef)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("unknown ref %q", fromRef)
		}
		fromRel := decisionsRel(dir, decisions.Root)
		paths, err := repo.FilesAt(fromSHA).List(fromRel)
		if err != nil {
			return err
		}
		for _, rel := range paths {
			if slug := adrSlugOf(rel); slug != "" {
				fromSlugs[slug] = true
			}
		}
	}

	toRel := decisionsRel(dir, decisions.Root)
	files, err := repo.FilesAt(toSHA).ReadFiles(toRel)
	if err != nil {
		return err
	}
	notes := docs.PlanRelease(fromSlugs, files, loaded.Config.Docs.AreaNames())
	for _, warning := range notes.Warnings {
		writef(c.app.Stderr, "warning: %s\n", warning)
	}

	links := c.forgeLinks(loaded.Config.Publish)
	linkRev := toSHA
	if tag := tagAt(repo, toRef, toSHA); tag != "" {
		linkRev = tag
	}
	var baseURL string
	var hasForge bool
	if links != nil {
		remote := loaded.Config.Publish.Remote
		if remote == "" {
			remote = "origin"
		}
		remoteURL, _ := repo.RemoteURL(remote)
		baseURL, hasForge = links.RepoURL(cmd.Context(), dir, remoteURL)
	}
	link := func(rel string) string {
		if hasForge {
			return links.Permalink(baseURL, linkRev, rel)
		}
		return rel
	}
	writef(c.app.Stdout, "%s", notes.Markdown(link))
	return nil
}

// decisionsRel returns the decisions folder as a project-relative slash path.
func decisionsRel(dir, decisionsRoot string) string {
	rel := relSlash(dir, decisionsRoot)
	if rel == "." {
		return ""
	}
	return rel
}

// adrSlugOf returns a Markdown path's slug, or "" when the file is not
// Markdown.
func adrSlugOf(rel string) string {
	if !strings.HasSuffix(strings.ToLower(rel), ".md") {
		return ""
	}
	return strings.TrimSuffix(path.Base(rel), ".md")
}

// tagAt returns ref when it names a tag at sha, so release links can pin to a
// readable tag name instead of a raw commit.
func tagAt(repo *gitx.Repo, ref, sha string) string {
	if ref == "" || ref == "HEAD" {
		return ""
	}
	hash, ok, err := repo.RefHash("refs/tags/" + ref)
	if err != nil || !ok || hash != sha {
		return ""
	}
	return ref
}
