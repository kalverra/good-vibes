package orchestrate

import (
	"fmt"
	"slices"
	"strings"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/implement"
)

// Where a run's pair came from. The saved record keeps the source so --print,
// status, and history can say why a lineup was chosen.
const (
	// PairSourceFlag means --pair named the pair.
	PairSourceFlag = "flag"
	// PairSourceProfile means the selected profile's pair setting named it.
	PairSourceProfile = "profile"
	// PairSourceConfig means implement.rating_pairs mapped the change's rating.
	PairSourceConfig = "config"
	// PairSourceHistory means past runs ran the same lineup.
	PairSourceHistory = "history"
	// PairSourceSuggested means the ranking rule picked an installed lineup.
	PairSourceSuggested = "suggested"
	// PairSourceEdited means a person edited the worker or reviewers run-wide.
	PairSourceEdited = "edited"
)

// Pair is a worker and its reviewers, applied to a whole run. Pairs come from
// config by name, so a person can reuse one lineup across runs. A suggestion
// carries the reason it was ranked, which is shown on the start screen and
// never saved.
type Pair struct {
	Name      string `json:"name,omitempty"`
	Worker    Role   `json:"worker"`
	Reviewers []Role `json:"reviewers,omitempty"`
	Reason    string `json:"-"`
}

// Clone copies a pair and its reviewer list.
func (p Pair) Clone() Pair {
	out := p
	out.Reviewers = append([]Role(nil), p.Reviewers...)
	return out
}

// PairRecord is the pair a run started from. It is saved in state.json so a
// resume, status, and history read the same lineup even after config changes.
// Name is empty for a pair a person edited or a suggestion. Reason explains a
// suggestion and is never saved.
type PairRecord struct {
	// Name is the configured pair name. It is empty when a person edited the
	// lineup on the start screen or a suggestion supplied it.
	Name string `json:"name,omitempty"`
	// Worker is the worker role.
	Worker Role `json:"worker"`
	// Reviewers are the reviewer roles.
	Reviewers []Role `json:"reviewers,omitempty"`
	// Rating is the change's pair rating, the higher of its effective
	// complexity and risk. It is empty when the change has no ratings.
	Rating string `json:"rating,omitempty"`
	// Source is where the pair came from: `flag` (`--pair`), `profile` (the
	// selected profile's `pair`), `config` (`implement.rating_pairs`),
	// `history` (one of up to three used lineups from the newest 50 runs; the
	// screen labels it `used`), `suggested` (ranked from installed models), or
	// `edited` (a run-wide edit on the start screen).
	Source string `json:"source"`
	Reason string `json:"-"`
}

// Clone copies a pair record and its reviewer list.
func (p PairRecord) Clone() PairRecord {
	out := p
	out.Reviewers = append([]Role(nil), p.Reviewers...)
	return out
}

// PairInput is what resolves a new run's pairs. It reads the run store for
// history and ranks the candidates the catalog supplies; tests pass nil to keep
// both sources out.
type PairInput struct {
	// Flag is --pair.
	Flag string
	// Config is merged with the run's profile applied.
	Config config.Config
	// Brief carries the change's effective ratings. Nil for a resume or when
	// flags pin the lineup.
	Brief *implement.Brief
	// Store reads past runs for the lineups a person used. Nil skips history.
	Store *Store
	// Machine is what this computer can run, so history never offers a lineup
	// whose harness or exact model is gone and suggestions rank installed
	// models. Nil trusts a saved lineup and skips suggestions.
	Machine Machine
}

// ResolvePair picks the run's highest-priority pair. A nil result means no
// pair applies and the plain implement roles do. It is ResolvePairs' first
// result.
func ResolvePair(in PairInput) (*PairRecord, error) {
	pairs, err := ResolvePairs(in)
	if err != nil {
		return nil, err
	}
	if len(pairs) == 0 {
		return nil, nil
	}
	return pairs[0], nil
}

// ResolvePairs returns every pair a start screen may offer, in resolve order:
// flag, profile, rating config, used lineups, then suggestions. Equivalent
// lineups collapse, so a used lineup that matches config appears once. A nil
// result means no pair applies and the plain implement roles do.
func ResolvePairs(in PairInput) ([]*PairRecord, error) {
	_, resolve, candidates := machineFacts(in.Machine)
	rating := pairRating(in.Brief)
	pairs := make([]*PairRecord, 0, 1+usedLimit+len(candidates))
	add := func(record *PairRecord) {
		if record == nil {
			return
		}
		key := lineupKey(*record, resolve)
		for _, existing := range pairs {
			if lineupKey(*existing, resolve) == key {
				return
			}
		}
		pairs = append(pairs, record)
	}

	if name := strings.TrimSpace(in.Flag); name != "" {
		record, err := pairRecord(in.Config, name, PairSourceFlag, rating)
		if err != nil {
			return nil, fmt.Errorf("--pair: %w", err)
		}
		add(record)
	} else if name := strings.TrimSpace(in.Config.Implement.Pair); name != "" {
		record, err := pairRecord(in.Config, name, PairSourceProfile, rating)
		if err != nil {
			return nil, fmt.Errorf("implement.pair: %w", err)
		}
		add(record)
	} else if rating != "" {
		if name := strings.TrimSpace(in.Config.Implement.RatingPairs[rating]); name != "" {
			record, err := pairRecord(in.Config, name, PairSourceConfig, rating)
			if err != nil {
				return nil, fmt.Errorf("implement.rating_pairs.%s: %w", rating, err)
			}
			add(record)
		}
	}

	// A nil brief means flags pinned the lineup for every phase, so used
	// lineups and suggestions would fight the explicit worker or reviewers.
	if in.Brief != nil {
		used, err := usedPairs(in, rating)
		if err != nil {
			return nil, err
		}
		for _, record := range used {
			add(record)
		}
		suggestions := SuggestPairs(candidates, rating)
		if len(used) > 0 && len(suggestions) > suggestTail {
			suggestions = suggestions[:suggestTail]
		}
		for _, suggestion := range suggestions {
			add(&PairRecord{
				Worker:    suggestion.Worker,
				Reviewers: suggestion.Reviewers,
				Rating:    rating,
				Source:    PairSourceSuggested,
				Reason:    suggestion.Reason,
			})
		}
	}
	return pairs, nil
}

// History tuning. The window makes a lineup fade when a person stops using it,
// and the limit keeps the used lineups ahead of the suggestion tail.
const (
	// historyWindow is how many of the newest runs count.
	historyWindow = 50
	// usedLimit caps the used lineups one start screen offers.
	usedLimit = 3
	// suggestTail caps the suggestions that follow used lineups, so a habit
	// keeps most of the short list. With no used lineup the full list shows.
	suggestTail = 2
)

// usedLineup is one distinct lineup and how the person has used it.
type usedLineup struct {
	record    PairRecord // newest spelling, newest saved name
	key       string     // resolved identity shared by equal lineups
	count     int
	newest    string // Run.Started of the newest run
	ratingHit bool   // some run saved a pair with the change's rating
}

// usedPairs returns up to usedLimit lineups ranked by how often the person ran
// them in the newest historyWindow runs. The rating only breaks ties, so a
// lineup trusted at one rating is a better guess than an untried model. Equal
// lineups group together even when their saved names differ.
func usedPairs(in PairInput, rating string) ([]*PairRecord, error) {
	harnesses, resolve, _ := machineFacts(in.Machine)
	if in.Store == nil {
		return nil, nil
	}
	runs, err := in.Store.List()
	if err != nil {
		return nil, fmt.Errorf("read run history: %w", err)
	}
	window := min(len(runs), historyWindow)
	if len(runs) > window {
		runs = runs[len(runs)-window:]
	}

	groups := make([]*usedLineup, 0, len(runs))
	for _, run := range runs {
		record, ok := lineupFromRun(run)
		if !ok {
			continue
		}
		key := lineupKey(record, resolve)
		var group *usedLineup
		for _, existing := range groups {
			if existing.key == key {
				group = existing
				break
			}
		}
		if group == nil {
			group = &usedLineup{record: record, key: key}
			groups = append(groups, group)
		}
		group.count++
		if run.Started > group.newest {
			group.newest = run.Started
			group.record = record
		}
		if run.Pair != nil && rating != "" && run.Pair.Rating == rating {
			group.ratingHit = true
		}
	}

	slices.SortStableFunc(groups, func(a, b *usedLineup) int {
		if a.count != b.count {
			return b.count - a.count
		}
		switch {
		case a.ratingHit && !b.ratingHit:
			return -1
		case b.ratingHit && !a.ratingHit:
			return 1
		}
		return strings.Compare(b.newest, a.newest)
	})

	out := make([]*PairRecord, 0, usedLimit)
	for _, group := range groups {
		if len(out) == usedLimit {
			break
		}
		if !pairAvailable(group.record, harnesses, resolve) {
			continue
		}
		record := group.record.Clone()
		record.Source = PairSourceHistory
		record.Rating = rating
		if window == historyWindow {
			record.Reason = fmt.Sprintf("ran in %d of the last %d runs", group.count, window)
		} else {
			record.Reason = fmt.Sprintf("ran in %d of %d runs", group.count, window)
		}
		out = append(out, &record)
	}
	return out, nil
}

// lineupFromRun reads the lineup a saved run ran. The saved pair wins because a
// person chose it as one unit. Without one, the roster supplies the worker, and
// the final gate supplies the reviewers that ran at change cadence. A mixed
// roster has no single lineup and is skipped.
func lineupFromRun(run *Run) (PairRecord, bool) {
	if run == nil {
		return PairRecord{}, false
	}
	if run.Pair != nil {
		if run.Pair.Worker.Harness == "" {
			return PairRecord{}, false
		}
		return run.Pair.Clone(), true
	}

	var worker Role
	if len(run.Roster) > 0 {
		worker = run.Roster[0].Worker
		for _, lineup := range run.Roster[1:] {
			if lineup.Worker != worker {
				return PairRecord{}, false
			}
		}
	} else if run.Roles != nil {
		worker = run.Roles.Worker
	}
	if worker.Harness == "" {
		return PairRecord{}, false
	}

	var reviewers []Role
	switch {
	case run.Final != nil:
		reviewers = run.Final.Reviewers
	case len(run.Roster) > 0:
		reviewers = firstRosterLineup(run.Roster).Reviewers
	case run.Roles != nil:
		reviewers = run.Roles.Reviewers
	}
	return PairRecord{
		Worker:    worker,
		Reviewers: append([]Role(nil), reviewers...),
	}, true
}

// firstRosterLineup returns the lowest-numbered phase in a roster.
func firstRosterLineup(roster []PhaseLineup) PhaseLineup {
	first := roster[0]
	for _, lineup := range roster[1:] {
		if lineup.Phase < first.Phase {
			first = lineup
		}
	}
	return first
}

// pairAvailable reports whether a lineup can run on this machine. A nil
// harness map has no discovery data, so the saved lineup is trusted. A harness
// absent from the map was never probed, so it stays. Otherwise every role's
// harness must be installed, and its exact model must appear in a non-empty
// model list. A tier role is checked through resolve. An empty list cannot tell
// a typo from an unlisted model.
func pairAvailable(pair PairRecord, harnesses map[string]PairHarness, resolve func(Role) string) bool {
	if harnesses == nil {
		return true
	}
	roles := append([]Role{pair.Worker}, pair.Reviewers...)
	for _, role := range roles {
		if role.Harness == "" {
			return false
		}
		check, ok := harnesses[role.Harness]
		if !ok {
			continue
		}
		if !check.Installed {
			return false
		}
		model := role.Model
		if model == "" && resolve != nil {
			model = resolve(role)
		}
		if model != "" && len(check.Models) > 0 && !slices.Contains(check.Models, model) {
			return false
		}
	}
	return true
}

// lineupKey is a lineup's spelling-independent identity. With resolve, each
// role contributes its harness and exact model, so a tier and the model it
// names compare equal. A role resolve cannot place keeps its saved spelling.
func lineupKey(record PairRecord, resolve func(Role) string) string {
	keys := make([]string, 0, 1+len(record.Reviewers))
	keys = append(keys, roleKey(record.Worker, resolve))
	for _, reviewer := range record.Reviewers {
		keys = append(keys, roleKey(reviewer, resolve))
	}
	return strings.Join(keys, "\x01")
}

// roleKey is one role's part of a lineup key.
func roleKey(role Role, resolve func(Role) string) string {
	if resolve != nil {
		if model := resolve(role); model != "" {
			return role.Harness + "\x00" + model
		}
	}
	return role.Harness + "\x00" + role.Tier + "\x00" + role.Model
}

// samePair reports whether two records name the same worker and reviewers. The
// name, source, rating, and reason do not change the lineup.
func samePair(a, b PairRecord) bool {
	return a.Worker == b.Worker && slices.Equal(a.Reviewers, b.Reviewers)
}

// pairRecord reads a named pair and stamps its source and rating.
func pairRecord(cfg config.Config, name, source, rating string) (*PairRecord, error) {
	pair, err := PairFromConfig(cfg, name)
	if err != nil {
		return nil, err
	}
	return &PairRecord{
		Name:      pair.Name,
		Worker:    pair.Worker,
		Reviewers: pair.Reviewers,
		Rating:    rating,
		Source:    source,
	}, nil
}

// pairRating is the higher of a change's effective complexity and risk. It is
// empty when the change has no ratings.
func pairRating(brief *implement.Brief) string {
	if brief == nil {
		return ""
	}
	return string(change.MaxLevel(brief.Ratings.Complexity, brief.Ratings.Risk))
}

// PairFromConfig reads a named pair from config. Reviewers inherit the
// worker's harness unless they name one.
func PairFromConfig(cfg config.Config, name string) (Pair, error) {
	name = strings.TrimSpace(name)
	entry, ok := cfg.Implement.Pairs[name]
	if !ok {
		return Pair{}, fmt.Errorf("implement.pairs.%s is not defined", name)
	}
	known := KnownHarnesses(cfg)
	worker, err := parseRole(entry.Worker, cfg.DefaultHarness, known)
	if err != nil {
		return Pair{}, fmt.Errorf("implement.pairs.%s.worker: %w", name, err)
	}
	reviewers := make([]Role, 0, len(entry.Reviewers))
	for i, raw := range entry.Reviewers {
		reviewer, err := parseRole(raw, worker.Harness, known)
		if err != nil {
			return Pair{}, fmt.Errorf("implement.pairs.%s.reviewers[%d]: %w", name, i, err)
		}
		reviewers = append(reviewers, reviewer)
	}
	return Pair{Name: name, Worker: worker, Reviewers: reviewers}, nil
}
