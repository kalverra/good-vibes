package cli

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"text/tabwriter"

	"github.com/pelletier/go-toml/v2"
	"github.com/spf13/cobra"
)

func (c *command) configCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "config",
		Short: "Inspect merged configuration",
	}
	cmd.AddCommand(c.configShowCmd())
	return cmd
}

func (c *command) configShowCmd() *cobra.Command {
	var origin bool
	cmd := &cobra.Command{
		Use:   "show",
		Short: "Print the merged config, or where each value came from",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			loaded, _, err := c.load()
			if err != nil {
				return err
			}
			if !origin {
				encoded, err := toml.Marshal(loaded.Config)
				if err != nil {
					return fmt.Errorf("encode config: %w", err)
				}
				_, err = c.app.Stdout.Write(encoded)
				return err
			}
			w := tabwriter.NewWriter(c.app.Stdout, 0, 0, 2, ' ', 0)
			for _, key := range slices.Sorted(maps.Keys(loaded.Values)) {
				writef(w, "%s = %s\t(%s)\n", key, formatScalar(loaded.Values[key]), loaded.Origins[key])
			}
			return w.Flush()
		},
	}
	cmd.Flags().BoolVar(&origin, "origin", false, "show which layer set each value")
	return cmd
}

// formatScalar renders a config value the way TOML would.
func formatScalar(value any) string {
	switch v := value.(type) {
	case string:
		return strconv.Quote(v)
	case bool:
		return strconv.FormatBool(v)
	case int64:
		return strconv.FormatInt(v, 10)
	default:
		return fmt.Sprint(v)
	}
}
