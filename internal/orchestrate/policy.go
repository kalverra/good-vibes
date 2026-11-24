package orchestrate

import "github.com/kalverra/good-vibes/internal/config"

// Policy is a run's effective limits and choices: the saved run settings, with
// config filling any setting the run saved before it existed.
type Policy struct {
	// MaxRounds is the saved Roles budget, else the config lineup's, else
	// implement.max_rounds.
	MaxRounds int
	// FinalMaxRounds is the saved Final budget, else implement.final.max_rounds,
	// else MaxRounds.
	FinalMaxRounds int
	// MaxVerifyFails is the gate-failure budget. It is at least 1: the saved
	// setting, else implement.verify.max_fails.
	MaxVerifyFails int
	// Cadence is the run-wide review cadence: saved, else
	// implement.review_cadence.
	Cadence         string
	ReviewerSession string
	ReviewContext   []string
	Prompts         config.PromptConfig
	FinalVerify     config.VerifyConfig
	// Land is what the run does when it ends. It is never empty: saved, else
	// implement.final.land, else ask.
	Land string
	// Teams is how many phases of a parallel group run at once. It is at least
	// 1: saved, else implement.teams.
	Teams int
}

// PolicyFor returns the run's effective policy. It is pure: the run supplies
// what it saved, and config fills the rest. A nil run gets the config's values.
func PolicyFor(run *Run, cfg config.Config) Policy {
	policy := Policy{
		MaxRounds:       configMaxRounds(cfg),
		MaxVerifyFails:  max(1, cfg.Implement.Verify.MaxFails),
		Cadence:         cfg.Implement.ReviewCadence,
		ReviewerSession: cfg.Implement.ReviewerSession,
		ReviewContext:   append([]string(nil), cfg.Implement.ReviewContext...),
		Prompts:         cfg.Implement.Prompts,
		FinalVerify:     cfg.Implement.Final.Verify.Clone(),
		Land:            cfg.Implement.Final.Land,
		Teams:           max(1, cfg.Implement.Teams),
	}
	if policy.Land == "" {
		policy.Land = config.LandAsk
	}
	if run == nil {
		policy.FinalMaxRounds = finalMaxRounds(cfg, policy.MaxRounds)
		return policy
	}
	if run.Roles != nil && run.Roles.MaxRounds > 0 {
		policy.MaxRounds = run.Roles.MaxRounds
	}
	policy.FinalMaxRounds = finalMaxRounds(cfg, policy.MaxRounds)
	if run.Final != nil && run.Final.MaxRounds > 0 {
		policy.FinalMaxRounds = run.Final.MaxRounds
	}
	settings := run.Settings
	if !settings.hasSettings() {
		return policy
	}
	policy.ReviewerSession = settings.ReviewerSession
	// A run saved before review_cadence existed keeps its config value.
	if settings.ReviewCadence != "" {
		policy.Cadence = settings.ReviewCadence
	}
	policy.ReviewContext = append([]string(nil), settings.ReviewContext...)
	policy.Prompts = settings.Prompts
	policy.FinalVerify = settings.FinalVerify.Clone()
	// A run saved before final land existed keeps its config value.
	if settings.Land != "" {
		policy.Land = settings.Land
	}
	// A run saved before teams existed keeps its config value.
	if settings.Teams > 0 {
		policy.Teams = settings.Teams
	}
	// A run saved before this budget existed keeps its config value.
	if settings.VerifyMaxFails > 0 {
		policy.MaxVerifyFails = settings.VerifyMaxFails
	}
	return policy
}

// configMaxRounds reads the run's config round budget from the resolved
// lineup. A config that cannot resolve roles still has a raw budget to read.
func configMaxRounds(cfg config.Config) int {
	roles, err := ResolveRoles(cfg)
	if err == nil && roles.MaxRounds > 0 {
		return roles.MaxRounds
	}
	return cfg.Implement.MaxRounds
}

// finalMaxRounds falls back through config to the run-wide budget.
func finalMaxRounds(cfg config.Config, maxRounds int) int {
	if cfg.Implement.Final.MaxRounds > 0 {
		return cfg.Implement.Final.MaxRounds
	}
	return maxRounds
}

// FinalMaxVerifyFails is the final gate's gate-failure budget.
func (p Policy) FinalMaxVerifyFails() int {
	return max(1, p.FinalVerify.MaxFails)
}

// PhaseCadence is the roster entry's cadence, else the run-wide one.
func (p Policy) PhaseCadence(roster []PhaseLineup, phase int) string {
	if lineup, ok := FindLineup(roster, phase); ok && lineup.Cadence != "" {
		return lineup.Cadence
	}
	return p.Cadence
}
