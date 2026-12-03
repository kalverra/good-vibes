package orchestrate

import (
	"fmt"
	"maps"
	"sync"
	"time"

	"github.com/kalverra/good-vibes/internal/harness"
	"github.com/kalverra/good-vibes/internal/herdr"
)

// limits are the budget fields every event carries.
type limits struct {
	MaxRounds      int
	Attempt        int
	VerifyFails    int
	MaxVerifyFails int
}

// recorder owns one lane's progress record, usage window, events, and saves. It
// reads the lane's cursor and budgets at send time, so an event never carries
// another lane's position or an old verify count.
type recorder struct {
	r      *runner
	sink   progressSink
	lane   int           // scope.number: 0 for the run lane
	limits func() limits // round and verify budgets of the loop the lane is in

	// windowMu guards Cursor.InFlight and windowStarted. A save holds it across
	// the encode, so a reviewer's usage write cannot land in a half-saved
	// record. The order is r.mu then windowMu: Record and RecordTurn take only
	// windowMu, so the pair cannot deadlock.
	windowMu      sync.Mutex
	windowStarted time.Time
}

// newRecorder builds a recorder for one lane.
func newRecorder(r *runner, sink progressSink, lane int, budgets func() limits) *recorder {
	return &recorder{r: r, sink: sink, lane: lane, limits: budgets}
}

// Emit sends one event with this lane's common fields filled in.
func (c *recorder) Emit(kind EventKind, mutate func(*Event)) {
	c.r.eventMu.Lock()
	defer c.r.eventMu.Unlock()
	if c.r.opts.Observer == nil {
		return
	}
	lim := c.limits()
	cur := c.sink.cursor()
	event := Event{
		Kind:           kind,
		At:             c.r.opts.Now(),
		RunID:          c.r.run.ID,
		Change:         c.r.opts.Slug,
		Mode:           c.r.run.Profile,
		Phase:          cur.Phase,
		Task:           cur.Task,
		TaskText:       cur.TaskText,
		Round:          cur.Round,
		MaxRounds:      lim.MaxRounds,
		Attempt:        lim.Attempt,
		VerifyFails:    lim.VerifyFails,
		MaxVerifyFails: lim.MaxVerifyFails,
		Lane:           c.lane,
	}
	if mutate != nil {
		mutate(&event)
	}
	c.r.opts.Observer.Observe(event)
}

// Progress sends this lane's position to the display and then an event.
func (c *recorder) Progress() {
	c.r.eventMu.Lock()
	c.r.display.Progress(c.Event())
	c.r.eventMu.Unlock()
	c.Emit(EventProgress, nil)
}

// Event is the display view of this lane.
func (c *recorder) Event() herdr.Event {
	lim := c.limits()
	cur := c.sink.cursor()
	return herdr.Event{
		Change:    c.r.opts.Slug,
		Run:       c.r.run.ID,
		Mode:      c.r.run.Profile,
		Phase:     cur.Phase,
		PhaseName: c.r.phaseName(cur.Phase),
		Task:      cur.Task,
		TaskText:  cur.TaskText,
		Round:     cur.Round,
		MaxRounds: lim.MaxRounds,
	}
}

// Save writes this lane's progress into the run record and encodes it. It sends
// the state trigger after releasing both locks, so a display reload never runs
// under them.
func (c *recorder) Save() error { return c.save(nil, true) }

// SaveWith applies mutate to the cursor and saves in one hold of the run lock,
// so no other save or check update can land between the write and the encode.
// It sends no state trigger: check rows and turn steps are already on their own
// events, and a verify would otherwise reload a display once per check.
func (c *recorder) SaveWith(mutate func(*Cursor)) error { return c.save(mutate, false) }

// Update applies mutate to the cursor under the run lock without saving.
func (c *recorder) Update(mutate func(*Cursor)) {
	c.r.mu.Lock()
	defer c.r.mu.Unlock()
	mutate(c.sink.cursor())
}

// save holds the run lock, then the window lock, refreshes the open window's
// duration, copies the lane into the record, and encodes it. Holding windowMu
// across the encode makes "do not save while reviewers record usage" a lock
// rather than a comment. notify sends the state trigger after both locks are
// released.
func (c *recorder) save(mutate func(*Cursor), notify bool) error {
	c.r.mu.Lock()
	cur := c.sink.cursor()
	if mutate != nil {
		mutate(cur)
	}
	c.windowMu.Lock()
	c.refreshWindowLocked(cur)
	err := c.sink.put(c.r.run)
	if err == nil {
		err = c.r.runs.Save(c.r.run)
	}
	c.windowMu.Unlock()
	c.r.mu.Unlock()
	if err == nil && notify {
		c.Emit(EventState, nil)
	}
	return err
}

// BeginWindow starts an in-flight usage window for one task.
func (c *recorder) BeginWindow() {
	c.windowMu.Lock()
	defer c.windowMu.Unlock()
	c.windowStarted = c.r.opts.Now()
	c.sink.cursor().InFlight = &Usage{}
}

// CloseWindow closes the active task window, sets its duration from the start
// time, clears InFlight, and returns the closed usage.
func (c *recorder) CloseWindow() Usage {
	c.windowMu.Lock()
	defer c.windowMu.Unlock()
	cur := c.sink.cursor()
	inFlight := cur.InFlight
	if inFlight == nil {
		return Usage{}
	}
	if !c.windowStarted.IsZero() {
		inFlight.DurationMS = max(c.r.opts.Now().Sub(c.windowStarted), 0).Milliseconds()
	}
	closed := *inFlight
	cur.InFlight = nil
	c.windowStarted = time.Time{}
	return closed
}

// ClearWindow clears any active in-flight window without saving it.
func (c *recorder) ClearWindow() {
	c.windowMu.Lock()
	defer c.windowMu.Unlock()
	c.windowStarted = time.Time{}
	c.sink.cursor().InFlight = nil
}

// Record folds one harness usage delta into the active window under a model
// bucket.
func (c *recorder) Record(role, model string, usage harness.Usage) {
	c.windowMu.Lock()
	defer c.windowMu.Unlock()
	if inFlight := c.sink.cursor().InFlight; inFlight != nil {
		inFlight.Record(role, model, usage)
	}
}

// RecordTurn records one turn's wall-clock time against its role.
func (c *recorder) RecordTurn(role string, duration time.Duration) {
	c.windowMu.Lock()
	defer c.windowMu.Unlock()
	if inFlight := c.sink.cursor().InFlight; inFlight != nil {
		inFlight.RecordTurn(role, duration)
	}
}

// RecordVerify records one gate's wall-clock time in the active window.
func (c *recorder) RecordVerify(duration time.Duration) {
	c.windowMu.Lock()
	defer c.windowMu.Unlock()
	if inFlight := c.sink.cursor().InFlight; inFlight != nil {
		inFlight.RecordVerify(duration)
	}
}

// refreshInto refreshes this lane's open window and copies only that window into
// the run record's lane entry. Another lane's goroutine writes the rest of its
// cursor without the run lock, so the window is all a stop may copy. The caller
// holds r.mu.
func (c *recorder) refreshInto(run *Run) {
	c.windowMu.Lock()
	defer c.windowMu.Unlock()
	cur := c.sink.cursor()
	c.refreshWindowLocked(cur)
	if c.lane == 0 {
		// The run lane's cursor is the run record's cursor.
		return
	}
	if run.Group == nil || c.lane > len(run.Group.Lanes) {
		return
	}
	run.Group.Lanes[c.lane-1].InFlight = cloneUsage(cur.InFlight)
}

// Stop marks this lane stopped, saves it, and halts the run. The halt refreshes
// every live lane's window into the run record and sends EventStopped from this
// lane, so the event names the lane that asked.
func (c *recorder) Stop(reason string) error {
	c.sink.setStatus(LaneStopped)
	saveErr := c.Save()
	err := c.r.halt(reason, c)
	if saveErr != nil {
		return fmt.Errorf("%w (and lane save failed: %w)", err, saveErr)
	}
	return err
}

// cloneUsage copies a usage window and its per-role entries.
func cloneUsage(usage *Usage) *Usage {
	if usage == nil {
		return nil
	}
	clone := *usage
	clone.Roles = maps.Clone(usage.Roles)
	return &clone
}

// windowOpen reports whether an in-flight window is open.
func (c *recorder) windowOpen() bool {
	c.windowMu.Lock()
	defer c.windowMu.Unlock()
	return c.sink.cursor().InFlight != nil
}

// refreshWindowLocked sets the open window's duration from the wall clock. The
// caller holds windowMu.
func (c *recorder) refreshWindowLocked(cur *Cursor) {
	if cur.InFlight != nil && !c.windowStarted.IsZero() {
		cur.InFlight.DurationMS = max(c.r.opts.Now().Sub(c.windowStarted), 0).Milliseconds()
	}
}
