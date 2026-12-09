package markdown

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

var (
	inlineLink = regexp.MustCompile(`!?\[([^\]]*)\]\([^)]*\)`)
	inlineTag  = regexp.MustCompile(`<[^>]*>`)
)

// Slug returns the GitHub heading anchor for heading text, matching rumdl's
// MD051 github style. Markup is reduced to the text it wraps, the text is
// lowercased, and every rune that is not a letter, digit, space, hyphen, or
// underscore is dropped. A space becomes a hyphen; repeated spaces are not
// collapsed, so "a - b" yields "a---b". An underscore survives only between
// two word runes, which drops the markers around emphasized text but keeps an
// intraword one such as "snake_case".
func Slug(text string) string {
	runes := []rune(strings.ToLower(stripInline(text)))
	var slug strings.Builder
	for i, r := range runes {
		switch {
		case r == ' ':
			slug.WriteRune('-')
		case r == '-':
			slug.WriteRune('-')
		case r == '_':
			if i > 0 && i+1 < len(runes) && isWordRune(runes[i-1]) && isWordRune(runes[i+1]) {
				slug.WriteRune(r)
			}
		case isWordRune(r):
			slug.WriteRune(r)
		}
	}
	return slug.String()
}

// Anchors returns the anchor of every ATX heading outside fences, in document
// order. A repeated anchor gains a -1, -2 suffix, as GitHub and rumdl number
// it. A heading with no slug left, such as one that holds only an emoji,
// contributes nothing. Setext headings are out of scope: the repo's rumdl
// config requires ATX.
func Anchors(body string) []string {
	var (
		anchors []string
		seen    = map[string]int{}
		inFence bool
	)
	for line := range strings.SplitSeq(body, "\n") {
		trimmed := strings.TrimSpace(line)
		if isFence(trimmed) {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		_, text, ok := ParseHeading(line)
		if !ok {
			continue
		}
		base := Slug(trimClosingHashes(text))
		if base == "" {
			continue
		}
		anchor := base
		if n := seen[base]; n > 0 {
			anchor = base + "-" + strconv.Itoa(n)
		}
		seen[base]++
		anchors = append(anchors, anchor)
	}
	return anchors
}

// stripInline reduces the inline markup in heading text to the text it wraps:
// a link to its text, an HTML tag to nothing, and a code span to its content.
func stripInline(text string) string {
	text = inlineLink.ReplaceAllString(text, "$1")
	text = inlineTag.ReplaceAllString(text, "")
	return strings.ReplaceAll(text, "`", "")
}

// trimClosingHashes drops an ATX heading's closing hash run. CommonMark reads
// the run as a closing sequence only when a space precedes it, so "C#" keeps
// its hash while "Head ###" loses the run.
func trimClosingHashes(text string) string {
	stripped := strings.TrimRight(text, "#")
	switch {
	case stripped == text:
		return text
	case stripped == "":
		return ""
	case strings.HasSuffix(stripped, " ") || strings.HasSuffix(stripped, "\t"):
		return strings.TrimRight(stripped, " \t")
	default:
		return text
	}
}

// isWordRune reports whether a rune counts as a word character for the
// intraword underscore rule. Non-ASCII letters and digits count, so an anchor
// keeps them.
func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}
