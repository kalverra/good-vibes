package orchestrate

import (
	"time"

	"github.com/kalverra/good-vibes/internal/harness"
)

// Usage is active time, spend, and tokens for any slice of a run. CostUSD
// counts only when HasCost is true. CacheReadTokens is part of InputTokens.
// Roles splits the same numbers by role; a role entry never has its own Roles.
type Usage struct { //nolint:recvcheck // Add and Empty work on values; Record and RecordTurn mutate open windows
	DurationMS      int64            `json:"duration_ms,omitempty"`
	CostUSD         float64          `json:"cost_usd,omitempty"`
	HasCost         bool             `json:"has_cost,omitempty"`
	InputTokens     int              `json:"input_tokens,omitempty"`
	OutputTokens    int              `json:"output_tokens,omitempty"`
	CacheReadTokens int              `json:"cache_read_tokens,omitempty"`
	Roles           map[string]Usage `json:"roles,omitempty"`
}

// Add sums two usage values and merges their role breakdowns into a new map.
// Unknown cost on either side does not contribute to CostUSD, and HasCost is the
// logical OR. Add never mutates either input's Roles map, and any nested Roles
// on a role entry are ignored.
func (u Usage) Add(o Usage) Usage {
	res := Usage{
		DurationMS:      u.DurationMS + o.DurationMS,
		InputTokens:     u.InputTokens + o.InputTokens,
		OutputTokens:    u.OutputTokens + o.OutputTokens,
		CacheReadTokens: u.CacheReadTokens + o.CacheReadTokens,
		HasCost:         u.HasCost || o.HasCost,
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
			res.Roles[name] = mergeRoleEntry(Usage{}, role)
		}
		for name, role := range o.Roles {
			res.Roles[name] = mergeRoleEntry(res.Roles[name], role)
		}
	}
	return res
}

// mergeRoleEntry merges scalar fields of two role entries, dropping nested roles.
func mergeRoleEntry(a, b Usage) Usage {
	res := Usage{
		DurationMS:      a.DurationMS + b.DurationMS,
		InputTokens:     a.InputTokens + b.InputTokens,
		OutputTokens:    a.OutputTokens + b.OutputTokens,
		CacheReadTokens: a.CacheReadTokens + b.CacheReadTokens,
		HasCost:         a.HasCost || b.HasCost,
	}
	if a.HasCost {
		res.CostUSD += a.CostUSD
	}
	if b.HasCost {
		res.CostUSD += b.CostUSD
	}
	return res
}

// Record folds one turn delta into the total and its role.
func (u *Usage) Record(role string, delta harness.Usage) {
	u.InputTokens += delta.InputTokens
	u.OutputTokens += delta.OutputTokens
	u.CacheReadTokens += delta.CacheReadTokens
	if delta.HasCost {
		u.CostUSD += delta.CostUSD
		u.HasCost = true
	}
	if role == "" {
		return
	}
	if u.Roles == nil {
		u.Roles = make(map[string]Usage)
	}
	r := u.Roles[role]
	r.InputTokens += delta.InputTokens
	r.OutputTokens += delta.OutputTokens
	r.CacheReadTokens += delta.CacheReadTokens
	if delta.HasCost {
		r.CostUSD += delta.CostUSD
		r.HasCost = true
	}
	u.Roles[role] = r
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

// Empty reports whether the usage has no active time, spend, tokens, or roles.
func (u Usage) Empty() bool {
	return u.DurationMS == 0 &&
		u.CostUSD == 0 &&
		!u.HasCost &&
		u.InputTokens == 0 &&
		u.OutputTokens == 0 &&
		u.CacheReadTokens == 0 &&
		len(u.Roles) == 0
}
