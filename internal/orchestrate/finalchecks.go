package orchestrate

import (
	"context"
	"sync"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/gate"
)

// finalChecks is the final gate's cache for one orchestrator process: the
// passes earned since it started, and per opted-in check, the fresh_paths
// digest its last fresh pass covered. A fresh pass answers a later attempt
// without rerunning the check, while a check that never opted in skips the
// store entirely. A resume starts a new process with an empty cache, so the
// gate proves every opted-in check fresh again after time stopped.
type finalChecks struct {
	mu    sync.Mutex
	store *gate.MemoryStore
	marks map[string]string
}

// newFinalChecks returns an empty cache.
func newFinalChecks() *finalChecks {
	return &finalChecks{store: gate.NewMemoryStore(), marks: map[string]string{}}
}

// finalChecks returns this process's final-gate cache, creating it once.
func (r *runner) finalChecks() *finalChecks {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.finalCheckCache == nil {
		r.finalCheckCache = newFinalChecks()
	}
	return r.finalCheckCache
}

// plan reports which opted-in checks run their fresh command this attempt, and
// the store the gate may use. A gate whose checks all skip the fresh-once rule
// gets no store and no fresh set, so it behaves exactly as it always has. An
// opted-in check runs fresh when it has no mark, when its fresh_paths digest
// moved, or when the digest cannot be read, because an unreadable mark must not
// buy trust.
func (c *finalChecks) plan(
	ctx context.Context,
	dir string,
	checks []config.CheckConfig,
) (map[string]bool, gate.Store) {
	if !anyFresh(checks) {
		return nil, nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	fresh := map[string]bool{}
	for _, check := range checks {
		if check.Fresh == "" {
			continue
		}
		digest, ok := freshPathDigest(ctx, dir, check)
		mark, marked := c.marks[check.Name]
		if !ok || !marked || mark != digest {
			fresh[check.Name] = true
		}
	}
	return fresh, c.store
}

// observe updates the fresh marks from one gate result. A pass in fresh mode
// records the fresh_paths digest it covered, so later attempts can trust the
// cache. A failure drops the mark, so the attempt after a fix proves the check
// fresh. Every other outcome leaves the mark alone: a cached pass already
// matched it, a skipped check never ran, and a reused pass came from this
// process's own fresh run.
func (c *finalChecks) observe(
	ctx context.Context,
	dir string,
	checks []config.CheckConfig,
	verification gate.Result,
) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, check := range checks {
		if check.Fresh == "" {
			continue
		}
		outcome, ok := checkResult(verification, check.Name)
		if !ok {
			continue
		}
		if outcome.Status == gate.Failed {
			delete(c.marks, check.Name)
			continue
		}
		if outcome.Mode != gate.ModeFresh {
			continue
		}
		digest, ok := freshPathDigest(ctx, dir, check)
		if !ok {
			delete(c.marks, check.Name)
			continue
		}
		c.marks[check.Name] = digest
	}
}

// anyFresh reports whether some check opts into the fresh-once rule.
func anyFresh(checks []config.CheckConfig) bool {
	for _, check := range checks {
		if check.Fresh != "" {
			return true
		}
	}
	return false
}

// freshRunAll names every opted-in check, so a gate that cannot trust its
// process cache runs each one's fresh command.
func freshRunAll(checks []config.CheckConfig) map[string]bool {
	fresh := map[string]bool{}
	for _, check := range checks {
		if check.Fresh != "" {
			fresh[check.Name] = true
		}
	}
	return fresh
}

// freshPathDigest hashes the inputs a tool's cache cannot see. No patterns
// means the mark never moves, so only the first attempt in a process runs
// fresh.
func freshPathDigest(ctx context.Context, dir string, check config.CheckConfig) (string, bool) {
	if len(check.FreshPaths) == 0 {
		return "", true
	}
	digest, err := gate.InputDigest(ctx, dir, check.FreshPaths)
	if err != nil {
		return "", false
	}
	return digest, true
}

// checkResult finds one check's outcome by name.
func checkResult(verification gate.Result, name string) (gate.CheckResult, bool) {
	for _, check := range verification.Checks {
		if check.Name == name {
			return check, true
		}
	}
	return gate.CheckResult{}, false
}
