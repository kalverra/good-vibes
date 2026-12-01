package orchestrate

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kalverra/good-vibes/internal/change"
)

// warningCandidate builds one catalog entry for the warning tests.
func warningCandidate(role Role, family string, iq float64, tier string) PairCandidate {
	return PairCandidate{Role: role, Family: family, IQ: iq, Tier: tier}
}

func TestPairWarnings(t *testing.T) {
	t.Parallel()

	worker := Role{Harness: "test", Model: "worker"}
	reviewer := Role{Harness: "test", Model: "reviewer"}
	cleanCandidates := []PairCandidate{
		warningCandidate(worker, "alpha", 61, ""),
		warningCandidate(reviewer, "beta", 70, ""),
	}
	topRole := Role{Harness: "test", Tier: "top"}
	midRole := Role{Harness: "test", Tier: "mid"}
	tierCandidates := []PairCandidate{
		warningCandidate(Role{Harness: "test", Model: "opus"}, "alpha", 0, "top"),
		warningCandidate(Role{Harness: "test", Model: "sonnet"}, "beta", 0, "mid"),
	}

	tests := []struct {
		name    string
		machine Machine
		pair    Pair
		risk    string
		want    []string
	}{
		{
			name: "clean pair",
			machine: fakeMachine{
				harnesses: map[string]PairHarness{
					"test": {Installed: true, Models: []string{"worker", "reviewer"}},
				},
				candidates: cleanCandidates,
			},
			pair: Pair{Worker: worker, Reviewers: []Role{reviewer}},
			risk: string(change.LevelHigh),
		},
		{
			name: "reviewer scores below the worker",
			machine: fakeMachine{
				candidates: []PairCandidate{
					warningCandidate(worker, "alpha", 61, ""),
					warningCandidate(reviewer, "beta", 52, ""),
				},
			},
			pair: Pair{Worker: worker, Reviewers: []Role{reviewer}},
			want: []string{
				"reviewer scores below the worker (IQ 52 < 61); it may miss the worker's mistakes",
			},
		},
		{
			name:    "reviewer tier is below the worker tier",
			machine: fakeMachine{candidates: tierCandidates},
			pair:    Pair{Worker: topRole, Reviewers: []Role{midRole}},
			want:    []string{"reviewer tier (mid) is below the worker tier (top)"},
		},
		{
			name: "worker reviews its own work",
			machine: fakeMachine{
				candidates: []PairCandidate{
					warningCandidate(worker, "alpha", 61, ""),
				},
			},
			pair: Pair{Worker: worker, Reviewers: []Role{worker}},
			want: []string{"the worker reviews its own work; it shares the same blind spots"},
		},
		{
			name: "same family different model",
			machine: fakeMachine{
				candidates: []PairCandidate{
					warningCandidate(worker, "alpha", 61, ""),
					warningCandidate(reviewer, "alpha", 61, ""),
				},
			},
			pair: Pair{Worker: worker, Reviewers: []Role{reviewer}},
			want: []string{"worker and reviewer are both alpha; a different family catches more"},
		},
		{
			name:    "high risk without a reviewer",
			machine: fakeMachine{},
			pair:    Pair{Worker: worker},
			risk:    string(change.LevelHigh),
			want:    []string{"high-risk change with no reviewer; only verify checks it"},
		},
		{
			name: "harness is not installed",
			machine: fakeMachine{
				harnesses: map[string]PairHarness{
					"test": {Installed: false},
				},
			},
			pair: Pair{Worker: worker, Reviewers: []Role{reviewer}},
			want: []string{"test is not installed"},
		},
		{
			name: "model is missing from the harness list",
			machine: fakeMachine{
				harnesses: map[string]PairHarness{
					"test": {Installed: true, Models: []string{"known"}},
				},
			},
			pair: Pair{Worker: Role{Harness: "test", Model: "typo"}},
			want: []string{"typo is not in test's model list"},
		},
		{
			name:    "an unprobed harness stays quiet",
			machine: fakeMachine{},
			pair:    Pair{Worker: worker},
		},
		{
			name: "one missing harness reads once for two reviewers",
			machine: fakeMachine{
				harnesses: map[string]PairHarness{
					"test": {Installed: false},
				},
			},
			pair: Pair{Worker: worker, Reviewers: []Role{reviewer, {Harness: "test", Model: "third"}}},
			want: []string{"test is not installed"},
		},
		{
			name:    "nil machine keeps the high-risk rule",
			machine: nil,
			pair:    Pair{Worker: worker},
			risk:    string(change.LevelHigh),
			want:    []string{"high-risk change with no reviewer; only verify checks it"},
		},
		{
			name:    "nil machine has no harness facts",
			machine: nil,
			pair:    Pair{Worker: worker, Reviewers: []Role{reviewer}},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			var got []string
			for _, warning := range PairWarnings(test.machine, test.pair, test.risk) {
				got = append(got, warning.Text)
			}
			assert.Equal(t, test.want, got)
		})
	}
}

func TestPairWarningsIgnoresAnEmptyPair(t *testing.T) {
	t.Parallel()
	assert.Empty(t, PairWarnings(nil, Pair{}, string(change.LevelHigh)))
}
