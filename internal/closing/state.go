// Package closing owns a change's close state: the automatic close's saved
// outcome, the close-out turn's status, and the lines that report both.
package closing

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/gitx"
)

// Status is where an automatic close stands. A pending close runs after the
// close-out, while closed, skipped, and failed are terminal outcomes that a
// resume never repeats.
type Status string

// Close statuses. The JSON values are stable: state files write them directly.
const (
	ClosePending Status = "pending"
	CloseDone    Status = "closed"
	CloseSkipped Status = "skipped"
	CloseFailed  Status = "failed"
)

// State is the automatic close step's saved outcome.
type State struct {
	// Status is pending, closed, skipped, or failed.
	Status Status `json:"status"`
	// ADRPath is the repo-relative slash path when closed.
	ADRPath string `json:"adr_path,omitempty"`
	// Reason explains why the close was skipped or failed.
	Reason string `json:"reason,omitempty"`
	// TasksDone and TasksTotal are the task counts read before the change
	// folder was deleted. A resume that only finishes the run reports them.
	TasksDone  int `json:"tasks_done,omitempty"`
	TasksTotal int `json:"tasks_total,omitempty"`
}

// Closed reports whether the close finished. It is nil-safe.
func (s *State) Closed() bool {
	return s != nil && s.Status == CloseDone
}

// Skip records a close that could not start and clears any earlier ADR path.
func (s *State) Skip(reason string) {
	s.Status = CloseSkipped
	s.Reason = reason
	s.ADRPath = ""
}

// Fail records a close that was refused or could not finish.
func (s *State) Fail(err error) {
	s.Status = CloseFailed
	s.ADRPath = ""
	if err != nil {
		s.Reason = err.Error()
		return
	}
	s.Reason = ""
}

// Done records a close that wrote its ADR and the task counts it saw first.
func (s *State) Done(adrPath string, done, total int) {
	s.Status = CloseDone
	s.ADRPath = adrPath
	s.Reason = ""
	s.TasksDone = done
	s.TasksTotal = total
}

// Line renders a close outcome for the run summary, report, and status. It is
// empty when no close state exists.
func Line(s *State) string {
	if s == nil {
		return ""
	}
	switch s.Status {
	case CloseDone:
		if adrPath := strings.TrimSpace(s.ADRPath); adrPath != "" {
			return fmt.Sprintf("closed (%s)", adrPath)
		}
		return "closed"
	case CloseSkipped:
		if reason := strings.TrimSpace(s.Reason); reason != "" {
			return fmt.Sprintf("skipped (%s)", reason)
		}
		return "skipped"
	case CloseFailed:
		if reason := strings.TrimSpace(s.Reason); reason != "" {
			return fmt.Sprintf("failed (%s)", reason)
		}
		return "failed"
	default:
		return "pending"
	}
}

// CloseoutStatus is where the close-out turn stands. A pending close-out runs
// on the next complete pass, a written one is never rewritten, and a failed one
// is kept with its reason.
type CloseoutStatus string

// Close-out statuses. The JSON values are stable: state files write them
// directly.
const (
	CloseoutPending CloseoutStatus = "pending"
	CloseoutWritten CloseoutStatus = "written"
	CloseoutFailed  CloseoutStatus = "failed"
)

// CloseoutLine renders a close-out outcome for the run summary, report, and
// status. The caller decides whether the run has a close-out state at all.
func CloseoutLine(st CloseoutStatus, reason string) string {
	switch st {
	case CloseoutWritten:
		return "written"
	case CloseoutFailed:
		if strings.TrimSpace(reason) == "" {
			return "not written"
		}
		return fmt.Sprintf("not written (%s)", strings.TrimSpace(reason))
	default:
		return "pending"
	}
}

// SkipReason says why auto-close cannot start, or "" when it can.
func SkipReason(closeout *CloseoutStatus, cfg config.Config, dir string) string {
	if closeout == nil {
		return "close-out disabled"
	}
	if *closeout != CloseoutWritten {
		return "close-out not written"
	}
	if _, ok := cfg.DecisionsDir(dir); !ok {
		return "no decision doc type configured"
	}
	return ""
}

// Tree is where a close runs: the main checkout or a run worktree.
type Tree struct {
	Dir      string
	Config   config.Config
	Worktree *gitx.Worktree // set inside a run: Apply rolls back on failure
}

// NextStep names the line after a landing: the ADR a closed run wrote, or the
// command a person runs next. It reads the configured changes dir.
func NextStep(tree Tree, slug string, s *State) string {
	if s.Closed() {
		if adrPath := strings.TrimSpace(s.ADRPath); adrPath != "" {
			return "closed: " + adrPath
		}
		return "closed"
	}
	path := filepath.Join(tree.Config.ChangesDir(tree.Dir), slug, change.CloseoutFile)
	_, err := os.ReadFile(path) //nolint:gosec // path comes from a slug and config, not untrusted input
	if err != nil {
		return "next: write the close-out with the close skill, then good-vibes done " + slug
	}
	return "next: good-vibes done " + slug
}
