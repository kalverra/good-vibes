package orchestrate

import (
	"time"

	"github.com/kalverra/good-vibes/internal/harness"
)

// WindowTestHelper exposes lane window lifecycle operations to tests.
type WindowTestHelper struct {
	l *lane
}

// NewWindowTestHelper constructs a test helper backed by a lane with the provided clock.
func NewWindowTestHelper(now func() time.Time) *WindowTestHelper {
	r := &runner{
		run:  &Run{},
		opts: Options{Now: now},
	}
	return &WindowTestHelper{l: r.lane()}
}

// BeginTask starts a task window.
func (h *WindowTestHelper) BeginTask() {
	h.l.beginTask()
}

// BeginHandoff starts a handoff window.
func (h *WindowTestHelper) BeginHandoff() {
	h.l.beginHandoff()
}

// CloseWindow closes the active window and returns its usage.
func (h *WindowTestHelper) CloseWindow() Usage {
	return h.l.closeWindow()
}

// ClearTask clears any in-flight window.
func (h *WindowTestHelper) ClearTask() {
	h.l.clearTask()
}

// AddRoleUsage records a turn delta against the window.
func (h *WindowTestHelper) AddRoleUsage(role string, u harness.Usage) {
	h.l.addRoleUsage(role, u)
}

// AddRoleDuration records a role turn duration against the window.
func (h *WindowTestHelper) AddRoleDuration(role string, d time.Duration) {
	h.l.addRoleDuration(role, d)
}

// SnapshotInFlight updates the window duration from the clock.
func (h *WindowTestHelper) SnapshotInFlight() {
	h.l.snapshotInFlight()
}

// InFlight returns the open in-flight window.
func (h *WindowTestHelper) InFlight() *Usage {
	return h.l.cur().InFlight
}
