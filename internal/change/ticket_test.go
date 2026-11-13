package change_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/change"
)

func TestParseTicketRef(t *testing.T) {
	t.Parallel()
	tests := []struct {
		ref    string
		system string
		key    string
	}{
		{ref: "jira:PLAT-123", system: "jira", key: "PLAT-123"},
		{ref: "  jira:PLAT-123  ", system: "jira", key: "PLAT-123"},
		{ref: "jira_cloud:abc-1", system: "jira_cloud", key: "abc-1"},
		{ref: "github:owner/repo#12", system: "github", key: "owner/repo#12"},
		{ref: "sentry:PROJ-1.2", system: "sentry", key: "PROJ-1.2"},
	}
	for _, tt := range tests {
		t.Run(tt.ref, func(t *testing.T) {
			t.Parallel()
			ref, err := change.ParseTicketRef(tt.ref)
			require.NoError(t, err)
			assert.Equal(t, tt.system, ref.System)
			assert.Equal(t, tt.key, ref.Key)
			assert.Equal(t, tt.system+":"+tt.key, ref.String())
		})
	}
}

func TestParseTicketRefRejects(t *testing.T) {
	t.Parallel()
	bad := []string{
		"",
		"jira",
		"jira:",
		":PLAT-123",
		"Jira:PLAT-123",
		"ji ra:PLAT-123",
		"jira:-PLAT-123",
		"jira:A-1; rm -rf /",
		"jira:A,B",
		"jira:A B",
		"jira:[1]",
		"jira:\"quoted\"",
	}
	for _, ref := range bad {
		t.Run(ref, func(t *testing.T) {
			t.Parallel()
			_, err := change.ParseTicketRef(ref)
			require.Error(t, err)
		})
	}
}

func TestNormalizeTickets(t *testing.T) {
	t.Parallel()
	got, err := change.NormalizeTickets([]string{"jira:PLAT-123", " ", "jira:PLAT-123", "linear:ENG-1"})
	require.NoError(t, err)
	assert.Equal(t, []string{"jira:PLAT-123", "linear:ENG-1"}, got)

	empty, err := change.NormalizeTickets(nil)
	require.NoError(t, err)
	assert.Empty(t, empty)

	_, err = change.NormalizeTickets([]string{"jira:PLAT-123", "nope"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "nope")
}

func TestAddTickets(t *testing.T) {
	t.Parallel()
	got, err := change.AddTickets(
		[]string{"jira:PLAT-123"},
		[]string{" jira:PLAT-123 ", "linear:ENG-1", "linear:ENG-1"},
	)
	require.NoError(t, err)
	assert.Equal(t, []string{"jira:PLAT-123", "linear:ENG-1"}, got)

	got, err = change.AddTickets(nil, []string{"jira:PLAT-123"})
	require.NoError(t, err)
	assert.Equal(t, []string{"jira:PLAT-123"}, got)

	_, err = change.AddTickets([]string{"jira:PLAT-123"}, []string{"nope"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "nope")

	_, err = change.AddTickets([]string{"wrong"}, nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "existing tickets")
}

func TestRemoveTickets(t *testing.T) {
	t.Parallel()
	got, err := change.RemoveTickets(
		[]string{"jira:PLAT-123", "linear:ENG-1", "linear:ENG-1"},
		[]string{" jira:PLAT-123 "},
	)
	require.NoError(t, err)
	assert.Equal(t, []string{"linear:ENG-1"}, got)

	got, err = change.RemoveTickets([]string{"jira:PLAT-123"}, []string{"jira:PLAT-123"})
	require.NoError(t, err)
	assert.Empty(t, got)

	_, err = change.RemoveTickets([]string{"jira:PLAT-123"}, []string{"linear:ENG-1"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not linked")

	_, err = change.RemoveTickets([]string{"jira:PLAT-123"}, []string{"nope"})
	require.Error(t, err)
}

func TestTicketProblems(t *testing.T) {
	t.Parallel()
	meta := change.Meta{Tickets: []string{"jira:PLAT-123", "wrong", "Jira:PLAT-1"}}
	problems := meta.TicketProblems()
	require.Len(t, problems, 2)
	assert.Contains(t, problems[0], "wrong")
	assert.Contains(t, problems[1], "Jira:PLAT-1")

	assert.Empty(t, change.Meta{}.TicketProblems())
}
