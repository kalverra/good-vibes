package docs_test

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/docs"
	"github.com/kalverra/good-vibes/internal/fsx"
)

func TestDecisionsFor(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	got, ok := docs.DecisionsFor(config.Config{Docs: decisionConfig()}, dir)
	require.True(t, ok)
	assert.Equal(t, filepath.Join(dir, "docs", "decisions"), got.Root)
	assert.Empty(t, got.Areas)

	_, ok = docs.DecisionsFor(config.Config{Docs: testConfig()}, dir)
	assert.False(t, ok)

	cfg := decisionConfig()
	cfg.Areas = map[string]config.Area{"herdr": {Summary: "The Herdr desktop app."}}
	got, ok = docs.DecisionsFor(config.Config{Docs: cfg}, dir)
	require.True(t, ok)
	assert.Equal(t, []string{"herdr"}, got.Areas)
}

func TestDecisionsFind(t *testing.T) {
	t.Parallel()
	root := filepath.Join(t.TempDir(), "decisions")
	write := func(rel string) {
		t.Helper()
		require.NoError(t, fsx.WriteFile(filepath.Join(root, filepath.FromSlash(rel)), []byte("# Decision\n")))
	}
	write("flat.md")
	write("docs/nested.md")
	write("docs/replaced/old.md")
	write("areas/map.txt")
	write("areas/delta.md")
	write(".hidden/hidden.md")

	tests := []struct {
		slug string
		want string
		ok   bool
	}{
		{slug: "flat", want: filepath.Join(root, "flat.md"), ok: true},
		{slug: "nested", want: filepath.Join(root, "docs", "nested.md"), ok: true},
		{slug: "old", want: filepath.Join(root, "docs", "replaced", "old.md"), ok: true},
		{slug: "delta", ok: false},  // the map folder is not a home for ADRs
		{slug: "hidden", ok: false}, // hidden folders are skipped
		{slug: "ghost", ok: false},
	}
	for _, tt := range tests {
		t.Run(tt.slug, func(t *testing.T) {
			t.Parallel()
			got, ok, err := docs.Decisions{Root: root}.Find(tt.slug)
			require.NoError(t, err)
			assert.Equal(t, tt.ok, ok)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestDecisionsFindDuplicate(t *testing.T) {
	t.Parallel()
	root := filepath.Join(t.TempDir(), "decisions")
	for _, rel := range []string{"flat.md", "docs/flat.md"} {
		require.NoError(t, fsx.WriteFile(filepath.Join(root, filepath.FromSlash(rel)), []byte("# Decision\n")))
	}

	_, ok, err := docs.Decisions{Root: root}.Find("flat")
	require.Error(t, err)
	assert.False(t, ok)
	assert.Contains(t, err.Error(), filepath.Join(root, "docs", "flat.md"))
	assert.Contains(t, err.Error(), filepath.Join(root, "flat.md"))
}

func TestDecisionsFindWithoutRoot(t *testing.T) {
	t.Parallel()
	got, ok, err := docs.Decisions{}.Find("flat")
	require.NoError(t, err)
	assert.False(t, ok)
	assert.Empty(t, got)

	got, ok, err = docs.Decisions{Root: filepath.Join(t.TempDir(), "missing")}.Find("flat")
	require.NoError(t, err)
	assert.False(t, ok)
	assert.Empty(t, got)
}

func TestDecisionsFindIn(t *testing.T) {
	t.Parallel()
	root := "docs/decisions"
	files := []string{
		root + "/flat.md",
		root + "/docs/nested.md",
		root + "/docs/replaced/old.md",
		root + "/areas/delta.md",
		root + "/.hidden/hidden.md",
		"docs/other/flat.md",
	}

	tests := []struct {
		slug string
		want string
		ok   bool
	}{
		{slug: "flat", want: root + "/flat.md", ok: true},
		{slug: "nested", want: root + "/docs/nested.md", ok: true},
		{slug: "old", want: root + "/docs/replaced/old.md", ok: true},
		{slug: "delta", ok: false},
		{slug: "hidden", ok: false},
		{slug: "ghost", ok: false},
	}
	for _, tt := range tests {
		t.Run(tt.slug, func(t *testing.T) {
			t.Parallel()
			got, ok, err := docs.Decisions{Root: root}.FindIn(files, tt.slug)
			require.NoError(t, err)
			assert.Equal(t, tt.ok, ok)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestDecisionsFindInDuplicate(t *testing.T) {
	t.Parallel()
	files := []string{"docs/decisions/flat.md", "docs/decisions/docs/flat.md"}

	_, ok, err := docs.Decisions{Root: "docs/decisions"}.FindIn(files, "flat")
	require.Error(t, err)
	assert.False(t, ok)
	assert.Contains(t, err.Error(), "docs/decisions/docs/flat.md")
}

func TestDecisionsPlace(t *testing.T) {
	t.Parallel()
	got := docs.Decisions{Root: filepath.Join("docs", "decisions")}.Place("rate-limit-api")
	assert.Equal(t, filepath.Join("docs", "decisions", "rate-limit-api.md"), got)

	// Areas keep the flat layout until they get folders of their own.
	got = docs.Decisions{Root: filepath.Join("docs", "decisions"), Areas: []string{"docs"}}.
		Place("rate-limit-api")
	assert.Equal(t, filepath.Join("docs", "decisions", "rate-limit-api.md"), got)
}
