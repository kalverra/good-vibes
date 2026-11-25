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
		name string
		in   PairWarningInput
		want []string
	}{
		{
			name: "clean pair",
			in: PairWarningInput{
				Pair:       Pair{Worker: worker, Reviewers: []Role{reviewer}},
				Candidates: cleanCandidates,
				Harnesses: map[string]PairHarness{
					"test": {Installed: true, Models: []string{"worker", "reviewer"}},
				},
				Risk: string(change.LevelHigh),
			},
		},
		{
			name: "reviewer scores below the worker",
			in: PairWarningInput{
				Pair: Pair{Worker: worker, Reviewers: []Role{reviewer}},
				Candidates: []PairCandidate{
					warningCandidate(worker, "alpha", 61, ""),
					warningCandidate(reviewer, "beta", 52, ""),
				},
			},
			want: []string{
				"reviewer scores below the worker (IQ 52 < 61); it may miss the worker's mistakes",
			},
		},
		{
			name: "reviewer tier is below the worker tier",
			in: PairWarningInput{
				Pair:       Pair{Worker: topRole, Reviewers: []Role{midRole}},
				Candidates: tierCandidates,
			},
			want: []string{"reviewer tier (mid) is below the worker tier (top)"},
		},
		{
			name: "worker reviews its own work",
			in: PairWarningInput{
				Pair: Pair{Worker: worker, Reviewers: []Role{worker}},
				Candidates: []PairCandidate{
					warningCandidate(worker, "alpha", 61, ""),
				},
			},
			want: []string{"the worker reviews its own work; it shares the same blind spots"},
		},
		{
			name: "same family different model",
			in: PairWarningInput{
				Pair: Pair{Worker: worker, Reviewers: []Role{reviewer}},
				Candidates: []PairCandidate{
					warningCandidate(worker, "alpha", 61, ""),
					warningCandidate(reviewer, "alpha", 61, ""),
				},
			},
			want: []string{"worker and reviewer are both alpha; a different family catches more"},
		},
		{
			name: "high risk without a reviewer",
			in: PairWarningInput{
				Pair: Pair{Worker: worker},
				Risk: string(change.LevelHigh),
			},
			want: []string{"high-risk change with no reviewer; only verify checks it"},
		},
		{
			name: "harness is not installed",
			in: PairWarningInput{
				Pair: Pair{Worker: worker, Reviewers: []Role{reviewer}},
				Harnesses: map[string]PairHarness{
					"test": {Installed: false},
				},
			},
			want: []string{"test is not installed"},
		},
		{
			name: "model is missing from the harness list",
			in: PairWarningInput{
				Pair: Pair{Worker: Role{Harness: "test", Model: "typo"}},
				Harnesses: map[string]PairHarness{
					"test": {Installed: true, Models: []string{"known"}},
				},
			},
			want: []string{"typo is not in test's model list"},
		},
		{
			name: "an unprobed harness stays quiet",
			in: PairWarningInput{
				Pair: Pair{Worker: worker},
			},
		},
		{
			name: "one missing harness reads once for two reviewers",
			in: PairWarningInput{
				Pair: Pair{Worker: worker, Reviewers: []Role{reviewer, {Harness: "test", Model: "third"}}},
				Harnesses: map[string]PairHarness{
					"test": {Installed: false},
				},
			},
			want: []string{"test is not installed"},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			var got []string
			for _, warning := range PairWarnings(test.in) {
				got = append(got, warning.Text)
			}
			assert.Equal(t, test.want, got)
		})
	}
}

func TestPairWarningsIgnoresAnEmptyPair(t *testing.T) {
	t.Parallel()
	assert.Empty(t, PairWarnings(PairWarningInput{Risk: string(change.LevelHigh)}))
}
