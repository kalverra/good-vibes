package ship_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/gitx"
	"github.com/kalverra/good-vibes/internal/ship"
)

// blockers builds preflight blockers from paths.
func blockers(paths ...string) []gitx.LandBlocker {
	out := make([]gitx.LandBlocker, 0, len(paths))
	for _, path := range paths {
		out = append(out, gitx.LandBlocker{Path: path})
	}
	return out
}

// viewPaths builds a non-nil path slice for a screen view.
func viewPaths(paths ...string) []string {
	out := make([]string, 0, len(paths))
	out = append(out, paths...)
	return out
}

func TestPreflightViewCopiesThePreflight(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		preflight gitx.LandPreflight
		runID     string
		want      ship.Preflight
	}{
		{
			name: "copies every field",
			preflight: gitx.LandPreflight{
				CurrentBranch:  "main",
				Branch:         "feature",
				FastForward:    true,
				SafeBackups:    blockers("notes.md"),
				StaleChange:    blockers("changes/x/design.md"),
				DirtyConflicts: blockers("main.go"),
				UnrelatedDirty: 4,
			},
			runID: "run-1",
			want: ship.Preflight{
				CurrentBranch:  "main",
				Branch:         "feature",
				FastForward:    true,
				SafeBackups:    viewPaths("notes.md"),
				StaleChange:    viewPaths("changes/x/design.md"),
				DirtyConflicts: viewPaths("main.go"),
				UnrelatedDirty: 4,
				BackupDir:      ".good-vibes/runs/run-1/main-backup",
			},
		},
		{
			name:      "keeps empty lists non-nil",
			preflight: gitx.LandPreflight{CurrentBranch: "main", Branch: "feature"},
			runID:     "run-2",
			want: ship.Preflight{
				CurrentBranch:  "main",
				Branch:         "feature",
				SafeBackups:    viewPaths(),
				StaleChange:    viewPaths(),
				DirtyConflicts: viewPaths(),
				BackupDir:      ".good-vibes/runs/run-2/main-backup",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, ship.PreflightView(tt.preflight, tt.runID))
		})
	}
}

func TestBlockedReportsTheRecoveryActions(t *testing.T) {
	t.Parallel()
	const summary = "These files in the main checkout would be overwritten by the landing."
	tests := []struct {
		name      string
		preflight gitx.LandPreflight
		decisions ship.Decisions
		runID     string
		want      *ship.Problem
	}{
		{
			name:      "a clean tree needs nothing",
			preflight: gitx.LandPreflight{CurrentBranch: "main", Branch: "feature"},
			decisions: ship.Decisions{Action: ship.Merge},
			runID:     "run-1",
			want:      nil,
		},
		{
			name: "stale change files offer overwrite",
			preflight: gitx.LandPreflight{
				CurrentBranch: "main",
				Branch:        "feature",
				StaleChange:   blockers("changes/x/design.md"),
			},
			decisions: ship.Decisions{Action: ship.Merge},
			runID:     "run-1",
			want: &ship.Problem{
				Action:  ship.Merge,
				Summary: summary,
				Files: []ship.File{{
					Path:   "changes/x/design.md",
					Reason: "edited in the main checkout after the run started",
				}},
				CanOverwrite: true,
				Preflight: &ship.Preflight{
					CurrentBranch:  "main",
					Branch:         "feature",
					SafeBackups:    viewPaths(),
					StaleChange:    viewPaths("changes/x/design.md"),
					DirtyConflicts: viewPaths(),
					BackupDir:      ".good-vibes/runs/run-1/main-backup",
				},
			},
		},
		{
			name: "dirty conflicts offer stash",
			preflight: gitx.LandPreflight{
				CurrentBranch:  "main",
				Branch:         "feature",
				DirtyConflicts: blockers("main.go"),
			},
			decisions: ship.Decisions{Action: ship.Switch},
			runID:     "run-1",
			want: &ship.Problem{
				Action:  ship.Switch,
				Summary: summary,
				Files: []ship.File{{
					Path:   "main.go",
					Reason: "local edits overlap with the branch",
				}},
				CanStash: true,
				Preflight: &ship.Preflight{
					CurrentBranch:  "main",
					Branch:         "feature",
					SafeBackups:    viewPaths(),
					StaleChange:    viewPaths(),
					DirtyConflicts: viewPaths("main.go"),
					BackupDir:      ".good-vibes/runs/run-1/main-backup",
				},
			},
		},
		{
			name: "both kinds list stale files first",
			preflight: gitx.LandPreflight{
				CurrentBranch:  "main",
				Branch:         "feature",
				StaleChange:    blockers("changes/x/a.md"),
				DirtyConflicts: blockers("b.go"),
				UnrelatedDirty: 2,
			},
			decisions: ship.Decisions{Action: ship.Merge},
			runID:     "run-1",
			want: &ship.Problem{
				Action:  ship.Merge,
				Summary: summary,
				Files: []ship.File{
					{Path: "changes/x/a.md", Reason: "edited in the main checkout after the run started"},
					{Path: "b.go", Reason: "local edits overlap with the branch"},
				},
				CanOverwrite: true,
				CanStash:     true,
				Preflight: &ship.Preflight{
					CurrentBranch:  "main",
					Branch:         "feature",
					SafeBackups:    viewPaths(),
					StaleChange:    viewPaths("changes/x/a.md"),
					DirtyConflicts: viewPaths("b.go"),
					UnrelatedDirty: 2,
					BackupDir:      ".good-vibes/runs/run-1/main-backup",
				},
			},
		},
		{
			name: "an accepted overwrite clears stale blockers",
			preflight: gitx.LandPreflight{
				CurrentBranch: "main",
				Branch:        "feature",
				StaleChange:   blockers("changes/x/a.md"),
			},
			decisions: ship.Decisions{Action: ship.Merge, OverwriteStale: true},
			runID:     "run-1",
			want:      nil,
		},
		{
			name: "an accepted stash clears dirty blockers",
			preflight: gitx.LandPreflight{
				CurrentBranch:  "main",
				Branch:         "feature",
				DirtyConflicts: blockers("a.go"),
			},
			decisions: ship.Decisions{Action: ship.Merge, StashConflicts: true},
			runID:     "run-1",
			want:      nil,
		},
		{
			name: "an accepted overwrite leaves a dirty conflict",
			preflight: gitx.LandPreflight{
				CurrentBranch:  "main",
				Branch:         "feature",
				StaleChange:    blockers("changes/x/a.md"),
				DirtyConflicts: blockers("a.go"),
			},
			decisions: ship.Decisions{Action: ship.Switch, OverwriteStale: true},
			runID:     "run-1",
			want: &ship.Problem{
				Action:  ship.Switch,
				Summary: summary,
				Files: []ship.File{{
					Path:   "a.go",
					Reason: "local edits overlap with the branch",
				}},
				CanStash: true,
				Preflight: &ship.Preflight{
					CurrentBranch:  "main",
					Branch:         "feature",
					SafeBackups:    viewPaths(),
					StaleChange:    viewPaths("changes/x/a.md"),
					DirtyConflicts: viewPaths("a.go"),
					BackupDir:      ".good-vibes/runs/run-1/main-backup",
				},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := ship.Blocked(tt.preflight, tt.decisions, tt.runID)
			if tt.want == nil {
				require.Nil(t, got)
				return
			}
			require.NotNil(t, got)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestSwitchBlockersSubtractsTheMergePreflight(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		merge    gitx.LandPreflight
		checkout gitx.LandPreflight
		want     []string
	}{
		{
			name:     "a clean checkout has no blockers",
			merge:    gitx.LandPreflight{Branch: "feature"},
			checkout: gitx.LandPreflight{Branch: "feature"},
			want:     nil,
		},
		{
			name:     "a checkout-only stale file is named",
			merge:    gitx.LandPreflight{Branch: "feature"},
			checkout: gitx.LandPreflight{Branch: "feature", StaleChange: blockers("main.go")},
			want:     []string{"main.go"},
		},
		{
			name:     "a file the merge also touches is left out",
			merge:    gitx.LandPreflight{Branch: "feature", StaleChange: blockers("main.go")},
			checkout: gitx.LandPreflight{Branch: "feature", DirtyConflicts: blockers("main.go")},
			want:     nil,
		},
		{
			name:  "checkout order is kept",
			merge: gitx.LandPreflight{Branch: "feature"},
			checkout: gitx.LandPreflight{
				Branch:         "feature",
				StaleChange:    blockers("a.go", "b.go"),
				DirtyConflicts: blockers("c.go"),
			},
			want: []string{"a.go", "b.go", "c.go"},
		},
		{
			name:     "the merge path wins across kinds",
			merge:    gitx.LandPreflight{Branch: "feature", DirtyConflicts: blockers("b.go")},
			checkout: gitx.LandPreflight{Branch: "feature", StaleChange: blockers("a.go", "b.go")},
			want:     []string{"a.go"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, ship.SwitchBlockers(tt.merge, tt.checkout))
		})
	}
}

func TestConflictProblemOffersTheCheckoutFallback(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		conflict  *ship.MergeConflictError
		preflight gitx.LandPreflight
		runID     string
		want      *ship.Problem
	}{
		{
			name: "one conflicting file",
			conflict: &ship.MergeConflictError{
				Branch:  "feature",
				Slug:    "x",
				Current: "main",
				Paths:   []string{"main.go"},
			},
			preflight: gitx.LandPreflight{
				CurrentBranch:  "main",
				Branch:         "feature",
				UnrelatedDirty: 1,
			},
			runID: "run-1",
			want: &ship.Problem{
				Action:  ship.Merge,
				Summary: "Merging feature into main had conflicts; the merge was aborted.",
				Files: []ship.File{{
					Path:   "main.go",
					Reason: "conflicts with the current branch",
				}},
				CanSwitch: true,
				Preflight: &ship.Preflight{
					CurrentBranch:  "main",
					Branch:         "feature",
					SafeBackups:    viewPaths(),
					StaleChange:    viewPaths(),
					DirtyConflicts: viewPaths(),
					UnrelatedDirty: 1,
					BackupDir:      ".good-vibes/runs/run-1/main-backup",
				},
			},
		},
		{
			name: "several conflicting files keep their order",
			conflict: &ship.MergeConflictError{
				Branch:  "feature",
				Slug:    "x",
				Current: "release",
				Paths:   []string{"a.go", "b.go"},
			},
			preflight: gitx.LandPreflight{CurrentBranch: "release", Branch: "feature"},
			runID:     "run-2",
			want: &ship.Problem{
				Action:  ship.Merge,
				Summary: "Merging feature into release had conflicts; the merge was aborted.",
				Files: []ship.File{
					{Path: "a.go", Reason: "conflicts with the current branch"},
					{Path: "b.go", Reason: "conflicts with the current branch"},
				},
				CanSwitch: true,
				Preflight: &ship.Preflight{
					CurrentBranch:  "release",
					Branch:         "feature",
					SafeBackups:    viewPaths(),
					StaleChange:    viewPaths(),
					DirtyConflicts: viewPaths(),
					BackupDir:      ".good-vibes/runs/run-2/main-backup",
				},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, ship.ConflictProblem(tt.conflict, tt.preflight, tt.runID))
		})
	}
}

func TestDirtyTreeErrorNamesEveryBlocker(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		branch    string
		preflight gitx.LandPreflight
		want      string
	}{
		{
			name:   "stale and dirty files",
			branch: "feature",
			preflight: gitx.LandPreflight{
				StaleChange:    blockers("changes/x/a.md"),
				DirtyConflicts: blockers("b.go"),
			},
			want: "cannot land feature: these files in the main checkout would be overwritten " +
				"and do not match the change copy or the branch:\n  changes/x/a.md\n  b.go\n" +
				"move or commit them first, or land on a terminal to back up or stash them; " +
				"your edits would be lost",
		},
		{
			name:   "only a dirty conflict",
			branch: "feature",
			preflight: gitx.LandPreflight{
				DirtyConflicts: blockers("main.go"),
			},
			want: "cannot land feature: these files in the main checkout would be overwritten " +
				"and do not match the change copy or the branch:\n  main.go\n" +
				"move or commit them first, or land on a terminal to back up or stash them; " +
				"your edits would be lost",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			require.EqualError(t, ship.DirtyTreeError(tt.branch, tt.preflight), tt.want)
		})
	}
}

func TestMergeConflictErrorMessage(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		conflict *ship.MergeConflictError
		want     string
	}{
		{
			name: "one path",
			conflict: &ship.MergeConflictError{
				Branch:  "feature",
				Slug:    "x",
				Current: "main",
				Paths:   []string{"main.go"},
			},
			want: "merge feature: conflicts in main.go; the merge was aborted. " +
				"Land the branch with `good-vibes commit x --checkout` instead",
		},
		{
			name: "several paths",
			conflict: &ship.MergeConflictError{
				Branch:  "feature",
				Slug:    "x",
				Current: "release",
				Paths:   []string{"a.go", "b.go"},
			},
			want: "merge feature: conflicts in a.go, b.go; the merge was aborted. " +
				"Land the branch with `good-vibes commit x --checkout` instead",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			require.EqualError(t, tt.conflict, tt.want)
		})
	}
}
