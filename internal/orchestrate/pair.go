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
	// PairSourceHistory means a past run of the same rating saved the pair.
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
	Name      string `json:"name,omitempty"`
	Worker    Role   `json:"worker"`
	Reviewers []Role `json:"reviewers,omitempty"`
	Rating    string `json:"rating,omitempty"`
	Source    string `json:"source"`
	Reason    string `json:"-"`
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
	// Store reads past runs for the last-used pair. Nil skips history.
	Store *Store
	// Installed names the harnesses discovery found. Nil trusts a saved pair,
	// which keeps --print useful without a catalog.
	Installed map[string]bool
	// Candidates are the installed models suggestions rank. Nil skips
	// suggestions.
	Candidates []PairCandidate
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
// flag, profile, rating config, history, then suggestions. Equivalent lineups
// collapse, so a last-used pair that matches config appears once. A nil result
// means no pair applies and the plain implement roles do.
func ResolvePairs(in PairInput) ([]*PairRecord, error) {
	rating := pairRating(in.Brief)
	pairs := make([]*PairRecord, 0, 1+len(in.Candidates))
	add := func(record *PairRecord) {
		if record == nil {
			return
		}
		for _, existing := range pairs {
			if samePair(*existing, *record) {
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

	history, err := lastUsedPair(in, rating)
	if err != nil {
		return nil, err
	}
	add(history)

	// A nil brief means flags pinned the lineup for every phase, so suggestions
	// would fight the explicit worker or reviewers.
	if in.Brief != nil {
		for _, suggestion := range SuggestPairs(in.Candidates, rating) {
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

// lastUsedPair returns the newest past run whose saved pair has this rating and
// whose harnesses are still installed. Runs from before pairs existed have no
// record and are skipped.
func lastUsedPair(in PairInput, rating string) (*PairRecord, error) {
	if in.Store == nil || rating == "" {
		return nil, nil
	}
	runs, err := in.Store.List()
	if err != nil {
		return nil, fmt.Errorf("read run history: %w", err)
	}
	for _, run := range slices.Backward(runs) {
		if run.Pair == nil || run.Pair.Rating != rating {
			continue
		}
		if !pairInstalled(*run.Pair, in.Installed) {
			continue
		}
		record := run.Pair.Clone()
		record.Source = PairSourceHistory
		record.Reason = ""
		return &record, nil
	}
	return nil, nil
}

// pairInstalled reports whether every harness a pair names is installed. A nil
// installed set has no discovery data, so the saved pair is trusted.
func pairInstalled(pair PairRecord, installed map[string]bool) bool {
	if installed == nil {
		return true
	}
	roles := append([]Role{pair.Worker}, pair.Reviewers...)
	for _, role := range roles {
		if role.Harness == "" || !installed[role.Harness] {
			return false
		}
	}
	return true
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
