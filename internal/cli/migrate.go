package cli

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/kalverra/good-vibes/internal/frontmatter"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/templates"
)

// linkHarnesses are the harnesses init links skills into. A migration drops the
// matching old links for each of them.
var linkHarnesses = []string{claudeHarness}

// migrateSkills moves the skills an older init wrote as .agents/skills/<step>
// to .agents/skills/gv-<step>. It only moves a folder whose front matter names
// the step, so someone else's skill is never deleted. The harness links that
// pointed at a moved folder go with it.
func (w *initWriter) migrateSkills() error {
	for _, step := range templates.SkillNames() {
		if err := w.migrateSkill(step); err != nil {
			return err
		}
	}
	return nil
}

// migrateSkill moves one step's old repo skill and its harness links.
func (w *initWriter) migrateSkill(step string) error {
	skillsRoot := filepath.Join(w.dir, ".agents", "skills")
	oldPath := filepath.Join(skillsRoot, step)
	info, err := os.Lstat(oldPath)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("check %s: %w", relative(w.dir, oldPath), err)
	}
	if !info.IsDir() {
		// A symlinked or non-folder entry is not what init wrote.
		return nil
	}
	oldFile := filepath.Join(oldPath, "SKILL.md")
	content, err := os.ReadFile(oldFile) //nolint:gosec // project file
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read %s: %w", relative(w.dir, oldFile), err)
	}
	if name, ok := skillFrontMatterName(content); !ok || name != step {
		writef(w.out, "left     %s (not a good-vibes skill)\n", relative(w.dir, oldPath))
		return nil
	}

	newPath := filepath.Join(skillsRoot, templates.SkillName(step))
	if _, err := os.Lstat(newPath); err == nil {
		writef(w.out, "warning  %s and %s both exist; left both\n",
			relative(w.dir, oldPath), relative(w.dir, newPath))
		return nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("check %s: %w", newPath, err)
	}

	renamed, ok := renameSkillFrontMatter(content, templates.SkillName(step))
	if !ok {
		// skillFrontMatterName found the name, so the rewrite cannot miss it.
		return fmt.Errorf("rewrite the name in %s: no name field", relative(w.dir, oldFile))
	}
	if err := os.Rename(oldPath, newPath); err != nil {
		return fmt.Errorf("move %s: %w", relative(w.dir, oldPath), err)
	}
	if err := fsx.WriteFile(filepath.Join(newPath, "SKILL.md"), renamed); err != nil {
		return fmt.Errorf("write %s: %w", relative(w.dir, filepath.Join(newPath, "SKILL.md")), err)
	}
	writef(w.out, "moved    %s -> %s (check its text for old skill names)\n",
		relative(w.dir, oldPath), relative(w.dir, newPath))

	for _, harness := range linkHarnesses {
		if err := w.migrateSkillLink(harness, step, oldPath, content); err != nil {
			return err
		}
	}
	return nil
}

// migrateSkillLink drops one old harness link and writes the new one. A link
// counts as ours when it is a symlink to the old repo folder or a copy that
// matches the old skill byte for byte. Anything else stays and is reported.
func (w *initWriter) migrateSkillLink(harness, step, oldPath string, oldContent []byte) error {
	root := filepath.Join(w.dir, "."+harness, "skills")
	oldLink := filepath.Join(root, step)
	info, err := os.Lstat(oldLink)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("check %s: %w", oldLink, err)
	}
	shown := relative(w.dir, oldLink)
	own, err := ownsLegacyLink(oldLink, info, oldPath, oldContent)
	if err != nil {
		return err
	}
	if !own {
		writef(w.out, "left     %s (not the skill good-vibes moved)\n", shown)
		return nil
	}
	if err := os.RemoveAll(oldLink); err != nil {
		return fmt.Errorf("remove %s: %w", shown, err)
	}
	writef(w.out, "removed  %s (old name)\n", shown)

	newLink := filepath.Join(root, templates.SkillName(step))
	if _, err := os.Lstat(newLink); err == nil && !w.force {
		writef(w.out, "skipped  %s (exists)\n", relative(w.dir, newLink))
		return nil
	} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("check %s: %w", newLink, err)
	}
	source := filepath.Join(w.dir, ".agents", "skills", templates.SkillName(step))
	return w.linkOrCopy(source, newLink, step)
}

// ownsLegacyLink reports whether a harness entry is a link or copy of the old
// repo skill that this run moved.
func ownsLegacyLink(link string, info os.FileInfo, oldPath string, oldContent []byte) (bool, error) {
	if info.Mode()&os.ModeSymlink != 0 {
		target, err := os.Readlink(link)
		if err != nil {
			return false, fmt.Errorf("read link %s: %w", link, err)
		}
		if !filepath.IsAbs(target) {
			target = filepath.Join(filepath.Dir(link), target)
		}
		return filepath.Clean(target) == filepath.Clean(oldPath), nil
	}
	if !info.IsDir() {
		return false, nil
	}
	content, err := os.ReadFile(filepath.Join(link, "SKILL.md")) //nolint:gosec // project file
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read %s: %w", link, err)
	}
	return bytes.Equal(content, oldContent), nil
}

// skillFrontMatterName reads the name field from a skill's front matter.
func skillFrontMatterName(content []byte) (string, bool) {
	header, _, ok := frontmatter.Split(content)
	if !ok {
		return "", false
	}
	var meta struct {
		Name string `yaml:"name"`
	}
	if err := yaml.Unmarshal(header, &meta); err != nil {
		return "", false
	}
	name := strings.TrimSpace(meta.Name)
	return name, name != ""
}

// renameSkillFrontMatter changes only the name value and leaves the rest of
// the file alone, so a hand-edited skill keeps its edits.
func renameSkillFrontMatter(content []byte, name string) ([]byte, bool) {
	header, body, ok := frontmatter.Split(content)
	if !ok {
		return nil, false
	}
	lines := strings.Split(string(header), "\n")
	for i, line := range lines {
		key, _, found := strings.Cut(line, ":")
		if !found || key != "name" {
			continue
		}
		lines[i] = "name: " + name
		return frontmatter.Join([]byte(strings.Join(lines, "\n")), body), true
	}
	return nil, false
}

// removeLegacyStub deletes the marked good-vibes-<step> stub an older install
// wrote and prunes its folder. A file without the marker stays and is
// reported.
func removeLegacyStub(out io.Writer, path, shown string) error {
	state, _, err := stubStateAt(path)
	if err != nil {
		return err
	}
	switch state {
	case stubMissing:
		pruneEmptyDir(filepath.Dir(path))
	case stubForeign:
		writef(out, "skipped  %s (not managed by good-vibes)\n", shown)
	case stubManaged:
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("remove %s: %w", shown, err)
		}
		pruneEmptyDir(filepath.Dir(path))
		writef(out, "removed  %s (old name)\n", shown)
	}
	return nil
}
