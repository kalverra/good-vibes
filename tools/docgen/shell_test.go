package main

import (
	"io"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/cli"
)

// sampleTree builds a CLI tree with one command of each shape a doc line can
// fail on. Its hooks panic, so a passing check proves nothing ran.
func sampleTree() *cobra.Command {
	root := &cobra.Command{
		Use:              "good-vibes",
		PersistentPreRun: func(*cobra.Command, []string) { panic("PersistentPreRun ran") },
	}
	boom := &cobra.Command{
		Use:  "boom",
		Args: cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error { panic("RunE ran") },
		PreRun: func(*cobra.Command, []string) {
			panic("PreRun ran")
		},
	}
	boom.Flags().Int("count", 0, "how many")
	need := &cobra.Command{
		Use:  "need",
		Args: cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error { panic("RunE ran") },
	}
	need.Flags().String("by", "", "who")
	_ = need.MarkFlagRequired("by")
	old := &cobra.Command{
		Use:        "old",
		Args:       cobra.NoArgs,
		Deprecated: "use boom",
		RunE:       func(*cobra.Command, []string) error { panic("RunE ran") },
	}
	flagged := &cobra.Command{
		Use:  "flagged",
		Args: cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error { panic("RunE ran") },
	}
	flagged.Flags().Bool("legacy", false, "the old switch")
	_ = flagged.Flags().MarkDeprecated("legacy", "use --count")
	root.AddCommand(boom, need, old, flagged)
	root.SetOut(io.Discard)
	root.SetErr(io.Discard)
	return root
}

func TestSplitShellWords(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		line string
		want []string
	}{
		{
			name: "plain words",
			line: "good-vibes commit slug --merge",
			want: []string{"good-vibes", "commit", "slug", "--merge"},
		},
		{
			name: "quotes keep spaces in one word",
			line: `good-vibes implement slug --worker "claude:opus 4"`,
			want: []string{"good-vibes", "implement", "slug", "--worker", "claude:opus 4"},
		},
		{
			name: "backslash escapes a space",
			line: `good-vibes implement my\ slug`,
			want: []string{"good-vibes", "implement", "my slug"},
		},
		{
			name: "comment ends the line",
			line: "good-vibes commit slug --merge   # write the branch",
			want: []string{"good-vibes", "commit", "slug", "--merge"},
		},
		{
			name: "a hash inside a word stays",
			line: "good-vibes sign a#b",
			want: []string{"good-vibes", "sign", "a#b"},
		},
		{
			name: "pipe ends the command",
			line: "good-vibes commit slug --per task|phase|squash",
			want: []string{"good-vibes", "commit", "slug", "--per", "task"},
		},
		{
			name: "redirect ends the command",
			line: "good-vibes check > out.txt",
			want: []string{"good-vibes", "check"},
		},
		{
			name: "a redirect file descriptor is not an argument",
			line: "good-vibes check 2>/dev/null",
			want: []string{"good-vibes", "check"},
		},
		{
			name: "a placeholder is a word, not a redirect",
			line: "good-vibes commit <slug> --merge",
			want: []string{"good-vibes", "commit", "<slug>", "--merge"},
		},
		{
			name: "an empty line has no words",
			line: "   ",
			want: nil,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, test.want, splitShellWords(test.line))
		})
	}
}

func TestSplitShellSampleJoinsContinuations(t *testing.T) {
	t.Parallel()
	sample := "good-vibes implement x \\\n  --teams <n>\n\ngit tag -d v1\n"
	lines := splitShellSample(sample)
	require.Len(t, lines, 2)
	assert.Equal(t, 1, lines[0].line)
	assert.Equal(t, []string{"good-vibes", "implement", "x", "--teams", "<n>"}, lines[0].words)
	assert.Equal(t, 4, lines[1].line)
}

func TestShellSample(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		sample string
		want   string
	}{
		{
			name:   "commit placeholders and flags",
			sample: "good-vibes commit <slug> --merge\n",
		},
		{
			name:   "typed placeholder for an int flag",
			sample: "good-vibes implement x --teams <n>\n",
		},
		{
			name:   "version flag",
			sample: "good-vibes --version\n",
		},
		{
			name:   "per takes the word before the pipe",
			sample: "good-vibes commit <slug> --per task|phase|squash\n",
		},
		{
			name:   "trailing comment",
			sample: "good-vibes commit <slug> --merge # write the branch\n",
		},
		{
			name:   "redirect",
			sample: "good-vibes check > out.txt\n",
		},
		{
			name:   "continuation",
			sample: "good-vibes implement x \\\n  --teams <n>\n",
		},
		{
			name:   "another program passes untouched",
			sample: "git tag -d v1\n",
		},
		{
			name:   "an environment prefix is not the command",
			sample: "DEBUG=1 good-vibes guide\n",
		},
		{
			name:   "a comment line passes",
			sample: "# nothing to check\n",
		},
		{
			name:   "unknown command",
			sample: "good-vibes nope\n",
			want:   `unknown command "nope"`,
		},
		{
			name:   "unknown flag",
			sample: "good-vibes docs lint --nope\n",
			want:   "unknown flag: --nope",
		},
		{
			name:   "too many arguments",
			sample: "good-vibes docs lint extra\n",
			want:   `unknown command "extra"`,
		},
		{
			name:   "bad positional count",
			sample: "good-vibes commit\n",
			want:   "accepts 1 arg(s), received 0",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			findings := shellSample(newSampleTestRoot, test.sample)
			if test.want == "" {
				assert.Empty(t, findings)
				return
			}
			require.Len(t, findings, 1)
			assert.Contains(t, findings[0], "line 1: ")
			assert.Contains(t, findings[0], test.want)
		})
	}
}

// newSampleTestRoot builds the real CLI tree, as runSampleSH does.
func newSampleTestRoot() *cobra.Command {
	return cli.New(cli.App{Version: sampleVersion})
}

func TestShellSampleNamesTheFailingLine(t *testing.T) {
	t.Parallel()
	sample := "good-vibes guide\n\ngood-vibes nope\n"
	findings := shellSample(newSampleTestRoot, sample)
	require.Len(t, findings, 1)
	assert.True(t, strings.HasPrefix(findings[0], "line 3: "), findings[0])
}

func TestShellSampleDoesNotRunCommands(t *testing.T) {
	t.Parallel()
	// The hooks in sampleTree panic, so a pass proves Find and ParseFlags
	// never reach them.
	assert.Empty(t, shellSample(sampleTree, "good-vibes boom --count <n>\n"))
}

func TestShellSampleRequiredFlag(t *testing.T) {
	t.Parallel()
	findings := shellSample(sampleTree, "good-vibes need\n")
	require.Len(t, findings, 1)
	assert.Contains(t, findings[0], `required flag(s) "by" not set`)
}

func TestShellSampleDeprecatedFlag(t *testing.T) {
	t.Parallel()
	findings := shellSample(sampleTree, "good-vibes flagged --legacy\n")
	require.Len(t, findings, 1)
	assert.Contains(t, findings[0], "--legacy")
	assert.Contains(t, findings[0], "deprecated")
}

func TestShellSampleDeprecatedCommand(t *testing.T) {
	t.Parallel()
	findings := shellSample(sampleTree, "good-vibes old\n")
	require.Len(t, findings, 1)
	assert.Contains(t, findings[0], `command "old" is deprecated`)
}

func TestRunSampleSH(t *testing.T) {
	t.Parallel()
	require.NoError(t, run([]string{"sample", "sh"}, strings.NewReader("good-vibes guide\n"), io.Discard))
	err := run([]string{"sample", "sh"}, strings.NewReader("good-vibes guide\ngood-vibes nope\n"), io.Discard)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "line 2: ")
	assert.NotContains(t, err.Error(), "docgen:")
}
