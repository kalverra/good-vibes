package ship_test

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/gitx"
	"github.com/kalverra/good-vibes/internal/orchestrate"
	"github.com/kalverra/good-vibes/internal/ship"
)

// fixedAt is the clock every ship test uses.
var fixedAt = time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)

// fakeRepo scripts the checkout a recipe lands into.
type fakeRepo struct {
	merge     gitx.LandPreflight
	checkout  gitx.LandPreflight
	conflicts []string
	ff        bool
	pushErr   error
	calls     []string
	heads     int
	current   string
	stashed   bool
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{
		ff:      true,
		current: "main",
	}
}

// Inspect reports the scripted preflight for a mode. A stashed tree has no
// dirty conflicts left.
func (f *fakeRepo) Inspect(mode gitx.LandMode) (gitx.LandPreflight, error) {
	f.calls = append(f.calls, "inspect "+string(mode))
	preflight := f.merge
	if mode == gitx.LandCheckout {
		preflight = f.checkout
	}
	if preflight.CurrentBranch == "" {
		preflight.CurrentBranch = f.current
	}
	if f.stashed {
		preflight.DirtyConflicts = nil
	}
	return preflight, nil
}

// Stash records that the conflicting edits were set aside.
func (f *fakeRepo) Stash(string, []string) error {
	f.calls = append(f.calls, "stash")
	f.stashed = true
	return nil
}

// Unstash records that the stashed edits came back.
func (f *fakeRepo) Unstash() error {
	f.calls = append(f.calls, "unstash")
	return nil
}

// BackUp records the files moved out of the way.
func (f *fakeRepo) BackUp(blockers []gitx.LandBlocker) (string, error) {
	f.calls = append(f.calls, "backup")
	if len(blockers) == 0 {
		return "", nil
	}
	return ".good-vibes/runs/run/main-backup", nil
}

// Merge records the merge and returns any scripted conflicts.
func (f *fakeRepo) Merge(string) ([]string, error) {
	f.calls = append(f.calls, "merge")
	if len(f.conflicts) > 0 {
		return f.conflicts, nil
	}
	return nil, nil
}

// FastForward records the attempt and reports whether the branch moved.
func (f *fakeRepo) FastForward(string) (bool, error) {
	f.calls = append(f.calls, "fast-forward")
	if !f.ff {
		return false, nil
	}
	f.heads++
	return true, nil
}

// Switch records the checkout.
func (f *fakeRepo) Switch(string) error {
	f.calls = append(f.calls, "switch")
	return nil
}

// Head reports the merge commit.
func (f *fakeRepo) Head() (string, error) {
	return "merged-head", nil
}

// CurrentBranch reports the landing branch.
func (f *fakeRepo) CurrentBranch() (string, error) {
	return f.current, nil
}

// Push records the push and returns its scripted error.
func (f *fakeRepo) Push(string, string) error {
	f.calls = append(f.calls, "push")
	return f.pushErr
}

// Replay records the materialize options.
func (f *fakeRepo) Replay(opts orchestrate.MaterializeOptions) (orchestrate.Materialized, error) {
	f.calls = append(f.calls, "replay")
	if opts.Sign {
		f.calls = append(f.calls, "replay sign")
	}
	return orchestrate.Materialized{Head: "abcdef1234567", Per: orchestrate.PerTask, Commits: 2}, nil
}

// fakeScreen records the options it was opened with and runs its script.
type fakeScreen struct {
	opened int
	opts   ship.ScreenOptions
	run    func(ship.ScreenOptions) (*ship.ScreenResult, error)
}

func (f *fakeScreen) Open(_ context.Context, opts ship.ScreenOptions) (*ship.ScreenResult, error) {
	f.opened++
	f.opts = opts
	if f.run != nil {
		return f.run(opts)
	}
	return &ship.ScreenResult{Action: ship.Keep}, nil
}

// fakeForge records the PR actions.
type fakeForge struct {
	runPRs int
}

func (f *fakeForge) RunPRLabel(string) string    { return "Open PR against main" }
func (f *fakeForge) BranchPRLabel(string) string { return "Open PR for main against main" }

func (f *fakeForge) OpenRunPR(context.Context) (*ship.PRResult, error) {
	f.runPRs++
	return &ship.PRResult{Number: 11, URL: "https://example.test/pr/11"}, nil
}

func (f *fakeForge) OpenBranchPR(context.Context) (*ship.PRResult, error) {
	return &ship.PRResult{Number: 12}, nil
}

// recipeConfig is a done checkpoint run's config with an explicit recipe.
func recipeConfig(steps ...string) config.Config {
	return config.Config{Implement: config.ImplementConfig{
		Commit: config.CommitCheckpoint,
		Final:  config.FinalConfig{Ship: append([]string{}, steps...)},
	}}
}

// doneRun saves a done run and returns it with its project directory.
func doneRun(t *testing.T) (*orchestrate.Run, string) {
	t.Helper()
	dir := t.TempDir()
	run := &orchestrate.Run{
		ID:         "20260101-000000-rate-limit-api",
		Slug:       "rate-limit-api",
		Branch:     "gv/rate-limit-api",
		BaseBranch: "main",
		Status:     orchestrate.Done,
	}
	require.NoError(t, orchestrate.NewStore(dir).Save(run))
	return run, dir
}

// shipOptions builds options over a fake repo with a fixed clock.
func shipOptions(dir string, cfg config.Config, repo ship.Repo) ship.Options {
	return ship.Options{
		Dir:    dir,
		Config: cfg,
		Repo:   repo,
		Now:    func() time.Time { return fixedAt },
	}
}

func TestShipMergesThenPushesAndSavesState(t *testing.T) {
	t.Parallel()
	run, dir := doneRun(t)
	repo := newFakeRepo()
	o := shipOptions(dir, recipeConfig(config.ShipMerge, config.ShipPush), repo)

	outcome, err := ship.Ship(context.Background(), run, o)
	require.NoError(t, err)

	require.NotNil(t, outcome.State)
	assert.Equal(t, &orchestrate.ShipState{
		Steps:        []string{config.ShipMerge, config.ShipPush},
		Merged:       "merged-head",
		MergedBranch: "main",
		Pushed:       true,
		At:           fixedAt.Format(time.RFC3339),
	}, outcome.State)
	assert.True(t, outcome.Landed)
	assert.True(t, outcome.Merged)
	assert.False(t, outcome.Kept)
	assert.Empty(t, outcome.Next)
	assert.Contains(t, repo.calls, "fast-forward")
	assert.Contains(t, repo.calls, "push")

	stored, err := orchestrate.NewStore(dir).Latest("rate-limit-api")
	require.NoError(t, err)
	assert.Equal(t, outcome.State, stored.Ship, "the outcome is what ship saved")
}

func TestShipRefusesAMergeThatCannotFastForward(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		current string
		ff      bool
		summary string
		ffCalls bool
	}{
		{
			name:    "a diverged base needs a person",
			current: "main",
			ff:      false,
			summary: "cannot fast-forward into main",
			ffCalls: true,
		},
		{
			name:    "the main checkout is on another branch",
			current: "release",
			ff:      true,
			summary: "The main checkout is on release, not main",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			run, dir := doneRun(t)
			repo := newFakeRepo()
			repo.ff = tt.ff
			repo.current = tt.current
			screen := &fakeScreen{}
			o := shipOptions(dir, recipeConfig(config.ShipMerge), repo)
			o.Screen = screen

			outcome, err := ship.Ship(context.Background(), run, o)
			require.NoError(t, err)

			assert.Equal(t, 1, screen.opened)
			require.NotNil(t, screen.opts.Problem)
			assert.Equal(t, ship.Merge, screen.opts.Preselect)
			assert.Contains(t, screen.opts.Problem.Summary, tt.summary)
			assert.NotContains(t, repo.calls, "merge", "the recipe never writes a merge commit")
			assert.Equal(t, tt.ffCalls, slices.Contains(repo.calls, "fast-forward"))
			assert.True(t, outcome.Kept)
			assert.Equal(t, []string{config.ShipMerge}, outcome.Next)
		})
	}
}

func TestShipRecoversFromDirtyConflictOnTheScreen(t *testing.T) {
	t.Parallel()
	run, dir := doneRun(t)
	repo := newFakeRepo()
	repo.merge = gitx.LandPreflight{
		FastForward:    true,
		DirtyConflicts: []gitx.LandBlocker{{Path: "main.go"}},
	}
	screen := &fakeScreen{run: func(opts ship.ScreenOptions) (*ship.ScreenResult, error) {
		require.NotNil(t, opts.Problem)
		assert.True(t, opts.Problem.CanStash)
		assert.Equal(t, ship.Merge, opts.Preselect)
		problem, applyErr := opts.Apply(ship.Stash)
		require.NoError(t, applyErr)
		require.Nil(t, problem)
		// The stash retry landed the branch; report the merge as done so the
		// recipe continues with push.
		return &ship.ScreenResult{Action: ship.Merge}, nil
	}}
	o := shipOptions(dir, recipeConfig(config.ShipMerge, config.ShipPush), repo)
	o.Screen = screen
	var out bytes.Buffer
	o.Out = &out

	outcome, err := ship.Ship(context.Background(), run, o)
	require.NoError(t, err)

	assert.Equal(t, 1, screen.opened)
	require.NotNil(t, outcome.State)
	assert.Equal(t, []string{config.ShipMerge, config.ShipPush}, outcome.State.Steps)
	assert.NotEmpty(t, outcome.State.Merged)
	assert.True(t, outcome.State.Pushed)
	assert.Contains(t, repo.calls, "stash")
	assert.Contains(t, repo.calls, "unstash")
}

func TestShipStopsAtBlockedStepWithoutAScreen(t *testing.T) {
	t.Parallel()
	run, dir := doneRun(t)
	repo := newFakeRepo()
	repo.merge = gitx.LandPreflight{
		DirtyConflicts: []gitx.LandBlocker{{Path: "main.go"}},
	}
	o := shipOptions(dir, recipeConfig(config.ShipMerge, config.ShipPush), repo)
	var errOut bytes.Buffer
	o.Err = &errOut

	outcome, err := ship.Ship(context.Background(), run, o)
	require.NoError(t, err)

	assert.Equal(t, []string{config.ShipMerge, config.ShipPush}, outcome.Next)
	assert.True(t, outcome.Kept)
	assert.NotContains(t, repo.calls, "stash", "nobody can be asked to stash")
	assert.NotContains(t, repo.calls, "merge")
	assert.Contains(t, errOut.String(), "would be overwritten")
	require.NotNil(t, outcome.State)
	assert.True(t, outcome.State.Kept)
	assert.Equal(t, []string{config.ShipMerge, config.ShipPush}, outcome.State.Steps)
}

func TestShipSignsThenOpensPR(t *testing.T) {
	t.Parallel()
	run, dir := doneRun(t)
	repo := newFakeRepo()
	forge := &fakeForge{}
	o := shipOptions(dir, recipeConfig(config.ShipSign, config.ShipPR), repo)
	o.Forge = forge

	outcome, err := ship.Ship(context.Background(), run, o)
	require.NoError(t, err)

	assert.Equal(t, 1, forge.runPRs)
	require.NotNil(t, outcome.State)
	assert.True(t, outcome.State.Signed)
	assert.False(t, outcome.State.Kept)
	assert.Equal(t, []string{config.ShipSign, config.ShipPR}, outcome.State.Steps)
	assert.Contains(t, repo.calls, "replay sign")
}

func TestShipDoesNotOpenTheScreenForPushErrors(t *testing.T) {
	t.Parallel()
	run, dir := doneRun(t)
	repo := newFakeRepo()
	repo.pushErr = errors.New("remote refused")
	screen := &fakeScreen{}
	o := shipOptions(dir, recipeConfig(config.ShipMerge, config.ShipPush), repo)
	o.Screen = screen
	var errOut bytes.Buffer
	o.Err = &errOut

	outcome, err := ship.Ship(context.Background(), run, o)
	require.NoError(t, err, "a push error stops the recipe instead of failing ship")

	assert.Equal(t, 0, screen.opened)
	assert.Equal(t, []string{config.ShipPush}, outcome.Next)
	assert.Contains(t, errOut.String(), "remote refused")
	require.NotNil(t, outcome.State)
	assert.Equal(t, []string{config.ShipMerge}, outcome.State.Steps)
	assert.False(t, outcome.State.Pushed)
}

func TestShipKeepsAnEmptyRecipe(t *testing.T) {
	t.Parallel()
	run, dir := doneRun(t)
	repo := newFakeRepo()
	o := shipOptions(dir, recipeConfig(), repo)

	outcome, err := ship.Ship(context.Background(), run, o)
	require.NoError(t, err)

	assert.True(t, outcome.Kept)
	assert.Empty(t, outcome.Next)
	require.NotNil(t, outcome.State)
	assert.True(t, outcome.State.Kept)
	assert.Empty(t, outcome.State.Steps)
}

func TestShipAskOpensTheReadyView(t *testing.T) {
	t.Parallel()
	run, dir := doneRun(t)
	repo := newFakeRepo()
	repo.checkout = gitx.LandPreflight{
		StaleChange: []gitx.LandBlocker{{Path: "changes/rate-limit-api/design.md"}},
	}
	screen := &fakeScreen{}
	o := shipOptions(dir, recipeConfig(config.ShipAsk), repo)
	o.Screen = screen

	outcome, err := ship.Ship(context.Background(), run, o)
	require.NoError(t, err)

	assert.Equal(t, 1, screen.opened)
	assert.Nil(t, screen.opts.Problem, "ask opens the ready view")
	assert.Equal(t, []string{"changes/rate-limit-api/design.md"}, screen.opts.Preflight.SwitchBlockers)
	assert.True(t, outcome.Kept)
}

func TestShipFallsBackToTheScreenWhenTheBaseKeepsMoving(t *testing.T) {
	t.Parallel()
	run, dir := doneRun(t)
	repo := newFakeRepo()
	screen := &fakeScreen{}
	o := shipOptions(dir, recipeConfig(config.ShipMerge), repo)
	o.Screen = screen
	moves := 0
	o.Resync = func(_ context.Context, current *orchestrate.Run) (*orchestrate.Run, bool, error) {
		moves++
		return current, true, nil
	}

	outcome, err := ship.Ship(context.Background(), run, o)
	require.NoError(t, err)

	assert.Equal(t, 2, moves, "the resync retries once")
	assert.Equal(t, 1, screen.opened, "a second move opens the ready view")
	assert.Nil(t, screen.opts.Problem)
	assert.NotContains(t, repo.calls, "fast-forward", "the recipe does not run")
	assert.True(t, outcome.Kept)
}

func TestShipLeavesAStoppedRunAlone(t *testing.T) {
	t.Parallel()
	run, dir := doneRun(t)
	run.Status = orchestrate.Running
	repo := newFakeRepo()

	outcome, err := ship.Ship(context.Background(), run, shipOptions(dir, recipeConfig(config.ShipMerge), repo))
	require.NoError(t, err)

	assert.Equal(t, ship.Outcome{}, outcome)
	assert.Nil(t, run.Ship)
	assert.Empty(t, repo.calls)
}

func TestShipKeepsTheStepsBeforeABlockedStep(t *testing.T) {
	t.Parallel()
	run, dir := doneRun(t)
	repo := newFakeRepo()
	repo.merge = gitx.LandPreflight{
		DirtyConflicts: []gitx.LandBlocker{{Path: "main.go"}},
	}
	screen := &fakeScreen{run: func(ship.ScreenOptions) (*ship.ScreenResult, error) {
		return &ship.ScreenResult{Action: ship.Keep}, nil
	}}
	o := shipOptions(dir, recipeConfig(config.ShipSign, config.ShipMerge), repo)
	o.Screen = screen

	outcome, err := ship.Ship(context.Background(), run, o)
	require.NoError(t, err)

	assert.Equal(t, []string{config.ShipMerge}, outcome.Next)
	require.NotNil(t, outcome.State)
	assert.Equal(t, []string{config.ShipSign}, outcome.State.Steps,
		"the ran steps are saved, not the whole policy")
	assert.True(t, outcome.State.Kept)
}

func TestReplayWritesTheBranchFromCheckpoints(t *testing.T) {
	t.Parallel()
	run, dir := doneRun(t)
	run.Worktree = t.TempDir()
	repo := newFakeRepo()
	o := shipOptions(dir, recipeConfig(), repo)
	var out bytes.Buffer
	o.Out = &out

	require.NoError(t, ship.Replay(run, o))

	assert.Contains(t, repo.calls, "replay")
	assert.Contains(t, out.String(), "committed gv/rate-limit-api at abcdef1 (2 task commit(s), unsigned)")
}

func TestReplaySkipsRealCommitsAndMissingWorktrees(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		commit string
		work   bool
		status orchestrate.Status
	}{
		{name: "unsigned commits", commit: config.CommitUnsigned, work: true, status: orchestrate.Done},
		{name: "signed commits", commit: config.CommitSign, work: true, status: orchestrate.Done},
		{name: "missing worktree", commit: config.CommitCheckpoint, status: orchestrate.Done},
		{name: "stopped run", commit: config.CommitCheckpoint, work: true, status: orchestrate.Running},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			run, dir := doneRun(t)
			run.Status = tt.status
			if tt.work {
				run.Worktree = t.TempDir()
			}
			cfg := recipeConfig()
			cfg.Implement.Commit = tt.commit
			repo := newFakeRepo()

			require.NoError(t, ship.Replay(run, shipOptions(dir, cfg, repo)))
			assert.Empty(t, repo.calls)
		})
	}
}

func TestLandWithAScreenOffersOverwriteThenLands(t *testing.T) {
	t.Parallel()
	run, dir := doneRun(t)
	repo := newFakeRepo()
	repo.merge = gitx.LandPreflight{
		StaleChange: []gitx.LandBlocker{{Path: "changes/rate-limit-api/design.md"}},
	}
	screen := &fakeScreen{run: func(opts ship.ScreenOptions) (*ship.ScreenResult, error) {
		require.NotNil(t, opts.Problem)
		assert.True(t, opts.Problem.CanOverwrite)
		problem, applyErr := opts.Apply(ship.Overwrite)
		require.NoError(t, applyErr)
		require.Nil(t, problem)
		return &ship.ScreenResult{Action: ship.Merge}, nil
	}}
	o := shipOptions(dir, recipeConfig(), repo)
	o.Screen = screen

	outcome, err := ship.Land(context.Background(), run, config.LandMerge, false, o)
	require.NoError(t, err)

	assert.Equal(t, 1, screen.opened)
	assert.True(t, outcome.Landed)
	assert.True(t, outcome.Merged)
	assert.Contains(t, repo.calls, "backup")
	assert.Contains(t, repo.calls, "merge")
	assert.NotContains(t, repo.calls, "stash", "a stale change file is backed up, not stashed")
}

func TestLandWithoutAScreenRefusesADirtyTree(t *testing.T) {
	t.Parallel()
	run, dir := doneRun(t)
	repo := newFakeRepo()
	repo.merge = gitx.LandPreflight{
		StaleChange: []gitx.LandBlocker{{Path: "changes/rate-limit-api/design.md"}},
	}

	_, err := ship.Land(context.Background(), run, config.LandMerge, false, shipOptions(dir, recipeConfig(), repo))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "changes/rate-limit-api/design.md")
	assert.NotContains(t, repo.calls, "stash")
	assert.NotContains(t, repo.calls, "merge")
}

func TestLandWithoutAScreenReportsMergeConflicts(t *testing.T) {
	t.Parallel()
	run, dir := doneRun(t)
	repo := newFakeRepo()
	repo.conflicts = []string{"code.txt"}

	_, err := ship.Land(context.Background(), run, config.LandMerge, false, shipOptions(dir, recipeConfig(), repo))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "code.txt")
	assert.Contains(t, err.Error(), "commit rate-limit-api --checkout")
}
