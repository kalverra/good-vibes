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

func TestClaudeSessionUsage(t *testing.T) {
	config := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", config)
	project := filepath.Join(config, "projects", "-work-tree")
	writeSessionFile(t, filepath.Join(project, "session-1.jsonl"), []string{
		// One assistant message is written once per content block; the repeated
		// id and usage must count once.
		`{"type":"assistant","message":{"id":"msg-1","model":"claude-sonnet-5-5","usage":{"input_tokens":100,"output_tokens":20,"cache_creation_input_tokens":10,"cache_read_input_tokens":30}}}`,
		`{"type":"assistant","message":{"id":"msg-1","model":"claude-sonnet-5-5","usage":{"input_tokens":100,"output_tokens":20,"cache_creation_input_tokens":10,"cache_read_input_tokens":30}}}`,
		// A second model in the same session keeps its own total.
		`{"type":"assistant","message":{"id":"msg-2","model":"claude-opus-5-5","usage":{"input_tokens":200,"output_tokens":40,"cache_creation_input_tokens":0,"cache_read_input_tokens":50}}}`,
		// Synthetic messages carry no spend.
		`{"type":"assistant","message":{"id":"msg-3","model":"<synthetic>","usage":{"input_tokens":999,"output_tokens":999}}}`,
		`{"type":"assistant","message":{"id":"msg-4","model":"claude-sonnet-5-5","usage":{"input_tokens":7,"output_tokens":8,"cache_creation_input_tokens":1,"cache_read_input_tokens":2}}}`,
		// A half-written last line is skipped, not an error.
		`{"type":"assistant","message":{"id":"msg-5","model":"claude-sonnet-5-5","usage":{"input_tokens":999`,
	})
	writeSessionFile(
		t,
		filepath.Join(project, "session-1", "subagents", "agent-1.jsonl"),
		[]string{
			`{"type":"assistant","message":{"id":"msg-s1","model":"claude-sonnet-5-5","usage":{"input_tokens":5,"output_tokens":6}}}`,
		},
	)

	adapter, err := harness.Lookup("claude", harness.Options{})
	require.NoError(t, err)
	ledger, ok := adapter.(harness.Ledger)
	require.True(t, ok, "claude should read its own session log")

	totals, id, err := ledger.SessionUsage("/work/tree", "session-1")
	require.NoError(t, err)
	assert.Equal(t, "session-1", id)
	assert.Equal(t, map[string]harness.Usage{
		"claude-sonnet-5-5": {
			InputTokens:      155,
			OutputTokens:     34,
			CacheReadTokens:  32,
			CacheWriteTokens: 11,
		},
		"claude-opus-5-5": {
			InputTokens:     250,
			OutputTokens:    40,
			CacheReadTokens: 50,
		},
	}, totals)
}

func TestClaudeSessionUsageSplitsCacheWriteLifetimes(t *testing.T) {
	config := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", config)
	project := filepath.Join(config, "projects", "-work-tree")
	writeSessionFile(t, filepath.Join(project, "session-1.jsonl"), []string{
		// A 1-hour write.
		`{"type":"assistant","message":{"id":"msg-1h","model":"claude-sonnet-5-5","usage":{"input_tokens":0,"output_tokens":10,"cache_creation_input_tokens":1000,"cache_creation":{"ephemeral_1h_input_tokens":1000,"ephemeral_5m_input_tokens":0}}}}`,
		// A 5-minute write.
		`{"type":"assistant","message":{"id":"msg-5m","model":"claude-sonnet-5-5","usage":{"input_tokens":0,"output_tokens":10,"cache_creation_input_tokens":1000,"cache_creation":{"ephemeral_1h_input_tokens":0,"ephemeral_5m_input_tokens":1000}}}}`,
		// A legacy line with no lifetime split.
		`{"type":"assistant","message":{"id":"msg-legacy","model":"claude-sonnet-5-5","usage":{"input_tokens":0,"output_tokens":10,"cache_creation_input_tokens":1000}}}`,
	})

	adapter, err := harness.Lookup("claude", harness.Options{})
	require.NoError(t, err)
	ledger, ok := adapter.(harness.Ledger)
	require.True(t, ok)

	totals, _, err := ledger.SessionUsage("/work/tree", "session-1")
	require.NoError(t, err)
	assert.Equal(t, map[string]harness.Usage{
		"claude-sonnet-5-5": {
			InputTokens:        3000,
			OutputTokens:       30,
			CacheWriteTokens:   3000,
			CacheWrite1hTokens: 1000,
		},
	}, totals)
}

func TestClaudeSessionUsageMissingLog(t *testing.T) {
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())

	adapter, err := harness.Lookup("claude", harness.Options{})
	require.NoError(t, err)
	ledger, ok := adapter.(harness.Ledger)
	require.True(t, ok)

	totals, id, err := ledger.SessionUsage("/work/tree", "missing-session")
	require.NoError(t, err)
	assert.Empty(t, totals)
	assert.Equal(t, "missing-session", id)

	totals, id, err = ledger.SessionUsage("/work/tree", "")
	require.NoError(t, err)
	assert.Empty(t, totals)
	assert.Empty(t, id)
}

// writeSessionFile writes one JSONL fixture file, creating its parents.
func writeSessionFile(t *testing.T, path string, lines []string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
	content := strings.Join(lines, "\n") + "\n"
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
}
