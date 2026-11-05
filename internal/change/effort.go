package change

import (
	"strings"
	"unicode"
)

// Effort is an author's rating of how hard a change or phase is.
type Effort string

// The effort scale. An empty Effort means the change or phase is unrated.
const (
	EffortEasy   Effort = "easy"
	EffortMedium Effort = "medium"
	EffortHard   Effort = "hard"
)

// ParseEffort reads a rating. It trims and folds case. An empty string is valid
// and means unrated. An unknown level is returned trimmed but unchanged, so a
// caller such as `check` can report it.
func ParseEffort(s string) (Effort, bool) {
	trimmed := strings.TrimSpace(s)
	switch strings.ToLower(trimmed) {
	case "":
		return "", true
	case string(EffortEasy):
		return EffortEasy, true
	case string(EffortMedium):
		return EffortMedium, true
	case string(EffortHard):
		return EffortHard, true
	default:
		return Effort(trimmed), false
	}
}

// Badge is the short form views show for a rating.
func (e Effort) Badge() string {
	switch e {
	case EffortEasy:
		return "easy"
	case EffortMedium:
		return "med"
	case EffortHard:
		return "hard"
	default:
		return ""
	}
}

// parseEffortLine reads an `Effort: <level> (<reason>)` line. The first word is
// the level and the rest is the reason. A line without a level is prose, not a
// rating, which matches how `Parallel:` is read.
func parseEffortLine(line string) (Effort, string, bool) {
	const prefix = "effort:"
	if len(line) < len(prefix) || !strings.EqualFold(line[:len(prefix)], prefix) {
		return "", "", false
	}
	rest := strings.TrimSpace(line[len(prefix):])
	if rest == "" {
		return "", "", false
	}
	word := rest
	reason := ""
	if i := strings.IndexFunc(rest, unicode.IsSpace); i >= 0 {
		word = rest[:i]
		reason = strings.TrimSpace(rest[i:])
	}
	level, _ := ParseEffort(word)
	return level, reason, true
}
