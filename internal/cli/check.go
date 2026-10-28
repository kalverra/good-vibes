package cli

import (
	"github.com/spf13/cobra"

	"github.com/kalverra/good-vibes/internal/check"
)

func (c *command) checkCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "check [slug]",
		Short: "Validate proposals, designs, and the Docs rule",
		Long: "Checks one change, or every active change. Exits non-zero when an error\n" +
			"is found. Warnings are reported but do not fail the command.",
		Args: cobra.MaximumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			loaded, dir, err := c.load()
			if err != nil {
				return err
			}
			var findings []check.Finding
			if len(args) == 1 {
				ch, err := c.change(loaded, dir, args[0])
				if err != nil {
					return err
				}
				findings = check.Change(ch, loaded.Config)
			} else {
				findings, err = check.All(c.store(loaded, dir), loaded.Config)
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
	return cmd
}
