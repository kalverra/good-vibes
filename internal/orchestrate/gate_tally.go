package orchestrate

import (
	"github.com/kalverra/good-vibes/internal/gate"
)

// RecordCheckTally folds one gate's per-check results into the run's gate
// tally. Every gate counts, so a summary can compare a turn's raw command with
// the whole run's gate work instead of the last verify rows the record keeps.
func (c *recorder) RecordCheckTally(checks []gate.CheckResult) {
	if len(checks) == 0 {
		return
	}
	c.r.mu.Lock()
	defer c.r.mu.Unlock()
	c.r.run.GateChecks = mergeCheckTally(c.r.run.GateChecks, checks)
}

// mergeCheckTally adds one gate's results to the existing tallies, keeping the
// order a check first appeared.
func mergeCheckTally(existing []CheckTally, checks []gate.CheckResult) []CheckTally {
	tallies := make(map[string]CheckTally, len(existing)+len(checks))
	order := make([]string, 0, len(existing)+len(checks))
	for _, tally := range existing {
		if tally.Name == "" {
			continue
		}
		if _, ok := tallies[tally.Name]; !ok {
			order = append(order, tally.Name)
		}
		tallies[tally.Name] = tally
	}
	for _, check := range checks {
		if check.Name == "" {
			continue
		}
		tally, ok := tallies[check.Name]
		if !ok {
			order = append(order, check.Name)
		}
		tally.Name = check.Name
		switch {
		case check.Reused != nil:
			tally.Reused++
		case check.Status == gate.Passed || check.Status == gate.Failed:
			tally.Runs++
			tally.DurationMS += max(check.Duration.Milliseconds(), 0)
		}
		tallies[check.Name] = tally
	}
	merged := make([]CheckTally, 0, len(order))
	for _, name := range order {
		tally := tallies[name]
		if tally.Runs == 0 && tally.Reused == 0 && tally.DurationMS == 0 {
			continue
		}
		merged = append(merged, tally)
	}
	return merged
}
