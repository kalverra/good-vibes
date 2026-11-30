// Package ship moves a finished run's branch into the main checkout. It owns
// the landing rules and the screen model the landing screen renders.
package ship

import "io"

// Action is a choice on the landing screen.
type Action string

const (
	// Merge merges the run branch into the current checkout.
	Merge Action = "merge"
	// Switch checks the run branch out in the main workspace.
	Switch Action = "switch"
	// Keep leaves the work on the run branch without switching.
	Keep Action = "keep"
	// Overwrite backs up stale change files and retries the landing.
	Overwrite Action = "overwrite"
	// Stash stashes conflicting local edits, lands, and restores them.
	Stash Action = "stash"
	// Recheck re-runs the preflight after a manual fix.
	Recheck Action = "recheck"
	// Sign replays the branch with signed commits.
	Sign Action = "sign"
	// OpenPR pushes the branch and opens or updates a pull request.
	OpenPR Action = "open-pr"
)

// File is one file in a landing problem.
type File struct {
	// Path is repo-relative.
	Path string
	// Reason says why the file blocks the landing.
	Reason string
}

// Problem describes why an action stopped and which recovery actions apply.
type Problem struct {
	// Action is the action that stopped.
	Action Action
	// Summary is one line about what blocked the landing.
	Summary string
	// Files lists the blocking files.
	Files []File
	// CanOverwrite offers to back up stale change files and retry.
	CanOverwrite bool
	// CanStash offers to stash conflicting local edits and retry.
	CanStash bool
	// CanSwitch offers to switch to the run branch after a merge conflict.
	CanSwitch bool
	// Preflight is the fresh view of the tree this problem was built from, so
	// the recovery options count the files they actually act on.
	Preflight *Preflight
}

// Preflight is the landing status the screen shows. It mirrors the git
// preflight without importing gitx into the TUI.
type Preflight struct {
	CurrentBranch  string
	Branch         string
	FastForward    bool
	SafeBackups    []string
	StaleChange    []string
	DirtyConflicts []string
	// SwitchBlockers lists dirty files a switch would overwrite even though a
	// merge leaves them alone, because the main checkout changed them after the
	// branch point.
	SwitchBlockers []string
	UnrelatedDirty int
	BackupDir      string
}

// ScreenOptions configures the landing screen.
type ScreenOptions struct {
	// Change is the change slug.
	Change string
	// RunID is the run identifier.
	RunID string
	// Branch is the run branch.
	Branch string
	// Current is the checkout branch before landing.
	Current string
	// Grouping is task, phase, or squash.
	Grouping string
	// Commits is the number of commits the branch holds.
	Commits int
	// Preflight is the status to show.
	Preflight Preflight
	// Problem opens the screen directly in the recovery view.
	Problem *Problem
	// Cycle replays the branch with a new grouping and returns its commit count.
	// Nil disables the grouping toggle.
	Cycle func(grouping string) (int, error)
	// Signed reports whether the branch's commits are signed.
	Signed bool
	// Sign replays the branch with signed commits and returns its commit count.
	// Nil disables signing.
	Sign func(grouping string) (int, error)
	// OpenPR pushes the branch and opens or updates its pull request.
	// Nil disables the Open PR option.
	OpenPR func() (PRResult, error)
	// PRLabel overrides the default Open PR option label in the ready view.
	PRLabel string
	// OpenBranchPR pushes the branch the merge landed on and opens or updates
	// its pull request. The screen stays open after a merge to offer it, so a
	// person can sign, merge, and open the PR in one sitting. Nil ends the
	// screen right after the merge.
	OpenBranchPR func() (PRResult, error)
	// BranchPRLabel overrides the default label of the post-merge PR option.
	BranchPRLabel string
	// Apply performs an action. A nil problem means the action finished; a
	// non-nil problem switches the screen to the recovery view.
	Apply func(Action) (*Problem, error)
	// Preselect puts the cursor on this action when the view offers it. A ship
	// recipe uses it to open at the step that blocked.
	Preselect Action
	// Recheck re-runs the preflight after a manual fix.
	Recheck func() (Preflight, error)
	Stdin   io.Reader
	Stdout  io.Writer
}

// PRResult reports the pull request opened or updated from the landing screen.
type PRResult struct {
	Number int
	URL    string
	Base   string
}

// ScreenResult is the action that finished the landing screen.
type ScreenResult struct {
	Action Action
	PR     *PRResult
}
