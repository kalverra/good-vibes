package runview

import (
	"fmt"
	"strings"
	"time"

	"github.com/kalverra/good-vibes/internal/orchestrate"
)

// Hold is one lane waiting in place. Kind is one of the orchestrate hold
// kinds: blocked, question, pre-check, or retry. Since and Until bound the
// wait, and Try and Of name a retry's place in its budget. A hold whose Until
// has passed reads as a stop.
type Hold struct {
	Kind  string
	Since time.Time
	Until time.Time
	Try   int
	Of    int
}

// Active reports whether the hold is still waiting at now. A hold with no
// deadline waits until the run saves another state.
func (h *Hold) Active(now time.Time) bool {
	if h == nil {
		return false
	}
	return h.Until.IsZero() || now.Before(h.Until)
}

// HoldHeading words a live hold for a heading line. It is empty when no lane
// holds or the first hold's deadline has passed.
func (v *View) HoldHeading(now time.Time) string {
	hold := v.liveHold(now)
	if hold == nil {
		return ""
	}
	switch hold.Kind {
	case orchestrate.HoldRetry:
		return hold.retryHeading()
	case orchestrate.HoldPreCheck:
		return hold.preCheckHeading(v.Blocker)
	default:
		return hold.blockedHeading(v.Blocker, now)
	}
}

// HoldAction words the recovery step for a live hold. It is empty for a retry,
// which finishes by itself, and when no lane holds.
func (v *View) HoldAction(now time.Time) string {
	hold := v.liveHold(now)
	if hold == nil {
		return ""
	}
	switch hold.Kind {
	case orchestrate.HoldRetry:
		return ""
	case orchestrate.HoldPreCheck:
		if v.Blocker != nil {
			return OneLine(v.Blocker.Remedy)
		}
		return ""
	default:
		return "Open the agent; the run continues by itself."
	}
}

// Held reports whether a lane is holding at now.
func (v *View) Held(now time.Time) bool {
	return v.liveHold(now) != nil
}

// HoldExpired reports whether a saved hold has passed its deadline. Such a
// hold reads as a stop, because the process that waited is gone.
func (v *View) HoldExpired(now time.Time) bool {
	if v == nil || v.Run == nil {
		return false
	}
	for _, saved := range runHolds(v.Run) {
		if saved.Until.IsZero() || now.Before(saved.Until) {
			continue
		}
		return true
	}
	return false
}

// liveHold returns the first hold still waiting at now, in design order.
func (v *View) liveHold(now time.Time) *Hold {
	if v == nil {
		return nil
	}
	if v.Hold != nil && v.Hold.Active(now) {
		return v.Hold
	}
	return nil
}

// blockedHeading words a blocked or question hold. The role comes from the
// blocker the same cursor saved; a retry has no blocker and uses its own line.
func (h *Hold) blockedHeading(blocker *Blocker, now time.Time) string {
	role := "a role"
	if blocker != nil {
		role = RoleSummary(blocker.Role, blocker.Agent)
	}
	wait := shortWait(now.Sub(h.Since))
	return fmt.Sprintf("%s needs you · waiting %s, gives up at %s", role, wait, clock(h.Until))
}

// preCheckHeading names the failing check when the blocker's readiness report
// still carries it, and words the recheck otherwise.
func (h *Hold) preCheckHeading(blocker *Blocker) string {
	name := ""
	if blocker != nil {
		name = preCheckName(blocker.Question)
	}
	if name == "" {
		return "pre-check failed · rechecking, gives up at " + clock(h.Until)
	}
	return fmt.Sprintf("pre-check %s failed · rechecking, gives up at %s", name, clock(h.Until))
}

// retryHeading words a transient failure retry. The saved hold does not name
// the pattern, so the heading stays generic and names the next try instead.
func (h *Hold) retryHeading() string {
	if h.Of > 0 {
		return fmt.Sprintf("transient failure · retry %d/%d at %s", h.Try, h.Of, clock(h.Until))
	}
	return "transient failure · retry at " + clock(h.Until)
}

// preCheckName reads the first failing check's name from a readiness report.
// The report's first content line is "  <name>: <reason>".
func preCheckName(question string) string {
	for line := range strings.SplitSeq(question, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "pre-checks failed") {
			continue
		}
		name, _, ok := strings.Cut(line, ":")
		if !ok {
			return ""
		}
		return strings.TrimSpace(name)
	}
	return ""
}

// shortWait renders a wait the way a heading reads: seconds under a minute,
// whole minutes under an hour, then hours and minutes.
func shortWait(wait time.Duration) string {
	wait = max(wait, 0)
	switch {
	case wait < time.Minute:
		return fmt.Sprintf("%ds", int(wait.Seconds()))
	case wait < time.Hour:
		return fmt.Sprintf("%dm", int(wait.Minutes()))
	default:
		return fmt.Sprintf("%dh%dm", int(wait.Hours()), int(wait.Minutes())%60)
	}
}

// clock formats a hold deadline as a wall clock time.
func clock(at time.Time) string {
	if at.IsZero() {
		return "—"
	}
	return at.Format("15:04")
}

// holdFromSaved copies a saved cursor hold into a view hold.
func holdFromSaved(saved *orchestrate.Hold) *Hold {
	if saved == nil {
		return nil
	}
	return &Hold{
		Kind:  saved.Kind,
		Since: saved.Since,
		Until: saved.Until,
		Try:   saved.Try,
		Of:    saved.Of,
	}
}

// resolveHold returns the first live hold on the run cursor or a group lane, in
// design order, or nil when no lane holds.
func resolveHold(run *orchestrate.Run, now time.Time) *Hold {
	for _, saved := range runHolds(run) {
		hold := holdFromSaved(saved)
		if hold.Active(now) {
			return hold
		}
	}
	return nil
}

// runHolds lists every saved hold in design order: the run cursor first, then
// each group lane.
func runHolds(run *orchestrate.Run) []*orchestrate.Hold {
	if run == nil {
		return nil
	}
	holds := make([]*orchestrate.Hold, 0, 1)
	if run.Hold != nil {
		holds = append(holds, run.Hold)
	}
	if run.Group == nil {
		return holds
	}
	for _, lane := range run.Group.Lanes {
		if lane.Hold != nil {
			holds = append(holds, lane.Hold)
		}
	}
	return holds
}
