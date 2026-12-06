package tui

import (
	"path/filepath"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/kalverra/good-vibes/internal/harness"
)

// inlineWord is one word of inline text. A backticked span is one word even
// when it contains spaces, so a path or type stays together when it wraps.
type inlineWord struct {
	text  string
	plain string
	width int
	code  bool
}

// wrapInline splits text into display lines, styling backticked spans as code.
// Widths count the code style's padding, so a wrapped line never exceeds the
// requested room.
func wrapInline(text string, width int) []string {
	return wrapInlineWithStyle(text, width, nil)
}

// wrapInlineStyled splits text into display lines with style applied to
// non-code words while preserving codeStyle spans.
func wrapInlineStyled(text string, width int, style lipgloss.Style) []string {
	return wrapInlineWithStyle(text, width, &style)
}

func wrapInlineWithStyle(text string, width int, style *lipgloss.Style) []string {
	words := inlineWords(text)
	if len(words) == 0 {
		return nil
	}
	width = max(width, 1)
	lines := make([]string, 0, 2)
	current := make([]inlineWord, 0, 8)
	currentWidth := 0
	flush := func() {
		if len(current) == 0 {
			return
		}
		lines = append(lines, joinInlineWords(current))
		current = current[:0]
		currentWidth = 0
	}
	for _, word := range words {
		for _, piece := range splitInlineWord(word, width) {
			if style != nil && !piece.code {
				piece.text = style.Render(piece.text)
			}
			separator := 0
			if len(current) > 0 {
				separator = inlineSeparator(current[len(current)-1], piece)
			}
			if len(current) > 0 && currentWidth+separator+piece.width > width {
				flush()
				separator = 0
			}
			current = append(current, piece)
			currentWidth += separator + piece.width
		}
	}
	flush()
	return lines
}

// fitInlineStyled renders text on a single line with style applied to non-code
// words, preserving codeStyle spans and truncating with an ellipsis.
func fitInlineStyled(text string, width int, style lipgloss.Style) string {
	if width <= 0 {
		return ""
	}
	words := inlineWords(text)
	if len(words) == 0 {
		return ""
	}
	for i := range words {
		if !words[i].code {
			words[i].text = style.Render(words[i].text)
		}
	}
	return fit(joinInlineWords(words), width)
}

// joinInlineWords joins words, leaving punctuation attached to its neighbor.
func joinInlineWords(words []inlineWord) string {
	var b strings.Builder
	for i, word := range words {
		if i > 0 && inlineSeparator(words[i-1], word) > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(word.text)
	}
	return b.String()
}

// inlineSeparator is the number of spaces to put before cur. Punctuation
// closes up on the word it belongs to, and openers close up on what follows.
func inlineSeparator(prev, cur inlineWord) int {
	if !cur.code && isClosingPunctuation(cur.plain) {
		return 0
	}
	if !prev.code && isOpeningPunctuation(prev.plain) {
		return 0
	}
	return 1
}

func isClosingPunctuation(word string) bool {
	switch word {
	case ";", ",", ".", ":", ")", "]", "}", "!", "?":
		return true
	}
	return false
}

func isOpeningPunctuation(word string) bool {
	switch word {
	case "(", "[", "{":
		return true
	}
	return false
}

// inlineWords turns text into words, keeping a `code span` together.
func inlineWords(text string) []inlineWord {
	var words []inlineWord
	for i := 0; i < len(text); {
		if text[i] == '`' {
			end := strings.IndexByte(text[i+1:], '`')
			if end < 0 {
				// An unmatched backtick is punctuation, not a format marker.
				words = appendPlainWords(words, text[i+1:])
				break
			}
			span := text[i+1 : i+1+end]
			if span != "" {
				words = append(words, inlineWord{
					text:  codeStyle.Render(span),
					plain: span,
					width: lipgloss.Width(span),
					code:  true,
				})
			}
			i += end + 2
			continue
		}
		next := strings.IndexByte(text[i:], '`')
		if next < 0 {
			next = len(text) - i
		}
		words = appendPlainWords(words, text[i:i+next])
		i += next
	}
	return words
}

// appendPlainWords adds the words in a plain segment.
func appendPlainWords(words []inlineWord, text string) []inlineWord {
	for word := range strings.FieldsSeq(text) {
		words = append(words, inlineWord{
			text:  word,
			plain: word,
			width: lipgloss.Width(word),
		})
	}
	return words
}

// splitInlineWord breaks a word that is wider than the room into pieces that
// fit. Code styling is applied per piece.
func splitInlineWord(word inlineWord, width int) []inlineWord {
	if word.width <= width {
		return []inlineWord{word}
	}
	runes := []rune(word.plain)
	pieces := make([]inlineWord, 0, 2)
	for len(runes) > 0 {
		take := min(len(runes), max(width, 1))
		piece := string(runes[:take])
		text := piece
		if word.code {
			text = codeStyle.Render(piece)
		}
		pieces = append(pieces, inlineWord{
			text:  text,
			plain: piece,
			width: lipgloss.Width(piece),
			code:  word.code,
		})
		runes = runes[take:]
	}
	return pieces
}

// stripWorktreeRoot shortens paths that point inside the run worktree. The
// worktree root becomes "." and any other good-vibes worktree path loses its
// absolute prefix.
func stripWorktreeRoot(text, root string) string {
	if root != "" {
		root = strings.TrimSuffix(filepath.ToSlash(root), "/")
		text = strings.ReplaceAll(text, root+"/", "./")
		if text == root {
			text = "."
		}
	}
	const marker = "/.good-vibes/worktrees/"
	for {
		start := strings.Index(text, marker)
		if start < 0 {
			break
		}
		rest := text[start+len(marker):]
		_, after, ok := strings.Cut(rest, "/")
		if !ok {
			break
		}
		text = text[:start] + "./" + after
	}
	return text
}

// activityNote renders one note's glyph and body.
func activityNote(kind harness.NoteKind, text string) string {
	switch kind {
	case harness.NoteText:
		return italicStyle.Render("› " + text)
	case harness.NoteAction:
		verb, rest := splitVerb(text)
		return subtleStyle.Render("▸ ") + toolBadge(verb) + " " + rest
	case harness.NoteError:
		return failStyle.Render("! " + text)
	default:
		return subtleStyle.Render("· " + text)
	}
}

// splitVerb splits an action's first word from its argument.
func splitVerb(text string) (string, string) {
	text = strings.TrimSpace(text)
	if text == "" {
		return "", ""
	}
	verb, rest, _ := strings.Cut(text, " ")
	return verb, strings.TrimSpace(rest)
}

// toolBadge renders a fixed-width, muted tool label. The verb is uniform so
// errors and passes stand out; shell commands read as "run".
func toolBadge(verb string) string {
	if verb == "" {
		return ""
	}
	label := strings.ToLower(verb)
	style := subtleStyle
	switch label {
	case "read", "grep", "glob", "list", "ls", "find", "search", "fetch":
		label = "read"
		style = readBadgeStyle
	case "edit", "write", "patch", "multiedit":
		label = "edit"
		style = editBadgeStyle
	case "$", "bash", "shell", "test", "run":
		label = "run"
		style = bashBadgeStyle
	}
	return style.Width(5).Render(fit(label, 5))
}
