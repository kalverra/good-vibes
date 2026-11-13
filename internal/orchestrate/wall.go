package orchestrate

import (
	"context"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/herdr"
	herdrrunner "github.com/kalverra/good-vibes/internal/runner"
)

// grid returns the run's shared slot grid, if one was opened. The lock keeps a
// parallel lane's first resolve from racing the save that published it.
func (r *runner) grid() *herdrrunner.Grid {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.wallGrid
}

// wallSlotCount sizes the grid from the widest lineup in the roster or current
// roles times the widest parallel group. Zero lets OpenWall pick its default.
func (r *runner) wallSlotCount(todo *change.Todo) int {
	widest := 0
	if r.seq != nil && r.seq.roles.Worker.Harness != "" {
		widest = max(widest, 1+len(r.seq.roles.Reviewers))
	}
	for _, entry := range r.run.Roster {
		widest = max(widest, 1+len(entry.Reviewers))
	}
	if r.run.Final != nil {
		widest = max(widest, 1+len(r.run.Final.Reviewers))
	}
	if widest == 0 {
		return 0
	}
	parallel := 1
	if todo != nil {
		for _, group := range todo.Groups() {
			parallel = max(parallel, min(len(group.Phases), r.teams()))
		}
	}
	return widest * parallel
}

// ensureWall opens the run's wall once in the Herdr desktop app, saves it on
// the run record, and creates the shared Grid for every lane runner. A failure
// warns once and leaves the grid nil, so agents start as sub-agents; a display
// failure never stops a run.
func (r *runner) ensureWall(ctx context.Context, todo *change.Todo) {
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
		Slots:    r.wallSlotCount(todo),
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
	if wall.Space == "" && wall.Tab == "" && len(wall.Slots) == 0 {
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
