package cli

import (
	"context"
	"path/filepath"
	"sync"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/discover"
	"github.com/kalverra/good-vibes/internal/harness"
	"github.com/kalverra/good-vibes/internal/pricing"
	"github.com/kalverra/good-vibes/internal/quality"
	"github.com/kalverra/good-vibes/internal/tui"
)

// catalogFor returns the catalog to show immediately and a function that
// refreshes it from discovery and pricing. A cached result, even a stale one,
// fills the first screen; the refresh replaces it when it lands.
func (c *command) catalogFor(
	cfg config.Config,
) (tui.Catalog, func(context.Context) (tui.Catalog, error)) {
	opts := c.discoveryOptions(cfg)
	cached, _ := discover.Cached(opts)
	fallbackPrices := c.cachedPrices()
	fallbackQuality := c.cachedQuality(cfg)
	defaults := c.defaultModels()
	initial := tui.NewCatalog(cfg, cached).
		WithPrices(fallbackPrices).
		WithQuality(fallbackQuality).
		WithDefaultModels(defaults)
	refresh := func(ctx context.Context) (tui.Catalog, error) {
		var (
			infos     []discover.HarnessInfo
			prices    *pricing.Catalog
			scores    *quality.Catalog
			discovery error
			wg        sync.WaitGroup
		)
		wg.Add(3)
		go func() {
			defer wg.Done()
			infos, discovery = c.discoverModels(ctx, opts, false)
		}()
		go func() {
			defer wg.Done()
			prices, _ = c.discoverPrices(ctx, false)
		}()
		go func() {
			defer wg.Done()
			scores, _ = c.discoverQuality(ctx, cfg, false)
		}()
		wg.Wait()
		if discovery != nil {
			return tui.Catalog{}, discovery
		}
		if prices == nil {
			prices = fallbackPrices
		}
		if scores == nil {
			scores = fallbackQuality
		}
		return tui.NewCatalog(cfg, infos).
			WithPrices(prices).
			WithQuality(scores).
			WithDefaultModels(defaults), nil
	}
	return initial, refresh
}

func (c *command) defaultModels() map[string]string {
	dir := ""
	if c.app.Getwd != nil {
		dir, _ = c.app.Getwd()
	}
	model := harness.OpencodeDefaultModel(dir, c.app.Environ)
	if model == "" {
		return nil
	}
	return map[string]string{"opencode": model}
}

// discoveryOptions builds the discovery seams for one command.
func (c *command) discoveryOptions(cfg config.Config) discover.Options {
	return discover.Options{Config: cfg, CachePath: c.app.CachePath}
}

// pricingOptions builds the pricing seams for one command. The cache lives
// beside the discovery cache so a test temp dir covers both.
func (c *command) pricingOptions() pricing.Options {
	opts := pricing.Options{Now: c.app.Now}
	if c.app.CachePath != "" {
		opts.CachePath = filepath.Join(filepath.Dir(c.app.CachePath), "pricing.json")
	}
	return opts
}

// cachedPrices reads the pricing cache without touching the network.
func (c *command) cachedPrices() *pricing.Catalog {
	if c.app.Prices != nil {
		return nil
	}
	prices, _ := pricing.Cached(c.pricingOptions())
	return prices
}

// qualityOptions builds the quality seams for one command. The cache lives
// beside the discovery and pricing caches so a test temp dir covers all three.
func (c *command) qualityOptions(cfg config.Config) quality.Options {
	opts := quality.Options{APIKey: cfg.Quality.APIKey, Now: c.app.Now}
	if c.app.CachePath != "" {
		opts.CachePath = filepath.Join(filepath.Dir(c.app.CachePath), "quality.json")
	}
	return opts
}

// cachedQuality reads the quality cache without touching the network.
func (c *command) cachedQuality(cfg config.Config) *quality.Catalog {
	if c.app.Quality != nil {
		return nil
	}
	scores, _ := quality.Cached(c.qualityOptions(cfg))
	return scores
}

// discoverModels runs discovery through the injected hook when a test sets
// one. --refresh bypasses the cache.
func (c *command) discoverModels(
	ctx context.Context,
	opts discover.Options,
	refresh bool,
) ([]discover.HarnessInfo, error) {
	if c.app.Discover != nil {
		return c.app.Discover(ctx, opts)
	}
	if refresh {
		return discover.Refresh(ctx, opts)
	}
	return discover.Discover(ctx, opts)
}

// discoverPrices runs pricing through the injected hook when a test sets one.
// --refresh bypasses the cache.
func (c *command) discoverPrices(ctx context.Context, refresh bool) (*pricing.Catalog, error) {
	opts := c.pricingOptions()
	if c.app.Prices != nil {
		return c.app.Prices(ctx, opts)
	}
	if refresh {
		return pricing.Refresh(ctx, opts)
	}
	return pricing.Discover(ctx, opts)
}

// discoverQuality runs quality through the injected hook when a test sets one.
// An empty key keeps the source off without a request or an error. --refresh
// bypasses the cache.
func (c *command) discoverQuality(
	ctx context.Context,
	cfg config.Config,
	refresh bool,
) (*quality.Catalog, error) {
	opts := c.qualityOptions(cfg)
	if opts.APIKey == "" {
		return nil, nil
	}
	if c.app.Quality != nil {
		return c.app.Quality(ctx, opts)
	}
	if refresh {
		return quality.Refresh(ctx, opts)
	}
	return quality.Discover(ctx, opts)
}
