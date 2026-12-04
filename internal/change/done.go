package change

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/kalverra/good-vibes/internal/docs"
	"github.com/kalverra/good-vibes/internal/docshape"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/markdown"
)

// DoneProvenance carries historical code paths and living doc IDs into the
// rendered ADR. The CLI gathers it from git/run state and the docs tree, which
// this package cannot import.
type DoneProvenance struct {
	Touched  []string
	Related  []string
	BuildsOn []string
}

// Check names tag every problem PlanDone reports. The closing package owns the
// order the checks run in and builds the skip set from --force.
const (
	CheckDesign          = "design"
	CheckRejected        = "rejected"
	CheckUnfinishedTasks = "unfinished-tasks"
	CheckOpenReviews     = "open-reviews"
	CheckCloseout        = "close-out"
	CheckExistingADR     = "existing-ADR"
	CheckArea            = "area"
)

// DoneOptions controls how a change closes.
type DoneOptions struct {
	// ADRPath is the absolute path of the decision doc to write.
	ADRPath string
	// Skips names the checks this close does not run. The closing package builds
	// it from --force; a nil or empty set runs every check.
	Skips map[string]bool
	// Provenance records the directories touched, living docs related to the
	// change, and ADR ids it builds on.
	Provenance DoneProvenance
	// Areas names the declared docs areas. An empty list turns the area check
	// off, so a project that declares none closes as it did before.
	Areas []string
	// Now reads the clock. Its UTC date becomes the ADR's closed field. Nil
	// uses time.Now, so a test can pin the date.
	Now func() time.Time
}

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
	add := func(check, message string) {
		problems = append(problems, check+": "+message)
	}
	if !opts.Skips[CheckRejected] && proposal.Meta.Status == StatusRejected {
		add(CheckRejected, fmt.Sprintf("change %q is rejected; leave it or delete it by hand", slug))
	}
	if !opts.Skips[CheckArea] {
		if problem := docs.AreaProblem(proposal.Meta.Area, opts.Areas); problem != "" {
			add(CheckArea, problem+"; --force skips this check")
		}
	}

	design, err := c.LoadDesign()
	switch {
	case err == nil:
		problems = append(problems, designProblems(slug, design, opts.Skips)...)
	case errors.Is(err, fs.ErrNotExist):
		add(CheckDesign, fmt.Sprintf("change %q has no %s; run `good-vibes design %s` first", slug, DesignFile, slug))
	default:
		return nil, err
	}

	var closeout []string
	sections, err := closeoutSections(c, opts.Skips[CheckCloseout])
	if err != nil {
		add(CheckCloseout, err.Error())
	} else {
		closeout = sections
	}
	checked, err := docsChecked(c)
	if err != nil {
		return nil, err
	}
	if !opts.Skips[CheckExistingADR] {
		if err := requireFree(opts.ADRPath, "ADR"); err != nil {
			add(CheckExistingADR, err.Error())
		}
	}
	if len(problems) > 0 {
		return nil, errors.New(strings.Join(problems, "; "))
	}

	now := time.Now
	if opts.Now != nil {
		now = opts.Now
	}
	adr, err := renderADR(c, proposal, closeout, checked, opts.Provenance, now())
	if err != nil {
		return nil, err
	}
	return &DonePlan{slug: slug, adrPath: opts.ADRPath, dir: c.Dir, adr: adr}, nil
}

// designProblems reports every unfinished task and review in a design. Each
// problem is tagged with the check that owns it.
func designProblems(slug string, design *Design, skips map[string]bool) []string {
	todo, err := design.Todo()
	if err != nil {
		return []string{fmt.Sprintf("%s: %s: %s", CheckDesign, design.Path, err)}
	}
	var problems []string
	if done, total := todo.Counts(); done < total && !skips[CheckUnfinishedTasks] {
		_, next, _ := todo.Next()
		problems = append(problems, fmt.Sprintf(
			"%s: change %q has %d of %d tasks done; next: %s; finish it or pass --force",
			CheckUnfinishedTasks,
			slug,
			done,
			total,
			next.Text,
		))
	}
	reviews := design.Reviews()
	if done, total := reviews.Counts(); done < total && !skips[CheckOpenReviews] {
		next, _ := reviews.Next()
		problems = append(problems, fmt.Sprintf(
			"%s: change %q has %d of %d reviews passed; next: %s; pass reviews or use --force",
			CheckOpenReviews,
			slug,
			done,
			total,
			next.Text,
		))
	}
	return problems
}

// WriteADR writes the rendered decision doc and nothing else.
func (p *DonePlan) WriteADR() error {
	if err := fsx.WriteFile(p.adrPath, p.adr); err != nil {
		return fmt.Errorf("write ADR: %w", err)
	}
	return nil
}

// RemoveChange deletes the change folder.
func (p *DonePlan) RemoveChange() error {
	if err := os.RemoveAll(p.dir); err != nil {
		return fmt.Errorf("remove %s: %w", p.dir, err)
	}
	return nil
}

// Apply writes the ADR and removes the change folder.
func (p *DonePlan) Apply() (*DoneResult, error) {
	if err := p.WriteADR(); err != nil {
		return nil, err
	}
	if err := p.RemoveChange(); err != nil {
		return nil, err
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
	body, ok := markdown.SectionBody(string(content), docshape.SummaryDocsChecked)
	if !ok {
		return "", nil
	}
	return body, nil
}

// docsChecked returns the run's `## Docs checked` body, preferring the summary
// and falling back to the close-out. A run change records its doc verdicts in
// the summary; a session change records them in the close-out. Both the ADR's
// Docs checked section and its related list read this one source.
func docsChecked(c *Change) (string, error) {
	if c == nil {
		return "", nil
	}
	checked, err := summaryDocsChecked(c)
	if err != nil || checked != "" {
		return checked, err
	}
	return closeoutDocsChecked(c)
}

// closeoutDocsChecked reads the optional `## Docs checked` section from the
// close-out. A session change records its doc verdicts there, and a run change
// records them in the summary instead.
func closeoutDocsChecked(c *Change) (string, error) {
	closeout, err := c.LoadCloseout()
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", nil
		}
		return "", fmt.Errorf("read close-out: %w", err)
	}
	body, ok := markdown.SectionBody(closeout.Body, docshape.SummaryDocsChecked)
	if !ok {
		return "", nil
	}
	return body, nil
}

// renderADR copies the proposal's decision sections and any other proposal
// section, then the close-out's sections when there are any, and the doc
// verdicts last, into a decision doc.
func renderADR(
	c *Change,
	proposal *Proposal,
	closeout []string,
	docsChecked string,
	provenance DoneProvenance,
	closed time.Time,
) ([]byte, error) {
	sections := make([]docs.Section, 0, len(docshape.ProposalSections())+len(closeout)+1)
	for _, name := range docshape.ProposalSections() {
		var body string
		var ok bool
		for _, heading := range docshape.Headings(name) {
			if body, ok = markdown.SectionBody(proposal.Body, heading); ok {
				break
			}
		}
		if !ok {
			return nil, fmt.Errorf("%s is missing the %q section", c.ProposalPath(), name)
		}
		sections = append(sections, docs.Section{Heading: name, Body: docshape.StripHints(body)})
	}
	// Keep a repo's own proposal sections, such as a lens, in the lasting
	// record. They follow the standard ones in document order. A section whose
	// heading a later step writes is held back and merged there, so the ADR
	// never carries one heading twice.
	closeoutHeadings := docshape.CloseoutSections()
	later := laterHeadings(closeoutHeadings, len(closeout), docsChecked != "")
	held := make(map[string]string, len(later))
	for _, name := range markdown.Sections(proposal.Body) {
		if docshape.IsStandardProposal(name) {
			continue
		}
		body, ok := markdown.SectionBody(proposal.Body, name)
		if !ok {
			continue
		}
		key := strings.ToLower(name)
		if later[key] {
			if _, dup := held[key]; dup {
				return nil, duplicateHeadingError(c, name)
			}
			held[key] = docshape.StripHints(body)
			continue
		}
		sections = append(sections, docs.Section{Heading: name, Body: docshape.StripHints(body)})
	}
	for i, body := range closeout {
		heading := closeoutHeadings[i]
		body = mergeHeld(held[strings.ToLower(heading)], body)
		sections = append(sections, docs.Section{Heading: heading, Body: body})
	}
	if docsChecked != "" {
		body := mergeHeld(held[strings.ToLower(docshape.SummaryDocsChecked)], docsChecked)
		sections = append(sections, docs.Section{Heading: docshape.SummaryDocsChecked, Body: body})
	}
	if dup := duplicateHeading(sections); dup != "" {
		return nil, duplicateHeadingError(c, dup)
	}
	return docs.RenderDecision(docs.Decision{
		ID:       ADRID(c.Slug),
		Title:    markdown.Title(proposal.Body),
		Summary:  strings.TrimSpace(proposal.Meta.Summary),
		Area:     strings.TrimSpace(proposal.Meta.Area),
		Touched:  provenance.Touched,
		Related:  provenance.Related,
		Replaces: adrIDs(proposal.Meta.Replaces),
		Closed:   closed.UTC().Format(docs.DateLayout),
		Tickets:  proposal.Meta.Tickets,
		BuildsOn: provenance.BuildsOn,
		Breaking: strings.TrimSpace(proposal.Meta.Breaking),
		Sections: sections,
	})
}

// laterHeadings returns the headings the close-out and the summary will write,
// by lowercase text, so a proposal section with the same heading can be held
// back and merged instead of repeated.
func laterHeadings(closeoutHeadings []string, supplied int, docsChecked bool) map[string]bool {
	later := make(map[string]bool, supplied+1)
	for _, heading := range closeoutHeadings[:supplied] {
		later[strings.ToLower(heading)] = true
	}
	if docsChecked {
		later[strings.ToLower(docshape.SummaryDocsChecked)] = true
	}
	return later
}

// mergeHeld joins a held proposal section to the section that takes its place.
// The proposal text comes first; an empty held body leaves the section alone.
// Two lists join directly, because a blank line between list items is MD076.
func mergeHeld(held, body string) string {
	held = strings.TrimSpace(held)
	if held == "" {
		return body
	}
	end := strings.TrimSpace(body)
	if end == "" {
		return held
	}
	separator := "\n\n"
	if endsWithListItem(held) && startsWithListItem(end) {
		separator = "\n"
	}
	return held + separator + end
}

// endsWithListItem reports whether text ends in a list item. A wrapped bullet
// ends in an indented continuation line, so the search skips indented lines up
// to the unindented line that starts the item.
func endsWithListItem(text string) bool {
	lines := strings.Split(text, "\n")
	for _, line := range slices.Backward(lines) {
		if strings.TrimSpace(line) == "" {
			continue
		}
		if strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
			continue
		}
		return isListLine(strings.TrimSpace(line))
	}
	return false
}

// startsWithListItem reports whether the first non-empty line of text is a
// list item.
func startsWithListItem(text string) bool {
	for line := range strings.SplitSeq(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		return isListLine(line)
	}
	return false
}

// duplicateHeading returns the first heading that appears twice in sections,
// ignoring case, or an empty string when every heading is unique.
func duplicateHeading(sections []docs.Section) string {
	seen := make(map[string]bool, len(sections))
	for _, section := range sections {
		key := strings.ToLower(section.Heading)
		if seen[key] {
			return section.Heading
		}
		seen[key] = true
	}
	return ""
}

// duplicateHeadingError names the repeated heading and the proposal that
// supplies it.
func duplicateHeadingError(c *Change, heading string) error {
	return fmt.Errorf("%s: the ADR would have two %q sections; rename one", c.ProposalPath(), heading)
}

// adrIDs converts replaces slugs into the doc ids an ADR carries.
func adrIDs(slugs []string) []string {
	ids := make([]string, 0, len(slugs))
	for _, slug := range slugs {
		slug = strings.TrimSpace(slug)
		if slug == "" {
			continue
		}
		ids = append(ids, ADRID(slug))
	}
	return ids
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
