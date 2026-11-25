package analyze

import (
	"regexp"
	"strings"
)

var (
	// backtickPattern matches content in backticks. A path becomes <path>; any
	// other identifier becomes <id>.
	backtickPattern = regexp.MustCompile("`[^`]*`")
	// numberPattern matches a number or a line range.
	numberPattern = regexp.MustCompile(`\b\d+(?:\.\d+)?\b`)
	// tokenPattern keeps words and the three placeholders.
	tokenPattern = regexp.MustCompile(`<[a-z]+>|[a-z0-9][a-z0-9'-]*`)
)

// stopWords are the words that carry no theme. They are dropped before the
// overlap is measured so two findings about the same defect meet.
var stopWords = map[string]bool{
	"a": true, "about": true, "above": true, "after": true, "again": true,
	"all": true, "also": true, "an": true, "and": true, "any": true,
	"are": true, "as": true, "at": true, "be": true, "because": true,
	"been": true, "before": true, "being": true, "below": true, "between": true,
	"both": true, "but": true, "by": true, "can": true, "could": true,
	"did": true, "do": true, "does": true, "done": true, "each": true,
	"else": true, "every": true, "for": true, "from": true, "had": true,
	"has": true, "have": true, "he": true, "her": true, "here": true,
	"him": true, "his": true, "how": true, "if": true, "in": true,
	"into": true, "is": true, "it": true, "its": true, "just": true,
	"more": true, "most": true, "must": true, "new": true, "no": true,
	"not": true, "now": true, "of": true, "on": true, "one": true,
	"only": true, "or": true, "other": true, "our": true, "out": true,
	"over": true, "same": true, "she": true, "should": true, "so": true,
	"some": true, "such": true, "than": true, "that": true, "the": true,
	"their": true, "them": true, "then": true, "there": true, "these": true,
	"they": true, "this": true, "those": true, "through": true, "to": true,
	"too": true, "two": true, "under": true, "up": true, "us": true,
	"use": true, "used": true, "uses": true, "using": true, "very": true,
	"via": true, "was": true, "we": true, "were": true, "what": true,
	"when": true, "where": true, "which": true, "while": true, "who": true,
	"why": true, "will": true, "with": true, "would": true, "you": true,
	"your": true,
	"add":  true, "adds": true, "change": true, "changes": true, "fix": true,
	"fixes": true, "make": true, "makes": true, "update": true, "updates": true,
}

// normalizeRule turns a rule into the token set used to compare findings.
// Paths, backticked identifiers, and numbers become placeholders, stop words
// drop out, simple endings trim, and a rule that is only placeholders falls
// back to its words so unrelated findings do not collapse together.
func normalizeRule(rule string) map[string]bool {
	lower := strings.ToLower(rule)
	lower = backtickPattern.ReplaceAllStringFunc(lower, func(value string) string {
		inner := strings.Trim(value, "`")
		if looksLikeLocation(inner) {
			return " <path> "
		}
		return " <id> "
	})
	lower = slashedPathPattern.ReplaceAllString(lower, " <path> ")
	lower = numberPattern.ReplaceAllString(lower, " <n> ")
	tokens, hasWord := tokenSet(lower)
	if !hasWord {
		fallback, _ := tokenSet(strings.ToLower(rule))
		for token := range fallback {
			if !isPlaceholder(token) {
				tokens[token] = true
			}
		}
	}
	if len(tokens) == 0 {
		tokens["<empty>"] = true
	}
	return tokens
}

// tokenSet splits normalized text and reports whether it held a real word
// rather than only placeholders.
func tokenSet(text string) (map[string]bool, bool) {
	tokens := make(map[string]bool)
	hasWord := false
	for _, token := range tokenPattern.FindAllString(text, -1) {
		if isPlaceholder(token) {
			tokens[token] = true
			continue
		}
		if stopWords[token] || len(token) < 2 {
			continue
		}
		token = stem(token)
		if len(token) < 2 {
			continue
		}
		tokens[token] = true
		hasWord = true
	}
	return tokens, hasWord
}

// isPlaceholder reports one of the three normalized placeholders.
func isPlaceholder(token string) bool {
	return token == "<id>" || token == "<path>" || token == "<n>"
}

// stem trims one simple plural or verb ending. It is deliberately shallow:
// grouping only needs two spellings of the same word to meet.
func stem(token string) string {
	switch {
	case len(token) > 5 && strings.HasSuffix(token, "ies"):
		return token[:len(token)-3] + "y"
	case len(token) > 5 && strings.HasSuffix(token, "ing"):
		return token[:len(token)-3]
	case len(token) > 4 && strings.HasSuffix(token, "ed"):
		return token[:len(token)-2]
	case len(token) > 3 && strings.HasSuffix(token, "s") && !strings.HasSuffix(token, "ss"):
		return token[:len(token)-1]
	}
	return token
}
