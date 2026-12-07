package cli

import (
	"context"
	"path/filepath"
	"strings"
	"time"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/upgrade"
)

// noticeGrace bounds how long the post-run hook waits for a background release
// check. A check still running past it is dropped: the cache keeps the attempt
// for the next command, and a command never waits on the network.
const noticeGrace = 300 * time.Millisecond

// upgradeCheck carries one command's release read from the pre-run hook to the
// post-run hook. latest is the cached tag; pending receives a refreshed tag
// when one is on the way.
type upgradeCheck struct {
	current string
	latest  string
	pending <-chan string
	opts    upgrade.Options
}

// beginUpgradeNotice starts the background release read when the notice can
// show for this command. Every rule fails closed, so a library caller, a pipe,
// CI, a development build, or a broken config never touches the network.
func (c *command) beginUpgradeNotice() {
	terminal := isTerminal(c.app.Stdout) && isTerminal(c.app.Stderr)
	if !noticeEligible(c.app.Environ, terminal, c.app.Version) {
		return
	}
	loaded, _, err := c.load()
	if err != nil || !loaded.Config.UpgradeNotice {
		return
	}
	opts := c.upgradeOptions()
	latest, due := upgrade.Cached(opts)
	check := &upgradeCheck{current: c.app.Version, latest: latest, opts: opts}
	if due {
		pending := make(chan string, 1)
		check.pending = pending
		go func() {
			fetched, err := c.latestRelease(context.Background(), opts)
			if err != nil {
				fetched = ""
			}
			pending <- fetched
		}()
	}
	c.notice = check
}

// finishUpgradeNotice waits at most noticeGrace for the background read, then
// prints the notice once a day when a newer release exists.
func (c *command) finishUpgradeNotice() {
	check := c.notice
	c.notice = nil
	if check == nil {
		return
	}
	latest := check.latest
	if check.pending != nil {
		timer := time.NewTimer(noticeGrace)
		defer timer.Stop()
		select {
		case fetched := <-check.pending:
			if fetched != "" {
				latest = fetched
			}
		case <-timer.C:
		}
	}
	if !upgrade.Notify(check.current, latest, check.opts) {
		return
	}
	current := check.current
	if canonical, ok := config.ReleaseVersion(current); ok {
		current = canonical
	}
	if canonical, ok := config.ReleaseVersion(latest); ok {
		latest = canonical
	}
	writef(c.app.Stderr,
		"good-vibes %s is out (you have %s). Upgrade, then run good-vibes update in each repo.\n",
		latest, current)
}

// noticeEligible applies the cheap rules before anything reads config or the
// network: the real binary supplies an environment, both streams are
// terminals, CI is off, and the running binary is a clean release.
func noticeEligible(environ []string, terminal bool, version string) bool {
	if environ == nil || !terminal {
		return false
	}
	if environmentSet(environ, "CI") || environmentSet(environ, "GITHUB_ACTIONS") {
		return false
	}
	_, ok := config.ReleaseVersion(version)
	return ok
}

// latestRelease reads the newest release through the injected seam or the real
// cached GitHub read.
func (c *command) latestRelease(ctx context.Context, opts upgrade.Options) (string, error) {
	if c.app.Latest != nil {
		return c.app.Latest(ctx)
	}
	return upgrade.Refresh(ctx, opts)
}

// upgradeOptions builds the upgrade cache settings. The cache lives beside the
// discovery cache so one test temp dir covers both.
func (c *command) upgradeOptions() upgrade.Options {
	opts := upgrade.Options{Now: c.app.Now}
	if c.app.CachePath != "" {
		opts.CachePath = filepath.Join(filepath.Dir(c.app.CachePath), "upgrade.json")
	}
	return opts
}

// environmentSet reports whether environ names key with a value that is not an
// explicit false. A missing key reads as unset.
func environmentSet(environ []string, key string) bool {
	for _, entry := range environ {
		name, value, ok := strings.Cut(entry, "=")
		if !ok || name != key {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(value)) {
		case "", "0", "false", "no", "off":
			return false
		default:
			return true
		}
	}
	return false
}
