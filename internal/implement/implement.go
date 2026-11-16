// Package implement turns a designed change into one interactive
// implementation session: it picks the next phase and builds the prompt.
package implement

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
)

// Plan is one prepared implementation session.
type Plan struct {
	// Change is the change being implemented.
	Change *change.Change
	// Phase is the first phase with an unfinished task.
	Phase change.Phase
	// Harness is the harness name resolved from the flag or config.
	Harness string
	// Prompt is the text handed to the harness.
	Prompt string

	proposal *change.Proposal
}

// Brief is the read-only plan a start screen shows before a session begins.
type Brief struct {
	// Change is the change being implemented.
	Change *change.Change
	// Phase is the first phase with an unfinished task.
	Phase change.Phase
	// Next is the first unfinished task in that phase.
	Next change.Task
	// Handoff is the latest phase handoff, or nil on the first session.
	Handoff *change.Handoff
	// Phases are the phases the run will cover, from the starting phase to the
	// end of the TODO, in order.
	Phases []change.Phase
	// Effort is the change's effective rating: the design's, else the
	// proposal's.
	Effort change.Effort
	// DesignEffort is the design's own rating. An unrated phase inherits it.
	DesignEffort change.Effort
	// Done and Total count tasks across the whole change.
	Done, Total int

	todo *change.Todo
}

// PhaseEffort returns a phase's effective rating: its own, else the design's.
func (b *Brief) PhaseEffort(phase change.Phase) change.Effort {
	if phase.Effort != "" {
		return phase.Effort
	}
	if b.todo != nil {
		return b.todo.Effort
	}
	return b.DesignEffort
}

// Focus moves the brief to a run's saved phase and task. A missing phase or
// task leaves the brief on the first unfinished task.
func (b *Brief) Focus(phase, task int) {
	if b.todo == nil {
		return
	}
	for _, candidate := range b.todo.Phases {
		if candidate.Number != phase {
			continue
		}
		b.Phase = candidate
		b.Phases = PhasesFrom(b.todo, phase)
		if task >= 1 && task <= len(candidate.Tasks) {
			b.Next = candidate.Tasks[task-1]
		}
		return
	}
}

// PhasesFrom returns the phases from a phase number onward, in order.
func PhasesFrom(todo *change.Todo, from int) []change.Phase {
	var phases []change.Phase
	for _, phase := range todo.Phases {
		if phase.Number >= from {
			phases = append(phases, phase)
		}
	}
	return phases
}

// Inspect reads a designed change and returns the plan for its next phase. It
// applies the same checks as Prepare and never writes.
func Inspect(store *change.Store, cfg config.Config, slug string) (*Brief, error) {
	ch, proposal, design, todo, err := Validate(store, cfg, slug)
	if err != nil {
		return nil, err
	}
	phase, next, ok := todo.Next()
	if !ok {
		return nil, allTasksDoneError(slug, design)
	}
	handoff, err := ch.LatestHandoff()
	if err != nil {
		return nil, err
	}
	done, total := todo.Counts()
	return &Brief{
		Change:       ch,
		Phase:        phase,
		Next:         next,
		Handoff:      handoff,
		Phases:       PhasesFrom(todo, phase.Number),
		Effort:       change.EffectiveEffort(todo, proposal.Meta),
		DesignEffort: todo.Effort,
		Done:         done,
		Total:        total,
		todo:         todo,
	}, nil
}

// Prepare reads a designed change and builds the plan for its next phase. It
// writes nothing; MarkStarted records that the session began. A change must
// have a valid design and at least one unfinished task.
func Prepare(store *change.Store, cfg config.Config, slug, harnessName string) (*Plan, error) {
	ch, proposal, design, todo, err := Validate(store, cfg, slug)
	if err != nil {
		return nil, err
	}
	phase, _, ok := todo.Next()
	if !ok {
		return nil, allTasksDoneError(slug, design)
	}

	if harnessName == "" {
		harnessName = cfg.DefaultHarness
	}
	if harnessName == "" {
		return nil, errors.New("no harness selected; set default_harness or pass --harness")
	}
	handoff, err := ch.LatestHandoff()
	if err != nil {
		return nil, err
	}

	return &Plan{
		Change:   ch,
		Phase:    phase,
		Harness:  harnessName,
		Prompt:   buildPrompt(slug, proposal.Body, design.Body, phase, handoff),
		proposal: proposal,
	}, nil
}

// Validate checks that a session can start on a change. It returns the change,
// its proposal, design, and parsed TODO, and never writes.
func Validate(
	store *change.Store,
	cfg config.Config,
	slug string,
) (*change.Change, *change.Proposal, *change.Design, *change.Todo, error) {
	ch, err := store.Get(slug)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	proposal, err := ch.LoadProposal()
	if err != nil {
		return nil, nil, nil, nil, err
	}
	if err := checkAcceptance(proposal, cfg, slug); err != nil {
		return nil, nil, nil, nil, err
	}
	if err := checkStatus(proposal, slug); err != nil {
		return nil, nil, nil, nil, err
	}

	design, err := ch.LoadDesign()
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil, nil, nil, fmt.Errorf(
				"change %q has no design; run `good-vibes design %s`",
				slug,
				slug,
			)
		}
		return nil, nil, nil, nil, err
	}
	todo, err := design.Todo()
	if err != nil {
		return nil, nil, nil, nil, fmt.Errorf("%s: %w", design.Path, err)
	}
	if problems := todo.Validate(); len(problems) > 0 {
		return nil, nil, nil, nil, todoGrammarError(design.Path, problems)
	}
	return ch, proposal, design, todo, nil
}

// MarkStarted moves the change to implementing. It is idempotent for a change
// that already started.
func (p *Plan) MarkStarted() error {
	switch p.proposal.Meta.Status {
	case change.StatusImplementing:
		return nil
	case change.StatusDesigned:
		p.proposal.Meta.Status = change.StatusImplementing
		return p.proposal.Save()
	default:
		return fmt.Errorf("cannot start %q from status %q", p.Change.Slug, p.proposal.Meta.Status)
	}
}

// checkAcceptance applies the same gate as the design command. Terminal
// statuses report their own problem, so they skip this one.
func checkAcceptance(proposal *change.Proposal, cfg config.Config, slug string) error {
	if !cfg.Flow.RequireAccept {
		return nil
	}
	switch proposal.Meta.Status {
	case change.StatusRejected, change.StatusDone:
		return nil
	}
	if proposal.Meta.Status == change.StatusProposed {
		return fmt.Errorf(
			"change %q is not accepted; run `good-vibes accept %s --by <names> [--in <url>]` first",
			slug,
			slug,
		)
	}
	if problems := proposal.Meta.AcceptanceProblems(); len(problems) > 0 {
		return fmt.Errorf(
			"change %q has incomplete acceptance: %s",
			slug,
			strings.Join(problems, "; "),
		)
	}
	return nil
}

// checkStatus requires a confirmed design before a session starts.
func checkStatus(proposal *change.Proposal, slug string) error {
	switch proposal.Meta.Status {
	case change.StatusDesigned, change.StatusImplementing:
		return nil
	case change.StatusDone:
		return fmt.Errorf("change %q is done", slug)
	case change.StatusRejected:
		return fmt.Errorf("change %q is rejected", slug)
	default:
		return fmt.Errorf(
			"change %q is %s; run `good-vibes design %s` to confirm the design first",
			slug,
			proposal.Meta.Status,
			slug,
		)
	}
}

// todoGrammarError renders TODO problems as one error.
func todoGrammarError(designPath string, problems []string) error {
	var message strings.Builder
	fmt.Fprintf(&message, "%s does not follow the TODO grammar:", designPath)
	for _, problem := range problems {
		fmt.Fprintf(&message, "\n  - %s", problem)
	}
	return errors.New(message.String())
}

// allTasksDoneError refuses to advise `good-vibes done` when `## Reviews` has
// open or malformed checkboxes.
func allTasksDoneError(slug string, design *change.Design) error {
	reviews, err := design.Reviews()
	if err != nil {
		return fmt.Errorf("%s: %w", design.Path, err)
	}
	if problems := reviews.Validate(); len(problems) > 0 {
		return fmt.Errorf("%s has invalid ## Reviews: %s", design.Path, strings.Join(problems, "; "))
	}
	if item, ok := reviews.Next(); ok {
		done, total := reviews.Counts()
		return fmt.Errorf(
			"all tasks in %q are done, but %d of %d reviews remain open (next: %s); run `good-vibes implement %s --resume` or complete the review",
			slug,
			total-done,
			total,
			item.Text,
			slug,
		)
	}
	return fmt.Errorf("all tasks in %q are done; run `good-vibes done %s`", slug, slug)
}
