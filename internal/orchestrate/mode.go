package orchestrate

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/kalverra/good-vibes/internal/config"
)

// Role is one harness and model tier.
type Role struct {
	Harness string
	Tier    string
}

// String renders the role as config spells it.
func (r Role) String() string {
	if r.Tier == "" {
		return r.Harness
	}
	return r.Harness + ":" + r.Tier
}

// Mode is a resolved orchestrated mode: one worker, N reviewers, and a round
// limit.
type Mode struct {
	Name      string
	Worker    Role
	Reviewers []Role
	MaxRounds int
}

// Presets are the built-in modes. Tiers are abstract and map to models in
// [harness.<name>.tiers].
func Presets() map[string]Mode {
	return map[string]Mode{
		"simple": {
			Name:      "simple",
			Worker:    Role{Tier: "mid"},
			MaxRounds: 3,
		},
		"balanced": {
			Name:      "balanced",
			Worker:    Role{Tier: "mid"},
			Reviewers: []Role{{Tier: "top"}},
			MaxRounds: 3,
		},
		"intense": {
			Name:      "intense",
			Worker:    Role{Tier: "top"},
			Reviewers: []Role{{Tier: "top"}, {Tier: "mid"}},
			MaxRounds: 4,
		},
		"extreme": {
			Name:      "extreme",
			Worker:    Role{Tier: "top"},
			Reviewers: []Role{{Tier: "top"}, {Tier: "mid"}, {Tier: "fast"}},
			MaxRounds: 6,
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

	mode := Mode{Name: name, Worker: Role{Harness: defaultHarness, Tier: "mid"}, MaxRounds: 3}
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
		if overlay.Worker != "" {
			role, err := parseRole(overlay.Worker, defaultHarness)
			if err != nil {
				return Mode{}, fmt.Errorf("mode %q worker: %w", name, err)
			}
			mode.Worker = role
		}
		if overlay.Reviewers != nil {
			reviewers := make([]Role, 0, len(overlay.Reviewers))
			for _, raw := range overlay.Reviewers {
				role, err := parseRole(raw, mode.Worker.Harness)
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
	if err := mode.validate(); err != nil {
		return Mode{}, err
	}
	return mode, nil
}

// parseRole reads "tier" or "harness:tier".
func parseRole(raw, defaultHarness string) (Role, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return Role{}, errors.New("role is empty")
	}
	harness := defaultHarness
	tier := raw
	if left, right, ok := strings.Cut(raw, ":"); ok {
		harness = strings.TrimSpace(left)
		tier = strings.TrimSpace(right)
	}
	if harness == "" {
		return Role{}, errors.New("role has no harness")
	}
	if tier == "" {
		return Role{}, fmt.Errorf("role %q has no tier", raw)
	}
	return Role{Harness: harness, Tier: tier}, nil
}

// validate checks the invariants the loop relies on.
func (m Mode) validate() error {
	if m.Worker.Harness == "" || m.Worker.Tier == "" {
		return fmt.Errorf("mode %q needs a worker harness and tier", m.Name)
	}
	if m.MaxRounds < 1 {
		return fmt.Errorf("mode %q needs max_rounds of at least 1", m.Name)
	}
	seen := make(map[string]bool, len(m.Reviewers))
	for _, reviewer := range m.Reviewers {
		if reviewer.Harness == "" || reviewer.Tier == "" {
			return fmt.Errorf("mode %q has a reviewer with no harness or tier", m.Name)
		}
		if seen[reviewer.String()] {
			return fmt.Errorf(
				"mode %q has two reviewers with %q; use different harnesses or tiers",
				m.Name,
				reviewer.String(),
			)
		}
		seen[reviewer.String()] = true
	}
	return nil
}
