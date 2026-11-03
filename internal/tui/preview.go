package tui

import "github.com/kalverra/good-vibes/internal/orchestrate"

// StyleSingle is the run style for one interactive harness session. It is the
// empty name so it can never collide with a custom mode.
const StyleSingle = ""

// StyleChoice is one way to run a change: a single session or a mode.
type StyleChoice struct {
	// Name is StyleSingle or an orchestrated mode name.
	Name string
	// Label is the menu text.
	Label string
	// Roles is the default lineup for this style.
	Roles orchestrate.Roles
}

// Selection is how a person chose to start a change.
type Selection struct {
	// Style is StyleSingle or an orchestrated mode name.
	Style string
	// Roles is the lineup. A single session uses Worker only.
	Roles orchestrate.Roles
	// Roster is the lineup for every phase the run will cover. It is empty for
	// a single session and for a picker that edits one phase.
	Roster []orchestrate.PhaseLineup
}

// ResumeInfo describes the run a start screen is continuing.
type ResumeInfo struct {
	ID         string
	Phase      int
	Task       int
	Round      int
	StopReason string
}
