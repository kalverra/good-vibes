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
type Scope struct {
	kind scopeKind
	num  int
}

// RunScope sums the spend for the entire run.
func RunScope() Scope {
	return Scope{kind: scopeRun}
}

// PhaseScope sums the spend for one design phase.
func PhaseScope(phase int) Scope {
	return Scope{kind: scopePhase, num: phase}
}

// LaneScope returns the spend for one parallel group lane by its 0-based index.
func LaneScope(index int) Scope {
	return Scope{kind: scopeLane, num: index}
}

// TaskScope returns the spend for one task by its 1-based global task number.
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

// Usage returns the aggregated spend, active time, and tokens for the given scope.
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
