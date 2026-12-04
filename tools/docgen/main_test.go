package main

import (
	"io"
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

func TestWriteCommands(t *testing.T) {
	t.Parallel()
	var out strings.Builder
	require.NoError(t, writeCommands(&out))
	doc := out.String()

	assert.Contains(t, doc, "## Setup")
	assert.Contains(t, doc, "### `good-vibes init`")
	assert.Contains(t, doc, "### `good-vibes skills install`")
	assert.Contains(t, doc, "## Changes")
	assert.Contains(t, doc, "### `good-vibes implement`")
	assert.Contains(t, doc, "### `good-vibes watch`")
	assert.Contains(t, doc, "## Docs")
	assert.Contains(t, doc, "### `good-vibes docs area set`")
	assert.Contains(t, doc, "## Git hooks")
	assert.Contains(t, doc, "### `good-vibes hooks print`")
	assert.Contains(t, doc, "## Exit codes")
	assert.NotContains(t, doc, "### `good-vibes help`")
	assert.NotContains(t, doc, "### `good-vibes completion`")
}

func TestWriteCommandsLongHelpAndKeys(t *testing.T) {
	t.Parallel()
	var out strings.Builder
	require.NoError(t, writeCommands(&out))
	doc := out.String()

	assert.Contains(t, doc, "Checks one change, or every active change")
	assert.Contains(t, doc, "#### Dashboard keys")
	assert.Contains(t, doc, "#### Landing keys")
	assert.Contains(t, doc, "#### Landing recovery keys")
}

func TestWriteConfig(t *testing.T) {
	t.Parallel()
	src, err := os.ReadFile(filepath.Join("..", "..", defaultsPath))
	require.NoError(t, err)
	var out strings.Builder
	require.NoError(t, renderConfig(string(src), &out))
	doc := out.String()

	assert.Contains(t, doc, "## Keys")
	assert.Contains(t, doc, "| `implement.final.docs_pass` |")
	assert.Contains(t, doc, "## Verify gate")
	assert.Contains(t, doc, "## High-level docs")
	assert.Contains(t, doc, "[configuration layers](../concepts/configuration.md#layers)")
	assert.NotContains(t, doc, configKeysPlaceholder)
	assert.NotContains(t, doc, "# docgen:config")
}

func TestRunConfigRejectsArgs(t *testing.T) {
	t.Parallel()
	require.Error(t, run([]string{"config", "extra"}, strings.NewReader(""), io.Discard))
}

func TestWriteRunState(t *testing.T) {
	t.Parallel()
	var out strings.Builder
	require.NoError(t, writeRunState(&out))
	doc := out.String()

	assert.Contains(t, doc, "## The cursor")
	assert.Contains(t, doc, "| `no_change` |")
	assert.Contains(t, doc, "| `source` | Source is where the pair came from")
	assert.Contains(t, doc, "| `duration_ms` | DurationMS is the total tool run time")
	assert.Contains(t, doc, "## Status feed")
	assert.NotContains(t, doc, "{{")
}

func TestWriteDocFrontMatter(t *testing.T) {
	t.Parallel()
	var out strings.Builder
	require.NoError(t, writeDocFrontMatter(&out))
	doc := out.String()

	assert.Contains(t, doc, "| `closed` | string | yes on decision docs |")
	assert.Contains(t, doc, "| `reference` | `reference/` | none |")
	assert.Contains(t, doc, "- `hand-reference`:")
	assert.Contains(t, doc, "| `concept` | 250 | 60 |")
	assert.NotContains(t, doc, "{{")
}

func TestNewGeneratorsRejectArgs(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{
		{"run-state", "extra"},
		{"doc-front-matter", "extra"},
	} {
		require.Error(t, run(args, strings.NewReader(""), io.Discard), "%v", args)
	}
}

func TestDocBlockAndStripComment(t *testing.T) {
	t.Parallel()
	src := "before\n# docgen:config-begin\n# ## Keys\n#\n# body\n# docgen:config-end\nafter\n"
	block, err := docBlock(src, configDocBegin, configDocEnd)
	require.NoError(t, err)
	assert.Equal(t, "# ## Keys\n#\n# body\n", block)
	assert.Equal(t, "## Keys", stripComment("# ## Keys"))
	assert.Empty(t, stripComment("#"))
	assert.Equal(t, "body", stripComment("#body"))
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
