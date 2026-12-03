package orchestrate

import (
	"sort"
	"time"

	"github.com/kalverra/good-vibes/internal/harness"
)

// Usage is active time, spend, and tokens for any slice of a run. CostUSD
// counts only when HasCost is true. CacheReadTokens and CacheWriteTokens are
// parts of InputTokens. ModelMS, CommandMS, and VerifyMS split the time into
// model streaming, tool commands, and gate checks; a harness that reports no
// split leaves the first two zero. Roles splits the same numbers by role, and
// Models splits them by the model that spent them; a role or model entry never
// has its own Roles or Models.
type Usage struct { //nolint:recvcheck // Add and Empty work on values; Record and RecordTurn mutate open windows
	DurationMS       int64            `json:"duration_ms,omitempty"`
	ModelMS          int64            `json:"model_ms,omitempty"`
	CommandMS        int64            `json:"command_ms,omitempty"`
	VerifyMS         int64            `json:"verify_ms,omitempty"`
	CostUSD          float64          `json:"cost_usd,omitempty"`
	HasCost          bool             `json:"has_cost,omitempty"`
	InputTokens      int              `json:"input_tokens,omitempty"`
	OutputTokens     int              `json:"output_tokens,omitempty"`
	CacheReadTokens  int              `json:"cache_read_tokens,omitempty"`
	CacheWriteTokens int              `json:"cache_write_tokens,omitempty"`
	Roles            map[string]Usage `json:"roles,omitempty"`
	// Models holds leaf entries: tokens and cost, no time.
	Models map[string]Usage `json:"models,omitempty"`
}

// Add sums two usage values and merges their role and model breakdowns into new
// maps. Unknown cost on either side does not contribute to CostUSD, and HasCost
// is the logical OR. Add never mutates either input's maps, and any nested
// breakdowns on an entry are ignored.
func (u Usage) Add(o Usage) Usage {
	res := Usage{
		DurationMS:       u.DurationMS + o.DurationMS,
		ModelMS:          u.ModelMS + o.ModelMS,
		CommandMS:        u.CommandMS + o.CommandMS,
		VerifyMS:         u.VerifyMS + o.VerifyMS,
		InputTokens:      u.InputTokens + o.InputTokens,
		OutputTokens:     u.OutputTokens + o.OutputTokens,
		CacheReadTokens:  u.CacheReadTokens + o.CacheReadTokens,
		CacheWriteTokens: u.CacheWriteTokens + o.CacheWriteTokens,
		HasCost:          u.HasCost || o.HasCost,
	}
	if u.HasCost {
		res.CostUSD += u.CostUSD
	}
	if o.HasCost {
		res.CostUSD += o.CostUSD
	}
	if len(u.Roles) > 0 || len(o.Roles) > 0 {
		res.Roles = make(map[string]Usage, len(u.Roles)+len(o.Roles))
		for name, role := range u.Roles {
			res.Roles[name] = mergeLeafEntry(Usage{}, role)
		}
		for name, role := range o.Roles {
			res.Roles[name] = mergeLeafEntry(res.Roles[name], role)
		}
	}
	if len(u.Models) > 0 || len(o.Models) > 0 {
		res.Models = make(map[string]Usage, len(u.Models)+len(o.Models))
		for name, model := range u.Models {
			res.Models[name] = mergeLeafEntry(Usage{}, model)
		}
		for name, model := range o.Models {
			res.Models[name] = mergeLeafEntry(res.Models[name], model)
		}
	}
	return res
}

// mergeLeafEntry merges scalar fields of two leaf entries, dropping nested
// breakdowns.
func mergeLeafEntry(a, b Usage) Usage {
	res := Usage{
		DurationMS:       a.DurationMS + b.DurationMS,
		ModelMS:          a.ModelMS + b.ModelMS,
		CommandMS:        a.CommandMS + b.CommandMS,
		VerifyMS:         a.VerifyMS + b.VerifyMS,
		InputTokens:      a.InputTokens + b.InputTokens,
		OutputTokens:     a.OutputTokens + b.OutputTokens,
		CacheReadTokens:  a.CacheReadTokens + b.CacheReadTokens,
		CacheWriteTokens: a.CacheWriteTokens + b.CacheWriteTokens,
		HasCost:          a.HasCost || b.HasCost,
	}
	if a.HasCost {
		res.CostUSD += a.CostUSD
	}
	if b.HasCost {
		res.CostUSD += b.CostUSD
	}
	return res
}

// Record folds one turn delta into the total, its role, and its model. An empty
// role or model skips that breakdown. The turn's model and command time lands on
// the total and its role entry; the model entry keeps only spend.
func (u *Usage) Record(role, model string, delta harness.Usage) {
	u.InputTokens += delta.InputTokens
	u.OutputTokens += delta.OutputTokens
	u.CacheReadTokens += delta.CacheReadTokens
	u.CacheWriteTokens += delta.CacheWriteTokens
	u.ModelMS += delta.ModelMS
	u.CommandMS += delta.CommandMS
	if delta.HasCost {
		u.CostUSD += delta.CostUSD
		u.HasCost = true
	}
	if role != "" {
		if u.Roles == nil {
			u.Roles = make(map[string]Usage)
		}
		u.Roles[role] = recordDelta(u.Roles[role], delta)
	}
	if model != "" {
		if u.Models == nil {
			u.Models = make(map[string]Usage)
		}
		u.Models[model] = recordModelDelta(u.Models[model], delta)
	}
}

// recordDelta folds one harness delta into a role entry: spend plus the model
// and command time its turns spent.
func recordDelta(entry Usage, delta harness.Usage) Usage {
	entry = recordModelDelta(entry, delta)
	entry.ModelMS += delta.ModelMS
	entry.CommandMS += delta.CommandMS
	return entry
}

// recordModelDelta folds one harness delta's tokens and cost into a leaf entry.
func recordModelDelta(entry Usage, delta harness.Usage) Usage {
	entry.InputTokens += delta.InputTokens
	entry.OutputTokens += delta.OutputTokens
	entry.CacheReadTokens += delta.CacheReadTokens
	entry.CacheWriteTokens += delta.CacheWriteTokens
	if delta.HasCost {
		entry.CostUSD += delta.CostUSD
		entry.HasCost = true
	}
	return entry
}

// RecordTurn records a role's turn time.
func (u *Usage) RecordTurn(role string, d time.Duration) {
	if role == "" {
		return
	}
	ms := max(d, 0).Milliseconds()
	if u.Roles == nil {
		u.Roles = make(map[string]Usage)
	}
	r := u.Roles[role]
	r.DurationMS += ms
	u.Roles[role] = r
}

// RecordVerify records one gate's wall-clock time.
func (u *Usage) RecordVerify(d time.Duration) {
	u.VerifyMS += max(d, 0).Milliseconds()
}

// Empty reports whether the usage has no active time, spend, tokens, or
// breakdowns.
func (u Usage) Empty() bool {
	return u.DurationMS == 0 &&
		u.ModelMS == 0 &&
		u.CommandMS == 0 &&
		u.VerifyMS == 0 &&
		u.CostUSD == 0 &&
		!u.HasCost &&
		u.InputTokens == 0 &&
		u.OutputTokens == 0 &&
		u.CacheReadTokens == 0 &&
		u.CacheWriteTokens == 0 &&
		len(u.Roles) == 0 &&
		len(u.Models) == 0
}

// HasLedger reports whether any harness recorded time the time ledger splits:
// model streaming, tool commands, or gate checks. A run saved before the ledger
// has none of them.
func (u Usage) HasLedger() bool {
	return u.ModelMS > 0 || u.CommandMS > 0 || u.VerifyMS > 0
}

// ModelUsage pairs one model's name with the leaf usage it recorded. The entry
// has tokens and spend, never time.
type ModelUsage struct {
	Model string
	Usage Usage
}

// Share is one role's fraction of a run's recorded spend and time. A share is
// zero when its denominator is zero or the role has no known cost.
type Share struct {
	Cost float64
	Time float64
}

// FreshInput is the input tokens the harness did not serve from or write to its
// cache. InputTokens includes both cache kinds, so the cache counts come out and
// the result floors at zero for a harness that reports more cache than input.
func (u Usage) FreshInput() int {
	return max(u.InputTokens-u.CacheReadTokens-u.CacheWriteTokens, 0)
}

// CacheHitRate is the fraction of input tokens served from cache, from 0 to 1.
// It is false when the usage has no input tokens, because the rate is undefined.
func (u Usage) CacheHitRate() (float64, bool) {
	if u.InputTokens == 0 {
		return 0, false
	}
	return float64(u.CacheReadTokens) / float64(u.InputTokens), true
}

// ModelsByCost lists the model entries for display, highest spend first, then
// most tokens, then name. An unpriced model counts as zero spend and sorts after
// the priced ones.
func (u Usage) ModelsByCost() []ModelUsage {
	if len(u.Models) == 0 {
		return nil
	}
	models := make([]ModelUsage, 0, len(u.Models))
	for name, usage := range u.Models {
		models = append(models, ModelUsage{Model: name, Usage: usage})
	}
	sort.Slice(models, func(i, j int) bool {
		a, b := models[i], models[j]
		if aCost, bCost := a.Usage.sortCost(), b.Usage.sortCost(); aCost != bCost {
			return aCost > bCost
		}
		if aTokens, bTokens := a.Usage.TotalTokens(), b.Usage.TotalTokens(); aTokens != bTokens {
			return aTokens > bTokens
		}
		return a.Model < b.Model
	})
	return models
}

// sortCost is the spend a model sorts by: unknown cost counts as zero.
func (u Usage) sortCost() float64 {
	if !u.HasCost {
		return 0
	}
	return u.CostUSD
}

// TotalTokens counts the input and output tokens a model or usage entry spent.
func (u Usage) TotalTokens() int {
	return u.InputTokens + u.OutputTokens
}

// RoleShares computes each role's fraction of the summed role spend and time.
// The denominator is the role entries, so a turn with no role cannot skew the
// shares. Unknown role cost is skipped, and a role with no known cost gets zero.
func (u Usage) RoleShares() map[string]Share {
	if len(u.Roles) == 0 {
		return nil
	}
	var costTotal float64
	var timeTotal int64
	for _, role := range u.Roles {
		if role.HasCost {
			costTotal += role.CostUSD
		}
		timeTotal += role.DurationMS
	}
	shares := make(map[string]Share, len(u.Roles))
	for name, role := range u.Roles {
		var share Share
		if role.HasCost && costTotal > 0 {
			share.Cost = role.CostUSD / costTotal
		}
		if timeTotal > 0 {
			share.Time = float64(role.DurationMS) / float64(timeTotal)
		}
		shares[name] = share
	}
	return shares
}

// CostPerTask is the spend per finished task. It is false when the usage has no
// known cost or no task has finished, because the number would be undefined.
func CostPerTask(u Usage, tasksDone int) (float64, bool) {
	if !u.HasCost || tasksDone <= 0 {
		return 0, false
	}
	return u.CostUSD / float64(tasksDone), true
}
