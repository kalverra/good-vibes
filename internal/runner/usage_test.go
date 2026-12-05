package runner

import (
	"context"
	"errors"
	"maps"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/harness"
	"github.com/kalverra/good-vibes/internal/pricing"
)

// fakeLedger answers SessionUsage from one accumulating map, so a test can
// advance a session's totals between turns.
type fakeLedger struct {
	totals       map[string]harness.Usage
	id           string
	err          error
	commands     []harness.CommandRun
	commandErr   error
	calls        int
	commandCalls int
	dirs         []string
	pins         []string
}

func (f *fakeLedger) SessionUsage(dir, session string) (map[string]harness.Usage, string, error) {
	f.calls++
	f.dirs = append(f.dirs, dir)
	f.pins = append(f.pins, session)
	if f.err != nil {
		return nil, "", f.err
	}
	totals := make(map[string]harness.Usage, len(f.totals))
	maps.Copy(totals, f.totals)
	return totals, f.id, nil
}

func (f *fakeLedger) SessionCommands(string, string) ([]harness.CommandRun, error) {
	f.commandCalls++
	if f.commandErr != nil {
		return nil, f.commandErr
	}
	return f.commands, nil
}

// ledgerAdapter is a starter that also reads its own ledger and command log.
type ledgerAdapter struct {
	fakeAdapter
	ledger harness.Ledger
}

func (a ledgerAdapter) SessionUsage(dir, session string) (map[string]harness.Usage, string, error) {
	return a.ledger.SessionUsage(dir, session)
}

func (a ledgerAdapter) SessionCommands(dir, session string) ([]harness.CommandRun, error) {
	log, ok := a.ledger.(harness.CommandLog)
	if !ok {
		return nil, nil
	}
	return log.SessionCommands(dir, session)
}

// testPrices prices two Claude models so a test can tell a recorded cost from
// an estimate.
func testPrices() *pricing.Catalog {
	return pricing.New(map[string]map[string]pricing.Price{
		"anthropic": {
			"claude-sonnet": {Input: 3, Output: 15, CacheRead: 0.3, CacheWrite: 3.75},
			"claude-opus":   {Input: 15, Output: 75},
		},
	})
}

func wrapLedger(
	t *testing.T,
	fake *fakeHerdr,
	ledger harness.Ledger,
	mutate func(*Options),
) (harness.Adapter, *Runner) {
	t.Helper()
	if mutate == nil {
		mutate = func(opts *Options) { opts.Prices = testPrices() }
	}
	runner := newTestRunner(t, fake, mutate)
	adapter, err := runner.Wrap(ledgerAdapter{
		fakeAdapter{name: "claude"},
		ledger,
	}, "worker")
	require.NoError(t, err)
	return adapter, runner
}

func runUsageTurn(
	t *testing.T,
	adapter harness.Adapter,
	dir, prompt, session, model string,
) harness.Result {
	t.Helper()
	result, err := adapter.Run(context.Background(), harness.Request{
		Dir:     dir,
		Prompt:  prompt,
		Session: session,
		Model:   model,
	})
	require.NoError(t, err)
	return result
}

func TestUsageReturnsOnlyEachTurnDelta(t *testing.T) {
	t.Parallel()
	fake := newFakeHerdr()
	ledger := &fakeLedger{
		id: "session-1",
		totals: map[string]harness.Usage{
			"claude-sonnet": {
				InputTokens: 100, OutputTokens: 10, CostUSD: 0.10, HasCost: true,
				ModelMS: 6000, CommandMS: 3000,
			},
		},
	}
	adapter, runner := wrapLedger(t, fake, ledger, nil)

	first := runUsageTurn(t, adapter, runner.worktree, "one", "", "claude-sonnet")
	require.NotNil(t, first.Usage)
	assert.Equal(t, 100, first.Usage.InputTokens)
	assert.Equal(t, 10, first.Usage.OutputTokens)
	assert.InDelta(t, 0.10, first.Usage.CostUSD, 1e-9)
	assert.True(t, first.Usage.HasCost)
	assert.Equal(t, int64(6000), first.Usage.ModelMS)
	assert.Equal(t, int64(3000), first.Usage.CommandMS)
	require.Len(t, first.ByModel, 1)
	assert.Equal(t, int64(6000), first.ByModel[0].ModelMS, "the model entry keeps its own split")

	ledger.totals["claude-sonnet"] = harness.Usage{
		InputTokens: 250, OutputTokens: 25, CostUSD: 0.25, HasCost: true,
		ModelMS: 9000, CommandMS: 4000,
	}
	second := runUsageTurn(t, adapter, runner.worktree, "two", first.Session, "claude-sonnet")
	require.NotNil(t, second.Usage)
	assert.Equal(t, 150, second.Usage.InputTokens)
	assert.Equal(t, 15, second.Usage.OutputTokens)
	assert.Equal(t, int64(3000), second.Usage.ModelMS, "the split is a delta too")
	assert.Equal(t, int64(1000), second.Usage.CommandMS)
	assert.InDelta(t, 0.15, second.Usage.CostUSD, 1e-9)
	assert.True(t, second.Usage.HasCost)
	assert.Len(t, fake.callsMatching("agent", "start"), 1, "the session is reused")
}

func TestUsagePricesCacheWritesByLifetime(t *testing.T) {
	t.Parallel()
	fake := newFakeHerdr()
	ledger := &fakeLedger{id: "session-1", totals: map[string]harness.Usage{
		"claude-sonnet": {
			InputTokens:        2_000,
			CacheWriteTokens:   2_000,
			CacheWrite1hTokens: 1_000,
		},
	}}
	adapter, runner := wrapLedger(t, fake, ledger, nil)

	first := runUsageTurn(t, adapter, runner.worktree, "one", "", "claude-sonnet")
	require.NotNil(t, first.Usage)
	assert.Equal(t, 1_000, first.Usage.CacheWrite1hTokens)
	// $0.006 for 1,000 at 2x the $3 input plus $0.00375 for the 5-minute part.
	assert.InDelta(t, 0.00975, first.Usage.CostUSD, 1e-9)

	ledger.totals["claude-sonnet"] = harness.Usage{
		InputTokens:        4_000,
		CacheWriteTokens:   4_000,
		CacheWrite1hTokens: 2_000,
	}
	second := runUsageTurn(t, adapter, runner.worktree, "two", first.Session, "claude-sonnet")
	require.NotNil(t, second.Usage)
	assert.Equal(t, 1_000, second.Usage.CacheWrite1hTokens, "the 1-hour count is a delta too")
	assert.InDelta(t, 0.00975, second.Usage.CostUSD, 1e-9)
}

func TestUsageReturnsPricedByModelBesideSum(t *testing.T) {
	t.Parallel()
	fake := newFakeHerdr()
	ledger := &fakeLedger{id: "session-1", totals: map[string]harness.Usage{
		"claude-sonnet": {
			InputTokens: 1_000_000, OutputTokens: 1_000_000, CostUSD: 0.20, HasCost: true,
		},
		"claude-opus": {
			InputTokens: 1_000_000, OutputTokens: 1_000_000, HasCost: false,
		},
	}}
	adapter, runner := wrapLedger(t, fake, ledger, nil)

	result := runUsageTurn(t, adapter, runner.worktree, "go", "", "claude-sonnet")
	require.NotNil(t, result.Usage)
	require.Len(t, result.ByModel, 2, "one entry per model")

	// Sorted by model name, each entry labeled and priced on its own.
	assert.Equal(t, "claude-opus", result.ByModel[0].Model)
	assert.Equal(t, "claude-sonnet", result.ByModel[1].Model)
	assert.True(t, result.ByModel[0].HasCost, "opus is priced from the catalog")
	assert.InDelta(t, 90.0, result.ByModel[0].CostUSD, 1e-6)
	assert.True(t, result.ByModel[1].HasCost, "sonnet keeps its recorded cost")
	assert.InDelta(t, 0.20, result.ByModel[1].CostUSD, 1e-9)

	var sum harness.Usage
	for _, entry := range result.ByModel {
		sum.InputTokens += entry.InputTokens
		sum.OutputTokens += entry.OutputTokens
		sum.CacheReadTokens += entry.CacheReadTokens
		sum.CacheWriteTokens += entry.CacheWriteTokens
		sum.CacheWrite1hTokens += entry.CacheWrite1hTokens
		sum.CostUSD += entry.CostUSD
	}
	assert.Equal(t, result.Usage.InputTokens, sum.InputTokens, "the entries sum to Result.Usage")
	assert.Equal(t, result.Usage.OutputTokens, sum.OutputTokens)
	assert.Equal(t, result.Usage.CacheReadTokens, sum.CacheReadTokens)
	assert.Equal(t, result.Usage.CacheWriteTokens, sum.CacheWriteTokens)
	assert.InDelta(t, result.Usage.CostUSD, sum.CostUSD, 1e-9)
}

func TestUsagePinsOneUUIDPerNewAgent(t *testing.T) {
	t.Parallel()
	fake := newFakeHerdr()
	ledger := &fakeLedger{id: "session-1", totals: map[string]harness.Usage{
		"claude-sonnet": {InputTokens: 100, HasCost: true, CostUSD: 0.10},
	}}
	var pins []string
	runner := newTestRunner(t, fake, func(opts *Options) { opts.Prices = testPrices() })
	adapter, err := runner.Wrap(ledgerAdapter{
		fakeAdapter{name: "claude", pins: &pins},
		ledger,
	}, "worker")
	require.NoError(t, err)

	first := runUsageTurn(t, adapter, runner.worktree, "one", "", "claude-sonnet")
	require.Len(t, pins, 1)
	assert.Regexp(t,
		`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`,
		pins[0], "a pin is a UUID")
	assert.Equal(t, pins[0], ledger.pins[0], "the ledger is read by the pinned id")

	// A fresh agent gets a different pin and a full baseline.
	ledger.totals["claude-sonnet"] = harness.Usage{InputTokens: 500, HasCost: true, CostUSD: 0.50}
	second := runUsageTurn(t, adapter, runner.worktree, "two", "", "claude-sonnet")
	require.Len(t, pins, 2)
	assert.NotEqual(t, pins[0], pins[1])
	require.NotNil(t, second.Usage)
	assert.Equal(t, 500, second.Usage.InputTokens)
	assert.NotEqual(t, first.Session, second.Session)
}

func TestUsageResetsWhenLedgerIDChanges(t *testing.T) {
	t.Parallel()
	fake := newFakeHerdr()
	ledger := &fakeLedger{id: "session-1", totals: map[string]harness.Usage{
		"claude-sonnet": {InputTokens: 100, HasCost: true, CostUSD: 0.10},
	}}
	adapter, runner := wrapLedger(t, fake, ledger, nil)

	first := runUsageTurn(t, adapter, runner.worktree, "one", "", "claude-sonnet")
	require.NotNil(t, first.Usage)

	// A /clear in the pane starts a smaller ledger under a new id. The runner
	// treats it as a fresh baseline instead of a negative delta.
	ledger.id = "session-2"
	ledger.totals["claude-sonnet"] = harness.Usage{InputTokens: 40, HasCost: true, CostUSD: 0.04}
	second := runUsageTurn(t, adapter, runner.worktree, "two", first.Session, "claude-sonnet")
	require.NotNil(t, second.Usage)
	assert.Equal(t, 40, second.Usage.InputTokens)
	assert.InDelta(t, 0.04, second.Usage.CostUSD, 1e-9)
	assert.True(t, second.Usage.HasCost)
}

func TestUsageUsesRecordedCostOverCatalog(t *testing.T) {
	t.Parallel()
	fake := newFakeHerdr()
	ledger := &fakeLedger{id: "session-1", totals: map[string]harness.Usage{
		"claude-sonnet": {InputTokens: 1_000_000, OutputTokens: 1_000_000, CostUSD: 0.01, HasCost: true},
	}}
	adapter, runner := wrapLedger(t, fake, ledger, nil)

	result := runUsageTurn(t, adapter, runner.worktree, "go", "", "claude-sonnet")
	require.NotNil(t, result.Usage)
	assert.InDelta(t, 0.01, result.Usage.CostUSD, 1e-9, "the ledger's cost wins")
	assert.True(t, result.Usage.HasCost)
}

func TestUsagePricesOnlyModelsWithoutRecordedCost(t *testing.T) {
	t.Parallel()
	fake := newFakeHerdr()
	ledger := &fakeLedger{id: "session-1", totals: map[string]harness.Usage{
		"claude-sonnet": {
			InputTokens: 1_000_000, OutputTokens: 1_000_000, CostUSD: 0.20, HasCost: true,
		},
		"claude-opus": {
			InputTokens: 1_000_000, OutputTokens: 1_000_000, HasCost: false,
		},
	}}
	adapter, runner := wrapLedger(t, fake, ledger, nil)

	result := runUsageTurn(t, adapter, runner.worktree, "go", "", "claude-sonnet")
	require.NotNil(t, result.Usage)
	assert.True(t, result.Usage.HasCost)
	// 0.20 recorded plus opus at $15 input + $75 output.
	assert.InDelta(t, 90.20, result.Usage.CostUSD, 1e-6)
	assert.Equal(t, 2_000_000, result.Usage.InputTokens)
	assert.Equal(t, 2_000_000, result.Usage.OutputTokens)
}

func TestUsagePricesEmptyModelKeyAtLaunchedModel(t *testing.T) {
	t.Parallel()
	fake := newFakeHerdr()
	ledger := &fakeLedger{id: "conversation-1", totals: map[string]harness.Usage{
		"": {InputTokens: 1_000_000, OutputTokens: 1_000_000, HasCost: false},
	}}
	adapter, runner := wrapLedger(t, fake, ledger, nil)

	result := runUsageTurn(t, adapter, runner.worktree, "go", "", "claude-sonnet")
	require.NotNil(t, result.Usage)
	assert.True(t, result.Usage.HasCost)
	assert.InDelta(t, 18.0, result.Usage.CostUSD, 1e-6, "$3 input plus $15 output")
	require.Len(t, result.ByModel, 1)
	assert.Equal(t, "claude-sonnet", result.ByModel[0].Model, "the empty ledger key takes the launched model")
	assert.True(t, result.ByModel[0].HasCost)
}

func TestUsageUnknownPriceLeavesCostUnknown(t *testing.T) {
	t.Parallel()
	fake := newFakeHerdr()
	ledger := &fakeLedger{id: "session-1", totals: map[string]harness.Usage{
		"mystery-model": {InputTokens: 100, OutputTokens: 10, HasCost: false},
	}}
	adapter, runner := wrapLedger(t, fake, ledger, nil)

	result := runUsageTurn(t, adapter, runner.worktree, "go", "", "mystery-model")
	require.NotNil(t, result.Usage)
	assert.Equal(t, 100, result.Usage.InputTokens)
	assert.Equal(t, 10, result.Usage.OutputTokens)
	assert.False(t, result.Usage.HasCost)
	assert.Zero(t, result.Usage.CostUSD)
	require.Len(t, result.ByModel, 1, "an unpriced model still gets an entry")
	assert.Equal(t, "mystery-model", result.ByModel[0].Model)
	assert.False(t, result.ByModel[0].HasCost)
	assert.Equal(t, 100, result.ByModel[0].InputTokens)
}

func TestUsageUnpricedModelDoesNotZeroTheSum(t *testing.T) {
	t.Parallel()
	fake := newFakeHerdr()
	ledger := &fakeLedger{id: "session-1", totals: map[string]harness.Usage{
		"claude-sonnet": {InputTokens: 100, OutputTokens: 10, CostUSD: 0.10, HasCost: true},
		"mystery-model": {InputTokens: 40, OutputTokens: 4, HasCost: false},
	}}
	adapter, runner := wrapLedger(t, fake, ledger, nil)

	result := runUsageTurn(t, adapter, runner.worktree, "go", "", "claude-sonnet")
	require.NotNil(t, result.Usage)
	assert.Equal(t, 140, result.Usage.InputTokens, "an unpriced model still adds its tokens")
	assert.Equal(t, 14, result.Usage.OutputTokens)
	assert.True(t, result.Usage.HasCost, "the priced model keeps the turn's cost known")
	assert.InDelta(t, 0.10, result.Usage.CostUSD, 1e-9, "the unpriced model does not zero the priced cost")

	require.Len(t, result.ByModel, 2)
	priced := result.ByModel[0]
	require.Equal(t, "claude-sonnet", priced.Model)
	assert.True(t, priced.HasCost, "a priced model keeps its cost beside an unpriced one")
	assert.InDelta(t, 0.10, priced.CostUSD, 1e-9)
	unknown := result.ByModel[1]
	require.Equal(t, "mystery-model", unknown.Model)
	assert.False(t, unknown.HasCost)
	assert.Equal(t, 40, unknown.InputTokens)
}

func TestUsageReadErrorWarnsOnceAndReturnsNil(t *testing.T) {
	t.Parallel()
	fake := newFakeHerdr()
	ledger := &fakeLedger{id: "session-1", err: errors.New("ledger unavailable")}
	var stderr strings.Builder
	adapter, runner := wrapLedger(t, fake, ledger, func(opts *Options) {
		opts.Prices = testPrices()
		opts.Stderr = &stderr
	})

	first := runUsageTurn(t, adapter, runner.worktree, "one", "", "claude-sonnet")
	assert.Nil(t, first.Usage)
	second := runUsageTurn(t, adapter, runner.worktree, "two", first.Session, "claude-sonnet")
	assert.Nil(t, second.Usage)
	assert.Equal(t, 1, strings.Count(stderr.String(), "warning:"), "the warning repeats once per runner")
	assert.Contains(t, stderr.String(), "ledger unavailable")
	assert.Equal(t, 2, ledger.calls)
}

func TestUsageNonLedgerAdapterReturnsNil(t *testing.T) {
	t.Parallel()
	fake := newFakeHerdr()
	var pins []string
	runner := newTestRunner(t, fake, func(opts *Options) { opts.Prices = testPrices() })
	adapter, err := runner.Wrap(fakeAdapter{name: "claude", pins: &pins}, "worker")
	require.NoError(t, err)

	result := runUsageTurn(t, adapter, runner.worktree, "go", "", "claude-sonnet")
	assert.Nil(t, result.Usage)
	assert.Equal(t, []string{""}, pins, "a harness without a ledger gets no pin")
}

func TestUsageResumeReturnsNil(t *testing.T) {
	t.Parallel()
	fake := newFakeHerdr()
	fake.waitStatuses = []string{statusIdle}
	ledger := &fakeLedger{id: "session-1", totals: map[string]harness.Usage{
		"claude-sonnet": {InputTokens: 100, HasCost: true, CostUSD: 0.10},
	}}
	adapter, runner := wrapLedger(t, fake, ledger, nil)
	name := agentName("", "worker", 0)
	fake.agents[name] = fakeAgent{Kind: "claude", Status: statusWorking, Cwd: runner.worktree, Pane: "w1:p9"}

	result, err := adapter.Run(context.Background(), harness.Request{
		Dir: runner.worktree, Prompt: "go", ResumePending: true,
	})
	require.NoError(t, err)
	assert.Nil(t, result.Usage)
	assert.Zero(t, ledger.calls, "a resumed turn in a new process has no pin to read")
}

func TestUsageResumeAdoptsThenStartsPinnedAgent(t *testing.T) {
	t.Parallel()
	fake := newFakeHerdr()
	fake.waitStatuses = []string{statusIdle}
	ledger := &fakeLedger{id: "session-1", totals: map[string]harness.Usage{
		"claude-sonnet": {InputTokens: 100, OutputTokens: 10, HasCost: true, CostUSD: 0.10},
	}}
	var pins []string
	runner := newTestRunner(t, fake, func(opts *Options) { opts.Prices = testPrices() })
	adapter, err := runner.Wrap(ledgerAdapter{
		fakeAdapter{name: "claude", pins: &pins},
		ledger,
	}, "worker")
	require.NoError(t, err)
	name := agentName("", "worker", 0)
	fake.agents[name] = fakeAgent{Kind: "claude", Status: statusWorking, Cwd: runner.worktree, Pane: "w1:p9"}

	// A resume in a new process settles the pending turn in the live agent,
	// which this process did not start and so cannot pin.
	resumed, err := adapter.Run(context.Background(), harness.Request{
		Dir: runner.worktree, Prompt: "go", ResumePending: true,
	})
	require.NoError(t, err)
	assert.Nil(t, resumed.Usage, "an adopted turn records no usage")
	assert.Empty(t, resumed.Session, "the next turn starts a fresh agent")
	assert.Empty(t, pins, "the resumed turn starts no agent")
	assert.Zero(t, ledger.calls)

	// Even a turn that comes back with the adopted token starts a fresh agent,
	// so its ledger is readable again instead of reading empty forever.
	adopted := adapter.(*roleAdapter).session
	second := runUsageTurn(t, adapter, runner.worktree, "fix the gate", adopted, "claude-sonnet")
	require.NotNil(t, second.Usage)
	assert.Equal(t, 100, second.Usage.InputTokens)
	assert.Equal(t, 10, second.Usage.OutputTokens)
	assert.True(t, second.Usage.HasCost)
	require.Len(t, pins, 1)
	assert.NotEmpty(t, pins[0], "a fresh agent is pinned")
	assert.Equal(t, pins[0], ledger.pins[0], "the ledger is read by the new pin")
	assert.Len(t, fake.callsMatching("agent", "start"), 1, "the adopted agent is replaced")
}

func TestUsageBlockedTurnAfterPromptCounts(t *testing.T) {
	t.Parallel()
	fake := newFakeHerdr()
	fake.promptStatus = statusBlocked
	ledger := &fakeLedger{id: "session-1", totals: map[string]harness.Usage{
		"claude-sonnet": {InputTokens: 100, OutputTokens: 10, HasCost: true, CostUSD: 0.10},
	}}
	adapter, runner := wrapLedger(t, fake, ledger, nil)

	result := runUsageTurn(t, adapter, runner.worktree, "go", "", "claude-sonnet")
	require.True(t, result.Blocked)
	require.True(t, result.Prompted)
	require.NotNil(t, result.Usage)
	assert.Equal(t, 100, result.Usage.InputTokens)
}

// TestUsageReturnsNewCommandTail keeps each turn's command list to the commands
// that turn added, the same way spend is a delta.
func TestUsageReturnsNewCommandTail(t *testing.T) {
	t.Parallel()
	fake := newFakeHerdr()
	ledger := &fakeLedger{
		id: "session-1",
		totals: map[string]harness.Usage{
			"claude-sonnet": {InputTokens: 10, HasCost: true, CostUSD: 0.01},
		},
		commands: []harness.CommandRun{{Command: "go test ./...", DurationMS: 2000}},
	}
	adapter, runner := wrapLedger(t, fake, ledger, nil)

	first := runUsageTurn(t, adapter, runner.worktree, "one", "", "claude-sonnet")
	assert.Equal(t, []harness.CommandRun{
		{Command: "go test ./...", DurationMS: 2000},
	}, first.Commands)

	ledger.commands = append(ledger.commands, harness.CommandRun{Command: "go build ./...", DurationMS: 1000})
	second := runUsageTurn(t, adapter, runner.worktree, "two", first.Session, "claude-sonnet")
	assert.Equal(t, []harness.CommandRun{
		{Command: "go build ./...", DurationMS: 1000},
	}, second.Commands, "the first turn's command is not counted again")
}

// TestUsageCommandTailResetsWhenLedgerIDChanges starts a fresh command count
// when the session switches, as it does for totals.
func TestUsageCommandTailResetsWhenLedgerIDChanges(t *testing.T) {
	t.Parallel()
	fake := newFakeHerdr()
	ledger := &fakeLedger{
		id: "session-1",
		totals: map[string]harness.Usage{
			"claude-sonnet": {InputTokens: 10, HasCost: true, CostUSD: 0.01},
		},
		commands: []harness.CommandRun{{Command: "go test ./...", DurationMS: 2000}},
	}
	adapter, runner := wrapLedger(t, fake, ledger, nil)

	first := runUsageTurn(t, adapter, runner.worktree, "one", "", "claude-sonnet")
	require.Len(t, first.Commands, 1)

	// A /clear replaces the session's command list. The new list is read from
	// the start instead of being sliced past the old count.
	ledger.id = "session-2"
	ledger.commands = []harness.CommandRun{{Command: "go vet ./...", DurationMS: 500}}
	second := runUsageTurn(t, adapter, runner.worktree, "two", first.Session, "claude-sonnet")
	assert.Equal(t, []harness.CommandRun{
		{Command: "go vet ./...", DurationMS: 500},
	}, second.Commands)
}

// TestUsageCommandReadErrorWarnsOnce keeps the turn's spend when its command
// log cannot be read, and warns only once per runner.
func TestUsageCommandReadErrorWarnsOnce(t *testing.T) {
	t.Parallel()
	fake := newFakeHerdr()
	ledger := &fakeLedger{
		id: "session-1",
		totals: map[string]harness.Usage{
			"claude-sonnet": {InputTokens: 10, HasCost: true, CostUSD: 0.01},
		},
		commandErr: errors.New("command log unavailable"),
	}
	var stderr strings.Builder
	adapter, runner := wrapLedger(t, fake, ledger, func(opts *Options) {
		opts.Prices = testPrices()
		opts.Stderr = &stderr
	})

	first := runUsageTurn(t, adapter, runner.worktree, "one", "", "claude-sonnet")
	require.NotNil(t, first.Usage, "a command read error does not drop the turn's spend")
	assert.Empty(t, first.Commands)
	second := runUsageTurn(t, adapter, runner.worktree, "two", first.Session, "claude-sonnet")
	assert.Empty(t, second.Commands)
	assert.Equal(t, 1, strings.Count(stderr.String(), "warning:"), "the warning repeats once per runner")
	assert.Contains(t, stderr.String(), "command log unavailable")
	assert.Equal(t, 2, ledger.commandCalls, "a failed read is retried on the next turn")
}
