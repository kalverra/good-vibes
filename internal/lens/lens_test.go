package lens_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/lens"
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

	assert.Equal(t, []string{"accessibility", "threat-model"}, names(got))
	assert.Equal(t, "Accessibility", got[0].Title)
	assert.Equal(t, "Keyboard first.", got[0].Guidance)
	assert.Equal(t, []lens.Stage{lens.StageProposal, lens.StageDesign, lens.StageReview}, got[0].Stages,
		"an empty stage list means every stage")
	assert.Equal(t, "Threat model", got[1].Title)
	assert.Equal(t, "Spoofing, tampering, and reach.", got[1].Guidance,
		"front matter is dropped and the body is trimmed")
	assert.Equal(t, []lens.Stage{lens.StageProposal, lens.StageReview}, got[1].Stages)
}

func TestLoadWithoutLenses(t *testing.T) {
	t.Parallel()
	loaded, err := lens.Load(t.TempDir(), config.Config{})
	require.NoError(t, err)
	assert.Empty(t, loaded)
	assert.Empty(t, lens.For(loaded, lens.StageProposal))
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

func TestForKeepsOrderAndFiltersStages(t *testing.T) {
	t.Parallel()
	loaded := []lens.Lens{
		{Name: "threat-model", Stages: []lens.Stage{lens.StageProposal, lens.StageReview}},
		{Name: "accessibility", Stages: []lens.Stage{lens.StageDesign}},
		{Name: "operations", Stages: []lens.Stage{lens.StageProposal}},
	}

	assert.Equal(t, []string{"threat-model", "operations"}, names(lens.For(loaded, lens.StageProposal)))
	assert.Equal(t, []string{"accessibility"}, names(lens.For(loaded, lens.StageDesign)))
	assert.Equal(t, []string{"threat-model"}, names(lens.For(loaded, lens.StageReview)))
	assert.Empty(t, lens.For(loaded, lens.Stage("other")))
}
