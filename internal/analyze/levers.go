package analyze

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/gate"
)

// Lever thresholds. They sit in the digest so a reader can see the line each
// rule used, and flags move only the recurrence line.
const (
	deferCheckShare             = 0.25
	deferCheckMinGates          = 10
	deferCheckMaxFailRate       = 0.05
	coarserReviewFirstRoundRate = 0.9
	coarserReviewMinReviews     = 15
)

// Lever statuses. A lever that lacks enough records says so instead of
// pretending the rule did not apply.
const (
	leverFires         = "fires"
	leverBelow         = "does not fire"
	leverInsufficient  = "insufficient data"
	leverNotApplicable = "not applicable"
)

// Lever is one speed rule's outcome with the evidence a reader needs. ID is
// citable; Rule names the table entry it came from.
type Lever struct {
	ID      string `json:"id"`
	Rule    string `json:"rule"`
	Title   string `json:"title"`
	Status  string `json:"status"`
	Fires   bool   `json:"fires"`
	Summary string `json:"summary"`

	DeferCheck    *DeferCheckEvidence   `json:"defer_check,omitempty"`
	OrderChecks   *OrderChecksEvidence  `json:"order_checks,omitempty"`
	CoarserReview *CadenceEvidence      `json:"coarser_review,omitempty"`
	GuardCluster  *GuardClusterEvidence `json:"guard_cluster,omitempty"`
}

// DeferCheckEvidence says how often one check ran and failed before a later
// gate covers it.
type DeferCheckEvidence struct {
	Check         string        `json:"check"`
	Share         float64       `json:"share"`
	Gates         int           `json:"gates"`
	Failed        int           `json:"failed"`
	FailRate      float64       `json:"fail_rate"`
	PhaseGate     bool          `json:"phase_gate"`
	FinalGate     bool          `json:"final_gate"`
	FinalFailures int           `json:"final_failures"`
	Catches       []GateFailure `json:"catches,omitempty"`
}

// GateFailure is one failed check gate and where it happened.
type GateFailure struct {
	Run   string `json:"run"`
	Scope string `json:"scope"`
	Phase int    `json:"phase,omitempty"`
	Task  int    `json:"task,omitempty"`
}

// OrderChecksEvidence compares config order with failure rate per second.
type OrderChecksEvidence struct {
	Parallel       bool         `json:"parallel"`
	ConfigOrder    []string     `json:"config_order"`
	SuggestedOrder []string     `json:"suggested_order"`
	Checks         []CheckOrder `json:"checks"`
}

// CheckOrder is one check's measured failure rate per second of run time.
type CheckOrder struct {
	Name              string  `json:"name"`
	Fix               bool    `json:"fix"`
	Gates             int     `json:"gates"`
	Failed            int     `json:"failed"`
	TotalMS           int64   `json:"total_ms"`
	FailuresPerSecond float64 `json:"failures_per_second"`
}

// CadenceEvidence shows what coarser task reviews would have missed.
type CadenceEvidence struct {
	Reviews            int                `json:"reviews"`
	FirstRoundApproved int                `json:"first_round_approved"`
	Rate               float64            `json:"rate"`
	LaterRepeats       int                `json:"later_repeats"`
	Rejections         []CadenceRejection `json:"rejections,omitempty"`
}

// CadenceRejection is one task review that asked for changes, with its rules.
type CadenceRejection struct {
	Run      string   `json:"run"`
	Phase    int      `json:"phase,omitempty"`
	Task     int      `json:"task,omitempty"`
	Round    int      `json:"round,omitempty"`
	Findings []string `json:"findings"`
}

// GuardClusterEvidence sizes the saving a guard for one recurring cluster could
// bring. The estimate assumes each review round took an equal share of a task.
type GuardClusterEvidence struct {
	Cluster    string `json:"cluster"`
	Tasks      int    `json:"tasks"`
	TimedTasks int    `json:"timed_tasks"`
	EstimateMS int64  `json:"estimate_ms"`
}

// buildLevers applies every speed rule to the selected runs. A rule with no
// records says insufficient data rather than staying silent.
func buildLevers(
	scans []runScan,
	clusters []Cluster,
	samples []timingSample,
	thresholds Thresholds,
	cfg config.Config,
) []Lever {
	var (
		checks   []checkRecord
		reviews  []reviewRecord
		findings []Finding
	)
	for _, scan := range scans {
		checks = append(checks, scan.checks...)
		reviews = append(reviews, scan.reviews...)
		findings = append(findings, scan.findings...)
	}

	levers := make([]Lever, 0, 6)
	levers = append(levers, deferCheckLevers(checks, cfg, thresholds)...)
	levers = append(levers, orderChecksLever(checks, cfg))
	levers = append(levers, coarserReviewLever(reviews, findings, thresholds))
	levers = append(levers, guardClusterLevers(clusters, samples, thresholds)...)
	return levers
}

// deferCheckLevers weighs every configured or observed per-turn check. Each
// check is its own lever because a reader acts on one check at a time.
func deferCheckLevers(checks []checkRecord, cfg config.Config, thresholds Thresholds) []Lever {
	names := make(map[string]bool)
	configuredRun := make(map[string]string)
	for _, check := range cfg.Implement.Verify.Checks {
		names[check.Name] = true
		configuredRun[check.Name] = check.Run
	}
	for _, check := range checks {
		if check.scope == scopeTask || check.scope == scopePhase {
			names[check.name] = true
		}
	}
	if len(names) == 0 {
		return []Lever{{
			ID:      "defer-check",
			Rule:    "defer-check",
			Title:   "Defer an expensive check",
			Status:  leverInsufficient,
			Summary: "no configured or observed per-turn checks",
		}}
	}

	ordered := make([]string, 0, len(names))
	for name := range names {
		ordered = append(ordered, name)
	}
	sort.Strings(ordered)

	overall := totalCheckTime(checks)
	finalNames, finalRuns := finalGateChecks(cfg)

	levers := make([]Lever, 0, len(ordered))
	for _, name := range ordered {
		evidence := deferEvidence(name, checks, configuredRun, finalNames, finalRuns, overall)
		status, summary := deferVerdict(evidence, thresholds)
		levers = append(levers, Lever{
			ID:         "defer-check:" + name,
			Rule:       "defer-check",
			Title:      "Defer the " + name + " check",
			Status:     status,
			Fires:      status == leverFires,
			Summary:    summary,
			DeferCheck: evidence,
		})
	}
	return levers
}

// deferEvidence gathers one check's gates, failures, and later-gate coverage.
func deferEvidence(
	name string,
	checks []checkRecord,
	configuredRun map[string]string,
	finalNames map[string]bool,
	finalRuns map[string]bool,
	overall time.Duration,
) *DeferCheckEvidence {
	evidence := &DeferCheckEvidence{Check: name}
	var total time.Duration
	for _, check := range checks {
		if check.name != name {
			continue
		}
		if !check.reused && check.status != gate.Skipped {
			total += check.duration
		}
		switch check.scope {
		case scopeTask, scopePhase:
			if check.reused || check.status == gate.Skipped {
				continue
			}
			evidence.Gates++
			if check.status == gate.Failed {
				evidence.Failed++
				evidence.Catches = append(evidence.Catches, GateFailure{
					Run:   check.run,
					Scope: check.scope,
					Phase: check.phase,
					Task:  check.task,
				})
			}
			if check.scope == scopePhase {
				evidence.PhaseGate = true
			}
		case scopeFinal:
			if check.status == gate.Failed {
				evidence.FinalFailures++
			}
		}
	}
	if overall > 0 {
		evidence.Share = roundTo(float64(total.Milliseconds())/float64(overall.Milliseconds()), 4)
	}
	if evidence.Gates > 0 {
		evidence.FailRate = roundTo(float64(evidence.Failed)/float64(evidence.Gates), 4)
	}
	evidence.FinalGate = finalNames[name] || finalRuns[configuredRun[name]]
	return evidence
}

// finalGateChecks indexes the configured final gate by check name and command.
func finalGateChecks(cfg config.Config) (map[string]bool, map[string]bool) {
	names := make(map[string]bool, len(cfg.Implement.Final.Verify.Checks))
	runs := make(map[string]bool, len(cfg.Implement.Final.Verify.Checks))
	for _, check := range cfg.Implement.Final.Verify.Checks {
		names[check.Name] = true
		runs[check.Run] = true
	}
	return names, runs
}

// totalCheckTime sums every check's measured run time once.
func totalCheckTime(checks []checkRecord) time.Duration {
	var total time.Duration
	for _, check := range checks {
		if check.reused || check.status == gate.Skipped {
			continue
		}
		total += check.duration
	}
	return total
}

// deferVerdict words the rule's outcome. A check needs enough gates, a large
// share of verify time, and a low failure rate before moving it later is safe.
func deferVerdict(evidence *DeferCheckEvidence, thresholds Thresholds) (string, string) {
	if evidence.Gates < thresholds.DeferCheckMinGates {
		return leverInsufficient, fmt.Sprintf(
			"%s ran %d per-turn gates; %d needed",
			evidence.Check, evidence.Gates, thresholds.DeferCheckMinGates,
		)
	}
	if evidence.Share < thresholds.DeferCheckShare {
		return leverBelow, fmt.Sprintf(
			"%s is %d%% of verify time; %d%% needed",
			evidence.Check, percent(evidence.Share), percent(thresholds.DeferCheckShare),
		)
	}
	if evidence.FailRate > thresholds.DeferCheckMaxFailRate {
		return leverBelow, fmt.Sprintf(
			"%s failed %d of %d gates (%d%%); at most %d%% may fail",
			evidence.Check, evidence.Failed, evidence.Gates, percent(evidence.FailRate),
			percent(thresholds.DeferCheckMaxFailRate),
		)
	}
	return leverFires, fmt.Sprintf(
		"%s is %d%% of verify time and failed %d of %d gates",
		evidence.Check, percent(evidence.Share), evidence.Failed, evidence.Gates,
	)
}

// orderChecksLever compares config order with failure rate per second.
func orderChecksLever(checks []checkRecord, cfg config.Config) Lever {
	lever := Lever{
		ID:          "order-checks",
		Rule:        "order-checks",
		Title:       "Run the checks most likely to fail first",
		Status:      leverInsufficient,
		Summary:     "no configured verify checks",
		OrderChecks: &OrderChecksEvidence{Parallel: cfg.Implement.Verify.Parallel},
	}
	evidence := lever.OrderChecks
	if len(cfg.Implement.Verify.Checks) == 0 {
		return lever
	}

	totals := make(map[string]*CheckOrder)
	for _, check := range cfg.Implement.Verify.Checks {
		totals[check.Name] = &CheckOrder{Name: check.Name, Fix: check.Fix}
	}
	totalGates := 0
	for _, check := range checks {
		order := totals[check.name]
		if order == nil || check.reused || check.status == gate.Skipped || check.scope == scopeFinal {
			continue
		}
		order.Gates++
		order.TotalMS += check.duration.Milliseconds()
		if check.status == gate.Failed {
			order.Failed++
		}
		totalGates++
	}

	evidence.Checks = make([]CheckOrder, 0, len(cfg.Implement.Verify.Checks))
	evidence.ConfigOrder = make([]string, 0, len(cfg.Implement.Verify.Checks))
	for _, check := range cfg.Implement.Verify.Checks {
		order := *totals[check.Name]
		order.FailuresPerSecond = failureRate(order.Failed, order.TotalMS)
		evidence.ConfigOrder = append(evidence.ConfigOrder, check.Name)
		evidence.Checks = append(evidence.Checks, order)
	}

	sorted := append([]CheckOrder(nil), evidence.Checks...)
	sort.SliceStable(sorted, func(i, j int) bool {
		return sorted[i].FailuresPerSecond > sorted[j].FailuresPerSecond
	})
	evidence.SuggestedOrder = make([]string, 0, len(sorted))
	for _, order := range sorted {
		evidence.SuggestedOrder = append(evidence.SuggestedOrder, order.Name)
	}

	switch {
	case totalGates == 0:
		lever.Summary = "no per-turn gates have run"
	case !evidence.Parallel && !equalStrings(evidence.ConfigOrder, evidence.SuggestedOrder):
		lever.Status = leverFires
		lever.Fires = true
		lever.Summary = "sorted by failure rate per second: " +
			strings.Join(evidence.SuggestedOrder, ", ")
	case evidence.Parallel:
		lever.Status = leverNotApplicable
		lever.Summary = "verify runs checks in parallel"
	default:
		lever.Status = leverBelow
		lever.Summary = "config order already matches failure rate per second"
	}
	return lever
}

// failureRate measures failures per second, treating a sub-second gate with a
// failure as one failure per second so it still ranks above a clean check.
func failureRate(failed int, totalMS int64) float64 {
	switch {
	case totalMS > 0:
		return roundTo(float64(failed)/(float64(totalMS)/1000), 4)
	case failed > 0:
		return float64(failed)
	default:
		return 0
	}
}

// coarserReviewLever weighs task reviews that passed on the first try. A
// rejection that shows up again later means coarser cadence would have missed
// it, so the evidence counts those repeats.
func coarserReviewLever(reviews []reviewRecord, findings []Finding, thresholds Thresholds) Lever {
	evidence := &CadenceEvidence{}
	for _, review := range reviews {
		if review.scope != scopeTask || review.unreadable {
			continue
		}
		evidence.Reviews++
		if review.round <= 1 && review.approved {
			evidence.FirstRoundApproved++
		}
	}
	if evidence.Reviews > 0 {
		evidence.Rate = roundTo(float64(evidence.FirstRoundApproved)/float64(evidence.Reviews), 4)
	}

	laterFindings := 0
	byReview := make(map[string][]Finding)
	for _, finding := range findings {
		if finding.Scope != scopeTask {
			continue
		}
		byReview[finding.File] = append(byReview[finding.File], finding)
	}
	for _, review := range reviews {
		if review.scope != scopeTask || review.unreadable || review.approved {
			continue
		}
		rules := make([]string, 0)
		for _, finding := range byReview[review.file] {
			rules = append(rules, finding.Rule)
			if repeatsLater(finding, findings) {
				laterFindings++
			}
		}
		if len(rules) == 0 {
			continue
		}
		evidence.Rejections = append(evidence.Rejections, CadenceRejection{
			Run:      review.run,
			Phase:    review.phase,
			Task:     review.task,
			Round:    review.round,
			Findings: rules,
		})
	}
	evidence.LaterRepeats = laterFindings

	lever := Lever{
		ID:            "coarser-review-cadence",
		Rule:          "coarser-review-cadence",
		Title:         "Review tasks less often",
		Status:        leverInsufficient,
		Summary:       "no task reviews",
		CoarserReview: evidence,
	}
	switch {
	case evidence.Reviews == 0:
		return lever
	case evidence.Reviews < thresholds.CoarserReviewMinReviews:
		lever.Summary = fmt.Sprintf(
			"%d task reviews; %d needed",
			evidence.Reviews, thresholds.CoarserReviewMinReviews,
		)
		return lever
	case evidence.Rate >= thresholds.CoarserReviewFirstRound:
		lever.Status = leverFires
		lever.Fires = true
		lever.Summary = fmt.Sprintf(
			"%d of %d task reviews passed on the first round (%d%%)",
			evidence.FirstRoundApproved, evidence.Reviews, percent(evidence.Rate),
		)
		return lever
	default:
		lever.Status = leverBelow
		lever.Summary = fmt.Sprintf(
			"%d of %d task reviews passed on the first round (%d%%); %d%% needed",
			evidence.FirstRoundApproved, evidence.Reviews, percent(evidence.Rate),
			percent(thresholds.CoarserReviewFirstRound),
		)
		return lever
	}
}

// repeatsLater reports whether a task finding says the same thing in a later
// round of the task or in a later phase or final review of the same run.
func repeatsLater(finding Finding, findings []Finding) bool {
	for _, other := range findings {
		if other.Run != finding.Run {
			continue
		}
		laterTask := other.Scope == scopeTask && other.Phase == finding.Phase &&
			other.Task == finding.Task && other.Round > finding.Round
		if !laterTask && !isLaterScope(other) {
			continue
		}
		threshold := crossCategoryJaccard
		if strings.EqualFold(other.Category, finding.Category) {
			threshold = sameCategoryJaccard
		}
		if jaccard(other.tokens, finding.tokens) >= threshold {
			return true
		}
	}
	return false
}

// isLaterScope reports a review that comes after a task in the same run.
func isLaterScope(finding Finding) bool {
	return finding.Scope == scopePhase || finding.Scope == scopeHandoff || finding.Scope == scopeFinal
}

// guardClusterLevers sizes a guard for each recurring cluster. A cluster below
// the recurrence line gets one quiet lever so the reader sees the rule ran.
func guardClusterLevers(clusters []Cluster, samples []timingSample, thresholds Thresholds) []Lever {
	if len(clusters) == 0 {
		return []Lever{{
			ID:      "guard-cluster",
			Rule:    "guard-cluster",
			Title:   "Add a guard for a recurring finding",
			Status:  leverInsufficient,
			Summary: "no findings to cluster",
		}}
	}

	var recurring []Cluster
	for _, cluster := range clusters {
		if cluster.Recurring {
			recurring = append(recurring, cluster)
		}
	}
	if len(recurring) == 0 {
		return []Lever{{
			ID:     "guard-cluster",
			Rule:   "guard-cluster",
			Title:  "Add a guard for a recurring finding",
			Status: leverBelow,
			Summary: fmt.Sprintf(
				"no cluster reaches %d findings across %d runs",
				thresholds.MinCount, thresholds.MinRuns,
			),
		}}
	}

	levers := make([]Lever, 0, len(recurring))
	for _, cluster := range recurring {
		evidence := guardEvidence(cluster, samples)
		levers = append(levers, Lever{
			ID:     "guard-cluster:" + cluster.ID,
			Rule:   "guard-cluster",
			Title:  "Guard the " + cluster.Name + " cluster",
			Status: leverFires,
			Fires:  true,
			Summary: fmt.Sprintf(
				"%s hit %d tasks; estimated %s saved because per-round time is not recorded",
				cluster.ID, evidence.Tasks, formatMS(evidence.EstimateMS),
			),
			GuardCluster: evidence,
		})
	}
	return levers
}

// guardEvidence sums each task's wall time times the rounds a guard would
// remove. The result is an estimate because per-round time is not recorded.
func guardEvidence(cluster Cluster, samples []timingSample) *GuardClusterEvidence {
	evidence := &GuardClusterEvidence{Cluster: cluster.ID}
	seen := make(map[string]bool)
	var saved time.Duration
	for _, member := range cluster.members {
		if member.Scope != scopeTask {
			continue
		}
		key := member.Run + "|" + taskWorkKey(member.Phase, member.Task)
		if seen[key] {
			continue
		}
		seen[key] = true
		evidence.Tasks++
		sample, ok := taskSample(samples, member.Run, member.Phase, member.Task)
		if !ok {
			continue
		}
		evidence.TimedTasks++
		if sample.rounds > 1 {
			saved += time.Duration(float64(sample.wall) * float64(sample.rounds-1) / float64(sample.rounds))
		}
	}
	evidence.EstimateMS = saved.Milliseconds()
	return evidence
}

// taskSample finds the timed sample for one task in one run.
func taskSample(samples []timingSample, run string, phase, task int) (timingSample, bool) {
	for _, sample := range samples {
		if sample.scope == scopeTask && sample.run == run && sample.phase == phase && sample.task == task {
			return sample, true
		}
	}
	return timingSample{}, false
}

// equalStrings reports whether two string slices hold the same values in order.
func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// percent turns a fraction into whole percentage points for a summary.
func percent(fraction float64) int {
	return int(roundTo(fraction*100, 0))
}
