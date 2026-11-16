package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/config"
)

func TestScrapeDefaults(t *testing.T) {
	t.Parallel()
	src := `
# One line about the setting.
top = "value"

[table]
# The first line.
# The second line.
key = 5
other = ["a", "b"]

# A quoted empty string.
empty = ""
`
	rows := scrapeDefaults(src)
	assert.Equal(t, keyRow{Key: "top", Default: "value", Meaning: "One line about the setting."}, rows["top"])
	assert.Equal(t, "The first line. The second line.", rows["table.key"].Meaning)
	assert.Equal(t, "5", rows["table.key"].Default)
	assert.Equal(t, `["a", "b"]`, rows["table.other"].Default)
	assert.Equal(t, `""`, rows["table.empty"].Default)
}

func TestKeyPattern(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "tickets.*.fetch", keyPattern("tickets.<system>.fetch"))
	assert.Equal(t, "harness.*.tiers.*", keyPattern("harness.<name>.tiers.<tier>"))
	assert.Equal(t, "docs.root", keyPattern("docs.root"))
}

func TestCovers(t *testing.T) {
	t.Parallel()
	assert.True(t, covers("tickets.<system>.fetch", "tickets.*.fetch"))
	assert.True(t, covers("implement.profiles.<name>.*", "implement.profiles.*.final.verify.checks"))
	assert.False(t, covers("implement.profiles.<name>.*", "implement.profile"))
	assert.False(t, covers("tickets.<system>.fetch", "tickets.*.url"))
}

func TestBuildKeyRows(t *testing.T) {
	t.Parallel()
	src, err := os.ReadFile(filepath.Join("..", "..", defaultsPath))
	require.NoError(t, err)
	keys, err := config.Keys()
	require.NoError(t, err)
	rows, err := buildKeyRows(string(src), keys)
	require.NoError(t, err)
	require.NotEmpty(t, rows)
	for _, row := range rows {
		assert.NotEmpty(t, row.Key)
		assert.NotEmpty(t, row.Meaning, row.Key)
	}
}

func TestBuildKeyRowsReportsMissingKey(t *testing.T) {
	t.Parallel()
	_, err := buildKeyRows("top = 1\n", []string{"top", "missing"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "missing")
}

func TestBuildKeyRowsReportsUnusedExtra(t *testing.T) {
	t.Parallel()
	src := `
top = 1

` + extraBegin + `
tickets.<system>.fetch | [] | arg
` + extraEnd
	_, err := buildKeyRows(src, []string{"top"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "tickets.<system>.fetch")
}

func TestCommandRows(t *testing.T) {
	t.Parallel()
	setup, err := commandRows("setup")
	require.NoError(t, err)
	joined := strings.Join(setup, "\n")
	assert.Contains(t, joined, "| `good-vibes init")
	assert.Contains(t, joined, "| `good-vibes skills install")
	assert.NotContains(t, joined, "good-vibes docs list")
	assert.NotContains(t, joined, "good-vibes hooks print")

	changes, err := commandRows("changes")
	require.NoError(t, err)
	joined = strings.Join(changes, "\n")
	assert.Contains(t, joined, "good-vibes implement")
	assert.Contains(t, joined, "good-vibes watch")
	assert.Contains(t, joined, "good-vibes accept <slug> --by <names> [--in <url>]")

	hooks, err := commandRows("hooks")
	require.NoError(t, err)
	assert.Len(t, hooks, 1)
	assert.Contains(t, hooks[0], "good-vibes hooks print")

	_, err = commandRows("nope")
	require.Error(t, err)
}
