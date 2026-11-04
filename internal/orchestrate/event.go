package orchestrate

import (
	"context"
	"time"

	"github.com/kalverra/good-vibes/internal/harness"
)

// EventKind names one point in a run's life.
type EventKind string

// Run event kinds. They are the vocabulary a live display renders.
const (
	EventRunStarted    EventKind = "run-started"
	EventRoles         EventKind = "roles"
	EventPhaseStarted  EventKind = "phase-started"
	EventTaskStarted   EventKind = "task-started"
	EventProgress      EventKind = "progress"
	EventWorkerStarted EventKind = "worker-started"
	EventWorkerDone    EventKind = "worker-done"
	EventVerifyStarted EventKind = "verify-started"
	EventVerifyDone    EventKind = "verify-done"
	EventReviewStarted EventKind = "review-started"
	EventReviewDone    EventKind = "review-done"
	EventReviewSkipped EventKind = "review-skipped"
	EventApproved      EventKind = "approved"
	EventFeedback      EventKind = "feedback"
	EventHandoffStart  EventKind = "handoff-started"
	EventHandoffDone   EventKind = "handoff-done"
	EventLog           EventKind = "log"
	EventSession       EventKind = "session"
	EventUsage         EventKind = "usage"
	EventStopped       EventKind = "stopped"
	EventDone          EventKind = "done"
)

// AgentState is one agent's live state in a display.
type AgentState string

// Agent states. A display may show any of them beside a role.
const (
	AgentIdle    AgentState = "idle"
	AgentWorking AgentState = "working"
	AgentPassed  AgentState = "passed"
	AgentBlocked AgentState = "blocked"
	AgentFailed  AgentState = "failed"
)

// PlanPhase is one phase of a change's TODO as a live display sees it.
type PlanPhase struct {
	Number int
	Name   string
	Tasks  []PlanTask
}

// PlanTask is one task in a plan. An approved task may carry the duration and
// spend its checkpoint saved; a task from an older run carries neither.
type PlanTask struct {
	Text     string
	Done     bool
	Duration time.Duration
	CostUSD  float64
	HasCost  bool
}

// Event is one observation of a run. The runner fills the common position
// fields on every event; each kind adds its own.
type Event struct {
	Kind EventKind
	At   time.Time

	RunID  string
	Change string
	Mode   string

	Phase     int
	PhaseName string
	Task      int
	TaskText  string
	Round     int
	MaxRounds int
	// Attempt names the worker turn. VerifyFails and MaxVerifyFails are the
	// gate-failure budget for the loop the event came from.
	Attempt        int
	VerifyFails    int
	MaxVerifyFails int
	// Lane is the 1-based lane number in a parallel group, or 0 for a
	// sequential run and integration turns. A display uses it to keep one row
	// per running lane.
	Lane int

	// Plan is the change's TODO as the runner last saw it. It is attached to
	// every event so a display can show the whole run, not only its position.
	Plan []PlanPhase

	// Roles is the lineup in force when the event was sent.
	Roles Roles
	// Agent is 0 for the worker and 1..N for reviewers.
	Agent     int
	AgentRole Role
	State     AgentState

	// Detail is a short human-readable note for the event.
	Detail string
	// Log is one line of harness or runner output.
	Log string
	// Note is how to render Log on an EventLog.
	Note harness.NoteKind
	// Session is the harness conversation a display may open. It is set on
	// EventSession.
	Session string
	// Dir is the worktree a session runs in. It is set on EventSession.
	Dir string
	// Usage is a token and cost delta. It is set on EventUsage.
	Usage harness.Usage
	// Verify is "passed" or "failed: <reason>".
	Verify string
	// Blockers and Nits count a reviewer's findings.
	Blockers int
	Nits     int
}

// Observer receives run events. Observe must not block for long; a display
// sends to its own event loop and returns.
type Observer interface {
	Observe(Event)
}

// RoleRequest asks a person for the agents a phase should use.
type RoleRequest struct {
	Change    string
	Mode      string
	Phase     int
	PhaseName string
	MaxRounds int
	Current   Roles
}

// RolePicker chooses a lineup. A nil result keeps the current lineup.
type RolePicker func(ctx context.Context, req RoleRequest) (*Roles, error)
