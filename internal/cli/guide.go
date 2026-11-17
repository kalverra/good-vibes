package cli

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/gitx"
	"github.com/kalverra/good-vibes/internal/templates"
)

func (c *command) guideCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "guide [skill]",
		Short: "Print the flow, or the rules for one skill",
		Long: "Prints the change flow, or the embedded skill for one skill. No project setup\n" +
			"is required. A skill may be bare or carry the gv- prefix. When the repo has\n" +
			"its own .agents/skills/gv-<skill>/SKILL.md, the guide names it and prints the\n" +
			"embedded rules below it.",
		Example: `good-vibes guide
good-vibes guide propose
good-vibes guide gv-propose
good-vibes guide configure`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			skill := ""
			if len(args) > 0 {
				skill = args[0]
			}
			return c.runGuide(skill)
		},
	}
}

// runGuide prints the flow overview or one skill's embedded skill. Outside a
// git repo it skips the repo override and bare notes, so it still works.
func (c *command) runGuide(skill string) error {
	skill = trimSkillPrefix(skill)
	body, err := guideBody(skill)
	if err != nil {
		return err
	}

	dir, dirErr := c.projectDir()
	inRepo := dirErr == nil && gitx.New(dir).IsRepo()
	if inRepo && skill != "" && hasRepoSkill(dir, skill) {
		path := filepath.Join(dir, ".agents", "skills", templates.SkillName(skill), "SKILL.md")
		writef(c.app.Stdout, "This repo has its own skill at %s. It takes precedence over the text below.\n\n",
			relative(dir, path))
	}

	writef(c.app.Stdout, "%s", body)

	if inRepo {
		if _, err := os.Stat(filepath.Join(dir, config.ProjectFile)); errors.Is(err, fs.ErrNotExist) {
			note, err := templates.Render(templates.TemplateBare, templates.Data{})
			if err != nil {
				return err
			}
			appendBareNote(c.app.Stdout, string(note))
		}
	}
	return nil
}

// appendBareNote adds the bare-repo note below the guide. An empty note adds
// nothing, so a bare repo that needs no warning reads like an initialized one.
func appendBareNote(w io.Writer, note string) {
	if text := strings.TrimSpace(note); text != "" {
		writef(w, "\n%s\n", text)
	}
}

// trimSkillPrefix accepts the name a harness shows next to the bare name, so
// agents that read `/gv-propose` can pass it straight to the guide.
func trimSkillPrefix(skill string) string {
	if trimmed, ok := strings.CutPrefix(skill, templates.SkillPrefix); ok && trimmed != "" {
		return trimmed
	}
	return skill
}

// hasRepoSkill reports whether the project has its own skill for a name. A repo
// skill takes precedence over the embedded one, so the hints stay quiet there.
func hasRepoSkill(dir, skill string) bool {
	_, err := os.Stat(filepath.Join(dir, ".agents", "skills", templates.SkillName(skill), "SKILL.md"))
	return err == nil
}

// guideBody renders the overview or one skill's rules without front matter.
func guideBody(skill string) ([]byte, error) {
	if skill == "" {
		return templates.Render(templates.TemplateAgents, templates.Data{Guide: true})
	}
	names := templates.SkillNames()
	if !slices.Contains(names, skill) {
		return nil, fmt.Errorf("unknown skill %q; valid skills: %s", skill, strings.Join(names, ", "))
	}
	return templates.SkillBody(skill)
}
