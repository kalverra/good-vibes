package cli

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"text/tabwriter"

	"github.com/pelletier/go-toml/v2"
	"github.com/spf13/cobra"

	"github.com/kalverra/good-vibes/internal/config"
)

func (c *command) configCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "config",
		Short: "Inspect merged configuration",
		Example: `good-vibes config show
good-vibes config show --origin`,
	}
	cmd.AddCommand(c.configShowCmd())
	return cmd
}

func (c *command) configShowCmd() *cobra.Command {
	var origin bool
	var profile string
	cmd := &cobra.Command{
		Use:   "show",
		Short: "Print merged config or value origins",
		Long: "Prints the merged TOML. With --origin, prints each key and the layer that\n" +
			"set it. --profile overlays implement.profiles.<name> before printing.",
		Example: `good-vibes config show
good-vibes config show --origin
good-vibes config show --origin --profile careful
good-vibes --set flow.require_accept=false config show`,
		Args: cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			loaded, _, err := c.loadProfile(profile)
			if err != nil {
				return err
			}
			if !origin {
				cfg := loaded.Config
				if cfg.Quality.APIKey != "" {
					cfg.Quality.APIKey = "***"
				}
				encoded, err := toml.Marshal(cfg)
				if err != nil {
					return fmt.Errorf("encode config: %w", err)
				}
				_, err = c.app.Stdout.Write(encoded)
				return err
			}
			w := tabwriter.NewWriter(c.app.Stdout, 0, 0, 2, ' ', 0)
			for _, key := range slices.Sorted(maps.Keys(loaded.Values)) {
				value := loaded.Values[key]
				if config.RedactedKey(key) && value != "" {
					value = "***"
				}
				writef(w, "%s = %s\t(%s)\n", key, formatScalar(value), loaded.Origins[key])
				entries, ok := config.StringList(value)
				origins := loaded.ListOrigins[key]
				if !ok || len(origins) != len(entries) || len(entries) == 0 {
					continue
				}
				for i, entry := range entries {
					writef(w, "  %d. %q (%s)\n", i+1, entry, origins[i])
				}
			}
			return w.Flush()
		},
	}
	cmd.Flags().BoolVar(&origin, "origin", false, "show which layer set each value")
	cmd.Flags().StringVar(&profile, "profile", "", "overlay this profile from implement.profiles")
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
