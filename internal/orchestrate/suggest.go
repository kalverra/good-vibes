package orchestrate

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
)

// PairCandidate is one installed model a suggestion may rank. The catalog
// supplies a name, family, IQ, and blended price; zero means the source did
// not know that value.
type PairCandidate struct {
	Role   Role
	Name   string
	Family string
	IQ     float64
	Price  float64
	Tier   string
}

// Suggestion tuning. Every number and tier name is here so the rule reads as
// one table and a test can name the constant it exercises.
const (
	// suggestLimit caps the pairs one rating offers.
	suggestLimit = 3
	// reviewerIQMargin is how far below its worker a reviewer may score and
	// still qualify. A larger gap would let a weak reviewer approve work it
	// cannot judge.
	reviewerIQMargin = 5.0
	// mediumFloorPercentile and highFloorPercentile set the worker's IQ floor
	// from the known scores. Low starts at zero, so every scored model passes.
	mediumFloorPercentile = 0.5
	highFloorPercentile   = 0.6
	// Tier fallback: a cheap worker for low ratings, a mid worker otherwise,
	// and a top reviewer on another harness when one exists.
	lowWorkerTier     = "fast"
	defaultWorkerTier = "mid"
	reviewerTier      = "top"
)

// Default suggestion rule. It matches the embedded config, so a pure call with
// a zero SuggestConfig still suggests the documented cadence.
var defaultSuggestCadence = map[string]string{
	string(change.LevelLow):    config.CadenceChange,
	string(change.LevelMedium): config.CadencePhase,
	string(change.LevelHigh):   config.CadencePhase,
}

// CadenceSuggestion is the review cadence a new run suggests for one phase.
type CadenceSuggestion struct {
	Phase   int
	Cadence string // change, phase, or task
	Reason  string // "risk high, complexity high"
}

// FinalWorkerSourceSuggested means a high-rated change suggested the final
// gate's worker.
const FinalWorkerSourceSuggested = "suggested"

// FinalWorkerSuggestion is the final gate worker a new run suggests.
type FinalWorkerSuggestion struct {
	Worker Role
	Reason string // "high-rated change"
}

// SuggestFinalWorker proposes the final gate's worker when config leaves
// implement.final.worker unset and the change's pair rating is high. It picks
// the first phase's first reviewer, because a gate that verifies a high-rated
// change should build with a reviewer-grade model. It is pure and never reads
// config or disk.
func SuggestFinalWorker(
	cfg config.Config,
	rating string,
	roster []PhaseLineup,
	roles Roles,
) (FinalWorkerSuggestion, bool) {
	if strings.TrimSpace(cfg.Implement.Final.Worker) != "" {
		return FinalWorkerSuggestion{}, false
	}
	if rating != string(change.LevelHigh) {
		return FinalWorkerSuggestion{}, false
	}
	worker, ok := firstReviewer(roster, roles)
	if !ok {
		return FinalWorkerSuggestion{}, false
	}
	return FinalWorkerSuggestion{Worker: worker, Reason: "high-rated change"}, true
}

// firstReviewer returns the run's first phase reviewer, falling back to the
// run-wide first reviewer when no roster names a phase.
func firstReviewer(roster []PhaseLineup, roles Roles) (Role, bool) {
	if len(roster) > 0 {
		for _, reviewer := range firstRosterLineup(roster).Reviewers {
			if !reviewer.IsZero() {
				return reviewer, true
			}
		}
	}
	for _, reviewer := range roles.Reviewers {
		if !reviewer.IsZero() {
			return reviewer, true
		}
	}
	return Role{}, false
}

// SuggestCadence proposes a review cadence per phase. A phase starts from its
// risk's configured entry, high complexity raises it one step, and the defer
// limit moves the highest-rated change-cadence phases to phase. It is pure and
// never reads config or disk.
func SuggestCadence(
	rule config.SuggestConfig,
	ratings change.Ratings,
	phases []change.Phase,
) []CadenceSuggestion {
	if len(phases) == 0 {
		return nil
	}
	cadences := rule.Cadence
	if len(cadences) == 0 {
		cadences = defaultSuggestCadence
	}
	deferLimit := rule.DeferLimit

	out := make([]CadenceSuggestion, 0, len(phases))
	for _, phase := range phases {
		phaseRatings := effectiveRatings(ratings, phase)
		cadence := cadenceForRisk(cadences, phaseRatings.Risk)
		if phaseRatings.Complexity == change.LevelHigh {
			cadence = raiseCadence(cadence)
		}
		out = append(out, CadenceSuggestion{
			Phase:   phase.Number,
			Cadence: cadence,
			Reason:  ratingReason(phaseRatings),
		})
	}
	if deferLimit <= 0 {
		return out
	}
	applyDeferLimit(out, phases, deferLimit)
	return out
}

// effectiveRatings fills each unrated phase axis from the change's rating, so
// an unrated phase follows the change it belongs to.
func effectiveRatings(changeRatings change.Ratings, phase change.Phase) change.Ratings {
	out := phase.Ratings()
	if out.Complexity == "" {
		out.Complexity = changeRatings.Complexity
	}
	if out.Risk == "" {
		out.Risk = changeRatings.Risk
	}
	return out
}

// cadenceForRisk reads the rule's entry for one risk level, defaulting to
// change when the rule leaves it out.
func cadenceForRisk(cadences map[string]string, risk change.Level) string {
	switch cadence := cadences[string(risk)]; cadence {
	case config.CadenceChange, config.CadencePhase, config.CadenceTask:
		return cadence
	default:
		return config.CadenceChange
	}
}

// raiseCadence moves one cadence a step toward more frequent review.
func raiseCadence(cadence string) string {
	switch cadence {
	case config.CadenceChange:
		return config.CadencePhase
	case config.CadencePhase:
		return config.CadenceTask
	default:
		return cadence
	}
}

// ratingReason names the phase's effective ratings in the display order.
func ratingReason(ratings change.Ratings) string {
	parts := make([]string, 0, 2)
	if ratings.Risk != "" {
		parts = append(parts, "risk "+string(ratings.Risk))
	}
	if ratings.Complexity != "" {
		parts = append(parts, "complexity "+string(ratings.Complexity))
	}
	return strings.Join(parts, ", ")
}

// applyDeferLimit moves the highest-rated change-cadence phases to phase until
// only deferLimit remain. Phases compare by their higher rating, then by phase
// order, so the result is stable.
func applyDeferLimit(out []CadenceSuggestion, phases []change.Phase, deferLimit int) {
	deferred := make([]int, 0, len(out))
	byPhase := make(map[int]change.Phase, len(phases))
	for _, phase := range phases {
		byPhase[phase.Number] = phase
	}
	for i, suggestion := range out {
		phase := byPhase[suggestion.Phase]
		if suggestion.Cadence == config.CadenceChange &&
			change.MaxLevel(phase.Complexity, phase.Risk).Rank() > 0 {
			deferred = append(deferred, i)
		}
	}
	excess := len(deferred) - deferLimit
	if excess <= 0 {
		return
	}
	slices.SortStableFunc(deferred, func(a, b int) int {
		left, right := byPhase[out[a].Phase], byPhase[out[b].Phase]
		leftRank := change.MaxLevel(left.Complexity, left.Risk).Rank()
		rightRank := change.MaxLevel(right.Complexity, right.Risk).Rank()
		if leftRank != rightRank {
			return rightRank - leftRank
		}
		return out[a].Phase - out[b].Phase
	})
	for _, index := range deferred[:excess] {
		out[index].Cadence = config.CadencePhase
		out[index].Reason = fmt.Sprintf(
			"%s; %d phases would defer to the final gate",
			out[index].Reason,
			deferLimit,
		)
	}
}

// SuggestPairs ranks installed models into up to three worker-and-reviewer
// pairs for one rating. It is pure: the catalog supplies candidates and the
// rule never reads config or disk. Without quality data it falls back to
// configured tiers.
func SuggestPairs(cands []PairCandidate, rating string) []Pair {
	candidates := sortedCandidates(cands)
	if len(candidates) == 0 {
		return nil
	}
	if !hasKnownIQ(candidates) {
		return suggestByTier(candidates, rating)
	}
	workers := workersOverFloor(candidates, rating)
	if len(workers) == 0 {
		return suggestByTier(candidates, rating)
	}

	cheapest := cheapestWorker(workers)
	strongest := strongestWorker(workers)
	out := make([]Pair, 0, suggestLimit)
	reviewer, ok := bestReviewer(candidates, cheapest)
	addSuggestion(&out, cheapest, reviewer, ok, false, rating)
	reviewer, ok = cheapestReviewer(candidates, cheapest)
	addSuggestion(&out, cheapest, reviewer, ok, false, rating)
	reviewer, ok = bestReviewer(candidates, strongest)
	addSuggestion(&out, strongest, reviewer, ok, true, rating)
	return out
}

// sortedCandidates keeps the rule deterministic when a catalog repeats a
// price or score. It never drops a candidate.
func sortedCandidates(cands []PairCandidate) []PairCandidate {
	out := slices.Clone(cands)
	slices.SortStableFunc(out, func(a, b PairCandidate) int {
		return strings.Compare(a.Role.String(), b.Role.String())
	})
	return out
}

// hasKnownIQ reports whether any candidate has a published score.
func hasKnownIQ(cands []PairCandidate) bool {
	return slices.ContainsFunc(cands, func(c PairCandidate) bool { return c.IQ > 0 })
}

// workersOverFloor keeps scored candidates at or above the rating's IQ floor.
func workersOverFloor(cands []PairCandidate, rating string) []PairCandidate {
	floor := iqFloor(cands, rating)
	out := make([]PairCandidate, 0, len(cands))
	for _, c := range cands {
		if c.IQ > 0 && c.IQ >= floor {
			out = append(out, c)
		}
	}
	return out
}

// iqFloor reads the fixed percentile of the known scores for a rating. Low
// takes any scored model.
func iqFloor(cands []PairCandidate, rating string) float64 {
	var percentile float64
	switch rating {
	case string(change.LevelMedium):
		percentile = mediumFloorPercentile
	case string(change.LevelHigh):
		percentile = highFloorPercentile
	default:
		return 0
	}
	known := knownIQ(cands)
	if len(known) == 0 {
		return 0
	}
	index := int(math.Ceil(percentile*float64(len(known)))) - 1
	index = max(0, min(index, len(known)-1))
	return known[index]
}

// knownIQ returns the published scores in ascending order.
func knownIQ(cands []PairCandidate) []float64 {
	out := make([]float64, 0, len(cands))
	for _, c := range cands {
		if c.IQ > 0 {
			out = append(out, c.IQ)
		}
	}
	slices.Sort(out)
	return out
}

// cheapestWorker ranks qualifying workers by blended price, then IQ. A model
// without a price sorts last so a missing price never looks free.
func cheapestWorker(workers []PairCandidate) PairCandidate {
	out := slices.Clone(workers)
	slices.SortStableFunc(out, func(a, b PairCandidate) int {
		if order := comparePrice(a, b); order != 0 {
			return order
		}
		return compareIQ(b, a)
	})
	return out[0]
}

// strongestWorker ranks qualifying workers by IQ, then price.
func strongestWorker(workers []PairCandidate) PairCandidate {
	out := slices.Clone(workers)
	slices.SortStableFunc(out, func(a, b PairCandidate) int {
		if order := compareIQ(b, a); order != 0 {
			return order
		}
		return comparePrice(a, b)
	})
	return out[0]
}

// bestReviewer picks the strongest reviewer at or above the worker's IQ minus
// the margin, from another family. When no other family qualifies it allows the
// same family with a different model and its reason says so.
func bestReviewer(cands []PairCandidate, worker PairCandidate) (PairCandidate, bool) {
	reviewers := qualifyingReviewers(cands, worker, false)
	if len(reviewers) == 0 {
		reviewers = qualifyingReviewers(cands, worker, true)
	}
	if len(reviewers) == 0 {
		return PairCandidate{}, false
	}
	slices.SortStableFunc(reviewers, func(a, b PairCandidate) int {
		if order := compareIQ(b, a); order != 0 {
			return order
		}
		return comparePrice(a, b)
	})
	return reviewers[0], true
}

// cheapestReviewer picks the cheapest qualifying reviewer, preferring another
// family and a stronger score on a price tie.
func cheapestReviewer(cands []PairCandidate, worker PairCandidate) (PairCandidate, bool) {
	reviewers := qualifyingReviewers(cands, worker, false)
	if len(reviewers) == 0 {
		reviewers = qualifyingReviewers(cands, worker, true)
	}
	if len(reviewers) == 0 {
		return PairCandidate{}, false
	}
	slices.SortStableFunc(reviewers, func(a, b PairCandidate) int {
		if order := comparePrice(a, b); order != 0 {
			return order
		}
		return compareIQ(b, a)
	})
	return reviewers[0], true
}

// qualifyingReviewers filters candidates that can review a worker: a different
// model, close enough in IQ, and from another family unless sameFamily asks for
// the fallback.
func qualifyingReviewers(
	cands []PairCandidate,
	worker PairCandidate,
	sameFamily bool,
) []PairCandidate {
	out := make([]PairCandidate, 0, len(cands))
	for _, c := range cands {
		if c.Role == worker.Role {
			continue
		}
		if c.IQ < worker.IQ-reviewerIQMargin {
			continue
		}
		if sameFamilyAs(worker, c) != sameFamily {
			continue
		}
		out = append(out, c)
	}
	return out
}

// sameFamilyAs reports whether two candidates share a known family.
func sameFamilyAs(a, b PairCandidate) bool {
	return a.Family != "" && a.Family == b.Family
}

// comparePrice orders by blended price with an unknown price last.
func comparePrice(a, b PairCandidate) int {
	left, right := candidateCost(a), candidateCost(b)
	switch {
	case left < right:
		return -1
	case left > right:
		return 1
	default:
		return 0
	}
}

// compareIQ orders by score.
func compareIQ(a, b PairCandidate) int {
	switch {
	case a.IQ < b.IQ:
		return -1
	case a.IQ > b.IQ:
		return 1
	default:
		return 0
	}
}

// candidateCost is a candidate's blended price, or infinity when unknown.
func candidateCost(c PairCandidate) float64 {
	if c.Price > 0 {
		return c.Price
	}
	return math.Inf(1)
}

// addSuggestion appends one pair when its lineup is new. best is false when no
// reviewer qualified, so the pair still names the worker.
func addSuggestion(
	out *[]Pair,
	worker PairCandidate,
	reviewer PairCandidate,
	hasReviewer bool,
	strongest bool,
	rating string,
) {
	pair := Pair{
		Worker: worker.Role,
		Reason: workerReason(worker, rating, strongest),
	}
	if hasReviewer {
		pair.Reviewers = []Role{reviewer.Role}
		pair.Reason += " · " + reviewerReason(worker, reviewer)
	}
	for _, existing := range *out {
		if sameSuggestion(existing, pair) {
			return
		}
	}
	if len(*out) < suggestLimit {
		*out = append(*out, pair)
	}
}

// sameSuggestion compares only the lineup, so two reasons for one pair collapse.
func sameSuggestion(a, b Pair) bool {
	return samePair(
		PairRecord{Worker: a.Worker, Reviewers: a.Reviewers},
		PairRecord{Worker: b.Worker, Reviewers: b.Reviewers},
	)
}

// workerReason names why a scored worker was picked.
func workerReason(worker PairCandidate, rating string, strongest bool) string {
	if worker.IQ == 0 {
		return "configured favorite worker"
	}
	if strongest {
		return "strongest worker"
	}
	if rating == "" {
		return "cheapest worker"
	}
	return fmt.Sprintf("cheapest worker over the %s floor", rating)
}

// reviewerReason names the score gap and family relation.
func reviewerReason(worker, reviewer PairCandidate) string {
	delta := reviewer.IQ - worker.IQ
	var score string
	switch {
	case delta > 0:
		score = fmt.Sprintf("reviewer +%.0f IQ", delta)
	case delta < 0:
		score = fmt.Sprintf("reviewer %.0f IQ", delta)
	default:
		score = "reviewer equal IQ"
	}
	relation := "other family"
	if sameFamilyAs(worker, reviewer) {
		relation = "same family"
	}
	return score + ", " + relation
}

// suggestByTier is the fallback when no model has a quality score. It follows
// the configured favorites instead of guessing from prices.
func suggestByTier(cands []PairCandidate, rating string) []Pair {
	workerTier := defaultWorkerTier
	if rating == string(change.LevelLow) {
		workerTier = lowWorkerTier
	}
	worker, ok := firstTier(cands, workerTier)
	if !ok {
		worker = cands[0]
	}
	pair := Pair{Worker: worker.Role, Reason: tierWorkerReason(worker, workerTier)}
	if reviewer, ok := tierReviewer(cands, worker); ok {
		pair.Reviewers = []Role{reviewer.Role}
		pair.Reason += " · " + tierReviewerReason(worker, reviewer)
	}
	return []Pair{pair}
}

// firstTier finds the first candidate in a configured tier.
func firstTier(cands []PairCandidate, tier string) (PairCandidate, bool) {
	for _, c := range cands {
		if c.Tier == tier {
			return c, true
		}
	}
	return PairCandidate{}, false
}

// tierReviewer finds a top-tier reviewer on another harness, then the same
// harness, never the worker's own model.
func tierReviewer(cands []PairCandidate, worker PairCandidate) (PairCandidate, bool) {
	var (
		sameHarness PairCandidate
		foundSame   bool
	)
	for _, c := range cands {
		if c.Tier != reviewerTier || c.Role == worker.Role {
			continue
		}
		if c.Role.Harness != worker.Role.Harness {
			return c, true
		}
		if !foundSame {
			sameHarness = c
			foundSame = true
		}
	}
	if foundSame {
		return sameHarness, true
	}
	return PairCandidate{}, false
}

// tierWorkerReason names the tier the fallback asked for.
func tierWorkerReason(worker PairCandidate, wanted string) string {
	if worker.Tier != "" {
		return worker.Tier + " tier worker"
	}
	return wanted + " tier worker"
}

// tierReviewerReason says whether the reviewer came from another harness.
func tierReviewerReason(worker, reviewer PairCandidate) string {
	if worker.Role.Harness != reviewer.Role.Harness {
		return reviewerTier + " tier reviewer, other harness"
	}
	return reviewerTier + " tier reviewer, same harness"
}
