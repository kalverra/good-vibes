// Package analyze reads finished run folders and summarizes the review findings
// they hold. It owns the one right answer over run records: which runs count,
// how a finding reads, and which findings say the same thing. The agent reads
// the digest and decides what to do about it.
package analyze

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/orchestrate"
)

// Defaults for the recurrence line and the digest's size.
const (
	defaultMinCount      = 3
	defaultMinRuns       = 2
	sameCategoryJaccard  = 0.5
	crossCategoryJaccard = 0.7
	defaultClusterLimit  = 20
	quoteLimit           = 3
	topPathLimit         = 5
	topPackageLimit      = 5
)

// Options selects the runs and moves the recurrence line. A zero field takes
// its default; tests and later flags may set any of them.
type Options struct {
	// Now is the clock used for --since. Zero uses time.Now.
	Now time.Time
	// Since keeps runs started within this window. Zero keeps every run.
	Since time.Duration
	// Change keeps runs for one change slug. Empty keeps every change.
	Change string
	// Limit keeps the newest N runs after the other filters. Zero keeps all.
	Limit int
	// MinCount and MinRuns are the recurrence line.
	MinCount int
	MinRuns  int
	// Full adds every finding to each cluster. The digest still lists the top
	// clusters so a huge history does not swamp the agent.
	Full bool
	// Config is the project config the inventory reads. The zero value lists no
	// checks or lenses.
	Config config.Config
	// ProjectDir holds the config, guard files, and lens guidance. Empty uses
	// the store's project root.
	ProjectDir string
}

// Digest is the whole analysis. Field names are the JSON keys.
type Digest struct {
	Window     Window     `json:"window"`
	Coverage   Coverage   `json:"coverage"`
	Thresholds Thresholds `json:"thresholds"`
	Clusters   []Cluster  `json:"clusters"`
	Timetable  Timetable  `json:"timetable"`
	Levers     []Lever    `json:"levers"`
	Inventory  Inventory  `json:"inventory"`
}

// Window says which runs the digest covers.
type Window struct {
	Runs   int    `json:"runs"`
	Since  string `json:"since,omitempty"`
	Until  string `json:"until,omitempty"`
	Change string `json:"change,omitempty"`
	Limit  int    `json:"limit,omitempty"`
}

// Coverage says what the selected runs actually held. A run with no timing
// still counts in Runs and in no sum.
type Coverage struct {
	Runs               int      `json:"runs"`
	RunsWithFindings   int      `json:"runs_with_findings"`
	RunsWithVerifyLogs int      `json:"runs_with_verify_logs"`
	RunsWithTaskTiming int      `json:"runs_with_task_timing"`
	ReviewFiles        int      `json:"review_files"`
	Findings           int      `json:"findings"`
	Unreadable         int      `json:"unreadable"`
	UnreadableFiles    []string `json:"unreadable_files,omitempty"`
}

// Thresholds are the numbers every rule in the digest used.
type Thresholds struct {
	MinCount      int     `json:"min_count"`
	MinRuns       int     `json:"min_runs"`
	SameCategory  float64 `json:"same_category_jaccard"`
	CrossCategory float64 `json:"cross_category_jaccard"`
	ClusterLimit  int     `json:"cluster_limit"`
	QuoteLimit    int     `json:"quote_limit"`

	DeferCheckShare       float64 `json:"defer_check_share"`
	DeferCheckMinGates    int     `json:"defer_check_min_gates"`
	DeferCheckMaxFailRate float64 `json:"defer_check_max_fail_rate"`

	CoarserReviewFirstRound float64 `json:"coarser_review_first_round_rate"`
	CoarserReviewMinReviews int     `json:"coarser_review_min_reviews"`

	LensGuidanceShortBytes int `json:"lens_guidance_short_bytes"`
}

// Build reads the store's runs and returns the digest. It never fails on a
// single unreadable verdict; that file is counted in coverage instead.
func Build(store *orchestrate.Store, opts Options) (Digest, error) {
	now := opts.Now
	if now.IsZero() {
		now = time.Now()
	}
	now = now.UTC()
	if opts.Since < 0 {
		return Digest{}, errors.New("analyze: since must not be negative")
	}
	if opts.Limit < 0 {
		return Digest{}, errors.New("analyze: runs limit must not be negative")
	}
	if opts.MinCount < 0 {
		return Digest{}, errors.New("analyze: min-count must not be negative")
	}
	if opts.MinRuns < 0 {
		return Digest{}, errors.New("analyze: min-runs must not be negative")
	}

	thresholds := Thresholds{
		MinCount:      opts.MinCount,
		MinRuns:       opts.MinRuns,
		SameCategory:  sameCategoryJaccard,
		CrossCategory: crossCategoryJaccard,
		ClusterLimit:  defaultClusterLimit,
		QuoteLimit:    quoteLimit,

		DeferCheckShare:       deferCheckShare,
		DeferCheckMinGates:    deferCheckMinGates,
		DeferCheckMaxFailRate: deferCheckMaxFailRate,

		CoarserReviewFirstRound: coarserReviewFirstRoundRate,
		CoarserReviewMinReviews: coarserReviewMinReviews,

		LensGuidanceShortBytes: lensGuidanceShortBytes,
	}
	if thresholds.MinCount <= 0 {
		thresholds.MinCount = defaultMinCount
	}
	if thresholds.MinRuns <= 0 {
		thresholds.MinRuns = defaultMinRuns
	}

	all, err := store.List()
	if err != nil {
		return Digest{}, err
	}
	runs := selectRuns(all, opts, now)

	digest := Digest{
		Window: Window{
			Runs:   len(runs),
			Change: opts.Change,
			Limit:  opts.Limit,
		},
		Thresholds: thresholds,
	}
	if opts.Since > 0 {
		digest.Window.Since = now.Add(-opts.Since).Format(time.RFC3339)
		digest.Window.Until = now.Format(time.RFC3339)
	}

	coverage := Coverage{Runs: len(runs)}
	var findings []Finding
	scans := make([]runScan, 0, len(runs))
	for _, run := range runs {
		scan, err := scanRun(store, run)
		if err != nil {
			return Digest{}, err
		}
		scans = append(scans, scan)
		findings = append(findings, scan.findings...)
		if len(scan.findings) > 0 {
			coverage.RunsWithFindings++
		}
		if scan.hasVerifyLog {
			coverage.RunsWithVerifyLogs++
		}
		if scan.hasTaskTiming {
			coverage.RunsWithTaskTiming++
		}
		coverage.ReviewFiles += scan.reviewFiles
		coverage.UnreadableFiles = append(coverage.UnreadableFiles, scan.unreadable...)
	}
	sort.Strings(coverage.UnreadableFiles)
	coverage.Findings = len(findings)
	coverage.Unreadable = len(coverage.UnreadableFiles)
	digest.Coverage = coverage

	clusters := buildClusters(findings, thresholds, opts.Full)
	if len(clusters) > thresholds.ClusterLimit {
		clusters = clusters[:thresholds.ClusterLimit]
	}
	if clusters == nil {
		clusters = []Cluster{}
	}
	digest.Clusters = clusters
	digest.Timetable = buildTimetable(runs, scans)
	digest.Levers = buildLevers(scans, clusters, digest.Timetable.samples, thresholds, opts.Config)
	digest.Inventory = buildInventory(projectDir(store, opts.ProjectDir), opts.Config)
	return digest, nil
}

// projectDir returns the folder that holds config, guard files, and lens
// guidance. A caller can name it; otherwise it is the parent of the store's
// .good-vibes folder.
func projectDir(store *orchestrate.Store, explicit string) string {
	if explicit != "" {
		return explicit
	}
	return filepath.Dir(filepath.Dir(store.Root))
}

// selectRuns applies the change, since, and newest-N filters in that order.
func selectRuns(runs []*orchestrate.Run, opts Options, now time.Time) []*orchestrate.Run {
	since := time.Time{}
	if opts.Since > 0 {
		since = now.Add(-opts.Since)
	}
	selected := make([]*orchestrate.Run, 0, len(runs))
	for _, run := range runs {
		if opts.Change != "" && run.Slug != opts.Change {
			continue
		}
		if !since.IsZero() {
			started, err := time.Parse(time.RFC3339, run.Started)
			if err == nil && started.Before(since) {
				continue
			}
		}
		selected = append(selected, run)
	}
	if opts.Limit > 0 && len(selected) > opts.Limit {
		selected = selected[len(selected)-opts.Limit:]
	}
	return selected
}

// runScan is what one run folder contributes.
type runScan struct {
	findings      []Finding
	reviews       []reviewRecord
	checks        []checkRecord
	reviewFiles   int
	unreadable    []string
	hasVerifyLog  bool
	hasTaskTiming bool
}

// scanRun reads one run folder's review files and timing markers.
func scanRun(store *orchestrate.Store, run *orchestrate.Run) (runScan, error) {
	dir := store.Dir(run.ID)
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return runScan{}, nil
		}
		return runScan{}, fmt.Errorf("read run %s: %w", run.ID, err)
	}

	taskPhase, times := runTimeline(run)
	scan := runScan{}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if isVerifyLog(name) {
			scan.hasVerifyLog = true
			path := filepath.Join(dir, name)
			checks, err := readVerifyLog(path)
			if err != nil {
				scan.unreadable = append(scan.unreadable, run.ID+"/"+name)
				continue
			}
			for i := range checks {
				checks[i].run = run.ID
			}
			scan.checks = append(scan.checks, checks...)
			continue
		}
		meta, ok := parseReviewName(name)
		if !ok {
			continue
		}
		meta.name = name
		meta.phase = meta.phaseForTask(taskPhase)
		scan.reviewFiles++
		path := filepath.Join(dir, name)
		file := run.ID + "/" + name
		content, err := os.ReadFile(path) //nolint:gosec // path is inside the run folder
		if err != nil {
			scan.unreadable = append(scan.unreadable, file)
			scan.reviews = append(scan.reviews, reviewRecord{
				run: run.ID, file: file, scope: meta.scope, phase: meta.phase, task: meta.task,
				round: meta.round, unreadable: true,
			})
			continue
		}
		verdict, err := orchestrate.ParseVerdict(path, meta.reviewerName())
		if err != nil {
			scan.unreadable = append(scan.unreadable, file)
			scan.reviews = append(scan.reviews, reviewRecord{
				run: run.ID, file: file, scope: meta.scope, phase: meta.phase, task: meta.task,
				round: meta.round, unreadable: true,
			})
			continue
		}
		scan.reviews = append(scan.reviews, reviewRecord{
			run:      run.ID,
			file:     file,
			scope:    meta.scope,
			phase:    meta.phase,
			task:     meta.task,
			round:    meta.round,
			approved: verdict.Approved,
			findings: len(verdict.Issues),
		})
		labels := legacyLabels(content)
		at := times.timeFor(meta)
		for _, issue := range verdict.Issues {
			scan.findings = append(scan.findings, parseFinding(issue, labels[issue], meta, run, verdict.Reviewer, at))
		}
	}
	scan.hasTaskTiming = hasTiming(run)
	return scan, nil
}

// isVerifyLog reports a gate's verify log.
func isVerifyLog(name string) bool {
	return strings.HasPrefix(name, "verify-") && strings.HasSuffix(name, ".log")
}

// hasTiming reports whether a run saved any checkpoint time.
func hasTiming(run *orchestrate.Run) bool {
	for _, checkpoint := range run.Checkpoints {
		if checkpoint.At != "" {
			return true
		}
	}
	return false
}

// runTimeline maps global task numbers to phases and the work units to the
// checkpoint time that best describes them.
func runTimeline(run *orchestrate.Run) (map[int]int, timeline) {
	taskPhase := make(map[int]int, len(run.Checkpoints))
	times := timeline{
		started: run.Started,
		updated: run.Updated,
		tasks:   make(map[int]string, len(run.Checkpoints)),
		phases:  make(map[int]string, len(run.Checkpoints)),
	}
	for _, checkpoint := range run.Checkpoints {
		if checkpoint.Task > 0 {
			taskPhase[checkpoint.Task] = checkpoint.Phase
			times.tasks[checkpoint.Task] = checkpoint.At
		}
		if checkpoint.Phase > 0 {
			times.phases[checkpoint.Phase] = checkpoint.At
		}
		if checkpoint.Final {
			times.final = checkpoint.At
		}
		times.last = checkpoint.At
	}
	return taskPhase, times
}

// timeline is the checkpoint time for each work unit in one run.
type timeline struct {
	started string
	updated string
	tasks   map[int]string
	phases  map[int]string
	final   string
	last    string
}

// timeFor returns the closest checkpoint time for a review's scope.
func (t timeline) timeFor(meta reviewMeta) string {
	switch meta.scope {
	case scopeTask:
		if at := t.tasks[meta.task]; at != "" {
			return at
		}
	case scopePhase, scopeHandoff:
		if at := t.phases[meta.phase]; at != "" {
			return at
		}
	case scopeFinal:
		if t.final != "" {
			return t.final
		}
		if t.last != "" {
			return t.last
		}
	}
	if t.started != "" {
		return t.started
	}
	return t.updated
}

// ParseSince reads --since. Go durations work as written; a day or week suffix
// is also accepted, so "30d" and "2w" mean what a person expects.
func ParseSince(value string) (time.Duration, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, nil
	}
	if duration, err := time.ParseDuration(value); err == nil {
		if duration < 0 {
			return 0, fmt.Errorf("invalid --since %q: must not be negative", value)
		}
		return duration, nil
	}
	match := sincePattern.FindStringSubmatch(value)
	if match == nil {
		return 0, fmt.Errorf("invalid --since %q: use a duration like 30d or 12h", value)
	}
	amount, err := strconv.ParseFloat(match[1], 64)
	if err != nil {
		return 0, fmt.Errorf("invalid --since %q: %w", value, err)
	}
	unit := time.Hour * 24
	if strings.EqualFold(match[2], "w") {
		unit *= 7
	}
	return time.Duration(amount * float64(unit)), nil
}

var sincePattern = regexp.MustCompile(`^(\d+(?:\.\d+)?)([dDwW])$`)
