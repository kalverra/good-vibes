package docs_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/docs"
)

func TestIsADR(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		doc  *docs.Doc
		want bool
	}{
		{
			name: "no front matter",
			doc:  &docs.Doc{NoFrontMatter: true, Meta: docs.FrontMatter{Type: docs.DecisionType}},
			want: false,
		},
		{
			name: "living doc",
			doc:  &docs.Doc{Meta: docs.FrontMatter{Type: "concept"}},
			want: false,
		},
		{
			name: "ADR",
			doc:  &docs.Doc{Meta: docs.FrontMatter{Type: docs.DecisionType}},
			want: true,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, docs.IsADR(tc.doc))
		})
	}
}

func TestScanADRs(t *testing.T) {
	t.Parallel()
	living := &docs.Doc{Rel: "docs/concept.md", Meta: docs.FrontMatter{ID: "live", Type: "concept"}}
	first := &docs.Doc{Rel: "docs/decisions/a.md", Meta: docs.FrontMatter{ID: "adr-a", Type: docs.DecisionType}}
	highLevel := &docs.Doc{
		Rel:           "ARCHITECTURE.md",
		NoFrontMatter: true,
		Meta:          docs.FrontMatter{Type: docs.DecisionType},
	}
	second := &docs.Doc{Rel: "docs/decisions/b.md", Meta: docs.FrontMatter{ID: "adr-b", Type: docs.DecisionType}}
	scan := docs.Scan{Docs: []*docs.Doc{living, first, highLevel, second}}

	got := scan.ADRs()

	require.Len(t, got, 2)
	assert.Equal(t, "adr-a", got[0].Meta.ID)
	assert.Equal(t, "adr-b", got[1].Meta.ID)
}

func TestParseDate(t *testing.T) {
	t.Parallel()
	want := time.Date(2026, time.November, 25, 0, 0, 0, 0, time.UTC)
	tests := []struct {
		name    string
		value   string
		want    time.Time
		wantErr bool
	}{
		{name: "valid", value: "2026-11-25", want: want},
		{name: "padded", value: "  2026-11-25  ", want: want},
		{name: "bad month", value: "2026-13-01", wantErr: true},
		{name: "empty", value: "", wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := docs.ParseDate(tc.value)
			if tc.wantErr {
				require.Error(t, err)
				assert.Contains(t, err.Error(), "is not a YYYY-MM-DD date")
				return
			}
			require.NoError(t, err)
			assert.True(t, tc.want.Equal(got), "want %s, got %s", tc.want, got)
		})
	}
}

func TestValidDate(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		value string
		want  bool
	}{
		{name: "valid", value: "2026-11-25", want: true},
		{name: "padded", value: " 2026-11-25 ", want: true},
		{name: "bad month", value: "2026-13-01", want: false},
		{name: "empty", value: "", want: false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, docs.ValidDate(tc.value))
		})
	}
}

func TestAreaProblem(t *testing.T) {
	t.Parallel()
	declared := []string{"api", "docs"}
	tests := []struct {
		name     string
		area     string
		declared []string
		want     string
	}{
		{name: "none declared", area: "tools", declared: nil, want: ""},
		{name: "empty", area: "", declared: declared, want: "no area; set one of api, docs"},
		{name: "whitespace", area: "   ", declared: declared, want: "no area; set one of api, docs"},
		{
			name:     "undeclared",
			area:     "tools",
			declared: declared,
			want:     `area "tools" is not declared; set one of api, docs`,
		},
		{name: "declared", area: "docs", declared: declared, want: ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, docs.AreaProblem(tc.area, tc.declared))
		})
	}
}

func TestTicketMatches(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		tickets []string
		key     string
		want    bool
	}{
		{name: "exact", tickets: []string{"PLAT-123"}, key: "PLAT-123", want: true},
		{name: "system prefix", tickets: []string{"jira:KEY"}, key: "KEY", want: true},
		{name: "partial key", tickets: []string{"jira:KEY-1"}, key: "KEY", want: false},
		{name: "blank key", tickets: []string{"jira:KEY"}, key: "  ", want: false},
		{name: "trims both sides", tickets: []string{" jira:KEY "}, key: " KEY ", want: true},
		{name: "no match", tickets: []string{"jira:OTHER"}, key: "KEY", want: false},
		{name: "no tickets", tickets: nil, key: "KEY", want: false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, docs.TicketMatches(tc.tickets, tc.key))
		})
	}
}

func TestListFilterMatch(t *testing.T) {
	t.Parallel()
	since := time.Date(2026, time.June, 1, 0, 0, 0, 0, time.UTC)
	adr := &docs.Doc{
		Rel: "docs/decisions/a.md",
		Meta: docs.FrontMatter{
			Type:    docs.DecisionType,
			Area:    " api ",
			Tags:    []string{"cli", "docs"},
			Closed:  "2026-07-01",
			Tickets: []string{"jira:PLAT-9"},
		},
	}
	malformed := &docs.Doc{
		Rel:  "docs/decisions/b.md",
		Meta: docs.FrontMatter{Type: docs.DecisionType, Closed: "someday"},
	}
	tests := []struct {
		name   string
		filter docs.ListFilter
		doc    *docs.Doc
		want   bool
	}{
		{name: "empty filter", filter: docs.ListFilter{}, doc: adr, want: true},
		{name: "type matches", filter: docs.ListFilter{Type: docs.DecisionType}, doc: adr, want: true},
		{name: "type mismatches", filter: docs.ListFilter{Type: "concept"}, doc: adr, want: false},
		{name: "tag matches", filter: docs.ListFilter{Tag: "cli"}, doc: adr, want: true},
		{name: "tag missing", filter: docs.ListFilter{Tag: "herdr"}, doc: adr, want: false},
		{name: "area trims doc value", filter: docs.ListFilter{Area: "api"}, doc: adr, want: true},
		{name: "area mismatches", filter: docs.ListFilter{Area: "docs"}, doc: adr, want: false},
		{name: "since before close", filter: docs.ListFilter{Since: since}, doc: adr, want: true},
		{
			name:   "since equal close",
			filter: docs.ListFilter{Since: time.Date(2026, time.July, 1, 0, 0, 0, 0, time.UTC)},
			doc:    adr,
			want:   true,
		},
		{
			name:   "since after close",
			filter: docs.ListFilter{Since: time.Date(2026, time.August, 1, 0, 0, 0, 0, time.UTC)},
			doc:    adr,
			want:   false,
		},
		{name: "since drops malformed closed", filter: docs.ListFilter{Since: since}, doc: malformed, want: false},
		{name: "ticket by key", filter: docs.ListFilter{Ticket: "PLAT-9"}, doc: adr, want: true},
		{name: "ticket missing", filter: docs.ListFilter{Ticket: "PLAT-10"}, doc: adr, want: false},
		{
			name:   "all fields match",
			filter: docs.ListFilter{Type: docs.DecisionType, Tag: "cli", Area: "api", Ticket: "PLAT-9", Since: since},
			doc:    adr,
			want:   true,
		},
		{
			name:   "one field mismatches",
			filter: docs.ListFilter{Type: docs.DecisionType, Tag: "herdr"},
			doc:    adr,
			want:   false,
		},
		{
			name:   "no front matter",
			filter: docs.ListFilter{},
			doc:    &docs.Doc{NoFrontMatter: true, Meta: docs.FrontMatter{Type: docs.DecisionType}},
			want:   false,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, tc.filter.Match(tc.doc))
		})
	}
}

func TestScanPlanDates(t *testing.T) {
	t.Parallel()
	dated := &docs.Doc{Rel: "docs/decisions/dated.md", Meta: docs.FrontMatter{ID: "adr-dated", Type: docs.DecisionType}}
	closed := &docs.Doc{
		Rel:  "docs/decisions/closed.md",
		Meta: docs.FrontMatter{ID: "adr-closed", Type: docs.DecisionType, Closed: "2025-01-01"},
	}
	living := &docs.Doc{Rel: "docs/concept.md", Meta: docs.FrontMatter{ID: "live", Type: "concept"}}
	uncommitted := &docs.Doc{
		Rel:  "docs/decisions/new.md",
		Meta: docs.FrontMatter{ID: "adr-new", Type: docs.DecisionType},
	}
	broken := &docs.Doc{
		Rel:  "docs/decisions/broken.md",
		Meta: docs.FrontMatter{ID: "adr-broken", Type: docs.DecisionType},
	}
	scan := docs.Scan{Docs: []*docs.Doc{dated, closed, living, uncommitted, broken}}
	first := func(rel string) (time.Time, bool, error) {
		switch rel {
		case "docs/decisions/dated.md":
			return time.Date(2026, time.January, 2, 12, 0, 0, 0, time.UTC), true, nil
		case "docs/decisions/broken.md":
			return time.Time{}, false, assert.AnError
		default:
			return time.Time{}, false, nil
		}
	}

	plan, err := scan.PlanDates(first)
	require.ErrorIs(t, err, assert.AnError)
	assert.Contains(t, err.Error(), "docs/decisions/broken.md")
	assert.Empty(t, plan.Dates)
	assert.Empty(t, plan.Skipped)

	first = func(rel string) (time.Time, bool, error) {
		if rel == "docs/decisions/dated.md" {
			return time.Date(2026, time.January, 2, 12, 0, 0, 0, time.UTC), true, nil
		}
		return time.Time{}, false, nil
	}
	plan, err = scan.PlanDates(first)
	require.NoError(t, err)
	require.Len(t, plan.Dates, 1)
	assert.Equal(t, docs.CloseDate{Rel: "docs/decisions/dated.md", ID: "adr-dated", Date: "2026-01-02"}, plan.Dates[0])
	assert.Equal(t, []string{"docs/decisions/new.md", "docs/decisions/broken.md"}, plan.Skipped)
}

func TestScanAddHistoryMatches(t *testing.T) {
	t.Parallel()
	existing := &docs.Doc{
		Rel:  "docs/decisions/existing.md",
		Meta: docs.FrontMatter{ID: "adr-existing", Type: docs.DecisionType, Closed: "2026-02-01"},
	}
	fresh := &docs.Doc{
		Rel:  "docs/decisions/fresh.md",
		Meta: docs.FrontMatter{ID: "adr-fresh", Type: docs.DecisionType, Closed: "2026-03-01"},
	}
	undated := &docs.Doc{
		Rel:  "docs/decisions/undated.md",
		Meta: docs.FrontMatter{ID: "adr-undated", Type: docs.DecisionType},
	}
	living := &docs.Doc{Rel: "docs/concept.md", Meta: docs.FrontMatter{ID: "live", Type: "concept"}}
	scan := docs.Scan{Docs: []*docs.Doc{existing, fresh, undated, living}}
	result := docs.LookupResult{
		Decisions: []docs.LookupMatch{{Doc: existing, Match: "touched internal/cli"}},
	}
	var known []string
	slugs := func(got []string) ([]string, error) {
		known = got
		return []string{"fresh", "missing", "existing", "undated"}, nil
	}

	require.NoError(t, scan.AddHistoryMatches(&result, slugs))

	assert.ElementsMatch(t, []string{"existing", "fresh", "undated"}, known)
	require.Len(t, result.Decisions, 3)
	assert.Equal(t, "adr-fresh", result.Decisions[0].Doc.Meta.ID)
	assert.Equal(t, "git history", result.Decisions[0].Match)
	assert.Equal(t, "adr-existing", result.Decisions[1].Doc.Meta.ID)
	assert.Equal(t, "touched internal/cli", result.Decisions[1].Match)
	assert.Equal(t, "adr-undated", result.Decisions[2].Doc.Meta.ID)
}

// TestScanAddHistoryMatchesResolvesMovedADR covers an ADR renamed after its
// change closed: the file stem no longer matches, and the adr-<slug> id does.
func TestScanAddHistoryMatchesResolvesMovedADR(t *testing.T) {
	t.Parallel()
	moved := &docs.Doc{
		Rel:  "docs/decisions/archive/legacy.md",
		Meta: docs.FrontMatter{ID: "adr-moved", Type: docs.DecisionType, Closed: "2026-01-01"},
	}
	scan := docs.Scan{Docs: []*docs.Doc{moved}}
	var result docs.LookupResult
	var known []string

	require.NoError(t, scan.AddHistoryMatches(&result, func(got []string) ([]string, error) {
		known = got
		return []string{"moved"}, nil
	}))

	assert.ElementsMatch(t, []string{"legacy", "moved"}, known)
	require.Len(t, result.Decisions, 1)
	assert.Equal(t, moved, result.Decisions[0].Doc)
	assert.Equal(t, "git history", result.Decisions[0].Match)
}

// TestScanAddHistoryMatchesPrefersFileStem pins the resolution order: a file
// stem wins over another ADR's adr-<slug> id.
func TestScanAddHistoryMatchesPrefersFileStem(t *testing.T) {
	t.Parallel()
	byID := &docs.Doc{
		Rel:  "docs/decisions/shared.md",
		Meta: docs.FrontMatter{ID: "adr-a", Type: docs.DecisionType, Closed: "2026-01-01"},
	}
	byStem := &docs.Doc{
		Rel:  "docs/decisions/a.md",
		Meta: docs.FrontMatter{ID: "adr-b", Type: docs.DecisionType, Closed: "2026-01-02"},
	}
	scan := docs.Scan{Docs: []*docs.Doc{byID, byStem}}
	var result docs.LookupResult

	require.NoError(t, scan.AddHistoryMatches(&result, func([]string) ([]string, error) {
		return []string{"a"}, nil
	}))

	require.Len(t, result.Decisions, 1)
	assert.Equal(t, byStem, result.Decisions[0].Doc)
}

func TestScanAddHistoryMatchesError(t *testing.T) {
	t.Parallel()
	scan := docs.Scan{}
	var result docs.LookupResult
	err := scan.AddHistoryMatches(&result, func([]string) ([]string, error) {
		return nil, assert.AnError
	})
	require.ErrorIs(t, err, assert.AnError)
}

func TestScanList(t *testing.T) {
	t.Parallel()
	first := &docs.Doc{Rel: "docs/decisions/a.md", Meta: docs.FrontMatter{ID: "adr-a", Type: docs.DecisionType}}
	living := &docs.Doc{Rel: "docs/concept.md", Meta: docs.FrontMatter{ID: "live", Type: "concept"}}
	second := &docs.Doc{Rel: "docs/decisions/b.md", Meta: docs.FrontMatter{ID: "adr-b", Type: docs.DecisionType}}
	scan := docs.Scan{Docs: []*docs.Doc{first, living, second}}

	got := scan.List(docs.ListFilter{Type: docs.DecisionType})

	require.Len(t, got, 2)
	assert.Equal(t, "adr-a", got[0].Meta.ID)
	assert.Equal(t, "adr-b", got[1].Meta.ID)

	assert.Empty(t, scan.List(docs.ListFilter{Tag: "missing"}))
}
