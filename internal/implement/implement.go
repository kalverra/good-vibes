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
		return nil, fmt.Errorf("all tasks in %q are done; run `good-vibes done %s`", slug, slug)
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
		Prompt:   buildPrompt(slug, design.Body, phase, handoff),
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
			"change %q is not accepted; run `good-vibes accept %s --by <names> --in <url>` first",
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
		return fmt.Errorf("change %q is done and archived", slug)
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
