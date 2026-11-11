package orchestrate

import (
	"context"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/herdr"
	herdrrunner "github.com/kalverra/good-vibes/internal/runner"
)

// wall returns the run's wall, if one was opened. The lock keeps a parallel
// lane's first resolve from racing the save that published it.
func (r *runner) wall() *herdrrunner.Wall {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.run.Wall
}

// ensureWall opens the run's wall once in the Herdr desktop app and saves it on
// the run record. Every agent of every lane then starts in that wall. A failure
// warns once and leaves the wall empty, so agents start as today's sub-agents;
// a display failure never stops a run.
func (r *runner) ensureWall(ctx context.Context) {
	if r.opts.Config.Implement.Runner != config.RunnerHerdr {
		return
	}
	if herdr.Detect(r.opts.Environ).Kind != herdr.TargetCore {
		return
	}
	if len(r.opts.WatchCommand) == 0 {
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

	wall, err := herdrrunner.OpenWall(ctx, herdrrunner.WallOptions{
		Worktree: r.run.Worktree,
		Project:  r.opts.ProjectDir,
		RunID:    r.run.ID,
		Change:   r.opts.Slug,
		Watch:    r.opts.WatchCommand,
		Environ:  r.opts.Environ,
	}, prev)
	if err != nil {
		r.mu.Lock()
		hadWall := r.run.Wall != nil
		r.run.Wall = nil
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
	if wall.Space == "" && wall.Tab == "" && wall.Terminal == "" {
		return
	}
	r.mu.Lock()
	r.run.Wall = &wall
	saveErr := r.runs.Save(r.run)
	r.mu.Unlock()
	if saveErr != nil {
		r.report("warning: save the run wall: %v", saveErr)
	}
}
