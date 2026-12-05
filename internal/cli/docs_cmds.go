package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/docs"
	"github.com/kalverra/good-vibes/internal/docs/generated"
	"github.com/kalverra/good-vibes/internal/gitx"
	"github.com/kalverra/good-vibes/internal/templates"
)

func (c *command) docsCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "docs",
		Short: "Work with living docs",
		Example: `good-vibes docs adopt --dry-run
good-vibes docs list
good-vibes docs get config#keys
good-vibes docs lint --all
good-vibes docs names
good-vibes docs fences
good-vibes docs coverage
good-vibes docs dates --check
good-vibes docs generate --check`,
	}
	cmd.AddCommand(
		c.docsAdoptCmd(),
		c.docsListCmd(),
		c.docsGetCmd(),
		c.docsAreaCmd(),
		c.docsDatesCmd(),
		c.docsForCmd(),
		c.docsWhyCmd(),
		c.docsImpactCmd(),
		c.docsLintCmd(),
		c.docsIndexCmd(),
		c.docsGenerateCmd(),
		c.docsNamesCmd(),
		c.docsFencesCmd(),
		c.docsCoverageCmd(),
		c.docsTemplateCmd(),
	)
	return cmd
}

// docsTree loads config and builds the docs tree for the project.
func (c *command) docsTree() (*docs.Tree, config.Loaded, string, error) {
	loaded, dir, err := c.load()
	if err != nil {
		return nil, config.Loaded{}, "", err
	}
	return docs.NewTree(dir, loaded.Config.Docs), loaded, dir, nil
}

func (c *command) docsAdoptCmd() *cobra.Command {
	var dryRun bool
	cmd := &cobra.Command{
		Use:   "adopt [path...]",
		Short: "Add front matter to docs that have none",
		Long: "Writes front matter into every doc under the docs root that has none. A\n" +
			"path limits the work to those files and folders. It never moves a file,\n" +
			"never touches a doc that already has front matter, and skips high-level\n" +
			"docs. The guesses are a review aid: the id comes from the file stem, the\n" +
			"title from the first heading, the type from the folder, a keyword, or\n" +
			"guide, and the summary from the first prose sentence. With --dry-run it\n" +
			"prints the plan and writes nothing.",
		Example: `good-vibes docs adopt --dry-run
good-vibes docs adopt
good-vibes docs adopt docs/runbooks`,
		RunE: func(_ *cobra.Command, args []string) error {
			tree, loaded, dir, err := c.docsTree()
			if err != nil {
				return err
			}
			scan, err := tree.Scan()
			if err != nil {
				return err
			}
			paths, err := resolveProjectPaths(dir, args)
			if err != nil {
				return err
			}
			adopted, err := scan.Adopt(loaded.Config.Docs, paths, !dryRun)
			if err != nil {
				return err
			}
			if len(adopted) == 0 {
				writef(c.app.Stdout, "nothing to adopt\n")
				return nil
			}
			verb := "adopted"
			if dryRun {
				verb = "would adopt"
			}
			for _, entry := range adopted {
				writef(c.app.Stdout,
					"%s %s: id %s, title %s, type: %s (%s), summary: %s\n",
					verb, entry.Rel, entry.ID, entry.Title, entry.Type, entry.TypeReason, entry.Summary,
				)
			}
			writef(c.app.Stdout, "Next: review types and summaries, then good-vibes docs index\n")
			return nil
		},
	}
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "print the plan without writing")
	return cmd
}

func (c *command) docsListCmd() *cobra.Command {
	var typeName string
	var tag string
	var area string
	var since string
	var ticket string
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List docs with id, path, and summary",
		Example: `good-vibes docs list
good-vibes docs list --type runbook
good-vibes docs list --tag cli
good-vibes docs list --area herdr
good-vibes docs list --since 2026-01-01
good-vibes docs list --ticket PLAT-123`,
		Args: cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			sinceDate, err := parseSince(since)
			if err != nil {
				return err
			}
			tree, _, _, err := c.docsTree()
			if err != nil {
				return err
			}
			scan, err := tree.Scan()
			if err != nil {
				return err
			}
			for _, broken := range scan.Broken {
				writef(c.app.Stderr, "warning: %s: %v\n", broken.Rel, broken.Err)
			}
			listed := scan.List(docs.ListFilter{
				Type:   typeName,
				Tag:    tag,
				Area:   area,
				Ticket: ticket,
				Since:  sinceDate,
			})
			if len(listed) == 0 {
				writef(c.app.Stdout, "no docs\n")
				return nil
			}
			w := tabwriter.NewWriter(c.app.Stdout, 0, 0, 2, ' ', 0)
			writef(w, "ID\tPATH\tSUMMARY\n")
			for _, doc := range listed {
				writef(w, "%s\t%s\t%s\n", doc.Meta.ID, doc.Rel, doc.Meta.Summary)
			}
			return w.Flush()
		},
	}
	cmd.Flags().StringVar(&typeName, "type", "", "only docs of this type")
	cmd.Flags().StringVar(&tag, "tag", "", "only docs with this tag")
	cmd.Flags().StringVar(&area, "area", "", "only docs in this area")
	cmd.Flags().StringVar(&since, "since", "", "only docs closed on or after this YYYY-MM-DD date")
	cmd.Flags().StringVar(&ticket, "ticket", "", "only docs whose tickets hold this key (system prefix optional)")
	return cmd
}

// parseSince parses the --since date. An empty value returns the zero time.
func parseSince(value string) (time.Time, error) {
	if strings.TrimSpace(value) == "" {
		return time.Time{}, nil
	}
	date, err := docs.ParseDate(value)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid --since %q: use YYYY-MM-DD", value)
	}
	return date, nil
}

func (c *command) docsAreaCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "area",
		Short: "Show ADR areas or move ADRs between them",
		Long: "Prints one row per declared area with its live and replaced ADR counts,\n" +
			"flagging an area whose live count passes docs.lint.area_max_live, then\n" +
			"the ADRs with no area and any area an ADR names that docs.areas does\n" +
			"not declare. The subcommands move ADRs: set names the ids to move,\n" +
			"rename moves every ADR in one area, and sync files every ADR under its\n" +
			"area folder and rewrites relative links to follow it. Use sync after a\n" +
			"hand move or a config change, and to migrate a flat folder.",
		Example: `good-vibes docs area
good-vibes docs area --json
good-vibes docs area set herdr adr-panel adr-layout
good-vibes docs area rename old-name herdr
good-vibes docs area sync
good-vibes docs area sync --dry-run`,
		Args: cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			tree, _, _, err := c.docsTree()
			if err != nil {
				return err
			}
			scan, err := tree.Scan()
			if err != nil {
				return err
			}
			status := scan.AreaStatus()
			if asJSON {
				enc := json.NewEncoder(c.app.Stdout)
				enc.SetIndent("", "  ")
				return enc.Encode(status)
			}
			return writeAreaStatus(c.app.Stdout, status)
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "output status as JSON")
	cmd.AddCommand(c.docsAreaSetCmd(), c.docsAreaRenameCmd(), c.docsAreaSyncCmd())
	return cmd
}

// writeAreaStatus prints the declared area counts, then the unsorted and
// undeclared ids, one section at a time.
func writeAreaStatus(w io.Writer, status docs.AreaStatus) error {
	if len(status.Areas) == 0 {
		writef(w, "no areas declared\n")
	} else {
		tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
		writef(tw, "AREA\tLIVE\tREPLACED\tOVER\n")
		for _, area := range status.Areas {
			over := "-"
			if area.OverCap {
				over = "over"
			}
			writef(tw, "%s\t%d\t%d\t%s\n", area.Name, area.Live, area.Replaced, over)
		}
		if err := tw.Flush(); err != nil {
			return err
		}
	}
	if len(status.Unsorted) > 0 {
		writef(w, "\nUnsorted\n")
		for _, id := range status.Unsorted {
			writef(w, "- %s\n", id)
		}
	}
	for _, area := range status.Undeclared {
		writef(w, "\nUndeclared %s\n", area.Name)
		for _, id := range area.IDs {
			writef(w, "- %s\n", id)
		}
	}
	return nil
}

func (c *command) docsAreaSetCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "set <area> <adr-id>...",
		Short: "Move ADRs into a declared area",
		Long: "Rewrites the area line on each ADR, moves it into that area's folder, and\n" +
			"fixes relative links. The area must be declared and every id must resolve\n" +
			"to a decision doc; a bad area or id writes nothing.",
		Example: `good-vibes docs area set herdr adr-panel adr-layout`,
		Args:    cobra.MinimumNArgs(2),
		RunE: func(_ *cobra.Command, args []string) error {
			tree, loaded, dir, err := c.docsTree()
			if err != nil {
				return err
			}
			scan, err := tree.Scan()
			if err != nil {
				return err
			}
			written, err := scan.SetArea(args[0], args[1:])
			if err != nil {
				return err
			}
			writeAreaUpdates(c.app.Stdout, written)
			return relocateAreaWrites(c.app.Stdout, dir, loaded, scan, written)
		},
	}
}

func (c *command) docsAreaRenameCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "rename <old> <new>",
		Short: "Move every ADR from one area to another",
		Long: "Rewrites every ADR whose area is old, moves it into the new area's folder,\n" +
			"and fixes relative links. The new area must be declared, so declare it\n" +
			"first; renaming onto an already used area merges the two. To move only\n" +
			"some ADRs, use set with their ids.",
		Example: `good-vibes docs area rename old-name herdr`,
		Args:    cobra.ExactArgs(2),
		RunE: func(_ *cobra.Command, args []string) error {
			tree, loaded, dir, err := c.docsTree()
			if err != nil {
				return err
			}
			scan, err := tree.Scan()
			if err != nil {
				return err
			}
			written, err := scan.RenameArea(args[0], args[1])
			if err != nil {
				return err
			}
			writeAreaUpdates(c.app.Stdout, written)
			return relocateAreaWrites(c.app.Stdout, dir, loaded, scan, written)
		},
	}
}

// docsAreaSyncCmd files every ADR under its area folder, rewrites relative
// links so they follow the file, and regenerates the maps.
func (c *command) docsAreaSyncCmd() *cobra.Command {
	var dryRun bool
	cmd := &cobra.Command{
		Use:   "sync",
		Short: "File every ADR under its area folder and fix links",
		Long: "Moves each ADR to the path its area and replaces fields call for,\n" +
			"including unsorted and replaced folders, then rewrites relative links in\n" +
			"the docs tree, changes folder, and root-level docs. It is the migration\n" +
			"from a flat decisions folder and the repair after a hand move. With\n" +
			"--dry-run it prints the moves and writes nothing.",
		Example: `good-vibes docs area sync
good-vibes docs area sync --dry-run`,
		Args: cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			tree, loaded, dir, err := c.docsTree()
			if err != nil {
				return err
			}
			scan, err := tree.Scan()
			if err != nil {
				return err
			}
			decisions, ok := docs.DecisionsFor(loaded.Config, dir)
			if !ok {
				return docs.ErrNoDecisionType
			}
			moves := scan.PlanMoves(decisions, nil)
			if dryRun {
				for _, move := range moves {
					writef(c.app.Stdout, "would move %s -> %s\n", move.From, move.To)
				}
				writef(c.app.Stdout, "would move %d\n", len(moves))
				return nil
			}
			if len(moves) == 0 {
				writef(c.app.Stdout, "nothing to move\n")
				return nil
			}
			sources, err := relocateSources(dir, loaded, scan)
			if err != nil {
				return err
			}
			changed, err := docs.Relocate(dir, sources, moves)
			if err != nil {
				return err
			}
			for _, move := range moves {
				writef(c.app.Stdout, "moved %s -> %s\n", move.From, move.To)
			}
			rewritten := writeRelocatedUpdates(c.app.Stdout, dir, moves, changed)
			written, err := tree.WriteIndex(gitx.New(dir).ProjectName(), loaded.Config.Docs.Nav)
			if err != nil {
				return err
			}
			for _, path := range written {
				writef(c.app.Stdout, "wrote %s\n", path)
			}
			writef(c.app.Stdout, "moved %d, rewrote %d files\n", len(moves), rewritten)
			return nil
		},
	}
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "print the moves without writing")
	return cmd
}

// relocateSources lists the files whose links can point at a moved ADR: every
// docs file, every Markdown file under the changes folder, and the root-level
// Markdown files.
func relocateSources(dir string, loaded config.Loaded, scan docs.Scan) ([]string, error) {
	return scan.RelocateSources(loaded.Config.ChangesDir(dir))
}

// relocateAreaWrites moves the ADRs an area command rewrote into the folders
// their new area and replaced state call for, then fixes links and regenerates
// the maps. It rescans so it sees the area line the command just wrote.
func relocateAreaWrites(
	w io.Writer,
	dir string,
	loaded config.Loaded,
	scan docs.Scan,
	written []string,
) error {
	if len(written) == 0 {
		return nil
	}
	changed := make(map[string]bool, len(written))
	for _, rel := range written {
		changed[rel] = true
	}
	ids := make([]string, 0, len(written))
	for _, doc := range scan.Docs {
		if changed[doc.Rel] {
			ids = append(ids, doc.Meta.ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	decisions, ok := docs.DecisionsFor(loaded.Config, dir)
	if !ok {
		return docs.ErrNoDecisionType
	}
	tree := docs.NewTree(dir, loaded.Config.Docs)
	fresh, err := tree.Scan()
	if err != nil {
		return err
	}
	moves := fresh.PlanMoves(decisions, ids)
	if len(moves) == 0 {
		return nil
	}
	sources, err := relocateSources(dir, loaded, fresh)
	if err != nil {
		return err
	}
	moved, err := docs.Relocate(dir, sources, moves)
	if err != nil {
		return err
	}
	for _, move := range moves {
		writef(w, "moved %s -> %s\n", move.From, move.To)
	}
	writeRelocatedUpdates(w, dir, moves, moved)
	if !maintainsMaps(tree, loaded.Config.Docs.Nav) {
		return nil
	}
	writtenMaps, err := tree.WriteIndex(gitx.New(dir).ProjectName(), loaded.Config.Docs.Nav)
	if err != nil {
		return err
	}
	for _, rel := range writtenMaps {
		writef(w, "wrote %s\n", rel)
	}
	return nil
}

// maintainsMaps reports whether the repo already keeps generated docs maps, so
// a move refreshes them without creating an index a project never asked for.
func maintainsMaps(tree *docs.Tree, nav string) bool {
	return tree.KeepsIndex(nav)
}

// writeRelocatedUpdates prints the files Link rewrite touched, leaving out the
// moved ADRs, and returns their count.
func writeRelocatedUpdates(w io.Writer, dir string, moves []docs.Move, changed []string) int {
	moved := make(map[string]bool, 2*len(moves))
	for _, move := range moves {
		moved[move.From] = true
		moved[move.To] = true
	}
	count := 0
	for _, rel := range changed {
		if moved[rel] {
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(rel))); err != nil {
			continue
		}
		writef(w, "updated %s\n", rel)
		count++
	}
	return count
}

// writeAreaUpdates lists the docs an area command rewrote, or says nothing
// changed so a second run is visible as a no-op.
func writeAreaUpdates(w io.Writer, written []string) {
	if len(written) == 0 {
		writef(w, "no changes\n")
		return
	}
	for _, rel := range written {
		writef(w, "updated %s\n", rel)
	}
}

func (c *command) docsDatesCmd() *cobra.Command {
	var check bool
	cmd := &cobra.Command{
		Use:   "dates",
		Short: "Write a closed date on every ADR that has none",
		Long: "Fills the closed field of every decision doc with the author date of the\n" +
			"commit that first added the file, following renames. An ADR that already\n" +
			"has a date keeps it, and one with no git history is reported as skipped.\n" +
			"With --check it reports the dates it would write and exits 1 without\n" +
			"writing anything.",
		Example: `good-vibes docs dates
good-vibes docs dates --check`,
		Args: cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			tree, _, dir, err := c.docsTree()
			if err != nil {
				return err
			}
			scan, err := tree.Scan()
			if err != nil {
				return err
			}
			for _, broken := range scan.Broken {
				writef(c.app.Stderr, "warning: %s: %v\n", broken.Rel, broken.Err)
			}
			repo := gitx.New(dir)
			plan, err := scan.PlanDates(repo.FirstAddedDate)
			if err != nil {
				return err
			}
			if check {
				for _, date := range plan.Dates {
					writef(c.app.Stdout, "would date %s %s\n", date.Rel, date.Date)
				}
				writeSkippedDates(c.app.Stdout, plan.Skipped)
				if len(plan.Dates) == 0 {
					if len(plan.Skipped) == 0 {
						writef(c.app.Stdout, "no missing dates\n")
					}
					return nil
				}
				return ErrFindings
			}
			written, err := scan.SetClosedDates(plan.Dates)
			if err != nil {
				return err
			}
			for _, rel := range written {
				writef(c.app.Stdout, "dated %s\n", rel)
			}
			writeSkippedDates(c.app.Stdout, plan.Skipped)
			if len(written) == 0 && len(plan.Skipped) == 0 {
				writef(c.app.Stdout, "no changes\n")
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&check, "check", false, "report missing dates without writing")
	return cmd
}

// writeSkippedDates names each ADR the git history could not date, so a reader
// knows lint will keep reporting it.
func writeSkippedDates(w io.Writer, skipped []string) {
	for _, rel := range skipped {
		writef(w, "skipped %s: no git history\n", rel)
	}
}

func (c *command) docsGetCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "get <id>[#heading]",
		Short: "Print one doc or one section",
		Long: "Prints the body without front matter. Add #heading to print one section;\n" +
			"matching ignores heading case.",
		Example: `good-vibes docs get config
good-vibes docs get config#keys`,
		Args: cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			tree, _, _, err := c.docsTree()
			if err != nil {
				return err
			}
			scan, err := tree.Scan()
			if err != nil {
				return err
			}
			id, heading, _ := strings.Cut(args[0], "#")
			doc, err := scan.Find(id)
			if err != nil {
				return err
			}
			if heading == "" {
				writeText(c.app.Stdout, doc.Body)
				return nil
			}
			section, ok := doc.Section(heading)
			if !ok {
				return fmt.Errorf("%s has no %q section", doc.Rel, heading)
			}
			writeText(c.app.Stdout, section)
			return nil
		},
	}
}

func (c *command) docsImpactCmd() *cobra.Command {
	var base string
	cmd := &cobra.Command{
		Use:   "impact",
		Short: "List docs whose coverage the diff touched",
		Long: "Reads the changed paths against HEAD, or against --base, and prints each\n" +
			"doc whose covers entries they hit and that the diff did not edit. The list\n" +
			"is advice in a session; a run's final gate holds the work to it.",
		Example: `good-vibes docs impact
good-vibes docs impact --base origin/main`,
		Args: cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			tree, _, dir, err := c.docsTree()
			if err != nil {
				return err
			}
			scan, err := tree.Scan()
			if err != nil {
				return err
			}
			changed, err := gitx.New(dir).ChangedFrom(base)
			if err != nil {
				return err
			}
			impact := scan.Impact(changed)
			if len(impact) == 0 {
				writef(c.app.Stdout, "no docs to check\n")
				return nil
			}
			w := tabwriter.NewWriter(c.app.Stdout, 0, 0, 2, ' ', 0)
			for _, doc := range impact {
				writef(w, "%s\t%s\n", doc.Rel, doc.Detail())
			}
			if err := w.Flush(); err != nil {
				return err
			}
			label := "docs"
			if len(impact) == 1 {
				label = "doc"
			}
			writef(c.app.Stdout, "%d %s to check\n", len(impact), label)
			return nil
		},
	}
	cmd.Flags().StringVar(&base, "base", "", "compare against this ref instead of HEAD")
	return cmd
}

func (c *command) docsCoverageCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "coverage",
		Short: "List code directories no doc covers",
		Long: "Lists every tracked code directory no doc's covers entries reach. The docs\n" +
			"root, the change folder, hidden folders, and docs.coverage.ignore globs are\n" +
			"skipped. A gap is advice, not a failure.",
		Example: `good-vibes docs coverage`,
		Args:    cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			tree, loaded, dir, err := c.docsTree()
			if err != nil {
				return err
			}
			scan, err := tree.Scan()
			if err != nil {
				return err
			}
			repo := gitx.New(dir)
			if !repo.IsRepo() {
				return fmt.Errorf("not a git repository: %s", dir)
			}
			tracked, err := repo.TrackedFiles()
			if err != nil {
				return err
			}
			report := scan.Coverage(tracked, loaded.Config)
			for _, uncovered := range report.Uncovered {
				writef(c.app.Stdout, "%s\n", uncovered)
			}
			switch {
			case report.Total == 0:
				writef(c.app.Stdout, "no code directories to check\n")
			case len(report.Uncovered) == 0:
				writef(c.app.Stdout, "all %d code directories have a doc\n", report.Total)
			default:
				verb := "have"
				if len(report.Uncovered) == 1 {
					verb = "has"
				}
				writef(c.app.Stdout, "%d of %d code directories %s no doc\n",
					len(report.Uncovered), report.Total, verb)
			}
			return nil
		},
	}
}

func (c *command) docsLintCmd() *cobra.Command {
	var all, fix, verbose bool
	cmd := &cobra.Command{
		Use:   "lint",
		Short: "Check doc front matter and sections",
		Long: "Changed docs must pass; untouched docs warn. Changed files come from git.\n" +
			"Use --all in CI to check every doc. With --fix, rewrite an ADR summary\n" +
			"that is not one plain sentence; other doc types are reported, not fixed.\n" +
			"--verbose lists every finding instead of grouping matching warnings.",
		Example: `good-vibes docs lint
good-vibes docs lint --all
good-vibes docs lint --fix
good-vibes docs lint --verbose`,
		Args: cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			tree, loaded, dir, err := c.docsTree()
			if err != nil {
				return err
			}
			scan, err := tree.Scan()
			if err != nil {
				return err
			}
			changed, err := c.changedDocs(scan, dir, all)
			if err != nil {
				return err
			}
			if fix {
				fixed, err := scan.FixSummaries(loaded.Config.Docs.Lint.SummaryMax)
				if err != nil {
					return err
				}
				for _, path := range fixed {
					writef(c.app.Stdout, "fixed %s\n", path)
				}
				if len(fixed) > 0 {
					scan, err = tree.Scan()
					if err != nil {
						return err
					}
				}
			}
			decisions, _ := docs.DecisionsFor(loaded.Config, dir)
			findings := scan.Lint(loaded.Config.Docs, docs.LintOptions{
				Changed:   changed,
				ChangeDir: loaded.Config.Change.Dir,
				Decisions: decisions,
			})
			return c.printDocFindings(dir, findings, verbose)
		},
	}
	cmd.Flags().BoolVar(&all, "all", false, "treat every doc as changed, for CI")
	cmd.Flags().BoolVar(&fix, "fix", false, "rewrite an ADR summary that is not one plain sentence")
	cmd.Flags().BoolVar(&verbose, "verbose", false, "print every finding instead of grouping matching warnings")
	return cmd
}

// docsNamesCmd checks code spans against the configured vocabularies. It treats
// every doc as changed, so a stale name in an untouched doc still fails the
// command; `docs lint` keeps the changed/existing split.
func (c *command) docsNamesCmd() *cobra.Command {
	var verbose bool
	cmd := &cobra.Command{
		Use:   "names",
		Short: "Check names in code spans against configured vocabularies",
		Long: "Runs each docs.names.vocab list command and checks the names in doc code\n" +
			"spans. Every doc counts as changed, so a stale name fails even in a doc\n" +
			"this change did not touch. --verbose lists every finding instead of\n" +
			"grouping matching warnings.",
		Example: `good-vibes docs names
good-vibes docs names --verbose`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			tree, loaded, dir, err := c.docsTree()
			if err != nil {
				return err
			}
			scan, err := tree.Scan()
			if err != nil {
				return err
			}
			changed, err := c.changedDocs(scan, dir, true)
			if err != nil {
				return err
			}
			findings := scan.LintVocab(cmd.Context(), loaded.Config.Docs, docs.LintOptions{
				Changed:   changed,
				ChangeDir: loaded.Config.Change.Dir,
			})
			return c.printDocFindings(dir, findings, verbose)
		},
	}
	cmd.Flags().BoolVar(&verbose, "verbose", false, "print every finding instead of grouping matching warnings")
	return cmd
}

// docsFencesCmd sends each fenced code sample in a configured language to that
// language's check command. It treats every doc as changed, so a bad sample in
// an untouched doc still fails the command; `docs lint` keeps the
// changed/existing split.
func (c *command) docsFencesCmd() *cobra.Command {
	var verbose bool
	cmd := &cobra.Command{
		Use:   "fences",
		Short: "Run configured checks on fenced code samples in docs",
		Long: "Runs each docs.fences.<lang> check on the fenced samples in that\n" +
			"language, one sample on stdin. Every doc counts as changed, so a bad\n" +
			"sample fails even in a doc this change did not touch. --verbose lists\n" +
			"every finding instead of grouping matching warnings.",
		Example: `good-vibes docs fences
good-vibes docs fences --verbose`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			tree, loaded, dir, err := c.docsTree()
			if err != nil {
				return err
			}
			scan, err := tree.Scan()
			if err != nil {
				return err
			}
			changed, err := c.changedDocs(scan, dir, true)
			if err != nil {
				return err
			}
			findings := scan.CheckFences(cmd.Context(), loaded.Config.Docs, docs.LintOptions{
				Changed:   changed,
				ChangeDir: loaded.Config.Change.Dir,
			})
			return c.printDocFindings(dir, findings, verbose)
		},
	}
	cmd.Flags().BoolVar(&verbose, "verbose", false, "print every finding instead of grouping matching warnings")
	return cmd
}

// changedDocs returns the paths to check as changed.
func (c *command) changedDocs(scan docs.Scan, dir string, all bool) (map[string]bool, error) {
	if all {
		changed := make(map[string]bool, len(scan.Docs)+len(scan.Broken))
		for _, doc := range scan.Docs {
			changed[doc.Rel] = true
		}
		for _, broken := range scan.Broken {
			changed[broken.Rel] = true
		}
		return changed, nil
	}
	repo := gitx.New(dir)
	if !repo.IsRepo() {
		return nil, nil
	}
	return repo.ChangedFiles()
}

// printDocFindings reports findings and fails on errors.
func (c *command) printDocFindings(dir string, findings []docs.Finding, verbose bool) error {
	if len(findings) == 0 {
		writef(c.app.Stdout, "ok\n")
		return nil
	}
	lines := make([]findingLine, 0, len(findings))
	for _, finding := range findings {
		lines = append(lines, findingLine{
			Path:     finding.Path,
			Rel:      finding.Rel,
			Rule:     finding.Rule,
			Severity: string(finding.Severity),
			Message:  finding.Message,
			Fix:      finding.Fix,
		})
	}
	errorsFound, warnings := printFindings(c.app.Stdout, dir, lines, verbose)
	writef(c.app.Stdout, "%d error(s), %d warning(s)\n", errorsFound, warnings)
	if errorsFound > 0 {
		return ErrFindings
	}
	return nil
}

func (c *command) docsIndexCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "index",
		Short:   "Write the docs index",
		Long:    "Writes `docs/llms.txt`, one `<type dir>/llms.txt` per type with `own_map` set, one `<type dir>/areas/<area>.txt` per ADR area when `docs.areas` is declared, and, when `docs.nav` is set, the site nav file.",
		Example: `good-vibes docs index`,
		Args:    cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			tree, loaded, dir, err := c.docsTree()
			if err != nil {
				return err
			}
			written, err := tree.WriteIndex(gitx.New(dir).ProjectName(), loaded.Config.Docs.Nav)
			if err != nil {
				return err
			}
			for _, path := range written {
				writef(c.app.Stdout, "wrote %s\n", path)
			}
			return nil
		},
	}
}

func (c *command) docsGenerateCmd() *cobra.Command {
	var check bool
	cmd := &cobra.Command{
		Use:   "generate [name...]",
		Short: "Run doc generators and rewrite marked regions",
		Long: "Runs each docs.generated command and replaces the body between its markers.\n" +
			"With no names it regenerates every region; names select docs.generated\n" +
			"tables. --check reports drift and exits non-zero without writing.",
		Example: `good-vibes docs generate
good-vibes docs generate commands
good-vibes docs generate --check`,
		RunE: func(cmd *cobra.Command, args []string) error {
			tree, loaded, dir, err := c.docsTree()
			if err != nil {
				return err
			}
			cfg := loaded.Config.Docs.Generated
			selected, err := selectedGenerators(cfg, args)
			if err != nil {
				return err
			}
			scan, err := tree.Scan()
			if err != nil {
				return err
			}
			regions, problems := generated.Find(scan, cfg)
			if len(selected) > 0 {
				regions = selectRegions(regions, selected)
			}
			findings := generatedFindings(problems)
			results, err := generated.Render(cmd.Context(), dir, cfg, regions)
			if err != nil {
				return err
			}
			if check {
				findings = append(findings, generatedFindings(generated.Compare(results))...)
				return c.printDocFindings(dir, findings, false)
			}
			failed := make([]generated.Result, 0, len(results))
			for _, result := range results {
				if result.Err != nil {
					failed = append(failed, result)
				}
			}
			findings = append(findings, generatedFindings(generated.Compare(failed))...)
			changed, err := generated.Write(results)
			for _, path := range changed {
				writef(c.app.Stdout, "wrote %s\n", path)
			}
			if err != nil {
				return err
			}
			return c.printDocFindings(dir, findings, false)
		},
	}
	cmd.Flags().BoolVar(&check, "check", false, "report drift without writing")
	return cmd
}

// selectedGenerators validates requested generator names and returns the set to
// run. No names means every configured generator.
func selectedGenerators(cfg map[string]config.Generated, names []string) (map[string]bool, error) {
	if len(names) == 0 {
		return nil, nil
	}
	selected := make(map[string]bool, len(names))
	var unknown []string
	for _, name := range names {
		if _, ok := cfg[name]; !ok {
			unknown = append(unknown, name)
			continue
		}
		selected[name] = true
	}
	if len(unknown) > 0 {
		quoted := make([]string, len(unknown))
		for i, name := range unknown {
			quoted[i] = fmt.Sprintf("%q", name)
		}
		return nil, fmt.Errorf(
			"unknown generator %s; configured: %s",
			strings.Join(quoted, ", "),
			generatorList(cfg),
		)
	}
	return selected, nil
}

// selectRegions keeps the regions whose generator name is selected.
func selectRegions(regions []generated.Region, selected map[string]bool) []generated.Region {
	kept := make([]generated.Region, 0, len(regions))
	for _, region := range regions {
		if selected[region.Name] {
			kept = append(kept, region)
		}
	}
	return kept
}

// generatorList lists configured generator names for error messages.
func generatorList(cfg map[string]config.Generated) string {
	names := config.SortedGeneratedNames(cfg)
	if len(names) == 0 {
		return "none"
	}
	return strings.Join(names, ", ")
}

// generatedFindings carries generated region problems into the doc findings
// output, which prints and counts them like lint findings.
func generatedFindings(problems []generated.Problem) []docs.Finding {
	findings := make([]docs.Finding, 0, len(problems))
	for _, problem := range problems {
		findings = append(findings, docs.Finding{
			Path:     problem.DisplayPath(),
			Rel:      problem.Rel,
			Rule:     "generated",
			Severity: problem.Severity,
			Message:  problem.Message,
		})
	}
	return findings
}

func (c *command) docsTemplateCmd() *cobra.Command {
	var id string
	var title string
	cmd := &cobra.Command{
		Use:   "template <type>",
		Short: "Print a starter doc",
		Long: "Prints the configured template with front matter filled, ready to save\n" +
			"under the type's folder.",
		Example: `good-vibes docs template reference --id retry-policy
good-vibes docs template guide --id deploy --title "Deploy the API"
good-vibes docs template reference --id retry-policy > docs/reference/retry-policy.md`,
		Args: cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			loaded, _, err := c.load()
			if err != nil {
				return err
			}
			typeName := args[0]
			docType, ok := loaded.Config.Docs.Types[typeName]
			if !ok {
				return fmt.Errorf(
					"unknown doc type %q; configured types: %s",
					typeName,
					docTypeList(loaded.Config.Docs),
				)
			}
			if docType.Template == "" {
				return fmt.Errorf("doc type %q has no template; set docs.types.%s.template", typeName, typeName)
			}
			if id == "" {
				return errors.New("--id is required")
			}
			if title == "" {
				title = templates.TitleFromSlug(id)
			}
			content, err := templates.Render(templates.DocFile(docType.Template), templates.Data{
				ID:    id,
				Title: title,
				Type:  typeName,
			})
			if err != nil {
				return err
			}
			writeText(c.app.Stdout, string(content))
			return nil
		},
	}
	cmd.Flags().StringVar(&id, "id", "", "doc id (required)")
	cmd.Flags().StringVar(&title, "title", "", "doc title (default: derived from the id)")
	return cmd
}

// docTypeList lists configured doc types for error messages.
func docTypeList(cfg config.DocsConfig) string {
	names := make([]string, 0, len(cfg.Types))
	for name := range cfg.Types {
		names = append(names, name)
	}
	slices.Sort(names)
	if len(names) == 0 {
		return "none"
	}
	return strings.Join(names, ", ")
}

// writeText writes text and guarantees a trailing newline.
func writeText(w io.Writer, text string) {
	if !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	writef(w, "%s", text)
}

func (c *command) docsForCmd() *cobra.Command {
	var typeFilter string
	var useGit bool
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "for <path...>",
		Short: "Find living docs and ADRs for a code path",
		Long: "Looks up living docs whose covers overlap the given files or directories,\n" +
			"plus ADRs whose touched paths or related living docs match. Pass --git\n" +
			"to also search recent git history for legacy ADRs.",
		Example: `good-vibes docs for internal/docs
good-vibes docs for internal/docs/lint.go --type living
good-vibes docs for internal/cli/done.go --git --json`,
		Args: cobra.MinimumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			if typeFilter != "" && typeFilter != "living" && typeFilter != docs.DecisionType {
				return fmt.Errorf("invalid --type %q: use living or %s", typeFilter, docs.DecisionType)
			}
			tree, loaded, dir, err := c.docsTree()
			if err != nil {
				return err
			}
			relPaths, err := resolveProjectPaths(dir, args)
			if err != nil {
				return err
			}
			scan, err := tree.Scan()
			if err != nil {
				return err
			}
			for _, broken := range scan.Broken {
				writef(c.app.Stderr, "warning: %s: %v\n", broken.Rel, broken.Err)
			}

			result := scan.ForPaths(relPaths)
			if useGit {
				decisionsDir, ok := loaded.Config.DecisionsDir(dir)
				if ok {
					decisionsRel := relSlash(dir, decisionsDir)
					repo := gitx.New(dir)
					err := scan.AddHistoryMatches(&result, func(known []string) ([]string, error) {
						return repo.DecisionSlugsForPaths(relPaths, decisionsRel, known)
					})
					if err != nil {
						return err
					}
				}
			}

			switch typeFilter {
			case "living":
				result.Decisions = nil
			case docs.DecisionType:
				result.Living = nil
			}

			replacedBy := scan.ReplacedBy()
			if asJSON {
				return writeLookupJSON(c.app.Stdout, result, replacedBy)
			}
			return writeLookupTables(c.app.Stdout, result, replacedBy)
		},
	}
	cmd.Flags().StringVar(&typeFilter, "type", "", "filter results to living or "+docs.DecisionType)
	cmd.Flags().BoolVar(&useGit, "git", false, "also search git history for legacy ADRs")
	cmd.Flags().BoolVar(&asJSON, "json", false, "output matches as JSON")
	return cmd
}

func resolveProjectPaths(projectDir string, inputs []string) ([]string, error) {
	absProject, err := filepath.Abs(projectDir)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(inputs))
	for _, raw := range inputs {
		target := raw
		if !filepath.IsAbs(target) {
			target = filepath.Join(absProject, target)
		}
		absTarget, err := filepath.Abs(target)
		if err != nil {
			return nil, err
		}
		rel, err := filepath.Rel(absProject, absTarget)
		if err != nil {
			return nil, err
		}
		slashed := path.Clean(filepath.ToSlash(rel))
		if slashed == ".." || strings.HasPrefix(slashed, "../") {
			return nil, fmt.Errorf("path %q is outside the project", raw)
		}
		out = append(out, slashed)
	}
	return out, nil
}

type lookupJSONMatch struct {
	ID         string   `json:"id"`
	Path       string   `json:"path"`
	Type       string   `json:"type"`
	Area       string   `json:"area,omitempty"`
	Closed     string   `json:"closed,omitempty"`
	Match      string   `json:"match"`
	Summary    string   `json:"summary"`
	ReplacedBy []string `json:"replaced_by,omitempty"`
}

type lookupJSONOutput struct {
	Living    []lookupJSONMatch `json:"living"`
	Decisions []lookupJSONMatch `json:"decisions"`
}

func writeLookupJSON(w io.Writer, result docs.LookupResult, replacedBy map[string][]*docs.Doc) error {
	out := lookupJSONOutput{
		Living:    make([]lookupJSONMatch, 0, len(result.Living)),
		Decisions: make([]lookupJSONMatch, 0, len(result.Decisions)),
	}
	for _, m := range result.Living {
		out.Living = append(out.Living, lookupJSONMatch{
			ID:      m.Doc.Meta.ID,
			Path:    m.Doc.Rel,
			Type:    m.Doc.Meta.Type,
			Match:   m.Match,
			Summary: m.Doc.Meta.Summary,
		})
	}
	for _, m := range result.Decisions {
		out.Decisions = append(out.Decisions, lookupJSONMatch{
			ID:         m.Doc.Meta.ID,
			Path:       m.Doc.Rel,
			Type:       m.Doc.Meta.Type,
			Area:       strings.TrimSpace(m.Doc.Meta.Area),
			Closed:     strings.TrimSpace(m.Doc.Meta.Closed),
			Match:      m.Match,
			Summary:    m.Doc.Meta.Summary,
			ReplacedBy: replacerIDs(m.Doc, replacedBy),
		})
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}

func writeLookupTables(w io.Writer, result docs.LookupResult, replacedBy map[string][]*docs.Doc) error {
	if len(result.Living) == 0 && len(result.Decisions) == 0 {
		writef(w, "no docs match\n")
		return nil
	}
	if len(result.Living) > 0 {
		writef(w, "Living docs\n")
		if err := writeLookupSection(w, result.Living); err != nil {
			return err
		}
	}
	if len(result.Living) > 0 && len(result.Decisions) > 0 {
		writef(w, "\n")
	}
	if len(result.Decisions) > 0 {
		writef(w, "Decisions\n")
		if err := writeDecisionSection(w, result.Decisions, replacedBy); err != nil {
			return err
		}
	}
	return nil
}

func writeLookupSection(w io.Writer, matches []docs.LookupMatch) error {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	writef(tw, "ID\tPATH\tMATCH\tSUMMARY\n")
	for _, m := range matches {
		writef(tw, "%s\t%s\t%s\t%s\n", m.Doc.Meta.ID, m.Doc.Rel, m.Match, m.Doc.Meta.Summary)
	}
	return tw.Flush()
}

// writeDecisionSection lists ADRs with their area and close date, and marks a
// replaced ADR with the ids that replaced it so a reader learns it is history.
func writeDecisionSection(w io.Writer, matches []docs.LookupMatch, replacedBy map[string][]*docs.Doc) error {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	writef(tw, "ID\tPATH\tAREA\tCLOSED\tMATCH\tSUMMARY\n")
	for _, m := range matches {
		area := strings.TrimSpace(m.Doc.Meta.Area)
		if area == "" {
			area = "-"
		}
		closed := strings.TrimSpace(m.Doc.Meta.Closed)
		if closed == "" {
			closed = "-"
		}
		summary := m.Doc.Meta.Summary
		if replaced := replacerIDs(m.Doc, replacedBy); len(replaced) > 0 {
			summary = fmt.Sprintf("%s (replaced by %s)", summary, strings.Join(replaced, ", "))
		}
		writef(tw, "%s\t%s\t%s\t%s\t%s\t%s\n", m.Doc.Meta.ID, m.Doc.Rel, area, closed, m.Match, summary)
	}
	return tw.Flush()
}

// replacerIDs returns the ids of the ADRs that name doc in replaces.
func replacerIDs(doc *docs.Doc, replacedBy map[string][]*docs.Doc) []string {
	replacers := replacedBy[doc.Meta.ID]
	if len(replacers) == 0 {
		return nil
	}
	ids := make([]string, 0, len(replacers))
	for _, replacer := range replacers {
		ids = append(ids, replacer.Meta.ID)
	}
	return ids
}
