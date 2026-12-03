package cli

import (
	"sort"

	"github.com/spf13/cobra"

	"github.com/kalverra/good-vibes/internal/fix"
	"github.com/kalverra/good-vibes/internal/gitx"
)

// fixCmd rewrites mechanical drift: misfiled ADRs, ADR summaries, closed dates,
// Markdown layout, configured formatters, generated regions, and the docs
// index. It is the one command that writes those files; check only reports
// them.
func (c *command) fixCmd() *cobra.Command {
	var fast, noChecks bool
	cmd := &cobra.Command{
		Use:   "fix",
		Short: "Rewrite mechanical drift in docs and generated files",
		Long: "Rewrites the files good-vibes can derive or repair without judgment: files\n" +
			"each ADR under its area folder and fixes links, rewrites an ADR summary that\n" +
			"is not one plain sentence, writes a missing closed date from git history,\n" +
			"reflows the changed Markdown with rumdl, runs the project's fix = true\n" +
			"checks, regenerates marked doc regions, and refreshes the docs index. It\n" +
			"writes only when the bytes differ, so a second run prints ok. --fast skips\n" +
			"generated regions, whose commands may compile code. --no-checks leaves the\n" +
			"configured fixers to a caller that runs them already.",
		Example: `good-vibes fix
good-vibes fix --fast
good-vibes fix --no-checks`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			loaded, dir, err := c.load()
			if err != nil {
				return err
			}
			changed, err := changedPaths(dir)
			if err != nil {
				return err
			}
			steps, runErr := fix.Run(cmd.Context(), fix.Options{
				ProjectDir: dir,
				Config:     loaded.Config,
				Fast:       fast,
				NoChecks:   noChecks,
				Changed:    changed,
			})
			wrote := 0
			for _, step := range steps {
				for _, path := range step.Wrote {
					writef(c.app.Stdout, "wrote %s\n", path)
					wrote++
				}
				if step.Note != "" {
					writef(c.app.Stderr, "note: %s: %s\n", step.Name, step.Note)
				}
			}
			if wrote == 0 && runErr == nil {
				writef(c.app.Stdout, "ok\n")
			}
			return runErr
		},
	}
	cmd.Flags().BoolVar(&fast, "fast", false, "skip generated doc regions")
	cmd.Flags().BoolVar(&noChecks, "no-checks", false, "skip the project's fix = true checks")
	return cmd
}

// changedPaths lists the project-relative paths git reports as changed. It is
// the set that scopes the Markdown and configured-check steps; a project that
// is not a git repository passes no filter.
func changedPaths(dir string) ([]string, error) {
	repo := gitx.New(dir)
	if !repo.IsRepo() {
		return nil, nil
	}
	files, err := repo.ChangedFiles()
	if err != nil {
		return nil, err
	}
	paths := make([]string, 0, len(files))
	for path := range files {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	return paths, nil
}
