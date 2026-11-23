package templates_test

import (
	"flag"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/templates"
)

// updateGolden rewrites the scaffold goldens instead of comparing them.
var updateGolden = flag.Bool("update-golden", false, "update scaffold golden files")

// TestScaffoldGoldens pins the proposal and design scaffolds with no lenses and
// with two, so a change to the always-present sections or to the lens block
// surfaces as a diff.
func TestScaffoldGoldens(t *testing.T) {
	t.Parallel()
	lenses := []templates.LensSection{
		{Title: "Threat model", Guidance: "Name each attacker and what they can reach."},
		{Title: "Rollout", Guidance: "Say how the change ships, and how it rolls back."},
	}
	cases := []struct {
		name     string
		template string
		golden   string
		data     templates.Data
	}{
		{
			name:     "proposal without lenses",
			template: templates.TemplateProposal,
			golden:   "proposal.golden.md",
			data:     data,
		},
		{
			name:     "proposal with two lenses",
			template: templates.TemplateProposal,
			golden:   "proposal-lenses.golden.md",
			data:     withLenses(data, lenses),
		},
		{
			name:     "design without lenses",
			template: templates.TemplateDesign,
			golden:   "design.golden.md",
			data:     data,
		},
		{
			name:     "design with two lenses",
			template: templates.TemplateDesign,
			golden:   "design-lenses.golden.md",
			data:     withLenses(data, lenses),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := templates.Render(tc.template, tc.data)
			require.NoError(t, err)
			path := filepath.Join("testdata", tc.golden)
			if *updateGolden {
				require.NoError(t, os.WriteFile(path, got, 0o600))
				return
			}
			want, err := os.ReadFile(path) //nolint:gosec // fixed golden path
			require.NoError(t, err)
			require.Equal(t, string(want), string(got))
		})
	}
}

// withLenses copies the shared data and adds the lens sections.
func withLenses(base templates.Data, lenses []templates.LensSection) templates.Data {
	base.Lenses = lenses
	return base
}
