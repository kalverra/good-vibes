package upgrade

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// cacheMu serializes reads and writes of the one cache file. The refresh runs
// in the background, so a notice and a slower refresh must not overwrite each
// other's fields.
var cacheMu sync.Mutex

// cacheFile is the upgrade state stored on disk. CheckedAt records the last
// attempt even when the fetch failed, so an offline machine retries once a day.
type cacheFile struct {
	CheckedAt  time.Time `json:"checked_at"`
	Latest     string    `json:"latest,omitempty"`
	NotifiedAt time.Time `json:"notified_at"`
}

// DefaultCachePath returns the upgrade cache file under the user cache dir.
func DefaultCachePath() (string, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("find user cache dir: %w", err)
	}
	return filepath.Join(dir, "good-vibes", "upgrade.json"), nil
}

// loadCache reads the cache under the lock. Corrupt or unreadable files read as
// an empty cache, so the next check runs as if none existed.
func loadCache(opts Options) cacheFile {
	cacheMu.Lock()
	defer cacheMu.Unlock()
	return readCache(opts)
}

// readCache reads the cache without locking. The caller holds cacheMu and has
// already resolved the path through withDefaults.
func readCache(opts Options) cacheFile {
	file, err := os.Open(opts.CachePath)
	if err != nil {
		return cacheFile{}
	}
	defer func() { _ = file.Close() }()
	var cache cacheFile
	if err := json.NewDecoder(file).Decode(&cache); err != nil {
		return cacheFile{}
	}
	return cache
}

// updateCache reads, changes, and writes the cache under the lock. A change
// that reports false leaves the file alone, so a suppressed notice costs no
// write.
func updateCache(opts Options, change func(*cacheFile) bool) {
	if opts.CachePath == "" {
		return
	}
	cacheMu.Lock()
	defer cacheMu.Unlock()
	cache := readCache(opts)
	if !change(&cache) {
		return
	}
	writeCache(opts.CachePath, cache)
}

// writeCache stores the cache atomically. Cache failures are ignored: the next
// run checks again, and a notice is worth no extra error. The caller has
// already resolved a non-empty path through updateCache.
func writeCache(path string, cache cacheFile) {
	encoded, err := json.Marshal(cache)
	if err != nil {
		return
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return
	}
	file, err := os.CreateTemp(dir, "upgrade-*.json")
	if err != nil {
		return
	}
	name := file.Name()
	defer func() { _ = os.Remove(name) }()
	if _, err := file.Write(encoded); err != nil {
		_ = file.Close()
		return
	}
	if err := file.Close(); err != nil {
		return
	}
	// CreateTemp already made the file 0600, and the rename keeps that mode.
	_ = os.Rename(name, path)
}
