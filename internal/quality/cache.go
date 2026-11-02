package quality

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

const (
	// DefaultURL is the free Artificial Analysis language-model endpoint.
	DefaultURL = "https://artificialanalysis.ai/api/v2/language/models/free"
	// CacheTTL is how long a fetched catalog stays fresh. The free tier is
	// rate-limited, so one refresh per day is deliberate.
	CacheTTL = 24 * time.Hour
	// DefaultTimeout bounds one page download.
	DefaultTimeout = 10 * time.Second
	// pageSize asks for the largest page the endpoint documents.
	pageSize = 200
	// maxPages guards against an endless pagination loop.
	maxPages = 20
	// maxPageBytes guards the decoder against a huge or endless response.
	maxPageBytes = 32 << 20
)

// Options configures one quality read. An empty APIKey turns the source off.
// The zero value otherwise uses the free endpoint, the user cache directory, a
// ten second timeout, and the real clock.
type Options struct {
	// APIKey is the Artificial Analysis key. Empty disables reading and
	// fetching, so no key means no quality data.
	APIKey string
	// CachePath overrides the cache file. Empty uses the user cache dir.
	CachePath string
	// URL overrides the endpoint. Empty uses DefaultURL.
	URL string
	// Client performs downloads. Nil builds one with Timeout.
	Client *http.Client
	// Now reads the clock. Nil uses time.Now.
	Now func() time.Time
	// Timeout bounds one page download. Zero uses DefaultTimeout.
	Timeout time.Duration
}

// DefaultCachePath returns the quality cache file under the user cache dir.
func DefaultCachePath() (string, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("find user cache dir: %w", err)
	}
	return filepath.Join(dir, "good-vibes", "quality.json"), nil
}

// cacheFile is the normalized catalog stored on disk. It contains public data
// only; the API key is never cached.
type cacheFile struct {
	FetchedAt time.Time `json:"fetched_at"`
	Models    []Score   `json:"models"`
}

// Discover returns a fresh cache when one exists, otherwise fetches Artificial
// Analysis. A failed refresh with a stale cache returns the stale scores and the
// error. An empty key returns no catalog and no error, so the source stays
// optional and quiet.
func Discover(ctx context.Context, opts Options) (*Catalog, error) {
	opts = withDefaults(opts)
	if opts.APIKey == "" {
		return nil, nil
	}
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
// unreadable files are treated as a miss. An empty key is a miss because the
// source is off.
func Cached(opts Options) (catalog *Catalog, fresh bool) {
	opts = withDefaults(opts)
	if opts.APIKey == "" || opts.CachePath == "" {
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
	catalog = New(cache.Models)
	if catalog.Len() == 0 {
		return nil, false
	}
	age := opts.Now().Sub(cache.FetchedAt)
	return catalog, age >= 0 && age <= CacheTTL
}

// Refresh downloads the Artificial Analysis catalog and writes the cache. A
// cache write failure is not fatal: scores still work, and the next run fetches
// again. An empty key refreshes nothing.
func Refresh(ctx context.Context, opts Options) (*Catalog, error) {
	opts = withDefaults(opts)
	if opts.APIKey == "" {
		return nil, nil
	}
	models, err := fetch(ctx, opts)
	if err != nil {
		return nil, err
	}
	catalog := New(models)
	writeCache(opts, catalog)
	return catalog, nil
}

// fetch pages through the catalog until the response says there is no more.
func fetch(ctx context.Context, opts Options) ([]Score, error) {
	var models []Score
	seen := make(map[string]bool)
	for page := 1; page <= maxPages; page++ {
		response, err := fetchPage(ctx, opts, page)
		if err != nil {
			return nil, err
		}
		for _, score := range convertModels(response.Data) {
			key := score.ID
			if key == "" {
				key = score.Slug + "/" + score.Name
			}
			if seen[key] {
				continue
			}
			seen[key] = true
			models = append(models, score)
		}
		if !response.Pagination.HasMore {
			break
		}
	}
	if len(models) == 0 {
		return nil, errors.New("artificial analysis returned no models")
	}
	return models, nil
}

// fetchPage downloads and parses one page.
func fetchPage(ctx context.Context, opts Options, page int) (*apiResponse, error) {
	requestCtx, cancel := context.WithTimeout(ctx, opts.Timeout)
	defer cancel()
	endpoint, err := url.Parse(opts.URL)
	if err != nil {
		return nil, fmt.Errorf("build Artificial Analysis quality URL: %w", err)
	}
	query := endpoint.Query()
	query.Set("page", strconv.Itoa(page))
	query.Set("page_size", strconv.Itoa(pageSize))
	endpoint.RawQuery = query.Encode()
	req, err := http.NewRequestWithContext(requestCtx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("build Artificial Analysis quality request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "good-vibes")
	req.Header.Set("X-Api-Key", opts.APIKey)
	resp, err := opts.Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch Artificial Analysis quality: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized, http.StatusForbidden:
		return nil, errors.New("artificial analysis rejected the API key")
	case http.StatusTooManyRequests:
		return nil, errors.New("artificial analysis rate limit reached; using cached quality")
	default:
		return nil, fmt.Errorf("fetch Artificial Analysis quality: %s", resp.Status)
	}
	return parseResponse(io.LimitReader(resp.Body, maxPageBytes))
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
	file, err := os.CreateTemp(dir, "quality-*.json")
	if err != nil {
		return
	}
	name := file.Name()
	defer func() { _ = os.Remove(name) }()
	err = json.NewEncoder(file).Encode(cacheFile{
		FetchedAt: opts.Now(),
		Models:    catalog.models,
	})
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
