package orchestrate

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/implement"
)

// pairTestConfig is one named pair per source plus a rating map.
func pairTestConfig() config.Config {
	return config.Config{
		DefaultHarness: "claude",
		Implement: config.ImplementConfig{
			Worker:    "claude:mid",
			Pair:      "profile-pair",
			MaxRounds: 2,
			Pairs: map[string]config.PairConfig{
				"flag-pair": {
					Worker:    "claude@flag-worker",
					Reviewers: []string{"codex@flag-reviewer"},
				},
				"profile-pair": {
					Worker:    "claude@profile-worker",
					Reviewers: []string{"codex@profile-reviewer"},
				},
				"rating-pair": {
					Worker:    "claude@rating-worker",
					Reviewers: []string{"codex@rating-reviewer"},
				},
				"broken": {
					Worker: "claude@",
				},
			},
			RatingPairs: map[string]string{
				"high": "rating-pair",
				"low":  "broken",
			},
		},
	}
}

func TestResolvePair(t *testing.T) {
	t.Parallel()

	high := &implement.Brief{Ratings: change.Ratings{Complexity: change.LevelHigh}}

	tests := []struct {
		name          string
		in            PairInput
		wantName      string
		wantWorker    Role
		wantReviewers []Role
		wantSource    string
		wantRating    string
		wantNil       bool
		wantErr       string
	}{
		{
			name: "flag beats profile and rating",
			in: PairInput{
				Flag:   "flag-pair",
				Config: pairTestConfig(),
				Brief:  high,
			},
			wantName:      "flag-pair",
			wantWorker:    Role{Harness: "claude", Model: "flag-worker"},
			wantReviewers: []Role{{Harness: "codex", Model: "flag-reviewer"}},
			wantSource:    PairSourceFlag,
			wantRating:    "high",
		},
		{
			name: "profile beats rating",
			in: PairInput{
				Config: pairTestConfig(),
				Brief:  high,
			},
			wantName:      "profile-pair",
			wantWorker:    Role{Harness: "claude", Model: "profile-worker"},
			wantReviewers: []Role{{Harness: "codex", Model: "profile-reviewer"}},
			wantSource:    PairSourceProfile,
			wantRating:    "high",
		},
		{
			name: "rating maps to a config pair",
			in: PairInput{
				Config: clearPairSetting(pairTestConfig()),
				Brief:  high,
			},
			wantName:      "rating-pair",
			wantWorker:    Role{Harness: "claude", Model: "rating-worker"},
			wantReviewers: []Role{{Harness: "codex", Model: "rating-reviewer"}},
			wantSource:    PairSourceConfig,
			wantRating:    "high",
		},
		{
			name: "no rating and no flag or profile leaves no pair",
			in: PairInput{
				Config: clearPairSetting(pairTestConfig()),
			},
			wantNil: true,
		},
		{
			name: "unrated change leaves no pair",
			in: PairInput{
				Config: clearPairSetting(pairTestConfig()),
				Brief:  &implement.Brief{},
			},
			wantNil: true,
		},
		{
			name: "unknown flag pair names the flag",
			in: PairInput{
				Flag:   "missing",
				Config: pairTestConfig(),
			},
			wantErr: "--pair: implement.pairs.missing is not defined",
		},
		{
			name: "unknown profile pair names the setting",
			in: PairInput{
				Config: withPair(clearPairSetting(pairTestConfig()), "missing"),
			},
			wantErr: "implement.pair: implement.pairs.missing is not defined",
		},
		{
			name: "broken rating pair names the rating",
			in: PairInput{
				Config: clearPairSetting(pairTestConfig()),
				Brief:  &implement.Brief{Ratings: change.Ratings{Complexity: change.LevelLow}},
			},
			wantErr: "implement.rating_pairs.low: implement.pairs.broken.worker",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			got, err := ResolvePair(test.in)
			if test.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), test.wantErr)
				return
			}
			require.NoError(t, err)
			if test.wantNil {
				assert.Nil(t, got)
				return
			}
			require.NotNil(t, got)
			assert.Equal(t, test.wantName, got.Name)
			assert.Equal(t, test.wantWorker, got.Worker)
			assert.Equal(t, test.wantSource, got.Source)
			assert.Equal(t, test.wantRating, got.Rating)
			assert.Equal(t, test.wantReviewers, got.Reviewers)
		})
	}
}

// clearPairSetting removes the profile pair so the rating source can win.
func clearPairSetting(cfg config.Config) config.Config {
	cfg.Implement.Pair = ""
	return cfg
}

// withPair sets a profile pair name.
func withPair(cfg config.Config, name string) config.Config {
	cfg.Implement.Pair = name
	return cfg
}

func TestResolvePairsReadsHistory(t *testing.T) {
	t.Parallel()

	cfg := pairTestConfig()
	cfg.Implement.Pair = ""
	cfg.Implement.RatingPairs = map[string]string{}
	high := &implement.Brief{Ratings: change.Ratings{Complexity: change.LevelHigh}}
	store := NewStore(t.TempDir())

	addPairRun(t, store, "older", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), &PairRecord{
		Name:      "old",
		Worker:    Role{Harness: "claude", Model: "old-worker"},
		Reviewers: []Role{{Harness: "claude", Model: "old-reviewer"}},
		Rating:    "high",
		Source:    PairSourceConfig,
	})
	addPairRun(t, store, "no-pair", time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC), nil)
	addPairRun(t, store, "newest", time.Date(2026, 1, 3, 0, 0, 0, 0, time.UTC), &PairRecord{
		Name:      "new",
		Worker:    Role{Harness: "claude", Model: "new-worker"},
		Reviewers: []Role{{Harness: "claude", Model: "new-reviewer"}},
		Rating:    "high",
		Source:    PairSourceConfig,
	})

	pairs, err := ResolvePairs(PairInput{
		Config:    cfg,
		Brief:     high,
		Store:     store,
		Installed: map[string]bool{"claude": true},
	})
	require.NoError(t, err)
	require.Len(t, pairs, 1)
	assert.Equal(t, "new", pairs[0].Name, "the newest matching run wins")
	assert.Equal(t, PairSourceHistory, pairs[0].Source)

	// A pair whose harness is no longer installed is skipped.
	pairs, err = ResolvePairs(PairInput{
		Config:    cfg,
		Brief:     high,
		Store:     store,
		Installed: map[string]bool{"opencode": true},
	})
	require.NoError(t, err)
	assert.Empty(t, pairs)
}

func TestResolvePairsOrdersHistoryBeforeSuggestions(t *testing.T) {
	t.Parallel()

	cfg := pairTestConfig()
	cfg.Implement.Pair = ""
	cfg.Implement.RatingPairs = map[string]string{}
	high := &implement.Brief{Ratings: change.Ratings{Complexity: change.LevelHigh}}
	store := NewStore(t.TempDir())

	worker := PairCandidate{
		Role:   Role{Harness: "claude", Model: "worker"},
		Family: "alpha",
		IQ:     90,
		Price:  1,
	}
	reviewer := PairCandidate{
		Role:   Role{Harness: "codex", Model: "reviewer"},
		Family: "beta",
		IQ:     90,
		Price:  2,
	}
	addPairRun(t, store, "saved", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), &PairRecord{
		Worker:    worker.Role,
		Reviewers: []Role{reviewer.Role},
		Rating:    "high",
		Source:    PairSourceEdited,
	})

	pairs, err := ResolvePairs(PairInput{
		Config:     cfg,
		Brief:      high,
		Store:      store,
		Installed:  map[string]bool{"claude": true, "codex": true},
		Candidates: []PairCandidate{worker, reviewer},
	})
	require.NoError(t, err)
	require.Len(t, pairs, 1, "the suggestion repeats the saved lineup and collapses")
	assert.Equal(t, PairSourceHistory, pairs[0].Source)
}

func TestResolvePairsSkipsSuggestionsWithNoBrief(t *testing.T) {
	t.Parallel()

	cfg := pairTestConfig()
	cfg.Implement.Pair = ""
	cfg.Implement.RatingPairs = map[string]string{}
	worker := PairCandidate{
		Role:   Role{Harness: "claude", Model: "worker"},
		Family: "alpha",
		IQ:     90,
		Price:  1,
	}
	reviewer := PairCandidate{
		Role:   Role{Harness: "codex", Model: "reviewer"},
		Family: "beta",
		IQ:     90,
		Price:  2,
	}

	pairs, err := ResolvePairs(PairInput{
		Config:     cfg,
		Candidates: []PairCandidate{worker, reviewer},
	})
	require.NoError(t, err)
	assert.Empty(t, pairs, "flags that pin the lineup leave no suggestion")
}

// addPairRun saves one run with an optional pair record. started orders it in
// the store.
func addPairRun(t *testing.T, store *Store, slug string, started time.Time, pair *PairRecord) {
	t.Helper()
	run, err := store.New(slug, "", started)
	require.NoError(t, err)
	run.Started = started.UTC().Format(time.RFC3339)
	run.Pair = pair
	require.NoError(t, store.Save(run))
}
