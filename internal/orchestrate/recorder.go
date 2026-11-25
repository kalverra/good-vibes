package orchestrate

import "github.com/kalverra/good-vibes/internal/herdr"

// limits are the budget fields every event carries.
type limits struct {
	MaxRounds      int
	Attempt        int
	VerifyFails    int
	MaxVerifyFails int
}

// progressSink is where a recorder reads its cursor. Only it differs by lane
// kind: the run record for the run lane, a lane record for a group lane.
type progressSink interface {
	cursor() *Cursor
}

// recorder builds one lane's events and sends its display updates. It reads the
// lane's cursor and budgets at send time, so an event never carries another
// lane's position or an old verify count.
type recorder struct {
	r      *runner
	sink   progressSink
	lane   int           // scope.number: 0 for the run lane
	limits func() limits // round and verify budgets of the loop the lane is in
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
