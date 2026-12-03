package orchestrate

import (
	"strings"
	"time"

	"github.com/kalverra/good-vibes/internal/fix"
)

// refreshForecast records whether the newest checkpoint tree would conflict
// with the base branch's local tip. It reads only local refs and writes no
// worktree, so a checkpoint save can call it without disturbing the run. A
// clean forecast keeps Conflicts empty and every view draws nothing.
func (r *runner) refreshForecast(tree string) {
	if r.repo == nil || strings.TrimSpace(tree) == "" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	base := strings.TrimSpace(r.run.BaseBranch)
	if base == "" {
		return
	}
	tip, ok, err := r.repo.RefHash("refs/heads/" + base)
	if err != nil || !ok {
		return
	}
	if forecast := r.forecastFor(tip, tree); forecast != nil {
		r.run.Forecast = forecast
	}
}

// forecastFor compares tree with tip. A tip that the run base already contains
// cannot conflict, so it costs one ancestor check and no merge. A failed merge
// leaves the saved forecast alone. The caller holds r.mu.
func (r *runner) forecastFor(tip, tree string) *Forecast {
	forecast := &Forecast{
		BaseTip: tip,
		At:      r.opts.Now().UTC().Format(time.RFC3339),
	}
	if tip == r.run.Base {
		return forecast
	}
	ancestor, err := r.repo.IsAncestor(tip, r.run.Base)
	if err != nil || ancestor {
		return forecast
	}
	merged, err := r.repo.MergeTrees(r.run.Base, tip, tree)
	if err != nil {
		return nil
	}
	// The binary regenerates a derived file a merge conflicts in, so a warning
	// about it would name work no worker has to do.
	for _, path := range merged.Conflicts {
		if fix.IsDerived(r.opts.Config.Docs, path) {
			continue
		}
		forecast.Conflicts = append(forecast.Conflicts, path)
	}
	return forecast
}
