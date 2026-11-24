package closing_test

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/closing"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/fsx"
)

func TestNextStepReadsTheConfiguredChangesDir(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	cfg := config.Config{Change: config.ChangeConfig{Dir: "specs"}}
	tree := closing.Tree{Dir: dir, Config: cfg}
	slug := "rate-limit-api"

	assert.Equal(
		t,
		"next: write the close-out with the close skill, then good-vibes done "+slug,
		closing.NextStep(tree, slug, nil),
	)

	require.NoError(t, fsx.WriteFile(
		filepath.Join(dir, "specs", slug, change.CloseoutFile),
		[]byte("# Close-out\n\n## Consequences\n\nNone.\n"),
	))
	assert.Equal(
		t,
		"next: good-vibes done "+slug,
		closing.NextStep(tree, slug, nil),
	)
	assert.NoDirExists(t, filepath.Join(dir, "changes", slug),
		"the hint must not read the default changes dir")

	closed := &closing.State{Status: closing.CloseDone, ADRPath: "docs/decisions/rate-limit-api.md"}
	assert.Equal(
		t,
		"closed: docs/decisions/rate-limit-api.md",
		closing.NextStep(tree, slug, closed),
	)
}
