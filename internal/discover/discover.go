// Package discover finds which agent harnesses are installed and which models
// each one can run. Results are cached under the user cache directory so the
// picker stays fast.
package discover

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/harness"
)

const (
	// CacheTTL is how long a discovery result stays fresh.
	CacheTTL = 24 * time.Hour
	// DefaultTimeout bounds one harness's model listing.
	DefaultTimeout = 5 * time.Second
	// CacheVersion marks the cached discovery shape and the built-in model
	// lists. Bump it whenever either changes so an old cache is ignored once.
	CacheVersion = 2
)

// HarnessInfo is what discovery learned about one harness.
type HarnessInfo struct {
	Name      string   `json:"name"`
	Installed bool     `json:"installed"`
	Models    []string `json:"models,omitempty"`
}

// Options configures one discovery pass. The zero value uses real PATH
// lookups, the built-in adapters, the user cache directory, and the clock.
type Options struct {
	Config config.Config
	// CachePath overrides the cache file. Empty uses the user cache dir.
	CachePath string
	// Now reads the clock. Nil uses time.Now.
	Now func() time.Time
	// Timeout bounds one harness's model listing. Zero uses DefaultTimeout.
	Timeout time.Duration
	// LookPath finds a harness binary. Nil uses exec.LookPath.
	LookPath func(string) (string, error)
	// Lookup builds a harness adapter. Nil uses harness.Lookup.
	Lookup func(string, harness.Options) (harness.Adapter, error)
}

// DefaultCachePath returns the discovery cache file under the user cache dir.
func DefaultCachePath() (string, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("find user cache dir: %w", err)
	}
	return filepath.Join(dir, "good-vibes", "models.json"), nil
}

// Discover returns cached results while they are fresh and probes again when
// they are missing or stale.
func Discover(ctx context.Context, opts Options) ([]HarnessInfo, error) {
	opts = withDefaults(opts)
	if infos, fresh := Cached(opts); fresh {
		return infos, nil
	}
	return Refresh(ctx, opts)
}

// Cached returns the last discovery result without checking its age. A nil
// result means no usable cache; fresh reports whether it is within the TTL.
// Corrupt or unreadable cache files are treated as a miss.
func Cached(opts Options) (infos []HarnessInfo, fresh bool) {
	opts = withDefaults(opts)
	if opts.CachePath == "" {
		return nil, false
	}
	data, err := os.ReadFile(opts.CachePath)
	if err != nil {
		return nil, false
	}
	var cache cacheFile
	if err := json.Unmarshal(data, &cache); err != nil || cache.FetchedAt.IsZero() {
		return nil, false
	}
	if cache.Version != CacheVersion {
		return nil, false
	}
	if len(cache.Harnesses) == 0 {
		return nil, false
	}
	age := opts.Now().Sub(cache.FetchedAt)
	return cache.Harnesses, age >= 0 && age <= CacheTTL
}

// Refresh probes every harness and writes the result to the cache. A harness
// that fails to list its models stays installed with no models. The error is
// set only when every harness that can list models failed.
func Refresh(ctx context.Context, opts Options) ([]HarnessInfo, error) {
	opts = withDefaults(opts)
	infos, attempted, failures, firstErr := probe(ctx, opts)
	if err := ctx.Err(); err != nil {
		return infos, fmt.Errorf("discovery stopped: %w", err)
	}
	if attempted > 0 && failures == attempted {
		return infos, fmt.Errorf("no harness returned models: %w", firstErr)
	}
	writeCache(opts, infos)
	return infos, nil
}

// probe asks PATH and each installed adapter what is available.
func probe(ctx context.Context, opts Options) (infos []HarnessInfo, attempted, failures int, firstErr error) {
	names := harness.Names()
	infos = make([]HarnessInfo, 0, len(names))
	for _, name := range names {
		info := HarnessInfo{Name: name}
		binary, err := harness.Binary(name, harnessOptions(opts.Config, name))
		if err == nil {
			if _, lookErr := opts.LookPath(binary); lookErr == nil {
				info.Installed = true
			}
		}
		if info.Installed && ctx.Err() == nil {
			models, ok, err := listModels(ctx, opts, name)
			if ok {
				attempted++
			}
			if err != nil {
				failures++
				if firstErr == nil {
					firstErr = err
				}
			}
			info.Models = models
		}
		infos = append(infos, info)
	}
	return infos, attempted, failures, firstErr
}

// listModels calls one installed adapter's Discoverer. ok is false when the
// harness has no Discoverer and there was nothing to attempt.
func listModels(
	ctx context.Context,
	opts Options,
	name string,
) (models []string, ok bool, err error) {
	adapter, err := opts.Lookup(name, harnessOptions(opts.Config, name))
	if err != nil {
		return nil, false, nil
	}
	discoverer, ok := adapter.(harness.Discoverer)
	if !ok {
		return nil, false, nil
	}
	modelCtx, cancel := context.WithTimeout(ctx, opts.Timeout)
	defer cancel()
	models, err = discoverer.Models(modelCtx)
	if err != nil {
		return nil, true, fmt.Errorf("%s models: %w", name, err)
	}
	return models, true, nil
}

// cacheFile is the JSON shape of the discovery cache.
type cacheFile struct {
	Version   int           `json:"version"`
	FetchedAt time.Time     `json:"fetched_at"`
	Harnesses []HarnessInfo `json:"harnesses"`
}

// writeCache stores a result. Cache failures are not fatal: discovery still
// returns what it found, and the next run probes again.
func writeCache(opts Options, infos []HarnessInfo) {
	if opts.CachePath == "" {
		return
	}
	encoded, err := json.Marshal(cacheFile{
		Version:   CacheVersion,
		FetchedAt: opts.Now(),
		Harnesses: infos,
	})
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(opts.CachePath), 0o750); err != nil {
		return
	}
	_ = os.WriteFile(opts.CachePath, encoded, 0o600)
}

// withDefaults fills the injectable seams so tests can replace them.
func withDefaults(opts Options) Options {
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.Timeout <= 0 {
		opts.Timeout = DefaultTimeout
	}
	if opts.LookPath == nil {
		opts.LookPath = exec.LookPath
	}
	if opts.Lookup == nil {
		opts.Lookup = harness.Lookup
	}
	if opts.CachePath == "" {
		if path, err := DefaultCachePath(); err == nil {
			opts.CachePath = path
		}
	}
	return opts
}

// harnessOptions maps the merged config onto one harness's options.
func harnessOptions(cfg config.Config, name string) harness.Options {
	settings := cfg.Harness[name]
	return harness.Options{
		Tiers:         settings.Tiers,
		Command:       settings.Command,
		ReadOnlyAgent: settings.ReadOnlyAgent,
	}
}
