package cli

import (
	"github.com/spf13/cobra"

	"github.com/kalverra/good-vibes/internal/check"
)

func (c *command) checkCmd() *cobra.Command {
	var fast bool
	cmd := &cobra.Command{
		Use:   "check [slug]",
		Short: "Validate proposals, designs, the Docs rule, and living docs",
		Long: "Checks one change, or every active change. Also checks living docs and\n" +
			"warns about stale sources and an out-of-date llms.txt. Exits non-zero when\n" +
			"an error is found. Warnings are reported but do not fail the command.\n\n" +
			"--fast skips the git-based stale scan and the index check, for a commit hook.",
		Args: cobra.MaximumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			loaded, dir, err := c.load()
			if err != nil {
				return err
			}
			changed, lastChange, err := c.gitFacts(dir)
			if err != nil {
				return err
			}
			opts := check.Options{
				ProjectDir: dir,
				Config:     loaded.Config,
				Changed:    changed,
				LastChange: lastChange,
				Fast:       fast,
			}
			var findings []check.Finding
			if len(args) == 1 {
				ch, err := c.change(loaded, dir, args[0])
				if err != nil {
					return err
				}
				findings = check.Change(ch, loaded.Config)
				docFindings, err := check.Docs(opts)
				if err != nil {
					return err
				}
				findings = append(findings, docFindings...)
			} else {
				findings, err = check.All(c.store(loaded, dir), opts)
				if err != nil {
					return err
				}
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
	cmd.Flags().BoolVar(&fast, "fast", false, "skip the stale scan and the generated index check")
	return cmd
}
