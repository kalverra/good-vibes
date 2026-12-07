package harness

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
)

// NoteKind classifies one activity line for a display.
type NoteKind string

// Note kinds. A display styles each kind differently.
const (
	NoteAction NoteKind = "action"
	NoteText   NoteKind = "text"
	NoteWarn   NoteKind = "warn"
	NoteError  NoteKind = "error"
	NotePlain  NoteKind = "plain"
)

// Usage is one harness report of token and cost spend. A narrator reports
// deltas; a display adds them to an agent's totals. InputTokens includes fresh
// and cached prompt tokens. CacheReadTokens and CacheWriteTokens are parts of
// InputTokens, so neither exceeds InputTokens or is added to it.
// CacheWrite1hTokens is the part of CacheWriteTokens written at the 1-hour
// lifetime, so it never exceeds CacheWriteTokens. Cache write tokens only feed
// pricing. OutputTokens includes reasoning or thinking tokens
// when the harness reports them separately. CostUSD is valid only when HasCost
// is true. Model names the model this spend belongs to; a narrator leaves it
// empty because a streamed delta carries no model. ModelMS is the time the
// model spent streaming and CommandMS is the time tools spent running. A
// harness that reports neither leaves them zero.
type Usage struct {
	Model              string
	InputTokens        int
	OutputTokens       int
	CacheReadTokens    int
	CacheWriteTokens   int
	CacheWrite1hTokens int
	CostUSD            float64
	HasCost            bool
	ModelMS            int64
	CommandMS          int64
}

// Note is one short line of activity. Text has no newlines and is already
// trimmed to a readable length. A note may carry a usage delta and no text.
type Note struct {
	Kind  NoteKind
	Text  string
	Usage *Usage
}

// LineNarrator decodes one line of a batch stream. It may keep state for one
// turn. ok is false when the line is not in the harness's format, so the caller
// can show it as plain text instead of guessing.
type LineNarrator func(line []byte) (notes []Note, ok bool)

// Narrator returns a fresh line narrator for one turn. dir is the turn's
// working directory, so a narrator can shorten absolute paths. Adapters
// without a narrator fall back to plain text.
type Narrator interface {
	Narrator(dir string) LineNarrator
}

// SessionID reads a session or conversation id from one line of batch output.
// A line that is not a JSON object, or has no id, returns "".
func SessionID(line []byte) string {
	line = bytes.TrimSpace(line)
	if len(line) == 0 {
		return ""
	}
	var object map[string]any
	if err := json.Unmarshal(line, &object); err != nil {
		return ""
	}
	for _, key := range sessionKeys {
		if value, ok := object[key].(string); ok && value != "" {
			return value
		}
	}
	return ""
}

// noteText collapses whitespace and cuts text to a rune limit.
func noteText(text string, limit int) string {
	text = strings.Join(strings.Fields(text), " ")
	if text == "" {
		return ""
	}
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit-1]) + "…"
}

// shortPath makes a path relative to the turn directory when it points inside
// it. A path outside stays as given.
func shortPath(dir, path string) string {
	if path == "" || dir == "" {
		return path
	}
	rel, err := filepath.Rel(dir, path)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		return path
	}
	return filepath.ToSlash(rel)
}

// withArg joins a verb and its argument, skipping an empty argument.
func withArg(verb, arg string) string {
	arg = noteText(arg, 140)
	if arg == "" {
		return verb
	}
	return verb + " " + arg
}

// stringAt reads a string field from a decoded JSON object.
func stringAt(object map[string]any, keys ...string) string {
	for _, key := range keys {
		if value, ok := object[key].(string); ok && value != "" {
			return value
		}
	}
	return ""
}

// intAt reads an integer field from a decoded JSON object.
func intAt(object map[string]any, keys ...string) int {
	for _, key := range keys {
		switch value := object[key].(type) {
		case float64:
			return int(value)
		case int:
			return value
		}
	}
	return 0
}

// floatAt reads a float field from a decoded JSON object.
func floatAt(object map[string]any, keys ...string) (float64, bool) {
	for _, key := range keys {
		switch value := object[key].(type) {
		case float64:
			return value, true
		case int:
			return float64(value), true
		}
	}
	return 0, false
}

// mapAt reads a nested object.
func mapAt(object map[string]any, key string) map[string]any {
	value, _ := object[key].(map[string]any)
	return value
}
