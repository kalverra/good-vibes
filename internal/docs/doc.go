// Package docs owns the living docs tree: front matter, doc types, lint,
// lookup, and the generated llms.txt map.
package docs

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/kalverra/good-vibes/internal/frontmatter"
	"github.com/kalverra/good-vibes/internal/markdown"
)

// ErrNoFrontMatter reports a doc with no YAML front matter block. The message
// carries no path, so a caller that prints a finding adds the relative path
// once instead of embedding an absolute one.
var ErrNoFrontMatter = errors.New("no YAML front matter")

// ErrMalformedFrontMatter reports a doc that opens a front matter block but
// never closes it. It is separate from ErrNoFrontMatter so adopt does not
// suggest a header that cannot be safely prepended.
var ErrMalformedFrontMatter = errors.New("malformed front matter: missing closing ---")

// FrontMatter is the YAML header every living doc carries. Covers names the
// code the doc describes: project-relative files or directories. Touched
// records historical code paths on decision docs, and Area and Replaces group
// and supersede decision docs. Closed, Tickets, and BuildsOn record a decision
// doc's close date, the tickets its proposal named, and the ADRs it builds on.
type FrontMatter struct {
	// ID is the stable identifier used by `docs get` and `related`.
	ID string `yaml:"id"`
	// Title is the human title.
	Title string `yaml:"title"`
	// Type is one of the configured doc types.
	Type string `yaml:"type"`
	// Summary is one sentence, used in `llms.txt` and `docs list`.
	Summary string `yaml:"summary"`
	// Area is the name of a declared `docs.areas` area; decision docs only.
	Area string `yaml:"area,omitempty"`
	// Covers lists project-relative files or directories the doc describes; a
	// directory covers every path under it.
	Covers []string `yaml:"covers,omitempty"`
	// Touched lists historical project-relative paths on `decision` docs; it is
	// not checked for disk existence.
	Touched []string `yaml:"touched,omitempty"`
	// Tags are free-form labels for `docs list --tag`.
	Tags []string `yaml:"tags,omitempty"`
	// Related lists ids of related docs; each must resolve on non-decision
	// docs.
	Related []string `yaml:"related,omitempty"`
	// Replaces lists decision doc ids this ADR replaces; each must be another
	// decision doc.
	Replaces []string `yaml:"replaces,omitempty"`
	// Closed is the UTC date the change closed, `YYYY-MM-DD`; `good-vibes done`
	// writes it.
	Closed string `yaml:"closed,omitempty"`
	// Tickets are `<system>:<key>` ticket references copied from the proposal;
	// decision docs only.
	Tickets []string `yaml:"tickets,omitempty"`
	// BuildsOn lists decision doc ids this ADR builds on, from the proposal's
	// `depends_on`; decision docs only.
	BuildsOn []string `yaml:"builds_on,omitempty"`
	// Breaking is one sentence on a breaking change: what broke and what to do;
	// decision docs only.
	Breaking string `yaml:"breaking,omitempty"`
	// Budget holds per-doc limits that replace the type's.
	Budget *Budget `yaml:"budget,omitempty"`
	// Generated marks a doc whose whole body is generator output. Lint allows
	// only its H1 outside a generated region and skips its budgets, and the
	// impact list skips it because the drift check already proves it true.
	Generated bool `yaml:"generated,omitempty"`
	// Handwritten records why a doc of a generate-first type has no generated
	// region. Lint reports it once the doc gains one.
	Handwritten string `yaml:"handwritten,omitempty"`
}

// Budget overrides one doc's type budget. Each cap that is set replaces the
// type's value for this doc; a cap set to 0 lifts it. ExtraFences adds to the
// type's allowed list. Reason is required, and lint reports an override the
// doc no longer needs.
type Budget struct {
	MaxLines            *int     `yaml:"max_lines,omitempty"`
	MaxSpansPer100Lines *int     `yaml:"max_spans_per_100_lines,omitempty"`
	ExtraFences         []string `yaml:"extra_fences,omitempty"`
	Reason              string   `yaml:"reason,omitempty"`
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
	// BodyLine is the 1-based file line where Body starts. Front matter and the
	// blank line after it are not body, so a body line maps to the file line an
	// editor opens. A Doc built without Load leaves it 0, and findings keep the
	// body's own numbers.
	BodyLine int
	// NoFrontMatter is true when a high-level doc has no YAML front matter block.
	NoFrontMatter bool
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
		if frontmatter.Opens(content) {
			return nil, ErrMalformedFrontMatter
		}
		return nil, ErrNoFrontMatter
	}
	return decodeDoc(path, content, header, body)
}

// LoadHighLevel reads one high-level doc file. Unlike Load, YAML front matter
// is optional: when absent, NoFrontMatter is true, Meta.Type is set to docType,
// Body holds the full file content, and BodyLine is 1. When front matter is
// present, it is decoded strictly like Load.
func LoadHighLevel(path, docType string) (*Doc, error) {
	content, err := os.ReadFile(path) //nolint:gosec // path comes from the docs tree, not untrusted input
	if err != nil {
		return nil, fmt.Errorf("read doc: %w", err)
	}
	header, body, ok := frontmatter.Split(content)
	if !ok {
		return &Doc{
			Path:          path,
			Meta:          FrontMatter{Type: docType},
			Body:          string(content),
			BodyLine:      1,
			NoFrontMatter: true,
		}, nil
	}
	return decodeDoc(path, content, header, body)
}

// ParseDoc parses a doc from bytes at rel, a project-relative slash path. It
// uses the same strict decoder as Load, so a front matter key this build does
// not know is an error. Rel is set on the returned doc and its path is left
// empty, because the bytes may come from a git revision rather than disk.
func ParseDoc(rel string, content []byte) (*Doc, error) {
	header, body, ok := frontmatter.Split(content)
	if !ok {
		if frontmatter.Opens(content) {
			return nil, ErrMalformedFrontMatter
		}
		return nil, ErrNoFrontMatter
	}
	doc, err := decodeDoc(rel, content, header, body)
	if err != nil {
		return nil, err
	}
	doc.Rel = rel
	return doc, nil
}

func decodeDoc(path string, content, header, body []byte) (*Doc, error) {
	var meta FrontMatter
	decoder := yaml.NewDecoder(bytes.NewReader(header))
	decoder.KnownFields(true)
	if err := decoder.Decode(&meta); err != nil {
		return nil, fmt.Errorf("parse front matter: %w", err)
	}
	// Split drops the header and the blank separator line, so counting the
	// newlines it dropped gives the file line of the first body line.
	bodyLine := 1 + strings.Count(string(content[:len(content)-len(body)]), "\n")
	return &Doc{
		Path:     path,
		Meta:     meta,
		Body:     string(body),
		BodyLine: bodyLine,
	}, nil
}

// Section returns one section of the doc body, heading included.
func (d *Doc) Section(name string) (string, bool) {
	return markdown.Section(d.Body, name)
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
