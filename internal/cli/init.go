package cli

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/templates"
)

// claudeHarness links skills into .claude/skills.
const claudeHarness = "claude"

// initWriter writes files while reporting what it created or skipped.
type initWriter struct {
	out   io.Writer
	dir   string
	force bool
}

func (c *command) initCmd() *cobra.Command {
	var harnesses []string
	var force bool
	cmd := &cobra.Command{
		Use:   "init",
		Short: "Set up good-vibes in a repository",
		Long: "Writes good-vibes.toml, AGENTS.md, the agent skills, and the changes and\n" +
			"docs folders. Existing files are left alone unless --force is set.",
		Args: cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			return c.runInit(harnesses, force)
		},
	}
	cmd.Flags().StringSliceVar(&harnesses, "harness", nil,
		"also link skills for this harness; supported: "+claudeHarness)
	cmd.Flags().BoolVar(&force, "force", false, "overwrite files that already exist")
	return cmd
}

// runInit writes the starter project files.
func (c *command) runInit(harnesses []string, force bool) error {
	if err := validateHarnesses(harnesses); err != nil {
		return err
	}
	loaded, dir, err := c.load()
	if err != nil {
		return err
	}
	if err := fsx.MkdirAll(dir); err != nil {
		return fmt.Errorf("create %s: %w", dir, err)
	}

	w := &initWriter{out: c.app.Stdout, dir: dir, force: force}
	cfg := loaded.Config
	if err := w.writeFile(filepath.Join(dir, config.ProjectFile), templates.TemplateConfig); err != nil {
		return err
	}
	if err := w.writeFile(filepath.Join(dir, "AGENTS.md"), templates.TemplateAgents); err != nil {
		return err
	}
	if err := w.writeSkills(); err != nil {
		return err
	}
	if len(harnesses) > 0 {
		if err := w.linkSkills(claudeHarness); err != nil {
			return err
		}
	}
	if err := w.keepDir(filepath.Join(cfg.ChangesDir(dir), "archive")); err != nil {
		return err
	}
	if err := w.keepDir(cfg.ChangesDir(dir)); err != nil {
		return err
	}
	if err := w.keepDir(cfg.DocsDir(dir)); err != nil {
		return err
	}
	for _, name := range cfg.DocTypeNames() {
		if err := w.keepDir(filepath.Join(cfg.DocsDir(dir), cfg.Docs.Types[name].Dir)); err != nil {
			return err
		}
	}

	writef(w.out, "\ngood-vibes is set up. Next: good-vibes propose <slug>\n")
	return nil
}

// validateHarnesses rejects harness names this release cannot link.
func validateHarnesses(harnesses []string) error {
	for _, name := range harnesses {
		if name != claudeHarness {
			return fmt.Errorf("unsupported harness %q: supported harnesses are %s", name, claudeHarness)
		}
	}
	return nil
}

// writeSkills writes every embedded skill under .agents/skills.
func (w *initWriter) writeSkills() error {
	for _, skill := range templates.SkillNames() {
		content, err := templates.Render(templates.SkillFile(skill), templates.Data{})
		if err != nil {
			return err
		}
		path := filepath.Join(w.dir, ".agents", "skills", skill, "SKILL.md")
		if err := w.writeFileBytes(path, content); err != nil {
			return err
		}
	}
	return nil
}

// linkSkills symlinks each skill folder into the harness folder, falling back
// to a copy where symlinks do not work.
func (w *initWriter) linkSkills(harness string) error {
	targetRoot := filepath.Join(w.dir, "."+harness, "skills")
	for _, skill := range templates.SkillNames() {
		source := filepath.Join(w.dir, ".agents", "skills", skill)
		link := filepath.Join(targetRoot, skill)
		if err := w.linkOrCopy(source, link, skill); err != nil {
			return err
		}
	}
	return nil
}

// linkOrCopy creates a relative symlink, or a copied skill folder on failure.
func (w *initWriter) linkOrCopy(source, link, skill string) error {
	rel := relative(w.dir, link)
	if _, err := os.Lstat(link); err == nil {
		if !w.force {
			writef(w.out, "skipped  %s (exists)\n", rel)
			return nil
		}
		if err := os.RemoveAll(link); err != nil {
			return fmt.Errorf("replace %s: %w", link, err)
		}
	}
	if err := fsx.MkdirAll(filepath.Dir(link)); err != nil {
		return fmt.Errorf("create %s: %w", filepath.Dir(link), err)
	}
	relTarget, err := filepath.Rel(filepath.Dir(link), source)
	if err == nil && os.Symlink(relTarget, link) == nil {
		writef(w.out, "linked   %s -> %s\n", rel, relTarget)
		return nil
	}

	content, err := templates.Render(templates.SkillFile(skill), templates.Data{})
	if err != nil {
		return err
	}
	if err := fsx.MkdirAll(link); err != nil {
		return fmt.Errorf("create %s: %w", link, err)
	}
	if err := fsx.WriteFile(filepath.Join(link, "SKILL.md"), content); err != nil {
		return fmt.Errorf("write %s: %w", link, err)
	}
	writef(w.out, "copied   %s (symlink failed)\n", rel)
	return nil
}

// writeFile renders and writes one template.
func (w *initWriter) writeFile(path, templateName string) error {
	content, err := templates.Render(templateName, templates.Data{})
	if err != nil {
		return err
	}
	return w.writeFileBytes(path, content)
}

// writeFileBytes writes a file unless it exists and force is not set.
func (w *initWriter) writeFileBytes(path string, content []byte) error {
	rel := relative(w.dir, path)
	if _, err := os.Lstat(path); err == nil && !w.force {
		writef(w.out, "skipped  %s (exists)\n", rel)
		return nil
	} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("check %s: %w", path, err)
	}
	if err := fsx.MkdirAll(filepath.Dir(path)); err != nil {
		return fmt.Errorf("create %s: %w", filepath.Dir(path), err)
	}
	if err := fsx.WriteFile(path, content); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	writef(w.out, "created  %s\n", rel)
	return nil
}

// keepDir creates a folder and adds a .gitkeep when it is empty, so the
// structure survives its first commit.
func (w *initWriter) keepDir(path string) error {
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		if err := fsx.MkdirAll(path); err != nil {
			return fmt.Errorf("create %s: %w", path, err)
		}
		writef(w.out, "created  %s%s\n", relative(w.dir, path), string(filepath.Separator))
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	if len(entries) > 0 {
		return nil
	}
	return w.writeFileBytes(filepath.Join(path, ".gitkeep"), []byte("\n"))
}
