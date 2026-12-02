package cli

import (
	"os"

	"github.com/spf13/cobra"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/check"
	"github.com/kalverra/good-vibes/internal/docs"
)

func (c *command) checkCmd() *cobra.Command {
	var fast bool
	cmd := &cobra.Command{
		Use:   "check [slug]",
		Short: "Check proposals, designs, and living docs",
		Long: "Checks one change, or every active change, plus living docs. Exits non-zero\n" +
			"on errors; warnings are printed but pass. --fast skips the generated index\n" +
			"and doc generator checks for a commit hook.",
		Example: `good-vibes check
good-vibes check rate-limit-api
good-vibes check --fast`,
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
			for _, finding := range findings {
				if finding.Severity == check.Error {
					errorsFound++
				} else {
					warnings++
				}
				writef(c.app.Stdout, "%s: %s: %s: %s\n",
					relative(dir, finding.Path), finding.Severity, finding.Rule, finding.Message)
			}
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
