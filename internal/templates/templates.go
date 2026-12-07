// Package templates holds the embedded templates, skills, and starter files
// that good-vibes writes into a project.
package templates

import (
	"bytes"
	"embed"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
	"text/template"

	"gopkg.in/yaml.v3"

	"github.com/kalverra/good-vibes/internal/frontmatter"
)

// Data fills the placeholders in a template. Static templates ignore it.
type Data struct {
	// Title is the human title of the change or doc.
	Title string
	// Slug is the change slug.
	Slug string
	// ID is the doc id.
	ID string
	// Type is the doc type name.
	Type string
	// Date is the creation date in docs.DateLayout form.
	Date string
	// MinVersion is the minor floor init writes as min_version. Empty leaves
	// the commented example in the starter config.
	MinVersion string
	// DependsOn is the change slugs a proposal waits on. An empty list omits
	// the depends_on key from the front matter.
	DependsOn []string
	// Tickets is the ticket references the change links to. An empty list omits
	// the tickets key from the front matter.
	Tickets []string
	// Amends is the high-level docs the change may edit. An empty list omits
	// the amends key from the front matter.
	Amends []string
	// Area is the declared docs area the ADR belongs to. Empty omits the key.
	Area string
	// Replaces names the closed changes whose ADRs this change supersedes. An
	// empty list omits the replaces key from the front matter.
	Replaces []string
	// Breaking is one sentence naming the break and what to do about it. Empty
	// omits the breaking key from the front matter.
	Breaking string
	// Guide points the flow at `good-vibes guide` instead of repo skills.
	Guide bool
	// Lenses are the repo-owned sections the scaffold adds, in name order. An
	// empty list leaves the template output untouched.
	Lenses []LensSection
	// ProposalHints maps a proposal section heading to the plain question the
	// scaffold writes under it.
	ProposalHints map[string]string
	// DesignHints maps a design section heading to the plain question the
	// scaffold writes under it.
	DesignHints map[string]string
}

// ProposalHint returns the scaffold hint for a proposal section.
func (d Data) ProposalHint(section string) string {
	return d.ProposalHints[section]
}

// DesignHint returns the scaffold hint for a design section.
func (d Data) DesignHint(section string) string {
	return d.DesignHints[section]
}

// LensSection is one scaffolded lens: its level-two heading and the guidance
// the section's HTML comment holds.
type LensSection struct {
	Title    string
	Guidance string
}

// skillMeta is the front matter good-vibes reads from a skill.
type skillMeta struct {
	Name        string `yaml:"name"`
	Description string `yaml:"description"`
}

// Names of the embedded templates.
const (
	TemplateProposal = "proposal.md"
	TemplateDesign   = "design.md"
	TemplateAgents   = "agents.md"
	TemplateConfig   = "config.toml"
	TemplateRumdl    = "rumdl.toml"
	TemplateBare     = "guide/bare.md"
	// TemplateReviewStandards is the built-in standards every reviewer
	// applies unless config replaces or extends them.
	TemplateReviewStandards = "review/standards.md"
	// TemplateReview is the starter REVIEW.md init writes for a repo's own
	// review rules.
	TemplateReview = "review/REVIEW.md"
)

// StubMarker identifies a stub file good-vibes owns. Install and remove touch
// only files that carry it.
const StubMarker = "<!-- Managed by `good-vibes skills install`. Do not edit. -->"

//go:embed all:files
var files embed.FS

// funcs are template helpers. `yaml` quotes a value so front matter survives
// titles with colons or quotes.
var funcs = template.FuncMap{
	"yaml": func(value any) (string, error) {
		encoded, err := yaml.Marshal(value)
		if err != nil {
			return "", fmt.Errorf("encode template value: %w", err)
		}
		return strings.TrimSuffix(string(encoded), "\n"), nil
	},
	"join": strings.Join,
}

// File returns the embedded file at name without expanding it as a template.
// It is for static text such as the built-in review standards.
func File(name string) ([]byte, error) {
	raw, err := fs.ReadFile(files, path.Join("files", name))
	if err != nil {
		return nil, fmt.Errorf("template %s: %w", name, err)
	}
	return raw, nil
}

// Render returns the named template with data applied. Names are paths under
// the embedded files folder, for example "skills/propose/SKILL.md".
func Render(name string, data Data) ([]byte, error) {
	raw, err := fs.ReadFile(files, path.Join("files", name))
	if err != nil {
		return nil, fmt.Errorf("template %s: %w", name, err)
	}
	tmpl, err := template.New(name).Funcs(funcs).Option("missingkey=error").Parse(string(raw))
	if err != nil {
		return nil, fmt.Errorf("parse template %s: %w", name, err)
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return nil, fmt.Errorf("render template %s: %w", name, err)
	}
	return buf.Bytes(), nil
}

// TitleFromSlug turns "rate-limit-api" into "Rate Limit Api".
func TitleFromSlug(slug string) string {
	words := strings.Split(slug, "-")
	for i, word := range words {
		if word == "" {
			continue
		}
		words[i] = strings.ToUpper(word[:1]) + word[1:]
	}
	return strings.Join(words, " ")
}

// HighLevelStarter renders the configured starter for one high-level doc. Init
// writes it and the guard compares against it, so the two cannot disagree.
func HighLevelStarter(name, templateName string) ([]byte, error) {
	return Render(templateName, Data{
		ID:    name,
		Title: TitleFromSlug(name),
		Type:  name,
	})
}

// Names lists every embedded template.
func Names() []string {
	var names []string
	err := fs.WalkDir(files, "files", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		names = append(names, strings.TrimPrefix(name, "files/"))
		return nil
	})
	if err != nil {
		// The embed is fixed at build time, so walking it cannot fail.
		panic(fmt.Sprintf("walk embedded templates: %v", err))
	}
	slices.Sort(names)
	return names
}

// SkillNames lists the embedded skills, sorted.
func SkillNames() []string {
	var names []string
	for _, name := range Names() {
		rest, ok := strings.CutPrefix(name, "skills/")
		if !ok || !strings.HasSuffix(rest, "/SKILL.md") {
			continue
		}
		names = append(names, strings.TrimSuffix(rest, "/SKILL.md"))
	}
	slices.Sort(names)
	return names
}

// SkillFile is the embedded path of one skill file.
func SkillFile(skill string) string {
	return "skills/" + skill + "/SKILL.md"
}

// SkillBody is the skill text without its front matter.
func SkillBody(skill string) ([]byte, error) {
	content, err := Render(SkillFile(skill), Data{})
	if err != nil {
		return nil, err
	}
	_, body, ok := frontmatter.Split(content)
	if !ok {
		return nil, fmt.Errorf("skill %s has no front matter", skill)
	}
	return body, nil
}

// SkillDescription is the trigger description from the skill's front matter.
func SkillDescription(skill string) (string, error) {
	content, err := Render(SkillFile(skill), Data{})
	if err != nil {
		return "", err
	}
	header, _, ok := frontmatter.Split(content)
	if !ok {
		return "", fmt.Errorf("skill %s has no front matter", skill)
	}
	var meta skillMeta
	if err := yaml.Unmarshal(header, &meta); err != nil {
		return "", fmt.Errorf("read skill %s front matter: %w", skill, err)
	}
	description := strings.TrimSpace(meta.Description)
	if description == "" {
		return "", fmt.Errorf("skill %s has no description", skill)
	}
	return description, nil
}

// SkillPrefix marks a skill as good-vibes'. Harnesses show and load this name.
const SkillPrefix = "gv-"

// SkillName is the harness-facing name of a step: "gv-" + step.
func SkillName(step string) string {
	return SkillPrefix + step
}

// LegacyStubName is the old user-level stub name, "good-vibes-" + step. Install
// and remove clean it up.
func LegacyStubName(step string) string {
	return "good-vibes-" + step
}

// StubSkill renders the user-level stub for one step. It carries a managed
// marker so install and remove touch only files they wrote.
func StubSkill(skill string) ([]byte, error) {
	description, err := SkillDescription(skill)
	if err != nil {
		return nil, err
	}
	header, err := yaml.Marshal(skillMeta{Name: SkillName(skill), Description: description})
	if err != nil {
		return nil, fmt.Errorf("render stub for %s: %w", skill, err)
	}
	body := fmt.Sprintf(
		"%s\n\nRun `good-vibes guide %s` and follow its output. If this repo has "+
			"`.agents/skills/%s/SKILL.md`, read that\ninstead: the repo's own rules win.\n",
		StubMarker,
		SkillName(skill),
		SkillName(skill),
	)
	return frontmatter.Join(header, []byte(body)), nil
}

// DocFile is the embedded path of a doc type template, for example "runbook.md".
func DocFile(name string) string {
	return "docs/" + name
}
