package orchestrate_test

import (
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/harness"
	"github.com/kalverra/good-vibes/internal/orchestrate"
)

// updateRoundTraceGolden rewrites the round trace goldens instead of comparing them.
var updateRoundTraceGolden = flag.Bool("update-round-trace", false, "update round trace golden files")

type traceEvent struct {
	Kind           orchestrate.EventKind `json:"kind"`
	Phase          int                   `json:"phase,omitempty"`
	Task           int                   `json:"task,omitempty"`
	Round          int                   `json:"round,omitempty"`
	Attempt        int                   `json:"attempt,omitempty"`
	VerifyFails    int                   `json:"verify_fails,omitempty"`
	MaxVerifyFails int                   `json:"max_verify_fails,omitempty"`
	Lane           int                   `json:"lane,omitempty"`
}

type traceGateState struct {
	Round   int                 `json:"round"`
	Stage   string              `json:"stage"`
	Budgets orchestrate.Budgets `json:"budgets"`
}

type traceGroupState struct {
	Round       int                 `json:"round"`
	Integrating bool                `json:"integrating,omitempty"`
	Budgets     orchestrate.Budgets `json:"budgets"`
}

type traceState struct {
	Status      orchestrate.Status  `json:"status"`
	Phase       int                 `json:"phase"`
	Task        int                 `json:"task"`
	Round       int                 `json:"round"`
	PhaseReview bool                `json:"phase_review,omitempty"`
	Budgets     orchestrate.Budgets `json:"budgets"`
	Gate        *traceGateState     `json:"gate,omitempty"`
	Group       *traceGroupState    `json:"group,omitempty"`
}

type roundTrace struct {
	Events  []traceEvent `json:"events"`
	Reports []string     `json:"reports"`
	Files   []string     `json:"files"`
	State   traceState   `json:"state"`
}

type traceObserver struct {
	dir     string
	mu      sync.Mutex
	events  []traceEvent
	reports []string
}

var (
	trailingCommitSHA = regexp.MustCompile(` \([0-9a-f]{7,12}\)$`)
	fromCommitSHA     = regexp.MustCompile(` from [0-9a-f]{7,12}$`)
)

func normalizeReportLine(dir, line string) string {
	line = strings.ReplaceAll(line, dir, "<dir>")
	line = trailingCommitSHA.ReplaceAllString(line, " (<sha>)")
	line = fromCommitSHA.ReplaceAllString(line, " from <sha>")
	return line
}

func (o *traceObserver) Observe(event orchestrate.Event) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if event.Kind == orchestrate.EventLog && event.Detail == "gv" {
		o.reports = append(o.reports, normalizeReportLine(o.dir, event.Log))
	}
	o.events = append(o.events, traceEvent{
		Kind:           event.Kind,
		Phase:          event.Phase,
		Task:           event.Task,
		Round:          event.Round,
		Attempt:        event.Attempt,
		VerifyFails:    event.VerifyFails,
		MaxVerifyFails: event.MaxVerifyFails,
		Lane:           event.Lane,
	})
}

// canonicalizeParallelEvents stable-sorts the parallel-group span (from the
// first Lane > 0 event through the last Lane > 0 event and any trailing
// lane-save state events before post-group work) by Lane so concurrent lanes
// produce a deterministic trace while preserving each lane's order and all
// integration/post-group events.
func canonicalizeParallelEvents(events []traceEvent) {
	first, last := -1, -1
	for i, ev := range events {
		if ev.Lane > 0 {
			if first == -1 {
				first = i
			}
			last = i
		}
	}
	if first == -1 {
		return
	}
	for last+1 < len(events) && events[last+1].Kind == orchestrate.EventState && events[last+1].Lane == 0 {
		last++
	}
	sort.SliceStable(events[first:last+1], func(a, b int) bool {
		ea, eb := events[first+a], events[first+b]
		if ea.Lane != eb.Lane {
			return ea.Lane < eb.Lane
		}
		if ea.Lane == 0 && ea.Kind != eb.Kind {
			return ea.Kind < eb.Kind
		}
		return false
	})
}

// canonicalizeParallelReports sorts report lines emitted before the first
// integration/combined-verify line so concurrent lane reports do not race.
func canonicalizeParallelReports(reports []string) {
	split := len(reports)
	for i, line := range reports {
		if strings.HasPrefix(line, "combined verify") || strings.HasPrefix(line, "integration ") {
			split = i
			break
		}
	}
	sort.Strings(reports[:split])
}

func runFolderFiles(t *testing.T, dir, runID string) []string {
	t.Helper()
	runDir := filepath.Join(dir, ".good-vibes", "runs", runID)
	entries, err := os.ReadDir(runDir)
	require.NoError(t, err)
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	sort.Strings(names)
	return names
}

func readTraceState(t *testing.T, dir, runID string) traceState {
	t.Helper()
	statePath := filepath.Join(dir, ".good-vibes", "runs", runID, "state.json")
	raw, err := os.ReadFile(statePath) //nolint:gosec // test fixture path
	require.NoError(t, err)
	var saved orchestrate.Run
	require.NoError(t, json.Unmarshal(raw, &saved))
	out := traceState{
		Status:      saved.Status,
		Phase:       saved.Phase,
		Task:        saved.Task,
		Round:       saved.Round,
		PhaseReview: saved.PhaseReview,
		Budgets:     saved.Budgets,
	}
	if saved.Gate != nil {
		out.Gate = &traceGateState{
			Round:   saved.Gate.Round,
			Stage:   saved.Gate.Stage,
			Budgets: saved.Gate.Budgets,
		}
	}
	if saved.Group != nil {
		out.Group = &traceGroupState{
			Round:       saved.Group.Round,
			Integrating: saved.Group.Integrating,
			Budgets:     saved.Group.Budgets,
		}
	}
	return out
}

const traceParallelTwoDesign = `# Design: Rate limit the API

## Context

Traffic is uneven.

## Approach

Count per key.

## Verification

Integration test with Redis.

## Risks

Limits can be too tight.

## TODO

### Phase 1: One
Parallel: surfaces
- [ ] First task

### Phase 2: Two
Parallel: surfaces
- [ ] Second task
`

func TestRoundTraceGolden(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		parallel bool
		setup    func(t *testing.T) (string, config.Config, *fakeHarness)
	}{
		{
			name: "task_verify_then_review",
			setup: func(t *testing.T) (string, config.Config, *fakeHarness) {
				t.Helper()
				dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
				cfg.Implement.Verify = gateConfig("test -f pass.txt")
				var mu sync.Mutex
				turns := 0
				reviews := 0
				fake := &fakeHarness{}
				fake.onWorker = func(_ *fakeHarness, req harness.Request) error {
					if req.Step.Kind != orchestrate.StepTask {
						return nil
					}
					mu.Lock()
					turns++
					n := turns
					mu.Unlock()
					if n >= 2 {
						return fsx.WriteFile(filepath.Join(req.Dir, "pass.txt"), []byte("ok\n"))
					}
					return nil
				}
				fake.onReviewer = func(_ *fakeHarness, path string) error {
					if !strings.Contains(path, "review-t1-") {
						return nil
					}
					mu.Lock()
					reviews++
					n := reviews
					mu.Unlock()
					if n == 1 {
						return writeVerdict(path, "changes", "- fix the task")
					}
					return nil
				}
				return dir, cfg, fake
			},
		},
		{
			name: "phase_review_then_fix_verify_fail",
			setup: func(t *testing.T) (string, config.Config, *fakeHarness) {
				t.Helper()
				dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
				cfg.Implement.ReviewCadence = "phase"
				cfg.Implement.Verify = gateConfig("test -f phase-ok.txt")
				var mu sync.Mutex
				fixTurns := 0
				phaseReviews := 0
				fake := &fakeHarness{}
				fake.onWorker = func(_ *fakeHarness, req harness.Request) error {
					if req.Step.Kind == orchestrate.StepTask {
						return fsx.WriteFile(filepath.Join(req.Dir, "phase-ok.txt"), []byte("ok\n"))
					}
					if req.Step.Kind == orchestrate.StepPhaseFix {
						mu.Lock()
						fixTurns++
						n := fixTurns
						mu.Unlock()
						if n == 1 {
							return os.Remove(filepath.Join(req.Dir, "phase-ok.txt"))
						}
						return fsx.WriteFile(filepath.Join(req.Dir, "phase-ok.txt"), []byte("fixed\n"))
					}
					return nil
				}
				fake.onReviewer = func(_ *fakeHarness, path string) error {
					if !strings.Contains(path, "review-p1-") {
						return nil
					}
					mu.Lock()
					phaseReviews++
					n := phaseReviews
					mu.Unlock()
					if n == 1 {
						return writeVerdict(path, "changes", "- needs a phase fix")
					}
					return nil
				}
				return dir, cfg, fake
			},
		},
		{
			name:     "parallel_group_verify_fail",
			parallel: true,
			setup: func(t *testing.T) (string, config.Config, *fakeHarness) {
				t.Helper()
				dir, cfg := newRunProjectWithDesign(t, traceParallelTwoDesign)
				cfg.Implement.Teams = 2
				cfg.Implement.ReviewCadence = "change"
				cfg.Implement.Verify = gateConfig(
					`!(test -f lane-p1.txt && test -f lane-p2.txt) || test -f combined-ok.txt`,
				)
				fake := &fakeHarness{skipWorkWrite: true}
				fake.onWorker = func(_ *fakeHarness, req harness.Request) error {
					if req.Step.Kind == orchestrate.StepIntegrate {
						return fsx.WriteFile(filepath.Join(req.Dir, "combined-ok.txt"), []byte("ok\n"))
					}
					return laneWork(req)
				}
				return dir, cfg, fake
			},
		},
		{
			name: "final_gate_verify_fix_review_approve",
			setup: func(t *testing.T) (string, config.Config, *fakeHarness) {
				t.Helper()
				dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
				cfg.Implement.Final.Verify = gateConfig("test -f final-ok.txt")
				cfg.Implement.Final.Reviewers = []string{"fake"}
				var mu sync.Mutex
				finalReviews := 0
				fake := &fakeHarness{}
				fake.onWorker = func(_ *fakeHarness, req harness.Request) error {
					if req.Step.Kind == orchestrate.StepFinalFix {
						return fsx.WriteFile(filepath.Join(req.Dir, "final-ok.txt"), []byte("ok\n"))
					}
					return nil
				}
				fake.onReviewer = func(_ *fakeHarness, path string) error {
					if !strings.Contains(path, "final-review-") {
						return nil
					}
					mu.Lock()
					finalReviews++
					n := finalReviews
					mu.Unlock()
					if n == 1 {
						return writeVerdict(path, "changes", "- fix final issue")
					}
					return nil
				}
				return dir, cfg, fake
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dir, cfg, fake := tc.setup(t)
			obs := &traceObserver{dir: dir}
			run, output, err := startRunWithObserver(t, dir, cfg, fake, obs)
			require.NoError(t, err, output)
			require.Equal(t, orchestrate.Done, run.Status)

			obs.mu.Lock()
			events := append([]traceEvent(nil), obs.events...)
			reports := append([]string(nil), obs.reports...)
			obs.mu.Unlock()

			if tc.parallel {
				canonicalizeParallelEvents(events)
				canonicalizeParallelReports(reports)
			}

			trace := roundTrace{
				Events:  events,
				Reports: reports,
				Files:   runFolderFiles(t, dir, run.ID),
				State:   readTraceState(t, dir, run.ID),
			}
			gotBytes, err := json.MarshalIndent(trace, "", "  ")
			require.NoError(t, err)
			got := string(gotBytes) + "\n"

			path := filepath.Join("testdata", "round_trace", tc.name+".json")
			if *updateRoundTraceGolden {
				require.NoError(t, fsx.WriteFile(path, []byte(got)))
				return
			}
			want, err := os.ReadFile(path) //nolint:gosec // fixed golden path
			require.NoError(t, err)
			assert.Equal(t, string(want), got)
		})
	}
}
