package cli

import (
	"io"

	"github.com/kalverra/good-vibes/internal/herdr"
	"github.com/kalverra/good-vibes/internal/orchestrate"
	"github.com/kalverra/good-vibes/internal/runview"
)

// blockerOpenHint returns the multiplexer command that focuses a blocked
// agent. It is empty outside the legacy Herdr multiplexer or when the blocker
// names no agent, so the line only appears where a person can run it.
func blockerOpenHint(environ []string, blocker *runview.Blocker) string {
	if blocker == nil || blocker.Agent == "" || herdr.Detect(environ).Kind != herdr.TargetLegacy {
		return ""
	}
	return "herdr agent focus " + blocker.Agent
}

// writeBlocker prints the blocked turn under a status heading. A run with only
// a pending role keeps the old fallback; a run with neither prints nothing.
func writeBlocker(out io.Writer, blocker *runview.Blocker, pending string, environ []string) {
	if blocker == nil {
		if pending != "" {
			writef(out, "blocked: %s needs you\n", pending)
		}
		return
	}
	writef(out, "blocked: %s\n", blocker.Summary())
	if question := runview.OneLine(blocker.Question); question != "" {
		writef(out, "question: %s\n", question)
	}
	if remedy := runview.OneLine(blocker.Remedy); remedy != "" {
		writef(out, "remedy: %s\n", remedy)
	}
	writef(out, "next: %s\n", blocker.Next())
	if open := blockerOpenHint(environ, blocker); open != "" {
		writef(out, "open: %s\n", open)
	}
}

// reportRecovery maps a resolved blocker onto the end-of-run report. A stopped
// run with only a pending role keeps that role as the recovery hint.
func reportRecovery(
	blocker *runview.Blocker,
	pending string,
	environ []string,
) *orchestrate.ReportRecovery {
	if blocker == nil {
		if pending == "" {
			return nil
		}
		return &orchestrate.ReportRecovery{Role: pending, Next: runview.NextStep(pending)}
	}
	return &orchestrate.ReportRecovery{
		Role:     blocker.Role,
		Agent:    blocker.Agent,
		Question: blocker.Question,
		Remedy:   blocker.Remedy,
		Next:     blocker.Next(),
		Open:     blockerOpenHint(environ, blocker),
	}
}
