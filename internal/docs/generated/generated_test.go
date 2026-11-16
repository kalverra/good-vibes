package generated_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/docs"
	"github.com/kalverra/good-vibes/internal/docs/generated"
	"github.com/kalverra/good-vibes/internal/fsx"
)

// scanOf builds a docs scan for the named project-relative files.
func scanOf(root string, rels ...string) docs.Scan {
	scan := docs.Scan{ProjectDir: root}
	for _, rel := range rels {
		scan.Docs = append(scan.Docs, &docs.Doc{Path: filepath.Join(root, rel), Rel: rel})
	}
	return scan
}

// writeDoc writes docs/a.md into a temp project.
func writeDoc(t *testing.T, root, content string) {
	t.Helper()
	require.NoError(t, fsx.WriteFile(filepath.Join(root, "docs/a.md"), []byte(content)))
}

// generator is one fake generator table.
func generator(run ...string) config.Generated {
	return config.Generated{Run: run}
}

func TestFindRegions(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeDoc(t, root, `# A

<!-- good-vibes:generated one -->
row 1
row 2
<!-- good-vibes:end one -->

Prose.

<!-- good-vibes:generated two -->
<!-- good-vibes:end two -->
`)
	cfg := map[string]config.Generated{
		"one": generator("true"),
		"two": generator("true"),
	}

	regions, problems := generated.Find(scanOf(root, "docs/a.md"), cfg)

	require.Empty(t, problems)
	require.Len(t, regions, 2)
	assert.Equal(t, "one", regions[0].Name)
	assert.Equal(t, "docs/a.md", regions[0].Path)
	assert.Equal(t, 3, regions[0].StartLine)
	assert.Equal(t, 6, regions[0].EndLine)
	assert.Equal(t, "row 1\nrow 2\n", regions[0].Body)
	assert.Equal(t, "two", regions[1].Name)
	assert.Equal(t, 10, regions[1].StartLine)
	assert.Equal(t, 11, regions[1].EndLine)
	assert.Empty(t, regions[1].Body)
}

func TestFindProblems(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		content  string
		cfg      map[string]config.Generated
		want     []string
		wantWarn bool
	}{
		{
			name:    "unclosed region",
			content: "<!-- good-vibes:generated one -->\nbody\n",
			cfg:     map[string]config.Generated{"one": generator("true")},
			want:    []string{`region "one" is never closed`},
		},
		{
			name:    "end without start",
			content: "<!-- good-vibes:end one -->\n",
			cfg:     map[string]config.Generated{"one": generator("true")},
			want:    []string{"end marker has no start marker"},
		},
		{
			name: "nested start",
			content: "<!-- good-vibes:generated one -->\n" +
				"<!-- good-vibes:generated two -->\n" +
				"<!-- good-vibes:end two -->\n",
			cfg: map[string]config.Generated{
				"one": generator("true"),
				"two": generator("true"),
			},
			want: []string{`region "two" opens before region "one" is closed`},
		},
		{
			name: "duplicate name",
			content: "<!-- good-vibes:generated one -->\n" +
				"<!-- good-vibes:end one -->\n" +
				"<!-- good-vibes:generated one -->\n" +
				"<!-- good-vibes:end one -->\n",
			cfg:  map[string]config.Generated{"one": generator("true")},
			want: []string{`region "one" is already defined at docs/a.md:1`},
		},
		{
			name: "mismatched end",
			content: "<!-- good-vibes:generated one -->\n" +
				"<!-- good-vibes:end two -->\n",
			cfg: map[string]config.Generated{
				"one": generator("true"),
				"two": generator("true"),
			},
			want: []string{`end marker names "two" but region "one" is open`},
		},
		{
			name:    "bad name",
			content: "<!-- good-vibes:generated One -->\n<!-- good-vibes:end One -->\n",
			cfg:     map[string]config.Generated{},
			want:    []string{`region name "One" must use lowercase letters, digits, and hyphens`},
		},
		{
			name:     "name without table",
			content:  "<!-- good-vibes:generated one -->\n<!-- good-vibes:end one -->\n",
			cfg:      map[string]config.Generated{"other": generator("true")},
			want:     []string{`region "one" has no docs.generated.one table`},
			wantWarn: true,
		},
		{
			name:     "unused generator",
			content:  "# no regions\n",
			cfg:      map[string]config.Generated{"one": generator("true")},
			want:     []string{`generator "one" is configured but no doc region uses it`},
			wantWarn: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			writeDoc(t, root, tt.content)

			_, problems := generated.Find(scanOf(root, "docs/a.md"), tt.cfg)

			require.NotEmpty(t, problems)
			messages := make([]string, 0, len(problems))
			for _, problem := range problems {
				messages = append(messages, problem.Message)
			}
			for _, want := range tt.want {
				assert.Contains(t, strings.Join(messages, "\n"), want)
			}
			if tt.wantWarn {
				found := false
				for _, problem := range problems {
					if problem.Severity == docs.SeverityWarn {
						found = true
					}
				}
				assert.True(t, found, "expected a warning among %v", problems)
			}
		})
	}
}

func TestFindIgnoresMarkersInCode(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeDoc(t, root, "# Doc\n\n"+
		"```markdown\n"+
		"<!-- good-vibes:generated one -->\n"+
		"<!-- good-vibes:end one -->\n"+
		"```\n"+
		"\n"+
		"    <!-- good-vibes:generated one -->\n"+
		"    <!-- good-vibes:end one -->\n")
	cfg := map[string]config.Generated{"one": generator("true")}

	regions, problems := generated.Find(scanOf(root, "docs/a.md"), cfg)

	assert.Empty(t, regions, "a marker in a code fence or indented block is an example")
	require.Len(t, problems, 1, "the example leaves the generator unused")
	assert.Equal(t, docs.SeverityWarn, problems[0].Severity)
}

func TestFindEndMarkerInsideARegionBody(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeDoc(t, root, "<!-- good-vibes:generated one -->\n```\n<!-- good-vibes:end one -->\n")
	cfg := map[string]config.Generated{"one": generator("true")}

	regions, problems := generated.Find(scanOf(root, "docs/a.md"), cfg)

	require.Empty(t, problems)
	require.Len(t, regions, 1, "a fence in the body does not hide the end marker")
	assert.Equal(t, "```\n", regions[0].Body)
}

func TestRenderSharesOneRun(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeDoc(t, root, `<!-- good-vibes:generated one -->
<!-- good-vibes:end one -->
<!-- good-vibes:generated two -->
<!-- good-vibes:end two -->
`)
	cfg := map[string]config.Generated{
		"one": generator("sh", "-c", "echo run >> runs.txt; echo body"),
		"two": generator("sh", "-c", "echo run >> runs.txt; echo body"),
	}
	regions, problems := generated.Find(scanOf(root, "docs/a.md"), cfg)
	require.Empty(t, problems)
	require.Len(t, regions, 2)

	results, err := generated.Render(t.Context(), root, cfg, regions)

	require.NoError(t, err)
	require.Len(t, results, 2)
	for _, result := range results {
		require.NoError(t, result.Err)
		assert.Equal(t, "body\n", result.Expected)
		assert.True(t, result.Outdated(), "an empty region differs from the generator")
	}
	runs, err := os.ReadFile(filepath.Join(root, "runs.txt")) //nolint:gosec // test fixture path
	require.NoError(t, err)
	assert.Equal(t, 1, strings.Count(string(runs), "run"),
		"two regions with one command run it once")
}

func TestRenderDistinctArguments(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeDoc(t, root, `<!-- good-vibes:generated one -->
<!-- good-vibes:end one -->
<!-- good-vibes:generated two -->
<!-- good-vibes:end two -->
`)
	cfg := map[string]config.Generated{
		"one": generator("sh", "-c", "echo one"),
		"two": generator("sh", "-c", "echo two"),
	}
	regions, problems := generated.Find(scanOf(root, "docs/a.md"), cfg)
	require.Empty(t, problems)

	results, err := generated.Render(t.Context(), root, cfg, regions)

	require.NoError(t, err)
	require.Len(t, results, 2)
	assert.Equal(t, "one\n", results[0].Expected)
	assert.Equal(t, "two\n", results[1].Expected)
}

func TestRenderFailureKeepsStderrTail(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeDoc(t, root, "<!-- good-vibes:generated one -->\n"+
		"<!-- good-vibes:end one -->\n")
	cfg := map[string]config.Generated{
		"one": generator("sh", "-c", "echo boom >&2; exit 3"),
	}
	regions, problems := generated.Find(scanOf(root, "docs/a.md"), cfg)
	require.Empty(t, problems)

	results, err := generated.Render(t.Context(), root, cfg, regions)

	require.NoError(t, err)
	require.Len(t, results, 1)
	require.Error(t, results[0].Err)
	assert.Contains(t, results[0].Err.Error(), "failed")
	assert.Contains(t, results[0].Err.Error(), "boom")

	problems = generated.Compare(results)
	require.Len(t, problems, 1)
	assert.Equal(t, docs.SeverityError, problems[0].Severity)
	assert.Contains(t, problems[0].Message, `region "one" could not render`)
}

func TestRenderTimeout(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeDoc(t, root, "<!-- good-vibes:generated one -->\n"+
		"<!-- good-vibes:end one -->\n")
	cfg := map[string]config.Generated{
		"one": {Run: []string{"sh", "-c", "sleep 5"}, Timeout: "100ms"},
	}
	regions, problems := generated.Find(scanOf(root, "docs/a.md"), cfg)
	require.Empty(t, problems)

	results, err := generated.Render(t.Context(), root, cfg, regions)

	require.NoError(t, err)
	require.Len(t, results, 1)
	require.Error(t, results[0].Err)
	assert.Contains(t, results[0].Err.Error(), "timed out after 100ms")
}

func TestNormalizeIgnoresTrailingSpace(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeDoc(t, root, "<!-- good-vibes:generated one -->\n"+
		"row one   \n"+
		"row two\t\n"+
		"\n"+
		"<!-- good-vibes:end one -->\n")
	cfg := map[string]config.Generated{"one": generator("true")}
	regions, problems := generated.Find(scanOf(root, "docs/a.md"), cfg)
	require.Empty(t, problems)
	require.Len(t, regions, 1)

	result := generated.Result{Region: regions[0], Expected: "row one\nrow two\n"}

	assert.False(t, result.Outdated())
	assert.Empty(t, generated.Compare([]generated.Result{result}))
}

func TestCompareReportsDrift(t *testing.T) {
	t.Parallel()
	region := generated.Region{
		Name:      "one",
		Path:      "docs/a.md",
		File:      "/tmp/a.md",
		StartLine: 7,
		Body:      "old\n",
	}
	problems := generated.Compare([]generated.Result{{
		Region:   region,
		Expected: "new\n",
	}})

	require.Len(t, problems, 1)
	assert.Equal(t, docs.SeverityError, problems[0].Severity)
	assert.Equal(t, 7, problems[0].Line)
	assert.Contains(t, problems[0].Message, `region "one" is out of date`)
	assert.Contains(t, problems[0].Message, "good-vibes docs generate one")
}

func TestWriteLeavesBytesOutsideMarkers(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	before := "# A  \n\nProse with trailing space.   \n\n"
	after := "\nMore prose.\t\n\n"
	writeDoc(t, root, before+
		"<!-- good-vibes:generated one -->\n"+
		"stale\n"+
		"<!-- good-vibes:end one -->\n"+
		after)
	cfg := map[string]config.Generated{"one": generator("sh", "-c", "echo fresh")}
	regions, problems := generated.Find(scanOf(root, "docs/a.md"), cfg)
	require.Empty(t, problems)
	results, err := generated.Render(t.Context(), root, cfg, regions)
	require.NoError(t, err)
	require.Len(t, results, 1)

	changed, err := generated.Write(results)

	require.NoError(t, err)
	assert.Equal(t, []string{"docs/a.md"}, changed)
	content, err := os.ReadFile(filepath.Join(root, "docs/a.md")) //nolint:gosec // test fixture path
	require.NoError(t, err)
	assert.Equal(t, before+
		"<!-- good-vibes:generated one -->\n"+
		"fresh\n"+
		"<!-- good-vibes:end one -->\n"+
		after, string(content))

	changed, err = generated.Write(results)
	require.NoError(t, err)
	assert.Empty(t, changed, "a second write finds nothing to change")
}

func TestWriteRefusesAStaleSnapshot(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeDoc(t, root, "<!-- good-vibes:generated one -->\n"+
		"stale\n"+
		"<!-- good-vibes:end one -->\n")
	cfg := map[string]config.Generated{"one": generator("sh", "-c", "echo fresh")}
	regions, problems := generated.Find(scanOf(root, "docs/a.md"), cfg)
	require.Empty(t, problems)
	results, err := generated.Render(t.Context(), root, cfg, regions)
	require.NoError(t, err)
	require.NoError(t, fsx.WriteFile(filepath.Join(root, "docs/a.md"),
		[]byte("<!-- good-vibes:generated one -->\nedited\n<!-- good-vibes:end one -->\n")))

	_, err = generated.Write(results)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "changed on disk")
}

func TestWritePreservesCRLF(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeDoc(t, root, "Prose.\r\n"+
		"<!-- good-vibes:generated one -->\r\n"+
		"stale\r\n"+
		"<!-- good-vibes:end one -->\r\n")
	cfg := map[string]config.Generated{"one": generator("sh", "-c", "printf 'fresh\\nnext\\n'")}
	regions, problems := generated.Find(scanOf(root, "docs/a.md"), cfg)
	require.Empty(t, problems)
	results, err := generated.Render(t.Context(), root, cfg, regions)
	require.NoError(t, err)

	_, err = generated.Write(results)

	require.NoError(t, err)
	content, err := os.ReadFile(filepath.Join(root, "docs/a.md")) //nolint:gosec // test fixture path
	require.NoError(t, err)
	assert.Equal(t, "Prose.\r\n"+
		"<!-- good-vibes:generated one -->\r\n"+
		"fresh\r\nnext\r\n"+
		"<!-- good-vibes:end one -->\r\n", string(content))
}
