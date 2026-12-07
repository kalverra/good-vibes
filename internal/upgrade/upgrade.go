// Package upgrade reads the latest good-vibes release and decides when to tell a
// person a newer one exists. The answer is cached under the user cache
// directory so a normal command stays offline and a notice shows once a day.
package upgrade

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"golang.org/x/mod/semver"

	"github.com/kalverra/good-vibes/internal/config"
)

const (
	// DefaultURL is the GitHub latest-release endpoint. Its tag_name is the
	// newest tagged release, which is what `go install` and the tap install.
	DefaultURL = "https://api.github.com/repos/kalverra/good-vibes/releases/latest"
	// CacheTTL is how long one checked release stays fresh.
	CacheTTL = 24 * time.Hour
	// DefaultTimeout bounds one release check.
	DefaultTimeout = 2 * time.Second
	// maxReleaseBytes guards the decoder against a huge or endless response.
	maxReleaseBytes = 1 << 20
)

// noticeTTL is how long one shown notice suppresses the next one. It matches
// CacheTTL so an upgrade is mentioned once a day at most.
const noticeTTL = CacheTTL

// Options configures one upgrade read. The zero value uses the GitHub API, the
// user cache directory, a two second timeout, and the real clock.
type Options struct {
	// CachePath overrides the cache file. Empty uses the user cache dir.
	CachePath string
	// URL overrides the latest-release endpoint. Empty uses DefaultURL.
	URL string
	// Client performs the download. Nil builds one with Timeout.
	Client *http.Client
	// Now reads the clock. Nil uses time.Now.
	Now func() time.Time
	// Timeout bounds one release check. Zero uses DefaultTimeout.
	Timeout time.Duration
}

// Cached returns the last known latest release tag and whether a refresh is
// due. An empty latest with a due refresh means no usable cache exists. A
// malformed stored tag reads as no latest, so a bad cache never becomes a
// notice.
func Cached(opts Options) (latest string, due bool) {
	opts = withDefaults(opts)
	cache := loadCache(opts)
	latest = normalize(cache.Latest)
	if cache.CheckedAt.IsZero() {
		return latest, true
	}
	age := opts.Now().Sub(cache.CheckedAt)
	return latest, age < 0 || age > CacheTTL
}

// Refresh fetches the latest release tag and records the attempt. The checked
// time moves forward before the request starts, so a command that exits or
// drops a slow read still counts today's try and keeps the last known tag. That
// makes an offline laptop check once a day rather than once a command.
func Refresh(ctx context.Context, opts Options) (string, error) {
	opts = withDefaults(opts)
	updateCache(opts, func(cache *cacheFile) bool {
		cache.CheckedAt = opts.Now()
		return true
	})
	latest, err := fetch(ctx, opts)
	if err != nil {
		return "", err
	}
	updateCache(opts, func(cache *cacheFile) bool {
		cache.Latest = latest
		return true
	})
	return latest, nil
}

// Notify reports whether an upgrade notice is due and records that it was
// shown. current is the running binary's version; latest is the newest known
// release. A malformed version, an equal or older latest, and a notice already
// shown today all return false. No cache file means there is nowhere to record
// the notice, so it stays off rather than repeating on every command.
func Notify(current, latest string, opts Options) bool {
	opts = withDefaults(opts)
	if opts.CachePath == "" {
		return false
	}
	if _, _, ok := newer(current, latest); !ok {
		return false
	}
	shown := false
	updateCache(opts, func(cache *cacheFile) bool {
		now := opts.Now()
		if !cache.NotifiedAt.IsZero() {
			age := now.Sub(cache.NotifiedAt)
			if age >= 0 && age < noticeTTL {
				return false
			}
		}
		cache.NotifiedAt = now
		shown = true
		return true
	})
	return shown
}

// Message formats the one-line upgrade notice for a newer release, returning
// the canonical tags in the text, or "" when latest is not newer than current.
// It normalizes both versions the same way Notify does, so a caller only prints
// the line it gets back.
func Message(current, latest string) string {
	have, newest, ok := newer(current, latest)
	if !ok {
		return ""
	}
	return fmt.Sprintf(
		"good-vibes %s is out (you have %s). Upgrade, then run good-vibes update in each repo.",
		newest,
		have,
	)
}

// newer normalizes both versions and reports whether latest names a newer
// release than current.
func newer(current, latest string) (have, newest string, ok bool) {
	have = normalize(current)
	newest = normalize(latest)
	if have == "" || newest == "" || semver.Compare(newest, have) <= 0 {
		return "", "", false
	}
	return have, newest, true
}

// normalize reads a clean release tag, returning the canonical vX.Y.Z form or
// an empty string for a development build or a malformed value.
func normalize(have string) string {
	version, ok := config.ReleaseVersion(have)
	if !ok {
		return ""
	}
	return version
}

// fetch downloads the latest release and returns its tag.
func fetch(ctx context.Context, opts Options) (string, error) {
	requestCtx, cancel := context.WithTimeout(ctx, opts.Timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(requestCtx, http.MethodGet, opts.URL, nil)
	if err != nil {
		return "", fmt.Errorf("build upgrade request: %w", err)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "good-vibes")
	resp, err := opts.Client.Do(req)
	if err != nil {
		return "", fmt.Errorf("fetch latest good-vibes release: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("fetch latest good-vibes release: %s", resp.Status)
	}
	var release struct {
		TagName string `json:"tag_name"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxReleaseBytes)).Decode(&release); err != nil {
		return "", fmt.Errorf("decode latest good-vibes release: %w", err)
	}
	latest := normalize(release.TagName)
	if latest == "" {
		return "", fmt.Errorf("latest good-vibes release tag %q is not a release version", release.TagName)
	}
	return latest, nil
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
