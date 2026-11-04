// Package watch builds a read-only view of one orchestrated run from its state
// and files. It never changes a run.
package watch

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/orchestrate"
)

// defaultTail is how many log lines a snapshot keeps when none is requested.
const defaultTail = 12

// Snapshot is one reading of a run and its files.
type Snapshot struct {
	Change     string
	RunID      string
	Mode       string
	Status     orchestrate.Status
	StopReason string
	// Pending is the role whose turn is blocked, if any.
	Pending  string
	Branch   string
	Worktree string
	// Position is the run's next phase and task.
	Phase       int
	PhasesTotal int
	PhaseName   string
	Task        int
	TaskText    string
	// TasksDone and TasksTotal come from the design's TODO.
	TasksDone  int
	TasksTotal int
	// Round and MaxRounds are the attempt and its limit.
	Round     int
	MaxRounds int
	// Attempt names the worker turn at the current task or phase review.
	Attempt int
	// VerifyFails and MaxVerifyFails are the gate failures in a row and their
	// budget. A display shows them only when the count is above zero.
	VerifyFails    int
	MaxVerifyFails int
	// Verify is the last recorded verify result.
	Verify string
	// Checkpoints counts approved-task snapshots.
	Checkpoints int
	// Updated is when the state was last saved.
	Updated time.Time
	// LogName is the newest transcript and Log is its tail.
	LogName string
	Log     []string
	// Review is the newest reviewer verdict, if any.
	Review *Review
	// Nits are reviewer notes saved for the handoff.
	Nits []string
	// Lanes are the parallel group's lanes in design order. An empty slice
	// means the run is not in a group.
	Lanes []Lane
}

// Lane is one team's saved position in a parallel group.
type Lane struct {
	// Number is the lane's 1-based row in design order.
	Number int
	// Phase and PhaseName are the lane's phase.
	Phase     int
	PhaseName string
	// Task is the task the lane runs next, and TasksTotal is its phase's size.
	Task       int
	TasksTotal int
	TaskText   string
	// Round and MaxRounds are the lane's attempt and its limit.
	Round     int
	MaxRounds int
	// Attempt names the lane's current worker turn.
	Attempt int
	// VerifyFails and MaxVerifyFails are the lane's gate failures in a row and
	// their budget.
	VerifyFails    int
	MaxVerifyFails int
	// Status is pending, running, done, or stopped.
	Status string
	// Review is the newest reviewer verdict for this lane's phase, if any.
	Review *Review
}

// Review is the newest reviewer verdict found in the run folder.
type Review struct {
	File     string
	Path     string
	Reviewer string
	Verdict  string
	Approved bool
	Blockers int
	Nits     int
	// Broken is set when the file has no readable verdict.
	Broken bool
}

// Load reads one run and the files the dashboard shows. An empty runID watches
// the newest run for slug. A missing log, review, or design leaves that part
// empty; a missing run is an error.
func Load(
	cfg config.Config,
	projectDir, slug, runID string,
	lines int,
) (*Snapshot, error) {
	runs := orchestrate.NewStore(projectDir)
	var run *orchestrate.Run
	var err error
	if runID == "" {
		run, err = runs.Latest(slug)
	} else {
		run, err = runs.Load(runID)
	}
	if err != nil {
		return nil, err
	}
	if slug != "" && run.Slug != slug {
		return nil, fmt.Errorf("run %s belongs to %q, not %q", run.ID, run.Slug, slug)
	}
	if lines <= 0 {
		lines = defaultTail
	}

	snapshot := &Snapshot{
		Change:      run.Slug,
		RunID:       run.ID,
		Mode:        run.Profile,
		Status:      run.Status,
		StopReason:  run.StopReason,
		Pending:     run.Pending,
		Branch:      run.Branch,
		Worktree:    run.Worktree,
		Phase:       run.Phase,
		Task:        run.Task,
		Round:       run.Round,
		Attempt:     run.Attempt,
		Verify:      run.Verify,
		VerifyFails: run.VerifyFails,
		Checkpoints: len(run.Checkpoints),
		Nits:        append([]string(nil), run.Nits...),
	}
	if updated, err := time.Parse(time.RFC3339, run.Updated); err == nil {
		snapshot.Updated = updated
	}
	if run.Roles != nil {
		snapshot.MaxRounds = run.Roles.MaxRounds
	} else if roles, err := orchestrate.ResolveRoles(cfg); err == nil {
		snapshot.MaxRounds = roles.MaxRounds
	}
	snapshot.MaxVerifyFails = max(1, cfg.Implement.Verify.MaxFails)
	snapshot.Lanes = laneSnapshots(run, snapshot.MaxRounds, snapshot.MaxVerifyFails)
	loadPosition(cfg, projectDir, run, snapshot)

	runDir := runs.Dir(run.ID)
	snapshot.LogName, snapshot.Log = loadLog(runDir, lines)
	snapshot.Review = loadReview(runDir)
	for i := range snapshot.Lanes {
		snapshot.Lanes[i].Review = loadLaneReview(runDir, snapshot.Lanes[i].Phase)
	}
	return snapshot, nil
}

// loadPosition fills the design-derived fields, preferring the run worktree.
func loadPosition(cfg config.Config, projectDir string, run *orchestrate.Run, snapshot *Snapshot) {
	stores := make([]*change.Store, 0, 2)
	if run.Worktree != "" {
		stores = append(stores, change.NewStore(cfg.ChangesDir(run.Worktree)))
	}
	stores = append(stores, change.NewStore(cfg.ChangesDir(projectDir)))
	for _, store := range stores {
		ch, err := store.Get(run.Slug)
		if err != nil {
			continue
		}
		design, err := ch.LoadDesign()
		if err != nil {
			continue
		}
		todo, err := design.Todo()
		if err != nil {
			continue
		}
		snapshot.TasksDone, snapshot.TasksTotal = todo.Counts()
		snapshot.PhasesTotal = len(todo.Phases)
		fillLanePhases(todo, snapshot.Lanes)
		for _, phase := range todo.Phases {
			if phase.Number != snapshot.Phase {
				continue
			}
			snapshot.PhaseName = phase.Name
			if snapshot.Task >= 1 && snapshot.Task <= len(phase.Tasks) {
				snapshot.TaskText = phase.Tasks[snapshot.Task-1].Text
			}
			return
		}
		return
	}
}

// laneSnapshots copies a group's lanes from the run record. Phase names and
// task counts fill in once a design is loaded.
func laneSnapshots(run *orchestrate.Run, maxRounds, maxVerifyFails int) []Lane {
	if run.Group == nil {
		return nil
	}
	lanes := make([]Lane, 0, len(run.Group.Lanes))
	for i, saved := range run.Group.Lanes {
		lanes = append(lanes, Lane{
			Number:         i + 1,
			Phase:          saved.Phase,
			Task:           saved.Task,
			TaskText:       saved.TaskText,
			Round:          saved.Round,
			MaxRounds:      maxRounds,
			Attempt:        saved.Attempt,
			VerifyFails:    saved.VerifyFails,
			MaxVerifyFails: maxVerifyFails,
			Status:         saved.Status,
		})
	}
	return lanes
}

// fillLanePhases names each lane's phase and counts its tasks. A missing phase
// leaves the lane's saved position visible without a name.
func fillLanePhases(todo *change.Todo, lanes []Lane) {
	for i := range lanes {
		for _, phase := range todo.Phases {
			if phase.Number != lanes[i].Phase {
				continue
			}
			lanes[i].PhaseName = phase.Name
			lanes[i].TasksTotal = len(phase.Tasks)
			if lanes[i].TaskText == "" && lanes[i].Task >= 1 && lanes[i].Task <= len(phase.Tasks) {
				lanes[i].TaskText = phase.Tasks[lanes[i].Task-1].Text
			}
			break
		}
	}
}

// loadLog reads the tail of the newest transcript in the run folder.
func loadLog(runDir string, lines int) (string, []string) {
	name, path := newest(runDir, func(name string) bool {
		return strings.HasSuffix(name, ".log")
	})
	if path == "" {
		return "", nil
	}
	content, err := os.ReadFile(path) //nolint:gosec // path is inside the run folder
	if err != nil {
		return name, nil
	}
	all := strings.Split(strings.TrimRight(string(content), "\n"), "\n")
	if len(all) > lines {
		all = all[len(all)-lines:]
	}
	if len(all) == 1 && all[0] == "" {
		return name, nil
	}
	return name, all
}

// loadReview parses the newest reviewer verdict in the run folder.
func loadReview(runDir string) *Review {
	name, path := newest(runDir, func(name string) bool {
		return (strings.HasPrefix(name, "review-") || strings.HasPrefix(name, "handoff-")) &&
			strings.HasSuffix(name, ".md")
	})
	return parseReview(name, path)
}

// loadLaneReview parses the newest review or handoff verdict for one phase.
// Review files are named review-p<phase>-t<task>-r<round>-<reviewer>.md or
// review-p<phase>-r<round>-<reviewer>.md, and handoff reviews are named
// handoff-p<phase>-r<round>-<reviewer>.md, so the phase prefix picks a lane's
// own verdict out of a shared run folder.
func loadLaneReview(runDir string, phase int) *Review {
	if phase <= 0 {
		return nil
	}
	reviewPrefix := fmt.Sprintf("review-p%d-", phase)
	handoffPrefix := fmt.Sprintf("handoff-p%d-", phase)
	name, path := newest(runDir, func(name string) bool {
		return (strings.HasPrefix(name, reviewPrefix) || strings.HasPrefix(name, handoffPrefix)) &&
			strings.HasSuffix(name, ".md")
	})
	return parseReview(name, path)
}

// parseReview reads one verdict file. A missing file has no review, and an
// unreadable verdict marks the review broken instead of failing the load.
func parseReview(name, path string) *Review {
	if path == "" {
		return nil
	}
	verdict, err := orchestrate.ParseVerdict(path, "")
	review := &Review{File: name, Path: path}
	if err != nil {
		review.Broken = true
		return review
	}
	review.Reviewer = verdict.Reviewer
	review.Verdict = verdictWord(verdict)
	review.Approved = verdict.Approved
	review.Blockers = len(verdict.Blockers)
	review.Nits = len(verdict.Nits)
	return review
}

// verdictWord names the verdict the way reviewers write it in front matter.
func verdictWord(verdict orchestrate.Verdict) string {
	if verdict.Approved {
		return "approve"
	}
	return "changes"
}

// newest returns the name and path of the newest file in dir that matches. It
// walks only the top level; a missing folder has no files.
func newest(dir string, match func(string) bool) (string, string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", ""
	}
	type candidate struct {
		name    string
		path    string
		modTime time.Time
	}
	var found []candidate
	for _, entry := range entries {
		if entry.IsDir() || !match(entry.Name()) {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		found = append(found, candidate{
			name:    entry.Name(),
			path:    filepath.Join(dir, entry.Name()),
			modTime: info.ModTime(),
		})
	}
	if len(found) == 0 {
		return "", ""
	}
	sort.Slice(found, func(i, j int) bool {
		if found[i].modTime.Equal(found[j].modTime) {
			return found[i].name > found[j].name
		}
		return found[i].modTime.After(found[j].modTime)
	})
	return found[0].name, found[0].path
}
