package orchestrate

import "fmt"

type scopeKind int

const (
	scopeRun scopeKind = iota
	scopePhase
	scopeLane
	scopeTask
)

// Scope specifies the slice of an orchestrated run to aggregate usage for.
// Run, phase, and task scopes skip landed lanes because their spend is already
// folded into the run's phase checkpoints. Lane scope includes a landed lane's
// own totals. Task scope counts task checkpoints only and ignores in-flight
// windows.
type Scope struct {
	kind scopeKind
	num  int
}

// RunScope sums the spend for the entire run: saved checkpoints plus every
// unlanded lane, the run cursor's open window, the draft close-out turn, and the
// final gate's spend not yet in a checkpoint, all of which belong to the run
// alone.
func RunScope() Scope {
	return Scope{kind: scopeRun}
}

// PhaseScope sums the spend for one design phase. It includes in-flight
// windows whose cursor belongs to that phase.
func PhaseScope(phase int) Scope {
	return Scope{kind: scopePhase, num: phase}
}

// LaneScope returns the spend for one parallel group lane by its 0-based index,
// including a lane that has already landed.
func LaneScope(index int) Scope {
	return Scope{kind: scopeLane, num: index}
}

// TaskScope returns the spend for one task by its 1-based global task number.
// It counts task checkpoints only, never in-flight windows.
func TaskScope(global int) Scope {
	return Scope{kind: scopeTask, num: global}
}

// taskCheckpointName formats the checkpoint name for a task.
func taskCheckpointName(global int) string {
	return fmt.Sprintf("task-%d", global)
}

// unlandedLanes returns the slice of lanes in a group that have not yet landed
// into the run worktree. Landed lanes are excluded. If no group exists or all
// lanes have landed, unlandedLanes returns nil.
func (run *Run) unlandedLanes() []LaneState {
	if run == nil || run.Group == nil {
		return nil
	}
	if run.Group.Landed < 0 {
		return run.Group.Lanes
	}
	if run.Group.Landed >= len(run.Group.Lanes) {
		return nil
	}
	return run.Group.Lanes[run.Group.Landed:]
}

// Usage sums the spend of every checkpoint a lane wrote, including the
// handoff that folds into its last checkpoint, and keeps the per-role split.
// Turns that ran after the last checkpoint and are still in flight count too,
// so a landing never loses work a person can already see.
func (lane LaneState) Usage() Usage {
	var totals Usage
	for _, checkpoint := range lane.Checkpoints {
		totals = totals.Add(checkpoint.Usage)
	}
	if inFlight := lane.InFlight; inFlight != nil {
		totals = totals.Add(*inFlight)
	}
	return totals
}

// Usage returns the aggregated spend, active time, and tokens for the given
// scope. It is the one rollup for a run, phase, lane, or task, and it holds the
// rules: a landed lane's spend is already in the run's checkpoints, an open
// in-flight window counts only where the scope owns it, and unknown cost adds
// nothing.
func (run *Run) Usage(scope Scope) Usage {
	if run == nil {
		return Usage{}
	}
	switch scope.kind {
	case scopeRun:
		var total Usage
		for _, cp := range run.Checkpoints {
			total = total.Add(cp.Usage)
		}
		for _, lane := range run.unlandedLanes() {
			total = total.Add(lane.Usage())
		}
		if run.InFlight != nil {
			total = total.Add(*run.InFlight)
		}
		// The draft close-out turn belongs to the run, not to a phase, lane, or
		// task. It is the one place that spend is counted.
		if run.Closeout != nil {
			total = total.Add(run.Closeout.Usage)
		}
		// The final gate's spend that no checkpoint holds yet also belongs to
		// the run alone. Approval moves it into a checkpoint.
		if run.Gate != nil {
			total = total.Add(run.Gate.Spent)
		}
		return total

	case scopePhase:
		var total Usage
		for _, cp := range run.Checkpoints {
			if cp.Phase == scope.num {
				total = total.Add(cp.Usage)
			}
		}
		for _, lane := range run.unlandedLanes() {
			for _, cp := range lane.Checkpoints {
				if cp.Phase == scope.num {
					total = total.Add(cp.Usage)
				}
			}
			if lane.Phase == scope.num && lane.InFlight != nil {
				total = total.Add(*lane.InFlight)
			}
		}
		if run.Phase == scope.num && run.InFlight != nil {
			total = total.Add(*run.InFlight)
		}
		return total

	case scopeLane:
		if run.Group == nil || scope.num < 0 || scope.num >= len(run.Group.Lanes) {
			return Usage{}
		}
		return run.Group.Lanes[scope.num].Usage()

	case scopeTask:
		target := taskCheckpointName(scope.num)
		var total Usage
		for _, cp := range run.Checkpoints {
			if cp.Name == target {
				total = total.Add(cp.Usage)
			}
		}
		for _, lane := range run.unlandedLanes() {
			for _, cp := range lane.Checkpoints {
				if cp.Name == target {
					total = total.Add(cp.Usage)
				}
			}
		}
		return total

	default:
		return Usage{}
	}
}
