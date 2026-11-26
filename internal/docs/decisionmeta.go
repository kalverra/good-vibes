package docs

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// CloseDateLayout is the date format a decision doc's closed field uses.
const CloseDateLayout = "2006-01-02"

// lintDecisionFields checks the decision-only close fields: closed, tickets,
// and builds_on. A living doc may not carry any of them. Every decision doc
// must carry a valid closed date, and each builds_on id must resolve to a
// different decision doc.
func lintDecisionFields(doc *Doc, idTypes map[string][]string, add func(rule, message string)) {
	if doc.Meta.Type != "decision" {
		if strings.TrimSpace(doc.Meta.Closed) != "" {
			add("closed", "only decision docs carry a closed date")
		}
		if len(doc.Meta.Tickets) > 0 {
			add("tickets", "only decision docs carry tickets")
		}
		if len(doc.Meta.BuildsOn) > 0 {
			add("builds_on", "only decision docs carry builds_on")
		}
		return
	}
	lintClosed(doc.Meta.Closed, add)
	lintBuildsOn(doc.Meta.BuildsOn, doc.Meta.ID, idTypes, add)
}

// lintClosed requires a decision doc's closed value to be a YYYY-MM-DD date.
func lintClosed(closed string, add func(rule, message string)) {
	closed = strings.TrimSpace(closed)
	switch {
	case closed == "":
		add("closed", "missing closed date; set the date the change closed")
	case !validCloseDate(closed):
		add("closed", fmt.Sprintf("closed %q is not a YYYY-MM-DD date", closed))
	}
}

// lintBuildsOn requires every builds_on id to resolve to another decision doc.
func lintBuildsOn(buildsOn []string, id string, idTypes map[string][]string, add func(rule, message string)) {
	for _, built := range buildsOn {
		switch {
		case strings.TrimSpace(built) == "":
			add("builds_on", "builds_on holds a blank id")
		case built == id:
			add("builds_on", fmt.Sprintf("doc %q cannot build on itself", built))
		case len(idTypes[built]) == 0:
			add("builds_on", fmt.Sprintf("built-on doc %q does not exist", built))
		case !slices.Contains(idTypes[built], "decision"):
			add("builds_on", fmt.Sprintf("built-on doc %q is not a decision", built))
		}
	}
}

// validCloseDate reports whether value parses as a YYYY-MM-DD date.
func validCloseDate(value string) bool {
	_, err := time.Parse(CloseDateLayout, value)
	return err == nil
}
