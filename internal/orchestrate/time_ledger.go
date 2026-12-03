package orchestrate

import (
	"fmt"
	"strings"
	"time"
)

// Time bucket labels. A bucket is a display group, not a saved value.
const (
	timeBucketWorkerModel    = "Worker model"
	timeBucketWorkerCommands = "Worker commands"
	timeBucketWorkerOther    = "Worker other"
	timeBucketWorkerUnknown  = "Worker (split unknown)"
	timeBucketChecks         = "Gate checks"
	timeBucketReview         = "Review"
	timeBucketOther          = "Other"
	timeBucketOverlap        = "Overlap"
)

// TimeBucket is one row of the time ledger: a group of a run's active time and
// its share of the run's duration.
type TimeBucket struct {
	Label      string
	DurationMS int64
	Share      float64
}

// DuplicateWork is one command that matches a configured gate check by its
// exact text. Runs and DurationMS come from the run's command log; GateRuns and
// GateMS count the gate rows that ran the same check live, while GateReused
// counts passes the gate took from the store instead.
type DuplicateWork struct {
	Command    string
	Check      string
	Runs       int
	DurationMS int64
	GateRuns   int
	GateMS     int64
	GateReused int
}

// TimeLedger is where a run's active time went. Buckets sum to the run's
// DurationMS unless a parallel lane overlapped another, in which case the
// buckets sum past it and an Overlap row names the excess. A reader reconciles
// those with DurationMS = sum(buckets) - Overlap.
type TimeLedger struct {
	Buckets    []TimeBucket
	Duplicates []DuplicateWork
	// OverlapMS is how far the buckets sum past DurationMS when parallel lanes
	// overlapped. Zero when the buckets fit the window.
	OverlapMS int64
	// HasSplit is true when the harness reported worker model or command time.
	// A false value labels the worker row "Worker (split unknown)".
	HasSplit bool
}

// BuildTimeLedger groups a usage rollup into display buckets and joins the run's
// commands to the gate rows that ran the same configured check. It is pure, so
// every view computes the same table from the same inputs.
func BuildTimeLedger(usage Usage, commands []CommandStat, checks []CheckState) TimeLedger {
	worker := usage.Roles["worker"]
	ledger := TimeLedger{HasSplit: worker.ModelMS > 0 || worker.CommandMS > 0}

	var buckets []TimeBucket
	add := func(label string, ms int64) {
		if ms > 0 {
			buckets = append(buckets, TimeBucket{Label: label, DurationMS: ms})
		}
	}
	if ledger.HasSplit {
		add(timeBucketWorkerModel, worker.ModelMS)
		add(timeBucketWorkerCommands, worker.CommandMS)
		add(timeBucketWorkerOther, worker.DurationMS-worker.ModelMS-worker.CommandMS)
	} else {
		add(timeBucketWorkerUnknown, worker.DurationMS)
	}
	add(timeBucketChecks, usage.VerifyMS)
	add(timeBucketReview, reviewerDuration(usage))

	// The remaining time holds note turns, checkpoints, merges, and waiting.
	// A parallel group can make the buckets sum past the window; the Overlap
	// row then names the excess instead of hiding it under a negative Other.
	subtotal := bucketDuration(buckets)
	if usage.DurationMS > 0 {
		switch over := subtotal - usage.DurationMS; {
		case over < 0:
			add(timeBucketOther, -over)
		case over > 0:
			ledger.OverlapMS = over
			buckets = append(buckets, TimeBucket{Label: timeBucketOverlap, DurationMS: over})
		}
	}

	denominator := max(usage.DurationMS, subtotal)
	for i := range buckets {
		if denominator > 0 {
			buckets[i].Share = float64(buckets[i].DurationMS) / float64(denominator)
		}
	}
	ledger.Buckets = buckets
	ledger.Duplicates = duplicateWork(commands, checks)
	return ledger
}

// reviewerDuration sums every reviewer role's turn time.
func reviewerDuration(usage Usage) int64 {
	var total int64
	for name, role := range usage.Roles {
		if strings.HasPrefix(name, "reviewer") {
			total += role.DurationMS
		}
	}
	return total
}

// bucketDuration sums the buckets recorded so far.
func bucketDuration(buckets []TimeBucket) int64 {
	var total int64
	for _, bucket := range buckets {
		total += bucket.DurationMS
	}
	return total
}

// gateCheckRun counts how one check's rows ran or reused during the run.
type gateCheckRun struct {
	runs   int
	reused int
	ms     int64
}

// duplicateWork joins each command that repeats a configured check to the gate
// rows that ran that check. The command order is the run's own order, slowest
// first.
func duplicateWork(commands []CommandStat, checks []CheckState) []DuplicateWork {
	if len(commands) == 0 {
		return nil
	}
	gate := make(map[string]gateCheckRun, len(checks))
	for _, row := range checks {
		run := gate[row.Name]
		switch {
		case row.Reused:
			run.reused++
		case row.State == CheckPassed || row.State == CheckFailed:
			run.runs++
			run.ms += max(row.DurationMS, 0)
		}
		gate[row.Name] = run
	}
	var duplicates []DuplicateWork
	for _, stat := range commands {
		if stat.Check == "" {
			continue
		}
		duplicate := DuplicateWork{
			Command:    stat.Command,
			Check:      stat.Check,
			Runs:       stat.Count,
			DurationMS: stat.DurationMS,
		}
		if run, ok := gate[stat.Check]; ok {
			duplicate.GateRuns = run.runs
			duplicate.GateMS = run.ms
			duplicate.GateReused = run.reused
		}
		duplicates = append(duplicates, duplicate)
	}
	return duplicates
}

// CheckRows gathers the gate rows the run still holds: the sequential lane's
// last verify, every parallel lane's last verify, and the final gate's.
func (run *Run) CheckRows() []CheckState {
	rows := append([]CheckState(nil), run.Checks...)
	if run.Group != nil {
		for _, lane := range run.Group.Lanes {
			rows = append(rows, lane.Checks...)
		}
	}
	if run.Gate != nil {
		rows = append(rows, run.Gate.Checks...)
	}
	return rows
}

// timeBucketLine renders one bucket line for the summary, such as "Worker
// model  6m0s  30%".
func timeBucketLine(bucket TimeBucket) string {
	return fmt.Sprintf("| %s | %s | %s |",
		bucket.Label,
		summaryDuration(time.Duration(bucket.DurationMS)*time.Millisecond),
		summaryShare(bucket.Share),
	)
}

// summaryShare renders a bucket's share of the run as a whole percent.
func summaryShare(share float64) string {
	return fmt.Sprintf("%.0f%%", share*100)
}
