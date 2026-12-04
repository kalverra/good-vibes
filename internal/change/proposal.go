package change

import (
	"bytes"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/kalverra/good-vibes/internal/frontmatter"
	"github.com/kalverra/good-vibes/internal/fsx"
)

// Proposal is a parsed proposal.md.
type Proposal struct {
	Path string
	Meta Meta
	Body string
}

// Meta is proposal front matter. The flow commands write the audit fields.
type Meta struct {
	Slug       string   `yaml:"slug"`
	Status     Status   `yaml:"status"`
	Created    string   `yaml:"created"`
	Summary    string   `yaml:"summary,omitempty"`
	AcceptedBy []string `yaml:"accepted_by,omitempty"`
	AcceptedAt string   `yaml:"accepted_at,omitempty"`
	AcceptedIn string   `yaml:"accepted_in,omitempty"`
	DependsOn  []string `yaml:"depends_on,omitempty"`
	Tickets    []string `yaml:"tickets,omitempty"`
	// Area is the declared docs area the resulting ADR belongs to.
	Area string `yaml:"area,omitempty"`
	// Replaces names the closed changes whose ADRs this change supersedes.
	Replaces []string `yaml:"replaces,omitempty"`
	// Breaking names the user-visible break and what to do about it. A set
	// value marks the change breaking.
	Breaking string `yaml:"breaking,omitempty"`
	// Amends names the high-level docs this change is allowed to edit, such as
	// architecture or glossary. check reads it to guard those docs.
	Amends     []string `yaml:"amends,omitempty"`
	Complexity Level    `yaml:"complexity,omitempty"`
	Risk       Level    `yaml:"risk,omitempty"`
}

// LoadProposal reads the proposal for this change.
func (c *Change) LoadProposal() (*Proposal, error) {
	return LoadProposal(c.ProposalPath())
}

// LoadProposal reads and parses a proposal file. Front matter keys are strict,
// so a typo fails loudly instead of being ignored.
func LoadProposal(path string) (*Proposal, error) {
	content, err := os.ReadFile(path) //nolint:gosec // path comes from the change folder, not untrusted input
	if err != nil {
		return nil, fmt.Errorf("read proposal: %w", err)
	}
	return parseProposal(content, path)
}

// ReadProposalMeta reads only a proposal's front matter from src. A missing
// proposal returns an empty Meta and no error, so a closed change whose change
// folder is gone still renders. A proposal that is present but malformed is an
// error, matching LoadProposal.
func ReadProposalMeta(src FileSource, rel string) (Meta, error) {
	if rel == "" {
		return Meta{}, nil
	}
	content, ok, err := src.ReadFile(rel)
	if err != nil {
		return Meta{}, fmt.Errorf("read proposal %s: %w", rel, err)
	}
	if !ok {
		return Meta{}, nil
	}
	proposal, err := parseProposal(content, rel)
	if err != nil {
		return Meta{}, err
	}
	return proposal.Meta, nil
}

// parseProposal parses proposal bytes. Front matter keys are strict.
func parseProposal(content []byte, name string) (*Proposal, error) {
	header, body, ok := frontmatter.Split(content)
	if !ok {
		return nil, fmt.Errorf("%s has no YAML front matter", name)
	}
	var meta Meta
	decoder := yaml.NewDecoder(bytes.NewReader(header))
	decoder.KnownFields(true)
	if err := decoder.Decode(&meta); err != nil {
		return nil, fmt.Errorf("%s: parse front matter: %w", name, err)
	}
	meta.Complexity, _ = ParseLevel(string(meta.Complexity))
	meta.Risk, _ = ParseLevel(string(meta.Risk))
	return &Proposal{Path: name, Meta: meta, Body: string(body)}, nil
}

// Save writes the proposal back, replacing front matter and keeping the body.
func (p *Proposal) Save() error {
	header, err := yaml.Marshal(p.Meta)
	if err != nil {
		return fmt.Errorf("encode front matter: %w", err)
	}
	if err := fsx.WriteFile(p.Path, frontmatter.Join(header, []byte(p.Body))); err != nil {
		return fmt.Errorf("write %s: %w", p.Path, err)
	}
	return nil
}

// Accept records acceptance: who accepted, when, and where the review lives
// when a link is given. Re-accepting an accepted change updates the audit
// fields.
func (p *Proposal) Accept(by []string, in string, at time.Time) error {
	people, err := normalizePeople(by)
	if err != nil {
		return err
	}
	in = strings.TrimSpace(in)
	if in != "" {
		if err := validateAcceptanceURL(in); err != nil {
			return err
		}
	}
	if p.Meta.Status != StatusProposed && p.Meta.Status != StatusAccepted {
		return fmt.Errorf(
			"cannot accept a change with status %q: only proposed or accepted changes can be accepted",
			p.Meta.Status,
		)
	}
	p.Meta.Status = StatusAccepted
	p.Meta.AcceptedBy = people
	p.Meta.AcceptedAt = at.UTC().Format(time.RFC3339)
	p.Meta.AcceptedIn = in
	return p.Save()
}

// normalizePeople trims names, drops blanks, and removes duplicates.
func normalizePeople(by []string) ([]string, error) {
	seen := make(map[string]bool, len(by))
	people := make([]string, 0, len(by))
	for _, name := range by {
		name = strings.TrimSpace(name)
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		people = append(people, name)
	}
	if len(people) == 0 {
		return nil, errors.New("at least one --by name is required")
	}
	return people, nil
}

// validateAcceptanceURL requires an absolute http(s) URL to a PR or review doc.
func validateAcceptanceURL(in string) error {
	parsed, err := url.Parse(strings.TrimSpace(in))
	if err != nil {
		return fmt.Errorf("parse --in URL: %w", err)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return fmt.Errorf("--in must be an http(s) URL to a pull request or review doc, got %q", in)
	}
	if parsed.Host == "" {
		return fmt.Errorf("--in must include a host, got %q", in)
	}
	return nil
}

// AcceptanceProblems reports missing or malformed audit fields. The link is
// optional, so only a non-empty value is checked. It is empty for a proposal
// that has not been accepted yet.
func (m Meta) AcceptanceProblems() []string {
	var problems []string
	if len(m.AcceptedBy) == 0 {
		problems = append(problems, "accepted_by is empty")
	}
	if m.AcceptedAt == "" {
		problems = append(problems, "accepted_at is empty")
	} else if _, err := time.Parse(time.RFC3339, m.AcceptedAt); err != nil {
		problems = append(problems, "accepted_at is not an RFC 3339 time")
	}
	if m.AcceptedIn != "" {
		if err := validateAcceptanceURL(m.AcceptedIn); err != nil {
			problems = append(problems, "accepted_in is not a PR or doc URL")
		}
	}
	return problems
}

// AmendedDocs returns the high-level docs this change may edit, or nil when it
// unlocks none. An edit unlocks a doc only when the change is accepted with
// clean audit fields: the guard exists to require a person, so a proposed
// change never unlocks a doc even when flow.require_accept is off.
func (m Meta) AmendedDocs() []string {
	if !m.Status.NeedsAcceptance() || len(m.AcceptanceProblems()) > 0 {
		return nil
	}
	return m.Amends
}
