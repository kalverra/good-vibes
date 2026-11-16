package change

import (
	"fmt"
	"strings"

	"github.com/kalverra/good-vibes/internal/markdown"
)

// FinalReviewScope is the scope prefix for final gate review checkboxes.
const FinalReviewScope = "Final review"

// PhaseReviewScope returns the scope prefix for a phase review checkbox.
func PhaseReviewScope(phase int) string {
	return fmt.Sprintf("Phase %d review", phase)
}

// ReviewItemText formats a review checkbox label for a scope and reviewer.
func ReviewItemText(scope, reviewer string) string {
	return fmt.Sprintf("%s: %s", scope, reviewer)
}

// Reviews is the parsed review checklist from a design's `## Reviews` section.
type Reviews struct {
	Items    []ReviewItem
	Present  bool
	problems []string
}

// ReviewItem is one checkbox line under `## Reviews`.
type ReviewItem struct {
	Text string
	Line int
	Done bool
}

// ParseReviews reads the optional `## Reviews` section of a design body.
// When `## Reviews` is absent, it returns an empty Reviews with Present=false.
func ParseReviews(body string) (*Reviews, error) {
	reviews := &Reviews{}
	inReviews := false
	inFence := false
	for i, raw := range strings.Split(body, "\n") {
		line := strings.TrimRight(raw, "\r")
		trimmed := strings.TrimSpace(line)
		if markdown.IsFence(trimmed) {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		if level, text, ok := markdown.ParseHeading(line); ok {
			switch {
			case level == 2 && strings.EqualFold(text, "Reviews"):
				reviews.Present = true
				inReviews = true
			case level <= 2:
				inReviews = false
			case inReviews:
				reviews.problems = append(
					reviews.problems,
					fmt.Sprintf("reviews line %d: unexpected heading %q", i+1, trimmed),
				)
			}
			continue
		}
		if !inReviews || trimmed == "" {
			continue
		}
		text, done, ok := parseTask(trimmed)
		if !ok {
			reviews.problems = append(
				reviews.problems,
				fmt.Sprintf("reviews line %d: expected checkbox item, got %q", i+1, trimmed),
			)
			continue
		}
		reviews.Items = append(reviews.Items, ReviewItem{
			Text: text,
			Line: i + 1,
			Done: done,
		})
	}
	return reviews, nil
}

// Counts returns passed and total review items.
func (r *Reviews) Counts() (done, total int) {
	if r == nil {
		return 0, 0
	}
	total = len(r.Items)
	for _, item := range r.Items {
		if item.Done {
			done++
		}
	}
	return done, total
}

// Next returns the first open review item in document order.
func (r *Reviews) Next() (ReviewItem, bool) {
	if r == nil {
		return ReviewItem{}, false
	}
	for _, item := range r.Items {
		if !item.Done {
			return item, true
		}
	}
	return ReviewItem{}, false
}

// Validate reports syntax problems inside `## Reviews`. When `## Reviews` is
// absent, Validate returns nil.
func (r *Reviews) Validate() []string {
	if r == nil || !r.Present || len(r.problems) == 0 {
		return nil
	}
	out := make([]string, len(r.problems))
	copy(out, r.problems)
	return out
}

// SyncReviews updates `## Reviews` so the items for scope match reviewers in
// order. Existing `[x]` state is preserved for reviewers that remain in scope,
// new reviewers start as `[ ]`, and stale reviewers in scope are removed. Items
// from other scopes are preserved untouched. If `## Reviews` becomes empty, the
// section is removed.
func SyncReviews(body, scope string, reviewers []string) (string, error) {
	unique := dedupeReviewers(reviewers)
	reviews, err := ParseReviews(body)
	if err != nil {
		return body, err
	}
	if !reviews.Present && len(unique) == 0 {
		return body, nil
	}

	existingDone := make(map[string]bool)
	for _, item := range reviews.Items {
		if itemInScope(item.Text, scope) && item.Done {
			existingDone[NormalizeTaskText(item.Text)] = true
		}
	}

	desired := make([]string, 0, len(unique))
	for _, reviewer := range unique {
		text := ReviewItemText(scope, reviewer)
		box := "[ ]"
		if existingDone[NormalizeTaskText(text)] {
			box = "[x]"
		}
		desired = append(desired, fmt.Sprintf("- %s %s", box, text))
	}

	var lines []string
	inserted := false
	for _, item := range reviews.Items {
		if itemInScope(item.Text, scope) {
			if !inserted {
				lines = append(lines, desired...)
				inserted = true
			}
			continue
		}
		box := "[ ]"
		if item.Done {
			box = "[x]"
		}
		lines = append(lines, fmt.Sprintf("- %s %s", box, item.Text))
	}
	if !inserted {
		lines = append(lines, desired...)
	}

	if len(lines) == 0 {
		dropped, _ := markdown.DropSection(body, "Reviews")
		return dropped, nil
	}
	section := "## Reviews\n\n" + strings.Join(lines, "\n")
	if !reviews.Present {
		trimmed := strings.TrimRight(body, "\n")
		if trimmed == "" {
			return section + "\n", nil
		}
		return trimmed + "\n\n" + section + "\n", nil
	}
	return replaceSection(body, "Reviews", section), nil
}

// SetReviewerDone rewrites one reviewer's checkbox for scope.
func SetReviewerDone(body, scope, reviewer string, done bool) (string, bool, error) {
	return SetReviewDone(body, ReviewItemText(scope, reviewer), done)
}

// SetReviewDone rewrites one review item's checkbox, matching normalized text.
// It reports false when the item is not found.
func SetReviewDone(body, itemText string, done bool) (string, bool, error) {
	reviews, err := ParseReviews(body)
	if err != nil {
		return body, false, err
	}
	want := NormalizeTaskText(itemText)
	for _, item := range reviews.Items {
		if NormalizeTaskText(item.Text) != want {
			continue
		}
		if item.Done == done {
			return body, true, nil
		}
		lines := strings.Split(body, "\n")
		index := item.Line - 1
		if index < 0 || index >= len(lines) {
			return body, false, fmt.Errorf("review item %q is outside the design body", item.Text)
		}
		rewritten, ok := rewriteCheckbox(lines[index], done)
		if !ok {
			return body, false, fmt.Errorf("line %d is not a checkbox: %q", item.Line, lines[index])
		}
		lines[index] = rewritten
		return strings.Join(lines, "\n"), true, nil
	}
	return body, false, nil
}

// ResetReviews sets all review checkboxes in scope (or all scopes when scope is
// empty) back to `[ ]`.
func ResetReviews(body, scope string) (string, error) {
	reviews, err := ParseReviews(body)
	if err != nil {
		return body, err
	}
	if !reviews.Present || len(reviews.Items) == 0 {
		return body, nil
	}
	lines := strings.Split(body, "\n")
	changed := false
	for _, item := range reviews.Items {
		if scope != "" && !itemInScope(item.Text, scope) {
			continue
		}
		if !item.Done {
			continue
		}
		index := item.Line - 1
		if index < 0 || index >= len(lines) {
			continue
		}
		if rewritten, ok := rewriteCheckbox(lines[index], false); ok {
			lines[index] = rewritten
			changed = true
		}
	}
	if !changed {
		return body, nil
	}
	return strings.Join(lines, "\n"), nil
}

// RevertReviewTicks restores `## Reviews` in after to match before whenever an
// agent added, removed, or edited the `## Reviews` section. It returns the
// restored body and a list of reverted review item texts (or "## Reviews" if
// only non-item lines changed).
func RevertReviewTicks(before, after string) (string, []string, error) {
	prevSec, prevOK := markdown.Section(before, "Reviews")
	currSec, currOK := markdown.Section(after, "Reviews")
	if prevOK == currOK && prevSec == currSec {
		return after, nil, nil
	}

	prev, err := ParseReviews(before)
	if err != nil {
		return after, nil, err
	}
	curr, err := ParseReviews(after)
	if err != nil {
		return after, nil, err
	}

	reverted := diffReviewItems(prev.Items, curr.Items)
	if len(reverted) == 0 {
		reverted = []string{"## Reviews"}
	}

	if !prevOK {
		out, _ := markdown.DropSection(after, "Reviews")
		return out, reverted, nil
	}
	if currOK {
		return replaceSection(after, "Reviews", prevSec), reverted, nil
	}
	trimmed := strings.TrimRight(after, "\n")
	if trimmed == "" {
		return prevSec + "\n", reverted, nil
	}
	return trimmed + "\n\n" + prevSec + "\n", reverted, nil
}

func diffReviewItems(prev, curr []ReviewItem) []string {
	prevState := make(map[string]bool, len(prev))
	for _, item := range prev {
		prevState[NormalizeTaskText(item.Text)] = item.Done
	}
	currState := make(map[string]bool, len(curr))
	for _, item := range curr {
		currState[NormalizeTaskText(item.Text)] = item.Done
	}

	var changed []string
	seen := make(map[string]bool)
	for _, item := range curr {
		key := NormalizeTaskText(item.Text)
		wasDone, existed := prevState[key]
		if !existed || wasDone != item.Done {
			changed = append(changed, item.Text)
			seen[key] = true
		}
	}
	for _, item := range prev {
		key := NormalizeTaskText(item.Text)
		if _, exists := currState[key]; !exists && !seen[key] {
			changed = append(changed, item.Text)
		}
	}
	return changed
}

func dedupeReviewers(reviewers []string) []string {
	out := make([]string, 0, len(reviewers))
	seen := make(map[string]bool, len(reviewers))
	for _, r := range reviewers {
		trimmed := strings.TrimSpace(r)
		if trimmed == "" || seen[trimmed] {
			continue
		}
		seen[trimmed] = true
		out = append(out, trimmed)
	}
	return out
}

func itemInScope(text, scope string) bool {
	if scope == "" {
		return true
	}
	return strings.HasPrefix(NormalizeTaskText(text), NormalizeTaskText(scope)+": ")
}

func replaceSection(body, name, newSection string) string {
	lines := strings.Split(body, "\n")
	inFence := false
	start := -1
	startLevel := 0
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if markdown.IsFence(trimmed) {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		if level, text, ok := markdown.ParseHeading(line); ok && strings.EqualFold(text, name) {
			start = i
			startLevel = level
			break
		}
	}
	if start < 0 {
		trimmed := strings.TrimRight(body, "\n")
		if trimmed == "" {
			return newSection + "\n"
		}
		return trimmed + "\n\n" + newSection + "\n"
	}
	end := len(lines)
	inFence = false
	for i := start + 1; i < len(lines); i++ {
		trimmed := strings.TrimSpace(lines[i])
		if markdown.IsFence(trimmed) {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		if level, _, ok := markdown.ParseHeading(lines[i]); ok && level <= startLevel {
			end = i
			break
		}
	}
	before := strings.TrimRight(strings.Join(lines[:start], "\n"), "\n")
	after := strings.TrimLeft(strings.Join(lines[end:], "\n"), "\n")
	switch {
	case before == "" && after == "":
		return newSection + "\n"
	case before == "":
		return newSection + "\n\n" + after
	case after == "":
		return before + "\n\n" + newSection + "\n"
	default:
		return before + "\n\n" + newSection + "\n\n" + after
	}
}
