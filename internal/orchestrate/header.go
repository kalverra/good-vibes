package orchestrate

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// CommitType is one Conventional Commits type. The empty CommitType means the
// subject carries no type and replays as prose.
type CommitType string

// The ten types ParseHeader recognizes.
const (
	CommitFeat     CommitType = "feat"
	CommitFix      CommitType = "fix"
	CommitPerf     CommitType = "perf"
	CommitRefactor CommitType = "refactor"
	CommitRevert   CommitType = "revert"
	CommitBuild    CommitType = "build"
	CommitCI       CommitType = "ci"
	CommitTest     CommitType = "test"
	CommitDocs     CommitType = "docs"
	CommitChore    CommitType = "chore"
)

// commitTypes is the vocabulary ParseHeader accepts. A word outside it is prose,
// not a type.
var commitTypes = map[CommitType]bool{
	CommitFeat:     true,
	CommitFix:      true,
	CommitPerf:     true,
	CommitRefactor: true,
	CommitRevert:   true,
	CommitBuild:    true,
	CommitCI:       true,
	CommitTest:     true,
	CommitDocs:     true,
	CommitChore:    true,
}

// headerRe splits "type(scope)!: description". The type is letters only, the
// scope may not hold spaces or parentheses, and a single space must follow the
// colon. Anything else stays prose.
var headerRe = regexp.MustCompile(`^([A-Za-z]+)(?:\(([^()\s]+)\))?(!)?:\s+(.+)$`)

// Header is a parsed commit subject first line. A subject with no recognized
// type keeps the whole text in Description.
type Header struct {
	Type        CommitType // empty when untyped
	Scope       string
	Breaking    bool
	Description string
}

// ParseHeader reads a Conventional Commits header. An unknown or malformed
// prefix leaves the whole subject as the description. The type is lowercased;
// the scope and description keep their case.
func ParseHeader(subject string) Header {
	s := strings.TrimSpace(subject)
	match := headerRe.FindStringSubmatch(s)
	if match == nil {
		return Header{Description: s}
	}
	kind := CommitType(strings.ToLower(match[1]))
	if !commitTypes[kind] {
		return Header{Description: s}
	}
	return Header{
		Type:        kind,
		Scope:       match[2],
		Breaking:    match[3] == "!",
		Description: match[4],
	}
}

// String renders the header as "type(scope)!: description", or the description
// alone when untyped.
func (h Header) String() string {
	return h.prefix() + h.Description
}

// prefix renders the typed part of the header, including the space before the
// description. An untyped header has no prefix.
func (h Header) prefix() string {
	if h.Type == "" {
		return ""
	}
	var b strings.Builder
	b.WriteString(string(h.Type))
	if h.Scope != "" {
		b.WriteString("(")
		b.WriteString(h.Scope)
		b.WriteString(")")
	}
	if h.Breaking {
		b.WriteString("!")
	}
	b.WriteString(": ")
	return b.String()
}

// prefixRunes counts the runes String writes before the description.
func (h Header) prefixRunes() int {
	return utf8.RuneCountInString(h.prefix())
}
