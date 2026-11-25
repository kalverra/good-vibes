package orchestrate

import (
	"errors"
	"fmt"
	"slices"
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
	Config            config.Config            // merged, with the run's profile applied
	Profiles          map[string]config.Config // each named profile, merged; nil when not loaded
	Brief             *implement.Brief         // nil when flags pin the lineup for every phase
	ExplicitProfile   bool                     // --profile was passed
	ExplicitMaxRounds bool                     // --max-rounds was passed
}

// StartChoice is one way to start: a single session, by rating, the current
// config, or a named profile.
type StartChoice struct {
	Style, Label, Profile string
	Roles                 Roles
	Roster                []PhaseLineup // prefilled per phase; empty means fill from Roles
	Final                 *FinalLineup
	FinalConfig           *config.FinalConfig // choice's final-gate config (including any rating overlay); nil uses base config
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
	return PlanFinal(c.cfg, c.cfg.Implement.ReviewCadence, roster, last)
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

// RunProfile picks a new run's profile before config loads: the flag, then
// implement.profile.
func RunProfile(explicit string, cfg config.Config) (name, source string) {
	if name := strings.TrimSpace(explicit); name != "" {
		return name, "--profile"
	}
	if name := strings.TrimSpace(cfg.Implement.Profile); name != "" {
		return name, "implement.profile"
	}
	return "", ""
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

	roster, ratingRoles, ratingCfg, ratingUsed, err := buildRatingRoster(cfg, roles, in.Brief, in.ExplicitMaxRounds)
	if err != nil {
		return StartPlan{}, err
	}
	if ratingUsed {
		ratingChoice := StartChoice{
			Style:        StyleOrchestrated,
			Label:        "by rating",
			Roles:        ratingRoles,
			Roster:       roster,
			FinalConfig:  cloneFinalConfigPtr(ratingCfg.Implement.Final),
			Teams:        cfg.Implement.Teams,
			cfg:          ratingCfg,
			canPlanFinal: true,
		}
		ratingChoice.Final, err = ratingChoice.PlanFinal(roster)
		if err != nil {
			return StartPlan{}, err
		}
		choices = append(choices, ratingChoice)
	}

	orchChoice := StartChoice{
		Style:        StyleOrchestrated,
		Label:        "orchestrated",
		Roles:        roles,
		FinalConfig:  cloneFinalConfigPtr(cfg.Implement.Final),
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
			FinalConfig:  cloneFinalConfigPtr(pCfg.Implement.Final),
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

	initial, fallbackProfile := selectInitialChoice(choices, cfg, ratingUsed, in.ExplicitProfile)
	return StartPlan{
		Choices:         choices,
		Initial:         initial,
		fallbackProfile: fallbackProfile,
	}, nil
}

func selectInitialChoice(
	choices []StartChoice,
	cfg config.Config,
	ratingUsed, explicitProfile bool,
) (int, string) {
	initialStyle := StyleSingle
	initialProfile := ""
	if cfg.Implement.Style == config.StyleOrchestrated {
		initialStyle = StyleOrchestrated
		initialProfile = cfg.Implement.Profile
	}
	if ratingUsed && !explicitProfile && cfg.Implement.Style == config.StyleOrchestrated {
		initialProfile = ""
	}

	for i, c := range choices {
		if c.Style == initialStyle && c.Profile == initialProfile {
			return i, ""
		}
	}
	if initialStyle == StyleOrchestrated {
		for i, c := range choices {
			if c.Style != StyleOrchestrated || c.Profile != "" {
				continue
			}
			if explicitProfile && c.Label == "by rating" {
				continue
			}
			if !ratingUsed || explicitProfile {
				return i, initialProfile
			}
			return i, ""
		}
	}
	return 0, ""
}

func buildRatingRoster(
	cfg config.Config,
	baseRoles Roles,
	brief *implement.Brief,
	explicitMaxRounds bool,
) ([]PhaseLineup, Roles, config.Config, bool, error) {
	if brief == nil {
		return nil, baseRoles, cfg, false, nil
	}
	known := KnownHarnesses(cfg)
	ratingRoles := baseRoles
	ratingRoles.Reviewers = slices.Clone(baseRoles.Reviewers)
	ratingCfg := cfg

	roster := make([]PhaseLineup, 0, len(brief.Phases))
	used := false

	for _, phase := range brief.Phases {
		lineup := baseRoles.ForPhase(phase.Number, phase.Name)
		if cEntry, level, ok := lookupComplexity(cfg, phase.Complexity); ok {
			used = true
			if strings.TrimSpace(cEntry.Worker) != "" {
				worker, err := parseRole(cEntry.Worker, cfg.DefaultHarness, known)
				if err != nil {
					return nil, Roles{}, config.Config{}, false, fmt.Errorf(
						"implement.complexity.%s.worker: %w",
						level,
						err,
					)
				}
				lineup.Worker = worker
			}
		}
		if rEntry, level, ok := lookupRisk(cfg, phase.Risk); ok {
			used = true
			if rEntry.Reviewers != nil {
				revs := make([]Role, 0, len(rEntry.Reviewers))
				for i, raw := range rEntry.Reviewers {
					rev, err := parseRole(raw, lineup.Worker.Harness, known)
					if err != nil {
						return nil, Roles{}, config.Config{}, false, fmt.Errorf(
							"implement.risk.%s.reviewers[%d]: %w",
							level,
							i,
							err,
						)
					}
					revs = append(revs, rev)
				}
				lineup.Reviewers = revs
			}
			if rEntry.ReviewCadence != "" {
				lineup.Cadence = rEntry.ReviewCadence
			}
		}
		roster = append(roster, lineup)
	}

	if cEntry, _, ok := lookupComplexity(cfg, brief.Ratings.Complexity); ok {
		used = true
		if cEntry.MaxRounds > 0 && !explicitMaxRounds {
			ratingRoles.MaxRounds = cEntry.MaxRounds
		}
	}
	if rEntry, _, ok := lookupRisk(cfg, brief.Ratings.Risk); ok {
		used = true
		if hasFinalOverlay(rEntry.Final) {
			ratingCfg.Implement.Final = overlayFinal(cfg.Implement.Final, rEntry.Final)
		}
	}

	return roster, ratingRoles, ratingCfg, used, nil
}

func lookupComplexity(cfg config.Config, raw change.Level) (config.ComplexityConfig, change.Level, bool) {
	level, ok := change.ParseLevel(string(raw))
	if !ok || level == "" {
		return config.ComplexityConfig{}, "", false
	}
	entry, found := cfg.Implement.Complexity[string(level)]
	return entry, level, found
}

func lookupRisk(cfg config.Config, raw change.Level) (config.RiskConfig, change.Level, bool) {
	level, ok := change.ParseLevel(string(raw))
	if !ok || level == "" {
		return config.RiskConfig{}, "", false
	}
	entry, found := cfg.Implement.Risk[string(level)]
	return entry, level, found
}

func hasFinalOverlay(f config.FinalConfig) bool {
	return strings.TrimSpace(f.Worker) != "" ||
		f.Reviewers != nil ||
		f.MaxRounds > 0 ||
		!f.Verify.Empty() ||
		f.Ship != nil
}

func overlayFinal(base, overlay config.FinalConfig) config.FinalConfig {
	out := base
	out.Reviewers = slices.Clone(base.Reviewers)
	out.Verify = base.Verify.Clone()
	out.Ship = slices.Clone(base.Ship)
	if strings.TrimSpace(overlay.Worker) != "" {
		out.Worker = overlay.Worker
	}
	if overlay.Reviewers != nil {
		out.Reviewers = slices.Clone(overlay.Reviewers)
	}
	if overlay.MaxRounds > 0 {
		out.MaxRounds = overlay.MaxRounds
	}
	if !overlay.Verify.Empty() {
		out.Verify = overlay.Verify.Clone()
	}
	if overlay.Ship != nil {
		out.Ship = slices.Clone(overlay.Ship)
	}
	return out
}

func cloneFinalConfigPtr(f config.FinalConfig) *config.FinalConfig {
	out := f
	out.Reviewers = slices.Clone(f.Reviewers)
	out.Verify = f.Verify.Clone()
	out.Ship = slices.Clone(f.Ship)
	return &out
}
