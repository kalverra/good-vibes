package orchestrate

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/kalverra/good-vibes/internal/closing"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/gate"
	"github.com/kalverra/good-vibes/internal/gitx"
	herdrrunner "github.com/kalverra/good-vibes/internal/runner"
)

// Run folder names and the state file inside one.
const (
	runsDir   = ".good-vibes/runs"
	stateFile = "state.json"
)

// Status is where a run stands.
type Status string

// Run statuses. A running run blocks a second run and refuses main-tree edits.
const (
	Running Status = "running"
	Stopped Status = "stopped"
	Done    Status = "done"
)

// ErrNoRun reports that a change has no run record.
var ErrNoRun = errors.New("no run for change")

// Run is the persisted state of one orchestrated run.
type Run struct {
	ID string `json:"id"`
	// Slug is the change this run implements.
	Slug string `json:"slug"`
	// Title is the proposal's H1 heading, snapshotted at run start so commit
	// planning stays pure even after the change folder is removed.
	Title string `json:"title,omitempty"`
	// ADRPath is the repo-relative slash path to the decision doc written on
	// close, for example "docs/decisions/<slug>.md". Empty when no decision doc
	// type is configured.
	ADRPath string `json:"adr_path,omitempty"`
	// Tickets are the ticket references from the proposal front matter.
	Tickets []string `json:"tickets,omitempty"`
	// Profile is the saved profile name. It may be empty.
	Profile string `json:"profile"`
	// Settings are the run settings copied from config at start, so a resume
	// does not depend on a profile that has since changed.
	Settings RunSettings `json:"settings"`
	// Roles is the agent lineup for the current phase. A resumed run keeps it,
	// even when config changed since the run started.
	Roles *Roles `json:"roles,omitempty"`
	// Final is the lineup and round budget for the final gate, resolved at run
	// start so a resume uses the same agents.
	Final *FinalLineup `json:"final,omitempty"`
	// Roster is the saved lineup for every phase the run will cover. An empty
	// roster keeps the profile's lineup and, when interactive, asks at each
	// boundary.
	Roster []PhaseLineup `json:"roster,omitempty"`
	// Pair is the worker and reviewers the run started from, with where they
	// came from. It is nil for a run that used the plain implement roles and
	// for runs saved before pairs existed.
	Pair *PairRecord `json:"pair,omitempty"`
	// Status is running, stopped, or done.
	Status Status `json:"status"`
	// StopReason explains a stopped run.
	StopReason string `json:"stop_reason,omitempty"`
	// Branch is the run branch, for example gv/rate-limit-api.
	Branch string `json:"branch"`
	// Worktree is the absolute path of the run worktree.
	Worktree string `json:"worktree"`
	// EnvProfile is the saved environment every gate command in the run
	// worktree uses: PATH, the temp variables pointing at the worktree's
	// sibling temp folder, and any [implement.verify] env pins. An empty
	// profile is rebuilt on the next start, so a state file from before this
	// field still loads.
	EnvProfile []string `json:"env_profile,omitempty"`
	// Terminal is the Herdr desktop app terminal the run last reported from.
	// It is empty outside the app. A resume from another terminal overwrites it.
	Terminal string `json:"terminal,omitempty"`
	// Wall is the Herdr space and tab that holds the run's agents. It is empty
	// outside the app and when the wall could not be opened.
	Wall *herdrrunner.Wall `json:"wall,omitempty"`
	// Base is the commit the run's checkpoints and diffs build on. A base sync
	// before the final gate moves it forward to the base branch's tip.
	Base string `json:"base"`
	// BaseBranch is the checked-out branch name when the run started (empty if detached HEAD).
	BaseBranch string `json:"base_branch,omitempty"`
	// Sync records the last base sync before the final gate. It is nil when the
	// base did not move.
	Sync *SyncState `json:"sync,omitempty"`
	// Forecast records the last conflict forecast: whether the newest
	// checkpoint would conflict with the base branch's tip. It is nil before
	// the first checkpoint or when no base branch is checked out.
	Forecast *Forecast `json:"forecast,omitempty"`
	// PublishedHead is the last local commit SHA good-vibes pushed for this run.
	PublishedHead string `json:"published_head,omitempty"`
	// PR records the pull request opened or updated for this run.
	PR *PRState `json:"pr,omitempty"`
	// Ship records how the run's ship recipe ended: the branch's commits and
	// signature state and what the recipe did. It is nil before a run ships.
	Ship *ShipState `json:"ship,omitempty"`
	// ChangeCopy holds the blob hash of each change-folder file copied from
	// the main tree when the run started, keyed by repo-relative path. Landing
	// uses it to tell the run's own start copy from a person's later edits.
	ChangeCopy map[string]string `json:"change_copy,omitempty"`
	// BranchHead is the last commit the binary wrote, if any. A worker that
	// moves the branch is reset to it.
	BranchHead string `json:"branch_head,omitempty"`
	// Started and Updated are RFC 3339 times.
	Started string `json:"started"`
	Updated string `json:"updated"`
	// Cursor is the sequential lane's position. Its Checkpoints are the run's
	// replay list; lane checkpoints stay in each lane's state.
	Cursor
	// Group is the parallel group in flight. It is nil outside a group.
	Group *GroupState `json:"group,omitempty"`
	// FinalReviews counts final review rounds started in this run. It numbers
	// their verdict files, logs, prompts, and diff packets, and it survives a
	// resume and a resync, which reset the gate's own round.
	FinalReviews int `json:"final_reviews,omitempty"`
	// Gate is the final gate's saved position. It is nil before the gate
	// starts and on runs that have no final settings.
	Gate *GateState `json:"gate,omitempty"`
	// Closeout is the close-out turn's saved position. It is nil when the run
	// does not write a close-out: config turned it off, or the run predates the
	// field.
	Closeout *CloseoutState `json:"closeout,omitempty"`
	// Close is the automatic close step's saved outcome. It is nil when
	// auto_close or closeout is disabled, or when the run predates the field.
	Close *closing.State `json:"close,omitempty"`
	// CommitPer remembers the grouping of the last real commit.
	CommitPer string `json:"commit_per,omitempty"`
	// Commands lists the slowest shell commands the run recorded, at most
	// commandLimit entries, slowest first. It is empty for a harness with no
	// command log and for a run saved before the field.
	Commands []CommandStat `json:"commands,omitempty"`
	// GateChecks tallies every gate the run ran, one entry per configured
	// check. It counts live runs and reused passes across the whole run, so a
	// duplicate-work line can compare a turn's raw command with all of the
	// gate's work. It is empty for a run saved before the field.
	GateChecks []CheckTally `json:"gate_checks,omitempty"`
}

// CommandStat is one shell command a turn ran, merged by normalized text. Kind
// is its fixed category and Check names a configured gate check whose command
// it repeats, so a duplicate is a full check a turn ran by hand.
type CommandStat struct {
	// Command is the normalized command text: a leading `cd <dir> &&` is
	// dropped, the text is cut at the first pipe, `2>&1`, or `;`, and space
	// collapses.
	Command string `json:"command"`
	// Kind is `test`, `build`, `lint`, or `other`, from the command's leading
	// words.
	Kind string `json:"kind,omitempty"`
	// Check names the configured gate check whose full `run` is exactly this
	// command. It is empty for a narrower run, including a check's `quick` form.
	Check string `json:"check,omitempty"`
	// Count is how many times the run executed this command.
	Count int `json:"count,omitempty"`
	// DurationMS is the total tool run time across those executions.
	DurationMS int64 `json:"duration_ms,omitempty"`
}

// HandRun is one raw shell command a worker turn ran that does a configured
// check's job. The next worker prompt names it, so the worker learns what the
// command cost and how to run it through the binary instead.
type HandRun struct {
	// Command is the normalized command text.
	Command string `json:"command"`
	// Check is the configured check whose job this command did.
	Check string `json:"check"`
	// Final is true when the check is only in final verify.
	Final bool `json:"final,omitempty"`
	// Count is how many times the turn ran this command.
	Count int `json:"count,omitempty"`
	// DurationMS is the total tool run time across those executions.
	DurationMS int64 `json:"duration_ms,omitempty"`
	// Extra lists the command's flag fields that the check's run does not have,
	// such as -count=1. The next prompt names them so the worker leaves them
	// out.
	Extra []string `json:"extra,omitempty"`
	// Exact is true when the command was the check's full run, not a narrower
	// family match. The next prompt then avoids echoing that full command as
	// the narrow form.
	Exact bool `json:"exact,omitempty"`
}

// CheckTally is one configured check's gate work over a whole run. Runs counts
// the gates that ran it live, Reused counts the gates that took a saved pass,
// and DurationMS sums the live run time.
type CheckTally struct {
	// Name is the configured check's name.
	Name string `json:"name"`
	// Runs is how many gates ran the check live.
	Runs int `json:"runs,omitempty"`
	// Reused is how many gates took a saved pass instead of running it.
	Reused int `json:"reused,omitempty"`
	// DurationMS is the total live run time across those runs.
	DurationMS int64 `json:"duration_ms,omitempty"`
}

// PRState records the pull request opened or updated for a run.
type PRState struct {
	Number int    `json:"number"`
	URL    string `json:"url"`
	Base   string `json:"base"`
	Draft  bool   `json:"draft,omitempty"`
}

// SyncState records one base sync before the final gate. A clean sync rebases
// every checkpoint onto To. A conflict folds the first conflicting checkpoint
// and every later one into the sync checkpoint the integration round saves.
type SyncState struct {
	// From is the run base before the sync.
	From string `json:"from"`
	// To is the base branch tip the run moved onto.
	To string `json:"to"`
	// At is when the sync finished, in RFC 3339.
	At string `json:"at"`
	// Folded names the checkpoints from the first conflicting one onward, in
	// run order. They fold into the `sync` checkpoint an integration round
	// saves.
	Folded []string `json:"folded,omitempty"`
	// Problem is the conflict the integration round must resolve. It names the
	// hand-written files and saves the derived paths the worker leaves alone. A
	// resume continues the round instead of repeating the merge.
	Problem *IntegrationProblem `json:"problem,omitempty"`
	// Resolved lists the files an integration round resolved.
	Resolved []string `json:"resolved,omitempty"`
}

// ShipState records the last ship recipe a finished run ran. It stays nil until
// the run ships, so a run that keeps its branch still reports its commits and
// signature state.
type ShipState struct {
	// Steps are the recipe steps the run saved, in order.
	Steps []string `json:"steps,omitempty"`
	// Commits is the branch's commit count when it shipped.
	Commits int `json:"commits,omitempty"`
	// Signed is true when the branch's commits are signed.
	Signed bool `json:"signed,omitempty"`
	// Merged is the base branch tip after a fast-forward merge. MergedBranch is
	// the branch it landed on. Both are empty when the recipe did not merge.
	Merged       string `json:"merged,omitempty"`
	MergedBranch string `json:"merged_branch,omitempty"`
	// CheckedOut is true when the main checkout switched to the run branch.
	CheckedOut bool `json:"checked_out,omitempty"`
	// Pushed is true when the recipe pushed the base branch.
	Pushed bool `json:"pushed,omitempty"`
	// Kept is true when the recipe left the branch in place.
	Kept bool `json:"kept,omitempty"`
	// At is when the recipe finished, in RFC 3339.
	At string `json:"at,omitempty"`
}

// Forecast is the saved result of comparing a checkpoint tree with the base
// branch's local tip. Views read it; they never run git. An empty Conflicts
// list is a clean forecast.
type Forecast struct {
	// BaseTip is the base branch tip the checkpoint was compared with.
	BaseTip string `json:"base_tip"`
	// Conflicts lists the repo-relative files that would conflict.
	Conflicts []string `json:"conflicts,omitempty"`
	// At is when the forecast ran, in RFC 3339.
	At string `json:"at"`
}

// Budgets counts worker attempts and gate failures. Round and Attempt are
// separate budgets: a reviewer rejection spends a round, a gate failure spends
// an attempt and a failure. Embedding it keeps the JSON fields flat in every
// state that tracks a loop.
type Budgets struct {
	// Attempt is the worker turn at the current task or phase review. It names
	// the logs, so no step overwrites another step's transcript.
	Attempt int `json:"attempt"`
	// VerifyFails is how many gate failures in a row the loop has seen. A
	// passing gate resets it.
	VerifyFails int `json:"verify_fails"`
	// VerifyTotal counts gate failures in this phase, including ones a later
	// turn fixed. The handoff run log reports it.
	VerifyTotal int `json:"verify_total,omitempty"`
	// LastFailure is the fingerprint of the last failed gate run.
	LastFailure string `json:"last_failure,omitempty"`
	// Repeats counts failures in a row with the same fingerprint. The first
	// failure in a series sets it to 1.
	Repeats int `json:"repeats,omitempty"`
	// NoChange counts fix turns in a row that changed nothing in the worktree.
	// A changed turn or a passing gate resets it.
	NoChange int `json:"no_change,omitempty"`
}

// newBudgets starts a loop at its first worker attempt.
func newBudgets() Budgets {
	return Budgets{Attempt: 1}
}

// nextReviewRound records a reviewer rejection. It spends a round and an
// attempt and gives the gate a fresh failure budget.
func (b *Budgets) nextReviewRound() {
	b.Attempt++
	b.clearGateFailures()
}

// nextGateAttempt records a gate failure. It spends an attempt and updates the
// repeat count from the result's fingerprint.
func (b *Budgets) nextGateAttempt(result gate.Result) {
	b.Attempt++
	b.VerifyFails++
	b.VerifyTotal++
	fingerprint := result.Fingerprint()
	if fingerprint != "" && fingerprint == b.LastFailure {
		b.Repeats++
	} else {
		b.Repeats = 1
	}
	b.LastFailure = fingerprint
}

// repeatsLast reports whether result's fingerprint matches the last failed
// gate run. It is false when either fingerprint is empty, so an unknown last
// failure never claims a repeat.
func (b *Budgets) repeatsLast(result gate.Result) bool {
	fingerprint := result.Fingerprint()
	return fingerprint != "" && fingerprint == b.LastFailure
}

// clearGateFailures resets the failure series after a passing gate or a
// reviewer rejection.
func (b *Budgets) clearGateFailures() {
	b.VerifyFails = 0
	b.LastFailure = ""
	b.Repeats = 0
	b.NoChange = 0
}

// resetGateFailures gives a resumed loop a fresh failure budget while keeping
// the attempt number, so a later turn does not overwrite an earlier log.
func (b *Budgets) resetGateFailures() {
	b.VerifyFails = 0
	b.Repeats = 0
	b.NoChange = 0
}

// Blocker is the saved reason a role waits for a person: who is blocked, where
// to find the agent, and what the person must decide. Pending separately
// records whether the prompt is already in flight.
type Blocker struct {
	// Role is the lane-local role, such as worker or reviewer-2.
	Role string `json:"role"`
	// Agent names the hosted agent or pane, when one exists.
	Agent string `json:"agent,omitempty"`
	// Question is the decision or missing information the agent named.
	Question string `json:"question,omitempty"`
	// Remedy is an optional concrete next action.
	Remedy string `json:"remedy,omitempty"`
}

// Hold kinds. Every kind is a lane waiting in place for a person or a pause to
// clear it.
const (
	// HoldBlocked is a hosted agent blocked in its pane, usually on a dialog.
	HoldBlocked = "blocked"
	// HoldQuestion is a hosted agent that wrote a request file and waits for an
	// answer typed into its pane.
	HoldQuestion = "question"
	// HoldPreCheck is a failed each_turn pre-check the lane re-runs before the
	// worker turn.
	HoldPreCheck = "pre-check"
	// HoldRetry is a transient harness failure the lane retries after a pause.
	HoldRetry = "retry"
)

// Hold is a lane waiting in place. Status stays running; a hold that times out
// becomes a stop with the same Blocker and Pending.
type Hold struct {
	Kind  string    `json:"kind"`            // blocked, question, pre-check, retry
	Since time.Time `json:"since"`           // when the hold began
	Until time.Time `json:"until"`           // when the lane gives up and stops
	Try   int       `json:"try,omitempty"`   // retry: the try about to run
	Of    int       `json:"of,omitempty"`    // retry: max tries
	Check string    `json:"check,omitempty"` // pre-check: the failing check's name
}

// Cursor is one lane's saved position and conversations. The run record
// embeds the sequential lane's cursor, so its JSON fields stay flat, and each
// group lane owns its own.
type Cursor struct {
	// Phase is the 1-based phase the lane will run next.
	Phase int `json:"phase"`
	// Task is the 1-based task the lane will run next.
	Task int `json:"task"`
	// TaskText is the normalized text the task had when the lane started it. A
	// changed text stops the run instead of ticking a moving target.
	TaskText string `json:"task_text,omitempty"`
	// Round counts reviewer rejections at the current task or phase review,
	// starting at 1. A gate failure does not spend a round.
	Round int `json:"round"`
	// Budgets counts worker attempts and gate failures.
	Budgets
	// PhaseReview is true while a phase review issue waits for its fix turn.
	// A resume starts at that fix turn instead of repeating a task.
	PhaseReview bool `json:"phase_review,omitempty"`
	// NoteAsked is true once the binary has spent this task's one note-fix
	// turn. It is cleared on approval and does not count against the round or
	// gate budgets.
	NoteAsked bool `json:"note_asked,omitempty"`
	// Verify is the last recorded verify result: "passed" or "failed: <reason>".
	Verify string `json:"verify,omitempty"`
	// Checks are the last verify's rows, one per configured check. They stay
	// after the verify ends, so the last result shows until the next one starts.
	Checks []CheckState `json:"checks,omitempty"`
	// Step is the kind of turn this lane is running now, or the stop point when
	// the run stopped mid-turn. Checkpointing the task or phase clears it. It
	// lets a board show live work without reading the harness prompt.
	Step string `json:"step,omitempty"`
	// Sessions holds the worker and reviewer session ids by role.
	Sessions map[string]string `json:"sessions,omitempty"`
	// Pending is the role whose turn was blocked when the lane stopped. A
	// resume settles that turn instead of sending its prompt again.
	Pending string `json:"pending,omitempty"`
	// Blocker says who needs a person and what they must answer. It is saved
	// for prompted and unprompted blocks, and cleared by an unblocked turn.
	Blocker *Blocker `json:"blocker,omitempty"`
	// Hold says the lane is waiting in place instead of stopping. It is nil
	// outside a hold and cleared when the hold ends.
	Hold *Hold `json:"hold,omitempty"`
	// Checkpoints are the lane's hidden refs. For a group lane they are
	// private and carry p<n> in each ref path.
	Checkpoints []Checkpoint `json:"checkpoints,omitempty"`
	// InFlight is the usage a task has gathered since it started. It is cleared
	// when the work checkpoints, so state.json shows live turns before approval
	// and role totals after.
	InFlight *Usage `json:"in_flight,omitempty"`
	// Nits is kept so an older state file still loads its saved notes. New runs
	// write nothing here; reviewer findings live in Issue lists or summaries.
	Nits []string `json:"nits,omitempty"`
	// HandRuns are the slow configured-check commands the last worker turn ran
	// by hand. The next worker prompt names them and clears the field, so a
	// resume between turns still nudges and a parallel lane nudges only its own
	// worker.
	HandRuns []HandRun `json:"hand_runs,omitempty"`
	// Review is the active task or phase review's cumulative history. It is nil
	// at the first round, outside a review, and after approval. A resume keeps
	// it, so a fresh reviewer session still starts in follow-up mode.
	Review *ReviewState `json:"review,omitempty"`
	// FollowUps are the task and phase review findings this lane deferred past
	// its late-round cutoff. The close-out and summary list them. They stay for
	// the whole lane, so a phase boundary does not clear them.
	FollowUps []GateFinding `json:"follow_ups,omitempty"`
}

// ReviewState is one task or phase review's saved history across rounds and
// resumes. Rounds counts every round the scope has spent, including rounds
// before a resume, while Cursor.Round resets to give a resumed run a fresh
// retry window.
type ReviewState struct {
	// Rounds is how many review rounds the task or phase has spent.
	Rounds int `json:"rounds,omitempty"`
	// Reviewed is the tree id the last round judged. A later round diffs from
	// it, so it reads only the fix.
	Reviewed string `json:"reviewed,omitempty"`
	// Findings are the last round's blocking findings, each tagged with its
	// category and reviewer.
	Findings []GateFinding `json:"findings,omitempty"`
	// Verdicts are the last round's verdict file paths, so a follow-up round can
	// point the reviewer back at them.
	Verdicts []string `json:"verdicts,omitempty"`
}

// clone copies a review state, including its slices, so a saved lane snapshot
// never shares memory with a running lane.
func (s *ReviewState) clone() *ReviewState {
	if s == nil {
		return nil
	}
	cloned := *s
	cloned.Findings = slices.Clone(s.Findings)
	cloned.Verdicts = slices.Clone(s.Verdicts)
	return &cloned
}

// clearWorkerReviewerSessions drops every worker and reviewer conversation,
// so each role's next turn starts a fresh session with full documents.
func (c *Cursor) clearWorkerReviewerSessions() {
	for key := range c.Sessions {
		if strings.HasPrefix(key, "worker") || strings.HasPrefix(key, "reviewer") {
			delete(c.Sessions, key)
		}
	}
}

// nextReviewRound records a reviewer rejection at this cursor.
func (c *Cursor) nextReviewRound() {
	c.Round++
	c.Budgets.nextReviewRound()
}

// Check states recorded in a CheckState row. A queued row has not run yet;
// every other state is the gate's own status.
const (
	CheckQueued  = "queued"
	CheckRunning = string(gate.Running)
	CheckPassed  = string(gate.Passed)
	CheckFailed  = string(gate.Failed)
	CheckSkipped = string(gate.Skipped)
)

// CheckState is one configured verify check's row in the run record. A verify
// seeds every row queued, then updates it as the gate reports the check, so a
// reader never has to guess what a running gate is doing.
type CheckState struct {
	Name string `json:"name"`
	// State is queued, running, passed, failed, or skipped.
	State string `json:"state"`
	// StartedAt is when the check started, in RFC 3339. A reader uses it for
	// the elapsed time of a running check.
	StartedAt string `json:"started_at,omitempty"`
	// DurationMS is how long an ended check took.
	DurationMS int64 `json:"duration_ms,omitempty"`
	// Tail is the last lines of a failed check's output.
	Tail string `json:"tail,omitempty"`
	// Log is the verify log's name in the run folder.
	Log string `json:"log,omitempty"`
	// Reused is true when the gate took the pass from the run's check store
	// instead of running the command. The state stays passed.
	Reused bool `json:"reused,omitempty"`
	// ReusedFrom names where the reused pass came from, such as "gate" or
	// "agent p2 t3".
	ReusedFrom string `json:"reused_from,omitempty"`
}

// CheckLine renders check rows in one compact line, such as
// "lint ✓ 2s · test ✓ reused · build ○". It is the one formatter every Go view
// uses. A running row shows the time since it started, read from now. A reused
// pass takes "reused" in place of its time.
func CheckLine(checks []CheckState, now time.Time) string {
	if len(checks) == 0 {
		return ""
	}
	parts := make([]string, 0, len(checks))
	for _, check := range checks {
		part := check.Name + " " + checkGlyph(check.State)
		switch check.State {
		case CheckRunning:
			if elapsed, ok := checkElapsed(check.StartedAt, now); ok {
				part += " " + shortCheckDuration(elapsed)
			}
		case CheckPassed, CheckFailed:
			if check.Reused {
				part += " reused"
				break
			}
			part += " " + shortCheckDuration(time.Duration(check.DurationMS)*time.Millisecond)
		}
		parts = append(parts, part)
	}
	return strings.Join(parts, " · ")
}

// checkGlyph is a check state's one-character mark.
func checkGlyph(state string) string {
	switch state {
	case CheckRunning:
		return "●"
	case CheckPassed:
		return "✓"
	case CheckFailed:
		return "✗"
	case CheckSkipped:
		return "–"
	default:
		return "○"
	}
}

// checkElapsed is the time a running check has spent, from its saved start. An
// unreadable start or a zero clock reports nothing rather than a wrong time.
func checkElapsed(startedAt string, now time.Time) (time.Duration, bool) {
	started, err := time.Parse(time.RFC3339, startedAt)
	if err != nil || now.IsZero() {
		return 0, false
	}
	elapsed := now.Sub(started)
	return max(elapsed, 0), true
}

// shortCheckDuration keeps a check's time to a word a person can scan, with a
// whole-second floor so a fast check still has a number.
func shortCheckDuration(d time.Duration) string {
	if d < time.Second {
		return "0s"
	}
	return d.Round(time.Second).String()
}

// RunSettings are the config values a resume must preserve. Roles carries the
// agents and round limit separately.
type RunSettings struct {
	ReviewerSession string              `json:"reviewer_session"`
	ReviewCadence   string              `json:"review_cadence,omitempty"`
	ReviewContext   []string            `json:"review_context,omitempty"`
	Prompts         config.PromptConfig `json:"prompts"`
	// BlockingAfter is the saved task and phase review cutoff. Nil keeps
	// reading config, which also covers a run saved before the field existed.
	BlockingAfter *int `json:"blocking_after,omitempty"`
	// LateBlocking is the saved task and phase late-blocking list. Nil keeps
	// reading config. Unlike the scalar settings it has no omitempty, so an
	// empty list a run saved means no category blocks late.
	LateBlocking []string `json:"late_blocking"`
	// FinalVerify is the gate the final run executes. A resume keeps it even
	// when config changed since the run started.
	FinalVerify config.VerifyConfig `json:"final_verify"`
	// FinalEffort is the final reviewers' reasoning level. A resume keeps it
	// even when config changed since the run started.
	FinalEffort string `json:"final_effort,omitempty"`
	// FinalBlockingAfter is the saved blocking cutoff. Nil keeps reading
	// config, which also covers a run saved before the field existed.
	FinalBlockingAfter *int `json:"final_blocking_after,omitempty"`
	// FinalLateBlocking is the saved late-blocking list. Nil keeps reading
	// config. Unlike the scalar settings it has no omitempty, so an empty list
	// a run saved means no category blocks late.
	FinalLateBlocking []string `json:"final_late_blocking"`
	// VerifyMaxFails is the gate-failure budget for task, phase-review, and
	// integration rounds. A run saved before this field existed has zero and
	// keeps reading config.
	VerifyMaxFails int `json:"verify_max_fails,omitempty"`
	// Ship is the ordered recipe the run follows when it ends. A run saved
	// before this field existed has no recipe and reads the legacy Land mode
	// or config. It has no omitempty so an empty recipe, which keeps the
	// branch, survives a save.
	Ship []string `json:"ship"`
	// Land is the legacy landing mode saved by older runs. It is read only;
	// new runs save Ship.
	Land string `json:"land,omitempty"`
	// Teams is how many phases of a parallel group run at once. A run saved
	// before this field existed has zero and keeps reading config.
	Teams int `json:"teams,omitempty"`
}

// FinalLineup is the saved final gate lineup. It is separate from Roles because
// the gate has its own worker and round budget.
type FinalLineup struct {
	Worker    Role   `json:"worker"`
	Reviewers []Role `json:"reviewers,omitempty"`
	MaxRounds int    `json:"max_rounds"`
	// ReviewersFrom is FinalReviewersFromFinal when
	// implement.final.reviewers set the reviewers, FinalReviewersFromPair when
	// they fell back to the run's pair, or FinalReviewersFromRun when they
	// fell back to the run's reviewers.
	ReviewersFrom string `json:"reviewers_from,omitempty"`
	// WorkerSource says where Worker came from: FinalWorkerSourceSuggested
	// when a high-rated change picked it. Empty means config or inheritance
	// set it.
	WorkerSource string `json:"worker_source,omitempty"`
	// WorkerReason explains a suggested worker, such as "high-rated change".
	WorkerReason string `json:"worker_reason,omitempty"`
}

// Roles converts the final lineup to a Roles for the lane.
func (f FinalLineup) Roles() Roles {
	return Roles{
		Worker:    f.Worker,
		Reviewers: append([]Role(nil), f.Reviewers...),
		MaxRounds: f.MaxRounds,
	}
}

// Clone copies a final lineup, including its reviewer slice.
func (f FinalLineup) Clone() FinalLineup {
	return FinalLineup{
		Worker:        f.Worker,
		Reviewers:     append([]Role(nil), f.Reviewers...),
		MaxRounds:     f.MaxRounds,
		ReviewersFrom: f.ReviewersFrom,
		WorkerSource:  f.WorkerSource,
		WorkerReason:  f.WorkerReason,
	}
}

// CloseoutState is the close-out turn's saved position. Status makes the step
// safe to run again after a stop: pending writes again from a fresh session,
// while written and failed are done.
type CloseoutState struct {
	// Worker is the role that wrote the close-out, saved so a resume keeps the
	// same agent even when config changes.
	Worker Role `json:"worker"`
	// Status is pending, written, or failed.
	Status closing.CloseoutStatus `json:"status"`
	// Reason explains a failed close-out.
	Reason string `json:"reason,omitempty"`
	// Usage is the spend of every close-out turn.
	Usage Usage `json:"usage"`
}

// hasSettings reports whether a run saved settings. A run from before this
// field existed has an empty reviewer session and uses the current config.
func (s RunSettings) hasSettings() bool {
	return s.ReviewerSession != ""
}

// ShipRecipe returns the recipe the run saved, mapping a legacy land mode to
// the one-step recipe it means. The second result is false when the run saved
// neither, so the policy keeps reading config.
func (s RunSettings) ShipRecipe() ([]string, bool) {
	if s.Ship != nil {
		return slices.Clone(s.Ship), true
	}
	if s.Land != "" {
		return config.LegacyShip(s.Land), true
	}
	return nil, false
}

// settingsFromConfig captures the settings a resume should not re-read.
func settingsFromConfig(cfg config.Config) RunSettings {
	blockingAfter := cfg.Implement.Final.BlockingAfter
	reviewBlockingAfter := cfg.Implement.BlockingAfter
	return RunSettings{
		ReviewerSession:    cfg.Implement.ReviewerSession,
		ReviewCadence:      cfg.Implement.ReviewCadence,
		ReviewContext:      append([]string(nil), cfg.Implement.ReviewContext...),
		Prompts:            cfg.Implement.Prompts,
		BlockingAfter:      &reviewBlockingAfter,
		LateBlocking:       slices.Clone(cfg.Implement.LateBlocking),
		FinalVerify:        cfg.Implement.Final.Verify.Clone(),
		FinalEffort:        cfg.Implement.Final.Effort,
		FinalBlockingAfter: &blockingAfter,
		FinalLateBlocking:  slices.Clone(cfg.Implement.Final.LateBlocking),
		VerifyMaxFails:     cfg.Implement.Verify.MaxFails,
		Ship:               slices.Clone(cfg.Implement.Final.Ship),
		Teams:              cfg.Implement.Teams,
	}
}

// GroupState is one parallel group of phases in flight. Lanes each work a
// phase in their own worktree, and the run lands them in design order.
type GroupState struct {
	// Name is the group name from the Parallel: line.
	Name string `json:"name"`
	// Base is the checkpoint commit every lane branched from.
	Base string `json:"base"`
	// Lanes holds one lane per phase in the group, in design order.
	Lanes []LaneState `json:"lanes"`
	// Landed is how many lanes are merged into the run worktree.
	Landed int `json:"landed"`
	// Round counts integration rounds for a conflict or a reviewer rejection.
	Round int `json:"round"`
	// Budgets counts integration worker attempts and gate failures.
	Budgets
	// Integrating is true while a conflict or combined verify failure waits
	// for an integration turn. A resume continues the saved round instead of
	// landing the group again.
	Integrating bool `json:"integrating,omitempty"`
	// Problem is what the first integration turn must fix. It is saved so a
	// resume carries the same conflict files or verify output.
	Problem *IntegrationProblem `json:"problem,omitempty"`
}

// nextReviewRound records an integration round spent on a conflict or a
// reviewer rejection.
func (g *GroupState) nextReviewRound() {
	g.Round++
	g.Budgets.nextReviewRound()
}

// Gate stages. A run resumes the stage it saved, with a fresh round budget.
// Resync is the ship-time sync of a finished run: it reopens the worktree,
// syncs the base once more, verifies, and materializes the branch again before
// the recipe runs.
const (
	GateStageSync     = "sync"
	GateStageVerify   = "verify"
	GateStageFix      = "fix"
	GateStageReview   = "review"
	GateStageApproved = "approved"
	GateStageResync   = "resync"
)

// GateState is the final gate's saved position. A resume continues the stage
// instead of repeating the last handoff or an earlier phase.
type GateState struct {
	// Stage is sync, verify, fix, review, approved, or resync.
	Stage string `json:"stage"`
	// Round counts review rejections and fix turns spent on them. A resume
	// resets it.
	Round int `json:"round"`
	// Budgets counts final gate worker attempts and verify failures.
	Budgets
	// Verify is the last failed final verify output.
	Verify string `json:"verify,omitempty"`
	// Checks are the last final verify's rows, one per configured check.
	Checks []CheckState `json:"checks,omitempty"`
	// Issues are the last final review's findings.
	Issues []string `json:"issues,omitempty"`
	// Findings are the last review round's findings, each tagged with its
	// category and the reviewer that raised it. The next round renders them so
	// the reviewer can confirm the fix. A finding the late-round rules defer is
	// not here; it moves to FollowUps.
	Findings []GateFinding `json:"findings,omitempty"`
	// FollowUps are findings the gate deferred, or the open findings a person
	// accepted on a spent budget. The close-out lists them.
	FollowUps []GateFinding `json:"follow_ups,omitempty"`
	// BudgetSpent records a stop for a spent final review budget with open
	// findings. Only that stop may accept its findings as follow-ups; a failed
	// verify or an interrupted fix leaves the field false.
	BudgetSpent bool `json:"budget_spent,omitempty"`
	// Reviewed is the tree id of the worktree the last review round judged.
	// A later round diffs from it, so it reads only the fix.
	Reviewed string `json:"reviewed,omitempty"`
	// Verdicts are the last final review's results.
	Verdicts []GateVerdict `json:"verdicts,omitempty"`
	// Impact is every doc that was on a final review's list, across rounds.
	Impact []string `json:"impact,omitempty"`
	// Checked is the outcome per impact doc, set when the gate approves.
	Checked []DocCheck `json:"checked,omitempty"`
	// Spent is the gate's spend that no checkpoint holds yet: the final worker
	// turns and review rounds since the gate last wrote one. It is saved with
	// the run, so a resume keeps it. Approval moves it into the final checkpoint
	// or the checkpoint the summary re-snapshots and then clears it.
	Spent Usage `json:"spent,omitzero"`
}

// DocCheck is one impact doc's outcome at approval. Updated is a fact the
// binary reads from the final diff; Reasons are the still-true verdicts from the
// approving review round, each tagged with its reviewer. A doc with neither was
// not judged.
type DocCheck struct {
	Path    string   `json:"path"`
	Updated bool     `json:"updated,omitempty"`
	Reasons []string `json:"reasons,omitempty"`
}

// AllFollowUps returns every finding a task, phase, or final review approved
// with but deferred, one entry per finding. The close-out and summary read it
// so a task or phase follow-up still shows when the final gate raised none.
func (r *Run) AllFollowUps() []GateFinding {
	if r == nil {
		return nil
	}
	var all []GateFinding
	appendFollowUps(&all, r.FollowUps)
	if r.Gate != nil {
		appendFollowUps(&all, r.Gate.FollowUps)
	}
	return all
}

// CanAcceptFindings reports whether the final gate stopped because its review
// budget was spent with open findings. It is the one rule behind the accept
// remedy: a verify failure, an interrupted fix, or an approved gate does not
// qualify.
func (r *Run) CanAcceptFindings() bool {
	return r != nil && r.Gate != nil && r.Gate.BudgetSpent &&
		len(r.Gate.Findings) > 0 && r.Gate.Stage != GateStageApproved
}

// nextReviewRound records a final review rejection.
func (g *GateState) nextReviewRound() {
	g.Round++
	g.Budgets.nextReviewRound()
}

// deferFindings adds findings to the gate's follow-ups, skipping one it already
// carries, so a repeated finding does not show twice in the close-out.
func (g *GateState) deferFindings(findings []GateFinding) {
	appendFollowUps(&g.FollowUps, findings)
}

// appendFollowUps adds findings to a follow-up list, skipping one it already
// carries. A task or phase review and the final gate both use it, and landing a
// parallel lane merges its list into the run's with the same rule, so a
// repeated finding never shows twice in the close-out or summary.
func appendFollowUps(into *[]GateFinding, findings []GateFinding) {
	for _, finding := range findings {
		if slices.ContainsFunc(*into, func(existing GateFinding) bool {
			return existing.Text == finding.Text && existing.Category == finding.Category
		}) {
			continue
		}
		*into = append(*into, finding)
	}
}

// UnmarshalJSON reads Issues from new state files and from the legacy blockers
// key, so a run saved before the rename still resumes.
func (g *GateState) UnmarshalJSON(data []byte) error {
	type gateAlias GateState
	aux := struct {
		*gateAlias
		LegacyBlockers []string `json:"blockers"`
	}{gateAlias: (*gateAlias)(g)}
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}
	if len(g.Issues) == 0 {
		g.Issues = aux.LegacyBlockers
	}
	return nil
}

// GateFinding is one finding from a final review round. Category is the
// bracketed label the verdict format asks for; an empty category means the
// next round must treat it as blocking.
type GateFinding struct {
	Category string `json:"category,omitempty"`
	Reviewer string `json:"reviewer,omitempty"`
	Text     string `json:"text"`
}

// GateVerdict is one final reviewer's saved result.
type GateVerdict struct {
	Reviewer string `json:"reviewer"`
	Approved bool   `json:"approved"`
	// Intent summarizes what the reviewer saw; Good names patterns to keep.
	Intent string   `json:"intent,omitempty"`
	Good   []string `json:"good,omitempty"`
	Issues int      `json:"issues,omitempty"`
	// Path is the verdict file, so a follow-up round can point the reviewer
	// back at it.
	Path string `json:"path,omitempty"`
	// Docs are the reviewer's verdicts for docs on the impact list.
	Docs []DocVerdict `json:"docs,omitempty"`
}

// UnmarshalJSON reads Issues from new state files and from the legacy blockers
// count, so a summary of an older run still renders.
func (g *GateVerdict) UnmarshalJSON(data []byte) error {
	type verdictAlias GateVerdict
	aux := struct {
		*verdictAlias
		LegacyBlockers int `json:"blockers"`
	}{verdictAlias: (*verdictAlias)(g)}
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}
	if g.Issues == 0 {
		g.Issues = aux.LegacyBlockers
	}
	return nil
}

// IntegrationProblem is the input to an integration round: the files a merge
// conflicted in, the output of a failed combined verify, or both.
type IntegrationProblem struct {
	Conflicts []string `json:"conflicts,omitempty"`
	// Derived lists the conflicted paths the binary regenerates itself. The
	// worker leaves them alone; they are saved so the prompt can say so.
	Derived []string `json:"derived,omitempty"`
	Verify  string   `json:"verify,omitempty"`
}

// LaneState is one team's saved position inside a group. A lane's checkpoints
// are private: they drive its own diffs and resume and are never replayed as
// the run history.
type LaneState struct {
	// Cursor is the lane's position, sessions, and checkpoints.
	Cursor
	// Status is pending, running, done, or stopped.
	Status string `json:"status"`
	// Branch is the lane branch and Worktree is its absolute path.
	Branch   string `json:"branch"`
	Worktree string `json:"worktree"`
	// EnvProfile is the saved environment for the lane's commands, built for
	// its own worktree. An empty profile is rebuilt on the next start.
	EnvProfile []string `json:"env_profile,omitempty"`
}

// LaneApproved returns the tasks approved in a parallel group's unlanded
// lanes, keyed by global task number, with the checkpoint that approved each.
// Landed lanes are left out because they already ticked the run design. It is
// empty outside a group.
func (r *Run) LaneApproved() map[int]Checkpoint {
	approved := map[int]Checkpoint{}
	for _, lane := range r.unlandedLanes() {
		for _, checkpoint := range lane.Checkpoints {
			if checkpoint.Task > 0 {
				approved[checkpoint.Task] = checkpoint
			}
		}
	}
	return approved
}

// Lane statuses. A pending lane has not started, a running lane is mid-phase,
// a done lane finished its phase, and a stopped lane needs a resume.
const (
	LanePending = "pending"
	LaneRunning = "running"
	LaneDone    = "done"
	LaneStopped = "stopped"
)

// Checkpoint is one saved tree under a hidden ref. It records the phase and
// task that produced it, so commit grouping needs no second design read.
type Checkpoint struct {
	// Name is the ref suffix, for example task-3 or phase-2.
	Name string `json:"name"`
	// Ref is the full ref, for example refs/good-vibes/slug/task-3.
	Ref string `json:"ref"`
	// Commit is the snapshot commit object the ref points at.
	Commit string `json:"commit"`
	// Tree is the written tree.
	Tree string `json:"tree"`
	// Phase is the 1-based phase number.
	Phase int `json:"phase"`
	// PhaseName is the phase heading.
	PhaseName string `json:"phase_name"`
	// Task is the 1-based task number across the whole change.
	Task int `json:"task"`
	// Final marks the checkpoint the final gate wrote after its last fix round.
	Final bool `json:"final,omitempty"`
	// Close marks the checkpoint written by auto-close.
	Close bool `json:"close,omitempty"`
	// Message is the task text at approval time.
	Message string `json:"message"`
	// CommitSubject is the normalized or worker-provided commit subject line.
	CommitSubject string `json:"commit_subject,omitempty"`
	// CommitBody is the optional worker-provided commit body explaining why.
	CommitBody string `json:"commit_body,omitempty"`
	// Usage is active time, spend, and tokens for the checkpoint.
	Usage Usage `json:"usage"`
	// At is when the checkpoint was written, in RFC 3339.
	At string `json:"at"`
}

// Store is the runs folder for one project.
type Store struct {
	Root string
	// Now is the clock for new ids and Updated. Nil uses time.Now.
	Now func() time.Time
}

// now returns the store clock.
func (s *Store) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// NewStore returns the store under a project root.
func NewStore(projectDir string) *Store {
	return &Store{Root: filepath.Join(projectDir, runsDir)}
}

// New creates a run, its folder, and its initial state. The id is a UTC
// timestamp plus the slug; a collision gets a numeric suffix.
func (s *Store) New(slug, profile string, now time.Time) (*Run, error) {
	if err := validateSlug(slug); err != nil {
		return nil, err
	}
	if s.Now != nil {
		now = s.Now()
	}
	base := now.UTC().Format("20060102-150405") + "-" + slug
	id := base
	for attempt := 2; ; attempt++ {
		_, err := os.Stat(s.Dir(id))
		if errors.Is(err, fs.ErrNotExist) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("check run folder: %w", err)
		}
		id = fmt.Sprintf("%s-%d", base, attempt)
	}
	run := &Run{
		ID:      id,
		Slug:    slug,
		Profile: profile,
		Status:  Running,
		Started: now.UTC().Format(time.RFC3339),
		Updated: now.UTC().Format(time.RFC3339),
		Phase:   1, Task: 1, Round: 1, Sessions: map[string]string{},
		Budgets: newBudgets(),
	}
	if err := s.Save(run); err != nil {
		return nil, err
	}
	return run, nil
}

// Dir is the folder for one run id.
func (s *Store) Dir(id string) string {
	return filepath.Join(s.Root, id)
}

// Path is the state file for one run id.
func (s *Store) Path(id string) string {
	return filepath.Join(s.Dir(id), stateFile)
}

// ChecksDir is where one run keeps its reusable check passes.
func (s *Store) ChecksDir(id string) string {
	return filepath.Join(s.Dir(id), "checks")
}

// Save writes the run state atomically and refreshes Updated.
func (s *Store) Save(run *Run) error {
	if run == nil {
		return errors.New("save run: nil run")
	}
	if err := validateSlug(run.Slug); err != nil {
		return err
	}
	run.Updated = s.now().UTC().Format(time.RFC3339)
	content, err := json.MarshalIndent(run, "", "  ")
	if err != nil {
		return fmt.Errorf("encode run state: %w", err)
	}
	content = append(content, '\n')
	if err := fsx.WriteFileAtomic(s.Path(run.ID), content); err != nil {
		return fmt.Errorf("write run state: %w", err)
	}
	return nil
}

// Load reads one run by id. It rejects an id that could leave the runs folder,
// because the id can come from a flag.
func (s *Store) Load(id string) (*Run, error) {
	if err := validateRunID(id); err != nil {
		return nil, err
	}
	content, err := os.ReadFile(s.Path(id))
	if err != nil {
		return nil, fmt.Errorf("read run %s: %w", id, err)
	}
	var run Run
	if err := json.Unmarshal(content, &run); err != nil {
		return nil, fmt.Errorf("parse run %s: %w", s.Path(id), err)
	}
	if run.Sessions == nil {
		run.Sessions = map[string]string{}
	}
	if run.Group != nil {
		for i := range run.Group.Lanes {
			if run.Group.Lanes[i].Sessions == nil {
				run.Group.Lanes[i].Sessions = map[string]string{}
			}
		}
	}
	return &run, nil
}

// Runs returns every run for a change, oldest first.
func (s *Store) Runs(slug string) ([]*Run, error) {
	runs, err := s.list()
	if err != nil {
		return nil, err
	}
	matches := make([]*Run, 0, len(runs))
	for _, run := range runs {
		if run.Slug == slug {
			matches = append(matches, run)
		}
	}
	return matches, nil
}

// Find returns one run by id and checks that it belongs to the change. An id
// that does not exist reports the runs that do; a change with no runs wraps
// ErrNoRun.
func (s *Store) Find(slug, id string) (*Run, error) {
	run, err := s.Load(id)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		all, listErr := s.Runs(slug)
		if listErr != nil {
			return nil, listErr
		}
		if len(all) == 0 {
			return nil, fmt.Errorf("%w %q for %q", ErrNoRun, id, slug)
		}
		lines := make([]string, 0, len(all))
		for _, candidate := range all {
			lines = append(lines, fmt.Sprintf("  %s  %s  %s", candidate.ID, candidate.Status, candidate.Started))
		}
		return nil, fmt.Errorf(
			"no run %q for %q; runs:\n%s",
			id,
			slug,
			strings.Join(lines, "\n"),
		)
	}
	if run.Slug != slug {
		return nil, fmt.Errorf("run %s belongs to %q, not %q", run.ID, run.Slug, slug)
	}
	return run, nil
}

// Latest returns the newest run for a change. It reports ErrNoRun when the
// change has never run.
func (s *Store) Latest(slug string) (*Run, error) {
	runs, err := s.list()
	if err != nil {
		return nil, err
	}
	var latest *Run
	for _, run := range runs {
		if run.Slug != slug {
			continue
		}
		if latest == nil || run.Started > latest.Started {
			latest = run
		}
	}
	if latest == nil {
		return nil, fmt.Errorf("%w %q", ErrNoRun, slug)
	}
	return latest, nil
}

// Active returns the newest run for a change when it is still running.
func (s *Store) Active(slug string) (*Run, bool, error) {
	run, err := s.Latest(slug)
	if err != nil {
		if errors.Is(err, ErrNoRun) {
			return nil, false, nil
		}
		return nil, false, err
	}
	if run.Status != Running {
		return nil, false, nil
	}
	return run, true, nil
}

// Unfinished returns the newest run when it is running or stopped. A stopped
// run still owns its worktree, so the main tree must not edit the change.
func (s *Store) Unfinished(slug string) (*Run, bool, error) {
	run, err := s.Latest(slug)
	if err != nil {
		if errors.Is(err, ErrNoRun) {
			return nil, false, nil
		}
		return nil, false, err
	}
	if run.Status == Done {
		return nil, false, nil
	}
	return run, true, nil
}

// CloseFacts returns what the close checks need from the latest run. It
// returns nil when the change has no run.
func (s *Store) CloseFacts(slug string) (*closing.RunFacts, error) {
	run, err := s.Latest(slug)
	if err != nil {
		if errors.Is(err, ErrNoRun) {
			return nil, nil
		}
		return nil, err
	}
	unfinished, _, err := s.Unfinished(slug)
	if err != nil {
		return nil, err
	}
	facts := &closing.RunFacts{
		ID:         run.ID,
		Unfinished: unfinished != nil,
		Base:       run.Base,
		Branch:     run.Branch,
	}
	if run.Gate != nil {
		facts.GateStage = run.Gate.Stage
	}
	return facts, nil
}

// FindWorktree returns the unfinished run that owns worktree, and the lane
// whose worktree it is. lane is nil when worktree is the run's own. The newest
// run wins when more than one claims the path.
func (s *Store) FindWorktree(worktree string) (*Run, *LaneState, bool, error) {
	runs, err := s.list()
	if err != nil {
		return nil, nil, false, err
	}
	for _, run := range slices.Backward(runs) {
		if run.Status == Done {
			continue
		}
		if run.Worktree != "" && gitx.SamePath(run.Worktree, worktree) {
			return run, nil, true, nil
		}
		if run.Group == nil {
			continue
		}
		for j := range run.Group.Lanes {
			lane := &run.Group.Lanes[j]
			if lane.Worktree != "" && gitx.SamePath(lane.Worktree, worktree) {
				return run, lane, true, nil
			}
		}
	}
	return nil, nil, false, nil
}

// List returns every run in the store, oldest first.
func (s *Store) List() ([]*Run, error) {
	return s.list()
}

// list reads every run in the store, skipping folders without a state file.
func (s *Store) list() ([]*Run, error) {
	entries, err := os.ReadDir(s.Root)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("read runs folder: %w", err)
	}
	runs := make([]*Run, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		path := filepath.Join(s.Root, entry.Name(), stateFile)
		if _, err := os.Stat(path); err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			return nil, fmt.Errorf("stat run state: %w", err)
		}
		run, err := s.Load(entry.Name())
		if err != nil {
			return nil, err
		}
		runs = append(runs, run)
	}
	sort.Slice(runs, func(i, j int) bool { return runs[i].Started < runs[j].Started })
	return runs, nil
}

// validateSlug rejects a value that could leave the runs folder.
func validateSlug(slug string) error {
	if !validName(slug) {
		return fmt.Errorf("invalid run slug %q", slug)
	}
	return nil
}

// validateRunID rejects a run id that could leave the runs folder.
func validateRunID(id string) error {
	if !validName(id) {
		return fmt.Errorf("invalid run id %q", id)
	}
	return nil
}

// validName reports whether a value is safe as one path element.
func validName(value string) bool {
	return value != "" &&
		!strings.ContainsAny(value, `/\`) &&
		value != "." &&
		value != ".."
}
