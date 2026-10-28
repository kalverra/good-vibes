package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/kalverra/good-vibes/internal/harness"
	"github.com/kalverra/good-vibes/internal/implement"
)

func (c *command) implementCmd() *cobra.Command {
	var harnessName string
	var printPrompt bool
	cmd := &cobra.Command{
		Use:   "implement <slug>",
		Short: "Start one interactive implementation session for a change",
		Long: "Builds a prompt from the design, the latest handoff, and the next phase,\n" +
			"then starts the selected harness in the project. --print writes the prompt\n" +
			"and changes nothing.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			loaded, dir, err := c.load()
			if err != nil {
				return err
			}
			plan, err := implement.Prepare(c.store(loaded, dir), loaded.Config, args[0], harnessName)
			if err != nil {
				return err
			}
			adapter, err := c.app.Harnesses(plan.Harness)
			if err != nil {
				return err
			}
			if printPrompt {
				writef(c.app.Stdout, "%s\n", plan.Prompt)
				return nil
			}
			if err := plan.MarkStarted(); err != nil {
				return err
			}
			writef(c.app.Stdout, "implementing %s: %s with %s\n", plan.Change.Slug, plan.Phase.Name, plan.Harness)
			result, err := adapter.Run(cmd.Context(), harness.Request{
				Dir:    dir,
				Prompt: plan.Prompt,
				Stdin:  c.app.Stdin,
				Stdout: c.app.Stdout,
				Stderr: c.app.Stderr,
			})
			if err != nil {
				return err
			}
			if result.ExitCode != 0 {
				return fmt.Errorf("%s exited with code %d", plan.Harness, result.ExitCode)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&harnessName, "harness", "", "harness to start (default: default_harness)")
	cmd.Flags().BoolVar(&printPrompt, "print", false, "print the prompt instead of starting a session")
	return cmd
}
