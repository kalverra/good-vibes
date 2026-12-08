package orchestrate

import (
	"slices"
	"strings"

	"github.com/kalverra/good-vibes/internal/config"
)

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
	// FinalEffort is the fallback reasoning level for final reviewers whose
	// role names no effort; a role's own effort wins. Each harness forwards it
	// when harness.SupportsEffort allows, the same way it forwards a role.
	FinalEffort string
	// BlockingAfter is the last task or phase review round in which every
	// finding blocks. Later rounds defer all but LateBlocking categories.
	BlockingAfter int
	// LateBlocking names the finding categories that still block after
	// BlockingAfter in task and phase reviews. A finding without a category
	// always blocks.
	LateBlocking []string
	// FinalBlockingAfter is the last review round in which every finding
	// blocks. Later rounds defer all but FinalLateBlocking categories.
	FinalBlockingAfter int
	// FinalLateBlocking names the finding categories that still block after
	// FinalBlockingAfter. A finding without a category always blocks.
	FinalLateBlocking []string
	// DocsPass runs one docs-only review turn after the final code reviewers.
	DocsPass bool
	// Ship is the ordered recipe the run follows when it ends. It is never
	// nil: saved, else implement.final.ship, else ["ask"]. An empty recipe
	// keeps the branch.
	Ship []string
	// Teams is how many phases of a parallel group run at once. It is at least
	// 1: saved, else implement.teams.
	Teams int
}

// PolicyFor returns the run's effective policy. It is pure: the run supplies
// what it saved, and config fills the rest. A nil run gets the config's values.
func PolicyFor(run *Run, cfg config.Config) Policy {
	policy := Policy{
		MaxRounds:          configMaxRounds(cfg),
		MaxVerifyFails:     max(1, cfg.Implement.Verify.MaxFails),
		Cadence:            cfg.Implement.ReviewCadence,
		ReviewerSession:    cfg.Implement.ReviewerSession,
		ReviewContext:      append([]string(nil), cfg.Implement.ReviewContext...),
		Prompts:            cfg.Implement.Prompts,
		FinalVerify:        cfg.Implement.Final.Verify.Clone(),
		FinalEffort:        cfg.Implement.Final.Effort,
		BlockingAfter:      cfg.Implement.BlockingAfter,
		LateBlocking:       append([]string(nil), cfg.Implement.LateBlocking...),
		FinalBlockingAfter: cfg.Implement.Final.BlockingAfter,
		FinalLateBlocking:  append([]string(nil), cfg.Implement.Final.LateBlocking...),
		DocsPass:           cfg.Implement.Final.DocsPass,
		Ship:               slices.Clone(cfg.Implement.Final.Ship),
		Teams:              max(1, cfg.Implement.Teams),
	}
	if policy.Ship == nil {
		policy.Ship = config.DefaultShip()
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
	// Optional fields came later, so a saved zero keeps the config value. They
	// apply even to a run with no saved reviewer session, which had no settings
	// block at all but could still save a budget the person set.
	if settings.ReviewCadence != "" {
		policy.Cadence = settings.ReviewCadence
	}
	if recipe, ok := settings.ShipRecipe(); ok {
		policy.Ship = recipe
	}
	if settings.Teams > 0 {
		policy.Teams = settings.Teams
	}
	if settings.VerifyMaxFails > 0 {
		policy.MaxVerifyFails = settings.VerifyMaxFails
	}
	if settings.FinalEffort != "" {
		policy.FinalEffort = settings.FinalEffort
	}
	if settings.BlockingAfter != nil {
		policy.BlockingAfter = *settings.BlockingAfter
	}
	if settings.LateBlocking != nil {
		policy.LateBlocking = append([]string(nil), settings.LateBlocking...)
	}
	if settings.FinalBlockingAfter != nil {
		policy.FinalBlockingAfter = *settings.FinalBlockingAfter
	}
	if settings.FinalLateBlocking != nil {
		policy.FinalLateBlocking = append([]string(nil), settings.FinalLateBlocking...)
	}
	if !settings.hasSettings() {
		return policy
	}
	policy.ReviewerSession = settings.ReviewerSession
	policy.ReviewContext = append([]string(nil), settings.ReviewContext...)
	policy.Prompts = settings.Prompts
	policy.FinalVerify = settings.FinalVerify.Clone()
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

// splitReviewFindings separates a task or phase review round's findings into
// the ones that keep the review open and the ones it defers to the follow-ups
// list. Through BlockingAfter every finding blocks. After it, only a
// LateBlocking category blocks. A finding without a readable category always
// blocks, so a parse miss costs a round rather than a lost bug.
func (p Policy) splitReviewFindings(findings []GateFinding, round int) (blocking, deferred []GateFinding) {
	return splitFindings(findings, round, p.BlockingAfter, p.LateBlocking)
}

// splitFinalFindings separates a review round's findings into the ones that keep
// the gate open and the ones it defers to the close-out. It uses the final
// gate's own cutoff and category list.
func (p Policy) splitFinalFindings(findings []GateFinding, round int) (blocking, deferred []GateFinding) {
	return splitFindings(findings, round, p.FinalBlockingAfter, p.FinalLateBlocking)
}

// splitReviewVerdicts applies the late-round rule to a task or phase review
// round's verdicts. It returns copies that keep only the issues that block and
// the findings it deferred. Intent and Good stay on each copy, so the worker's
// feedback keeps the reviewer's context. A reviewer whose every issue was
// deferred reads as approved, so a phase review ticks its box.
func (p Policy) splitReviewVerdicts(verdicts []Verdict, round int) ([]Verdict, []GateFinding) {
	kept := make([]Verdict, 0, len(verdicts))
	var deferred []GateFinding
	for _, verdict := range verdicts {
		copied := verdict
		copied.Issues = nil
		for _, issue := range verdict.Issues {
			finding := GateFinding{
				Category: findingCategory(issue),
				Reviewer: verdict.Reviewer,
				Text:     issue,
			}
			if !blocksFinding(finding, round, p.BlockingAfter, p.LateBlocking) {
				deferred = append(deferred, finding)
				continue
			}
			copied.Issues = append(copied.Issues, issue)
		}
		if len(copied.Issues) == 0 && len(verdict.Issues) > 0 {
			copied.Approved = true
		}
		kept = append(kept, copied)
	}
	return kept, deferred
}

// splitFindings is the one late-round rule for every review scope. Through
// blockingAfter every finding blocks. After it, only a lateBlocking category
// blocks. A finding without a readable category always blocks.
func splitFindings(
	findings []GateFinding,
	round, blockingAfter int,
	lateBlocking []string,
) (blocking, deferred []GateFinding) {
	for _, finding := range findings {
		if blocksFinding(finding, round, blockingAfter, lateBlocking) {
			blocking = append(blocking, finding)
			continue
		}
		deferred = append(deferred, finding)
	}
	return blocking, deferred
}

// blocksFinding reports whether one finding keeps a review open in round.
func blocksFinding(finding GateFinding, round, blockingAfter int, lateBlocking []string) bool {
	if round <= blockingAfter {
		return true
	}
	if finding.Category == "" {
		return true
	}
	for _, late := range lateBlocking {
		if strings.EqualFold(strings.TrimSpace(late), finding.Category) {
			return true
		}
	}
	return false
}

// PhaseCadence is the roster entry's cadence, else the run-wide one.
func (p Policy) PhaseCadence(roster []PhaseLineup, phase int) string {
	if lineup, ok := FindLineup(roster, phase); ok && lineup.Cadence != "" {
		return lineup.Cadence
	}
	return p.Cadence
}
