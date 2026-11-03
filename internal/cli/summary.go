package cli

import (
	"os"
	"path/filepath"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/frontmatter"
	"github.com/kalverra/good-vibes/internal/orchestrate"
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

// printRunSummary writes a finished run's summary to the stream, without the
// file's front matter. It prints nothing when the run wrote none.
func (c *command) printRunSummary(dir string, run *orchestrate.Run) {
	path, ok := runSummaryPath(dir, run, nil)
	if !ok {
		return
	}
	content, err := os.ReadFile(path) //nolint:gosec // run folder path
	if err != nil {
		writef(c.app.Stderr, "warning: read summary: %v\n", err)
		return
	}
	_, body, _ := frontmatter.Split(content)
	writeText(c.app.Stdout, string(body))
}

// isFile reports whether path exists and is a regular file.
func isFile(path string) bool {
	if path == "" {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}
