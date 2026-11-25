package orchestrate

import (
	"fmt"
	"slices"
	"strings"
)

// ReportShip is the ending section of a run: the base sync, the branch's
// commits and signature state, and what the ship recipe did. It is nil for a
// run that does not ship.
type ReportShip struct {
	// Steps is the recipe the run planned to follow, in order.
	Steps []string
	// Branch is the run branch the recipe landed, checked out, or kept.
	Branch string
	// Synced reports a base sync, with the branch and the two tips.
	Synced     bool
	BaseBranch string
	From       string
	To         string
	Resolved   []string
	Folded     []string

	// Ran reports that the recipe ran. Commits and Signed describe the branch
	// when it shipped; they are zero before that.
	Ran     bool
	Commits int
	Signed  bool

	// Merged and MergedBranch name the base tip the branch fast-forwarded to.
	// CheckedOut and Kept record the other ways a recipe can end.
	Merged       string
	MergedBranch string
	CheckedOut   bool
	Kept         bool
	// Pushed reports the recipe pushed the base branch.
	Pushed bool
	// PR is the pull request the recipe opened or updated.
	PR *PRState
}

// buildShipReport collects the ship section from the run's saved sync and ship
// outcome. It returns nil for a stopped run and for a done run that saved no
// recipe and never synced, so an old run keeps its summary unchanged.
func buildShipReport(run *Run) *ReportShip {
	if run == nil || run.Status == Stopped {
		return nil
	}
	recipe, hasRecipe := run.Settings.ShipRecipe()
	if run.Ship == nil && run.Sync == nil && !hasRecipe {
		return nil
	}
	report := &ReportShip{Steps: recipe, PR: run.PR, Branch: run.Branch}
	if ship := run.Ship; ship != nil {
		report.Ran = true
		report.Commits = ship.Commits
		report.Signed = ship.Signed
		report.Merged = ship.Merged
		report.MergedBranch = ship.MergedBranch
		report.CheckedOut = ship.CheckedOut
		report.Kept = ship.Kept
		report.Pushed = ship.Pushed
		if len(ship.Steps) > 0 {
			report.Steps = slices.Clone(ship.Steps)
		}
	}
	if sync := run.Sync; sync != nil {
		report.Synced = true
		report.BaseBranch = run.BaseBranch
		report.From = sync.From
		report.To = sync.To
		report.Resolved = slices.Clone(sync.Resolved)
		report.Folded = slices.Clone(sync.Folded)
	}
	return report
}

// SyncLine words the base sync for the report and the summary.
func (s *ReportShip) SyncLine() string {
	if s == nil || !s.Synced {
		return "none"
	}
	branch := s.BaseBranch
	if branch == "" {
		branch = "base"
	}
	line := fmt.Sprintf("%s %s → %s", branch, shortCommit(s.From), shortCommit(s.To))
	if len(s.Resolved) > 0 {
		line += "; resolved " + strings.Join(s.Resolved, ", ")
	}
	if len(s.Folded) > 0 {
		line += fmt.Sprintf("; folded %d checkpoint(s)", len(s.Folded))
	}
	return line
}

// RecipeLine words the planned recipe before it runs.
func (s *ReportShip) RecipeLine() string {
	if s == nil || len(s.Steps) == 0 {
		return "keep the branch"
	}
	return strings.Join(s.Steps, ", ")
}

// CommitsLine words the branch's commit count and signature state after ship.
func (s *ReportShip) CommitsLine() string {
	if s == nil || !s.Ran {
		return ""
	}
	signature := "unsigned"
	if s.Signed {
		signature = "signed"
	}
	if s.Commits == 1 {
		return "1 commit, " + signature
	}
	return fmt.Sprintf("%d commits, %s", s.Commits, signature)
}

// ResultLine words what the recipe did. It is empty before the recipe runs and
// for a recipe that only opened a pull request, which the report names on its
// own row.
func (s *ReportShip) ResultLine() string {
	if s == nil || !s.Ran {
		return ""
	}
	switch {
	case s.Kept:
		return "kept " + s.branchName()
	case s.Merged != "":
		branch := s.MergedBranch
		if branch == "" {
			branch = "the base branch"
		}
		line := fmt.Sprintf("merged into %s at %s", branch, shortCommit(s.Merged))
		if s.Pushed {
			line += ", pushed"
		}
		return line
	case s.CheckedOut:
		line := "checked out " + s.branchName()
		if s.Pushed {
			line += ", pushed"
		}
		return line
	default:
		return ""
	}
}

// branchName is the run branch, or a plain noun before it is known.
func (s *ReportShip) branchName() string {
	if s.Branch == "" {
		return "the branch"
	}
	return s.Branch
}
