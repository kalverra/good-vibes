package orchestrate

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/implement"
)

// Run styles a start plan can open on.
const (
	// StyleSingle is one interactive harness session. It is empty so it never
	// collides with an orchestrated style name.
	StyleSingle = ""
	// StyleOrchestrated is the worker and reviewer loop.
	StyleOrchestrated = config.StyleOrchestrated
)

// StartInput is everything a new run's setup reads. Pure: no disk.
type StartInput struct {
	Config          config.Config            // merged, with the run's profile applied
	Profiles        map[string]config.Config // each named profile, merged; nil when not loaded
	Brief           *implement.Brief         // nil when flags pin the lineup for every phase
	ExplicitProfile bool                     // --profile was passed
}

// StartChoice is one way to start: a single session, by effort, the current
// config, or a named profile.
type StartChoice struct {
	Style, Label, Profile string
	Roles                 Roles
	Roster                []PhaseLineup // prefilled per phase; empty means fill from Roles
	Final                 *FinalLineup
	Teams                 int
	cfg                   config.Config // plans the final gate for an edited roster
	canPlanFinal          bool          // true when PlanStart populated cfg for StyleOrchestrated
}

// PlanFinal plans the final gate for a roster under this choice's config.
func (c StartChoice) PlanFinal(roster []PhaseLineup) (*FinalLineup, error) {
	last := c.Roles
	if lineup, ok := LastLineup(roster); ok {
		last = lineup.Roles(c.Roles.MaxRounds)
	}
	return PlanFinal(c.cfg, roster, last)
}

// FillRoster returns one lineup per phase for this choice, keeping any
// prefilled entry and filling missing phases from Roles.
func (c StartChoice) FillRoster(phases []change.Phase) []PhaseLineup {
	return FillRoster(c.Roster, c.Roles, phases)
}

// FillRoster returns one lineup per phase, keeping any prefilled entry (with
// its phase name updated) and filling missing phases from roles.
func FillRoster(prefilled []PhaseLineup, roles Roles, phases []change.Phase) []PhaseLineup {
	roster := make([]PhaseLineup, 0, len(phases))
	for _, phase := range phases {
		if entry, ok := FindLineup(prefilled, phase.Number); ok {
			entry.PhaseName = phase.Name
			entry.Reviewers = append([]Role(nil), entry.Reviewers...)
			roster = append(roster, entry)
			continue
		}
		roster = append(roster, roles.ForPhase(phase.Number, phase.Name))
	}
	return roster
}

// StartPlan lists the choices and the one the screen opens on.
type StartPlan struct {
	Choices         []StartChoice
	Initial         int
	fallbackProfile string // preserves cfg.Implement.Profile when Profiles was not loaded
}

// Default returns the choice for --no-pick, non-terminal runs, and --print.
func (p StartPlan) Default() StartChoice {
	if len(p.Choices) == 0 {
		return StartChoice{}
	}
	idx := p.Initial
	if idx < 0 || idx >= len(p.Choices) {
		idx = 0
	}
	choice := p.Choices[idx]
	if choice.Style == StyleOrchestrated && choice.Profile == "" && p.fallbackProfile != "" {
		choice.Profile = p.fallbackProfile
	}
	return choice
}

// RunProfile picks a new run's profile before config loads: the flag, then the
// change's rating through implement.effort, then implement.profile.
func RunProfile(explicit string, cfg config.Config, effort change.Effort) (name, source string) {
	if name := strings.TrimSpace(explicit); name != "" {
		return name, "--profile"
	}
	if name, level := effortProfile(cfg, effort); name != "" {
		return name, "effort " + level
	}
	if name := strings.TrimSpace(cfg.Implement.Profile); name != "" {
		return name, "implement.profile"
	}
	return "", ""
}

// effortProfile returns the profile name and normalized effort level configured
// for effort, or empty strings when unrated or unmapped.
func effortProfile(cfg config.Config, effort change.Effort) (name, level string) {
	parsed, ok := change.ParseEffort(string(effort))
	if !ok || parsed == "" {
		return "", ""
	}
	name = strings.TrimSpace(cfg.Implement.Effort[string(parsed)])
	if name == "" {
		return "", ""
	}
	return name, string(parsed)
}

// mappedProfile returns the profile a rating maps to, or an empty name when the
// level is unrated, unmapped, or names no loaded profile.
func mappedProfile(cfg config.Config, profiles map[string]config.Config, effort change.Effort) string {
	name, _ := effortProfile(cfg, effort)
	if name == "" || profiles == nil {
		return ""
	}
	if _, ok := profiles[name]; !ok {
		return ""
	}
	return name
}

// PlanStart builds every start choice for a new run and picks the initial one.
// Pure: no disk, no clock, no terminal.
func PlanStart(in StartInput) (StartPlan, error) {
	cfg := in.Config
	if cfg.Implement.Style != config.StyleOrchestrated && cfg.DefaultHarness == "" {
		return StartPlan{}, errors.New("no harness selected; set default_harness or pass --harness")
	}

	names := make([]string, 0, len(in.Profiles))
	for name := range in.Profiles {
		names = append(names, name)
	}
	sort.Strings(names)

	profileRoles := make(map[string]Roles, len(names))
	for _, name := range names {
		resolved, err := ResolveRoles(in.Profiles[name])
		if err != nil {
			return StartPlan{}, fmt.Errorf("profile %q: %w", name, err)
		}
		profileRoles[name] = resolved
	}

	choices := make([]StartChoice, 0, 3+len(names))
	if cfg.DefaultHarness != "" {
		choices = append(choices, StartChoice{
			Style: StyleSingle,
			Label: "single session",
			Roles: Roles{
				Worker:    Role{Harness: cfg.DefaultHarness},
				MaxRounds: 1,
			},
			Teams: cfg.Implement.Teams,
		})
	}

	roles, err := ResolveRoles(cfg)
	if err != nil {
		return StartPlan{}, err
	}

	roster, effortUsed := buildEffortRoster(cfg, in.Profiles, profileRoles, roles, in.Brief)
	if effortUsed {
		effortChoice := StartChoice{
			Style:        StyleOrchestrated,
			Label:        "by effort",
			Roles:        roles,
			Roster:       roster,
			Teams:        cfg.Implement.Teams,
			cfg:          cfg,
			canPlanFinal: true,
		}
		effortChoice.Final, err = effortChoice.PlanFinal(roster)
		if err != nil {
			return StartPlan{}, err
		}
		choices = append(choices, effortChoice)
	}

	orchChoice := StartChoice{
		Style:        StyleOrchestrated,
		Label:        "orchestrated",
		Roles:        roles,
		Teams:        cfg.Implement.Teams,
		cfg:          cfg,
		canPlanFinal: true,
	}
	orchChoice.Final, err = orchChoice.PlanFinal(nil)
	if err != nil {
		return StartPlan{}, err
	}
	choices = append(choices, orchChoice)

	for _, name := range names {
		pCfg := in.Profiles[name]
		pChoice := StartChoice{
			Style:        StyleOrchestrated,
			Label:        name,
			Profile:      name,
			Roles:        profileRoles[name],
			Teams:        pCfg.Implement.Teams,
			cfg:          pCfg,
			canPlanFinal: true,
		}
		pChoice.Final, err = pChoice.PlanFinal(nil)
		if err != nil {
			return StartPlan{}, fmt.Errorf("profile %q: %w", name, err)
		}
		choices = append(choices, pChoice)
	}

	if len(choices) == 0 {
		return StartPlan{}, errors.New("no harness selected; set default_harness or pass --harness")
	}

	initialStyle := StyleSingle
	initialProfile := ""
	if cfg.Implement.Style == config.StyleOrchestrated {
		initialStyle = StyleOrchestrated
		initialProfile = cfg.Implement.Profile
	}
	if effortUsed && !in.ExplicitProfile && cfg.Implement.Style == config.StyleOrchestrated {
		initialProfile = ""
	}

	initial := -1
	for i, c := range choices {
		if c.Style == initialStyle && c.Profile == initialProfile {
			initial = i
			break
		}
	}
	fallbackProfile := ""
	if initial < 0 && initialStyle == StyleOrchestrated {
		for i, c := range choices {
			if c.Style == StyleOrchestrated && c.Profile == "" {
				initial = i
				if !effortUsed || in.ExplicitProfile {
					fallbackProfile = initialProfile
				}
				break
			}
		}
	}
	if initial < 0 {
		initial = 0
	}

	return StartPlan{
		Choices:         choices,
		Initial:         initial,
		fallbackProfile: fallbackProfile,
	}, nil
}

func buildEffortRoster(
	cfg config.Config,
	profiles map[string]config.Config,
	profileRoles map[string]Roles,
	roles Roles,
	brief *implement.Brief,
) ([]PhaseLineup, bool) {
	if brief == nil {
		return nil, false
	}
	roster := make([]PhaseLineup, 0, len(brief.Phases))
	used := mappedProfile(cfg, profiles, brief.Effort) != ""
	for _, phase := range brief.Phases {
		name := mappedProfile(cfg, profiles, brief.PhaseEffort(phase))
		if name == "" {
			roster = append(roster, roles.ForPhase(phase.Number, phase.Name))
			continue
		}
		lineup := profileRoles[name].ForPhase(phase.Number, phase.Name)
		lineup.Profile = name
		roster = append(roster, lineup)
		used = true
	}
	return roster, used
}
