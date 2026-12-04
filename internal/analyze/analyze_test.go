package analyze

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/orchestrate"
)

// updateGolden rewrites the analysis goldens instead of comparing them.
var updateGolden = flag.Bool("update", false, "update analysis golden files")

var fixedNow = time.Date(2026, 11, 5, 12, 0, 0, 0, time.UTC)

const fixtureProject = "testdata/project"

func fixtureStore() *orchestrate.Store {
	return orchestrate.NewStore(fixtureProject)
}

// fixtureConfig loads the fixture project's config without the user layer, so
// the inventory tests are independent of the machine.
func fixtureConfig(t *testing.T) config.Config {
	t.Helper()
	loaded, err := config.Load(config.Options{
		Dir:            fixtureProject,
		UserConfigPath: filepath.Join(t.TempDir(), "no-user-config.toml"),
		Environ:        []string{},
	})
	require.NoError(t, err)
	return loaded.Config
}

func buildFixture(t *testing.T, opts Options) Digest {
	t.Helper()
	if opts.Now.IsZero() {
		opts.Now = fixedNow
	}
	opts.ProjectDir = fixtureProject
	opts.Config = fixtureConfig(t)
	digest, err := Build(fixtureStore(), opts)
	require.NoError(t, err)
	return digest
}

func digestJSON(t *testing.T, digest Digest) string {
	t.Helper()
	content, err := json.MarshalIndent(digest, "", "  ")
	require.NoError(t, err)
	return string(append(content, '\n'))
}

func TestBuildGoldenJSON(t *testing.T) {
	t.Parallel()

	digest := buildFixture(t, Options{})
	got := digestJSON(t, digest)

	path := filepath.Join("testdata", "digest.golden.json")
	if *updateGolden {
		require.NoError(t, os.WriteFile(path, []byte(got), 0o600))
		return
	}
	want, err := os.ReadFile(path) //nolint:gosec // fixed golden path
	require.NoError(t, err)
	assert.Equal(t, string(want), got)
}

func TestBuildGoldenText(t *testing.T) {
	t.Parallel()

	digest := buildFixture(t, Options{})
	var out bytes.Buffer
	require.NoError(t, WriteText(&out, digest))

	path := filepath.Join("testdata", "text.golden.txt")
	if *updateGolden {
		require.NoError(t, os.WriteFile(path, out.Bytes(), 0o600))
		return
	}
	want, err := os.ReadFile(path) //nolint:gosec // fixed golden path
	require.NoError(t, err)
	assert.Equal(t, string(want), out.String())
}

func TestBuildIsStable(t *testing.T) {
	t.Parallel()

	first := digestJSON(t, buildFixture(t, Options{}))
	for range 3 {
		assert.Equal(t, first, digestJSON(t, buildFixture(t, Options{})), "the digest is byte-identical across builds")
	}

	var firstText bytes.Buffer
	require.NoError(t, WriteText(&firstText, buildFixture(t, Options{})))
	for range 3 {
		var nextText bytes.Buffer
		require.NoError(t, WriteText(&nextText, buildFixture(t, Options{})))
		assert.Equal(t, firstText.String(), nextText.String(), "the text view is byte-identical across builds")
	}
}

func TestBuildWindow(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		opts     Options
		wantRuns int
	}{
		{
			name:     "since three days keeps the two newest",
			opts:     Options{Since: 3 * 24 * time.Hour},
			wantRuns: 2,
		},
		{
			name:     "change keeps one slug",
			opts:     Options{Change: "legacy-change"},
			wantRuns: 1,
		},
		{
			name:     "runs keeps the newest two",
			opts:     Options{Limit: 2},
			wantRuns: 2,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			digest := buildFixture(t, test.opts)
			assert.Equal(t, test.wantRuns, digest.Window.Runs)
			assert.Equal(t, test.wantRuns, digest.Coverage.Runs)
			if test.opts.Since > 0 {
				assert.NotEmpty(t, digest.Window.Since)
				assert.NotEmpty(t, digest.Window.Until)
			}
		})
	}
}

func TestBuildRecurrenceLine(t *testing.T) {
	t.Parallel()

	digest := buildFixture(t, Options{})
	recurring := recurringClusters(digest)
	require.Len(t, recurring, 1)
	assert.Equal(t, 4, recurring[0].Count)
	assert.Equal(t, 3, recurring[0].Runs)
	assert.Equal(t, 1, recurring[0].RepeatedNextRound)

	var small Cluster
	for _, cluster := range digest.Clusters {
		if cluster.Count == 2 {
			small = cluster
			break
		}
	}
	require.NotZero(t, small.Count)
	assert.False(t, small.Recurring, "two findings in one run are not recurring")

	higher := buildFixture(t, Options{MinCount: 5})
	assert.Empty(t, recurringClusters(higher), "--min-count moves the line")

	strictRuns := buildFixture(t, Options{MinRuns: 4})
	assert.Empty(t, recurringClusters(strictRuns), "--min-runs moves the line")

	looser := buildFixture(t, Options{MinCount: 2, MinRuns: 1})
	assert.Len(t, recurringClusters(looser), 2, "a lower line makes the one-run pair recurring")
}

func TestBuildCoverage(t *testing.T) {
	t.Parallel()

	digest := buildFixture(t, Options{})
	assert.Equal(t, 4, digest.Coverage.Runs)
	assert.Equal(t, 4, digest.Coverage.RunsWithFindings)
	assert.Equal(t, 2, digest.Coverage.RunsWithVerifyLogs)
	assert.Equal(t, 4, digest.Coverage.RunsWithTaskTiming)
	assert.Equal(t, 9, digest.Coverage.ReviewFiles)
	assert.Equal(t, 9, digest.Coverage.Findings)
	assert.Equal(t, 1, digest.Coverage.Unreadable)
	assert.Equal(t, []string{"20261104-090000-corrupt-change/review-t1-r1-1.md"}, digest.Coverage.UnreadableFiles)
}

func TestBuildCountsEveryFinalRound(t *testing.T) {
	t.Parallel()

	project := t.TempDir()
	runID := "20261101-090000-final-rounds"
	dir := filepath.Join(project, ".good-vibes", "runs", runID)
	require.NoError(t, os.MkdirAll(dir, 0o750))
	state := `{"id":"` + runID + `","slug":"final-rounds","started":"2026-11-01T09:00:00Z",` +
		`"updated":"2026-11-01T09:30:00Z"}`
	require.NoError(t, os.WriteFile(filepath.Join(dir, "state.json"), []byte(state), 0o600))

	const finding = "- [Correctness] internal/api/server.go:42 — Handler ignores a write error. Fix: return it.\n"
	for _, name := range []string{"final-review-r1-1.md", "final-review-r2-1.md"} {
		verdict := "---\nverdict: changes\nreviewer: claude@sonnet\n---\n\n## Bad\n\n" + finding
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(verdict), 0o600))
	}

	digest, err := Build(orchestrate.NewStore(project), Options{Now: fixedNow, ProjectDir: project})
	require.NoError(t, err)
	assert.Equal(t, 2, digest.Coverage.ReviewFiles, "coverage counts each final round's file")
	assert.Equal(t, 2, digest.Coverage.Findings)
	require.Len(t, digest.Clusters, 1)
	assert.Equal(t, 1, digest.Clusters[0].RepeatedNextRound, "the round-1 final finding came back in round 2")
}

func TestBuildCountsDocsPassFindingsApart(t *testing.T) {
	t.Parallel()

	project := t.TempDir()
	runID := "20261101-090000-docs-pass"
	dir := filepath.Join(project, ".good-vibes", "runs", runID)
	require.NoError(t, os.MkdirAll(dir, 0o750))
	state := `{"id":"` + runID + `","slug":"docs-pass","started":"2026-11-01T09:00:00Z",` +
		`"updated":"2026-11-01T09:30:00Z"}`
	require.NoError(t, os.WriteFile(filepath.Join(dir, "state.json"), []byte(state), 0o600))

	files := map[string]string{
		"final-review-r1-1.md": "---\nverdict: changes\nreviewer: claude@sonnet\n---\n\n## Bad\n\n" +
			"- [Correctness] internal/api/server.go:42 — Handler drops a write error. Fix: return it.\n",
		"final-docs-r1.md": "---\nverdict: changes\nreviewer: docs:claude@sonnet\n---\n\n## Bad\n\n" +
			"- [Docs] docs/concepts/api.md — Says the gateway retries; it now fails fast. Fix: update the retry paragraph.\n",
	}
	for name, verdict := range files {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(verdict), 0o600))
	}

	digest, err := Build(orchestrate.NewStore(project), Options{Now: fixedNow, ProjectDir: project, Full: true})
	require.NoError(t, err)
	assert.Equal(t, 2, digest.Coverage.ReviewFiles)
	assert.Equal(t, 2, digest.Coverage.Findings)

	var docsFinding *Finding
	for _, cluster := range digest.Clusters {
		for i := range cluster.Findings {
			if strings.HasSuffix(cluster.Findings[i].File, "final-docs-r1.md") {
				docsFinding = &cluster.Findings[i]
			}
		}
	}
	require.NotNil(t, docsFinding, "the docs pass verdict is a review file analyze reads")
	assert.Equal(t, scopeFinal, docsFinding.Scope)
	assert.Equal(t, 1, docsFinding.Round)
	assert.Equal(t, "docs:claude@sonnet", docsFinding.Reviewer)
	assert.Equal(t, "Docs", docsFinding.Category)
}

func TestBuildWithoutRuns(t *testing.T) {
	t.Parallel()

	digest, err := Build(orchestrate.NewStore(t.TempDir()), Options{Now: fixedNow})
	require.NoError(t, err)
	assert.Zero(t, digest.Coverage.Runs)
	assert.Empty(t, digest.Clusters)
}

func TestParseSince(t *testing.T) {
	t.Parallel()

	tests := []struct {
		value string
		want  time.Duration
		bad   bool
	}{
		{value: "", want: 0},
		{value: "30d", want: 30 * 24 * time.Hour},
		{value: "2w", want: 14 * 24 * time.Hour},
		{value: "12h", want: 12 * time.Hour},
		{value: "-1h", bad: true},
		{value: "30", bad: true},
		{value: "soon", bad: true},
	}
	for _, test := range tests {
		t.Run(test.value, func(t *testing.T) {
			t.Parallel()
			got, err := ParseSince(test.value)
			if test.bad {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, test.want, got)
		})
	}
}

// recurringClusters returns the clusters the recurrence line holds.
func recurringClusters(digest Digest) []Cluster {
	var recurring []Cluster
	for _, cluster := range digest.Clusters {
		if cluster.Recurring {
			recurring = append(recurring, cluster)
		}
	}
	return recurring
}
