package orchestrate

import (
	"context"
	"time"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/herdr"
	herdrrunner "github.com/kalverra/good-vibes/internal/runner"
)

// wallCloseTimeout bounds closing a run's open agent panes at completion.
const wallCloseTimeout = 5 * time.Second

// grid returns the run's shared slot grid, if one was opened. The lock keeps a
// parallel lane's first resolve from racing the save that published it.
func (r *runner) grid() *herdrrunner.Grid {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.wallGrid
}

// closeWall closes every open agent pane when a run completes cleanly. A stop
// keeps its panes open, so a person can see where the run stopped.
func (r *runner) closeWall(ctx context.Context) {
	grid := r.grid()
	if grid == nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, wallCloseTimeout)
	defer cancel()
	grid.Close(ctx)
}

// ensureWall opens the run's wall once in the Herdr desktop app, saves it on
// the run record, and creates the shared Grid for every lane runner. A failure
// warns once and leaves the grid nil, so agents start as sub-agents; a display
// failure never stops a run.
func (r *runner) ensureWall(ctx context.Context) {
	if r.opts.Config.Implement.Runner != config.RunnerHerdr {
		return
	}
	if herdr.Detect(r.opts.Environ).Kind != herdr.TargetCore {
		return
	}
	r.mu.Lock()
	if r.wallTried {
		r.mu.Unlock()
		return
	}
	r.wallTried = true
	prev := r.run.Wall
	r.mu.Unlock()

	wallOpts := herdrrunner.WallOptions{
		Worktree: r.run.Worktree,
		RunID:    r.run.ID,
		Change:   r.opts.Slug,
		Environ:  r.opts.Environ,
	}
	wall, err := herdrrunner.OpenWall(ctx, wallOpts, prev)
	if err != nil {
		r.mu.Lock()
		hadWall := r.run.Wall != nil
		r.run.Wall = nil
		r.wallGrid = nil
		var saveErr error
		if hadWall {
			saveErr = r.runs.Save(r.run)
		}
		r.mu.Unlock()
		r.report("warning: open the run wall: %v", err)
		if saveErr != nil {
			r.report("warning: clear the run wall: %v", saveErr)
		}
		return
	}
	if wall.Space == "" && wall.Tab == "" && wall.RunPane == "" && len(wall.Slots) == 0 {
		return
	}
	grid := herdrrunner.NewGrid(wall, wallOpts, func(updated herdrrunner.Wall) error {
		r.mu.Lock()
		r.run.Wall = &updated
		err := r.runs.Save(r.run)
		r.mu.Unlock()
		return err
	})
	r.mu.Lock()
	r.run.Wall = &wall
	r.wallGrid = grid
	saveErr := r.runs.Save(r.run)
	r.mu.Unlock()
	if saveErr != nil {
		r.report("warning: save the run wall: %v", saveErr)
	}
}
