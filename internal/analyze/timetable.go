package analyze

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"time"

	"github.com/kalverra/good-vibes/internal/gate"
	"github.com/kalverra/good-vibes/internal/orchestrate"
)

// scopeRun names the whole-run sample the timetable keeps for done runs.
const scopeRun = "run"

// Timetable is where the selected runs spent their time. Records are reduced to
// milliseconds, and a scope with no timed records has a zero summary and a
// sample count of zero, so a run that lacks timing never enters a sum.
type Timetable struct {
	// Runs covers done runs only. A stopped run's idle gap would swamp it.
	Runs TimingSummary `json:"runs"`
	// Task covers every timed task checkpoint, whatever the run's status.
	Task    TimingSummary `json:"task"`
	Phases  []ScopeTiming `json:"phases"`
	Tasks   []ScopeTiming `json:"tasks"`
	Checks  []CheckTiming `json:"checks"`
	Reviews []ReviewScope `json:"reviews"`

	// samples holds the unexported per-checkpoint records later levers use.
	samples []timingSample
}

// TimingSummary describes a set of work units. Wall, worker, and verify are
// medians, and other is the residual of those medians so the four buckets add
// up. Other floors at zero because a worker window can overshoot its checkpoint
// segment. It mixes review time with everything unrecorded.
//
// ModelMS and CommandMS split the worker median when every timed sample
// recorded the split, and Split says so. A set with any unsplit sample leaves
// the worker figure whole, because one median cannot cover two harnesses.
type TimingSummary struct {
	Samples   int   `json:"samples"`
	WallMS    int64 `json:"wall_ms"`
	WorkerMS  int64 `json:"worker_ms"`
	ModelMS   int64 `json:"model_ms,omitempty"`
	CommandMS int64 `json:"command_ms,omitempty"`
	VerifyMS  int64 `json:"verify_ms"`
	OtherMS   int64 `json:"other_ms"`
	Split     bool  `json:"worker_split,omitempty"`
}

// ScopeTiming is one phase or task number's summary.
type ScopeTiming struct {
	Phase int `json:"phase,omitempty"`
	Task  int `json:"task,omitempty"`
	TimingSummary
}

// CheckTiming is one configured check's history across every verify log.
type CheckTiming struct {
	Name     string  `json:"name"`
	Gates    int     `json:"gates"`
	Passed   int     `json:"passed"`
	Failed   int     `json:"failed"`
	Skipped  int     `json:"skipped"`
	Reused   int     `json:"reused"`
	TotalMS  int64   `json:"total_ms"`
	MedianMS int64   `json:"median_ms"`
	P90MS    int64   `json:"p90_ms"`
	Share    float64 `json:"share"`
}

// ReviewScope is one review cadence's outcome counts.
type ReviewScope struct {
	Scope        string  `json:"scope"`
	Reviews      int     `json:"reviews"`
	Approved     int     `json:"approved"`
	Rejected     int     `json:"rejected"`
	Unreadable   int     `json:"unreadable,omitempty"`
	Findings     int     `json:"findings"`
	PerRejection float64 `json:"findings_per_rejection"`
}

// timingSample is one timed work unit: a task, a phase checkpoint, the final
// stage, or a whole run.
type timingSample struct {
	run     string
	change  string
	scope   string
	phase   int
	task    int
	wall    time.Duration
	worker  time.Duration
	model   time.Duration
	command time.Duration
	verify  time.Duration
	other   time.Duration
	rounds  int
	// split is true when this work unit's harness reported model or command
	// time, so the worker figure can be divided.
	split bool
}

// reviewRecord is one verdict file's outcome.
type reviewRecord struct {
	run        string
	file       string
	scope      string
	phase      int
	task       int
	round      int
	approved   bool
	findings   int
	unreadable bool
}

// checkRecord is one check header from one verify log.
type checkRecord struct {
	run      string
	name     string
	scope    string
	phase    int
	task     int
	status   gate.Status
	duration time.Duration
	reused   bool
}

var (
	// taskVerifyPattern matches verify-p<P>-t<T>-a<N>.log and its legacy
	// r<N> spelling.
	taskVerifyPattern = regexp.MustCompile(`^verify-p(\d+)-t(\d+)-[ar]\d+\.log$`)
	// phaseVerifyPattern matches verify-p<P>-review-a<N>.log.
	phaseVerifyPattern = regexp.MustCompile(`^verify-p(\d+)-review-[ar]\d+\.log$`)
	// finalVerifyPattern matches verify-final-a<N>.log.
	finalVerifyPattern = regexp.MustCompile(`^verify-final-[ar]\d+\.log$`)
)

// buildTimetable turns the selected runs and their scans into the digest's
// timetable. Every grouping sorts, so the result is byte-stable.
func buildTimetable(runs []*orchestrate.Run, scans []runScan) Timetable {
	var (
		samples []timingSample
		checks  []checkRecord
		reviews []reviewRecord
	)
	for i, run := range runs {
		samples = append(samples, checkpointSamples(run, scans[i])...)
		checks = append(checks, scans[i].checks...)
		reviews = append(reviews, scans[i].reviews...)
	}

	timetable := Timetable{
		Runs:    summarize(filterScope(samples, scopeRun)),
		Task:    summarize(filterScope(samples, scopeTask)),
		Phases:  phaseTotals(samples),
		Tasks:   taskTotals(samples),
		Checks:  checkTimings(checks),
		Reviews: reviewScopes(reviews),
		samples: samples,
	}
	return timetable
}

// parseVerifyName says which work unit a verify log belongs to. A log from an
// older name the analysis does not know still counts in the check table, but
// not in any task, phase, or final sum.
func parseVerifyName(name string) verifyMeta {
	if match := taskVerifyPattern.FindStringSubmatch(name); match != nil {
		return verifyMeta{scope: scopeTask, phase: atoi(match[1]), task: atoi(match[2])}
	}
	if match := phaseVerifyPattern.FindStringSubmatch(name); match != nil {
		return verifyMeta{scope: scopePhase, phase: atoi(match[1])}
	}
	if finalVerifyPattern.MatchString(name) {
		return verifyMeta{scope: scopeFinal}
	}
	return verifyMeta{}
}

// verifyMeta is the work unit a verify log covers.
type verifyMeta struct {
	scope string
	phase int
	task  int
}

// readVerifyLog parses one verify log into the check records the timetable
// counts. A log from before the header format yields no records and no error.
func readVerifyLog(path string) ([]checkRecord, error) {
	content, err := os.ReadFile(path) //nolint:gosec // path is inside the run folder
	if err != nil {
		return nil, err
	}
	checks, err := gate.ParseLog(string(content))
	if err != nil {
		return nil, err
	}
	meta := parseVerifyName(filepath.Base(path))
	records := make([]checkRecord, 0, len(checks))
	for _, check := range checks {
		records = append(records, checkRecord{
			name:     check.Name,
			scope:    meta.scope,
			phase:    meta.phase,
			task:     meta.task,
			status:   check.Status,
			duration: check.Duration,
			reused:   check.Reuse != "",
		})
	}
	return records, nil
}

// checkpointSamples turns one run's checkpoints into timed samples. A task
// checkpoint's wall is its `at` minus the last checkpoint, and its other time
// is what wall holds after worker and verify are subtracted.
func checkpointSamples(run *orchestrate.Run, scan runScan) []timingSample {
	started := parseRunTime(run.Started)
	previous := started
	byTask, byPhase, final, total := verifyTimes(scan.checks)
	taskRounds, phaseRounds := reviewRounds(scan.reviews)

	samples := make([]timingSample, 0, len(run.Checkpoints)+1)
	var (
		last       time.Time
		runWorker  time.Duration
		runModel   time.Duration
		runCommand time.Duration
		runSplit   = true
	)
	for _, checkpoint := range run.Checkpoints {
		at := parseRunTime(checkpoint.At)
		if at.IsZero() {
			continue
		}
		if checkpoint.Close {
			continue
		}
		worker := roleTime(checkpoint.Usage, "worker")
		model, command, split := roleSplit(checkpoint.Usage, "worker")
		if worker > 0 && !split {
			runSplit = false
		}
		scope := checkpointScope(checkpoint)
		phase := checkpoint.Phase
		task := checkpoint.Task
		verify := verifyFor(scope, phase, task, byTask, byPhase, final, total)
		rounds := 0
		switch scope {
		case scopeTask:
			rounds = taskRounds[taskWorkKey(phase, task)]
		case scopePhase:
			rounds = phaseRounds[phase]
		}

		runWorker += worker
		runModel += model
		runCommand += command
		last = at
		if !previous.IsZero() && at.After(previous) {
			wall := at.Sub(previous)
			samples = append(samples, timingSample{
				run:     run.ID,
				change:  run.Slug,
				scope:   scope,
				phase:   phase,
				task:    task,
				wall:    wall,
				worker:  worker,
				model:   model,
				command: command,
				verify:  verify,
				other:   wall - worker - verify,
				rounds:  rounds,
				split:   split || worker == 0,
			})
		}
		if previous.IsZero() || at.After(previous) {
			previous = at
		}
	}

	if run.Status == orchestrate.Done && !started.IsZero() && last.After(started) {
		wall := last.Sub(started)
		samples = append(samples, timingSample{
			run:     run.ID,
			change:  run.Slug,
			scope:   scopeRun,
			wall:    wall,
			worker:  runWorker,
			model:   runModel,
			command: runCommand,
			verify:  total,
			other:   wall - runWorker - total,
			split:   runSplit && runWorker > 0,
		})
	}
	return samples
}

// checkpointScope says which work unit a checkpoint ends.
func checkpointScope(checkpoint orchestrate.Checkpoint) string {
	switch {
	case checkpoint.Final:
		return scopeFinal
	case checkpoint.Task > 0:
		return scopeTask
	case checkpoint.Phase > 0:
		return scopePhase
	default:
		return scopeRun
	}
}

// verifyFor picks the verify time that belongs to one checkpoint's scope.
func verifyFor(
	scope string,
	phase, task int,
	byTask map[string]time.Duration,
	byPhase map[int]time.Duration,
	final, total time.Duration,
) time.Duration {
	switch scope {
	case scopeTask:
		return byTask[taskWorkKey(phase, task)]
	case scopePhase:
		return byPhase[phase]
	case scopeFinal:
		return final
	default:
		return total
	}
}

// verifyTimes sums the check durations each scope holds in one run.
func verifyTimes(checks []checkRecord) (map[string]time.Duration, map[int]time.Duration, time.Duration, time.Duration) {
	byTask := make(map[string]time.Duration)
	byPhase := make(map[int]time.Duration)
	var final, total time.Duration
	for _, check := range checks {
		total += check.duration
		switch check.scope {
		case scopeTask:
			byTask[taskWorkKey(check.phase, check.task)] += check.duration
		case scopePhase:
			byPhase[check.phase] += check.duration
		case scopeFinal:
			final += check.duration
		}
	}
	return byTask, byPhase, final, total
}

// reviewRounds is the highest review attempt each task and phase reached.
func reviewRounds(reviews []reviewRecord) (map[string]int, map[int]int) {
	tasks := make(map[string]int)
	phases := make(map[int]int)
	for _, review := range reviews {
		switch review.scope {
		case scopeTask:
			key := taskWorkKey(review.phase, review.task)
			tasks[key] = max(tasks[key], review.round)
		case scopePhase:
			phases[review.phase] = max(phases[review.phase], review.round)
		}
	}
	return tasks, phases
}

// taskWorkKey names one task inside one phase.
func taskWorkKey(phase, task int) string {
	return fmt.Sprintf("p%d/t%d", phase, task)
}

// roleTime reads one role's recorded turn time.
func roleTime(usage orchestrate.Usage, role string) time.Duration {
	return time.Duration(usage.Roles[role].DurationMS) * time.Millisecond
}

// roleSplit reads one role's model and command time. ok is false when the
// harness reported neither, so the role's figure stays whole.
func roleSplit(usage orchestrate.Usage, role string) (model, command time.Duration, ok bool) {
	entry := usage.Roles[role]
	model = time.Duration(entry.ModelMS) * time.Millisecond
	command = time.Duration(entry.CommandMS) * time.Millisecond
	return model, command, entry.ModelMS > 0 || entry.CommandMS > 0
}

// parseRunTime reads a checkpoint time. An unreadable time is treated as
// missing so an old record degrades instead of failing the digest.
func parseRunTime(value string) time.Time {
	if value == "" {
		return time.Time{}
	}
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return time.Time{}
	}
	return parsed
}

// filterScope keeps one scope's samples.
func filterScope(samples []timingSample, scope string) []timingSample {
	kept := make([]timingSample, 0, len(samples))
	for _, sample := range samples {
		if sample.scope == scope {
			kept = append(kept, sample)
		}
	}
	return kept
}

// summarize takes the median of each recorded bucket. Other is the residual of
// those medians, so a task's report reads as one breakdown; it floors at zero
// when a worker window overshoots its segment. The worker median splits into
// model, command, and other only when every sample recorded the split.
func summarize(samples []timingSample) TimingSummary {
	summary := TimingSummary{Samples: len(samples)}
	if len(samples) == 0 {
		return summary
	}
	var (
		walls    = make([]int64, 0, len(samples))
		workers  = make([]int64, 0, len(samples))
		models   = make([]int64, 0, len(samples))
		commands = make([]int64, 0, len(samples))
		verifies = make([]int64, 0, len(samples))
		split    = true
	)
	for _, sample := range samples {
		walls = append(walls, sample.wall.Milliseconds())
		workers = append(workers, sample.worker.Milliseconds())
		models = append(models, sample.model.Milliseconds())
		commands = append(commands, sample.command.Milliseconds())
		verifies = append(verifies, sample.verify.Milliseconds())
		if !sample.split {
			split = false
		}
	}
	summary.WallMS = median(walls)
	summary.WorkerMS = median(workers)
	summary.VerifyMS = median(verifies)
	summary.OtherMS = max(summary.WallMS-summary.WorkerMS-summary.VerifyMS, 0)
	if split && summary.WorkerMS > 0 {
		summary.Split = true
		summary.ModelMS = median(models)
		summary.CommandMS = median(commands)
	}
	return summary
}

// median returns the middle value, or the mean of the two middle values.
func median(values []int64) int64 {
	if len(values) == 0 {
		return 0
	}
	sorted := append([]int64(nil), values...)
	slices.Sort(sorted)
	middle := len(sorted) / 2
	if len(sorted)%2 == 1 {
		return sorted[middle]
	}
	return (sorted[middle-1] + sorted[middle]) / 2
}

// percentile returns the nearest-rank percentile of a set.
func percentile(values []time.Duration, fraction float64) time.Duration {
	if len(values) == 0 {
		return 0
	}
	sorted := append([]time.Duration(nil), values...)
	slices.Sort(sorted)
	index := int(math.Ceil(fraction*float64(len(sorted)))) - 1
	index = max(0, min(index, len(sorted)-1))
	return sorted[index]
}

// phaseTotals sums each phase's task and phase-checkpoint samples per run,
// then takes the median across runs. One phase per run is one sample, so a
// phase with four tasks does not outweigh a phase with one.
func phaseTotals(samples []timingSample) []ScopeTiming {
	type sums struct {
		wall, worker, model, command, verify time.Duration
		unsplit                              bool
	}
	byPhase := make(map[int]map[string]*sums)
	for _, sample := range samples {
		if sample.phase <= 0 {
			continue
		}
		if sample.scope != scopeTask && sample.scope != scopePhase {
			continue
		}
		if byPhase[sample.phase] == nil {
			byPhase[sample.phase] = make(map[string]*sums)
		}
		entry := byPhase[sample.phase][sample.run]
		if entry == nil {
			entry = &sums{}
			byPhase[sample.phase][sample.run] = entry
		}
		entry.wall += sample.wall
		entry.worker += sample.worker
		entry.model += sample.model
		entry.command += sample.command
		entry.verify += sample.verify
		if !sample.split {
			entry.unsplit = true
		}
	}

	phases := make([]ScopeTiming, 0, len(byPhase))
	for phase, runs := range byPhase {
		perRun := make([]timingSample, 0, len(runs))
		for _, entry := range runs {
			perRun = append(perRun, timingSample{
				wall:    entry.wall,
				worker:  entry.worker,
				model:   entry.model,
				command: entry.command,
				verify:  entry.verify,
				split:   !entry.unsplit,
			})
		}
		phases = append(phases, ScopeTiming{Phase: phase, TimingSummary: summarize(perRun)})
	}
	sort.Slice(phases, func(i, j int) bool { return phases[i].Phase < phases[j].Phase })
	return phases
}

// taskTotals groups the task samples by global task number.
func taskTotals(samples []timingSample) []ScopeTiming {
	byTask := make(map[int][]timingSample)
	for _, sample := range samples {
		if sample.scope != scopeTask {
			continue
		}
		byTask[sample.task] = append(byTask[sample.task], sample)
	}
	tasks := make([]ScopeTiming, 0, len(byTask))
	for task, group := range byTask {
		tasks = append(tasks, ScopeTiming{Task: task, TimingSummary: summarize(group)})
	}
	sort.Slice(tasks, func(i, j int) bool { return tasks[i].Task < tasks[j].Task })
	return tasks
}

// checkTimings aggregates every check header by name. A reused check counts as
// a gate and a pass but contributes no time, because it did not run.
func checkTimings(checks []checkRecord) []CheckTiming {
	type aggregate struct {
		timing    CheckTiming
		durations []time.Duration
	}
	byName := make(map[string]*aggregate)
	var overall time.Duration
	for _, check := range checks {
		entry := byName[check.name]
		if entry == nil {
			entry = &aggregate{timing: CheckTiming{Name: check.name}}
			byName[check.name] = entry
		}
		entry.timing.Gates++
		switch check.status {
		case gate.Failed:
			entry.timing.Failed++
		case gate.Skipped:
			entry.timing.Skipped++
		default:
			entry.timing.Passed++
		}
		if check.reused {
			entry.timing.Reused++
			continue
		}
		if check.status == gate.Skipped {
			continue
		}
		entry.durations = append(entry.durations, check.duration)
		overall += check.duration
	}

	timings := make([]CheckTiming, 0, len(byName))
	for _, entry := range byName {
		timing := entry.timing
		for _, duration := range entry.durations {
			timing.TotalMS += duration.Milliseconds()
		}
		timing.MedianMS = median(durationsMS(entry.durations))
		timing.P90MS = percentile(entry.durations, 0.9).Milliseconds()
		if overall > 0 {
			timing.Share = roundTo(float64(timing.TotalMS)/float64(overall.Milliseconds()), 4)
		}
		timings = append(timings, timing)
	}
	sort.Slice(timings, func(i, j int) bool {
		if timings[i].TotalMS != timings[j].TotalMS {
			return timings[i].TotalMS > timings[j].TotalMS
		}
		return timings[i].Name < timings[j].Name
	})
	return timings
}

// durationsMS turns durations into milliseconds for the median helper.
func durationsMS(values []time.Duration) []int64 {
	milliseconds := make([]int64, 0, len(values))
	for _, value := range values {
		milliseconds = append(milliseconds, value.Milliseconds())
	}
	return milliseconds
}

// reviewScopes groups verdict outcomes by review scope in a fixed order.
func reviewScopes(reviews []reviewRecord) []ReviewScope {
	byScope := make(map[string]*ReviewScope)
	for _, review := range reviews {
		scope := byScope[review.scope]
		if scope == nil {
			scope = &ReviewScope{Scope: review.scope}
			byScope[review.scope] = scope
		}
		scope.Reviews++
		if review.unreadable {
			scope.Unreadable++
			continue
		}
		if review.approved {
			scope.Approved++
		} else {
			scope.Rejected++
		}
		scope.Findings += review.findings
	}
	scopes := make([]ReviewScope, 0, len(byScope))
	for _, name := range []string{scopeTask, scopePhase, scopeHandoff, scopeFinal} {
		scope := byScope[name]
		if scope == nil {
			continue
		}
		if scope.Rejected > 0 {
			scope.PerRejection = roundTo(float64(scope.Findings)/float64(scope.Rejected), 2)
		}
		scopes = append(scopes, *scope)
	}
	return scopes
}

// roundTo rounds a small ratio so the digest stays readable and stable.
func roundTo(value float64, places int) float64 {
	factor := math.Pow(10, float64(places))
	return math.Round(value*factor) / factor
}
