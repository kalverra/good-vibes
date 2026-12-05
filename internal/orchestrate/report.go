package orchestrate

import (
	"strings"
	"time"

	"github.com/kalverra/good-vibes/internal/closing"
)

// ReportCounts are the design counts the report needs and the run record does
// not hold.
type ReportCounts struct {
	TasksDone  int
	TasksTotal int
	Phases     int
}

// Report is what a person needs when a run ends: the stats, how the final
// review went, spend per model, and anything to act on. It holds facts only.
// The terminal view decides how to draw them, and the summary file keeps the
// full account.
type Report struct {
	Slug string
	// Outcome is done or stopped.
	Outcome    string
	StopReason string

	Duration    time.Duration
	Cost        float64
	HasCost     bool
	TasksDone   int
	TasksTotal  int
	Phases      int
	Checkpoints int

	// Tokens are the run's totals. CacheHit is the share of input tokens read
	// from cache, and HasCacheHit is false when the run read no input.
	Tokens      ReportTokens
	CacheHit    float64
	HasCacheHit bool
	// Models is the spend per model, highest first. It is empty when the run
	// recorded no model.
	Models []ReportModel

	// Time is where the run's active time went. It is nil when no harness
	// recorded a field the ledger can split.
	Time *TimeLedger

	// Review is nil when no final review ran.
	Review *ReportReview
	// Issues are every open issue from the last final review.
	Issues []string

	DocsChecked int
	DocsUpdated int

	// Closeout is empty when the close-out was written or the run writes none.
	Closeout string
	// Close is the auto-close outcome, empty when auto-close is off.
	Close string

	// PR is the pull request already opened for the run, or nil.
	PR *PRState
	// Ship is the ship section: the base sync, the branch's commits and
	// signature state, and what the recipe did. It is nil for a run that saved
	// no recipe and never synced.
	Ship *ReportShip
	// Recovery is the blocked turn a stopped run waits on, or nil. BuildReport
	// leaves it empty; a reader that has the run view fills it.
	Recovery *ReportRecovery
}

// ReportRecovery is the question and next action for a blocked run. Role is
// qualified with the lane's phase when the blocker came from a group lane.
// Heading is set for a live hold, which words its own heading; Holding marks
// that the run waits in place instead of stopping.
type ReportRecovery struct {
	Role     string
	Agent    string
	Question string
	Remedy   string
	Next     string
	Open     string
	Heading  string
	Holding  bool
}

// ReportTokens are the token totals a report shows.
type ReportTokens struct {
	Fresh     int
	CacheRead int
	Output    int
}

// ReportModel is one model's share of the run.
type ReportModel struct {
	Name    string
	Tokens  int
	Cost    float64
	HasCost bool
}

// ReportReview is the final review's result.
type ReportReview struct {
	Approved int
	Total    int
	Rounds   int
	// Verify names the final verify result: passed, failed, not run yet, or
	// no commands configured.
	Verify string
}

// BuildReport collects a run's end-of-run report. It is pure: the same run
// always gives the same report.
func BuildReport(run *Run, counts ReportCounts) Report {
	usage := run.Usage(RunScope())
	report := Report{
		Slug:        run.Slug,
		Outcome:     summaryOutcome(run),
		Duration:    time.Duration(usage.DurationMS) * time.Millisecond,
		Cost:        usage.CostUSD,
		HasCost:     usage.HasCost,
		TasksDone:   counts.TasksDone,
		TasksTotal:  counts.TasksTotal,
		Phases:      counts.Phases,
		Checkpoints: len(run.Checkpoints),
		Tokens: ReportTokens{
			Fresh:     usage.FreshInput(),
			CacheRead: usage.CacheReadTokens,
			Output:    usage.OutputTokens,
		},
		PR: run.PR,
	}
	if run.Status == Stopped {
		report.StopReason = run.StopReason
	}
	report.CacheHit, report.HasCacheHit = usage.CacheHitRate()
	if usage.HasLedger() {
		ledger := BuildTimeLedger(usage, run.Commands, run.GateChecks)
		report.Time = &ledger
	}
	for _, model := range usage.ModelsByCost() {
		report.Models = append(report.Models, ReportModel{
			Name:    model.Model,
			Tokens:  model.Usage.TotalTokens(),
			Cost:    model.Usage.CostUSD,
			HasCost: model.Usage.HasCost,
		})
	}
	if gate := run.Gate; gate != nil {
		report.Issues = append(report.Issues, gate.Issues...)
		if len(gate.Verdicts) > 0 {
			review := &ReportReview{
				Total:  len(gate.Verdicts),
				Rounds: gate.Round,
				Verify: summaryVerify(run),
			}
			for _, verdict := range gate.Verdicts {
				if verdict.Approved {
					review.Approved++
				}
			}
			report.Review = review
		}
		report.DocsChecked = len(gate.Checked)
		for _, check := range gate.Checked {
			if check.Updated {
				report.DocsUpdated++
			}
		}
	}
	if run.Closeout != nil {
		if line := closing.CloseoutLine(run.Closeout.Status, run.Closeout.Reason); line != "written" {
			report.Closeout = line
		}
	}
	report.Close = closing.Line(run.Close)
	report.Ship = buildShipReport(run)
	return report
}

// Stopped reports whether the run ended before it finished.
func (r Report) Stopped() bool {
	return strings.EqualFold(r.Outcome, "stopped")
}
