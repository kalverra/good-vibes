package docshape_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/docshape"
)

func TestSectionLists(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		got  func() []string
		want []string
	}{
		{
			name: "proposal",
			got:  docshape.ProposalSections,
			want: []string{docshape.Context, docshape.Goals, docshape.Decision},
		},
		{
			name: "design",
			got:  docshape.DesignSections,
			want: []string{
				docshape.Context,
				docshape.Approach,
				docshape.Verification,
				docshape.Risks,
				docshape.TODO,
			},
		},
		{
			name: "close-out",
			got:  docshape.CloseoutSections,
			want: []string{
				docshape.Overview,
				docshape.Consequences,
				docshape.Alternatives,
				docshape.ImplementationNotes,
				docshape.FollowUps,
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, tt.got())
		})
	}
}

func TestSectionListsReturnFreshCopies(t *testing.T) {
	t.Parallel()
	lists := map[string]func() []string{
		"proposal":  docshape.ProposalSections,
		"design":    docshape.DesignSections,
		"close-out": docshape.CloseoutSections,
	}
	for name, list := range lists {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			first := list()
			require.NotEmpty(t, first)
			first[0] = "mutated"
			assert.NotEqual(t, "mutated", list()[0], "a caller cannot change the list")
		})
	}
}

func TestHeadings(t *testing.T) {
	t.Parallel()
	assert.Equal(t, []string{docshape.Goals, docshape.GoalsAlias}, docshape.Headings(docshape.Goals))
	assert.Equal(t, []string{docshape.Context}, docshape.Headings(docshape.Context))
}

func TestIsStandardProposal(t *testing.T) {
	t.Parallel()
	tests := []struct {
		heading string
		want    bool
	}{
		{heading: docshape.Context, want: true},
		{heading: docshape.Goals, want: true},
		{heading: docshape.GoalsAlias, want: true},
		{heading: docshape.Decision, want: true},
		{heading: "goals", want: true},
		{heading: docshape.Overview, want: false},
		{heading: "Lens", want: false},
	}
	for _, tt := range tests {
		t.Run(tt.heading, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, docshape.IsStandardProposal(tt.heading))
		})
	}
}

func TestIsLensReserved(t *testing.T) {
	t.Parallel()
	reserved := []string{
		docshape.Context,
		docshape.Goals,
		docshape.GoalsAlias,
		docshape.Decision,
		docshape.Approach,
		docshape.Verification,
		docshape.Risks,
		docshape.TODO,
		docshape.Reviews,
		docshape.Overview,
		docshape.Consequences,
		docshape.Alternatives,
		docshape.ImplementationNotes,
		docshape.FollowUps,
		docshape.SummaryDocsChecked,
	}
	require.Len(t, reserved, 15)
	unique := slices.Clone(reserved)
	slices.Sort(unique)
	unique = slices.Compact(unique)
	require.Len(t, unique, 15, "the reserved list has no duplicates")
	for _, title := range reserved {
		t.Run(title, func(t *testing.T) {
			t.Parallel()
			assert.True(t, docshape.IsLensReserved(title))
			assert.True(t, docshape.IsLensReserved(strings.ToUpper(title)), "comparison ignores case")
		})
	}
	for _, title := range []string{docshape.SummaryPhases, docshape.HandoffDone} {
		t.Run(title, func(t *testing.T) {
			t.Parallel()
			assert.False(t, docshape.IsLensReserved(title), "Phases and Done are not lens-reserved")
		})
	}
}
