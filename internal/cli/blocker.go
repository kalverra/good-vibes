package cli

import (
	"io"
	"time"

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

// writeBlocker prints the blocked turn under a status heading. A live hold
// words its own heading and recovery; a run with only a pending role keeps the
// old fallback; a run with neither prints nothing.
func writeBlocker(out io.Writer, view *runview.View, environ []string) {
	if view == nil {
		return
	}
	if heading := view.HoldHeading(view.Now); heading != "" {
		writef(out, "blocked: %s\n", heading)
		blocker := view.Blocker
		if blocker != nil {
			if question := runview.OneLine(blocker.Question); question != "" {
				writef(out, "question: %s\n", question)
			}
			if remedy := runview.OneLine(blocker.Remedy); remedy != "" {
				writef(out, "remedy: %s\n", remedy)
			}
		}
		if action := view.HoldAction(view.Now); action != "" {
			writef(out, "next: %s\n", action)
		}
		if open := blockerOpenHint(environ, blocker); open != "" {
			writef(out, "open: %s\n", open)
		}
		return
	}
	blocker := view.Blocker
	if blocker == nil {
		if view.Pending != "" {
			writef(out, "blocked: %s needs you\n", view.Pending)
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

// showsResume reports whether a view offers the resume command: a stopped run
// or a hold past its deadline.
func showsResume(run *orchestrate.Run, view *runview.View) bool {
	if run == nil {
		return false
	}
	return run.Status == orchestrate.Stopped || view.HoldExpired(view.Now)
}

// reportRecovery maps a resolved blocker onto the end-of-run report. A live
// hold words its own heading and next step. A stopped run with only a pending
// role keeps that role as the recovery hint.
func reportRecovery(
	view *runview.View,
	environ []string,
) *orchestrate.ReportRecovery {
	if view == nil {
		return nil
	}
	now := view.Now
	if now.IsZero() {
		now = time.Now()
	}
	if heading := view.HoldHeading(now); heading != "" {
		recovery := &orchestrate.ReportRecovery{
			Heading: heading,
			Next:    view.HoldAction(now),
			Holding: true,
		}
		if blocker := view.Blocker; blocker != nil {
			recovery.Role = blocker.Role
			recovery.Agent = blocker.Agent
			recovery.Question = blocker.Question
			recovery.Remedy = blocker.Remedy
			recovery.Open = blockerOpenHint(environ, blocker)
		}
		return recovery
	}
	blocker := view.Blocker
	if blocker == nil {
		if view.Pending == "" {
			return nil
		}
		return &orchestrate.ReportRecovery{Role: view.Pending, Next: runview.NextStep(view.Pending)}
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
