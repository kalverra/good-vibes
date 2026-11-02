package pricing

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

const (
	// DefaultURL is the public models.dev catalog. It lists every provider and
	// its model prices in USD per million tokens.
	DefaultURL = "https://models.dev/api.json"
	// CacheTTL is how long a fetched catalog stays fresh.
	CacheTTL = 24 * time.Hour
	// DefaultTimeout bounds one catalog download.
	DefaultTimeout = 10 * time.Second
	// maxCatalogBytes guards the decoder against a huge or endless response.
	maxCatalogBytes = 32 << 20
)

// Options configures one pricing read. The zero value uses models.dev, the user
// cache directory, a ten second timeout, and the real clock.
type Options struct {
	// CachePath overrides the cache file. Empty uses the user cache dir.
	CachePath string
	// URL overrides the catalog endpoint. Empty uses DefaultURL.
	URL string
	// Client performs the download. Nil builds one with Timeout.
	Client *http.Client
	// Now reads the clock. Nil uses time.Now.
	Now func() time.Time
	// Timeout bounds one download. Zero uses DefaultTimeout.
	Timeout time.Duration
}

// DefaultCachePath returns the pricing cache file under the user cache dir.
func DefaultCachePath() (string, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("find user cache dir: %w", err)
	}
	return filepath.Join(dir, "good-vibes", "pricing.json"), nil
}

// cacheFile is the normalized catalog stored on disk.
type cacheFile struct {
	FetchedAt time.Time                        `json:"fetched_at"`
	Providers map[string]map[string]cacheModel `json:"providers"`
}

// cacheModel is the pricing subset of one model.
type cacheModel struct {
	Name      string              `json:"name,omitempty"`
	Canonical string              `json:"canonical_model_id,omitempty"`
	Cost      *apiCost            `json:"cost,omitempty"`
	Modes     map[string]*apiCost `json:"modes,omitempty"`
}

// Discover returns a fresh cache when one exists, otherwise fetches models.dev.
// A failed refresh with a stale cache returns the stale prices and the error.
func Discover(ctx context.Context, opts Options) (*Catalog, error) {
	opts = withDefaults(opts)
	cached, fresh := Cached(opts)
	if fresh {
		return cached, nil
	}
	refreshed, err := Refresh(ctx, opts)
	if err != nil {
		if cached != nil {
			return cached, err
		}
		return nil, err
	}
	return refreshed, nil
}

// Cached reads the last catalog without checking its age. A nil result means
// no usable cache; fresh reports whether it is within the TTL. Corrupt or
// unreadable files are treated as a miss.
func Cached(opts Options) (catalog *Catalog, fresh bool) {
	opts = withDefaults(opts)
	if opts.CachePath == "" {
		return nil, false
	}
	file, err := os.Open(opts.CachePath)
	if err != nil {
		return nil, false
	}
	defer func() { _ = file.Close() }()
	var cache cacheFile
	if err := json.NewDecoder(file).Decode(&cache); err != nil || cache.FetchedAt.IsZero() {
		return nil, false
	}
	catalog = cache.catalog()
	if catalog.Len() == 0 {
		return nil, false
	}
	age := opts.Now().Sub(cache.FetchedAt)
	return catalog, age >= 0 && age <= CacheTTL
}

// Refresh downloads the models.dev catalog and writes the cache. A cache write
// failure is not fatal: prices still work, and the next run fetches again.
func Refresh(ctx context.Context, opts Options) (*Catalog, error) {
	opts = withDefaults(opts)
	catalog, err := fetch(ctx, opts)
	if err != nil {
		return nil, err
	}
	writeCache(opts, catalog)
	return catalog, nil
}

// fetch downloads and parses the catalog.
func fetch(ctx context.Context, opts Options) (*Catalog, error) {
	requestCtx, cancel := context.WithTimeout(ctx, opts.Timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(requestCtx, http.MethodGet, opts.URL, nil)
	if err != nil {
		return nil, fmt.Errorf("build pricing request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "good-vibes")
	resp, err := opts.Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch models.dev pricing: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fetch models.dev pricing: %s", resp.Status)
	}
	catalog, err := parseAPI(io.LimitReader(resp.Body, maxCatalogBytes))
	if err != nil {
		return nil, err
	}
	return catalog, nil
}

// catalog converts the on-disk shape to the lookup type.
func (c cacheFile) catalog() *Catalog {
	out := &Catalog{providers: make(map[string]map[string]model, len(c.Providers))}
	for provider, models := range c.Providers {
		entries := make(map[string]model, len(models))
		for id, item := range models {
			var modes map[string]cost
			if len(item.Modes) > 0 {
				modes = make(map[string]cost, len(item.Modes))
				for mode, raw := range item.Modes {
					if converted := convertCost(raw); converted != nil {
						modes[mode] = *converted
					}
				}
			}
			entries[id] = model{
				name:      item.Name,
				canonical: item.Canonical,
				cost:      convertCost(item.Cost),
				modes:     modes,
			}
		}
		if len(entries) > 0 {
			out.providers[provider] = entries
		}
	}
	return out
}

// diskShape converts the lookup type to the on-disk shape.
func (c *Catalog) diskShape(now time.Time) cacheFile {
	file := cacheFile{FetchedAt: now, Providers: make(map[string]map[string]cacheModel, len(c.providers))}
	for provider, models := range c.providers {
		entries := make(map[string]cacheModel, len(models))
		for id, item := range models {
			entry := cacheModel{Name: item.name, Canonical: item.canonical, Cost: toAPICost(item.cost)}
			if len(item.modes) > 0 {
				entry.Modes = make(map[string]*apiCost, len(item.modes))
				for mode, raw := range item.modes {
					variation := raw
					entry.Modes[mode] = toAPICost(&variation)
				}
			}
			entries[id] = entry
		}
		file.Providers[provider] = entries
	}
	return file
}

// toAPICost copies an internal cost block to the JSON shape.
func toAPICost(raw *cost) *apiCost {
	if raw == nil {
		return nil
	}
	return &apiCost{
		Input:      raw.input,
		Output:     raw.output,
		CacheRead:  raw.cacheRead,
		CacheWrite: raw.cacheWrite,
	}
}

// writeCache stores the catalog atomically. Cache failures are ignored: the
// next run simply fetches again.
func writeCache(opts Options, catalog *Catalog) {
	if opts.CachePath == "" || catalog == nil {
		return
	}
	dir := filepath.Dir(opts.CachePath)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return
	}
	file, err := os.CreateTemp(dir, "pricing-*.json")
	if err != nil {
		return
	}
	name := file.Name()
	defer func() { _ = os.Remove(name) }()
	err = json.NewEncoder(file).Encode(catalog.diskShape(opts.Now()))
	if err != nil {
		_ = file.Close()
		return
	}
	if err := file.Close(); err != nil {
		return
	}
	_ = os.Chmod(name, 0o600)
	_ = os.Rename(name, opts.CachePath)
}

// withDefaults fills the injectable seams so tests can replace them.
func withDefaults(opts Options) Options {
	if opts.URL == "" {
		opts.URL = DefaultURL
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.Timeout <= 0 {
		opts.Timeout = DefaultTimeout
	}
	if opts.Client == nil {
		opts.Client = &http.Client{}
	}
	if opts.CachePath == "" {
		if path, err := DefaultCachePath(); err == nil {
			opts.CachePath = path
		}
	}
	return opts
}
