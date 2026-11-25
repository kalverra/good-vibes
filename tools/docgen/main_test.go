package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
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

func TestLeafRowsKeepsRunnableParent(t *testing.T) {
	t.Parallel()
	parent := &cobra.Command{
		Use:   "area",
		Short: "Show areas",
		RunE:  func(*cobra.Command, []string) error { return nil },
	}
	parent.AddCommand(&cobra.Command{
		Use:   "set <area>",
		Short: "Set an area",
		RunE:  func(*cobra.Command, []string) error { return nil },
	})

	rows := leafRows(parent, []string{"docs"})

	require.Len(t, rows, 2)
	assert.Contains(t, rows[0], "good-vibes docs area")
	assert.NotContains(t, rows[0], "good-vibes docs area set")
	assert.Contains(t, rows[1], "good-vibes docs area set")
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

func TestRunNames(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		args   []string
		has    []string
		hasNot []string
	}{
		{
			name:   "commands omit the binary name",
			args:   []string{"names", "commands"},
			has:    []string{"docs lint\n", "accept\n", "completion\n", "help\n"},
			hasNot: []string{"good-vibes"},
		},
		{
			name: "flags keep their dashes",
			args: []string{"names", "flags"},
			has:  []string{"--dir\n", "--in\n", "--no-pick\n", "--help\n", "--no-descriptions\n"},
		},
		{
			name: "config keys match the schema",
			args: []string{"names", "config-keys"},
			has:  []string{"docs.names.vocab.*.pattern\n", "change.dir\n"},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			var stdout strings.Builder
			require.NoError(t, run(test.args, strings.NewReader(""), &stdout))
			out := stdout.String()
			for _, want := range test.has {
				assert.Contains(t, out, want)
			}
			for _, unwanted := range test.hasNot {
				assert.NotContains(t, out, unwanted)
			}
		})
	}
}

func TestRunSampleTOML(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		sample string
		want   string
	}{
		{
			name:   "one table over the defaults",
			sample: "[implement]\nstyle = \"session\"\n",
		},
		{
			name:   "unknown setting names the key",
			sample: "[implement]\nnope = true\n",
			want:   `unknown setting "implement.nope"`,
		},
		{
			name:   "wrong type names the key",
			sample: "[implement]\nmax_rounds = \"two\"\n",
			want:   "implement.max_rounds",
		},
		{
			name:   "bad cadence names the key",
			sample: "[implement]\nreview_cadence = \"weekly\"\n",
			want:   "implement.review_cadence",
		},
		{
			name:   "syntax error names the sample line",
			sample: "[implement]\nstyle = \n",
			want:   "line 2: ",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			err := run([]string{"sample", "toml"}, strings.NewReader(test.sample), io.Discard)
			if test.want == "" {
				require.NoError(t, err)
				return
			}
			require.Error(t, err)
			assert.Contains(t, err.Error(), test.want)
			assert.NotContains(t, err.Error(), "docgen:")
		})
	}
}

func TestRunSampleTOMLIgnoresEnvironment(t *testing.T) {
	t.Setenv("GOOD_VIBES_IMPLEMENT__REVIEW_CADENCE", "weekly")
	err := run([]string{"sample", "toml"}, strings.NewReader("[implement]\nstyle = \"session\"\n"), io.Discard)
	require.NoError(t, err)
}

func TestRunSampleRejectsBadLanguage(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{
		{"sample"},
		{"sample", "toml", "sh"},
		{"sample", "ruby"},
	} {
		require.Error(t, run(args, strings.NewReader(""), io.Discard), "%v", args)
	}
}

func TestRunExample(t *testing.T) {
	t.Parallel()
	dir := filepath.Join("..", "..", "internal", "markdown")
	var stdout strings.Builder
	require.NoError(t, run([]string{"example", dir, "ExampleCodeSpans"}, strings.NewReader(""), &stdout))
	out := stdout.String()
	assert.Contains(t, out, "```go\nbody := ")
	assert.Contains(t, out, "\n```\n\n```text\nOutput:\n1: internal/cli/cli.go\n1: span that wraps\n```\n")
	assert.NotContains(t, out, "// Output:")
}

func TestRunExampleAcceptsShortName(t *testing.T) {
	t.Parallel()
	dir := filepath.Join("..", "..", "internal", "markdown")
	var long, short strings.Builder
	require.NoError(t, run([]string{"example", dir, "ExampleCodeSpans"}, strings.NewReader(""), &long))
	require.NoError(t, run([]string{"example", dir, "CodeSpans"}, strings.NewReader(""), &short))
	assert.Equal(t, long.String(), short.String())
}

func TestRunExampleRejectsUnknownName(t *testing.T) {
	t.Parallel()
	dir := filepath.Join("..", "..", "internal", "markdown")
	err := run([]string{"example", dir, "ExampleMissing"}, strings.NewReader(""), io.Discard)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "ExampleMissing")
}

func TestRunExampleRejectsMissingOutput(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	src := `package sample

import "fmt"

func ExampleNoOutput() {
	fmt.Println("hi")
}
`
	require.NoError(t, os.WriteFile(filepath.Join(dir, "sample_test.go"), []byte(src), 0o600))
	err := run([]string{"example", dir, "ExampleNoOutput"}, strings.NewReader(""), io.Discard)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "Output")
}

func TestRunExampleKeepsComments(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	src := `package sample

import "fmt"

func ExampleGreeting() {
	// Greet the reader.
	fmt.Println("hi")
	// Output:
	// hi
}
`
	require.NoError(t, os.WriteFile(filepath.Join(dir, "sample_test.go"), []byte(src), 0o600))
	var stdout strings.Builder
	require.NoError(t, run([]string{"example", dir, "ExampleGreeting"}, strings.NewReader(""), &stdout))
	assert.Contains(t, stdout.String(), "\n// Greet the reader.\n")
}

func TestRunExampleRendersEmptyOutput(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	src := `package sample

func ExampleSilent() {
	// Output:
}
`
	require.NoError(t, os.WriteFile(filepath.Join(dir, "sample_test.go"), []byte(src), 0o600))
	var stdout strings.Builder
	require.NoError(t, run([]string{"example", dir, "ExampleSilent"}, strings.NewReader(""), &stdout))
	assert.Contains(t, stdout.String(), "```text\nOutput:\n```\n")
}

func TestRunExampleRejectsBadArgs(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{
		{"example"},
		{"example", "./here"},
		{"example", "./here", "ExampleOne", "extra"},
	} {
		require.Error(t, run(args, strings.NewReader(""), io.Discard), "%v", args)
	}
}

func TestRunNamesRejectsBadVocabulary(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{
		{"names"},
		{"names", "commands", "flags"},
		{"names", "symbols"},
	} {
		require.Error(t, run(args, strings.NewReader(""), io.Discard), "%v", args)
	}
}
