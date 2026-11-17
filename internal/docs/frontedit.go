package docs

import (
	"bytes"
	"fmt"
	"os"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/markdown"
)

// FixSummaries rewrites the summary of every decision doc whose summary fails
// the summary rule. It uses the same sentence RenderDecision writes: the first
// sentence of the Decision section, or the title when that sentence fails too.
// Other doc types are left alone, because code cannot write their sentence. It
// returns the project-relative paths it rewrote.
func (s Scan) FixSummaries(limit int) ([]string, error) {
	fixed := make([]string, 0)
	for _, doc := range s.Docs {
		if doc.Meta.Type != "decision" || summaryProblem(doc.Meta.Summary, limit) == "" {
			continue
		}
		body, _ := markdown.SectionBody(doc.Body, "Decision")
		summary := DecisionSummary(body, doc.titleOrFallback(), limit)
		content, err := os.ReadFile(doc.Path)
		if err != nil {
			return fixed, fmt.Errorf("read %s: %w", doc.Rel, err)
		}
		updated := setFrontMatterKey(content, "summary", summary)
		if bytes.Equal(updated, content) {
			continue
		}
		if err := fsx.WriteFileAtomic(doc.Path, updated); err != nil {
			return fixed, fmt.Errorf("write %s: %w", doc.Rel, err)
		}
		fixed = append(fixed, doc.Rel)
	}
	return fixed, nil
}

// setFrontMatterKey replaces a top-level key and its indented continuation
// lines with one key: value line. A header without the key gains it just before
// the closing delimiter. Every other line stays byte for byte, and content with
// no front matter comes back unchanged.
func setFrontMatterKey(content []byte, key, value string) []byte {
	lines := strings.SplitAfter(string(content), "\n")
	var out strings.Builder
	out.Grow(len(content))
	inFront, closed, replaced, skipValue := false, false, false, false
	for _, raw := range lines {
		text := strings.TrimSuffix(strings.TrimSuffix(raw, "\n"), "\r")
		if !inFront {
			out.WriteString(raw)
			if text == "---" {
				inFront = true
			}
			continue
		}
		if !closed && text == "---" {
			if !replaced {
				out.WriteString(key + ": " + yamlScalar(value) + lineEnding(raw))
				replaced = true
			}
			closed = true
			out.WriteString(raw)
			continue
		}
		if closed {
			out.WriteString(raw)
			continue
		}
		if skipValue {
			if strings.HasPrefix(text, " ") || strings.HasPrefix(text, "\t") {
				continue
			}
			skipValue = false
		}
		if name, _, ok := strings.Cut(text, ":"); ok && name == key {
			if !replaced {
				out.WriteString(key + ": " + yamlScalar(value) + lineEnding(raw))
				replaced = true
			}
			skipValue = true
			continue
		}
		out.WriteString(raw)
	}
	return []byte(out.String())
}

// yamlScalar renders value as a one-line YAML scalar. yaml.Marshal wraps a
// multi-line string in a block scalar, so that case falls back to a quoted
// string, which YAML reads the same way.
func yamlScalar(value string) string {
	encoded, err := yaml.Marshal(value)
	scalar := strings.TrimSuffix(string(encoded), "\n")
	if err != nil || strings.ContainsAny(scalar, "\r\n") {
		return strconv.Quote(value)
	}
	return scalar
}

// lineEnding reports the line ending raw uses, so a CRLF file stays CRLF.
func lineEnding(raw string) string {
	if strings.HasSuffix(raw, "\r\n") {
		return "\r\n"
	}
	return "\n"
}
