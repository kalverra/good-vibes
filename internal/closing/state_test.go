package closing_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kalverra/good-vibes/internal/closing"
	"github.com/kalverra/good-vibes/internal/config"
)

func TestStateTransitions(t *testing.T) {
	t.Parallel()

	var nilState *closing.State
	assert.False(t, nilState.Closed(), "a nil state is not closed")

	state := &closing.State{Status: closing.ClosePending}
	assert.False(t, state.Closed())
	assert.Equal(t, "pending", closing.Line(state))

	state.Done("docs/decisions/rate-limit-api.md", 3, 4)
	assert.True(t, state.Closed())
	assert.Equal(t, "closed (docs/decisions/rate-limit-api.md)", closing.Line(state))
	assert.Equal(t, 3, state.TasksDone)
	assert.Equal(t, 4, state.TasksTotal)

	state.Skip("close-out not written")
	assert.False(t, state.Closed())
	assert.Empty(t, state.ADRPath)
	assert.Equal(t, "skipped (close-out not written)", closing.Line(state))

	state.Fail(errors.New("adr already exists"))
	assert.False(t, state.Closed())
	assert.Empty(t, state.ADRPath)
	assert.Equal(t, "failed (adr already exists)", closing.Line(state))
}

func TestLine(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		state *closing.State
		want  string
	}{
		{name: "nil state", state: nil, want: ""},
		{name: "pending", state: &closing.State{Status: closing.ClosePending}, want: "pending"},
		{
			name:  "closed with path",
			state: &closing.State{Status: closing.CloseDone, ADRPath: "docs/decisions/auto-close.md"},
			want:  "closed (docs/decisions/auto-close.md)",
		},
		{
			name:  "closed without path",
			state: &closing.State{Status: closing.CloseDone},
			want:  "closed",
		},
		{
			name:  "skipped with reason",
			state: &closing.State{Status: closing.CloseSkipped, Reason: "close-out failed"},
			want:  "skipped (close-out failed)",
		},
		{
			name:  "skipped without reason",
			state: &closing.State{Status: closing.CloseSkipped},
			want:  "skipped",
		},
		{
			name:  "failed with reason",
			state: &closing.State{Status: closing.CloseFailed, Reason: "id clash"},
			want:  "failed (id clash)",
		},
		{
			name:  "failed without reason",
			state: &closing.State{Status: closing.CloseFailed},
			want:  "failed",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, closing.Line(tt.state))
		})
	}
}

func TestCloseoutLine(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		status closing.CloseoutStatus
		reason string
		want   string
	}{
		{name: "pending", status: closing.CloseoutPending, want: "pending"},
		{name: "written", status: closing.CloseoutWritten, want: "written"},
		{
			name:   "failed with a reason",
			status: closing.CloseoutFailed,
			reason: "the close-out turn timed out",
			want:   "not written (the close-out turn timed out)",
		},
		{name: "failed without a reason", status: closing.CloseoutFailed, want: "not written"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, closing.CloseoutLine(tt.status, tt.reason))
		})
	}
}

func TestSkipReason(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	cfg := config.Config{
		Docs: config.DocsConfig{
			Root:  "docs",
			Types: map[string]config.DocType{"decision": {Dir: "decisions"}},
		},
	}
	written := closing.CloseoutWritten
	pending := closing.CloseoutPending
	noTypes := config.Config{Docs: config.DocsConfig{Root: "docs"}}

	tests := []struct {
		name     string
		closeout *closing.CloseoutStatus
		cfg      config.Config
		want     string
	}{
		{name: "no close-out state", closeout: nil, cfg: cfg, want: "close-out disabled"},
		{name: "not written", closeout: &pending, cfg: cfg, want: "close-out not written"},
		{name: "no decision type", closeout: &written, cfg: noTypes, want: "no decision doc type configured"},
		{name: "ready", closeout: &written, cfg: cfg, want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, closing.SkipReason(tt.closeout, tt.cfg, dir))
		})
	}
}

func TestCloseCommitBody(t *testing.T) {
	t.Parallel()
	assert.Equal(
		t,
		"Write docs/decisions/rate-limit-api.md and remove changes/rate-limit-api/.",
		closing.CloseCommitBody("docs/decisions/rate-limit-api.md", "changes/rate-limit-api", nil),
	)
	assert.Equal(
		t,
		"Write docs/decisions/api/rate-limit-api.md and remove changes/rate-limit-api/.\n\n"+
			"Moved into replaced/: docs/decisions/api/replaced/old-api.md.",
		closing.CloseCommitBody(
			"docs/decisions/api/rate-limit-api.md",
			"changes/rate-limit-api",
			[]string{"docs/decisions/api/replaced/old-api.md"},
		),
	)
}
