package ship

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/kalverra/good-vibes/internal/gitx"
)

// Decisions are the landing choices a person has made so far. They record the
// action being tried and the recoveries already accepted, so the recovery
// rules can skip a question that is answered.
type Decisions struct {
	// Action is the landing action being tried.
	Action Action
	// OverwriteStale lets stale change files be backed up and retried.
	OverwriteStale bool
	// StashConflicts lets conflicting local edits be stashed and retried.
	StashConflicts bool
}

// Blocked reports the recovery actions a dirty tree needs. It returns nil when
// the decisions already cover every blocker. The problem carries a fresh view
// of the preflight, so the screen counts the files each option acts on.
func Blocked(preflight gitx.LandPreflight, d Decisions, runID string) *Problem {
	return ProblemFor(d, PreflightView(preflight, runID))
}

// ProblemFor reports the recovery actions a preflight view still needs after
// the decisions made so far. It returns nil when the decisions already cover
// every blocker or the view has none. The summary and the reason strings live
// here, so the recovery view and a post-recheck rebuild cannot drift apart.
func ProblemFor(d Decisions, view Preflight) *Problem {
	needOverwrite := len(view.StaleChange) > 0 && !d.OverwriteStale
	needStash := len(view.DirtyConflicts) > 0 && !d.StashConflicts
	if !needOverwrite && !needStash {
		return nil
	}
	problem := &Problem{
		Action:       d.Action,
		Summary:      "These files in the main checkout would be overwritten by the landing.",
		CanOverwrite: needOverwrite,
		CanStash:     needStash,
		Preflight:    &view,
	}
	if needOverwrite {
		for _, path := range view.StaleChange {
			problem.Files = append(problem.Files, File{
				Path:   path,
				Reason: "edited in the main checkout after the run started",
			})
		}
	}
	if needStash {
		for _, path := range view.DirtyConflicts {
			problem.Files = append(problem.Files, File{
				Path:   path,
				Reason: "local edits overlap with the branch",
			})
		}
	}
	return problem
}

// SwitchBlockers names the files a switch would overwrite but a merge would
// leave alone, so the ready view does not promise a switch is safe. It compares
// the checkout preflight with the merge one.
func SwitchBlockers(merge, checkout gitx.LandPreflight) []string {
	merged := map[string]bool{}
	for _, blocker := range merge.StaleChange {
		merged[blocker.Path] = true
	}
	for _, blocker := range merge.DirtyConflicts {
		merged[blocker.Path] = true
	}
	var paths []string
	for _, blocker := range checkout.StaleChange {
		if !merged[blocker.Path] {
			paths = append(paths, blocker.Path)
		}
	}
	for _, blocker := range checkout.DirtyConflicts {
		if !merged[blocker.Path] {
			paths = append(paths, blocker.Path)
		}
	}
	return paths
}

// PreflightView copies a git preflight into the screen's view model. The backup
// directory is relative to the project so the screen names a path a person can
// find.
func PreflightView(preflight gitx.LandPreflight, runID string) Preflight {
	return Preflight{
		CurrentBranch:  preflight.CurrentBranch,
		Branch:         preflight.Branch,
		FastForward:    preflight.FastForward,
		SafeBackups:    blockerPaths(preflight.SafeBackups),
		StaleChange:    blockerPaths(preflight.StaleChange),
		DirtyConflicts: blockerPaths(preflight.DirtyConflicts),
		UnrelatedDirty: preflight.UnrelatedDirty,
		BackupDir: filepath.ToSlash(filepath.Join(
			".good-vibes", "runs", runID, "main-backup",
		)),
	}
}

// MergeConflictError reports a 3-way merge conflict that was aborted. It keeps
// the details needed to offer the checkout fallback.
type MergeConflictError struct {
	// Branch is the run branch that did not merge.
	Branch string
	// Slug is the change slug named in the recovery command.
	Slug string
	// Current is the branch the merge started from.
	Current string
	// Paths are the conflicting files.
	Paths []string
}

func (e *MergeConflictError) Error() string {
	return fmt.Sprintf(
		"merge %s: conflicts in %s; the merge was aborted. "+
			"Land the branch with `good-vibes commit %s --checkout` instead",
		e.Branch,
		strings.Join(e.Paths, ", "),
		e.Slug,
	)
}

// ConflictProblem reports an aborted merge and offers the checkout fallback.
func ConflictProblem(conflict *MergeConflictError, preflight gitx.LandPreflight, runID string) *Problem {
	view := PreflightView(preflight, runID)
	return &Problem{
		Action: Merge,
		Summary: fmt.Sprintf(
			"Merging %s into %s had conflicts; the merge was aborted.",
			conflict.Branch,
			conflict.Current,
		),
		Files:     conflictFiles(conflict.Paths),
		CanSwitch: true,
		Preflight: &view,
	}
}

// DirtyTreeError names the files that block landing and says why the landing
// stopped before touching them.
func DirtyTreeError(branch string, preflight gitx.LandPreflight) error {
	blockers := make([]gitx.LandBlocker, 0, len(preflight.StaleChange)+len(preflight.DirtyConflicts))
	blockers = append(blockers, preflight.StaleChange...)
	blockers = append(blockers, preflight.DirtyConflicts...)
	return fmt.Errorf(
		"cannot land %s: these files in the main checkout would be overwritten "+
			"and do not match the change copy or the branch:\n  %s\n"+
			"move or commit them first, or land on a terminal to back up or stash them; "+
			"your edits would be lost",
		branch,
		strings.Join(blockerPaths(blockers), "\n  "),
	)
}

// conflictFiles describes the paths a merge could not combine.
func conflictFiles(paths []string) []File {
	files := make([]File, 0, len(paths))
	for _, path := range paths {
		files = append(files, File{Path: path, Reason: "conflicts with the current branch"})
	}
	return files
}

// blockerPaths lists blocker paths in order.
func blockerPaths(blockers []gitx.LandBlocker) []string {
	paths := make([]string, 0, len(blockers))
	for _, blocker := range blockers {
		paths = append(paths, blocker.Path)
	}
	return paths
}
