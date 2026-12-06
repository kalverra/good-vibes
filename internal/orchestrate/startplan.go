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

// StartInput is everything a new run's setup reads. PlanStart reads only the
// run store the caller supplies; it never discovers or loads config.
type StartInput struct {
	Config   config.Config            // merged, with the run's profile applied
	Profiles map[string]config.Config // each named profile, merged; nil when not loaded
	Brief    *implement.Brief         // nil when flags pin the lineup for every phase
	// Origins and ProfileOrigins say where each config value came from, so a
	// cadence can tell an explicit review_cadence from the embedded default.
	// Nil treats a set review_cadence as explicit.
	Origins           map[string]config.Origin
	ProfileOrigins    map[string]map[string]config.Origin
	ExplicitProfile   bool   // --profile was passed
	ExplicitMaxRounds bool   // --max-rounds was passed
	PairFlag          string // --pair
	// Store supplies the lineups a person used. Nil skips history.
	Store *Store
	// Machine is what this computer can run, so history never offers a lineup
	// whose harness or exact model is gone and suggestions rank installed
	// models. Nil trusts a saved lineup and skips suggestions.
	Machine Machine
	// Adopted is true when the project has a good-vibes.toml. It changes the
	// remedy a start choice shows when its gates have no checks.
	Adopted bool
}

// StartChoice is one way to start: a single session, a resolved pair, the
// current config, or a named profile.
type StartChoice struct {
	Style, Label, Profile string
	Roles                 Roles
	Roster                []PhaseLineup // prefilled per phase; empty means fill from Roles
	Final                 *FinalLineup
	FinalConfig           *config.FinalConfig // choice's final-gate config (including any rating overlay); nil uses base config
	Teams                 int
	// Pair is the run's resolved pair, when a flag, profile, rating, history,
	// or suggestion supplied one. Reason on it explains a suggestion. The start
	// screen saves the record with the run.
	Pair *PairRecord
	// PairRating is the change's pair rating, the higher of its complexity and
	// risk. A run-wide edit saves it on the edited pair so history can offer the
	// person's own lineup for the same rating next time.
	PairRating string
	// Gate explains why this choice would be refused for having no project
	// checks, evaluated against the choice's own final-gate config.
	Gate *Warning
	// ChecksFrom names where this choice's gate checks came from, for the
	// start screen and --print.
	ChecksFrom   string
	cfg          config.Config // plans the final gate for an edited roster
	origins      map[string]config.Origin
	brief        *implement.Brief // the phases and ratings a cadence suggestion reads
	adopted      bool             // the project has a good-vibes.toml
	canPlanFinal bool             // true when PlanStart populated cfg for StyleOrchestrated
}

// gateProblem reports why this choice would be refused for having no project
// checks. It reads the choice's final-gate config, which may carry a risk
// overlay or profile checks, so it agrees with the run this choice starts.
func (c StartChoice) gateProblem() *Warning {
	cfg := c.cfg
	if c.FinalConfig != nil {
		cfg.Implement.Final = *c.FinalConfig
	}
	return GateChecksProblem(cfg, c.adopted)
}

// PlanFinal plans the final gate for a roster under this choice's config.
func (c StartChoice) PlanFinal(roster []PhaseLineup) (*FinalLineup, error) {
	last := c.Roles
	if lineup, ok := LastLineup(roster); ok {
		last = lineup.Roles(c.Roles.MaxRounds)
	}
	final, err := PlanFinal(c.cfg, c.cfg.Implement.ReviewCadence, roster, last)
	if err != nil {
		return nil, err
	}
	if final != nil && c.Pair != nil && final.ReviewersFrom == FinalReviewersFromRun {
		final.ReviewersFrom = FinalReviewersFromPair
	}
	applyFinalWorkerSuggestion(final, c.cfg, c.PairRating, roster, c.Roles)
	return final, nil
}

// applyFinalWorkerSuggestion writes a high-rated change's suggested final
// worker onto a planned lineup. A configured worker wins, so the suggestion
// only fills a lineup that would otherwise inherit the last phase's worker.
func applyFinalWorkerSuggestion(
	final *FinalLineup,
	cfg config.Config,
	rating string,
	roster []PhaseLineup,
	roles Roles,
) {
	if final == nil {
		return
	}
	suggestion, ok := SuggestFinalWorker(cfg, rating, roster, roles)
	if !ok {
		return
	}
	final.Worker = suggestion.Worker
	final.WorkerSource = FinalWorkerSourceSuggested
	final.WorkerReason = suggestion.Reason
}

// FillRoster returns one lineup per phase for this choice, keeping any
// prefilled entry and filling missing phases from Roles.
func (c StartChoice) FillRoster(phases []change.Phase) []PhaseLineup {
	roster := FillRoster(c.Roster, c.Roles, phases)
	plan := cadencePlanFor(c.cfg, c.origins, c.brief)
	for i, phase := range phases {
		if _, prefilled := FindLineup(c.Roster, phase.Number); prefilled {
			continue
		}
		applyCadenceChoice(&roster[i], plan[phase.Number])
	}
	return roster
}

// cadencePlanFor resolves the cadence and its source for every phase of a
// brief. Risk entries win over an explicit review_cadence, which wins over the
// suggestion. A nil brief has no phases to plan.
func cadencePlanFor(
	cfg config.Config,
	origins map[string]config.Origin,
	brief *implement.Brief,
) map[int]cadenceChoice {
	if brief == nil {
		return nil
	}
	configured, explicit := cadenceFromConfig(cfg, origins)
	suggestions := make(map[int]CadenceSuggestion, len(brief.Phases))
	if !explicit {
		for _, suggestion := range SuggestCadence(cfg.Implement.Suggest, brief.Ratings, brief.Phases) {
			suggestions[suggestion.Phase] = suggestion
		}
	}
	out := make(map[int]cadenceChoice, len(brief.Phases))
	for _, phase := range brief.Phases {
		if entry, ok := lookupRisk(cfg, phase.Risk); ok && entry.ReviewCadence != "" {
			out[phase.Number] = cadenceChoice{Cadence: entry.ReviewCadence, Source: "risk"}
			continue
		}
		if explicit {
			out[phase.Number] = cadenceChoice{Cadence: configured, Source: "config"}
			continue
		}
		if suggestion, ok := suggestions[phase.Number]; ok {
			out[phase.Number] = cadenceChoice{
				Cadence: suggestion.Cadence,
				Source:  "suggested",
				Reason:  suggestion.Reason,
			}
		}
	}
	return out
}

// cadenceChoice is one phase's resolved cadence and why it was chosen.
type cadenceChoice struct {
	Cadence string
	Source  string
	Reason  string
}

// cadenceFromConfig returns implement.review_cadence when a config layer set
// it above the embedded defaults. A nil origin map treats a non-empty value as
// explicit, which keeps a directly built config working in tests.
func cadenceFromConfig(cfg config.Config, origins map[string]config.Origin) (string, bool) {
	if cfg.Implement.ReviewCadence == "" {
		return "", false
	}
	if origins == nil {
		return cfg.Implement.ReviewCadence, true
	}
	origin, ok := origins["implement.review_cadence"]
	if !ok || origin.Layer == config.LayerDefault {
		return "", false
	}
	return cfg.Implement.ReviewCadence, true
}

// applyCadenceChoice writes a resolved cadence onto one lineup, leaving the
// lineup alone when no source applies.
func applyCadenceChoice(lineup *PhaseLineup, choice cadenceChoice) {
	if choice.Cadence == "" {
		return
	}
	lineup.Cadence = choice.Cadence
	lineup.CadenceSource = choice.Source
	lineup.CadenceReason = choice.Reason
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
	profilePairs := make(map[string]*PairRecord, len(names))
	rating := pairRating(in.Brief)
	for _, name := range names {
		resolved, err := ResolveRoles(in.Profiles[name])
		if err != nil {
			return StartPlan{}, fmt.Errorf("profile %q: %w", name, err)
		}
		profileRoles[name] = resolved
		if pairName := strings.TrimSpace(in.Profiles[name].Implement.Pair); pairName != "" {
			record, err := pairRecord(in.Profiles[name], pairName, PairSourceProfile, rating)
			if err != nil {
				return StartPlan{}, fmt.Errorf("profile %q: %w", name, err)
			}
			profilePairs[name] = record
		}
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
			Teams:   cfg.Implement.Teams,
			adopted: in.Adopted,
		})
	}

	roles, err := ResolveRoles(cfg)
	if err != nil {
		return StartPlan{}, err
	}

	pairs, err := ResolvePairs(PairInput{
		Flag:    in.PairFlag,
		Config:  cfg,
		Brief:   in.Brief,
		Store:   in.Store,
		Machine: in.Machine,
	})
	if err != nil {
		return StartPlan{}, err
	}
	selectedProfile := strings.TrimSpace(cfg.Implement.Profile)
	carriedPair := profilePairs[selectedProfile]
	if carriedPair != nil {
		// The selected profile's own choice now carries its pair, so the
		// standalone profile-sourced choice would show the same lineup twice.
		pairs = slices.DeleteFunc(pairs, func(pair *PairRecord) bool {
			return pair.Source == PairSourceProfile && samePair(*pair, *carriedPair)
		})
	}
	pairIndexes := make([]int, 0, len(pairs))
	for _, pair := range pairs {
		roster, pairRoles, pairCfg := buildPairRoster(cfg, in.Origins, roles, in.Brief, in.ExplicitMaxRounds, *pair)
		pairChoice := StartChoice{
			Style:        StyleOrchestrated,
			Label:        pairChoiceLabel(*pair),
			Roles:        pairRoles,
			Roster:       roster,
			FinalConfig:  cloneFinalConfigPtr(pairCfg.Implement.Final),
			Teams:        cfg.Implement.Teams,
			Pair:         pair,
			PairRating:   rating,
			cfg:          pairCfg,
			origins:      in.Origins,
			brief:        in.Brief,
			adopted:      in.Adopted,
			canPlanFinal: true,
		}
		pairChoice.Final, err = pairChoice.PlanFinal(roster)
		if err != nil {
			return StartPlan{}, err
		}
		pairChoice.Gate = pairChoice.gateProblem()
		pairIndexes = append(pairIndexes, len(choices))
		choices = append(choices, pairChoice)
	}

	orchChoice := StartChoice{
		Style:        StyleOrchestrated,
		Label:        "orchestrated",
		Roles:        roles,
		FinalConfig:  cloneFinalConfigPtr(cfg.Implement.Final),
		Teams:        cfg.Implement.Teams,
		PairRating:   rating,
		cfg:          cfg,
		origins:      in.Origins,
		brief:        in.Brief,
		adopted:      in.Adopted,
		canPlanFinal: true,
	}
	orchChoice.Final, err = orchChoice.PlanFinal(nil)
	if err != nil {
		return StartPlan{}, err
	}
	orchChoice.Gate = orchChoice.gateProblem()
	choices = append(choices, orchChoice)

	for _, name := range names {
		pCfg := in.Profiles[name]
		pRoles := profileRoles[name]
		pChoice := StartChoice{
			Style:        StyleOrchestrated,
			Label:        name,
			Profile:      name,
			Roles:        pRoles,
			FinalConfig:  cloneFinalConfigPtr(pCfg.Implement.Final),
			Teams:        pCfg.Implement.Teams,
			PairRating:   rating,
			cfg:          pCfg,
			origins:      in.ProfileOrigins[name],
			brief:        in.Brief,
			adopted:      in.Adopted,
			canPlanFinal: true,
		}
		if pair := profilePairs[name]; pair != nil {
			// Picking a profile behaves like --profile <name>, so its choice
			// applies the profile's pair to every phase.
			roster, pPairRoles, pairCfg := buildPairRoster(
				pCfg, in.ProfileOrigins[name], pRoles, in.Brief, in.ExplicitMaxRounds, *pair,
			)
			pChoice.Roster = roster
			pChoice.Roles = pPairRoles
			pChoice.FinalConfig = cloneFinalConfigPtr(pairCfg.Implement.Final)
			pChoice.Pair = pair
			pChoice.cfg = pairCfg
		}
		pChoice.Final, err = pChoice.PlanFinal(pChoice.Roster)
		if err != nil {
			return StartPlan{}, fmt.Errorf("profile %q: %w", name, err)
		}
		pChoice.Gate = pChoice.gateProblem()
		choices = append(choices, pChoice)
	}

	if len(choices) == 0 {
		return StartPlan{}, errors.New("no harness selected; set default_harness or pass --harness")
	}

	initial, fallbackProfile := selectInitialChoice(choices, cfg, in.ExplicitProfile)
	// A profile choice that carries its own pair already opens on it, and that
	// pair outranks a config, history, or suggested one. A flag pair still opens
	// because --pair names the lineup on purpose.
	if len(pairIndexes) > 0 &&
		pairOpens(pairs[0].Source, cfg.Implement.Style, in.ExplicitProfile) &&
		(carriedPair == nil || pairs[0].Source == PairSourceFlag) {
		initial = pairIndexes[0]
	}
	return StartPlan{
		Choices:         choices,
		Initial:         initial,
		fallbackProfile: fallbackProfile,
	}, nil
}

// StartFlags records the flags that shape a new run's start.
type StartFlags struct {
	Profile   bool   // --profile was passed
	MaxRounds bool   // --max-rounds was passed
	Pair      string // --pair
	SetsRoles bool   // --worker, --reviewer, or --no-reviewers: drop the rating brief
}

// StartRequest is everything PrepareStart reads to plan a new run.
type StartRequest struct {
	Config         config.Config                       // merged, with the run's profile applied
	Changes        *change.Store                       // where the change's proposal and design live
	Slug           string                              // the change to implement
	Profiles       map[string]config.Config            // each named profile, merged; nil when not loaded
	Origins        map[string]config.Origin            // where the base config's values came from
	ProfileOrigins map[string]map[string]config.Origin // where each profile's values came from
	Flags          StartFlags
	Runs           *Store // past runs for used lineups; nil skips history
	Machine        Machine
	AllowDone      bool // --print plans a finished TODO from phase 1
	// Adopted is true when the project has a good-vibes.toml, which chooses the
	// remedy a blocked choice shows.
	Adopted bool
}

// PreparedStart is a new run's plan plus the brief and warnings both
// renderings show.
type PreparedStart struct {
	Plan     StartPlan
	Brief    *implement.Brief // full brief: the screen, the ratings line, and the warning risk
	Todo     *change.Todo     // --print's groups, task count, and next task
	Warnings []Warning        // for Plan.Default().Pair at the brief's risk
}

// PrepareStart reads a change and plans every way to start it. It is the one
// caller that reads disk for PlanStart. The brief comes from Inspect, or
// InspectResume when a finished TODO may still be planned. Flags.SetsRoles
// drops the brief from the plan, because an explicit lineup applies to every
// phase, but the returned Brief stays full for the screen and the risk warning.
func PrepareStart(in StartRequest) (PreparedStart, error) {
	var (
		brief *implement.Brief
		err   error
	)
	if in.AllowDone {
		brief, err = implement.InspectResume(in.Changes, in.Config, in.Slug)
	} else {
		brief, err = implement.Inspect(in.Changes, in.Config, in.Slug)
	}
	if err != nil {
		return PreparedStart{}, err
	}

	ratingBrief := brief
	if in.Flags.SetsRoles {
		ratingBrief = nil
	}
	plan, err := PlanStart(StartInput{
		Config:            in.Config,
		Profiles:          in.Profiles,
		Brief:             ratingBrief,
		Origins:           in.Origins,
		ProfileOrigins:    in.ProfileOrigins,
		ExplicitProfile:   in.Flags.Profile,
		ExplicitMaxRounds: in.Flags.MaxRounds,
		PairFlag:          in.Flags.Pair,
		Store:             in.Runs,
		Machine:           in.Machine,
		Adopted:           in.Adopted,
	})
	if err != nil {
		return PreparedStart{}, err
	}

	prepared := PreparedStart{Plan: plan, Brief: brief, Todo: brief.Todo()}
	if pair := plan.Default().Pair; pair != nil {
		prepared.Warnings = PairWarnings(in.Machine, Pair{
			Worker:    pair.Worker,
			Reviewers: pair.Reviewers,
		}, string(brief.Ratings.Risk))
	}
	return prepared, nil
}

// pairOpens reports whether a resolved pair is the screen's initial choice. A
// flag or profile pair always opens. Config, history, and suggestions open only
// an orchestrated run without an explicit profile, so a session start still
// lands on its single session.
func pairOpens(source, style string, explicitProfile bool) bool {
	if pairIsExplicit(source) {
		return true
	}
	if explicitProfile {
		return false
	}
	return style == config.StyleOrchestrated
}

// pairIsExplicit reports whether a flag or profile named the pair, so it
// outranks an explicit profile choice.
func pairIsExplicit(source string) bool {
	return source == PairSourceFlag || source == PairSourceProfile
}

// pairChoiceLabel names the choice a resolved pair adds. A suggestion has no
// configured name, and a used lineup keeps the name it was saved with.
func pairChoiceLabel(pair PairRecord) string {
	parts := []string{"Pair"}
	if name := strings.TrimSpace(pair.Name); name != "" {
		parts = append(parts, name)
	}
	if source := PairSourceLabel(pair.Source); source != "" {
		parts = append(parts, source)
	}
	return strings.Join(parts, " · ")
}

// PairSourceLabel names a pair source as the screen reads it.
func PairSourceLabel(source string) string {
	switch source {
	case PairSourceHistory:
		return "used"
	default:
		return source
	}
}

func selectInitialChoice(
	choices []StartChoice,
	cfg config.Config,
	explicitProfile bool,
) (int, string) {
	initialStyle := StyleSingle
	initialProfile := ""
	if cfg.Implement.Style == config.StyleOrchestrated {
		initialStyle = StyleOrchestrated
		initialProfile = cfg.Implement.Profile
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
			if explicitProfile && c.Pair != nil {
				// --profile named the lineup; a config pair does not replace it.
				continue
			}
			return i, initialProfile
		}
	}
	return 0, ""
}

// buildPairRoster applies a resolved pair to every phase. Each phase keeps its
// own review cadence from implement.risk. The complexity's max_rounds and the
// risk final overlay still apply. A nil brief means the phases are unknown, so
// only the run roles change.
func buildPairRoster(
	cfg config.Config,
	origins map[string]config.Origin,
	baseRoles Roles,
	brief *implement.Brief,
	explicitMaxRounds bool,
	pair PairRecord,
) ([]PhaseLineup, Roles, config.Config) {
	pairRoles := baseRoles
	pairRoles.Worker = pair.Worker
	pairRoles.Reviewers = slices.Clone(pair.Reviewers)
	pairCfg := cfg

	var roster []PhaseLineup
	if brief != nil {
		plan := cadencePlanFor(cfg, origins, brief)
		roster = make([]PhaseLineup, 0, len(brief.Phases))
		for _, phase := range brief.Phases {
			lineup := baseRoles.ForPhase(phase.Number, phase.Name)
			lineup.Worker = pair.Worker
			lineup.Reviewers = slices.Clone(pair.Reviewers)
			applyCadenceChoice(&lineup, plan[phase.Number])
			roster = append(roster, lineup)
		}
		if cEntry, ok := lookupComplexity(cfg, brief.Ratings.Complexity); ok {
			if cEntry.MaxRounds > 0 && !explicitMaxRounds {
				pairRoles.MaxRounds = cEntry.MaxRounds
			}
		}
		if rEntry, ok := lookupRisk(cfg, brief.Ratings.Risk); ok {
			if hasFinalOverlay(rEntry.Final) {
				pairCfg.Implement.Final = overlayFinal(cfg.Implement.Final, rEntry.Final)
			}
		}
	}

	return roster, pairRoles, pairCfg
}

func lookupComplexity(cfg config.Config, raw change.Level) (config.ComplexityConfig, bool) {
	level, ok := change.ParseLevel(string(raw))
	if !ok || level == "" {
		return config.ComplexityConfig{}, false
	}
	entry, found := cfg.Implement.Complexity[string(level)]
	return entry, found
}

func lookupRisk(cfg config.Config, raw change.Level) (config.RiskConfig, bool) {
	level, ok := change.ParseLevel(string(raw))
	if !ok || level == "" {
		return config.RiskConfig{}, false
	}
	entry, found := cfg.Implement.Risk[string(level)]
	return entry, found
}

func hasFinalOverlay(f config.RiskFinalConfig) bool {
	return strings.TrimSpace(f.Worker) != "" ||
		f.MaxRounds > 0 ||
		!f.Verify.Empty() ||
		f.Ship != nil
}

func overlayFinal(base config.FinalConfig, overlay config.RiskFinalConfig) config.FinalConfig {
	out := base
	out.Reviewers = slices.Clone(base.Reviewers)
	out.Verify = base.Verify.Clone()
	out.Ship = slices.Clone(base.Ship)
	if strings.TrimSpace(overlay.Worker) != "" {
		out.Worker = overlay.Worker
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
