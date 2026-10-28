// Package check validates changes against the flow rules: proposal structure,
// acceptance, design structure, and the design TODO grammar.
package check

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
)

// Severity ranks a finding. Only errors make `good-vibes check` fail.
type Severity string

// Findings are errors or warnings.
const (
	Error Severity = "error"
	Warn  Severity = "warn"
)

// DesignSections are the sections every design must have.
var DesignSections = []string{"Context", "Approach", "Risks", "TODO"}

// Finding is one rule violation.
type Finding struct {
	Path     string
	Rule     string
	Severity Severity
	Message  string
}

// String renders a finding for a terminal: path, rule, then message.
func (f Finding) String() string {
	return fmt.Sprintf("%s: %s: %s", f.Path, f.Rule, f.Message)
}

// All validates every active change in the store.
func All(store *change.Store, cfg config.Config) ([]Finding, error) {
	changes, err := store.List()
	if err != nil {
		return nil, err
	}
	var findings []Finding
	for _, c := range changes {
		findings = append(findings, Change(c, cfg)...)
	}
	return findings, nil
}

// Change validates one change and returns every finding, most severe first by
// file order. It does not stop at the first problem.
func Change(c *change.Change, cfg config.Config) []Finding {
	proposal, err := c.LoadProposal()
	if err != nil {
		return []Finding{{
			Path:     c.ProposalPath(),
			Rule:     "proposal",
			Severity: Error,
			Message:  err.Error(),
		}}
	}
	findings := proposalFindings(c, proposal, cfg)
	findings = append(findings, designFindings(c, proposal.Meta.Status)...)
	return findings
}

// proposalFindings checks front matter and required sections.
func proposalFindings(c *change.Change, proposal *change.Proposal, cfg config.Config) []Finding {
	path := c.ProposalPath()
	var findings []Finding
	add := func(rule, message string) {
		findings = append(findings, Finding{Path: path, Rule: rule, Severity: Error, Message: message})
	}

	if proposal.Meta.Slug != c.Slug {
		add("proposal", fmt.Sprintf("front matter slug %q does not match the folder %q", proposal.Meta.Slug, c.Slug))
	}
	if !proposal.Meta.Status.Valid() {
		add("status", fmt.Sprintf(
			"status %q is not one of %s",
			proposal.Meta.Status,
			statusList(),
		))
	}
	if !change.ValidDate(proposal.Meta.Created) {
		add("proposal", fmt.Sprintf("created %q is not a %s date", proposal.Meta.Created, change.DateLayout))
	}
	for _, section := range change.ProposalSections {
		if !change.HasSection(proposal.Body, section) {
			add("proposal", fmt.Sprintf(`missing "## %s" section`, section))
		}
	}
	if cfg.Flow.RequireAccept && proposal.Meta.Status.NeedsAcceptance() {
		for _, problem := range proposal.Meta.AcceptanceProblems() {
			add("acceptance", problem)
		}
	}
	return findings
}

// designFindings checks the design file when it exists, and requires it once a
// change reaches designed.
func designFindings(c *change.Change, status change.Status) []Finding {
	path := c.DesignPath()
	design, err := c.LoadDesign()
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			if status.RequiresDesign() {
				return []Finding{{
					Path:     path,
					Rule:     "design",
					Severity: Error,
					Message:  fmt.Sprintf("%s is missing; run `good-vibes design %s`", change.DesignFile, c.Slug),
				}}
			}
			return nil
		}
		return []Finding{{Path: path, Rule: "design", Severity: Error, Message: err.Error()}}
	}

	var findings []Finding
	add := func(rule, message string) {
		findings = append(findings, Finding{Path: path, Rule: rule, Severity: Error, Message: message})
	}
	for _, section := range DesignSections {
		if !change.HasSection(design.Body, section) {
			add("design", fmt.Sprintf(`missing "## %s" section`, section))
		}
	}
	todo, err := design.Todo()
	if err != nil {
		add("todo", err.Error())
		return findings
	}
	for _, problem := range todo.Validate() {
		add("todo", problem)
	}
	return findings
}

// statusList lists the valid statuses for error messages.
func statusList() string {
	statuses := change.AllStatuses()
	names := make([]string, 0, len(statuses))
	for _, status := range statuses {
		names = append(names, string(status))
	}
	return strings.Join(names, ", ")
}
