package orchestrate

// Step kinds name the orchestrated turn a harness request serves. The harness
// package carries a Step without interpreting it, so a fake harness can tell
// turns apart without reading the prompt.
const (
	// StepTask is a worker turn for one task, including a gate-fix retry.
	StepTask = "task"
	// StepPhaseFix is a worker turn that fixes a phase review's issues.
	StepPhaseFix = "phase-fix"
	// StepIntegrate is a worker turn that resolves a group's merge or verify
	// problem.
	StepIntegrate = "integrate"
	// StepHandoff is the binary assembling a phase handoff and having it
	// checked. No harness turn serves it, but a board still shows the step.
	StepHandoff = "handoff"
	// StepFinalFix is a worker turn that fixes the final gate.
	StepFinalFix = "final-fix"
	// StepCloseout is a worker turn that drafts the close-out after the final
	// gate approves.
	StepCloseout = "closeout"
	// StepTaskReview is a reviewer turn on one task.
	StepTaskReview = "task-review"
	// StepPhaseReview is a reviewer turn on a whole phase.
	StepPhaseReview = "phase-review"
	// StepHandoffReview is a reviewer turn on a phase handoff.
	StepHandoffReview = "handoff-review"
	// StepFinalReview is a reviewer turn on the whole change.
	StepFinalReview = "final-review"
	// StepVerify is the gate running its checks. No harness turn serves it, but
	// a board can still show the wait.
	StepVerify = "verify"
)
