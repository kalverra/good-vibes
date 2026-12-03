package orchestrate

import (
	"io"
	"os"
	"time"

	"github.com/kalverra/good-vibes/internal/harness"
)

// WindowTestHelper exposes lane window lifecycle operations to tests.
type WindowTestHelper struct {
	r *runner
	l *lane
}

// SetWarmer injects a fake warm-ahead implementation into a run's options.
// Production runs leave it nil so each lane's Herdr runner owns the calls.
func SetWarmer(opts *Options, w any) {
	if fake, ok := w.(warmer); ok {
		opts.warmer = fake
	}
}

// NewWindowTestHelper constructs a test helper backed by a lane with the provided clock.
func NewWindowTestHelper(projectDir string, now func() time.Time) *WindowTestHelper {
	if projectDir == "" {
		projectDir = os.TempDir()
	}
	opts := Options{
		ProjectDir: projectDir,
		Now:        now,
		Stdout:     io.Discard,
	}
	r := &runner{
		run: &Run{
			ID:   "20261104T120000Z-test",
			Slug: "test-slug",
		},
		runs:    NewStore(projectDir),
		opts:    opts,
		display: newDisplay(opts),
	}
	r.seq = newRunLane(r, nil, nil)
	return &WindowTestHelper{r: r, l: r.seq}
}

// BeginTask starts a task window.
func (h *WindowTestHelper) BeginTask() {
	h.l.beginTask()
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
	h.l.addRoleUsage(role, u.Model, u)
}

// AddRoleDuration records a role turn duration against the window.
func (h *WindowTestHelper) AddRoleDuration(role string, d time.Duration) {
	h.l.addRoleDuration(role, d)
}

// AddVerifyDuration records a gate duration against the window.
func (h *WindowTestHelper) AddVerifyDuration(d time.Duration) {
	h.l.addVerifyDuration(d)
}

// Save persists the lane and run record.
func (h *WindowTestHelper) Save() error {
	return h.l.save()
}

// Stop stops the runner and persists the run record.
func (h *WindowTestHelper) Stop(reason string) error {
	return h.r.runRecorder().Stop(reason)
}

// LoadPersisted reloads the run record from the store.
func (h *WindowTestHelper) LoadPersisted() (*Run, error) {
	return h.r.runs.Load(h.r.run.ID)
}

// InFlight returns the open in-flight window.
func (h *WindowTestHelper) InFlight() *Usage {
	return h.l.cur().InFlight
}
