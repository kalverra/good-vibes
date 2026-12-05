package cli

import (
	"os"

	"github.com/spf13/cobra"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/check"
	"github.com/kalverra/good-vibes/internal/docs"
)

func (c *command) checkCmd() *cobra.Command {
	var fast, verbose bool
	cmd := &cobra.Command{
		Use:   "check [slug]",
		Short: "Check proposals, designs, living docs, and managed copies",
		Long: "Checks one change, or every active change, plus living docs and the repo copies\n" +
			"good-vibes writes. Exits non-zero on errors; warnings are printed but pass.\n" +
			"--fast skips the generated index and doc generator checks for a commit hook.\n" +
			"--verbose lists every finding instead of grouping matching warnings.",
		Example: `good-vibes check
good-vibes check rate-limit-api
good-vibes check --fast
good-vibes check --verbose`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			loaded, dir, err := c.load()
			if err != nil {
				return err
			}
			changed, err := c.changedFacts(dir)
			if err != nil {
				return err
			}
			opts := check.Options{
				ProjectDir: dir,
				Config:     loaded.Config,
				Changed:    changed,
				Fast:       fast,
				Version:    c.app.Version,
			}
			var findings []check.Finding
			store := c.store(loaded, dir)
			opts.Store = store
			var markdownPaths []string
			if len(args) == 1 {
				ch, err := c.change(loaded, dir, args[0])
				if err != nil {
					return err
				}
				decisions, _ := docs.DecisionsFor(loaded.Config, dir)
				deps := change.NewDependencies(store, decisions)
				lenses, lensFindings := check.LoadLenses(dir, loaded.Config)
				findings = lensFindings
				findings = append(findings, check.Change(ch, loaded.Config, deps, lenses)...)
				docFindings, err := check.Docs(opts)
				if err != nil {
					return err
				}
				findings = append(findings, docFindings...)
				markdownPaths = changeMarkdownPaths(ch)
			} else {
				findings, err = check.All(store, opts)
				if err != nil {
					return err
				}
				markdownPaths, err = storeMarkdownPaths(store)
				if err != nil {
					return err
				}
			}
			// The copies good-vibes writes drift independently of the changes,
			// so both paths report them, and --fast reads a few files only.
			managedFindings, err := check.Managed(opts)
			if err != nil {
				return err
			}
			findings = append(findings, managedFindings...)
			// The fast check is the pre-commit hook, where rumdl already runs
			// on the staged files. The full check is the agent's end step, so
			// it lints the change docs it just wrote.
			if !fast {
				markdownFindings, err := check.Markdown(cmd.Context(), dir, markdownPaths)
				if err != nil {
					return err
				}
				findings = append(findings, markdownFindings...)
			}

			errorsFound, warnings := 0, 0
			lines := make([]findingLine, 0, len(findings))
			for _, finding := range findings {
				lines = append(lines, findingLine{
					Path:     finding.Path,
					Rule:     finding.Rule,
					Severity: string(finding.Severity),
					Message:  finding.Message,
					Fix:      finding.Fix,
				})
			}
			errorsFound, warnings = printFindings(c.app.Stdout, dir, lines, verbose)
			switch {
			case len(findings) == 0 && len(args) == 1:
				writef(c.app.Stdout, "%s: ok\n", args[0])
			case len(findings) == 0:
				writef(c.app.Stdout, "ok\n")
			default:
				writef(c.app.Stdout, "%d error(s), %d warning(s)\n", errorsFound, warnings)
			}
			if errorsFound > 0 {
				return ErrFindings
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&fast, "fast", false, "skip the generated index and doc generator checks")
	cmd.Flags().BoolVar(&verbose, "verbose", false, "print every finding instead of grouping matching warnings")
	return cmd
}

// changeMarkdownPaths lists the proposal and design files rumdl may lint. A
// missing design is fine: a proposed change has none yet.
func changeMarkdownPaths(ch *change.Change) []string {
	paths := []string{ch.ProposalPath()}
	if _, err := os.Stat(ch.DesignPath()); err == nil {
		paths = append(paths, ch.DesignPath())
	}
	return paths
}

// storeMarkdownPaths lists every active change's proposal and design files.
func storeMarkdownPaths(store *change.Store) ([]string, error) {
	changes, err := store.List()
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, ch := range changes {
		paths = append(paths, changeMarkdownPaths(ch)...)
	}
	return paths, nil
}
