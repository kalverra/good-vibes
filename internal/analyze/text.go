package analyze

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"text/tabwriter"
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
	if len(digest.Coverage.UnreadableFiles) > 0 {
		writeln(buffered, "\nUnreadable review files:")
		for _, file := range digest.Coverage.UnreadableFiles {
			writef(buffered, "  %s\n", file)
		}
	}
	return buffered.Flush()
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
