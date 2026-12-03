package cli

import (
	"github.com/spf13/cobra"

	"github.com/kalverra/good-vibes/internal/fix"
)

// fixCmd rewrites mechanical drift: misfiled ADRs, ADR summaries, closed dates,
// generated regions, and the docs index. It is the one command that writes those
// files; check only reports them.
func (c *command) fixCmd() *cobra.Command {
	var fast bool
	cmd := &cobra.Command{
		Use:   "fix",
		Short: "Rewrite mechanical drift in docs and generated files",
		Long: "Rewrites the files good-vibes can derive or repair without judgment: files\n" +
			"each ADR under its area folder and fixes links, rewrites an ADR summary that\n" +
			"is not one plain sentence, writes a missing closed date from git history,\n" +
			"regenerates marked doc regions, and refreshes the docs index. It writes only\n" +
			"when the bytes differ, so a second run prints ok. --fast skips generated\n" +
			"regions, whose commands may compile code.",
		Example: `good-vibes fix
good-vibes fix --fast`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			loaded, dir, err := c.load()
			if err != nil {
				return err
			}
			steps, runErr := fix.Run(cmd.Context(), fix.Options{
				ProjectDir: dir,
				Config:     loaded.Config,
				Fast:       fast,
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
	return cmd
}
