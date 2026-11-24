// Package lens loads the repo-owned lenses that add sections to proposals and
// designs and guidance to reviewers.
package lens

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/frontmatter"
	"github.com/kalverra/good-vibes/internal/markdown"
	"github.com/kalverra/good-vibes/internal/templates"
)

// htmlComment matches one closed HTML comment, across lines.
var htmlComment = regexp.MustCompile(`(?s)<!--.*?-->`)

// Stage is one point in the flow a lens applies to.
type Stage string

// The stages a lens may name.
const (
	StageProposal Stage = Stage(config.LensStageProposal)
	StageDesign   Stage = Stage(config.LensStageDesign)
	StageReview   Stage = Stage(config.LensStageReview)
)

// Lens is one configured lens with its guidance file loaded.
type Lens struct {
	Name string
	// Title is the level-two heading the scaffold writes.
	Title string
	// Guidance is the guidance file body with front matter dropped and space
	// trimmed.
	Guidance string
	// Stages lists where the lens applies.
	Stages []Stage
}

// Set is the loaded lenses in name order.
type Set struct{ lenses []Lens }

// New builds a Set from lenses made by hand. It sorts them by name so every
// stage lists them the same way.
func New(lenses ...Lens) Set {
	sorted := slices.Clone(lenses)
	slices.SortFunc(sorted, func(a, b Lens) int {
		return strings.Compare(a.Name, b.Name)
	})
	return Set{lenses: sorted}
}

// All returns the lenses in name order.
func (s Set) All() []Lens {
	return slices.Clone(s.lenses)
}

// Sections returns the scaffold sections for one stage, in name order. A stage
// with no lenses gives no sections.
func (s Set) Sections(stage Stage) []templates.LensSection {
	lenses := forStage(s.lenses, stage)
	sections := make([]templates.LensSection, 0, len(lenses))
	for _, item := range lenses {
		sections = append(sections, templates.LensSection{Title: item.Title, Guidance: item.Guidance})
	}
	return sections
}

// Gap is one lens section a change must fill. Missing means the section is
// absent; otherwise the section is there but holds no prose outside comments.
type Gap struct {
	Lens    Lens
	Missing bool
}

// Unfilled returns each lens for stage whose section in body is missing or
// holds only comments, in name order. An unclosed comment runs to the end of
// the section. A one-line "Not relevant: why" counts as filled.
func (s Set) Unfilled(stage Stage, body string) []Gap {
	var gaps []Gap
	for _, item := range forStage(s.lenses, stage) {
		section, ok := markdown.SectionBody(body, item.Title)
		switch {
		case !ok:
			gaps = append(gaps, Gap{Lens: item, Missing: true})
		case stripComments(section) == "":
			gaps = append(gaps, Gap{Lens: item})
		}
	}
	return gaps
}

// stripComments drops HTML comments so a section that only holds the
// scaffold's guidance still counts as empty. An unclosed comment runs to the
// end of the section.
func stripComments(body string) string {
	text := htmlComment.ReplaceAllString(body, "")
	if start := strings.Index(text, "<!--"); start >= 0 {
		text = text[:start]
	}
	return strings.TrimSpace(text)
}

// ReviewGuidance returns the "### Lens:" blocks for review-stage lenses, joined
// by blank lines, or "" when none apply.
func (s Set) ReviewGuidance() string {
	blocks := make([]string, 0, len(s.lenses))
	for _, item := range forStage(s.lenses, StageReview) {
		blocks = append(blocks, fmt.Sprintf(
			"### Lens: %s\n\nJudge the change against this lens. A point it fails is a `## Bad` issue.\n\n%s",
			item.Title,
			item.Guidance,
		))
	}
	return strings.Join(blocks, "\n\n")
}

// Load reads every configured lens, sorted by name so each stage lists them the
// same way. Guidance paths are project-relative unless they start with ~/ or
// are absolute. A missing or unusable guidance file stops the load.
func Load(projectDir string, cfg config.Config) (Set, error) {
	names := make([]string, 0, len(cfg.Lenses))
	for name := range cfg.Lenses {
		names = append(names, name)
	}
	slices.Sort(names)
	lenses := make([]Lens, 0, len(names))
	for _, name := range names {
		entry := cfg.Lenses[name]
		guidance, err := readGuidance(projectDir, entry.Guidance)
		if err != nil {
			return Set{}, fmt.Errorf("lens %q: %w", name, err)
		}
		stages := make([]Stage, 0, len(entry.StagesOrDefault()))
		for _, stage := range entry.StagesOrDefault() {
			stages = append(stages, Stage(stage))
		}
		lenses = append(lenses, Lens{
			Name:     name,
			Title:    entry.Title,
			Guidance: guidance,
			Stages:   stages,
		})
	}
	return New(lenses...), nil
}

// forStage returns the lenses that apply to one stage, in their loaded order.
func forStage(lenses []Lens, stage Stage) []Lens {
	var out []Lens
	for _, item := range lenses {
		if slices.Contains(item.Stages, stage) {
			out = append(out, item)
		}
	}
	return out
}

// readGuidance reads one guidance file and returns its body. Front matter is
// dropped because it describes the file, not the lens.
func readGuidance(projectDir, guidance string) (string, error) {
	path, err := resolvePath(projectDir, guidance)
	if err != nil {
		return "", err
	}
	content, err := os.ReadFile(path) //nolint:gosec // the path comes from project config
	if err != nil {
		return "", fmt.Errorf("read guidance %s: %w", guidance, err)
	}
	body := content
	if _, after, ok := frontmatter.Split(content); ok {
		body = after
	}
	text := strings.TrimSpace(string(body))
	switch {
	case text == "":
		return "", fmt.Errorf("guidance %s is empty", guidance)
	case strings.Contains(text, "-->"):
		return "", fmt.Errorf(
			"guidance %s contains %q, which would end the scaffold comment",
			guidance,
			"-->",
		)
	}
	return text, nil
}

// resolvePath turns a guidance path into a filesystem path. A path under ~/
// resolves against the home folder; every other relative path resolves against
// the project.
func resolvePath(projectDir, guidance string) (string, error) {
	if guidance == "~" || strings.HasPrefix(guidance, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("find home folder for %s: %w", guidance, err)
		}
		if guidance == "~" {
			return home, nil
		}
		return filepath.Join(home, strings.TrimPrefix(guidance, "~/")), nil
	}
	if filepath.IsAbs(guidance) {
		return guidance, nil
	}
	return filepath.Join(projectDir, guidance), nil
}
