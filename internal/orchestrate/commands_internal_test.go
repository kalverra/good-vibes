package orchestrate

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/harness"
)

// commandRunner builds a runner with the configured gate checks a command
// classification test needs.
func commandRunner(checks []config.CheckConfig) *runner {
	return &runner{
		run: &Run{ID: "run-1"},
		opts: Options{
			Config: config.Config{
				Implement: config.ImplementConfig{
					Verify: config.VerifyConfig{Checks: checks},
				},
			},
		},
	}
}

// TestRecordCommandsMergesAndClassifies folds the spellings of one command,
// keeps a quick form distinct, and names the configured check a full command
// repeats.
func TestRecordCommandsMergesAndClassifies(t *testing.T) {
	t.Parallel()
	r := commandRunner([]config.CheckConfig{
		{Name: "test", Run: "go test -short ./...", Quick: "go test ./internal/fix/"},
		{Name: "lint", Run: "golangci-lint run ./..."},
	})
	r.runRecorder().RecordCommands([]harness.CommandRun{
		{Command: "go test -short ./... 2>&1 | tail -40", DurationMS: 1000},
		{Command: "cd /repo && go test -short ./...", DurationMS: 2000},
		{Command: "go test ./internal/fix/", DurationMS: 500},
		{Command: "golangci-lint run ./...", DurationMS: 4000},
		{Command: "echo hi", DurationMS: 10},
	})

	require.Len(t, r.run.Commands, 4)
	byCommand := make(map[string]CommandStat, len(r.run.Commands))
	for _, stat := range r.run.Commands {
		byCommand[stat.Command] = stat
	}

	fullTest := byCommand["go test -short ./..."]
	assert.Equal(t, 2, fullTest.Count, "two spellings merge")
	assert.Equal(t, int64(3000), fullTest.DurationMS)
	assert.Equal(t, commandTest, fullTest.Kind)
	assert.Equal(t, "test", fullTest.Check)

	quick := byCommand["go test ./internal/fix/"]
	assert.Equal(t, 1, quick.Count)
	assert.Equal(t, commandTest, quick.Kind)
	assert.Empty(t, quick.Check, "a quick form never matches the full check")

	lint := byCommand["golangci-lint run ./..."]
	assert.Equal(t, commandLint, lint.Kind)
	assert.Equal(t, "lint", lint.Check)

	echo := byCommand["echo hi"]
	assert.Equal(t, commandOther, echo.Kind)
	assert.Empty(t, echo.Check)

	assert.Equal(t, "golangci-lint run ./...", r.run.Commands[0].Command, "slowest first")
}

// TestRecordCommandsKeepsSlowest keeps commandLimit entries by total time.
func TestRecordCommandsKeepsSlowest(t *testing.T) {
	t.Parallel()
	r := commandRunner(nil)
	runs := make([]harness.CommandRun, 0, commandLimit+1)
	for i := 1; i <= commandLimit+1; i++ {
		runs = append(runs, harness.CommandRun{
			Command:    fmt.Sprintf("slow-%02d", i),
			DurationMS: int64(i),
		})
	}
	r.runRecorder().RecordCommands(runs)

	require.Len(t, r.run.Commands, commandLimit)
	assert.Equal(t, "slow-31", r.run.Commands[0].Command)
	assert.Equal(t, int64(31), r.run.Commands[0].DurationMS)
	assert.Equal(t, "slow-02", r.run.Commands[commandLimit-1].Command, "the fastest command is dropped")
	for i := 1; i < len(r.run.Commands); i++ {
		assert.GreaterOrEqual(t, r.run.Commands[i-1].DurationMS, r.run.Commands[i].DurationMS)
	}
}

// TestRecordCommandsMergesExisting keeps a command already in the record and
// adds a new run to it.
func TestRecordCommandsMergesExisting(t *testing.T) {
	t.Parallel()
	r := commandRunner(nil)
	r.run.Commands = []CommandStat{{
		Command: "go test ./...", Kind: commandTest, Count: 2, DurationMS: 900,
	}}
	r.runRecorder().RecordCommands([]harness.CommandRun{
		{Command: "go test ./...", DurationMS: 100},
	})

	require.Len(t, r.run.Commands, 1)
	assert.Equal(t, 3, r.run.Commands[0].Count)
	assert.Equal(t, int64(1000), r.run.Commands[0].DurationMS)
}

// TestMatchHandRunExactAndFamily pins the two ways a command counts as a hand
// run, the 60s floor, quick-form exclusion, and extra-flag detection.
func TestMatchHandRunExactAndFamily(t *testing.T) {
	t.Parallel()
	checks := []config.CheckConfig{
		{Name: "test", Run: "go test -short ./...", Quick: "go test ./internal/gate/"},
		{Name: "race", Run: "go test -race ./..."},
	}

	exact, extra, isExact, ok := matchHandRun("go test -short ./...", 5000, checks)
	require.True(t, ok, "an exact full run counts at any duration")
	assert.Equal(t, "test", exact.Name)
	assert.Empty(t, extra)
	assert.True(t, isExact)

	family, extra, isExact, ok := matchHandRun("go test -race ./internal/orchestrate/ -count=1", 61000, checks)
	require.True(t, ok, "a family match counts after the floor")
	assert.Equal(t, "race", family.Name)
	assert.Equal(t, []string{"-count=1"}, extra)
	assert.False(t, isExact)

	_, _, _, ok = matchHandRun("go test -race ./internal/orchestrate/", 30000, checks)
	assert.False(t, ok, "a family match before the floor is quick feedback")

	_, _, _, ok = matchHandRun("go test ./internal/gate/", 61000, checks)
	assert.False(t, ok, "a configured quick form never counts")

	longestChecks := []config.CheckConfig{
		{Name: "test", Run: "go test ./..."},
		{Name: "race", Run: "go test -race ./..."},
	}
	longest, _, _, ok := matchHandRun("go test -race ./internal/gate/", 61000, longestChecks)
	require.True(t, ok)
	assert.Equal(t, "race", longest.Name, "the longest family wins")
}

// TestHandRunsForTurnMergesAndMarksFinal folds equal commands, marks a
// final-only check, and leaves short narrow runs out.
func TestHandRunsForTurnMergesAndMarksFinal(t *testing.T) {
	t.Parallel()
	cfg := config.Config{Implement: config.ImplementConfig{
		Verify: config.VerifyConfig{Checks: []config.CheckConfig{
			{Name: "test", Run: "go test -short ./..."},
		}},
		Final: config.FinalConfig{Verify: config.VerifyConfig{Checks: []config.CheckConfig{
			{Name: "race", Run: "go test -race ./..."},
		}}},
	}}
	runs := handRunsForTurn([]harness.CommandRun{
		{Command: "go test -race ./internal/orchestrate/ -count=1", DurationMS: 40000},
		{Command: "go test -race ./internal/orchestrate/ -count=1 2>&1 | tail", DurationMS: 21000},
		{Command: "go test ./internal/gate/", DurationMS: 9000},
	}, cfg)

	require.Len(t, runs, 1)
	assert.Equal(t, "go test -race ./internal/orchestrate/ -count=1", runs[0].Command)
	assert.Equal(t, "race", runs[0].Check)
	assert.True(t, runs[0].Final)
	assert.Equal(t, 2, runs[0].Count)
	assert.Equal(t, int64(61000), runs[0].DurationMS)
	assert.Equal(t, []string{"-count=1"}, runs[0].Extra)
}

// TestNormalizeCommand pins the rule that makes two spellings equal.
func TestNormalizeCommand(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		command string
		want    string
	}{
		{
			name:    "pipe and redirect",
			command: "go test -short ./... 2>&1 | tail -40",
			want:    "go test -short ./...",
		},
		{
			name:    "leading cd",
			command: "cd /repo && go test -short ./...",
			want:    "go test -short ./...",
		},
		{
			name:    "semicolon",
			command: "go build ./...; echo done",
			want:    "go build ./...",
		},
		{
			name:    "spaces",
			command: "  go   test   ./...  ",
			want:    "go test ./...",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, normalizeCommand(tt.command))
		})
	}
}
