package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/kalverra/good-vibes/internal/templates"
)

func (c *command) hooksCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "hooks",
		Short:   "Print git hook snippets",
		Example: "good-vibes hooks print lefthook",
	}
	cmd.AddCommand(c.hooksPrintCmd())
	return cmd
}

func (c *command) hooksPrintCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "print [manager]",
		Short: "Print a hook snippet",
		Long: "The fast check runs on commit and the full check runs before push. With no\n" +
			"manager, prints every snippet. Never writes hook files.",
		Example: `good-vibes hooks print lefthook
good-vibes hooks print pre-commit
good-vibes hooks print`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			names := templates.HookNames()
			if len(args) == 1 {
				if _, ok := templates.HookFile(args[0]); !ok {
					return fmt.Errorf(
						"unknown hook manager %q; supported: %s",
						args[0],
						strings.Join(templates.HookNames(), ", "),
					)
				}
				names = args
			}
			for i, name := range names {
				file, _ := templates.HookFile(name)
				content, err := templates.Render(file, templates.Data{})
				if err != nil {
					return err
				}
				if len(names) > 1 {
					if i > 0 {
						writef(c.app.Stdout, "\n")
					}
					writef(c.app.Stdout, "# %s\n", name)
				}
				writef(c.app.Stdout, "%s", content)
			}
			return nil
		},
	}
}
