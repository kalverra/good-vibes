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

// underscoreSentinel stands in for an underscore inside a code span while the
// intraword rule runs, then becomes an underscore again. GitHub keeps code-span
// content literal, so `__init__` and `_meta` keep their edge underscores.
const underscoreSentinel = '\uE000'

// Slug returns the GitHub heading anchor for heading text, matching rumdl's
// MD051 github style. Markup is reduced to the text it wraps, the text is
// lowercased, and every rune that is not a letter, digit, space, hyphen, or
// underscore is dropped. A space becomes a hyphen; repeated spaces are not
// collapsed, so "a - b" yields "a---b". Outside a code span, an underscore
// survives only between two word runes, which drops the markers around
// emphasized text but keeps an intraword one such as "snake_case". A code
// span's content is literal, so every underscore inside it survives.
func Slug(text string) string {
	runes := []rune(strings.ToLower(stripInline(protectCodeUnderscores(text))))
	var slug strings.Builder
	for i, r := range runes {
		switch {
		case r == ' ':
			slug.WriteRune('-')
		case r == '-':
			slug.WriteRune('-')
		case r == underscoreSentinel:
			slug.WriteRune('_')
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

// protectCodeUnderscores swaps every underscore inside a code span for
// underscoreSentinel. A backtick run of N opens a span and the next run of
// exactly N closes it; a run with no partner stays literal text, as CommonMark
// reads it.
func protectCodeUnderscores(text string) string {
	var b strings.Builder
	b.Grow(len(text))
	for i := 0; i < len(text); {
		if text[i] != '`' {
			b.WriteByte(text[i])
			i++
			continue
		}
		open := i
		for i < len(text) && text[i] == '`' {
			i++
		}
		run := i - open
		closeAt := -1
		for j := i; j < len(text); {
			if text[j] != '`' {
				j++
				continue
			}
			start := j
			for j < len(text) && text[j] == '`' {
				j++
			}
			if j-start == run {
				closeAt = start
				break
			}
		}
		if closeAt < 0 {
			b.WriteString(text[open:i])
			continue
		}
		b.WriteString(text[open:i])
		b.WriteString(strings.ReplaceAll(text[i:closeAt], "_", string(underscoreSentinel)))
		b.WriteString(text[closeAt : closeAt+run])
		i = closeAt + run
	}
	return b.String()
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
