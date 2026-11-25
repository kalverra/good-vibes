package analyze

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/config"
)

func TestInventoryFromFixture(t *testing.T) {
	t.Parallel()

	digest := buildFixture(t, Options{})

	checks := map[string]InventoryCheck{}
	for _, check := range digest.Inventory.Checks {
		checks[check.Name] = check
	}
	require.Len(t, checks, 4)

	test := checks["test"]
	assert.Equal(t, []string{"verify", "final"}, test.Gates)
	assert.Equal(t, "go test ./...", test.Run)
	assert.Equal(t, []string{"**/*.go", "go.mod"}, test.Paths)

	lint := checks["lint"]
	assert.Equal(t, []string{"verify"}, lint.Gates)
	assert.True(t, lint.Fix)
	assert.Equal(t, []string{"**/*.go", ".golangci.yaml"}, lint.Paths)

	race := checks["race"]
	assert.Equal(t, []string{"final"}, race.Gates, "a final-only check is listed too")

	lenses := map[string]InventoryLens{}
	for _, lens := range digest.Inventory.Lenses {
		lenses[lens.Name] = lens
	}
	threat := lenses["threat-model"]
	assert.Equal(t, []string{"design", "review"}, threat.Stages)
	assert.Equal(t, "docs/lenses/threat-model.md", threat.Guidance)
	assert.True(t, threat.Short)
	assert.Positive(t, threat.GuidanceBytes)
	assert.Empty(t, threat.Error)

	broken := lenses["accessibility"]
	assert.False(t, broken.Short)
	assert.Contains(t, broken.Error, "read guidance docs/lenses/accessibility.md")

	guards := map[string]bool{}
	for _, guard := range digest.Inventory.Guards {
		guards[guard.Path] = guard.Present
	}
	assert.True(t, guards[".golangci.yaml"])
	assert.True(t, guards["rumdl.toml"])
	assert.False(t, guards[".pre-commit-config.yaml"])
}

func TestInventoryLensGuidanceErrors(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	long := []byte(strings.Repeat("a", lensGuidanceShortBytes+1))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "long.md"), long, 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "broken.md"), []byte("Use a comment --> carelessly."), 0o600))

	cfg := config.Config{Lenses: map[string]config.LensConfig{
		"long":    {Title: "Long", Guidance: "long.md", Stages: []string{"review"}},
		"broken":  {Title: "Broken", Guidance: "broken.md", Stages: []string{"review"}},
		"missing": {Title: "Missing", Guidance: "missing.md", Stages: []string{"review"}},
	}}

	inventory := buildInventory(dir, cfg)
	require.Len(t, inventory.Lenses, 3)
	byName := map[string]InventoryLens{}
	for _, lens := range inventory.Lenses {
		byName[lens.Name] = lens
	}

	assert.False(t, byName["long"].Short, "a body over the limit is listed as long")
	assert.Empty(t, byName["long"].Error)

	assert.Contains(t, byName["broken"].Error, "would end the scaffold comment")
	assert.Contains(t, byName["missing"].Error, "read guidance missing.md")
}
