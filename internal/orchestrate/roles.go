package orchestrate

import (
	"errors"
	"fmt"
	"strings"

	"github.com/kalverra/good-vibes/internal/config"
)

// Role is one harness and model choice. Tier names a model in the harness tier
// map; Model names a harness model directly. Model wins when both are set.
// Effort is the reasoning level the harness is asked for; empty uses the
// harness default.
type Role struct {
	Harness string `json:"harness"`
	Tier    string `json:"tier,omitempty"`
	Model   string `json:"model,omitempty"`
	Effort  string `json:"effort,omitempty"`
}

// String renders the role as a flag or config spells it. An exact model uses
// "@" so it cannot be mistaken for a tier. A non-empty effort follows a "#".
func (r Role) String() string {
	var base string
	switch {
	case r.Model != "":
		base = r.Harness + "@" + r.Model
	case r.Tier != "":
		base = r.Harness + ":" + r.Tier
	default:
		base = r.Harness
	}
	if r.Effort != "" {
		return base + "#" + r.Effort
	}
	return base
}

// IsZero reports whether the role names nothing.
func (r Role) IsZero() bool {
	return r.Harness == "" && r.Tier == "" && r.Model == ""
}

// ModelFor resolves the role's harness model. An exact model wins; otherwise a
// tier is looked up and an unknown tier leaves the harness default.
func (r Role) ModelFor(tiers map[string]string) string {
	if r.Model != "" {
		return r.Model
	}
	return tiers[r.Tier]
}

// sameReviewers compares reviewer lists without the run-owned round budget.
func sameReviewers(a, b []Role) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// Roles is the worker and reviewer lineup for a run or one phase.
type Roles struct {
	Worker    Role   `json:"worker"`
	Reviewers []Role `json:"reviewers,omitempty"`
	MaxRounds int    `json:"max_rounds"`
	// Cadence is when this phase's reviewers run: "change", "phase", or
	// "task". An empty value uses the run's default cadence.
	Cadence string `json:"cadence,omitempty"`
}

// Equal reports whether two lineups have the same agents and round limit.
func (r Roles) Equal(other Roles) bool {
	if r.Worker != other.Worker || r.MaxRounds != other.MaxRounds {
		return false
	}
	if len(r.Reviewers) != len(other.Reviewers) {
		return false
	}
	for i := range r.Reviewers {
		if r.Reviewers[i] != other.Reviewers[i] {
			return false
		}
	}
	return true
}

// Validate checks the invariants the loop relies on. Its messages name the
// config keys, so a bad profile or flag points at the setting to change.
func (r Roles) Validate() error {
	if r.Worker.Harness == "" {
		return errors.New("implement.worker has no harness")
	}
	if r.MaxRounds < 1 {
		return errors.New("implement.max_rounds must be at least 1")
	}
	seen := make(map[string]bool, len(r.Reviewers))
	for _, reviewer := range r.Reviewers {
		if reviewer.Harness == "" {
			return errors.New("implement.reviewers has a reviewer with no harness")
		}
		if seen[reviewer.String()] {
			return fmt.Errorf(
				"implement.reviewers has two reviewers with %q; use different harnesses or models",
				reviewer.String(),
			)
		}
		seen[reviewer.String()] = true
	}
	switch r.Cadence {
	case "", config.CadenceChange, config.CadencePhase, config.CadenceTask:
	default:
		return fmt.Errorf(
			"cadence must be %s, %s, or %s, got %q",
			config.CadenceChange,
			config.CadencePhase,
			config.CadenceTask,
			r.Cadence,
		)
	}
	return nil
}

// Where the final gate's reviewers came from.
const (
	// FinalReviewersFromFinal means implement.final.reviewers set them.
	FinalReviewersFromFinal = "final"
	// FinalReviewersFromRun means they fell back to the run's reviewers.
	FinalReviewersFromRun = "run"
	// FinalReviewersFromPair means they fell back to the pair's reviewers.
	FinalReviewersFromPair = "pair"
)

// FinalRoles is the lineup and round budget for the final gate.
type FinalRoles struct {
	Worker    Role
	Reviewers []Role
	MaxRounds int
	// ReviewersFrom is FinalReviewersFromFinal when
	// implement.final.reviewers set the reviewers, FinalReviewersFromPair when
	// they fell back to the run's pair, or FinalReviewersFromRun when they
	// fell back to the run's reviewers.
	ReviewersFrom string
}

// ResolveFinalRoles reads the final worker, reviewers, and round budget from
// config. An empty final worker inherits the last phase's worker, reviewers
// inherit the final worker's harness, and a zero round budget inherits the
// run's budget. When implement.final.reviewers is empty and fallback is not,
// the gate uses the fallback reviewers and marks them as the run's.
func ResolveFinalRoles(cfg config.Config, last Roles, fallback []Role) (FinalRoles, error) {
	final := FinalRoles{
		Worker:    last.Worker,
		MaxRounds: last.MaxRounds,
	}
	if strings.TrimSpace(cfg.Implement.Final.Worker) != "" {
		worker, err := parseRole(
			cfg.Implement.Final.Worker,
			cfg.DefaultHarness,
			KnownHarnesses(cfg),
		)
		if err != nil {
			return FinalRoles{}, fmt.Errorf("implement.final.worker: %w", err)
		}
		final.Worker = worker
	}
	if cfg.Implement.Final.MaxRounds > 0 {
		final.MaxRounds = cfg.Implement.Final.MaxRounds
	}
	if final.MaxRounds < 1 {
		final.MaxRounds = cfg.Implement.MaxRounds
	}
	if final.Worker.Harness == "" {
		return FinalRoles{}, errors.New("implement.final.worker has no harness to inherit")
	}
	if final.MaxRounds < 1 {
		return FinalRoles{}, errors.New("implement.final.max_rounds must be at least 1")
	}
	known := KnownHarnesses(cfg)
	final.Reviewers = make([]Role, 0, len(cfg.Implement.Final.Reviewers))
	for i, raw := range cfg.Implement.Final.Reviewers {
		reviewer, err := parseRole(raw, final.Worker.Harness, known)
		if err != nil {
			return FinalRoles{}, fmt.Errorf("implement.final.reviewers[%d]: %w", i, err)
		}
		final.Reviewers = append(final.Reviewers, reviewer)
	}
	if len(final.Reviewers) > 0 {
		final.ReviewersFrom = FinalReviewersFromFinal
	} else if len(fallback) > 0 {
		final.Reviewers = append([]Role(nil), fallback...)
		final.ReviewersFrom = FinalReviewersFromRun
	}
	seen := make(map[string]bool, len(final.Reviewers))
	for _, reviewer := range final.Reviewers {
		if reviewer.Harness == "" {
			return FinalRoles{}, errors.New("implement.final.reviewers has a reviewer with no harness")
		}
		if seen[reviewer.String()] {
			return FinalRoles{}, fmt.Errorf(
				"implement.final.reviewers has two reviewers with %q; use different harnesses or models",
				reviewer.String(),
			)
		}
		seen[reviewer.String()] = true
	}
	return final, nil
}

// KnownHarnesses returns the harness names a role may name: the built-in
// adapters plus any harness table in config.
func KnownHarnesses(cfg config.Config) map[string]bool {
	names := map[string]bool{
		"agy":      true,
		"claude":   true,
		"generic":  true,
		"opencode": true,
	}
	for name := range cfg.Harness {
		names[name] = true
	}
	return names
}

// ResolveRoles reads the worker, reviewers, and round limit from the merged
// config. Reviewers inherit the worker's harness unless they name one.
func ResolveRoles(cfg config.Config) (Roles, error) {
	known := KnownHarnesses(cfg)
	worker, err := parseRole(cfg.Implement.Worker, cfg.DefaultHarness, known)
	if err != nil {
		return Roles{}, fmt.Errorf("implement.worker: %w", err)
	}
	reviewers := make([]Role, 0, len(cfg.Implement.Reviewers))
	for i, raw := range cfg.Implement.Reviewers {
		reviewer, err := parseRole(raw, worker.Harness, known)
		if err != nil {
			return Roles{}, fmt.Errorf("implement.reviewers[%d]: %w", i, err)
		}
		reviewers = append(reviewers, reviewer)
	}
	roles := Roles{
		Worker:    worker,
		Reviewers: reviewers,
		MaxRounds: cfg.Implement.MaxRounds,
		Cadence:   cfg.Implement.ReviewCadence,
	}
	if err := roles.Validate(); err != nil {
		return Roles{}, err
	}
	return roles, nil
}

// ParseRole reads a flag value: "harness", "harness:tier", or
// "harness@model". A bare value that names a known harness is the harness; any
// other bare value is a tier on defaultHarness.
func ParseRole(raw, defaultHarness string, known map[string]bool) (Role, error) {
	return parseRole(raw, defaultHarness, known)
}

// parseRole reads a role value with the harness rules above. An optional
// "#<effort>" suffix sets the reasoning level and is split before the model or
// tier so its "#" never reaches the harness.
func parseRole(raw, defaultHarness string, known map[string]bool) (Role, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return Role{}, errors.New("role is empty")
	}
	effort := ""
	if left, right, ok := strings.Cut(raw, "#"); ok {
		effort = strings.TrimSpace(right)
		if effort == "" {
			return Role{}, fmt.Errorf("role %q has no effort", raw)
		}
		if err := config.ValidateEffort(fmt.Sprintf("role %q effort", raw), effort); err != nil {
			return Role{}, err
		}
		raw = strings.TrimSpace(left)
		if raw == "" {
			return Role{}, errors.New("role has no harness")
		}
	}
	if left, right, ok := strings.Cut(raw, "@"); ok {
		harness := strings.TrimSpace(left)
		model := strings.TrimSpace(right)
		if harness == "" {
			harness = defaultHarness
		}
		if harness == "" {
			return Role{}, errors.New("role has no harness")
		}
		if model == "" {
			return Role{}, fmt.Errorf("role %q has no model", raw)
		}
		return Role{Harness: harness, Model: model, Effort: effort}, nil
	}
	if left, right, ok := strings.Cut(raw, ":"); ok {
		harness := strings.TrimSpace(left)
		tier := strings.TrimSpace(right)
		if harness == "" {
			harness = defaultHarness
		}
		if harness == "" {
			return Role{}, errors.New("role has no harness")
		}
		if tier == "" {
			return Role{}, fmt.Errorf("role %q has no tier", raw)
		}
		return Role{Harness: harness, Tier: tier, Effort: effort}, nil
	}
	if known[raw] {
		return Role{Harness: raw, Effort: effort}, nil
	}
	if defaultHarness == "" {
		return Role{}, errors.New("role has no harness")
	}
	return Role{Harness: defaultHarness, Tier: raw, Effort: effort}, nil
}
