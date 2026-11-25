package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"time"

	"github.com/charmbracelet/x/term"
	"github.com/spf13/cobra"

	"github.com/kalverra/good-vibes/internal/orchestrate"
	"github.com/kalverra/good-vibes/internal/runview"
	"github.com/kalverra/good-vibes/internal/watch"
)

// defaultWatchWidth is the frame width when a terminal does not report one.
const defaultWatchWidth = 100

// watchFrame is one tick of the watch loop: the run view and its log tail.
type watchFrame struct {
	view *runview.View
	tail watch.Tail
}

// watchSettings configures one watcher's loop.
type watchSettings struct {
	// animate redraws in place and retries a failed load. A still watcher
	// prints one frame and returns.
	animate bool
	// hold keeps drawing after the run is done instead of exiting.
	hold     bool
	interval time.Duration
	width    int
	color    bool
	// environ names the host so the frame shows an agent-focus command only
	// where the multiplexer supports one.
	environ []string
}

// watchCmd renders a live, read-only view of one run.
func (c *command) watchCmd() *cobra.Command {
	var once bool
	var hold bool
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
good-vibes watch --hold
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
			if width != 0 && width < 20 {
				return errors.New("--width must be at least 20")
			}

			runs := orchestrate.NewStore(dir)
			run, err := resolveWatchRun(runs, args, runID)
			if err != nil {
				return err
			}

			tty := isTerminal(c.app.Stdout)
			if width == 0 {
				width = watchWidth(c.app.Stdout, tty)
			}
			animate := !once && tty
			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt)
			defer stop()
			if animate {
				_, _ = fmt.Fprint(c.app.Stdout, "\x1b[?25l")
				defer func() { _, _ = fmt.Fprint(c.app.Stdout, "\x1b[?25h") }()
			}

			runDir := runs.Dir(run.ID)
			load := func() (watchFrame, error) {
				view, err := runview.Load(loaded.Config, dir, run.Slug, run.ID)
				if err != nil {
					return watchFrame{}, err
				}
				return watchFrame{view: view, tail: watch.LoadTail(runDir, lines)}, nil
			}
			return watchLoop(ctx, c.app.Stdout, load, watchSettings{
				animate:  animate,
				hold:     hold,
				interval: interval,
				width:    width,
				color:    tty,
				environ:  c.app.Environ,
			})
		},
	}
	cmd.Flags().BoolVar(&once, "once", false, "print one frame and exit")
	cmd.Flags().BoolVar(&hold, "hold", false, "keep the last frame after the run is done")
	cmd.Flags().DurationVar(&interval, "interval", time.Second, "refresh interval")
	cmd.Flags().IntVar(&lines, "lines", 12, "log lines to show")
	cmd.Flags().IntVar(&width, "width", 0, "frame width in columns (default: the terminal's)")
	cmd.Flags().StringVar(&runID, "run", "", "watch this run id instead of the newest")
	return cmd
}

// watchLoop draws frames until the run finishes, or until ctx ends. With hold,
// a finished run keeps its frame and the loop waits for Ctrl-C or a kill. An
// animated watcher renders a failed load as one line and retries on the next
// tick, so a brief write race never closes the pane.
func watchLoop(
	ctx context.Context,
	out io.Writer,
	load func() (watchFrame, error),
	settings watchSettings,
) error {
	for {
		frame, err := load()
		if err != nil {
			if !settings.animate {
				return err
			}
			_, _ = fmt.Fprint(
				out,
				"\x1b[H\x1b[2J",
				watch.RenderError(err, settings.width),
				"\nCtrl-C to quit\n",
			)
		} else {
			text := watch.Render(
				frame.view,
				frame.tail,
				settings.width,
				settings.color,
				blockerOpenHint(settings.environ, frame.view.Blocker),
			)
			if !settings.animate {
				_, _ = fmt.Fprint(out, text)
				return nil
			}
			_, _ = fmt.Fprint(out, "\x1b[H\x1b[2J", text, "\nCtrl-C to quit\n")
			if frame.view.Run.Status == orchestrate.Done && !settings.hold {
				return nil
			}
		}
		// A cancel during the load ends the loop before the next tick, so the
		// timer race below cannot squeeze in one more load.
		select {
		case <-ctx.Done():
			return nil
		default:
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(settings.interval):
		}
	}
}

// watchWidth uses the terminal's width when it reports one, so a watch pane in
// a wall fits the pane it was given.
func watchWidth(out io.Writer, tty bool) int {
	if !tty {
		return defaultWatchWidth
	}
	file, ok := out.(*os.File)
	if !ok {
		return defaultWatchWidth
	}
	width, _, err := term.GetSize(file.Fd())
	if err != nil || width < 20 {
		return defaultWatchWidth
	}
	return width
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
