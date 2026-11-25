package orchestrate

import (
	"fmt"
	"slices"
	"strings"

	"github.com/kalverra/good-vibes/internal/change"
)

// PairHarness is what discovery found for one harness. A harness absent from
// PairWarningInput.Harnesses was never probed, so the warning rules stay quiet
// about it rather than guess.
type PairHarness struct {
	Installed bool
	// Models are the model ids the harness offers. An empty list means
	// discovery listed none, so a model check cannot tell a typo from an
	// unlisted model.
	Models []string
}

// PairWarningInput is the catalog data the pair warning rules read. Warnings
// never block a run.
type PairWarningInput struct {
	Pair       Pair
	Candidates []PairCandidate
	Harnesses  map[string]PairHarness
	// Risk is the change's effective risk level. The high-risk rule reads it.
	Risk string
}

// Warning is one non-blocking note about a run's pair. Text is the whole
// sentence the start screen, --print, and a plain run show as-is.
type Warning struct {
	Text string
}

// Tier names, cheap to strong, so a tier comparison reads as one table.
var tierOrder = []string{lowWorkerTier, defaultWorkerTier, reviewerTier}

// PairWarnings returns every non-blocking note about a pair, in rule order. It
// is pure: the catalog supplies the candidates and what discovery found. A
// warning the catalog cannot derive is left out, because a guessed warning
// costs more than a missing one.
func PairWarnings(in PairWarningInput) []Warning {
	if in.Pair.Worker.IsZero() {
		return nil
	}
	worker, workerKnown := candidateFor(in.Pair.Worker, in.Candidates)
	workerModel := roleModel(in.Pair.Worker, worker, workerKnown)

	out := make([]Warning, 0, len(in.Pair.Reviewers)+3)
	seen := make(map[string]bool, len(in.Pair.Reviewers)+3)
	add := func(text string) {
		if seen[text] {
			return
		}
		seen[text] = true
		out = append(out, Warning{Text: text})
	}

	for _, reviewer := range in.Pair.Reviewers {
		candidate, known := candidateFor(reviewer, in.Candidates)
		reviewerModel := roleModel(reviewer, candidate, known)

		if workerKnown && known && worker.IQ > 0 && candidate.IQ > 0 &&
			candidate.IQ < worker.IQ-reviewerIQMargin {
			add(fmt.Sprintf(
				"reviewer scores below the worker (IQ %.0f < %.0f); it may miss the worker's mistakes",
				candidate.IQ,
				worker.IQ,
			))
		}
		workerTierName := knownTier(in.Pair.Worker, worker, workerKnown)
		reviewerTierName := knownTier(reviewer, candidate, known)
		if worker.IQ <= 0 && candidate.IQ <= 0 && tierRank(reviewerTierName) > 0 &&
			tierRank(reviewerTierName) < tierRank(workerTierName) {
			add(fmt.Sprintf(
				"reviewer tier (%s) is below the worker tier (%s)",
				reviewerTierName,
				workerTierName,
			))
		}

		switch {
		case reviewer == in.Pair.Worker || (workerModel != "" && workerModel == reviewerModel):
			add("the worker reviews its own work; it shares the same blind spots")
		case worker.Family != "" && worker.Family == candidate.Family:
			add(fmt.Sprintf(
				"worker and reviewer are both %s; a different family catches more",
				candidate.Family,
			))
		}
	}

	if in.Risk == string(change.LevelHigh) && len(in.Pair.Reviewers) == 0 {
		add("high-risk change with no reviewer; only verify checks it")
	}

	roles := make([]Role, 0, 1+len(in.Pair.Reviewers))
	roles = append(roles, in.Pair.Worker)
	roles = append(roles, in.Pair.Reviewers...)
	for _, role := range roles {
		check, ok := in.Harnesses[role.Harness]
		if !ok {
			continue
		}
		if !check.Installed {
			add(role.Harness + " is not installed")
			continue
		}
		if role.Model != "" && len(check.Models) > 0 && !slices.Contains(check.Models, role.Model) {
			add(fmt.Sprintf("%s is not in %s's model list", role.Model, role.Harness))
		}
	}
	return out
}

// candidateFor finds the catalog entry for a role. A tier role matches by its
// tier name, because a configured favorite names the same model a person
// reaches through that tier.
func candidateFor(role Role, cands []PairCandidate) (PairCandidate, bool) {
	for _, c := range cands {
		if c.Role == role {
			return c, true
		}
	}
	if role.Model == "" && role.Tier != "" {
		for _, c := range cands {
			if c.Role.Harness == role.Harness && c.Tier == role.Tier {
				return c, true
			}
		}
	}
	return PairCandidate{}, false
}

// roleModel resolves the model a role runs. A tier role reads its candidate's
// model, and an unknown role has none.
func roleModel(role Role, candidate PairCandidate, known bool) string {
	if role.Model != "" {
		return role.Model
	}
	if known {
		return candidate.Role.Model
	}
	return ""
}

// knownTier resolves a role's tier: its own, else the tier of the candidate it
// matched.
func knownTier(role Role, candidate PairCandidate, known bool) string {
	if known && candidate.Tier != "" {
		return candidate.Tier
	}
	return strings.TrimSpace(role.Tier)
}

// tierRank orders a tier name from cheap to strong. Zero means unknown, so an
// unknown tier never compares.
func tierRank(tier string) int {
	for i, name := range tierOrder {
		if tier == name {
			return i + 1
		}
	}
	return 0
}
