package analyze

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/gate"
)

// leverThresholds mirrors the digest's defaults.
func leverThresholds() Thresholds {
	return Thresholds{
		MinCount:      defaultMinCount,
		MinRuns:       defaultMinRuns,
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
}

// findLever looks up one lever by its citable ID.
func findLever(t *testing.T, levers []Lever, id string) Lever {
	t.Helper()
	for _, lever := range levers {
		if lever.ID == id {
			return lever
		}
	}
	t.Fatalf("lever %q not found in %v", id, leverIDs(levers))
	return Lever{}
}

func leverIDs(levers []Lever) []string {
	ids := make([]string, 0, len(levers))
	for _, lever := range levers {
		ids = append(ids, lever.ID)
	}
	return ids
}

func TestDeferCheckFires(t *testing.T) {
	t.Parallel()

	cfg := config.Config{}
	cfg.Implement.Verify.Checks = []config.CheckConfig{{Name: "test", Run: "go test ./..."}}
	cfg.Implement.Final.Verify.Checks = []config.CheckConfig{{Name: "test", Run: "go test ./..."}}

	checks := make([]checkRecord, 0, 21)
	for task := 1; task <= 20; task++ {
		checks = append(checks, checkRecord{
			run: "run-1", name: "test", scope: scopeTask, phase: 1, task: task,
			status: gate.Passed, duration: 10 * time.Second,
		})
	}
	checks = append(checks, checkRecord{
		run: "run-1", name: "test", scope: scopeFinal,
		status: gate.Failed, duration: 3 * time.Second,
	})

	levers := buildLevers([]runScan{{checks: checks}}, nil, nil, leverThresholds(), cfg)
	lever := findLever(t, levers, "defer-check:test")
	require.True(t, lever.Fires, lever.Summary)
	assert.Equal(t, 20, lever.DeferCheck.Gates)
	assert.False(t, lever.DeferCheck.PhaseGate, "no phase gate ran")
	assert.True(t, lever.DeferCheck.FinalGate, "the final gate runs the same command")
	assert.Equal(t, 1, lever.DeferCheck.FinalFailures, "a failure reached the final gate")
	assert.Empty(t, lever.DeferCheck.Catches, "every per-turn gate passed")
}

func TestDeferCheckStaysQuiet(t *testing.T) {
	t.Parallel()

	cfg := config.Config{}
	cfg.Implement.Verify.Checks = []config.CheckConfig{
		{Name: "test", Run: "go test ./..."},
		{Name: "lint", Run: "golangci-lint run ./..."},
	}

	build := func(checks []checkRecord) Lever {
		t.Helper()
		levers := buildLevers([]runScan{{checks: checks}}, nil, nil, leverThresholds(), cfg)
		return findLever(t, levers, "defer-check:test")
	}

	t.Run("one gate below the minimum", func(t *testing.T) {
		t.Parallel()
		var checks []checkRecord
		for task := 1; task <= deferCheckMinGates-1; task++ {
			checks = append(checks, checkRecord{
				name: "test", scope: scopeTask, phase: 1, task: task,
				status: gate.Passed, duration: 10 * time.Second,
			})
		}
		lever := build(checks)
		assert.Equal(t, leverInsufficient, lever.Status)
		assert.False(t, lever.Fires)
	})

	t.Run("share below the line", func(t *testing.T) {
		t.Parallel()
		var checks []checkRecord
		for task := 1; task <= 20; task++ {
			checks = append(checks, checkRecord{
				name: "test", scope: scopeTask, phase: 1, task: task,
				status: gate.Passed, duration: 1 * time.Second,
			})
		}
		checks = append(checks, checkRecord{
			name: "lint", scope: scopeTask, phase: 1, task: 1,
			status: gate.Passed, duration: 100 * time.Second,
		})
		lever := build(checks)
		assert.Equal(t, leverBelow, lever.Status)
		assert.Contains(t, lever.Summary, "verify time")
	})

	t.Run("fails too often", func(t *testing.T) {
		t.Parallel()
		var checks []checkRecord
		for task := 1; task <= 20; task++ {
			status := gate.Passed
			if task%10 == 0 {
				status = gate.Failed
			}
			checks = append(checks, checkRecord{
				name: "test", scope: scopeTask, phase: 1, task: task,
				status: status, duration: 10 * time.Second,
			})
		}
		lever := build(checks)
		assert.Equal(t, leverBelow, lever.Status)
		assert.Len(t, lever.DeferCheck.Catches, 2)
		assert.Contains(t, lever.Summary, "at most")
	})
}

func TestOrderChecksFires(t *testing.T) {
	t.Parallel()

	cfg := config.Config{}
	cfg.Implement.Verify.Parallel = false
	cfg.Implement.Verify.Checks = []config.CheckConfig{
		{Name: "slow", Run: "go test ./..."},
		{Name: "fast", Run: "go vet ./..."},
	}
	var checks []checkRecord
	for task := 1; task <= 10; task++ {
		checks = append(checks, checkRecord{
			name: "slow", scope: scopeTask, phase: 1, task: task,
			status: gate.Passed, duration: 10 * time.Second,
		})
		status := gate.Passed
		if task <= 2 {
			status = gate.Failed
		}
		checks = append(checks, checkRecord{
			name: "fast", scope: scopeTask, phase: 1, task: task,
			status: status, duration: 1 * time.Second,
		})
	}

	levers := buildLevers([]runScan{{checks: checks}}, nil, nil, leverThresholds(), cfg)
	lever := findLever(t, levers, "order-checks")
	require.True(t, lever.Fires, lever.Summary)
	assert.Equal(t, []string{"slow", "fast"}, lever.OrderChecks.ConfigOrder)
	assert.Equal(t, []string{"fast", "slow"}, lever.OrderChecks.SuggestedOrder)

	cfg.Implement.Verify.Parallel = true
	parallel := findLever(t, buildLevers([]runScan{{checks: checks}}, nil, nil, leverThresholds(), cfg), "order-checks")
	assert.Equal(t, leverNotApplicable, parallel.Status)

	cfg.Implement.Verify.Parallel = false
	cfg.Implement.Verify.Checks = []config.CheckConfig{
		{Name: "fast", Run: "go vet ./..."},
		{Name: "slow", Run: "go test ./..."},
	}
	ordered := findLever(t, buildLevers([]runScan{{checks: checks}}, nil, nil, leverThresholds(), cfg), "order-checks")
	assert.Equal(t, leverBelow, ordered.Status)
}

func TestCoarserReviewCadenceFires(t *testing.T) {
	t.Parallel()

	reviews := make([]reviewRecord, 0, 15)
	for i := range 14 {
		reviews = append(reviews, reviewRecord{
			run: "run-1", scope: scopeTask, phase: 1, task: i + 1, round: 1, approved: true,
		})
	}
	reviews = append(reviews, reviewRecord{
		run: "run-1", scope: scopeTask, phase: 1, task: 15, round: 1, approved: false, findings: 1,
	})

	rejected := testFinding("Handler ignores a write error.", "run-1", scopeTask, 15)
	later := testFinding("Handler ignores a write error on another path.", "run-1", scopePhase, 0)
	findings := []Finding{rejected, later}

	lever := findLever(t, buildLevers(
		[]runScan{{reviews: reviews, findings: findings}}, nil, nil, leverThresholds(), config.Config{},
	), "coarser-review-cadence")
	require.True(t, lever.Fires, lever.Summary)
	assert.Equal(t, 15, lever.CoarserReview.Reviews)
	assert.Equal(t, 14, lever.CoarserReview.FirstRoundApproved)
	assert.Equal(t, 1, lever.CoarserReview.LaterRepeats)
	require.Len(t, lever.CoarserReview.Rejections, 1)
	assert.Contains(t, lever.CoarserReview.Rejections[0].Findings[0], "write error")
}

func TestCoarserReviewCadenceStaysQuiet(t *testing.T) {
	t.Parallel()

	insufficient := make([]reviewRecord, 0, 14)
	for i := range 14 {
		insufficient = append(insufficient, reviewRecord{
			run: "run-1", scope: scopeTask, phase: 1, task: i + 1, round: 1, approved: true,
		})
	}
	lever := findLever(t, buildLevers(
		[]runScan{{reviews: insufficient}}, nil, nil, leverThresholds(), config.Config{},
	), "coarser-review-cadence")
	assert.Equal(t, leverInsufficient, lever.Status)

	rejecting := make([]reviewRecord, 0, 15)
	for i := range 13 {
		rejecting = append(rejecting, reviewRecord{
			run: "run-1", scope: scopeTask, phase: 1, task: i + 1, round: 1, approved: true,
		})
	}
	for i := 13; i < 15; i++ {
		rejecting = append(rejecting, reviewRecord{
			run: "run-1", scope: scopeTask, phase: 1, task: i + 1, round: 1, approved: false,
		})
	}
	lever = findLever(t, buildLevers(
		[]runScan{{reviews: rejecting}}, nil, nil, leverThresholds(), config.Config{},
	), "coarser-review-cadence")
	assert.Equal(t, leverBelow, lever.Status)
	assert.Contains(t, lever.Summary, "90% needed")
}

func TestGuardClusterFires(t *testing.T) {
	t.Parallel()

	first := testFinding("Handler ignores a write error.", "run-1", scopeTask, 1)
	second := testFinding("Handler ignores a write error.", "run-2", scopeTask, 2)
	cluster := Cluster{
		ID:        "cluster-01",
		Name:      "handler ignore",
		Recurring: true,
		Count:     2,
		Runs:      2,
		members:   []Finding{first, second},
	}
	samples := []timingSample{
		{run: "run-1", scope: scopeTask, phase: 1, task: 1, wall: 10 * time.Minute, rounds: 2},
		{run: "run-2", scope: scopeTask, phase: 1, task: 2, wall: 10 * time.Minute, rounds: 2},
	}

	levers := buildLevers(nil, []Cluster{cluster}, samples, leverThresholds(), config.Config{})
	lever := findLever(t, levers, "guard-cluster:cluster-01")
	require.True(t, lever.Fires, lever.Summary)
	assert.Equal(t, 2, lever.GuardCluster.Tasks)
	assert.Equal(t, 2, lever.GuardCluster.TimedTasks)
	assert.Equal(t, (10 * time.Minute).Milliseconds(), lever.GuardCluster.EstimateMS,
		"half of each two-round task's wall time")
}

func TestGuardClusterStaysQuiet(t *testing.T) {
	t.Parallel()

	below := findLever(t, buildLevers(nil, []Cluster{{ID: "cluster-01"}}, nil, leverThresholds(), config.Config{}),
		"guard-cluster")
	assert.Equal(t, leverBelow, below.Status)
	assert.Contains(t, below.Summary, "no cluster reaches")

	empty := findLever(t, buildLevers(nil, nil, nil, leverThresholds(), config.Config{}), "guard-cluster")
	assert.Equal(t, leverInsufficient, empty.Status)
}

// testFinding builds a finding with the normalized tokens clustering uses.
func testFinding(rule, run, scope string, task int) Finding {
	finding := Finding{
		Run:      run,
		Scope:    scope,
		Phase:    1,
		Task:     task,
		Round:    1,
		Category: "Correctness",
		Rule:     rule,
	}
	finding.tokens = normalizeRule(rule)
	return finding
}
