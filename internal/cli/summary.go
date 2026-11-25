package cli

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/orchestrate"
	"github.com/kalverra/good-vibes/internal/tui"
)

// runSummaryPath returns the summary file to show for a run. A run that
// reached the end keeps it in the change folder; a run stopped inside the gate
// keeps it in the run folder.
func runSummaryPath(dir string, run *orchestrate.Run, ch *change.Change) (string, bool) {
	if run == nil {
		return "", false
	}
	if ch != nil {
		if path := ch.SummaryPath(); isFile(path) {
			return path, true
		}
	}
	path := filepath.Join(orchestrate.NewStore(dir).Dir(run.ID), change.SummaryFile)
	if isFile(path) {
		return path, true
	}
	return "", false
}

// plannedSummaryPath is where a run's summary will be written when it does not
// exist yet: the change folder for a run that reached the end, and the run
// folder for a run stopped in the gate.
func plannedSummaryPath(dir string, run *orchestrate.Run, ch *change.Change) string {
	if run == nil {
		return ""
	}
	if run.Status != orchestrate.Stopped && ch != nil {
		return ch.SummaryPath()
	}
	return filepath.Join(orchestrate.NewStore(dir).Dir(run.ID), change.SummaryFile)
}

// printRunReport writes the short end-of-run report: stats, how the final
// review went, spend per model, open issues, and where the full summary lives.
// A stopped run also gets the command to resume it. The full summary stays in
// its file. It prints nothing when the run is nil.
func (c *command) printRunReport(cfg config.Config, dir string, run *orchestrate.Run) {
	if run == nil {
		return
	}
	view := loadView(cfg, dir, run.Slug, run.ID)
	report := orchestrate.BuildReport(run, orchestrate.ReportCounts{
		TasksDone:  view.TasksDone,
		TasksTotal: view.TasksTotal,
		Phases:     len(view.Phases),
	})
	if run.Status == orchestrate.Stopped {
		report.Recovery = reportRecovery(view.Blocker, view.Pending, c.app.Environ)
	}
	details := ""
	if path, ok := runSummaryPath(dir, run, nil); ok {
		details = relative(dir, path)
	}
	tui.RenderRunReport(c.app.Stdout, report, details)
	if run.Status == orchestrate.Stopped {
		tui.RenderNextSteps(c.app.Stdout, tui.NextStep{
			Label:   "resume",
			Command: fmt.Sprintf("good-vibes implement %s --run %s", run.Slug, run.ID),
		})
	}
}

// isFile reports whether path exists and is a regular file.
func isFile(path string) bool {
	if path == "" {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}
