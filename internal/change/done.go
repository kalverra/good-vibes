package change

import (
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/kalverra/good-vibes/internal/docs"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/markdown"
)

// DoneOptions controls how a change closes.
type DoneOptions struct {
	// ADRPath is the absolute path of the decision doc to write.
	ADRPath string
	// Force closes a change with unfinished tasks or no close-out, and replaces
	// an existing ADR.
	Force bool
}

// DoneResult reports what closing a change did.
type DoneResult struct {
	ADRPath string
	// Removed is the change folder that was deleted.
	Removed string
}

// SummaryDocsHeading is the run summary section `done` carries into the ADR.
const SummaryDocsHeading = "Docs checked"

// Done closes a change: it renders an ADR from the proposal's Why, Problem, and
// Decision sections and the close-out's sections, writes the ADR, and deletes
// the change folder. The ADR is the only record the change leaves. Everything
// that can fail is checked before the first write.
func (s *Store) Done(slug string, opts DoneOptions) (*DoneResult, error) {
	c, err := s.Get(slug)
	if err != nil {
		return nil, err
	}
	proposal, err := c.LoadProposal()
	if err != nil {
		return nil, err
	}
	if proposal.Meta.Status == StatusRejected {
		return nil, fmt.Errorf("change %q is rejected; leave it or delete it by hand", slug)
	}
	design, err := c.LoadDesign()
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("change %q has no %s; run `good-vibes design %s` first", slug, DesignFile, slug)
		}
		return nil, err
	}
	todo, err := design.Todo()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", design.Path, err)
	}
	if done, total := todo.Counts(); done < total && !opts.Force {
		_, next, _ := todo.Next()
		return nil, fmt.Errorf(
			"change %q has %d of %d tasks done; next: %s; finish it or pass --force",
			slug,
			done,
			total,
			next.Text,
		)
	}
	reviews := design.Reviews()
	if done, total := reviews.Counts(); done < total && !opts.Force {
		next, _ := reviews.Next()
		return nil, fmt.Errorf(
			"change %q has %d of %d reviews passed; next: %s; pass reviews or use --force",
			slug,
			done,
			total,
			next.Text,
		)
	}

	closeout, err := closeoutSections(c, opts.Force)
	if err != nil {
		return nil, err
	}
	checked, err := summaryDocsChecked(c)
	if err != nil {
		return nil, err
	}

	if !opts.Force {
		if err := requireFree(opts.ADRPath, "ADR"); err != nil {
			return nil, err
		}
	}
	adr, err := renderADR(c, proposal, closeout, checked)
	if err != nil {
		return nil, err
	}

	if err := fsx.WriteFile(opts.ADRPath, adr); err != nil {
		return nil, fmt.Errorf("write ADR: %w", err)
	}
	if err := os.RemoveAll(c.Dir); err != nil {
		return nil, fmt.Errorf("remove %s: %w", c.Dir, err)
	}
	return &DoneResult{ADRPath: opts.ADRPath, Removed: c.Dir}, nil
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

// renderADR copies the proposal's decision sections, then the close-out's
// sections when there are any, and the summary's doc verdicts last, into a
// decision doc.
func renderADR(c *Change, proposal *Proposal, closeout []string, docsChecked string) ([]byte, error) {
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
	for i, body := range closeout {
		sections = append(sections, docs.Section{Heading: CloseoutSections[i], Body: body})
	}
	if docsChecked != "" {
		sections = append(sections, docs.Section{Heading: SummaryDocsHeading, Body: docsChecked})
	}
	return docs.RenderDecision(docs.Decision{
		ID:       ADRID(c.Slug),
		Title:    markdown.Title(proposal.Body),
		Sections: sections,
	})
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
