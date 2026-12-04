package markdown

import "strings"

// BulletList is one run of bullet list items outside fenced code blocks, HTML
// comments, and generated regions. Line is the 1-based line of its first item.
type BulletList struct {
	Line  int
	Items []string
}

// BulletLists returns every bullet list in body, in document order. A list is a
// run of adjacent bullet lines; a blank line or any other line ends it. Each
// Items entry is the item text after its marker, trimmed. A list inside a
// fence, an HTML comment, or a generated region is an example or generated
// output, not a hand-written list.
func BulletLists(body string) []BulletList {
	texts, keep := visibleLines(body)
	var lists []BulletList
	var current BulletList
	flush := func() {
		if len(current.Items) > 0 {
			lists = append(lists, current)
		}
		current = BulletList{}
	}
	for i, text := range texts {
		item, ok := bulletItem(text, keep[i])
		if !ok {
			flush()
			continue
		}
		if len(current.Items) == 0 {
			current.Line = i + 1
		}
		current.Items = append(current.Items, item)
	}
	flush()
	return lists
}

// bulletItem returns one bullet line's item text. A heading, thematic break,
// emphasis, or continuation line is not an item.
func bulletItem(line string, visible bool) (string, bool) {
	if !visible {
		return "", false
	}
	trimmed := strings.TrimSpace(line)
	if len(trimmed) < 2 {
		return "", false
	}
	switch trimmed[0] {
	case '-', '*', '+':
	default:
		return "", false
	}
	rest := trimmed[1:]
	if rest[0] != ' ' && rest[0] != '\t' {
		return "", false
	}
	return strings.TrimSpace(rest), true
}
