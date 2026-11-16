package tui

import "github.com/kalverra/good-vibes/internal/orchestrate"

// Run styles the start screen offers.
const (
	// StyleSingle is one interactive harness session. It is the empty name so
	// it can never collide with an orchestrated style.
	StyleSingle = ""
	// StyleOrchestrated is the worker and reviewer loop.
	StyleOrchestrated = "orchestrated"
)

// StyleChoice is one way to run a change: a single session or an orchestrated
// run with the current config or a named profile.
type StyleChoice struct {
	// Name is StyleSingle or StyleOrchestrated.
	Name string
	// Label is the menu text.
	Label string
	// Profile is the saved profile this choice uses. Empty uses the current
	// config.
	Profile string
	// Roles is the default lineup for this style.
	Roles orchestrate.Roles
	// Final is the final gate lineup when this style runs one. Nil leaves the
	// gate off.
	Final *orchestrate.FinalLineup
	// FinalPlan resolves the final gate for a roster. The start screen calls
	// it when a phase's cadence or lineup changes, so the gate follows the
	// agents the person picked. Nil leaves the gate to Final.
	FinalPlan func([]orchestrate.PhaseLineup) (*orchestrate.FinalLineup, error)
	// Roster is a prefilled lineup for every phase. The start screen uses it
	// instead of filling every phase from Roles. Empty falls back to Roles.
	Roster []orchestrate.PhaseLineup
	// Teams is how many phases of a parallel group this style runs at once.
	Teams int
}

// Selection is how a person chose to start a change.
type Selection struct {
	// Style is StyleSingle or StyleOrchestrated.
	Style string
	// Profile is the selected profile. Empty uses the current config.
	Profile string
	// Roles is the lineup. A single session uses Worker only.
	Roles orchestrate.Roles
	// Roster is the lineup for every phase the run will cover. It is empty for
	// a single session and for a picker that edits one phase.
	Roster []orchestrate.PhaseLineup
	// Final is the edited final gate lineup. Nil leaves the gate off.
	Final *orchestrate.FinalLineup
	// Teams is how many phases of a parallel group the run may start at once.
	Teams int
	// Plan is the edited resume plan. Nil for a new run.
	Plan *orchestrate.ResumePlan
}

// Resume stages for ResumeInfo.Stage.
const (
	// StageFinalGate indicates the run is paused in the final gate.
	StageFinalGate = "final gate"
	// StageIntegration indicates the run is paused in parallel-group integration.
	StageIntegration = "integration"
)

// ResumeInfo describes the run a start screen is continuing.
type ResumeInfo struct {
	ID         string
	Phase      int
	Task       int
	Round      int
	Stage      string
	StopReason string
}
