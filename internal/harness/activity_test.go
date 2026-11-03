package harness_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/harness"
)

// narratorFor returns one adapter's line narrator.
func narratorFor(t *testing.T, name, dir string) harness.LineNarrator {
	t.Helper()
	adapter, err := harness.Lookup(name, harness.Options{})
	require.NoError(t, err)
	narrator, ok := adapter.(harness.Narrator)
	require.True(t, ok, "%s should narrate its stream", name)
	return narrator.Narrator(dir)
}

func TestOpenCodeNarrator(t *testing.T) {
	t.Parallel()
	narrate := narratorFor(t, "opencode", "/work/tree")
	tests := []struct {
		name  string
		line  string
		kind  harness.NoteKind
		text  string
		quiet bool
		plain bool
	}{
		{
			name: "text",
			line: `{"type":"text","part":{"type":"text","text":"Done. Implemented the task."}}`,
			kind: harness.NoteText,
			text: "Done. Implemented the task.",
		},
		{
			name: "read",
			line: `{"type":"tool_use","part":{"tool":"read","state":{"status":"completed","input":{"path":"/work/tree/internal/git/checkattr.go"}}}}`,
			kind: harness.NoteAction,
			text: "read internal/git/checkattr.go",
		},
		{
			name: "shell",
			line: `{"type":"tool_use","part":{"tool":"shell","state":{"status":"completed","input":{"command":"go test ./..."}}}}`,
			kind: harness.NoteAction,
			text: "$ go test ./...",
		},
		{
			name: "edit",
			line: `{"type":"tool_use","part":{"tool":"edit","state":{"status":"completed","input":{"path":"/work/tree/a.go"}}}}`,
			kind: harness.NoteAction,
			text: "edit a.go",
		},
		{
			name: "error",
			line: `{"type":"error","message":"provider rejected the request"}`,
			kind: harness.NoteError,
			text: "provider rejected the request",
		},
		{
			name:  "step",
			line:  `{"type":"step_start","part":{"type":"step-start"}}`,
			quiet: true,
		},
		{
			name:  "unknown",
			line:  `{"type":"snapshot","part":{}}`,
			quiet: true,
		},
		{
			name:  "plain",
			line:  "warning: something went to stdout",
			plain: true,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			notes, ok := narrate([]byte(test.line))
			if test.plain {
				assert.False(t, ok, "a non-JSON line is not OpenCode's")
				return
			}
			require.True(t, ok)
			if test.quiet {
				assert.Empty(t, notes)
				return
			}
			require.Len(t, notes, 1)
			assert.Equal(t, test.kind, notes[0].Kind)
			assert.Equal(t, test.text, notes[0].Text)
		})
	}
}

func TestOpenCodeNarratorUsage(t *testing.T) {
	t.Parallel()
	narrate := narratorFor(t, "opencode", "/work")
	notes, ok := narrate([]byte(
		`{"type":"step_finish","part":{"cost":0.002,"tokens":` +
			`{"input":100,"output":20,"reasoning":5,"cache":{"read":40,"write":2}}}}`,
	))
	require.True(t, ok)
	require.Len(t, notes, 1)
	require.NotNil(t, notes[0].Usage)
	assert.Equal(t, harness.Usage{
		InputTokens:     142,
		OutputTokens:    25,
		CacheReadTokens: 40,
		CostUSD:         0.002,
		HasCost:         true,
	}, *notes[0].Usage)
}

func TestClaudeNarratorUsage(t *testing.T) {
	t.Parallel()
	narrate := narratorFor(t, "claude", "/work")
	notes, ok := narrate([]byte(
		`{"type":"assistant","message":{"content":[],"usage":` +
			`{"input_tokens":2,"output_tokens":10,` +
			`"cache_creation_input_tokens":100,"cache_read_input_tokens":200}}}`,
	))
	require.True(t, ok)
	require.Len(t, notes, 1)
	require.NotNil(t, notes[0].Usage)
	assert.Equal(t, 302, notes[0].Usage.InputTokens)
	assert.Equal(t, 200, notes[0].Usage.CacheReadTokens)
	assert.Equal(t, 10, notes[0].Usage.OutputTokens)

	notes, ok = narrate([]byte(`{"type":"result","total_cost_usd":0.05}`))
	require.True(t, ok)
	require.Len(t, notes, 1)
	require.NotNil(t, notes[0].Usage)
	assert.Equal(t, harness.Usage{CostUSD: 0.05, HasCost: true}, *notes[0].Usage)

	notes, _ = narrate([]byte(`{"type":"result","total_cost_usd":0.05}`))
	assert.Empty(t, notes, "the same total cost is reported once")
}

func TestAgyNarratorUsage(t *testing.T) {
	t.Parallel()
	narrate := narratorFor(t, "agy", "/work")
	notes, ok := narrate([]byte(
		`{"event":"step_update","step_update":{"step_index":2,"state":"DONE",` +
			`"step_type":"agent_response","usage":` +
			`{"input_tokens":100,"cache_read_tokens":20,"output_tokens":10,"thinking_tokens":5}}}`,
	))
	require.True(t, ok)
	require.Len(t, notes, 1)
	require.NotNil(t, notes[0].Usage)
	assert.Equal(t, 120, notes[0].Usage.InputTokens)
	assert.Equal(t, 20, notes[0].Usage.CacheReadTokens)
	assert.Equal(t, 15, notes[0].Usage.OutputTokens)
	assert.False(t, notes[0].Usage.HasCost, "Antigravity reports no cost")
}

func TestClaudeNarrator(t *testing.T) {
	t.Parallel()
	narrate := narratorFor(t, "claude", "/work/tree")
	tests := []struct {
		name  string
		line  string
		notes []harness.Note
		quiet bool
		plain bool
	}{
		{
			name: "tool and text",
			line: `{"type":"assistant","message":{"content":[
				{"type":"text","text":"I will read the file."},
				{"type":"tool_use","name":"Read","input":{"file_path":"/work/tree/src/main.go"}}
			]}}`,
			notes: []harness.Note{
				{Kind: harness.NoteText, Text: "I will read the file."},
				{Kind: harness.NoteAction, Text: "read src/main.go"},
			},
		},
		{
			name: "bash",
			line: `{"type":"assistant","message":{"content":[
				{"type":"tool_use","name":"Bash","input":{"command":"go test ./..."}}
			]}}`,
			notes: []harness.Note{{Kind: harness.NoteAction, Text: "$ go test ./..."}},
		},
		{
			name:  "system",
			line:  `{"type":"system","subtype":"init","session_id":"s"}`,
			quiet: true,
		},
		{
			name:  "result",
			line:  `{"type":"result","result":"done"}`,
			quiet: true,
		},
		{
			name:  "plain",
			line:  "warning: not json",
			plain: true,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			notes, ok := narrate([]byte(test.line))
			if test.plain {
				assert.False(t, ok)
				return
			}
			require.True(t, ok)
			if test.quiet {
				assert.Empty(t, notes)
				return
			}
			assert.Equal(t, test.notes, notes)
		})
	}
}

func TestAgyNarrator(t *testing.T) {
	t.Parallel()
	narrate := narratorFor(t, "agy", "/work/tree")

	_, ok := narrate([]byte(`{"event":"init","conversation_id":"c"}`))
	require.True(t, ok)

	notes, ok := narrate([]byte(
		`{"event":"step_update","step_update":{"step_index":1,"state":"ACTIVE",` +
			`"step_type":"tool","tool_name":"read_file","tool_info":` +
			`{"parameters":{"Path":"/work/tree/README.md"}}}}`,
	))
	require.True(t, ok)
	assert.Equal(t, []harness.Note{{
		Kind: harness.NoteAction,
		Text: "read README.md",
	}}, notes)

	notes, ok = narrate([]byte(
		`{"event":"step_update","step_update":{"step_index":1,"state":"DONE",` +
			`"step_type":"tool","tool_name":"read_file"}}`,
	))
	require.True(t, ok)
	assert.Empty(t, notes)

	notes, _ = narrate([]byte(
		`{"event":"step_update","step_update":{"step_index":2,"state":"ACTIVE",` +
			`"step_type":"agent_response","text_delta":"All "}}`,
	))
	assert.Empty(t, notes)
	notes, _ = narrate([]byte(
		`{"event":"step_update","step_update":{"step_index":2,"state":"DONE",` +
			`"step_type":"agent_response","text_delta":"done."}}`,
	))
	assert.Equal(t, []harness.Note{{Kind: harness.NoteText, Text: "All done."}}, notes)

	notes, _ = narrate([]byte(`{"event":"result","result":{"status":"SUCCESS","response":"All done."}}`))
	assert.Empty(t, notes, "the text was already shown once")

	_, ok = narrate([]byte("plain output"))
	assert.False(t, ok)
}

func TestAgyNarratorFallsBackToResultText(t *testing.T) {
	t.Parallel()
	narrate := narratorFor(t, "agy", "/work")
	notes, ok := narrate([]byte(`{"event":"result","result":{"status":"SUCCESS","response":"Finished the task."}}`))
	require.True(t, ok)
	assert.Equal(t, []harness.Note{{Kind: harness.NoteText, Text: "Finished the task."}}, notes)
}

func TestSessionIDFromStreamLines(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "oc-1", harness.SessionID([]byte(`{"type":"step_start","sessionID":"oc-1"}`)))
	assert.Equal(t, "claude-1", harness.SessionID([]byte(`{"type":"system","session_id":"claude-1"}`)))
	assert.Equal(t, "agy-1", harness.SessionID([]byte(`{"event":"init","conversation_id":"agy-1"}`)))
	assert.Empty(t, harness.SessionID([]byte(`{"type":"text"}`)))
	assert.Empty(t, harness.SessionID([]byte("not json")))
}
