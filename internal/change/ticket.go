package change

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// TicketRef links a change to a ticket in an external system. The front matter
// stores it as "<system>:<key>", such as "jira:PLAT-123". The system names a
// [tickets.<system>] config table and the key is passed to its fetcher.
type TicketRef struct {
	System string
	Key    string
}

// A system is a lowercase config name. A key starts with a letter or digit and
// uses the characters ticket systems put in keys; the set stays clear of
// whitespace, quotes, brackets, and commas so the front matter flow list and a
// URL template stay valid.
var (
	ticketSystemPattern = regexp.MustCompile(`^[a-z][a-z0-9_-]*$`)
	ticketKeyPattern    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/+#-]*$`)
)

// ParseTicketRef reads a "<system>:<key>" reference. It trims surrounding
// space and keeps the key's case, so a Jira key like PLAT-123 survives.
func ParseTicketRef(s string) (TicketRef, error) {
	ref := strings.TrimSpace(s)
	if ref == "" {
		return TicketRef{}, errors.New("ticket reference is empty")
	}
	system, key, found := strings.Cut(ref, ":")
	if !found || system == "" || key == "" {
		return TicketRef{}, fmt.Errorf(
			"ticket reference %q must be <system>:<key>, such as jira:PLAT-123",
			ref,
		)
	}
	if !ticketSystemPattern.MatchString(system) {
		return TicketRef{}, fmt.Errorf(
			"ticket reference %q has an invalid system %q: use lowercase letters, digits, hyphens, and underscores",
			ref,
			system,
		)
	}
	if !ticketKeyPattern.MatchString(key) {
		return TicketRef{}, fmt.Errorf(
			"ticket reference %q has an invalid key %q: use letters, digits, and - _ . : / + #, starting with a letter or digit",
			ref,
			key,
		)
	}
	return TicketRef{System: system, Key: key}, nil
}

// String returns the reference in front matter form.
func (r TicketRef) String() string {
	return r.System + ":" + r.Key
}

// NormalizeTickets trims each reference, validates it, drops blanks and
// duplicates, and keeps the list order. The result is what `tickets:` holds.
func NormalizeTickets(values []string) ([]string, error) {
	seen := make(map[string]bool, len(values))
	tickets := make([]string, 0, len(values))
	for _, value := range values {
		if strings.TrimSpace(value) == "" {
			continue
		}
		ref, err := ParseTicketRef(value)
		if err != nil {
			return nil, err
		}
		canonical := ref.String()
		if seen[canonical] {
			continue
		}
		seen[canonical] = true
		tickets = append(tickets, canonical)
	}
	return tickets, nil
}

// AddTickets appends references to a ticket list. It validates and
// de-duplicates the whole list, so the saved front matter stays canonical, and
// keeps the existing order with new references last.
func AddTickets(tickets, add []string) ([]string, error) {
	base, err := NormalizeTickets(tickets)
	if err != nil {
		return nil, fmt.Errorf("existing tickets: %w", err)
	}
	extra, err := NormalizeTickets(add)
	if err != nil {
		return nil, err
	}
	linked := make(map[string]bool, len(base))
	for _, ref := range base {
		linked[ref] = true
	}
	for _, ref := range extra {
		if linked[ref] {
			continue
		}
		linked[ref] = true
		base = append(base, ref)
	}
	return base, nil
}

// RemoveTickets drops references from a ticket list. It validates and
// de-duplicates the whole list, and fails when a reference to remove is not
// linked, so a typo does not pass silently.
func RemoveTickets(tickets, remove []string) ([]string, error) {
	base, err := NormalizeTickets(tickets)
	if err != nil {
		return nil, fmt.Errorf("existing tickets: %w", err)
	}
	drop, err := NormalizeTickets(remove)
	if err != nil {
		return nil, err
	}
	unlinked := make(map[string]bool, len(drop))
	for _, ref := range drop {
		unlinked[ref] = true
	}
	for _, ref := range drop {
		if !slices.Contains(base, ref) {
			return nil, fmt.Errorf("ticket %s is not linked", ref)
		}
	}
	kept := make([]string, 0, len(base))
	for _, ref := range base {
		if !unlinked[ref] {
			kept = append(kept, ref)
		}
	}
	return kept, nil
}

// TicketProblems reports malformed tickets entries. The link is optional, so an
// empty list has no problems.
func (m Meta) TicketProblems() []string {
	var problems []string
	for _, entry := range m.Tickets {
		if _, err := ParseTicketRef(entry); err != nil {
			problems = append(problems, err.Error())
		}
	}
	return problems
}
