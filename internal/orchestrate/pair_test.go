package orchestrate

import (
	"fmt"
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
		Config:  cfg,
		Brief:   high,
		Store:   store,
		Machine: fakeMachine{harnesses: map[string]PairHarness{"claude": {Installed: true}}},
	})
	require.NoError(t, err)
	require.Len(t, pairs, 2)
	assert.Equal(t, "new", pairs[0].Name, "the newest run breaks the tie")
	assert.Equal(t, PairSourceHistory, pairs[0].Source)
	assert.Equal(t, "old", pairs[1].Name)

	// A pair whose harness is no longer installed is skipped.
	pairs, err = ResolvePairs(PairInput{
		Config:  cfg,
		Brief:   high,
		Store:   store,
		Machine: fakeMachine{harnesses: map[string]PairHarness{"claude": {Installed: false}}},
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
		Config: cfg,
		Brief:  high,
		Store:  store,
		Machine: fakeMachine{
			harnesses:  map[string]PairHarness{"claude": {Installed: true}, "codex": {Installed: true}},
			candidates: []PairCandidate{worker, reviewer},
		},
	})
	require.NoError(t, err)
	require.Len(t, pairs, 1, "the suggestion repeats the saved lineup and collapses")
	assert.Equal(t, PairSourceHistory, pairs[0].Source)
}

func TestResolvePairsCollapsesTierAndModelSpellings(t *testing.T) {
	t.Parallel()

	cfg := pairTestConfig()
	cfg.Implement.Pair = "tier-pair"
	cfg.Implement.Pairs["tier-pair"] = config.PairConfig{Worker: "claude:mid"}
	store := NewStore(t.TempDir())
	addPairRun(t, store, "saved", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), &PairRecord{
		Worker: Role{Harness: "claude", Model: "sonnet"},
	})

	pairs, err := ResolvePairs(PairInput{
		Config: cfg,
		Brief:  &implement.Brief{},
		Store:  store,
		Machine: fakeMachine{
			harnesses: map[string]PairHarness{"claude": {Installed: true}},
			models:    map[Role]string{{Harness: "claude", Tier: "mid"}: "sonnet"},
		},
	})
	require.NoError(t, err)
	require.Len(t, pairs, 1, "the config's tier and the used model are one lineup")
	assert.Equal(t, PairSourceProfile, pairs[0].Source)
	assert.Equal(t, Role{Harness: "claude", Tier: "mid"}, pairs[0].Worker)
}

func TestResolvePairsTrimsSuggestionsAfterUsedLineups(t *testing.T) {
	t.Parallel()

	cfg := pairTestConfig()
	cfg.Implement.Pair = ""
	cfg.Implement.RatingPairs = map[string]string{}
	low := &implement.Brief{Ratings: change.Ratings{Complexity: change.LevelLow}}
	cands := []PairCandidate{
		{Role: Role{Harness: "test", Model: "cheap"}, Family: "alpha", IQ: 50, Price: 1},
		{Role: Role{Harness: "test", Model: "strong"}, Family: "beta", IQ: 100, Price: 10},
		{Role: Role{Harness: "test", Model: "best"}, Family: "gamma", IQ: 90, Price: 5},
		{Role: Role{Harness: "test", Model: "cheapest"}, Family: "delta", IQ: 60, Price: 2},
		{Role: Role{Harness: "test", Model: "near"}, Family: "epsilon", IQ: 98, Price: 7},
	}
	harnesses := map[string]PairHarness{"test": {Installed: true}}

	empty := NewStore(t.TempDir())
	pairs, err := ResolvePairs(PairInput{
		Config:  cfg,
		Brief:   low,
		Store:   empty,
		Machine: fakeMachine{harnesses: harnesses, candidates: cands},
	})
	require.NoError(t, err)
	require.Len(t, pairs, suggestLimit, "no used lineup leaves all three suggestions")
	for _, pair := range pairs {
		assert.Equal(t, PairSourceSuggested, pair.Source)
	}

	store := NewStore(t.TempDir())
	addRunState(t, store, "used", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), Run{
		Roster: []PhaseLineup{{
			Phase:     1,
			Worker:    Role{Harness: "test", Model: "used-worker"},
			Reviewers: []Role{{Harness: "test", Model: "used-reviewer"}},
		}},
	})
	pairs, err = ResolvePairs(PairInput{
		Config:  cfg,
		Brief:   low,
		Store:   store,
		Machine: fakeMachine{harnesses: harnesses, candidates: cands},
	})
	require.NoError(t, err)
	require.Len(t, pairs, 1+suggestTail, "a used lineup leaves only the suggestion tail")
	assert.Equal(t, PairSourceHistory, pairs[0].Source)
	for _, pair := range pairs[1:] {
		assert.Equal(t, PairSourceSuggested, pair.Source)
	}
}

func TestResolvePairsSkipsSuggestionsWithNoBrief(t *testing.T) {
	t.Parallel()

	cfg := pairTestConfig()
	cfg.Implement.Pair = ""
	cfg.Implement.RatingPairs = map[string]string{}
	store := NewStore(t.TempDir())
	addRunState(t, store, "saved", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), Run{
		Roster: []PhaseLineup{{
			Phase:     1,
			Worker:    Role{Harness: "claude", Model: "worker"},
			Reviewers: []Role{{Harness: "codex", Model: "reviewer"}},
		}},
	})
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
		Config:  cfg,
		Store:   store,
		Machine: fakeMachine{candidates: []PairCandidate{worker, reviewer}},
	})
	require.NoError(t, err)
	assert.Empty(t, pairs, "flags that pin the lineup leave no history or suggestion")
}

func TestUsedPairsDerivesOldRunShapes(t *testing.T) {
	t.Parallel()

	started := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	worker := Role{Harness: "claude", Model: "worker"}
	reviewer := Role{Harness: "codex", Model: "reviewer"}
	tests := []struct {
		name     string
		run      Run
		want     *PairRecord
		wantSkip bool
	}{
		{
			name: "saved pair wins over the rest of the record",
			run: Run{
				Pair: &PairRecord{
					Name:      "saved",
					Worker:    worker,
					Reviewers: []Role{reviewer},
					Rating:    "high",
					Source:    PairSourceConfig,
				},
				Roster: []PhaseLineup{{
					Phase:     1,
					Worker:    Role{Harness: "opencode", Model: "roster"},
					Reviewers: []Role{{Harness: "opencode", Model: "roster"}},
				}},
			},
			want: &PairRecord{
				Name:      "saved",
				Worker:    worker,
				Reviewers: []Role{reviewer},
				Rating:    "high",
				Source:    PairSourceHistory,
				Reason:    "ran in 1 of 1 runs",
			},
		},
		{
			name: "roster supplies the worker and first phase the reviewers",
			run: Run{Roster: []PhaseLineup{
				{Phase: 2, Worker: worker, Reviewers: []Role{{Harness: "codex", Model: "late"}}},
				{Phase: 1, Worker: worker, Reviewers: []Role{reviewer}},
			}},
			want: &PairRecord{
				Worker:    worker,
				Reviewers: []Role{reviewer},
				Rating:    "high",
				Source:    PairSourceHistory,
				Reason:    "ran in 1 of 1 runs",
			},
		},
		{
			name: "roles supply an empty roster",
			run: Run{Roles: &Roles{
				Worker:    worker,
				Reviewers: []Role{reviewer},
			}},
			want: &PairRecord{
				Worker:    worker,
				Reviewers: []Role{reviewer},
				Rating:    "high",
				Source:    PairSourceHistory,
				Reason:    "ran in 1 of 1 runs",
			},
		},
		{
			name: "final gate supplies the reviewers",
			run: Run{
				Roster: []PhaseLineup{{
					Phase:     1,
					Worker:    worker,
					Reviewers: []Role{{Harness: "opencode", Model: "phase-reviewer"}},
				}},
				Final: &FinalLineup{Reviewers: []Role{reviewer}},
			},
			want: &PairRecord{
				Worker:    worker,
				Reviewers: []Role{reviewer},
				Rating:    "high",
				Source:    PairSourceHistory,
				Reason:    "ran in 1 of 1 runs",
			},
		},
		{
			name: "empty final reviewers mean no reviewers",
			run: Run{
				Roster: []PhaseLineup{{
					Phase:     1,
					Worker:    worker,
					Reviewers: []Role{reviewer},
				}},
				Final: &FinalLineup{},
			},
			want: &PairRecord{
				Worker: worker,
				Rating: "high",
				Source: PairSourceHistory,
				Reason: "ran in 1 of 1 runs",
			},
		},
		{
			name: "mixed roster workers have no single lineup",
			run: Run{Roster: []PhaseLineup{
				{Phase: 1, Worker: worker},
				{Phase: 2, Worker: Role{Harness: "opencode", Model: "other"}},
			}},
			wantSkip: true,
		},
		{
			name:     "no worker harness has no lineup",
			run:      Run{Roles: &Roles{Reviewers: []Role{reviewer}}},
			wantSkip: true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			store := NewStore(t.TempDir())
			addRunState(t, store, "run", started, test.run)

			pairs, err := usedPairs(PairInput{
				Store: store,
				Machine: fakeMachine{harnesses: map[string]PairHarness{
					"claude":   {Installed: true},
					"codex":    {Installed: true},
					"opencode": {Installed: true},
				}},
			}, "high")
			require.NoError(t, err)
			if test.wantSkip {
				assert.Empty(t, pairs)
				return
			}
			require.Len(t, pairs, 1)
			assert.Equal(t, *test.want, *pairs[0])
		})
	}
}

func TestUsedPairsRanksByUse(t *testing.T) {
	t.Parallel()

	store := NewStore(t.TempDir())
	started := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	worker := Role{Harness: "opencode", Model: "deepseek"}
	sonnet := Role{Harness: "claude", Model: "sonnet"}
	opus := Role{Harness: "claude", Model: "opus"}
	for i := range 23 {
		addRunState(t, store, fmt.Sprintf("sonnet-%d", i), started.Add(time.Duration(i)*time.Minute), Run{
			Roster: []PhaseLineup{{Phase: 1, Worker: worker, Reviewers: []Role{sonnet}}},
		})
	}
	for i := range 6 {
		addRunState(t, store, fmt.Sprintf("opus-%d", i), started.Add(time.Duration(100+i)*time.Minute), Run{
			Roster: []PhaseLineup{{Phase: 1, Worker: worker, Reviewers: []Role{opus}}},
		})
	}
	addRunState(t, store, "newest", started.Add(200*time.Minute), Run{
		Roster: []PhaseLineup{{
			Phase:     1,
			Worker:    Role{Harness: "claude", Model: "terra"},
			Reviewers: []Role{opus},
		}},
	})

	pairs, err := usedPairs(PairInput{
		Store: store,
		Machine: fakeMachine{
			harnesses: map[string]PairHarness{"claude": {Installed: true}, "opencode": {Installed: true}},
		},
	}, "high")
	require.NoError(t, err)
	require.Len(t, pairs, 3)
	assert.Equal(t, worker, pairs[0].Worker)
	assert.Equal(t, []Role{sonnet}, pairs[0].Reviewers)
	assert.Equal(t, "ran in 23 of 30 runs", pairs[0].Reason)
	assert.Equal(t, PairSourceHistory, pairs[0].Source)
	assert.Equal(t, []Role{opus}, pairs[1].Reviewers, "the second lineup follows its count")
	assert.Equal(t, Role{Harness: "claude", Model: "terra"}, pairs[2].Worker,
		"one newest run does not outrank a habit")
}

func TestUsedPairsBreaksTiesByRatingThenNewest(t *testing.T) {
	t.Parallel()

	store := NewStore(t.TempDir())
	started := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	worker := Role{Harness: "claude", Model: "worker"}
	high := Role{Harness: "claude", Model: "high-reviewer"}
	low := Role{Harness: "claude", Model: "low-reviewer"}
	plain := Role{Harness: "claude", Model: "plain-reviewer"}
	// Equal counts: the high-rated saved pair wins, then the newest run.
	addRunState(t, store, "high", started, Run{
		Pair: &PairRecord{
			Worker:    worker,
			Reviewers: []Role{high},
			Rating:    "high",
			Source:    PairSourceConfig,
		},
	})
	addRunState(t, store, "low", started.Add(time.Hour), Run{
		Pair: &PairRecord{
			Worker:    worker,
			Reviewers: []Role{low},
			Rating:    "low",
			Source:    PairSourceConfig,
		},
	})
	addRunState(t, store, "plain", started.Add(2*time.Hour), Run{
		Roster: []PhaseLineup{{Phase: 1, Worker: worker, Reviewers: []Role{plain}}},
	})

	pairs, err := usedPairs(PairInput{
		Store:   store,
		Machine: fakeMachine{harnesses: map[string]PairHarness{"claude": {Installed: true}}},
	}, "high")
	require.NoError(t, err)
	require.Len(t, pairs, 3)
	assert.Equal(t, []Role{high}, pairs[0].Reviewers, "the matching rating breaks the tie")
	assert.Equal(t, []Role{plain}, pairs[1].Reviewers, "the newest run breaks the next tie")
	assert.Equal(t, []Role{low}, pairs[2].Reviewers)
}

func TestUsedPairsIgnoresRunsOutsideTheWindow(t *testing.T) {
	t.Parallel()

	store := NewStore(t.TempDir())
	started := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	worker := Role{Harness: "claude", Model: "worker"}
	old := Role{Harness: "claude", Model: "old-reviewer"}
	newest := Role{Harness: "claude", Model: "new-reviewer"}
	for i := range 40 {
		addRunState(t, store, fmt.Sprintf("old-%d", i), started.Add(time.Duration(i)*time.Minute), Run{
			Roster: []PhaseLineup{{Phase: 1, Worker: worker, Reviewers: []Role{old}}},
		})
	}
	for i := range historyWindow {
		addRunState(t, store, fmt.Sprintf("new-%d", i), started.Add(time.Duration(1000+i)*time.Minute), Run{
			Roster: []PhaseLineup{{Phase: 1, Worker: worker, Reviewers: []Role{newest}}},
		})
	}

	pairs, err := usedPairs(PairInput{
		Store:   store,
		Machine: fakeMachine{harnesses: map[string]PairHarness{"claude": {Installed: true}}},
	}, "high")
	require.NoError(t, err)
	require.Len(t, pairs, 1, "the older habit is outside the window")
	assert.Equal(t, []Role{newest}, pairs[0].Reviewers)
	assert.Equal(t, "ran in 50 of the last 50 runs", pairs[0].Reason)
}

func TestUsedPairsLimitsToThree(t *testing.T) {
	t.Parallel()

	store := NewStore(t.TempDir())
	started := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	used := 0
	for count := 5; count >= 1; count-- {
		worker := Role{Harness: "claude", Model: fmt.Sprintf("worker-%d", count)}
		for i := range count {
			addRunState(t, store, fmt.Sprintf("run-%d-%d", count, i), started.Add(time.Duration(used)*time.Minute), Run{
				Roster: []PhaseLineup{{Phase: 1, Worker: worker}},
			})
			used++
		}
	}

	pairs, err := usedPairs(PairInput{
		Store:   store,
		Machine: fakeMachine{harnesses: map[string]PairHarness{"claude": {Installed: true}}},
	}, "high")
	require.NoError(t, err)
	require.Len(t, pairs, usedLimit)
	assert.Equal(t, "worker-5", pairs[0].Worker.Model)
	assert.Equal(t, "worker-4", pairs[1].Worker.Model)
	assert.Equal(t, "worker-3", pairs[2].Worker.Model)
}

func TestUsedPairsGroupsEqualLineupsByNewestName(t *testing.T) {
	t.Parallel()

	store := NewStore(t.TempDir())
	started := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	worker := Role{Harness: "claude", Model: "grouped"}
	addRunState(t, store, "named-old", started, Run{
		Pair: &PairRecord{Name: "old-name", Worker: worker},
	})
	addRunState(t, store, "named-new", started.Add(time.Minute), Run{
		Pair: &PairRecord{Name: "new-name", Worker: worker},
	})

	pairs, err := usedPairs(PairInput{
		Store:   store,
		Machine: fakeMachine{harnesses: map[string]PairHarness{"claude": {Installed: true}}},
	}, "high")
	require.NoError(t, err)
	require.Len(t, pairs, 1, "equal lineups group into one count")
	assert.Equal(t, "new-name", pairs[0].Name)
	assert.Equal(t, "ran in 2 of 2 runs", pairs[0].Reason)
}

func TestUsedPairsGroupsTierAndModelSpellings(t *testing.T) {
	t.Parallel()

	store := NewStore(t.TempDir())
	started := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	reviewer := Role{Harness: "claude", Model: "sonnet"}
	tier := Role{Harness: "opencode", Tier: "mid"}
	exact := Role{Harness: "opencode", Model: "deepseek"}
	for i := range 2 {
		addRunState(t, store, fmt.Sprintf("exact-%d", i), started.Add(time.Duration(i)*time.Minute), Run{
			Roster: []PhaseLineup{{Phase: 1, Worker: exact, Reviewers: []Role{reviewer}}},
		})
	}
	for i := range 3 {
		addRunState(t, store, fmt.Sprintf("tier-%d", i), started.Add(time.Duration(10+i)*time.Minute), Run{
			Roster: []PhaseLineup{{Phase: 1, Worker: tier, Reviewers: []Role{reviewer}}},
		})
	}

	pairs, err := usedPairs(PairInput{
		Store: store,
		Machine: fakeMachine{
			harnesses: map[string]PairHarness{"opencode": {Installed: true}, "claude": {Installed: true}},
			models:    map[Role]string{{Harness: "opencode", Tier: "mid"}: "deepseek"},
		},
	}, "high")
	require.NoError(t, err)
	require.Len(t, pairs, 1, "a tier and the model it names are one lineup")
	assert.Equal(t, tier, pairs[0].Worker, "the newest run keeps its tier spelling")
	assert.Equal(t, "ran in 5 of 5 runs", pairs[0].Reason)
}

func TestUsedPairsChecksResolvedTierModel(t *testing.T) {
	t.Parallel()

	worker := Role{Harness: "claude", Tier: "mid"}
	resolved := map[Role]string{{Harness: "claude", Tier: "mid"}: "claude-mid"}
	tests := []struct {
		name          string
		harnessModels []string
		resolved      map[Role]string
		wantKeep      bool
	}{
		{
			name:          "resolved model listed",
			harnessModels: []string{"claude-mid"},
			resolved:      resolved,
			wantKeep:      true,
		},
		{
			name:          "resolved model absent from a non-empty list",
			harnessModels: []string{"other"},
			resolved:      resolved,
		},
		{
			name:     "empty list cannot check a tier",
			resolved: resolved,
			wantKeep: true,
		},
		{
			name:          "nil resolve cannot check a tier",
			harnessModels: []string{"other"},
			wantKeep:      true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			store := NewStore(t.TempDir())
			addPairRun(t, store, "tier", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), &PairRecord{
				Worker: worker,
			})

			pairs, err := usedPairs(PairInput{
				Store: store,
				Machine: fakeMachine{
					harnesses: map[string]PairHarness{"claude": {Installed: true, Models: test.harnessModels}},
					models:    test.resolved,
				},
			}, "high")
			require.NoError(t, err)
			if test.wantKeep {
				require.Len(t, pairs, 1)
				assert.Equal(t, worker, pairs[0].Worker)
				return
			}
			assert.Empty(t, pairs)
		})
	}
}

func TestUsedPairsDropsUnavailableLineups(t *testing.T) {
	t.Parallel()

	worker := Role{Harness: "claude", Model: "worker"}
	reviewer := Role{Harness: "codex", Model: "reviewer"}
	tests := []struct {
		name      string
		harnesses map[string]PairHarness
		wantKeep  bool
	}{
		{
			name: "installed harness with listed models",
			harnesses: map[string]PairHarness{
				"claude": {Installed: true, Models: []string{"worker"}},
				"codex":  {Installed: true, Models: []string{"reviewer"}},
			},
			wantKeep: true,
		},
		{
			name: "worker model absent from a non-empty list",
			harnesses: map[string]PairHarness{
				"claude": {Installed: true, Models: []string{"other"}},
				"codex":  {Installed: true, Models: []string{"reviewer"}},
			},
		},
		{
			name: "reviewer model absent from a non-empty list",
			harnesses: map[string]PairHarness{
				"claude": {Installed: true, Models: []string{"worker"}},
				"codex":  {Installed: true, Models: []string{"other"}},
			},
		},
		{
			name: "harness not installed",
			harnesses: map[string]PairHarness{
				"claude": {Installed: true, Models: []string{"worker"}},
				"codex":  {Installed: false, Models: []string{"reviewer"}},
			},
		},
		{
			name:      "harness never probed",
			harnesses: map[string]PairHarness{"claude": {Installed: true, Models: []string{"worker"}}},
			wantKeep:  true,
		},
		{
			name:      "empty model list cannot check a model",
			harnesses: map[string]PairHarness{"claude": {Installed: true}, "codex": {Installed: true}},
			wantKeep:  true,
		},
		{
			name:     "nil harness map trusts the lineup",
			wantKeep: true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			store := NewStore(t.TempDir())
			addPairRun(t, store, "saved", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), &PairRecord{
				Worker:    worker,
				Reviewers: []Role{reviewer},
			})

			pairs, err := usedPairs(PairInput{Store: store, Machine: fakeMachine{harnesses: test.harnesses}}, "high")
			require.NoError(t, err)
			if test.wantKeep {
				require.Len(t, pairs, 1)
				assert.Equal(t, worker, pairs[0].Worker)
				return
			}
			assert.Empty(t, pairs)
		})
	}
}

// addPairRun saves one run with an optional pair record. started orders it in
// the store.
func addPairRun(t *testing.T, store *Store, slug string, started time.Time, pair *PairRecord) {
	t.Helper()
	addRunState(t, store, slug, started, Run{Pair: pair})
}

// addRunState saves one run with the fields history reads.
func addRunState(t *testing.T, store *Store, slug string, started time.Time, state Run) {
	t.Helper()
	run, err := store.New(slug, "", started)
	require.NoError(t, err)
	run.Started = started.UTC().Format(time.RFC3339)
	run.Pair = state.Pair
	run.Roles = state.Roles
	run.Roster = state.Roster
	run.Final = state.Final
	run.Status = state.Status
	require.NoError(t, store.Save(run))
}
