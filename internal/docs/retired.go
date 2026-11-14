package docs

import (
	"bytes"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/kalverra/good-vibes/internal/fsx"
)

// retiredKeys are front matter keys the flow no longer reads. FrontMatter keeps
// them so old docs still decode under KnownFields; lint reports them and Fix
// removes them.
var retiredKeys = []string{"last_verified", "sources"}

// retiredMessage tells a reader how to drop a retired key.
const retiredMessage = "last_verified and sources are retired; run `good-vibes docs lint --fix`"

// retiredIn returns the retired keys present in a YAML header, in retiredKeys
// order.
func retiredIn(header []byte) []string {
	present := make(map[string]bool, len(retiredKeys))
	for line := range strings.SplitSeq(string(header), "\n") {
		if strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
			continue
		}
		key, _, ok := strings.Cut(line, ":")
		if ok && slices.Contains(retiredKeys, key) {
			present[key] = true
		}
	}
	keys := make([]string, 0, len(present))
	for _, key := range retiredKeys {
		if present[key] {
			keys = append(keys, key)
		}
	}
	return keys
}

// FixRetired deletes retired keys from every doc that carries one. It returns
// the project-relative paths it rewrote. The edit is line-based, so other keys,
// comments, and spacing stay byte-for-byte.
func (s Scan) FixRetired() ([]string, error) {
	fixed := make([]string, 0)
	for _, doc := range s.Docs {
		if len(doc.Retired) == 0 {
			continue
		}
		content, err := os.ReadFile(doc.Path)
		if err != nil {
			return fixed, fmt.Errorf("read %s: %w", doc.Rel, err)
		}
		updated := removeRetired(content)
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

// removeRetired drops each retired top-level key and its indented block from
// the front matter. It leaves every other line alone.
func removeRetired(content []byte) []byte {
	lines := strings.SplitAfter(string(content), "\n")
	var out strings.Builder
	out.Grow(len(content))
	inFront, closed, skipValue := false, false, false
	for _, line := range lines {
		text := strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
		if !inFront {
			out.WriteString(line)
			if text == "---" {
				inFront = true
			}
			continue
		}
		if !closed && text == "---" {
			closed, skipValue = true, false
			out.WriteString(line)
			continue
		}
		if closed {
			out.WriteString(line)
			continue
		}
		if skipValue {
			if strings.HasPrefix(text, " ") || strings.HasPrefix(text, "\t") {
				continue
			}
			skipValue = false
		}
		key, _, ok := strings.Cut(text, ":")
		if ok && slices.Contains(retiredKeys, key) {
			skipValue = true
			continue
		}
		out.WriteString(line)
	}
	return []byte(out.String())
}
