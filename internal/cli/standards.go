package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/gitx"
	"github.com/kalverra/good-vibes/internal/review"
)

func (c *command) standardsCmd() *cobra.Command {
	var rev, writePath string
	var full, force bool
	cmd := &cobra.Command{
		Use:   "standards [path...]",
		Short: "Show the review standards a review would apply",
		Long: "Prints the standards stack a review of the named paths would apply, in order:\n" +
			"the configured standards, the repo's root REVIEW.md, then the nested REVIEW.md\n" +
			"files whose folder holds a path. Each line names the source, where it came from,\n" +
			"and its line count. With no paths it shows the stable stack and lists every\n" +
			"nested file. --rev reads REVIEW.md at another revision, --full prints each body,\n" +
			"and --write writes the built-in standards to a file for editing.",
		Example: `good-vibes standards
good-vibes standards internal/orchestrate/turn.go
good-vibes standards --rev main --full
good-vibes standards --write docs/standards.md`,
		Args: cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			dir, err := c.projectDir()
			if err != nil {
				return err
			}
			if writePath != "" {
				if len(args) > 0 {
					return errors.New("--write takes no paths; it writes the built-in standards")
				}
				return c.writeStandards(dir, writePath, force)
			}
			if force {
				return errors.New("--force needs --write")
			}
			loaded, err := c.loadFrom(dir, "", nil)
			if err != nil {
				return err
			}
			entries := loaded.Config.Implement.ReviewContext
			origins := listOriginStrings(loaded.ListOrigins["implement.review_context"])

			repo, revLabel, err := standardsRepo(dir, rev, cmd.Flags().Changed("rev"))
			if err != nil {
				return err
			}
			stack, err := review.Load(dir, entries, origins, repo, rev)
			if err != nil {
				return err
			}
			for _, warning := range stack.Warnings {
				writef(c.app.Stderr, "warning: %s\n", warning)
			}
			return c.printStandards(stack, entries, origins, revLabel, args, full)
		},
	}
	cmd.Flags().StringVar(&rev, "rev", "HEAD", "revision to read REVIEW.md files at")
	cmd.Flags().BoolVar(&full, "full", false, "print each source's body under its heading")
	cmd.Flags().StringVar(&writePath, "write", "", "write the built-in standards to this file")
	cmd.Flags().BoolVar(&force, "force", false, "overwrite the --write target")
	return cmd
}

// listOriginStrings renders one configured list's per-entry origins for
// review.Load, which keeps them as display text.
func listOriginStrings(origins []config.Origin) []string {
	labels := make([]string, len(origins))
	for i, origin := range origins {
		labels[i] = origin.String()
	}
	return labels
}

// standardsRepo returns the repo and the revision label to read REVIEW.md at. A
// missing repo leaves the repo files out, but an explicit --rev names the
// problem. The label adds the resolved short hash when --rev names a ref.
func standardsRepo(dir, rev string, explicit bool) (*gitx.Repo, string, error) {
	repo := gitx.New(dir)
	if !repo.IsRepo() {
		if explicit {
			return nil, "", fmt.Errorf("--rev needs a git repository: %s", dir)
		}
		return nil, "", nil
	}
	hash, ok, err := repo.RefHash(rev)
	if err != nil {
		return nil, "", fmt.Errorf("resolve --rev %q: %w", rev, err)
	}
	if !ok {
		if !explicit {
			// An unborn HEAD has no tree yet, so there are no repo files to
			// read. The configured standards still show.
			return nil, "", nil
		}
		return nil, "", fmt.Errorf("resolve --rev %q: no such revision", rev)
	}
	label := rev
	if !strings.HasPrefix(hash, rev) {
		label = rev + " " + shortHash(hash)
	}
	return repo, label, nil
}

// writeStandards writes the built-in standards to path so a person can edit a
// copy. It refuses an existing file unless force is set.
func (c *command) writeStandards(dir, raw string, force bool) error {
	target, err := review.ResolvePath(dir, raw)
	if err != nil {
		return err
	}
	if !force {
		_, err := os.Stat(target)
		switch {
		case err == nil:
			return fmt.Errorf("%s already exists; pass --force to overwrite", raw)
		case !errors.Is(err, fs.ErrNotExist):
			return fmt.Errorf("check %s: %w", raw, err)
		}
	}
	if err := fsx.WriteFile(target, []byte(review.Builtin()+"\n")); err != nil {
		return fmt.Errorf("write %s: %w", raw, err)
	}
	writef(c.app.Stdout, "wrote %s\n", relative(dir, target))
	return nil
}

// standardsRow is one source plus how it matched the paths being reviewed.
type standardsRow struct {
	source review.Source
	detail string
}

// printStandards lists the stack in order. A full print repeats each source's
// body under its heading instead of the aligned table.
func (c *command) printStandards(
	stack review.Stack,
	entries, origins []string,
	revLabel string,
	paths []string,
	full bool,
) error {
	rows := standardsRows(stack, entries, origins, paths)
	header := "review standards"
	if len(paths) > 0 {
		header += " for " + strings.Join(paths, ", ")
	}
	if revLabel != "" {
		header += " (base: " + revLabel + ")"
	}
	if full {
		writef(c.app.Stdout, "%s\n", header)
		for _, row := range rows {
			writef(c.app.Stdout, "\n## %s (%s, %d lines)\n\n%s\n",
				row.source.Label, row.source.Origin, review.LineCount(row.source.Body), row.source.Body)
		}
		return nil
	}
	w := tabwriter.NewWriter(c.app.Stdout, 0, 0, 2, ' ', 0)
	writef(w, "%s\n", header)
	for i, row := range rows {
		origin := row.source.Origin
		if row.detail != "" {
			origin += ", " + row.detail
		}
		writef(w, "  %d. %s\t%s\t%d lines\n", i+1, row.source.Label, origin, review.LineCount(row.source.Body))
	}
	return w.Flush()
}

// standardsRows orders the sources the way a prompt does: configured standards,
// then the root REVIEW.md, then the nested files that apply. With no paths every
// nested file is listed with the folder it covers.
func standardsRows(stack review.Stack, entries, origins, paths []string) []standardsRow {
	rows := make([]standardsRow, 0, len(stack.Standards)+1+len(stack.Nested))
	via := builtinVia(entries, origins)
	for _, source := range stack.Standards {
		if source.Origin == "embedded" && via != "" && via != "default" {
			source.Origin = "embedded (via @default in " + via + ")"
		}
		rows = append(rows, standardsRow{source: source})
	}
	if stack.Root != nil {
		rows = append(rows, standardsRow{source: *stack.Root})
	}
	if len(paths) == 0 {
		for _, source := range stack.Nested {
			rows = append(rows, standardsRow{
				source: source,
				detail: "applies to " + path.Dir(source.Label) + "/",
			})
		}
		return rows
	}
	for _, source := range stack.Scoped(paths) {
		rows = append(rows, standardsRow{source: source, detail: standardsMatch(paths, source.Label)})
	}
	return rows
}

// builtinVia returns the origin that named @default, so the built-in source can
// say which layer added it.
func builtinVia(entries, origins []string) string {
	for i, entry := range entries {
		if strings.TrimSpace(entry) == review.Default && i < len(origins) {
			return origins[i]
		}
	}
	return ""
}

// standardsMatch names the first reviewed path that pulled in a nested file.
func standardsMatch(paths []string, label string) string {
	dir := path.Dir(filepath.ToSlash(label))
	for _, changed := range paths {
		changed = filepath.ToSlash(changed)
		if changed == dir || strings.HasPrefix(changed, dir+"/") {
			return "matches " + changed
		}
	}
	return ""
}
