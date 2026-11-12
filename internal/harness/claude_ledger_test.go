package harness_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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

// TestClaudeTurnEnded pins the turn-end record captured from a real session
// log: an assistant entry whose stop_reason is end_turn ends the turn. A later
// user or tool_use entry means the turn is still going.
func TestClaudeTurnEnded(t *testing.T) {
	fixture := readClaudeSessionFixture(t)
	since := time.Date(2026, 10, 30, 16, 11, 12, 0, time.UTC)
	after := time.Date(2026, 10, 30, 16, 12, 0, 0, time.UTC)
	laterUser := `{"parentUuid":"44444444-4444-4444-8444-444444444444","isSidechain":false,"type":"user","message":{"role":"user","content":[{"type":"text","text":"One more thing."}]},"uuid":"66666666-6666-4666-8666-666666666666","timestamp":"2026-10-30T16:11:30.000Z","sessionId":"fixture-session"}`
	laterTool := `{"parentUuid":"66666666-6666-4666-8666-666666666666","isSidechain":false,"message":{"model":"claude-opus-5-5","id":"msg_fixture_more","type":"message","role":"assistant","content":[{"type":"tool_use","id":"toolu_more","name":"Bash","input":{"command":"golangci-lint run"}}],"stop_reason":"tool_use"},"type":"assistant","uuid":"77777777-7777-4777-8777-777777777777","timestamp":"2026-10-30T16:11:35.000Z","sessionId":"fixture-session"}`
	cases := []struct {
		name      string
		extra     []string
		since     time.Time
		wantEnded bool
		wantOK    bool
	}{
		{
			name:      "end_turn after since",
			since:     since,
			wantEnded: true,
			wantOK:    true,
		},
		{
			name:   "nothing after since",
			since:  after,
			wantOK: false,
		},
		{
			name:   "later user entry",
			extra:  []string{laterUser},
			since:  since,
			wantOK: true,
		},
		{
			name:   "later tool use entry",
			extra:  []string{laterUser, laterTool},
			since:  since,
			wantOK: true,
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			config := t.TempDir()
			t.Setenv("CLAUDE_CONFIG_DIR", config)
			project := filepath.Join(config, "projects", "-work-tree")
			lines := append(append([]string{}, fixture...), test.extra...)
			writeSessionFile(t, filepath.Join(project, "fixture-session.jsonl"), lines)

			ended, ok, err := claudeTurnEnder(t).TurnEnded("/work/tree", "fixture-session", test.since)
			require.NoError(t, err)
			assert.Equal(t, test.wantEnded, ended)
			assert.Equal(t, test.wantOK, ok)
		})
	}
}

// TestClaudeTurnEndedMissingSession says nothing either way when there is no
// pinned log to read.
func TestClaudeTurnEndedMissingSession(t *testing.T) {
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())

	ended, ok, err := claudeTurnEnder(t).TurnEnded("/work/tree", "missing-session", time.Now())
	require.NoError(t, err)
	assert.False(t, ended)
	assert.False(t, ok)

	ended, ok, err = claudeTurnEnder(t).TurnEnded("/work/tree", "", time.Now())
	require.NoError(t, err)
	assert.False(t, ended)
	assert.False(t, ok)
}

// claudeTurnEnder returns the Claude Code adapter behind the TurnEnder
// interface.
func claudeTurnEnder(t *testing.T) harness.TurnEnder {
	t.Helper()
	adapter, err := harness.Lookup("claude", harness.Options{})
	require.NoError(t, err)
	ender, ok := adapter.(harness.TurnEnder)
	require.True(t, ok, "claude should read its own turn-end record")
	return ender
}

// readClaudeSessionFixture reads the session log captured from a real Claude
// Code session, one line per entry.
func readClaudeSessionFixture(t *testing.T) []string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join("testdata", "claude-session.jsonl"))
	require.NoError(t, err)
	return strings.Split(strings.TrimSuffix(string(content), "\n"), "\n")
}

// writeSessionFile writes one JSONL fixture file, creating its parents.
func writeSessionFile(t *testing.T, path string, lines []string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
	content := strings.Join(lines, "\n") + "\n"
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
}
