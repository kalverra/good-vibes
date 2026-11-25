package cli

import (
	"time"

	"github.com/spf13/cobra"

	"github.com/kalverra/good-vibes/internal/analyze"
	"github.com/kalverra/good-vibes/internal/orchestrate"
)

func (c *command) analyzeCmd() *cobra.Command {
	var (
		jsonOut  bool
		full     bool
		since    string
		change   string
		runs     int
		minCount int
		minRuns  int
	)
	cmd := &cobra.Command{
		Use:   "analyze",
		Short: "Summarize review findings across finished runs",
		Long: "Reads the run folders under .good-vibes/runs and groups the findings that\n" +
			"say the same thing. The text view reports coverage, the top clusters, where\n" +
			"verify and task time went, and which speed levers the history supports.\n" +
			"--json emits the digest an agent reads, including every cluster's evidence,\n" +
			"the lever thresholds, and the repo's configured guards.\n" +
			"The command writes nothing to the repo.",
		Example: `good-vibes analyze
good-vibes analyze --since 30d
good-vibes analyze --change rate-limit-api --json
good-vibes analyze --runs 20 --json --full
good-vibes analyze --min-count 5 --min-runs 3`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			loaded, dir, err := c.load()
			if err != nil {
				return err
			}
			window, err := analyze.ParseSince(since)
			if err != nil {
				return err
			}
			now := time.Now()
			if c.app.Now != nil {
				now = c.app.Now()
			}
			digest, err := analyze.Build(orchestrate.NewStore(dir), analyze.Options{
				Now:        now,
				Since:      window,
				Change:     change,
				Limit:      runs,
				Full:       full,
				MinCount:   minCount,
				MinRuns:    minRuns,
				Config:     loaded.Config,
				ProjectDir: dir,
			})
			if err != nil {
				return err
			}
			if jsonOut {
				return analyze.WriteJSON(cmd.OutOrStdout(), digest)
			}
			return analyze.WriteText(cmd.OutOrStdout(), digest)
		},
	}
	cmd.Flags().BoolVar(&jsonOut, "json", false, "print the digest JSON instead of the text view")
	cmd.Flags().BoolVar(&full, "full", false, "include every finding in each cluster")
	cmd.Flags().StringVar(&since, "since", "", "only runs started within this window, such as 30d or 12h")
	cmd.Flags().StringVar(&change, "change", "", "only runs for this change slug")
	cmd.Flags().IntVar(&runs, "runs", 0, "only the newest N runs after the other filters")
	cmd.Flags().IntVar(&minCount, "min-count", 0, "findings a cluster needs to be recurring (default 3)")
	cmd.Flags().IntVar(&minRuns, "min-runs", 0, "runs a recurring cluster needs (default 2)")
	return cmd
}
