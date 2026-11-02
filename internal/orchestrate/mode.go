package orchestrate

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/kalverra/good-vibes/internal/config"
)

// Role is one harness and model choice. Tier names a model in the harness tier
// map; Model names a harness model directly. Model wins when both are set.
type Role struct {
	Harness string `json:"harness"`
	Tier    string `json:"tier,omitempty"`
	Model   string `json:"model,omitempty"`
}

// String renders the role as a flag or config spells it. An exact model uses
// "@" so it cannot be mistaken for a tier.
func (r Role) String() string {
	switch {
	case r.Model != "":
		return r.Harness + "@" + r.Model
	case r.Tier != "":
		return r.Harness + ":" + r.Tier
	default:
		return r.Harness
	}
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

// Roles is the worker and reviewer lineup for a run or one phase.
type Roles struct {
	Worker    Role   `json:"worker"`
	Reviewers []Role `json:"reviewers,omitempty"`
	MaxRounds int    `json:"max_rounds"`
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

// Validate checks the invariants the loop relies on.
func (r Roles) Validate(mode string) error {
	if r.Worker.Harness == "" {
		return fmt.Errorf("mode %q needs a worker harness", mode)
	}
	if r.MaxRounds < 1 {
		return fmt.Errorf("mode %q needs max_rounds of at least 1", mode)
	}
	seen := make(map[string]bool, len(r.Reviewers))
	for _, reviewer := range r.Reviewers {
		if reviewer.Harness == "" {
			return fmt.Errorf("mode %q has a reviewer with no harness", mode)
		}
		if seen[reviewer.String()] {
			return fmt.Errorf(
				"mode %q has two reviewers with %q; use different harnesses or models",
				mode,
				reviewer.String(),
			)
		}
		seen[reviewer.String()] = true
	}
	return nil
}

// Mode is a resolved orchestrated mode: one worker, N reviewers, and a round
// limit.
type Mode struct {
	Name string
	Roles
}

// Presets are the built-in modes. Tiers are abstract and map to models in
// [harness.<name>.tiers].
func Presets() map[string]Mode {
	return map[string]Mode{
		"simple": {
			Name:  "simple",
			Roles: Roles{Worker: Role{Tier: "mid"}, MaxRounds: 3},
		},
		"balanced": {
			Name: "balanced",
			Roles: Roles{
				Worker:    Role{Tier: "mid"},
				Reviewers: []Role{{Tier: "top"}},
				MaxRounds: 3,
			},
		},
		"intense": {
			Name: "intense",
			Roles: Roles{
				Worker:    Role{Tier: "top"},
				Reviewers: []Role{{Tier: "top"}, {Tier: "mid"}},
				MaxRounds: 4,
			},
		},
		"extreme": {
			Name: "extreme",
			Roles: Roles{
				Worker:    Role{Tier: "top"},
				Reviewers: []Role{{Tier: "top"}, {Tier: "mid"}, {Tier: "fast"}},
				MaxRounds: 6,
			},
		},
	}
}

// ModeNames lists the built-in modes, sorted.
func ModeNames() []string {
	names := make([]string, 0, 4)
	for name := range Presets() {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// AllModeNames lists the built-in and custom modes, sorted.
func AllModeNames(cfg config.Config) []string {
	seen := make(map[string]bool, len(Presets())+len(cfg.Implement.Modes))
	names := make([]string, 0, len(Presets())+len(cfg.Implement.Modes))
	for name := range Presets() {
		seen[name] = true
		names = append(names, name)
	}
	for name := range cfg.Implement.Modes {
		if !seen[name] {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names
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

// ResolveMode returns the named mode with config overrides applied. An empty
// name uses implement.mode.
func ResolveMode(cfg config.Config, name string) (Mode, error) {
	if name == "" {
		name = cfg.Implement.Mode
	}
	if name == "" {
		return Mode{}, errors.New(
			"no orchestrated mode selected: pass --mode or set implement.mode",
		)
	}
	defaultHarness := cfg.DefaultHarness
	if cfg.Implement.WorkerHarness != "" {
		defaultHarness = cfg.Implement.WorkerHarness
	}
	if defaultHarness == "" {
		return Mode{}, errors.New("no worker harness: set default_harness or implement.worker_harness")
	}

	presets := Presets()
	base, isPreset := presets[name]
	overlay, isCustom := cfg.Implement.Modes[name]
	if !isPreset && !isCustom {
		return Mode{}, fmt.Errorf(
			"unknown mode %q: built-in modes are %s",
			name,
			strings.Join(ModeNames(), ", "),
		)
	}

	roles := Roles{Worker: Role{Harness: defaultHarness, Tier: "mid"}, MaxRounds: 3}
	mode := Mode{Name: name, Roles: roles}
	switch {
	case isCustom && overlay.Extends != "":
		parent, ok := presets[overlay.Extends]
		if !ok {
			return Mode{}, fmt.Errorf(
				"mode %q extends %q, which is not a built-in mode",
				name,
				overlay.Extends,
			)
		}
		mode = parent
		mode.Name = name
	case isPreset:
		mode = base
		mode.Name = name
	}

	if mode.Worker.Harness == "" {
		mode.Worker.Harness = defaultHarness
	}
	if isCustom {
		known := KnownHarnesses(cfg)
		if overlay.Worker != "" {
			role, err := parseRole(overlay.Worker, defaultHarness, known)
			if err != nil {
				return Mode{}, fmt.Errorf("mode %q worker: %w", name, err)
			}
			mode.Worker = role
		}
		if overlay.Reviewers != nil {
			reviewers := make([]Role, 0, len(overlay.Reviewers))
			for _, raw := range overlay.Reviewers {
				role, err := parseRole(raw, mode.Worker.Harness, known)
				if err != nil {
					return Mode{}, fmt.Errorf("mode %q reviewer %q: %w", name, raw, err)
				}
				reviewers = append(reviewers, role)
			}
			mode.Reviewers = reviewers
		}
		if overlay.MaxRounds > 0 {
			mode.MaxRounds = overlay.MaxRounds
		}
	}

	// Reviewers inherit the worker's harness unless they name one.
	for i := range mode.Reviewers {
		if mode.Reviewers[i].Harness == "" {
			mode.Reviewers[i].Harness = mode.Worker.Harness
		}
	}
	if err := mode.Validate(); err != nil {
		return Mode{}, err
	}
	return mode, nil
}

// ParseRole reads a flag value: "harness", "harness:tier", or
// "harness@model". A bare value that names a known harness is the harness; any
// other bare value is a tier on defaultHarness.
func ParseRole(raw, defaultHarness string, known map[string]bool) (Role, error) {
	return parseRole(raw, defaultHarness, known)
}

// parseRole reads a role value with the harness rules above.
func parseRole(raw, defaultHarness string, known map[string]bool) (Role, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return Role{}, errors.New("role is empty")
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
		return Role{Harness: harness, Model: model}, nil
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
		return Role{Harness: harness, Tier: tier}, nil
	}
	if known[raw] {
		return Role{Harness: raw}, nil
	}
	if defaultHarness == "" {
		return Role{}, errors.New("role has no harness")
	}
	return Role{Harness: defaultHarness, Tier: raw}, nil
}

// Validate checks a resolved mode.
func (m Mode) Validate() error {
	return m.Roles.Validate(m.Name)
}
