package tui

import (
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/orchestrate"
	"github.com/kalverra/good-vibes/internal/runview"
)

// Run styles the start screen offers.
const (
	// StyleSingle is one interactive harness session. It is the empty name so
	// it can never collide with an orchestrated style name.
	StyleSingle = orchestrate.StyleSingle
	// StyleOrchestrated is the worker and reviewer loop.
	StyleOrchestrated = orchestrate.StyleOrchestrated
)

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
	// Pair is the worker and reviewers the run started from, with its source.
	// Nil means the run uses the plain implement roles.
	Pair *orchestrate.PairRecord
	// FinalConfig is the chosen start style's final-gate config. Nil uses the base config.
	FinalConfig *config.FinalConfig
	// Teams is how many phases of a parallel group the run may start at once.
	Teams int
	// Plan is the edited resume plan. Nil for a new run.
	Plan *orchestrate.ResumePlan
}

// Resume stages for ResumeInfo.Stage.
const (
	// StageFinalGate indicates the run is paused in the final gate.
	StageFinalGate = orchestrate.ResumeStageFinalGate
	// StageIntegration indicates the run is paused in parallel-group integration.
	StageIntegration = orchestrate.ResumeStageIntegration
)

// ResumeInfo describes the run a start screen is continuing.
type ResumeInfo struct {
	ID         string
	Phase      int
	Task       int
	Round      int
	Stage      string
	StopReason string
	// DocsPass reports whether the resume's final gate runs the docs review.
	DocsPass bool
	// View is the loaded run a resume continues: completed phase outcomes,
	// durations, spend, and run totals. It is nil when the run could not be
	// read, and the start screen falls back to the saved position.
	View *runview.View
}
