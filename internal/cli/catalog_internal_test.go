package cli

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/discover"
	"github.com/kalverra/good-vibes/internal/pricing"
	"github.com/kalverra/good-vibes/internal/quality"
)

func TestCatalogRefreshKeepsQualityFailureNonFatal(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	cmd := &command{app: App{
		CachePath: filepath.Join(dir, "models.json"),
		Discover: func(context.Context, discover.Options) ([]discover.HarnessInfo, error) {
			return []discover.HarnessInfo{{Name: "claude", Installed: true}}, nil
		},
		Prices: func(context.Context, pricing.Options) (*pricing.Catalog, error) {
			return pricing.New(nil), nil
		},
		Quality: func(context.Context, quality.Options) (*quality.Catalog, error) {
			return nil, errors.New("boom")
		},
	}}
	cfg := config.Config{
		DefaultHarness: "claude",
		Quality:        config.QualityConfig{APIKey: "secret"},
	}

	initial, refresh := cmd.catalogFor(cfg)
	require.NotEmpty(t, initial.Harnesses, "the config-only catalog opens first")

	catalog, err := refresh(context.Background())
	require.NoError(t, err, "a quality failure does not break the picker")
	require.NotEmpty(t, catalog.Harnesses)
	assert.False(t, catalog.HasQuality())
}
