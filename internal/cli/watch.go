package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/kalverra/good-vibes/internal/orchestrate"
	"github.com/kalverra/good-vibes/internal/runview"
	"github.com/kalverra/good-vibes/internal/watch"
)

// watchCmd renders a live, read-only view of one run.
func (c *command) watchCmd() *cobra.Command {
	var once bool
	var interval time.Duration
	var lines int
	var width int
	var runID string
	cmd := &cobra.Command{
		Use:   "watch [slug]",
		Short: "Watch a run in a live dashboard",
		Long: "Shows phase, task, round, verify, reviews, and the log tail. With no slug,\n" +
			"follows the only unfinished run. It never changes a run.",
		Example: `good-vibes watch rate-limit-api
good-vibes watch --once
good-vibes watch --run 20261102-150405-rate-limit-api`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			loaded, dir, err := c.load()
			if err != nil {
				return err
			}
			if interval <= 0 {
				return errors.New("--interval must be greater than zero")
			}
			if lines < 1 {
				return errors.New("--lines must be at least 1")
			}
			if width < 20 {
				return errors.New("--width must be at least 20")
			}

			runs := orchestrate.NewStore(dir)
			run, err := resolveWatchRun(runs, args, runID)
			if err != nil {
				return err
			}

			tty := isTerminal(c.app.Stdout)
			animate := !once && tty
			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt)
			defer stop()
			if animate {
				_, _ = fmt.Fprint(c.app.Stdout, "\x1b[?25l")
				defer func() { _, _ = fmt.Fprint(c.app.Stdout, "\x1b[?25h") }()
			}

			runDir := orchestrate.NewStore(dir).Dir(run.ID)
			for {
				view, err := runview.Load(loaded.Config, dir, run.Slug, run.ID)
				if err != nil {
					return err
				}
				tail := watch.LoadTail(runDir, lines)
				frame := watch.Render(view, tail, width, tty)
				if !animate {
					_, _ = fmt.Fprint(c.app.Stdout, frame)
					return nil
				}
				_, _ = fmt.Fprint(c.app.Stdout, "\x1b[H\x1b[2J", frame, "\nCtrl-C to quit\n")
				if view.Run.Status == orchestrate.Done {
					return nil
				}
				select {
				case <-ctx.Done():
					return nil
				case <-time.After(interval):
				}
			}
		},
	}
	cmd.Flags().BoolVar(&once, "once", false, "print one frame and exit")
	cmd.Flags().DurationVar(&interval, "interval", time.Second, "refresh interval")
	cmd.Flags().IntVar(&lines, "lines", 12, "log lines to show")
	cmd.Flags().IntVar(&width, "width", 100, "frame width in columns")
	cmd.Flags().StringVar(&runID, "run", "", "watch this run id instead of the newest")
	return cmd
}

// resolveWatchRun picks the run a watch follows. A run id selects that run. A
// slug selects its newest run; no slug accepts the only unfinished run and asks
// for a slug or id otherwise.
func resolveWatchRun(
	runs *orchestrate.Store,
	args []string,
	runID string,
) (*orchestrate.Run, error) {
	if runID != "" {
		if len(args) == 1 {
			return runs.Find(args[0], runID)
		}
		run, err := runs.Load(runID)
		if err != nil {
			return nil, fmt.Errorf("no run %q: %w", runID, err)
		}
		return run, nil
	}
	if len(args) == 1 {
		run, err := runs.Latest(args[0])
		if err != nil {
			if errors.Is(err, orchestrate.ErrNoRun) {
				return nil, fmt.Errorf(
					"change %q has no run; start one with `good-vibes implement %s --style orchestrated`",
					args[0],
					args[0],
				)
			}
			return nil, err
		}
		return run, nil
	}

	all, err := runs.List()
	if err != nil {
		return nil, err
	}
	var unfinished []*orchestrate.Run
	for _, run := range all {
		if run.Status != orchestrate.Done {
			unfinished = append(unfinished, run)
		}
	}
	switch len(unfinished) {
	case 0:
		return nil, errors.New("no unfinished runs to watch")
	case 1:
		return unfinished[0], nil
	default:
		var lines []string
		for _, run := range unfinished {
			lines = append(lines, fmt.Sprintf("  %s  %s  %s", run.ID, run.Slug, run.Status))
		}
		return nil, fmt.Errorf(
			"several runs are unfinished; pass a change slug or --run <id>:\n%s",
			strings.Join(lines, "\n"),
		)
	}
}

// isTerminal reports whether a writer is a character device, which is when a
// live redraw makes sense.
func isTerminal(w io.Writer) bool {
	file, ok := w.(*os.File)
	if !ok {
		return false
	}
	info, err := file.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}
