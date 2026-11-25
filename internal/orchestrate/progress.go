package orchestrate

import (
	"errors"
	"fmt"
	"path/filepath"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/gitx"
)

// progressSink is where a recorder keeps its cursor and saves it. Only it
// differs by lane kind: the run record for the run lane, a lane record for a
// group lane.
type progressSink interface {
	// cursor is the lane's position, sessions, and checkpoints.
	cursor() *Cursor
	// setStatus records a lane status. The run record ignores it.
	setStatus(string)
	// put copies the sink's live state into the run record. The recorder calls
	// it while it holds the runner's lock.
	put(run *Run) error
}

// laneBranch is the progress a lane keeps outside the recorder. Branch, base,
// head, commit, and the command environment are not recording.
type laneBranch interface {
	// branch is the lane's branch.
	branch() string
	// base is the commit the lane branched from.
	base() string
	// head is the commit the branch should point at now.
	head() string
	// commit turns approved checkpoints into commits, or leaves them to landing.
	commit() error
	// envProfile is the saved environment for the lane's commands.
	envProfile() []string
	// setEnvProfile saves the environment for the lane's commands.
	setEnvProfile([]string)
}

// laneStore is everything a lane saves: the recorder's sink and the branch
// data the lane reads for itself.
type laneStore interface {
	progressSink
	laneBranch
}

// runProgress is the run record's progress. It reads r.run on every call, so a
// replaced run record is never stale.
type runProgress struct {
	r *runner
}

func (p *runProgress) cursor() *Cursor { return &p.r.run.Cursor }
func (p *runProgress) branch() string  { return p.r.run.Branch }
func (p *runProgress) base() string    { return p.r.run.Base }
func (p *runProgress) head() string {
	if p.r.run.BranchHead != "" {
		return p.r.run.BranchHead
	}
	return p.r.run.Base
}

// setStatus is a no-op: the run record has its own status.
func (p *runProgress) setStatus(string) {}

// put is a no-op: the run record's cursor is the sink's cursor.
func (p *runProgress) put(*Run) error { return nil }

// commit writes real commits when implement.commit asks for them.
func (p *runProgress) commit() error { return p.r.materialize() }

// envProfile is the run's saved command environment.
func (p *runProgress) envProfile() []string { return p.r.run.EnvProfile }

// setEnvProfile saves the run's command environment.
func (p *runProgress) setEnvProfile(profile []string) {
	p.r.run.EnvProfile = append([]string(nil), profile...)
}

// groupProgress is one lane record's progress inside Run.Group.Lanes. A group
// lane only lives while Run.Group is set: landing clears the group after the
// last lane lands, so base and head can read it directly.
type groupProgress struct {
	r     *runner
	index int
	state *LaneState
}

func (p *groupProgress) cursor() *Cursor { return &p.state.Cursor }
func (p *groupProgress) branch() string  { return p.state.Branch }
func (p *groupProgress) base() string    { return p.r.run.Group.Base }
func (p *groupProgress) head() string    { return p.r.run.Group.Base }

// setStatus records the lane far enough for a resume to see it.
func (p *groupProgress) setStatus(status string) { p.state.Status = status }

// put copies the lane state into the run record. The recorder holds the run
// lock, so a concurrent save cannot write a half-updated lane.
func (p *groupProgress) put(run *Run) error {
	if run.Group == nil || p.index < 0 || p.index >= len(run.Group.Lanes) {
		return errors.New("save lane: run has no group lane to save")
	}
	run.Group.Lanes[p.index] = cloneLaneState(*p.state)
	return nil
}

// commit leaves commits to landing, which writes one per phase.
func (p *groupProgress) commit() error { return nil }

// envProfile is the lane's saved command environment.
func (p *groupProgress) envProfile() []string { return p.state.EnvProfile }

// setEnvProfile saves the lane's command environment.
func (p *groupProgress) setEnvProfile(profile []string) {
	p.state.EnvProfile = append([]string(nil), profile...)
}

// laneScope names a lane among the others in its run.
type laneScope struct {
	// number is the 1-based row in Run.Group.Lanes, or 0 for the run lane.
	number int
	// tag is "p<phase>" for a group lane, or "" for the run lane.
	tag string
	// parallel reports that sibling phases run beside this lane.
	parallel bool
}

// newGroupLane builds one phase's lane on its own worktree and resolves its
// lineup and adapters.
func newGroupLane(
	r *runner,
	index int,
	state *LaneState,
	worktree *gitx.Worktree,
	roles Roles,
) (*lane, error) {
	store := &groupProgress{r: r, index: index, state: state}
	l := &lane{
		r:     r,
		store: store,
		scope: laneScope{
			number:   index + 1,
			tag:      fmt.Sprintf("p%d", state.Phase),
			parallel: r.teams() > 1,
		},
		worktree: worktree,
		changes:  change.NewStore(filepath.Join(worktree.Dir, r.opts.Config.Change.Dir)),
		// Seed the lineup the saved sessions belong to, so useRoles only
		// clears them when the phase's planned lineup really changed.
		roles:  roles,
		warmer: r.opts.warmer,
	}
	l.rec = newRecorder(r, store, l.scope.number, l.limits)
	if err := l.useRoles(roles); err != nil {
		return nil, err
	}
	return l, nil
}

// materialize writes real commits when implement.commit asks for them. A run
// lane replays its own checkpoints; group lanes leave commits to landing. The
// caller saves the run under its lock, so this never calls Store.Materialize.
func (r *runner) materialize() error {
	mode := r.opts.Config.Implement.Commit
	if mode != config.CommitUnsigned && mode != config.CommitSign {
		return nil
	}
	_, err := Materialize(r.worktree, r.run, MaterializeOptions{
		Per:  PerTask,
		Sign: mode == config.CommitSign,
	})
	if err != nil {
		return fmt.Errorf("write commit: %w", err)
	}
	return nil
}
