package cli

import (
	"io"

	"github.com/spf13/cobra"

	"github.com/kalverra/good-vibes/internal/quality"
	"github.com/kalverra/good-vibes/internal/tui"
)

// modelsCmd lists the harnesses and models discovery found.
func (c *command) modelsCmd() *cobra.Command {
	var refresh bool
	cmd := &cobra.Command{
		Use:   "models",
		Short: "List installed harnesses and the models they can run",
		Long: "Probes PATH for known harnesses and asks each installed one for its models.\n" +
			"Results are cached for 24 hours under the user cache directory. The list merges\n" +
			"discovered models with the configured tiers and applies the ignore lists. Each\n" +
			"model also shows its models.dev price per million input and output tokens.",
		Example: `# Show the merged catalog
good-vibes models

# Probe again instead of reading the cache
good-vibes models --refresh`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			loaded, _, err := c.load()
			if err != nil {
				return err
			}
			infos, err := c.discoverModels(cmd.Context(), c.discoveryOptions(loaded.Config), refresh)
			if err != nil {
				writef(c.app.Stderr, "discovery unavailable: %v\n", err)
				infos = nil
			}
			prices, priceErr := c.discoverPrices(cmd.Context(), refresh)
			if priceErr != nil {
				writef(c.app.Stderr, "pricing unavailable: %v\n", priceErr)
			}
			scores, qualityErr := c.discoverQuality(cmd.Context(), loaded.Config, refresh)
			if qualityErr != nil {
				writef(c.app.Stderr, "quality unavailable: %v\n", qualityErr)
			}
			printModels(c.app.Stdout,
				tui.NewCatalog(loaded.Config, infos).WithPrices(prices).WithQuality(scores),
			)
			return nil
		},
	}
	cmd.Flags().BoolVar(&refresh, "refresh", false, "ignore the cache and probe again")
	return cmd
}

// printModels writes one harness per line, then its models. Quality data is
// credited once at the end, so a list without a key stays unchanged.
func printModels(w io.Writer, catalog tui.Catalog) {
	for _, choice := range catalog.Harnesses {
		writef(w, "%s  %s\n", choice.Name, harnessStatus(choice))
		for _, model := range choice.Models {
			label := model.Label
			if model.Tier != "" {
				label += " (" + model.Tier + ")"
			}
			if model.Quality != nil {
				if compact := model.Quality.Compact(); compact != "" {
					label += "  " + compact
				}
			}
			if model.Price != nil {
				label += "  " + model.Price.Compact()
			} else if model.Quality != nil && model.Quality.Price != nil {
				label += "  AA list " + model.Quality.Price.Compact()
			}
			writef(w, "  %s\n", label)
		}
	}
	if catalog.HasQuality() {
		writef(w, "\n%s\n", quality.Attribution)
	}
}

// harnessStatus says whether discovery found the harness binary.
func harnessStatus(choice tui.HarnessChoice) string {
	switch {
	case !choice.Checked:
		return "unknown"
	case choice.Installed:
		return "installed"
	default:
		return "not installed"
	}
}
