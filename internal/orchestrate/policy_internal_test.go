package orchestrate

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kalverra/good-vibes/internal/config"
)

// TestSplitFindings pins the one late-round rule task, phase, and final reviews
// share: through the cutoff every finding blocks, and past it only a late
// category or an uncategorized finding does.
func TestSplitFindings(t *testing.T) {
	t.Parallel()
	findings := []GateFinding{
		{Category: "Correctness", Text: "[Correctness] guard it"},
		{Category: "Tests", Text: "[Tests] add a case"},
		{Category: "docs", Text: "[docs] cover it"},
		{Text: "no category tag"},
	}
	tests := []struct {
		name          string
		round         int
		blockingAfter int
		late          []string
		wantBlocking  []string
		wantDeferred  []string
	}{
		{
			name:          "through the cutoff everything blocks",
			round:         2,
			blockingAfter: 2,
			late:          []string{"Correctness"},
			wantBlocking: []string{
				"[Correctness] guard it",
				"[Tests] add a case",
				"[docs] cover it",
				"no category tag",
			},
			wantDeferred: []string{},
		},
		{
			name:          "past the cutoff only late categories and an uncategorized finding block",
			round:         3,
			blockingAfter: 2,
			late:          []string{"Correctness", "Docs"},
			wantBlocking: []string{
				"[Correctness] guard it",
				"[docs] cover it",
				"no category tag",
			},
			wantDeferred: []string{"[Tests] add a case"},
		},
		{
			name:          "past the cutoff with no late categories defers every categorized finding",
			round:         3,
			blockingAfter: 2,
			late:          []string{},
			wantBlocking:  []string{"no category tag"},
			wantDeferred: []string{
				"[Correctness] guard it",
				"[Tests] add a case",
				"[docs] cover it",
			},
		},
		{
			name:          "a zero cutoff narrows from the first round",
			round:         1,
			blockingAfter: 0,
			late:          []string{"Correctness"},
			wantBlocking: []string{
				"[Correctness] guard it",
				"no category tag",
			},
			wantDeferred: []string{
				"[Tests] add a case",
				"[docs] cover it",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			blocking, deferred := splitFindings(findings, tt.round, tt.blockingAfter, tt.late)
			assert.Equal(t, tt.wantBlocking, findingTexts(blocking))
			assert.Equal(t, tt.wantDeferred, findingTexts(deferred))
		})
	}
}

// TestPolicySplitsUseTheirOwnSettings pins that task and phase reviews read the
// run-wide cutoff while the final gate keeps its own.
func TestPolicySplitsUseTheirOwnSettings(t *testing.T) {
	t.Parallel()
	policy := Policy{
		BlockingAfter:      1,
		LateBlocking:       []string{"Tests"},
		FinalBlockingAfter: 3,
		FinalLateBlocking:  []string{"Correctness"},
	}
	findings := []GateFinding{
		{Category: "Tests", Text: "[Tests] review late"},
		{Category: "Correctness", Text: "[Correctness] final late"},
	}

	blocking, deferred := policy.splitReviewFindings(findings, 2)
	assert.Equal(t, []string{"[Tests] review late"}, findingTexts(blocking))
	assert.Equal(t, []string{"[Correctness] final late"}, findingTexts(deferred))

	blocking, deferred = policy.splitFinalFindings(findings, 2)
	assert.Equal(t, findingTexts(findings), findingTexts(blocking), "round 2 is inside the final cutoff")
	assert.Empty(t, deferred)

	blocking, deferred = policy.splitFinalFindings(findings, 4)
	assert.Equal(t, []string{"[Correctness] final late"}, findingTexts(blocking))
	assert.Equal(t, []string{"[Tests] review late"}, findingTexts(deferred))
}

// TestSettingsFromConfigSavesReviewBlocking pins that a new run records the
// task and phase cutoff so a resume keeps it after config changes.
func TestSettingsFromConfigSavesReviewBlocking(t *testing.T) {
	t.Parallel()
	var cfg config.Config
	cfg.Implement.BlockingAfter = 4
	cfg.Implement.LateBlocking = []string{"Tests"}

	settings := settingsFromConfig(cfg)
	if assert.NotNil(t, settings.BlockingAfter) {
		assert.Equal(t, 4, *settings.BlockingAfter)
	}
	assert.Equal(t, []string{"Tests"}, settings.LateBlocking)
}
