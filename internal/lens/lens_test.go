package lens_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/lens"
	"github.com/kalverra/good-vibes/internal/templates"
)

func write(t *testing.T, path, content string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
}

func names(lenses []lens.Lens) []string {
	out := make([]string, 0, len(lenses))
	for _, item := range lenses {
		out = append(out, item.Name)
	}
	return out
}

func sectionTitles(sections []templates.LensSection) []string {
	out := make([]string, 0, len(sections))
	for _, section := range sections {
		out = append(out, section.Title)
	}
	return out
}

func TestLoadReadsLensesInNameOrder(t *testing.T) {
	project := t.TempDir()
	home := t.TempDir()
	t.Setenv("HOME", home)
	write(t, filepath.Join(project, "docs/lenses/threat-model.md"),
		"---\ntitle: Internal note\n---\n\nSpoofing, tampering, and reach.  \n")
	write(t, filepath.Join(home, "lenses/accessibility.md"), "Keyboard first.\n")

	got, err := lens.Load(project, config.Config{Lenses: map[string]config.LensConfig{
		"threat-model": {
			Title:    "Threat model",
			Guidance: "docs/lenses/threat-model.md",
			Stages:   []string{config.LensStageProposal, config.LensStageReview},
		},
		"accessibility": {
			Title:    "Accessibility",
			Guidance: "~/lenses/accessibility.md",
		},
	}})
	require.NoError(t, err)

	all := got.All()
	assert.Equal(t, []string{"accessibility", "threat-model"}, names(all))
	assert.Equal(t, "Accessibility", all[0].Title)
	assert.Equal(t, "Keyboard first.", all[0].Guidance)
	assert.Equal(t, []lens.Stage{lens.StageProposal, lens.StageDesign, lens.StageReview}, all[0].Stages,
		"an empty stage list means every stage")
	assert.Equal(t, "Threat model", all[1].Title)
	assert.Equal(t, "Spoofing, tampering, and reach.", all[1].Guidance,
		"front matter is dropped and the body is trimmed")
	assert.Equal(t, []lens.Stage{lens.StageProposal, lens.StageReview}, all[1].Stages)
}

func TestLoadWithoutLenses(t *testing.T) {
	t.Parallel()
	loaded, err := lens.Load(t.TempDir(), config.Config{})
	require.NoError(t, err)
	assert.Empty(t, loaded.All())
	assert.Empty(t, loaded.Sections(lens.StageProposal))
}

func TestLoadRejectsBadGuidance(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		content string
		write   bool
		want    string
	}{
		{
			name: "missing file",
			want: "read guidance docs/lens.md",
		},
		{
			name:    "empty file",
			content: "\n",
			write:   true,
			want:    "guidance docs/lens.md is empty",
		},
		{
			name:    "front matter only",
			content: "---\ntitle: Nothing\n---\n",
			write:   true,
			want:    "guidance docs/lens.md is empty",
		},
		{
			name:    "comment terminator",
			content: "Use a comment --> carelessly.",
			write:   true,
			want:    "would end the scaffold comment",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			project := t.TempDir()
			if tt.write {
				write(t, filepath.Join(project, "docs/lens.md"), tt.content)
			}
			_, err := lens.Load(project, config.Config{Lenses: map[string]config.LensConfig{
				"threat-model": {Title: "Threat model", Guidance: "docs/lens.md"},
			}})
			require.Error(t, err)
			assert.Contains(t, err.Error(), `lens "threat-model"`)
			assert.Contains(t, err.Error(), tt.want)
		})
	}
}

func TestSectionsFilterStagesInNameOrder(t *testing.T) {
	t.Parallel()
	set := lens.New(
		lens.Lens{
			Name:     "threat-model",
			Title:    "Threat model",
			Guidance: "Name the attacker.",
			Stages:   []lens.Stage{lens.StageProposal, lens.StageReview},
		},
		lens.Lens{
			Name:     "accessibility",
			Title:    "Accessibility",
			Guidance: "Keyboard first.",
			Stages:   []lens.Stage{lens.StageDesign},
		},
		lens.Lens{
			Name:     "operations",
			Title:    "Operations",
			Guidance: "Name the pager.",
			Stages:   []lens.Stage{lens.StageProposal},
		},
	)

	assert.Equal(t, []string{"accessibility", "operations", "threat-model"}, names(set.All()),
		"New keeps the lenses in name order")
	assert.Equal(t, []string{"Operations", "Threat model"},
		sectionTitles(set.Sections(lens.StageProposal)))
	assert.Equal(t, []templates.LensSection{{Title: "Accessibility", Guidance: "Keyboard first."}},
		set.Sections(lens.StageDesign))
	assert.Equal(t, []string{"Threat model"}, sectionTitles(set.Sections(lens.StageReview)))
	assert.Empty(t, set.Sections(lens.Stage("other")))
}

func TestUnfilledReportsEachGapInNameOrder(t *testing.T) {
	t.Parallel()
	set := lens.New(
		lens.Lens{Name: "threat-model", Title: "Threat model", Stages: []lens.Stage{lens.StageProposal}},
		lens.Lens{Name: "accessibility", Title: "Accessibility", Stages: []lens.Stage{lens.StageProposal}},
		lens.Lens{Name: "operations", Title: "Operations", Stages: []lens.Stage{lens.StageProposal}},
		lens.Lens{Name: "privacy", Title: "Privacy", Stages: []lens.Stage{lens.StageProposal}},
		lens.Lens{Name: "design-only", Title: "Design only", Stages: []lens.Stage{lens.StageDesign}},
	)

	body := strings.Join([]string{
		"## Accessibility",
		"",
		"<!-- Keyboard first. -->",
		"",
		"## Operations",
		"",
		"<!-- Name the pager.",
		"",
		"## Privacy",
		"",
		"Not relevant: the change adds no input.",
		"",
		"## Threat model",
		"",
		"<!-- Name each attacker. -->",
		"",
		"A burglar can read the audit log.",
	}, "\n")

	gaps := set.Unfilled(lens.StageProposal, body)
	require.Len(t, gaps, 2)
	assert.Equal(t, "accessibility", gaps[0].Lens.Name)
	assert.False(t, gaps[0].Missing, "a comment-only section is present but empty")
	assert.Equal(t, "operations", gaps[1].Lens.Name)
	assert.False(t, gaps[1].Missing, "an unclosed comment runs to the end of the section")
	designGaps := set.Unfilled(lens.StageDesign, body)
	require.Len(t, designGaps, 1, "the design lens has no section here")
	assert.Equal(t, "design-only", designGaps[0].Lens.Name)
	assert.True(t, designGaps[0].Missing)
}

func TestUnfilledFlagsMissingSections(t *testing.T) {
	t.Parallel()
	set := lens.New(lens.Lens{Name: "threat-model", Title: "Threat model", Stages: []lens.Stage{lens.StageProposal}})

	gaps := set.Unfilled(lens.StageProposal, "## Context\n\nNothing here.\n")
	require.Len(t, gaps, 1)
	assert.True(t, gaps[0].Missing)
	assert.Equal(t, "Threat model", gaps[0].Lens.Title)
}

func TestUnfilledFindsTitlesWithoutCase(t *testing.T) {
	t.Parallel()
	set := lens.New(lens.Lens{Name: "threat-model", Title: "Threat model", Stages: []lens.Stage{lens.StageProposal}})

	assert.Empty(t, set.Unfilled(lens.StageProposal, "## threat MODEL\n\nA burglar can read the audit log.\n"))
}

func TestUnfilledWithoutLenses(t *testing.T) {
	t.Parallel()
	assert.Empty(t, lens.New().Unfilled(lens.StageProposal, ""))
}

func TestReviewGuidanceWithoutReviewLenses(t *testing.T) {
	t.Parallel()
	assert.Empty(t, lens.New().ReviewGuidance())
	assert.Empty(t, lens.New(
		lens.Lens{Name: "threat-model", Title: "Threat model", Stages: []lens.Stage{lens.StageProposal}},
		lens.Lens{Name: "accessibility", Title: "Accessibility", Stages: []lens.Stage{lens.StageDesign}},
	).ReviewGuidance(), "proposal- and design-only lenses stay out")
}

func TestReviewGuidanceJoinsReviewLensesInNameOrder(t *testing.T) {
	t.Parallel()
	set := lens.New(
		lens.Lens{
			Name:     "threat-model",
			Title:    "Threat model",
			Guidance: "Name the attacker.",
			Stages:   []lens.Stage{lens.StageReview},
		},
		lens.Lens{
			Name:     "accessibility",
			Title:    "Accessibility",
			Guidance: "Keyboard first.",
			Stages:   []lens.Stage{lens.StageReview},
		},
		lens.Lens{
			Name:     "design-only",
			Title:    "Design only",
			Guidance: "Name the seam.",
			Stages:   []lens.Stage{lens.StageDesign},
		},
	)

	assert.Equal(t, strings.Join([]string{
		"### Lens: Accessibility",
		"",
		"Judge the change against this lens. A point it fails is a `## Bad` issue.",
		"",
		"Keyboard first.",
		"",
		"### Lens: Threat model",
		"",
		"Judge the change against this lens. A point it fails is a `## Bad` issue.",
		"",
		"Name the attacker.",
	}, "\n"), set.ReviewGuidance())
}

func TestReviewGuidanceWithOneReviewLens(t *testing.T) {
	t.Parallel()
	set := lens.New(lens.Lens{
		Name:     "threat-model",
		Title:    "Threat model",
		Guidance: "Name the attacker.",
		Stages:   []lens.Stage{lens.StageReview},
	})

	assert.Equal(t,
		"### Lens: Threat model\n\n"+
			"Judge the change against this lens. A point it fails is a `## Bad` issue.\n\n"+
			"Name the attacker.",
		set.ReviewGuidance())
}
