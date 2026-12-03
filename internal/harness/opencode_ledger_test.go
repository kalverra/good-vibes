package harness_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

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

// TestOpencodeSessionTimingAndCommands reads a real export captured from this
// repository. It pins the timing fields a turn's model and command time come
// from, and the shell commands the command log returns in order.
func TestOpencodeSessionTimingAndCommands(t *testing.T) { //nolint:paralleltest // uses PATH
	requireUnix(t)
	export, err := os.ReadFile("testdata/opencode-export.json")
	require.NoError(t, err)
	binDir := writeOpencodeExportFake(t, `[{"id":"ses-real"}]`, export)
	setPath(t, binDir)

	ledger := opencodeLedger(t)
	totals, id, err := ledger.SessionUsage(t.TempDir(), "ignored-pin")
	require.NoError(t, err)
	assert.Equal(t, "ses-real", id)
	usage := totals["fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017"]
	assert.Equal(t, int64(2887), usage.ModelMS, "streamed time of the two assistant messages")
	assert.Equal(t, int64(246), usage.CommandMS, "shell tool run time of the two messages")
	assert.Equal(t, 93889, usage.InputTokens)

	commandLog, ok := ledger.(harness.CommandLog)
	require.True(t, ok, "opencode should read its own command log")
	commands, err := commandLog.SessionCommands(t.TempDir(), "ignored-pin")
	require.NoError(t, err)
	assert.Equal(t, []harness.CommandRun{
		{Command: "pwd && git status --short && git log --oneline -5", DurationMS: 188},
		{Command: `rg -n "callHarness|recordUsage|ByModel" internal/orchestrate/*.go | head -60`, DurationMS: 58},
	}, commands, "only shell tools count, in message order")
}

// TestOpencodeMixedShapeCommandTimeAgreesWithCommands pins one nesting rule:
// when an older message nests its info but keeps content at the top level, the
// spend totals and the command log read the same parts.
func TestOpencodeMixedShapeCommandTimeAgreesWithCommands(t *testing.T) { //nolint:paralleltest // uses PATH
	requireUnix(t)
	export := `{"messages": [
		{"type": "assistant",
		 "info": {"type": "assistant", "model": {"id": "m", "providerID": "p"},
			"time": {"created": 1000, "streamed": 2000}},
		 "content": [{"type": "tool", "name": "shell",
			"state": {"input": {"command": "printf ok"}},
			"time": {"ran": 2000, "completed": 4500}}]}
	]}`
	binDir := writeOpencodeLedgerFake(t, `[{"id":"ses-mixed"}]`, export)
	setPath(t, binDir)

	ledger := opencodeLedger(t)
	totals, _, err := ledger.SessionUsage(t.TempDir(), "ignored-pin")
	require.NoError(t, err)
	usage := totals["p/m"]
	assert.Equal(t, int64(1000), usage.ModelMS)
	assert.Equal(t, int64(2500), usage.CommandMS)

	commandLog, ok := ledger.(harness.CommandLog)
	require.True(t, ok)
	commands, err := commandLog.SessionCommands(t.TempDir(), "ignored-pin")
	require.NoError(t, err)
	assert.Equal(t, []harness.CommandRun{
		{Command: "printf ok", DurationMS: 2500},
	}, commands, "the command log reads the same parts as the totals")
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

// writeOpencodeExportFake answers session list from list and export from a
// real capture. The fixture is shell-quoted, so a quote in a command or prompt
// needs no special handling.
func writeOpencodeExportFake(t *testing.T, list string, export []byte) string {
	t.Helper()
	binDir := t.TempDir()
	writeFake(t, binDir, "opencode", `case "$1 $2" in
		"session list") printf '%s' '`+list+`' ;;
		"session export") printf '%s' `+shellQuote(string(export))+` ;;
	esac`)
	return binDir
}

// shellQuote wraps text in single quotes for the fake harness's shell.
func shellQuote(text string) string {
	return "'" + strings.ReplaceAll(text, "'", `'\''`) + "'"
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
