// Package docs owns the living docs tree: front matter, doc types, lint,
// lookup, the generated llms.txt map, and stale detection.
package docs

import (
	"bytes"
	"fmt"
	"os"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/kalverra/good-vibes/internal/frontmatter"
	"github.com/kalverra/good-vibes/internal/markdown"
)

// DateLayout is the format for last_verified.
const DateLayout = "2006-01-02"

// FrontMatter is the YAML header every living doc carries.
type FrontMatter struct {
	ID           string   `yaml:"id"`
	Title        string   `yaml:"title"`
	Type         string   `yaml:"type"`
	Summary      string   `yaml:"summary"`
	Tags         []string `yaml:"tags,omitempty"`
	Related      []string `yaml:"related,omitempty"`
	Sources      []string `yaml:"sources,omitempty"`
	LastVerified string   `yaml:"last_verified,omitempty"`
}

// Doc is one parsed Markdown doc.
type Doc struct {
	// Path is the absolute file path.
	Path string
	// Rel is the path relative to the project root, with forward slashes.
	Rel string
	// DocsRel is the path relative to the docs root, with forward slashes.
	DocsRel string
	Meta    FrontMatter
	Body    string
}

// Load reads one doc file. Front matter keys are strict, so a typo fails loudly
// instead of being ignored.
func Load(path string) (*Doc, error) {
	content, err := os.ReadFile(path) //nolint:gosec // path comes from the docs tree, not untrusted input
	if err != nil {
		return nil, fmt.Errorf("read doc: %w", err)
	}
	header, body, ok := frontmatter.Split(content)
	if !ok {
		return nil, fmt.Errorf("%s has no YAML front matter", path)
	}
	var meta FrontMatter
	decoder := yaml.NewDecoder(bytes.NewReader(header))
	decoder.KnownFields(true)
	if err := decoder.Decode(&meta); err != nil {
		return nil, fmt.Errorf("%s: parse front matter: %w", path, err)
	}
	return &Doc{Path: path, Meta: meta, Body: string(body)}, nil
}

// Section returns one section of the doc body, heading included.
func (d *Doc) Section(name string) (string, bool) {
	return markdown.Section(d.Body, name)
}

// ValidDate reports whether s is a date in DateLayout form.
func ValidDate(s string) bool {
	_, err := time.Parse(DateLayout, s)
	return err == nil
}

// titleOrFallback returns the doc title, then its id, then its relative path.
func (d *Doc) titleOrFallback() string {
	switch {
	case d.Meta.Title != "":
		return d.Meta.Title
	case d.Meta.ID != "":
		return d.Meta.ID
	default:
		return d.DocsRel
	}
}

// summaryOrFallback returns the summary or a placeholder for listings.
func (d *Doc) summaryOrFallback() string {
	if strings.TrimSpace(d.Meta.Summary) == "" {
		return "(no summary)"
	}
	return strings.TrimSpace(d.Meta.Summary)
}
