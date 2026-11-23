package change

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"

	"github.com/kalverra/good-vibes/internal/docs"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/markdown"
)

// DoneProvenance carries historical code paths and living doc IDs into the
// rendered ADR. The CLI gathers it from git/run state and the docs tree, which
// this package cannot import.
type DoneProvenance struct {
	Touched []string
	Related []string
}

// DoneOptions controls how a change closes.
type DoneOptions struct {
	// ADRPath is the absolute path of the decision doc to write.
	ADRPath string
	// Force closes a change with unfinished tasks, no close-out, or a close-out
	// nobody has reviewed, and replaces an existing ADR.
	Force bool
	// Checks run inside PlanDone after the change's own checks and before
	// anything is written. The CLI supplies the ones that need a run store, the
	// config, or the docs tree, which this package cannot import.
	Checks []DoneCheck
	// Provenance records the directories touched and living docs related to the
	// change on the rendered ADR.
	Provenance DoneProvenance
}

// DoneCheck is one check `done` runs on a change before it writes anything. A
// check returns a reason the change is not ready, or nil.
type DoneCheck func(c *Change) error

// DonePlan is a change that passed every check, with its ADR rendered and ready
// to write. PlanDone builds it and writes nothing.
type DonePlan struct {
	slug    string
	adrPath string
	dir     string
	adr     []byte
}

// DoneResult reports what closing a change did.
type DoneResult struct {
	ADRPath string
	// Removed is the change folder that was deleted.
	Removed string
}

// SummaryDocsHeading is the run summary section `done` carries into the ADR.
const SummaryDocsHeading = "Docs checked"

// Done closes a change: it plans the close, then writes the ADR and deletes the
// change folder.
func (s *Store) Done(slug string, opts DoneOptions) (*DoneResult, error) {
	plan, err := s.PlanDone(slug, opts)
	if err != nil {
		return nil, err
	}
	return plan.Apply()
}

// PlanDone runs every check a close needs and renders the ADR from the
// proposal's Why, Problem, and Decision sections and the close-out's sections.
// It writes nothing, so a caller that closes several changes can refuse the
// whole batch before the first write. A change that is not ready returns one
// error that names every reason.
func (s *Store) PlanDone(slug string, opts DoneOptions) (*DonePlan, error) {
	c, err := s.Get(slug)
	if err != nil {
		return nil, err
	}
	proposal, err := c.LoadProposal()
	if err != nil {
		return nil, err
	}
	var problems []string
	if proposal.Meta.Status == StatusRejected {
		problems = append(problems, fmt.Sprintf("change %q is rejected; leave it or delete it by hand", slug))
	}

	design, err := c.LoadDesign()
	switch {
	case err == nil:
		problems = append(problems, designProblems(slug, design, opts.Force)...)
	case errors.Is(err, fs.ErrNotExist):
		problems = append(
			problems,
			fmt.Sprintf("change %q has no %s; run `good-vibes design %s` first", slug, DesignFile, slug),
		)
	default:
		return nil, err
	}

	var closeout []string
	sections, err := closeoutSections(c, opts.Force)
	if err != nil {
		problems = append(problems, err.Error())
	} else {
		closeout = sections
	}
	checked, err := summaryDocsChecked(c)
	if err != nil {
		return nil, err
	}
	if !opts.Force {
		if err := requireFree(opts.ADRPath, "ADR"); err != nil {
			problems = append(problems, err.Error())
		}
	}
	for _, check := range opts.Checks {
		if err := check(c); err != nil {
			problems = append(problems, err.Error())
		}
	}
	if len(problems) > 0 {
		return nil, errors.New(strings.Join(problems, "; "))
	}

	adr, err := renderADR(c, proposal, closeout, checked, opts.Provenance)
	if err != nil {
		return nil, err
	}
	return &DonePlan{slug: slug, adrPath: opts.ADRPath, dir: c.Dir, adr: adr}, nil
}

// designProblems reports every unfinished task and review in a design.
func designProblems(slug string, design *Design, force bool) []string {
	todo, err := design.Todo()
	if err != nil {
		return []string{fmt.Sprintf("%s: %s", design.Path, err)}
	}
	var problems []string
	if done, total := todo.Counts(); done < total && !force {
		_, next, _ := todo.Next()
		problems = append(problems, fmt.Sprintf(
			"change %q has %d of %d tasks done; next: %s; finish it or pass --force",
			slug,
			done,
			total,
			next.Text,
		))
	}
	reviews := design.Reviews()
	if done, total := reviews.Counts(); done < total && !force {
		next, _ := reviews.Next()
		problems = append(problems, fmt.Sprintf(
			"change %q has %d of %d reviews passed; next: %s; pass reviews or use --force",
			slug,
			done,
			total,
			next.Text,
		))
	}
	return problems
}

// Apply writes the ADR and removes the change folder.
func (p *DonePlan) Apply() (*DoneResult, error) {
	if err := fsx.WriteFile(p.adrPath, p.adr); err != nil {
		return nil, fmt.Errorf("write ADR: %w", err)
	}
	if err := os.RemoveAll(p.dir); err != nil {
		return nil, fmt.Errorf("remove %s: %w", p.dir, err)
	}
	return &DoneResult{ADRPath: p.adrPath, Removed: p.dir}, nil
}

// OrderDone sorts a batch of slugs so each change comes after the changes it
// depends on, with unrelated changes kept in argument order. It reads
// depends_on entries that name another slug in the batch; a dependency outside
// the batch does not hold a close back, because `done` counts an active change
// at done as met and a closed one leaves its ADR. A repeated slug or a cycle
// inside the batch is refused, since neither has an order.
func OrderDone(store *Store, slugs []string) ([]string, error) {
	seen := make(map[string]bool, len(slugs))
	for _, slug := range slugs {
		if seen[slug] {
			return nil, fmt.Errorf("change %q is listed twice; close it once", slug)
		}
		seen[slug] = true
	}
	deps := make(map[string][]string, len(slugs))
	for _, slug := range slugs {
		c, err := store.Get(slug)
		if err != nil {
			return nil, err
		}
		proposal, err := c.LoadProposal()
		if err != nil {
			return nil, err
		}
		for _, dep := range proposal.Meta.DependsOn {
			if seen[dep] {
				deps[slug] = append(deps[slug], dep)
			}
		}
	}

	ordered := make([]string, 0, len(slugs))
	closed := make(map[string]bool, len(slugs))
	for len(ordered) < len(slugs) {
		progressed := false
		for _, slug := range slugs {
			if closed[slug] || !readyToClose(deps[slug], closed) {
				continue
			}
			ordered = append(ordered, slug)
			closed[slug] = true
			progressed = true
			break
		}
		if !progressed {
			return nil, fmt.Errorf("dependency cycle: %s", doneCycle(slugs, deps))
		}
	}
	return ordered, nil
}

// readyToClose reports whether every dependency has closed already.
func readyToClose(deps []string, closed map[string]bool) bool {
	for _, dep := range deps {
		if !closed[dep] {
			return false
		}
	}
	return true
}

// doneCycle returns a loop through a batch's depends_on entries, such as
// "a -> b -> a".
func doneCycle(slugs []string, deps map[string][]string) string {
	const (
		visiting = 1
		visited  = 2
	)
	state := make(map[string]int, len(slugs))
	var stack []string
	found := ""

	var visit func(node string) bool
	visit = func(node string) bool {
		state[node] = visiting
		stack = append(stack, node)
		defer func() {
			state[node] = visited
			stack = stack[:len(stack)-1]
		}()
		for _, dep := range deps[node] {
			switch state[dep] {
			case visiting:
				if start := indexOf(stack, dep); start >= 0 {
					found = strings.Join(append(append([]string{}, stack[start:]...), dep), " -> ")
				}
				return true
			case visited:
				continue
			default:
				if visit(dep) {
					return true
				}
			}
		}
		return false
	}

	for _, slug := range slugs {
		if state[slug] == 0 && visit(slug) {
			break
		}
	}
	return found
}

// ADRID returns the doc id for the ADR a change produces. The prefix keeps a
// decision from colliding with a doc named after the change.
func ADRID(slug string) string {
	return "adr-" + slug
}

// summaryDocsChecked reads the `## Docs checked` body from the run summary. A
// change with no summary, or one whose run judged no docs, carries none.
func summaryDocsChecked(c *Change) (string, error) {
	content, err := os.ReadFile(c.SummaryPath())
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", nil
		}
		return "", fmt.Errorf("read run summary: %w", err)
	}
	body, ok := markdown.SectionBody(string(content), SummaryDocsHeading)
	if !ok {
		return "", nil
	}
	return body, nil
}

// renderADR copies the proposal's decision sections and any other proposal
// section, then the close-out's sections when there are any, and the summary's
// doc verdicts last, into a decision doc.
func renderADR(
	c *Change,
	proposal *Proposal,
	closeout []string,
	docsChecked string,
	provenance DoneProvenance,
) ([]byte, error) {
	sections := make([]docs.Section, 0, len(ProposalSections)+len(closeout)+1)
	for _, name := range ProposalSections {
		body, ok := markdown.SectionBody(proposal.Body, name)
		heading := name
		if !ok && name == "Goals and non-goals" {
			body, ok = markdown.SectionBody(proposal.Body, "Goals")
			heading = "Goals and non-goals"
		}
		if !ok {
			return nil, fmt.Errorf("%s is missing the %q section", c.ProposalPath(), name)
		}
		sections = append(sections, docs.Section{Heading: heading, Body: body})
	}
	// Keep a repo's own proposal sections, such as a lens, in the lasting
	// record. They follow the standard ones in document order.
	for _, name := range markdown.Sections(proposal.Body) {
		if isStandardProposalSection(name) {
			continue
		}
		body, ok := markdown.SectionBody(proposal.Body, name)
		if !ok {
			continue
		}
		sections = append(sections, docs.Section{Heading: name, Body: body})
	}
	for i, body := range closeout {
		sections = append(sections, docs.Section{Heading: CloseoutSections[i], Body: body})
	}
	if docsChecked != "" {
		sections = append(sections, docs.Section{Heading: SummaryDocsHeading, Body: docsChecked})
	}
	return docs.RenderDecision(docs.Decision{
		ID:       ADRID(c.Slug),
		Title:    markdown.Title(proposal.Body),
		Touched:  provenance.Touched,
		Related:  provenance.Related,
		Sections: sections,
	})
}

// isStandardProposalSection reports whether a level-two heading is one
// renderADR already copies from ProposalSections. "Goals" is the accepted
// alias for "Goals and non-goals".
func isStandardProposalSection(name string) bool {
	if strings.EqualFold(name, "Goals") {
		return true
	}
	for _, section := range ProposalSections {
		if strings.EqualFold(name, section) {
			return true
		}
	}
	return false
}

// requireFree fails when path already exists.
func requireFree(path, kind string) error {
	_, err := os.Stat(path)
	switch {
	case err == nil:
		return fmt.Errorf("%s %s already exists; move it or pass --force", kind, path)
	case errors.Is(err, fs.ErrNotExist):
		return nil
	default:
		return fmt.Errorf("check %s: %w", path, err)
	}
}
