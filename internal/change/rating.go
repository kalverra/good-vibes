package change

import (
	"strings"
	"unicode"
)

// Level is a three-step rating used for both complexity and risk.
type Level string

// The rating scale. An empty Level means the axis is unrated.
const (
	LevelLow    Level = "low"
	LevelMedium Level = "medium"
	LevelHigh   Level = "high"
)

// Ratings pairs a change's or phase's complexity and risk levels.
type Ratings struct {
	Complexity Level
	Risk       Level
}

// Badges formats compact complexity and risk badges, omitting empty axes.
func (r Ratings) Badges() string {
	var parts []string
	if b := r.Complexity.Badge(); b != "" {
		parts = append(parts, "c:"+b)
	}
	if b := r.Risk.Badge(); b != "" {
		parts = append(parts, "r:"+b)
	}
	return strings.Join(parts, " ")
}

// ParseLevel reads a rating level. It trims and folds case. An empty string is
// valid and means unrated. An unknown level is returned trimmed but unchanged,
// so a caller such as `check` can report it.
func ParseLevel(s string) (Level, bool) {
	trimmed := strings.TrimSpace(s)
	switch strings.ToLower(trimmed) {
	case "":
		return "", true
	case string(LevelLow):
		return LevelLow, true
	case string(LevelMedium):
		return LevelMedium, true
	case string(LevelHigh):
		return LevelHigh, true
	default:
		return Level(trimmed), false
	}
}

// Badge is the short form views show for a rating.
func (l Level) Badge() string {
	switch l {
	case LevelLow:
		return "low"
	case LevelMedium:
		return "med"
	case LevelHigh:
		return "high"
	default:
		return ""
	}
}

// Rank orders levels from unrated/invalid (0) through high (3).
func (l Level) Rank() int {
	switch l {
	case LevelLow:
		return 1
	case LevelMedium:
		return 2
	case LevelHigh:
		return 3
	default:
		return 0
	}
}

// MaxLevel returns the higher-ranked of a and b, or "" when both are unrated
// or invalid.
func MaxLevel(a, b Level) Level {
	if b.Rank() > a.Rank() {
		return b
	}
	if a.Rank() > 0 {
		return a
	}
	return ""
}

// parseRatingLine reads a `<prefix> <level> (<reason>)` line. The first word
// is the level and the rest is the reason. A line without a level is prose, not
// a rating, which matches how `Parallel:` is read.
func parseRatingLine(line, prefix string) (Level, string, bool) {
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
	level, _ := ParseLevel(word)
	return level, reason, true
}
