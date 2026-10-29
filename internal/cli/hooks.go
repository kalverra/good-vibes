package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/kalverra/good-vibes/internal/templates"
)

func (c *command) hooksCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "hooks",
		Short: "Print git hook snippets",
	}
	cmd.AddCommand(c.hooksPrintCmd())
	return cmd
}

func (c *command) hooksPrintCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "print [manager]",
		Short: "Print a snippet for lefthook, pre-commit, or husky",
		Long: "Prints a ready-to-paste snippet. The fast check runs on commit and the\n" +
			"full check runs before push. With no manager, prints every snippet under a\n" +
			"name heading. The command never writes hook files.",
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
