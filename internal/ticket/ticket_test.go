package ticket

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
)

// calls records the argv each fake run received.
type calls struct {
	mu   sync.Mutex
	args [][]string
}

func (c *calls) record(argv []string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.args = append(c.args, argv)
}

// fetcherWith returns a fetcher whose runner answers by key.
func fetcherWith(t *testing.T, systems map[string]config.TicketSystem, run Runner) Fetcher {
	t.Helper()
	return Fetcher{Systems: systems, run: run}
}

func refs(t *testing.T, values ...string) []change.TicketRef {
	t.Helper()
	out := make([]change.TicketRef, 0, len(values))
	for _, value := range values {
		ref, err := change.ParseTicketRef(value)
		require.NoError(t, err)
		out = append(out, ref)
	}
	return out
}

func TestFetchSubstitutesKeyAndKeepsOrder(t *testing.T) {
	t.Parallel()
	var got calls
	fetcher := fetcherWith(t, map[string]config.TicketSystem{
		"jira": {
			Fetch: []string{"twg", "context", "jira", "workitem", "{key}"},
			URL:   "https://example.atlassian.net/browse/{key}",
		},
	}, func(_ context.Context, argv []string) ([]byte, error) {
		got.record(argv)
		return []byte("body for " + argv[len(argv)-1]), nil
	})

	results := fetcher.Fetch(t.Context(), refs(t, "jira:PLAT-123", "jira:PLAT-124"))

	require.Len(t, results, 2)
	assert.Equal(t, "jira:PLAT-123", results[0].Ref)
	assert.Equal(t, "body for PLAT-123", results[0].Text)
	assert.Equal(t, "https://example.atlassian.net/browse/PLAT-123", results[0].URL)
	require.NoError(t, results[0].Err)
	assert.Equal(t, "body for PLAT-124", results[1].Text)

	got.mu.Lock()
	defer got.mu.Unlock()
	require.Len(t, got.args, 2)
	keys := []string{got.args[0][4], got.args[1][4]}
	assert.ElementsMatch(t, []string{"PLAT-123", "PLAT-124"}, keys, "fetches run in parallel")
	for _, argv := range got.args {
		assert.Equal(t, []string{"twg", "context", "jira", "workitem"}, argv[:4])
	}
}

func TestFetchUnknownSystem(t *testing.T) {
	t.Parallel()
	fetcher := fetcherWith(t, nil, func(context.Context, []string) ([]byte, error) {
		t.Fatal("an unknown system must not run a command")
		return nil, nil
	})

	results := fetcher.Fetch(t.Context(), refs(t, "jira:PLAT-123"))

	require.Len(t, results, 1)
	require.Error(t, results[0].Err)
	assert.Contains(t, results[0].Err.Error(), "not configured")
	assert.Contains(t, results[0].Err.Error(), "tickets.jira")
	assert.Empty(t, results[0].Text)
}

func TestFetchWithoutCommand(t *testing.T) {
	t.Parallel()
	fetcher := fetcherWith(t, map[string]config.TicketSystem{
		"linear": {URL: "https://linear.app/example/issue/{key}"},
	}, func(context.Context, []string) ([]byte, error) {
		t.Fatal("a system without a command must not run one")
		return nil, nil
	})

	results := fetcher.Fetch(t.Context(), refs(t, "linear:ENG-1"))

	require.Len(t, results, 1)
	require.Error(t, results[0].Err)
	assert.Contains(t, results[0].Err.Error(), "no fetch command")
	assert.Equal(t, "https://linear.app/example/issue/ENG-1", results[0].URL)
}

func TestFetchKeepsPerTicketErrors(t *testing.T) {
	t.Parallel()
	fetcher := fetcherWith(t, map[string]config.TicketSystem{
		"jira": {Fetch: []string{"twg", "{key}"}},
	}, func(_ context.Context, argv []string) ([]byte, error) {
		if argv[1] == "PLAT-2" {
			return nil, errors.New("exit status 1: no such issue")
		}
		return []byte("body " + argv[1]), nil
	})

	results := fetcher.Fetch(t.Context(), refs(t, "jira:PLAT-1", "jira:PLAT-2", "jira:PLAT-3"))

	require.Len(t, results, 3)
	require.NoError(t, results[0].Err)
	assert.Equal(t, "body PLAT-1", results[0].Text)
	require.Error(t, results[1].Err)
	assert.Contains(t, results[1].Err.Error(), "no such issue")
	assert.Empty(t, results[1].Text)
	require.NoError(t, results[2].Err, "one failure must not stop the rest")
	assert.Equal(t, "body PLAT-3", results[2].Text)
}

func TestFetchTimesOut(t *testing.T) {
	t.Parallel()
	fetcher := fetcherWith(t, map[string]config.TicketSystem{
		"jira": {Fetch: []string{"twg", "{key}"}, Timeout: "20ms"},
	}, func(ctx context.Context, _ []string) ([]byte, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	})

	start := time.Now()
	results := fetcher.Fetch(t.Context(), refs(t, "jira:PLAT-1"))

	require.Len(t, results, 1)
	require.Error(t, results[0].Err)
	assert.Contains(t, results[0].Err.Error(), "timed out after 20ms")
	assert.Less(t, time.Since(start), 5*time.Second)
}

func TestFetchCanceledByCaller(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	fetcher := fetcherWith(t, map[string]config.TicketSystem{
		"jira": {Fetch: []string{"twg", "{key}"}},
	}, func(ctx context.Context, _ []string) ([]byte, error) {
		cancel()
		<-ctx.Done()
		return nil, ctx.Err()
	})

	results := fetcher.Fetch(ctx, refs(t, "jira:PLAT-1"))

	require.Len(t, results, 1)
	require.Error(t, results[0].Err)
	assert.Contains(t, results[0].Err.Error(), "canceled")
}

func TestFetchTruncatesOutput(t *testing.T) {
	t.Parallel()
	fetcher := fetcherWith(t, map[string]config.TicketSystem{
		"jira": {Fetch: []string{"twg", "{key}"}, MaxBytes: 4},
	}, func(context.Context, []string) ([]byte, error) {
		return []byte("0123456789"), nil
	})

	results := fetcher.Fetch(t.Context(), refs(t, "jira:PLAT-1"))

	require.Len(t, results, 1)
	require.NoError(t, results[0].Err)
	assert.Equal(t, "0123\n[truncated at 4 bytes]\n", results[0].Text)
}

func TestTruncateKeepsOutputUnderLimitIntact(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "short", truncate("short", 10))
	assert.Equal(t, "short", truncate("short", 0), "zero means no cap once defaults applied")
}

func TestTruncateDropsPartialRune(t *testing.T) {
	t.Parallel()
	// "aé" is three bytes; cutting at two leaves half of the é.
	assert.Equal(t, "a\n[truncated at 2 bytes]\n", truncate("aé", 2))
}

func TestExecRunnerReportsStderr(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the fake command uses sh")
	}
	_, err := execRunner(t.Context(), []string{"sh", "-c", "echo 'no such issue' >&2; exit 3"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no such issue")
	assert.Contains(t, err.Error(), "exit status 3")
}

func TestExecRunnerMissingBinary(t *testing.T) {
	t.Parallel()
	_, err := execRunner(t.Context(), []string{"good-vibes-no-such-binary-for-tests"})
	require.Error(t, err)
}

func TestExecRunnerReturnsStdout(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the fake command uses sh")
	}
	out, err := execRunner(t.Context(), []string{"sh", "-c", "printf '%s' hello"})
	require.NoError(t, err)
	assert.Equal(t, "hello", string(out))
}

func TestFetchUsesRealCommand(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the fake command uses sh")
	}
	fetcher := Fetcher{Systems: map[string]config.TicketSystem{
		"fake": {Fetch: []string{"sh", "-c", "echo ticket {key}"}},
	}}

	results := fetcher.Fetch(t.Context(), refs(t, "fake:A-1"))

	require.Len(t, results, 1)
	require.NoError(t, results[0].Err)
	assert.Equal(t, "ticket A-1\n", results[0].Text)
}

func TestFetchKillsSlowRealCommand(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the fake command uses sh")
	}
	fetcher := Fetcher{Systems: map[string]config.TicketSystem{
		"fake": {Fetch: []string{"sh", "-c", "sleep 10"}, Timeout: "50ms"},
	}}

	start := time.Now()
	results := fetcher.Fetch(t.Context(), refs(t, "fake:A-1"))

	require.Len(t, results, 1)
	require.Error(t, results[0].Err)
	assert.Contains(t, results[0].Err.Error(), "timed out after 50ms")
	assert.Less(t, time.Since(start), 5*time.Second)
}

func TestFetchDefaultsAreApplied(t *testing.T) {
	t.Parallel()
	fetcher := fetcherWith(t, map[string]config.TicketSystem{
		"jira": {Fetch: []string{"twg", "{key}"}},
	}, func(context.Context, []string) ([]byte, error) {
		return []byte(strings.Repeat("x", config.DefaultTicketMaxBytes+1)), nil
	})

	results := fetcher.Fetch(t.Context(), refs(t, "jira:PLAT-1"))

	require.Len(t, results, 1)
	assert.Contains(t, results[0].Text, fmt.Sprintf("[truncated at %d bytes]", config.DefaultTicketMaxBytes))
}
