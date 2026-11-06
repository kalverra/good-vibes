package harness_test

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/harness"
)

// TestAgySessionUsage picks the newest conversation for the run's workspace and
// sums each planner step once. The full transcript wins over the truncated copy.
func TestAgySessionUsage(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	config := filepath.Join(home, ".gemini", "antigravity-cli")
	dir := filepath.Join(home, "work", "tree")

	writeSessionFile(t, filepath.Join(config, "history.jsonl"), []string{
		agyHistoryLine(dir, "conv-old", 10),
		// A newer conversation in another workspace must not be picked.
		agyHistoryLine("/some/other/tree", "conv-other", 400),
		agyHistoryLine(dir, "conv-new", 300),
		// A slash command is newer still but names no conversation.
		fmt.Sprintf(`{"display":"/model","workspace":%q,"type":"slash_command","timestamp":500}`, dir),
		`not json`,
	})
	writeSessionFile(t, agyTranscriptPath(config, "conv-new", "transcript_full.jsonl"), []string{
		`{"step_index":1,"type":"PLANNER_RESPONSE","input_tokens":100,"cache_read_tokens":10,"output_tokens":20}`,
		`{"step_index":2,"type":"GENERIC","input_tokens":999,"output_tokens":999}`,
		`{"step_index":3,"type":"PLANNER_RESPONSE","input_tokens":200,"cache_read_tokens":30,"output_tokens":40}`,
		`{"step_index":4,"type":"PLANNER_RESPONSE","input_tokens":999`,
	})
	// The truncated copy holds different numbers, so reading both would double
	// count. The reader must use only the full transcript when it exists.
	writeSessionFile(t, agyTranscriptPath(config, "conv-new", "transcript.jsonl"), []string{
		`{"step_index":1,"type":"PLANNER_RESPONSE","input_tokens":7000,"cache_read_tokens":0,"output_tokens":7000}`,
	})
	writeSessionFile(t, agyTranscriptPath(config, "conv-old", "transcript_full.jsonl"), []string{
		`{"step_index":1,"type":"PLANNER_RESPONSE","input_tokens":5000,"output_tokens":5000}`,
	})
	writeSessionFile(t, agyTranscriptPath(config, "conv-other", "transcript_full.jsonl"), []string{
		`{"step_index":1,"type":"PLANNER_RESPONSE","input_tokens":9000,"output_tokens":9000}`,
	})

	totals, id, err := agyLedger(t).SessionUsage(dir, "ignored-pin")
	require.NoError(t, err)
	assert.Equal(t, "conv-new", id)
	assert.Equal(t, map[string]harness.Usage{
		"": {
			InputTokens:     340,
			OutputTokens:    60,
			CacheReadTokens: 40,
		},
	}, totals)
}

// TestAgySessionUsageTruncatedFallback reads transcript.jsonl when Antigravity
// wrote no full transcript.
func TestAgySessionUsageTruncatedFallback(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	config := filepath.Join(home, ".gemini", "antigravity-cli")
	dir := filepath.Join(home, "work", "tree")

	writeSessionFile(t, filepath.Join(config, "history.jsonl"), []string{
		agyHistoryLine(dir, "conv-fallback", 1),
	})
	writeSessionFile(t, agyTranscriptPath(config, "conv-fallback", "transcript.jsonl"), []string{
		`{"step_index":1,"type":"PLANNER_RESPONSE","input_tokens":50,"cache_read_tokens":5,"output_tokens":7}`,
		`{"step_index":2,"type":"PLANNER_RESPONSE","input_tokens":25,"cache_read_tokens":0,"output_tokens":3}`,
	})

	totals, id, err := agyLedger(t).SessionUsage(dir, "")
	require.NoError(t, err)
	assert.Equal(t, "conv-fallback", id)
	assert.Equal(t, map[string]harness.Usage{
		"": {
			InputTokens:     80,
			OutputTokens:    10,
			CacheReadTokens: 5,
		},
	}, totals)
}

// TestAgySessionUsageMissingIndex returns nothing to bill when Antigravity has
// never run in this home.
func TestAgySessionUsageMissingIndex(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", t.TempDir())

	totals, id, err := agyLedger(t).SessionUsage(t.TempDir(), "")
	require.NoError(t, err)
	assert.Empty(t, totals)
	assert.Empty(t, id)
}

// TestAgySessionUsageMissingTranscript names the indexed conversation but bills
// nothing when its transcript is gone.
func TestAgySessionUsageMissingTranscript(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	config := filepath.Join(home, ".gemini", "antigravity-cli")
	dir := filepath.Join(home, "work", "tree")

	writeSessionFile(t, filepath.Join(config, "history.jsonl"), []string{
		agyHistoryLine(dir, "conv-gone", 1),
	})

	totals, id, err := agyLedger(t).SessionUsage(dir, "")
	require.NoError(t, err)
	assert.Empty(t, totals)
	assert.Equal(t, "conv-gone", id)
}

// agyLedger returns the Antigravity adapter behind the Ledger interface.
func agyLedger(t *testing.T) harness.Ledger {
	t.Helper()
	adapter, err := harness.Lookup("agy", harness.Options{})
	require.NoError(t, err)
	ledger, ok := adapter.(harness.Ledger)
	require.True(t, ok, "agy should read its own transcript")
	return ledger
}

// agyTranscriptPath builds one conversation's transcript path.
func agyTranscriptPath(config, id, name string) string {
	return filepath.Join(config, "brain", id, ".system_generated", "logs", name)
}

// agyHistoryLine builds one history index entry.
func agyHistoryLine(workspace, id string, timestamp int64) string {
	return fmt.Sprintf(`{"workspace":%q,"conversationId":%q,"timestamp":%d}`, workspace, id, timestamp)
}
