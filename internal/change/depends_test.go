package change_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/docs"
	"github.com/kalverra/good-vibes/internal/fsx"
)

type activeChange struct {
	slug    string
	status  change.Status
	depends []string
}

func writeChange(t *testing.T, store *change.Store, slug string, status change.Status, depends ...string) {
	t.Helper()
	var b strings.Builder
	fmt.Fprintf(&b, "---\nslug: %s\nstatus: %s\ncreated: 2026-10-28\n", slug, status)
	if len(depends) > 0 {
		fmt.Fprintf(&b, "depends_on: [%s]\n", strings.Join(depends, ", "))
	}
	b.WriteString("---\n# Title\n")
	_, err := store.Create(slug, []byte(b.String()))
	require.NoError(t, err)
}

func writeADRs(t *testing.T, dir string, slugs ...string) {
	t.Helper()
	require.NoError(t, fsx.MkdirAll(dir))
	for _, slug := range slugs {
		require.NoError(t, fsx.WriteFile(filepath.Join(dir, slug+".md"), []byte("# Decision\n")))
	}
}

func TestDependenciesResolve(t *testing.T) {
	t.Parallel()
	type testCase struct {
		name      string
		active    []activeChange
		adrs      []string
		decisions bool
		depends   []string
		want      []change.Dependency
		met       []bool
	}
	tests := []testCase{
		{name: "no dependencies", want: []change.Dependency{}, met: []bool{}},
		{
			name:      "closed by ADR",
			adrs:      []string{"dep"},
			decisions: true,
			depends:   []string{"dep"},
			want:      []change.Dependency{{Slug: "dep", Closed: true}},
			met:       []bool{true},
		},
		{
			name:      "missing slug",
			decisions: true,
			depends:   []string{"ghost"},
			want:      []change.Dependency{{Slug: "ghost"}},
			met:       []bool{false},
		},
		{
			name:      "active folder wins over stale ADR",
			active:    []activeChange{{slug: "dep", status: change.StatusDesigned}},
			adrs:      []string{"dep"},
			decisions: true,
			depends:   []string{"dep"},
			want:      []change.Dependency{{Slug: "dep", Status: change.StatusDesigned}},
			met:       []bool{false},
		},
		{
			name:   "no decision doc type keeps active changes",
			active: []activeChange{{slug: "live", status: change.StatusDesigned}},
			adrs:   []string{"closed"},
			depends: []string{
				"live",
				"closed",
			},
			want: []change.Dependency{
				{Slug: "live", Status: change.StatusDesigned},
				{Slug: "closed"},
			},
			met: []bool{false, false},
		},
		{
			name: "list order",
			active: []activeChange{
				{slug: "alpha", status: change.StatusDesigned},
				{slug: "zebra", status: change.StatusDone},
			},
			decisions: true,
			depends:   []string{"zebra", "alpha"},
			want: []change.Dependency{
				{Slug: "zebra", Status: change.StatusDone},
				{Slug: "alpha", Status: change.StatusDesigned},
			},
			met: []bool{true, false},
		},
	}
	for _, status := range change.AllStatuses() {
		tests = append(tests, testCase{
			name:      "active " + string(status),
			active:    []activeChange{{slug: "dep", status: status}},
			decisions: true,
			depends:   []string{"dep"},
			want:      []change.Dependency{{Slug: "dep", Status: status}},
			met:       []bool{status == change.StatusDone},
		})
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			store := change.NewStore(t.TempDir())
			for _, active := range tt.active {
				writeChange(t, store, active.slug, active.status, active.depends...)
			}
			decisions := docs.Decisions{}
			if tt.decisions {
				decisions = docs.Decisions{Root: filepath.Join(t.TempDir(), "decisions")}
				writeADRs(t, decisions.Root, tt.adrs...)
			}
			deps := change.NewDependencies(store, decisions)

			got, err := deps.Resolve(change.Meta{Slug: "demo", DependsOn: tt.depends})
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
			require.Len(t, got, len(tt.met))
			for i, dep := range got {
				assert.Equal(t, tt.met[i], dep.Met(), "Met for %s", dep.Slug)
			}
		})
	}
}

func TestDependenciesUnmet(t *testing.T) {
	t.Parallel()
	store := change.NewStore(t.TempDir())
	writeChange(t, store, "finished", change.StatusDone)
	writeChange(t, store, "waiting", change.StatusDesigned)
	decisions := docs.Decisions{Root: filepath.Join(t.TempDir(), "decisions")}
	writeADRs(t, decisions.Root, "closed")
	deps := change.NewDependencies(store, decisions)
	meta := change.Meta{Slug: "demo", DependsOn: []string{"finished", "waiting", "closed", "ghost"}}

	got, err := deps.Unmet(meta)
	require.NoError(t, err)
	assert.Equal(t, []change.Dependency{
		{Slug: "waiting", Status: change.StatusDesigned},
		{Slug: "ghost"},
	}, got)
}

func TestDependenciesProblems(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		active    []activeChange
		adrs      []string
		decisions bool
		slug      string
		depends   []string
		want      []string
	}{
		{
			name:      "clean",
			active:    []activeChange{{slug: "dep", status: change.StatusDesigned}},
			decisions: true,
			slug:      "demo",
			depends:   []string{"dep"},
		},
		{
			name:      "bad slug",
			decisions: true,
			slug:      "demo",
			depends:   []string{"Bad_Slug"},
			want:      []string{`depends_on entry "Bad_Slug" is not a valid change slug`},
		},
		{
			name:      "duplicate",
			active:    []activeChange{{slug: "dep", status: change.StatusDesigned}},
			decisions: true,
			slug:      "demo",
			depends:   []string{"dep", "dep"},
			want:      []string{`depends_on lists "dep" twice`},
		},
		{
			name:      "self",
			decisions: true,
			slug:      "demo",
			depends:   []string{"demo"},
			want:      []string{`change "demo" depends on itself`},
		},
		{
			name:      "missing",
			decisions: true,
			slug:      "demo",
			depends:   []string{"ghost"},
			want:      []string{`depends_on names missing change "ghost"`},
		},
		{
			name: "two change cycle",
			active: []activeChange{
				{slug: "a", status: change.StatusDesigned, depends: []string{"b"}},
				{slug: "b", status: change.StatusDesigned, depends: []string{"a"}},
			},
			decisions: true,
			slug:      "a",
			depends:   []string{"b"},
			want:      []string{"a -> b -> a"},
		},
		{
			name: "three change cycle",
			active: []activeChange{
				{slug: "a", status: change.StatusDesigned, depends: []string{"b"}},
				{slug: "b", status: change.StatusDesigned, depends: []string{"c"}},
				{slug: "c", status: change.StatusDesigned, depends: []string{"a"}},
			},
			decisions: true,
			slug:      "a",
			depends:   []string{"b"},
			want:      []string{"a -> b -> c -> a"},
		},
		{
			name:      "rejected",
			active:    []activeChange{{slug: "dep", status: change.StatusRejected}},
			decisions: true,
			slug:      "demo",
			depends:   []string{"dep"},
			want:      []string{`change "demo" depends on rejected change "dep"`},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			store := change.NewStore(t.TempDir())
			for _, active := range tt.active {
				writeChange(t, store, active.slug, active.status, active.depends...)
			}
			decisions := docs.Decisions{}
			if tt.decisions {
				decisions = docs.Decisions{Root: filepath.Join(t.TempDir(), "decisions")}
				writeADRs(t, decisions.Root, tt.adrs...)
			}
			deps := change.NewDependencies(store, decisions)

			got, err := deps.Problems(tt.slug, change.Meta{Slug: tt.slug, DependsOn: tt.depends})
			require.NoError(t, err)
			require.Len(t, got, len(tt.want))
			for i, want := range tt.want {
				assert.Contains(t, got[i], want)
			}
		})
	}
}

func TestDependenciesResolveNestedADR(t *testing.T) {
	t.Parallel()
	store := change.NewStore(t.TempDir())
	decisions := docs.Decisions{Root: filepath.Join(t.TempDir(), "decisions")}
	require.NoError(t, fsx.WriteFile(
		filepath.Join(decisions.Root, "docs", "replaced", "dep.md"),
		[]byte("# Decision\n"),
	))
	deps := change.NewDependencies(store, decisions)

	got, err := deps.Resolve(change.Meta{Slug: "demo", DependsOn: []string{"dep"}})
	require.NoError(t, err)
	assert.Equal(t, []change.Dependency{{Slug: "dep", Closed: true}}, got)
}

func TestDependenciesResolveDuplicateADR(t *testing.T) {
	t.Parallel()
	store := change.NewStore(t.TempDir())
	decisions := docs.Decisions{Root: filepath.Join(t.TempDir(), "decisions")}
	for _, rel := range []string{"dep.md", "docs/dep.md"} {
		require.NoError(t, fsx.WriteFile(
			filepath.Join(decisions.Root, filepath.FromSlash(rel)),
			[]byte("# Decision\n"),
		))
	}
	deps := change.NewDependencies(store, decisions)

	_, err := deps.Resolve(change.Meta{Slug: "demo", DependsOn: []string{"dep"}})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "more than one place")
}

func TestReplacesProblems(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		adrs      []string
		decisions bool
		slug      string
		replaces  []string
		want      []string
	}{
		{
			name:      "nested ADR",
			adrs:      []string{"docs/replaced/old.md"},
			decisions: true,
			slug:      "demo",
			replaces:  []string{"old"},
		},
		{
			name:      "flat ADR",
			adrs:      []string{"old.md"},
			decisions: true,
			slug:      "demo",
			replaces:  []string{"old"},
		},
		{
			name:      "missing ADR",
			decisions: true,
			slug:      "demo",
			replaces:  []string{"old"},
			want:      []string{`replaces names "old", which has no ADR in the decisions folder`},
		},
		{
			name:     "no decisions folder",
			slug:     "demo",
			replaces: []string{"old"},
			want:     []string{`replaces names "old", but no decisions folder is configured`},
		},
		{
			name:      "self",
			decisions: true,
			slug:      "demo",
			replaces:  []string{"demo"},
			want:      []string{`change "demo" replaces itself`},
		},
		{
			name:      "duplicate",
			adrs:      []string{"old.md"},
			decisions: true,
			slug:      "demo",
			replaces:  []string{"old", "old"},
			want:      []string{`replaces lists "old" twice`},
		},
		{
			name:      "bad slug",
			decisions: true,
			slug:      "demo",
			replaces:  []string{"Bad_Slug"},
			want:      []string{`replaces entry "Bad_Slug" is not a valid change slug`},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			store := change.NewStore(t.TempDir())
			decisions := docs.Decisions{}
			if tt.decisions {
				decisions.Root = filepath.Join(t.TempDir(), "decisions")
				require.NoError(t, fsx.MkdirAll(decisions.Root))
			}
			for _, rel := range tt.adrs {
				require.NoError(t, fsx.WriteFile(
					filepath.Join(decisions.Root, filepath.FromSlash(rel)),
					[]byte("# Decision\n"),
				))
			}
			deps := change.NewDependencies(store, decisions)

			got, err := deps.ReplacesProblems(tt.slug, change.Meta{Slug: tt.slug, Replaces: tt.replaces})
			require.NoError(t, err)
			require.Len(t, got, len(tt.want))
			for i, want := range tt.want {
				assert.Contains(t, got[i], want)
			}
		})
	}
}
