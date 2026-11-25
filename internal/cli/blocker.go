package cli

import (
	"io"
	"strings"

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

// blockerNext words the recovery step for a blocked role.
func blockerNext(role string) string {
	noun := "the agent"
	switch {
	case strings.HasPrefix(role, "reviewer"):
		noun = "the reviewer"
	case strings.HasPrefix(role, "worker"):
		noun = "the worker"
	}
	return "Answer " + noun + ", then resume."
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
	description := blocker.Role
	if description == "" {
		description = "a role"
	}
	if blocker.Agent != "" {
		description += " in Herdr agent " + blocker.Agent
	}
	writef(out, "blocked: %s\n", description)
	if question := blockerOneLine(blocker.Question); question != "" {
		writef(out, "question: %s\n", question)
	}
	if remedy := blockerOneLine(blocker.Remedy); remedy != "" {
		writef(out, "remedy: %s\n", remedy)
	}
	writef(out, "next: %s\n", blockerNext(blocker.Role))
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
		return &orchestrate.ReportRecovery{Role: pending, Next: blockerNext(pending)}
	}
	return &orchestrate.ReportRecovery{
		Role:     blocker.Role,
		Agent:    blocker.Agent,
		Question: blocker.Question,
		Remedy:   blocker.Remedy,
		Next:     blockerNext(blocker.Role),
		Open:     blockerOpenHint(environ, blocker),
	}
}

// blockerOneLine collapses whitespace so a multi-line answer stays on one
// status line.
func blockerOneLine(text string) string {
	return strings.Join(strings.Fields(text), " ")
}
