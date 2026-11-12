package harness_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/harness"
)

// TestOpencodeSessionUsage pins the export shape: the newest session's assistant
// messages are summed per provider/model, each at its own recorded cost.
func TestOpencodeSessionUsage(t *testing.T) { //nolint:paralleltest // uses PATH
	requireUnix(t)
	dir := t.TempDir()
	list := `[{"id":"ses-new","updated":20},{"id":"ses-old","updated":10}]`
	export := `{
		"info": {"cost": 999, "tokens": {"input": 999, "output": 999}},
		"messages": [
			{"type": "user", "id": "msg-user", "text": "do the task"},
			{"type": "assistant", "model": {"id": "claude-sonnet-5-5", "providerID": "anthropic"},
				"cost": 0.25, "tokens": {"input": 100, "output": 20, "reasoning": 5,
					"cache": {"read": 30, "write": 10}}},
			{"type": "assistant", "model": {"id": "claude-sonnet-5-5", "providerID": "anthropic"},
				"cost": 0.125, "tokens": {"input": 50, "output": 10,
					"cache": {"read": 0, "write": 0}}},
			{"type": "assistant", "model": {"id": "gpt-5-5", "providerID": "openai"},
				"cost": 0.75, "tokens": {"input": 200, "output": 40, "reasoning": 10,
					"cache": {"read": 50, "write": 0}}}
		]
	}`
	binDir := writeOpencodeLedgerFake(t, list, export)
	setPath(t, binDir)

	ledger := opencodeLedger(t)
	totals, id, err := ledger.SessionUsage(dir, "ignored-pin")
	require.NoError(t, err)
	assert.Equal(t, "ses-new", id)
	assert.Equal(t, map[string]harness.Usage{
		"anthropic/claude-sonnet-5-5": {
			InputTokens:      190,
			OutputTokens:     35,
			CacheReadTokens:  30,
			CacheWriteTokens: 10,
			CostUSD:          0.375,
			HasCost:          true,
		},
		"openai/gpt-5-5": {
			InputTokens:     250,
			OutputTokens:    50,
			CacheReadTokens: 50,
			CostUSD:         0.75,
			HasCost:         true,
		},
	}, totals)
	assert.Equal(t, []string{"session", "export", "ses-new"}, readArgs(t, binDir))
	assert.Equal(t, dir, readFile(t, filepath.Join(binDir, "cwd")))
}

// TestOpencodeSessionUsageMissingCost keeps one model priced and leaves the
// other unpriced when its messages have no recorded cost.
func TestOpencodeSessionUsageMissingCost(t *testing.T) { //nolint:paralleltest // uses PATH
	requireUnix(t)
	list := `[{"id":"ses-1"}]`
	export := `{"messages": [
		{"type": "assistant", "model": {"id": "claude-sonnet-5-5", "providerID": "anthropic"},
			"tokens": {"input": 10, "output": 2}},
		{"type": "assistant", "model": {"id": "gpt-5-5", "providerID": "openai"},
			"cost": 0.5, "tokens": {"input": 20, "output": 4}}
	]}`
	binDir := writeOpencodeLedgerFake(t, list, export)
	setPath(t, binDir)

	totals, id, err := opencodeLedger(t).SessionUsage(t.TempDir(), "")
	require.NoError(t, err)
	assert.Equal(t, "ses-1", id)
	assert.Equal(t, map[string]harness.Usage{
		"anthropic/claude-sonnet-5-5": {
			InputTokens:  10,
			OutputTokens: 2,
		},
		"openai/gpt-5-5": {
			InputTokens:  20,
			OutputTokens: 4,
			CostUSD:      0.5,
			HasCost:      true,
		},
	}, totals)
}

// TestOpencodeSessionUsageEmptyList returns nothing to bill for a project with
// no sessions, without running export.
func TestOpencodeSessionUsageEmptyList(t *testing.T) { //nolint:paralleltest // uses PATH
	requireUnix(t)
	binDir := writeOpencodeLedgerFake(t, `[]`, `{"messages": []}`)
	setPath(t, binDir)

	totals, id, err := opencodeLedger(t).SessionUsage(t.TempDir(), "")
	require.NoError(t, err)
	assert.Empty(t, totals)
	assert.Empty(t, id)
	assert.Equal(t, []string{"session", "list", "--format", "json"}, readArgs(t, binDir))
}

// TestOpencodeSessionUsageExportError reports a failed subcommand as an error
// rather than a zero bill.
func TestOpencodeSessionUsageExportError(t *testing.T) { //nolint:paralleltest // uses PATH
	requireUnix(t)
	binDir := t.TempDir()
	writeFake(t, binDir, "opencode", `case "$1 $2" in
		"session list") printf '%s' '[{"id":"ses-1"}]' ;;
		*) exit 1 ;;
	esac`)
	setPath(t, binDir)

	totals, id, err := opencodeLedger(t).SessionUsage(t.TempDir(), "")
	require.Error(t, err)
	assert.Empty(t, totals)
	assert.Empty(t, id)
	assert.Contains(t, err.Error(), "ses-1")
}

// TestOpencodeSessionUsageListError reports a failed session list as an error
// rather than an empty bill.
func TestOpencodeSessionUsageListError(t *testing.T) { //nolint:paralleltest // uses PATH
	requireUnix(t)
	binDir := t.TempDir()
	writeFake(t, binDir, "opencode", "exit 1")
	setPath(t, binDir)

	totals, id, err := opencodeLedger(t).SessionUsage(t.TempDir(), "")
	require.Error(t, err)
	assert.Empty(t, totals)
	assert.Empty(t, id)
	assert.Contains(t, err.Error(), "list opencode sessions")
}

// opencodeLedger returns the OpenCode adapter behind the Ledger interface.
func opencodeLedger(t *testing.T) harness.Ledger {
	t.Helper()
	adapter, err := harness.Lookup("opencode", harness.Options{})
	require.NoError(t, err)
	ledger, ok := adapter.(harness.Ledger)
	require.True(t, ok, "opencode should read its own session store")
	return ledger
}

// writeOpencodeLedgerFake answers session list and export from JSON fixtures.
// The fake uses only shell builtins so it runs with a bare PATH.
func writeOpencodeLedgerFake(t *testing.T, list, export string) string {
	t.Helper()
	binDir := t.TempDir()
	writeFake(t, binDir, "opencode", `case "$1 $2" in
		"session list") printf '%s' '`+list+`' ;;
		"session export") printf '%s' '`+export+`' ;;
	esac`)
	return binDir
}

// TestOpencodeTurnEnded pins the export's turn-end record: an idle marker
// after the prompt with outcome "succeeded", after an assistant message that
// stopped cleanly.
func TestOpencodeTurnEnded(t *testing.T) { //nolint:paralleltest // uses PATH
	requireUnix(t)
	list := `[{"id":"ses-1"}]`
	since := time.UnixMilli(10_000)
	cases := []struct {
		name      string
		export    string
		since     time.Time
		wantEnded bool
		wantOK    bool
	}{
		{
			name: "idle after since with stop",
			export: `{"messages": [
				{"info": {"type": "user", "time": {"created": 1000}}},
				{"info": {"type": "assistant", "finish": "stop", "time": {"created": 5000}}},
				{"info": {"type": "idle", "outcome": "succeeded", "time": {"created": 11000}}}
			]}`,
			since:     since,
			wantEnded: true,
			wantOK:    true,
		},
		{
			name: "top-level export shape",
			export: `{"messages": [
				{"type": "assistant", "finish": "stop", "time": {"created": 5000}},
				{"type": "idle", "outcome": "succeeded", "time": {"created": 11000}}
			]}`,
			since:     since,
			wantEnded: true,
			wantOK:    true,
		},
		{
			name: "idle before since",
			export: `{"messages": [
				{"info": {"type": "assistant", "finish": "stop", "time": {"created": 5000}}},
				{"info": {"type": "idle", "outcome": "succeeded", "time": {"created": 9000}}}
			]}`,
			since:     since,
			wantEnded: false,
			wantOK:    false,
		},
		{
			name: "last assistant did not stop",
			export: `{"messages": [
				{"info": {"type": "assistant", "finish": "stop", "time": {"created": 5000}}},
				{"info": {"type": "assistant", "finish": "tool-calls", "time": {"created": 8000}}},
				{"info": {"type": "idle", "outcome": "succeeded", "time": {"created": 11000}}}
			]}`,
			since:     since,
			wantEnded: false,
			wantOK:    true,
		},
		{
			name: "no idle record",
			export: `{"messages": [
				{"info": {"type": "assistant", "finish": "stop", "time": {"created": 11000}}}
			]}`,
			since:     since,
			wantEnded: false,
			wantOK:    false,
		},
		{
			name: "idle did not succeed",
			export: `{"messages": [
				{"info": {"type": "assistant", "finish": "stop", "time": {"created": 5000}}},
				{"info": {"type": "idle", "outcome": "interrupted", "time": {"created": 11000}}}
			]}`,
			since:     since,
			wantEnded: false,
			wantOK:    true,
		},
	}
	for _, test := range cases { //nolint:paralleltest // uses PATH
		t.Run(test.name, func(t *testing.T) {
			binDir := writeOpencodeLedgerFake(t, list, test.export)
			setPath(t, binDir)

			ended, ok, err := opencodeTurnEnder(t).TurnEnded(t.TempDir(), "", test.since)
			require.NoError(t, err)
			assert.Equal(t, test.wantEnded, ended)
			assert.Equal(t, test.wantOK, ok)
			assert.Equal(t, []string{"session", "export", "ses-1"}, readArgs(t, binDir))
		})
	}
}

// TestOpencodeTurnEndedNoSessions says nothing either way when the project
// has no session yet.
func TestOpencodeTurnEndedNoSessions(t *testing.T) { //nolint:paralleltest // uses PATH
	requireUnix(t)
	binDir := writeOpencodeLedgerFake(t, `[]`, `{"messages": []}`)
	setPath(t, binDir)

	ended, ok, err := opencodeTurnEnder(t).TurnEnded(t.TempDir(), "", time.Now())
	require.NoError(t, err)
	assert.False(t, ended)
	assert.False(t, ok)
	assert.Equal(t, []string{"session", "list", "--format", "json"}, readArgs(t, binDir))
}

// opencodeTurnEnder returns the OpenCode adapter behind the TurnEnder
// interface.
func opencodeTurnEnder(t *testing.T) harness.TurnEnder {
	t.Helper()
	adapter, err := harness.Lookup("opencode", harness.Options{})
	require.NoError(t, err)
	ender, ok := adapter.(harness.TurnEnder)
	require.True(t, ok, "opencode should read its own turn-end record")
	return ender
}
