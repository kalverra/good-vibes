package analyze

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"text/tabwriter"
	"time"
)

// WriteJSON writes the digest in the stable form the analyze skill reads.
func WriteJSON(w io.Writer, digest Digest) error {
	content, err := json.MarshalIndent(digest, "", "  ")
	if err != nil {
		return fmt.Errorf("encode analysis digest: %w", err)
	}
	content = append(content, '\n')
	_, err = w.Write(content)
	return err
}

// WriteText writes the short human view: coverage, the cluster table, and the
// files the parse could not read.
func WriteText(w io.Writer, digest Digest) error {
	buffered := bufio.NewWriter(w)

	writef(
		buffered,
		"Coverage: %d of %d runs have findings, %d of %d have verify logs, %d of %d have task timing\n",
		digest.Coverage.RunsWithFindings,
		digest.Coverage.Runs,
		digest.Coverage.RunsWithVerifyLogs,
		digest.Coverage.Runs,
		digest.Coverage.RunsWithTaskTiming,
		digest.Coverage.Runs,
	)
	writef(
		buffered,
		"Reviews: %d files, %d findings, %d unreadable\n",
		digest.Coverage.ReviewFiles,
		digest.Coverage.Findings,
		digest.Coverage.Unreadable,
	)
	recurring := 0
	for _, cluster := range digest.Clusters {
		if cluster.Recurring {
			recurring++
		}
	}
	writef(
		buffered,
		"Clusters: %d (%d recurring) at %d findings across %d runs\n",
		len(digest.Clusters),
		recurring,
		digest.Thresholds.MinCount,
		digest.Thresholds.MinRuns,
	)
	if len(digest.Clusters) == 0 {
		writeln(buffered, "\nNo clusters found.")
	} else {
		writeln(buffered)
		table := tabwriter.NewWriter(buffered, 0, 4, 2, ' ', 0)
		writeln(table, "  ID\tFINDINGS\tRUNS\tCHANGES\tRECURRING\tLAST SEEN\tNAME")
		for _, cluster := range digest.Clusters {
			writef(
				table,
				"  %s\t%d\t%d\t%d\t%s\t%s\t%s\n",
				cluster.ID,
				cluster.Count,
				cluster.Runs,
				cluster.Changes,
				yesNo(cluster.Recurring),
				valueOr(cluster.LastSeen, "-"),
				cluster.Name,
			)
		}
		if err := table.Flush(); err != nil {
			return err
		}
	}
	if err := writeTimetable(buffered, digest.Timetable, digest.Coverage); err != nil {
		return err
	}
	if err := writeLevers(buffered, digest.Levers); err != nil {
		return err
	}
	if len(digest.Coverage.UnreadableFiles) > 0 {
		writeln(buffered, "\nUnreadable files:")
		for _, file := range digest.Coverage.UnreadableFiles {
			writef(buffered, "  %s\n", file)
		}
	}
	return buffered.Flush()
}

// writeTimetable prints the verify-time table and the task-time line, the same
// facts the digest holds.
func writeTimetable(w io.Writer, timetable Timetable, coverage Coverage) error {
	writeln(w)
	gates := 0
	for _, check := range timetable.Checks {
		gates += check.Gates
	}
	if len(timetable.Checks) == 0 {
		writeln(w, "Verify time: no check timings")
	} else {
		writef(w, "Verify time by check (%d runs, %d gates)\n", coverage.RunsWithVerifyLogs, gates)
		table := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
		writeln(table, "  check\tgates\tfail\tskip\treuse\tmedian\tp90\tshare")
		for _, check := range timetable.Checks {
			writef(
				table,
				"  %s\t%d\t%d\t%d\t%d\t%s\t%s\t%.0f%%\n",
				check.Name,
				check.Gates,
				check.Failed,
				check.Skipped,
				check.Reused,
				formatMS(check.MedianMS),
				formatMS(check.P90MS),
				check.Share*100,
			)
		}
		if err := table.Flush(); err != nil {
			return err
		}
	}
	summary := timetable.Task
	if summary.Samples == 0 {
		writeln(w, "Task time: no task timing")
		return nil
	}
	if summary.Split {
		// The three worker parts are the medians of the split samples, so their
		// sum can fall short of the worker median. The residual floors at zero,
		// the same way the other bucket does.
		workerOther := max(summary.WorkerMS-summary.ModelMS-summary.CommandMS, 0)
		writef(
			w,
			"Task time: wall %s median · worker %s (model %s · commands %s · other %s) · verify %s · review and other %s\n",
			formatMS(summary.WallMS),
			formatMS(summary.WorkerMS),
			formatMS(summary.ModelMS),
			formatMS(summary.CommandMS),
			formatMS(workerOther),
			formatMS(summary.VerifyMS),
			formatMS(summary.OtherMS),
		)
		return nil
	}
	writef(
		w,
		"Task time: wall %s median · worker %s · verify %s · review and other %s\n",
		formatMS(summary.WallMS),
		formatMS(summary.WorkerMS),
		formatMS(summary.VerifyMS),
		formatMS(summary.OtherMS),
	)
	return nil
}

// writeLevers prints every rule's status, including the quiet ones, so a
// reader can see what the history was too thin to judge.
func writeLevers(w io.Writer, levers []Lever) error {
	writeln(w)
	if len(levers) == 0 {
		writeln(w, "Levers: none")
		return nil
	}
	fired := 0
	for _, lever := range levers {
		if lever.Fires {
			fired++
		}
	}
	writef(w, "Levers: %d (%d fired)\n", len(levers), fired)
	table := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	writeln(table, "  ID\tSTATUS\tSUMMARY")
	for _, lever := range levers {
		writef(table, "  %s\t%s\t%s\n", lever.ID, lever.Status, lever.Summary)
	}
	return table.Flush()
}

// formatMS prints a millisecond count with the shortest useful precision.
func formatMS(ms int64) string {
	if ms == 0 {
		return "0s"
	}
	rounded := time.Duration(math.Round(float64(ms)/100)) * 100 * time.Millisecond
	if rounded == 0 {
		return "0s"
	}
	return rounded.String()
}

// writef writes to w and drops the error. A failed write to a terminal or pipe
// is not actionable for a CLI.
func writef(w io.Writer, format string, args ...any) {
	_, _ = fmt.Fprintf(w, format, args...)
}

// writeln writes a line to w and drops the error.
func writeln(w io.Writer, args ...any) {
	_, _ = fmt.Fprintln(w, args...)
}

// yesNo words a boolean for the text table.
func yesNo(value bool) string {
	if value {
		return "yes"
	}
	return "no"
}
