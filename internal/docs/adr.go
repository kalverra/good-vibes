package docs

import (
	"fmt"
	"path"
	"slices"
	"strings"
	"time"
)

// DecisionType is the doc type an ADR carries.
const DecisionType = "decision"

// ErrNoDecisionType reports that the project configures no decision doc type.
// The CLI's done command and the close plan return it, so the sentence naming the
// missing config section lives once.
var ErrNoDecisionType = fmt.Errorf(
	"no %q doc type is configured; add [docs.types.%s] to good-vibes.toml",
	DecisionType, DecisionType,
)

// DateLayout is the date format a closed or created date uses.
const DateLayout = "2006-01-02"

// IsADR reports whether doc is an ADR: it has front matter and its type is
// DecisionType.
func IsADR(doc *Doc) bool {
	return doc != nil && !doc.NoFrontMatter && doc.Meta.Type == DecisionType
}

// ADRs returns the scan's ADRs in scan order.
func (s Scan) ADRs() []*Doc {
	adrs := make([]*Doc, 0)
	for _, doc := range s.Docs {
		if IsADR(doc) {
			adrs = append(adrs, doc)
		}
	}
	return adrs
}

// ParseDate parses a YYYY-MM-DD date after trimming surrounding space.
func ParseDate(value string) (time.Time, error) {
	value = strings.TrimSpace(value)
	date, err := time.Parse(DateLayout, value)
	if err != nil {
		return time.Time{}, fmt.Errorf("%q is not a YYYY-MM-DD date", value)
	}
	return date, nil
}

// ValidDate reports whether value parses as a YYYY-MM-DD date.
func ValidDate(value string) bool {
	_, err := ParseDate(value)
	return err == nil
}

// AreaProblem returns the one sentence every area site shows for area among
// declared. It returns "" when area is declared or when the project declares no
// areas, which turns the rule off.
func AreaProblem(area string, declared []string) string {
	if len(declared) == 0 {
		return ""
	}
	area = strings.TrimSpace(area)
	if area == "" {
		return "no area; set one of " + strings.Join(declared, ", ")
	}
	if !slices.Contains(declared, area) {
		return fmt.Sprintf("area %q is not declared; set one of %s", area, strings.Join(declared, ", "))
	}
	return ""
}

// TicketMatches reports whether tickets holds key, with or without the
// <system>: prefix.
func TicketMatches(tickets []string, key string) bool {
	key = strings.TrimSpace(key)
	if key == "" {
		return false
	}
	for _, ticket := range tickets {
		ticket = strings.TrimSpace(ticket)
		if ticket == key || strings.HasSuffix(ticket, ":"+key) {
			return true
		}
	}
	return false
}

// ListFilter selects docs for the docs list command. An empty field matches any
// value, and a zero Since matches every doc.
type ListFilter struct {
	Type   string
	Tag    string
	Area   string
	Ticket string
	Since  time.Time
}

// Match reports whether doc passes every set field. A doc with no front matter
// never matches, and a malformed closed date is dropped under Since.
func (f ListFilter) Match(doc *Doc) bool {
	if doc == nil || doc.NoFrontMatter {
		return false
	}
	if f.Type != "" && doc.Meta.Type != f.Type {
		return false
	}
	if f.Tag != "" && !slices.Contains(doc.Meta.Tags, f.Tag) {
		return false
	}
	if f.Area != "" && strings.TrimSpace(doc.Meta.Area) != f.Area {
		return false
	}
	if !f.Since.IsZero() {
		closed, err := ParseDate(doc.Meta.Closed)
		if err != nil || closed.Before(f.Since) {
			return false
		}
	}
	if f.Ticket != "" && !TicketMatches(doc.Meta.Tickets, f.Ticket) {
		return false
	}
	return true
}

// List returns the docs that match filter, in scan order.
func (s Scan) List(filter ListFilter) []*Doc {
	listed := make([]*Doc, 0, len(s.Docs))
	for _, doc := range s.Docs {
		if filter.Match(doc) {
			listed = append(listed, doc)
		}
	}
	return listed
}

// FirstAdded returns the author date of the commit that first added rel, and
// ok == false when no commit adds it. The function is the seam a caller fills
// from git so docs never imports gitx.
type FirstAdded func(rel string) (time.Time, bool, error)

// DatePlan holds the closed dates a docs dates run would write and the ADRs it
// could not date.
type DatePlan struct {
	Dates   []CloseDate
	Skipped []string
}

// PlanDates dates every ADR with no closed field from first, in scan order. An
// ADR that already carries a date is left out, and one first cannot date is
// recorded as skipped.
func (s Scan) PlanDates(first FirstAdded) (DatePlan, error) {
	missing := s.MissingClosed()
	plan := DatePlan{
		Dates:   make([]CloseDate, 0, len(missing)),
		Skipped: make([]string, 0),
	}
	for _, doc := range missing {
		added, ok, err := first(doc.Rel)
		if err != nil {
			return DatePlan{}, fmt.Errorf("%s: %w", doc.Rel, err)
		}
		if !ok {
			plan.Skipped = append(plan.Skipped, doc.Rel)
			continue
		}
		plan.Dates = append(plan.Dates, CloseDate{
			Rel:  doc.Rel,
			ID:   doc.Meta.ID,
			Date: added.Format(DateLayout),
		})
	}
	return plan, nil
}

// HistorySlugs returns the ADR slugs that git history relates to the current
// lookup paths, given the slugs the scan already knows. The function is the
// seam a caller fills from git so docs never imports gitx.
type HistorySlugs func(known []string) ([]string, error)

// AddHistoryMatches merges the ADRs that slugs names into result, labeled as a
// git history match, and sorts the decision matches. A slug resolves by file
// stem first, then by the ADR's adr-<slug> id, so a moved or renamed ADR still
// matches. A match already in result is not repeated, and a slug with no ADR is
// ignored.
func (s Scan) AddHistoryMatches(result *LookupResult, slugs HistorySlugs) error {
	adrs := s.ADRs()
	byStem := make(map[string]*Doc, len(adrs))
	byID := make(map[string]*Doc, len(adrs))
	known := make([]string, 0, 2*len(adrs))
	for _, doc := range adrs {
		stem := strings.TrimSuffix(path.Base(doc.Rel), ".md")
		if stem != "" {
			byStem[stem] = doc
			known = append(known, stem)
		}
		if idSlug, ok := adrSlug(doc.Meta.ID); ok && idSlug != stem {
			byID["adr-"+idSlug] = doc
			known = append(known, idSlug)
		}
	}
	found, err := slugs(known)
	if err != nil {
		return err
	}
	already := make(map[string]bool, len(result.Decisions))
	for _, match := range result.Decisions {
		already[match.Doc.Rel] = true
	}
	for _, slug := range found {
		doc, ok := byStem[slug]
		if !ok {
			doc, ok = byID["adr-"+slug]
		}
		if !ok || already[doc.Rel] {
			continue
		}
		result.Decisions = append(result.Decisions, LookupMatch{
			Doc:   doc,
			Match: "git history",
		})
		already[doc.Rel] = true
	}
	SortDecisions(result.Decisions)
	return nil
}

// adrSlug returns the slug an adr-<slug> id carries.
func adrSlug(id string) (string, bool) {
	slug, ok := strings.CutPrefix(strings.TrimSpace(id), "adr-")
	return slug, ok && slug != ""
}
