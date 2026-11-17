package docs

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/markdown"
)

// stderrPosition recognizes a check's "line N: reason" stderr line, where N is
// a line of the sample the check read on stdin.
var stderrPosition = regexp.MustCompile(`^line (\d+): (.+)$`)

// fenceOccurrence is one doc fence that needs a check. Several occurrences may
// share one job, because identical samples run once.
type fenceOccurrence struct {
	doc      *Doc
	fence    markdown.Fence
	job      int
	severity Severity
}

// fenceJob is one unique sample: a language and the body sent to its check.
type fenceJob struct {
	lang string
	body string
}

// CheckFences sends each fenced code sample in a configured language to that
// language's check command, one sample on stdin. It runs each unique sample
// once, with up to NumCPU at a time, and reports findings in doc order.
//
// A fence inside a generated region is right by construction, a fence with an
// unchecked marker opted out, and an ADR (doc type decision) is history, so all
// three are skipped. A changed doc fails on a bad sample and an untouched one
// warns, like every lint rule. A command that cannot start gives one finding
// for its language, so a missing binary never floods the output. A "line N:
// reason" stderr line points at sample line N; the rest of stderr becomes one
// finding on the opening fence.
func (s Scan) CheckFences(
	ctx context.Context,
	cfg config.DocsConfig,
	opts LintOptions,
) []Finding {
	if len(cfg.Fences) == 0 {
		return nil
	}
	jobs := make([]fenceJob, 0)
	index := make(map[fenceJob]int)
	occurrences := make([]fenceOccurrence, 0)
	for _, doc := range s.Docs {
		if doc.Meta.Type == "decision" {
			continue
		}
		severity := severityFor(doc.Rel, cfg.Lint, opts.Changed)
		if severity == SeverityOff {
			continue
		}
		fences, _ := markdown.Fences(doc.Body)
		for _, fence := range fences {
			if fence.Generated || fence.Marker != nil {
				continue
			}
			if _, ok := cfg.Fences[fence.Lang]; !ok {
				continue
			}
			sample := fenceJob{lang: fence.Lang, body: fence.Body}
			job, ok := index[sample]
			if !ok {
				job = len(jobs)
				index[sample] = job
				jobs = append(jobs, sample)
			}
			occurrences = append(occurrences, fenceOccurrence{
				doc:      doc,
				fence:    fence,
				job:      job,
				severity: severity,
			})
		}
	}
	if len(occurrences) == 0 {
		return nil
	}
	errs := runFenceJobs(ctx, s.ProjectDir, cfg.Fences, jobs)
	findings := make([]Finding, 0)
	blocked := make(map[string]error)
	for i, err := range errs {
		if !commandNeverStarted(err) {
			continue
		}
		if _, ok := blocked[jobs[i].lang]; !ok {
			blocked[jobs[i].lang] = err
		}
	}
	for _, lang := range sortedLangs(blocked) {
		findings = append(findings, Finding{
			Path:     filepath.Join(s.ProjectDir, config.ProjectFile),
			Rule:     "fences-" + lang,
			Severity: SeverityError,
			Message:  fmt.Sprintf("fence check %q: command failed: %v", lang, blocked[lang]),
		})
	}
	for _, occurrence := range occurrences {
		if blocked[occurrence.fence.Lang] != nil {
			continue
		}
		err := errs[occurrence.job]
		if err == nil {
			continue
		}
		findings = append(findings, fenceFindings(occurrence, err)...)
	}
	return findings
}

// runFenceJobs runs each job on a pool of at most NumCPU workers and returns
// its error by job index.
func runFenceJobs(
	ctx context.Context,
	dir string,
	checks map[string]config.FenceCheck,
	jobs []fenceJob,
) []error {
	errs := make([]error, len(jobs))
	work := make(chan int)
	var group sync.WaitGroup
	workers := min(runtime.NumCPU(), len(jobs))
	for range workers {
		group.Go(func() {
			for i := range work {
				job := jobs[i]
				check := checks[job.lang]
				_, errs[i] = RunArgvInput(ctx, dir, check.Check, job.body, check.TimeoutDuration())
			}
		})
	}
	for i := range jobs {
		work <- i
	}
	close(work)
	group.Wait()
	return errs
}

// commandNeverStarted reports whether the error is a command that never ran,
// such as a missing binary.
func commandNeverStarted(err error) bool {
	var argvErr *ArgvError
	return errors.As(err, &argvErr) && !argvErr.Started
}

// fenceFindings turns one failed sample into findings. Each stderr line that
// names a sample line points at its file line; a failure with no such line gets
// one finding on the opening fence.
func fenceFindings(occurrence fenceOccurrence, err error) []Finding {
	var argvErr *ArgvError
	if !errors.As(err, &argvErr) {
		return []Finding{fenceFinding(occurrence, occurrence.fence.Line, err.Error())}
	}
	var findings []Finding
	for line := range strings.SplitSeq(argvErr.Stderr, "\n") {
		match := stderrPosition.FindStringSubmatch(strings.TrimSpace(line))
		if match == nil {
			continue
		}
		number, convErr := strconv.Atoi(match[1])
		if convErr != nil {
			continue
		}
		findings = append(findings, fenceFinding(
			occurrence,
			sampleLine(occurrence.fence, number),
			match[2],
		))
	}
	if len(findings) > 0 {
		return findings
	}
	return []Finding{fenceFinding(occurrence, occurrence.fence.Line, argvErr.Error())}
}

// fenceFinding builds one finding at a body line of the doc.
func fenceFinding(occurrence fenceOccurrence, bodyLine int, reason string) Finding {
	return Finding{
		Path:     occurrence.doc.Path,
		Rel:      occurrence.doc.Rel,
		Rule:     "fences-" + occurrence.fence.Lang,
		Severity: occurrence.severity,
		Message:  fmt.Sprintf("line %d: %s", fileLine(occurrence.doc, bodyLine), reason),
	}
}

// sampleLine maps a 1-based sample line to its body line. A line number past
// the sample end clamps to the closing fence, or one line past an unclosed
// sample.
func sampleLine(fence markdown.Fence, number int) int {
	lines := sampleLineCount(fence.Body)
	switch {
	case number < 1:
		number = 1
	case number > lines:
		number = lines + 1
	}
	return fence.Line + number
}

// sampleLineCount counts the lines a sample body holds. A body from an unclosed
// fence keeps the file's final newline, which is not an extra line.
func sampleLineCount(body string) int {
	if body == "" {
		return 0
	}
	return strings.Count(strings.TrimSuffix(body, "\n"), "\n") + 1
}

// sortedLangs returns the keys of a language map in sorted order.
func sortedLangs(langs map[string]error) []string {
	names := make([]string, 0, len(langs))
	for name := range langs {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// lintFenceMarkers reports a good-vibes:unchecked marker that cannot do its
// job: one with no reason, or one with no fence below it. The rule runs without
// a fence check, and whether or not the fence's language is configured, so a
// marker is valid before a project turns a language on.
func lintFenceMarkers(doc *Doc, add func(rule, message string)) {
	fences, stray := markdown.Fences(doc.Body)
	for _, fence := range fences {
		if fence.Marker == nil || fence.Marker.Reason != "" {
			continue
		}
		add("fence-marker", fmt.Sprintf(
			"line %d: good-vibes:unchecked marker has no reason",
			fileLine(doc, fence.Marker.Line),
		))
	}
	for _, marker := range stray {
		add("fence-marker", fmt.Sprintf(
			"line %d: good-vibes:unchecked marker has no fence below it",
			fileLine(doc, marker.Line),
		))
	}
}
