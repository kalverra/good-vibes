package orchestrate

import (
	"context"
	"time"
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
	EventApproved      EventKind = "approved"
	EventFeedback      EventKind = "feedback"
	EventHandoffStart  EventKind = "handoff-started"
	EventHandoffDone   EventKind = "handoff-done"
	EventLog           EventKind = "log"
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
