package cli

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/templates"
)

// userSkillDirs maps a harness to its user-level skills folder, relative to
// home. Each path comes from the harness's own docs:
//   - claude: https://code.claude.com/docs/en/skills (Personal, ~/.claude/skills)
//   - codex: https://developers.openai.com/codex/skills (User, $HOME/.agents/skills;
//     ~/.codex/skills is the legacy location)
//   - opencode: https://opencode.ai/docs/skills/ (Global, ~/.config/opencode/skills)
//   - agy: https://antigravity.google/docs/skills/ (Global, ~/.gemini/config/skills)
//
// OpenCode also reads ~/.claude/skills and ~/.agents/skills for compatibility.
// The table uses its own global folder so one install does not double-write
// another harness's stubs. A harness whose docs do not name a folder stays out
// of the table, and --dir remains the escape hatch.
var userSkillDirs = map[string]string{
	"claude":   ".claude/skills",
	"codex":    ".agents/skills",
	"opencode": ".config/opencode/skills",
	"agy":      ".gemini/config/skills",
}

func (c *command) skillsCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "skills",
		Short: "Install or remove user-level skill stubs",
		Long: "Installs thin skill stubs into a harness's user-level skills folder. A stub\n" +
			"tells an agent to run `good-vibes guide <skill>`, so agents can find the flow\n" +
			"in a repo that has not run init. Install and remove touch only files that\n" +
			"carry the good-vibes managed marker.",
	}
	cmd.AddCommand(c.skillsInstallCmd(), c.skillsRemoveCmd())
	return cmd
}

func (c *command) skillsInstallCmd() *cobra.Command {
	var harnesses []string
	var dir string
	var force bool
	cmd := &cobra.Command{
		Use:   "install",
		Short: "Write managed skill stubs into your harness folders",
		Long: "Writes gv-<skill>/SKILL.md for every embedded skill into each selected\n" +
			"harness folder. With no --harness, it installs for every harness whose user\n" +
			"folder already exists. --dir writes into an explicit skills folder instead. A\n" +
			"file without the managed marker is left alone unless --force is set. A marked\n" +
			"good-vibes-<step> stub from an older install is removed.",
		Example: `good-vibes skills install
good-vibes skills install --harness claude,codex
good-vibes skills install --dir ~/.config/my-harness/skills`,
		Args: cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			return c.runSkills(harnesses, dir, force, true)
		},
	}
	cmd.Flags().StringSliceVar(&harnesses, "harness", nil,
		"install for this harness; supported: "+strings.Join(skillHarnessNames(), ", "))
	cmd.Flags().StringVar(&dir, "dir", "", "install into this skills folder instead of a harness folder")
	cmd.Flags().BoolVar(&force, "force", false, "overwrite files without the good-vibes managed marker")
	return cmd
}

func (c *command) skillsRemoveCmd() *cobra.Command {
	var harnesses []string
	var dir string
	cmd := &cobra.Command{
		Use:   "remove",
		Short: "Remove the managed skill stubs you installed",
		Long: "Deletes gv-<skill>/SKILL.md from each selected harness folder and\n" +
			"prunes the empty stub folders. A marked good-vibes-<step> stub from an older\n" +
			"install is removed too. Files without the managed marker are left alone and\n" +
			"reported.",
		Example: `good-vibes skills remove
good-vibes skills remove --harness claude
good-vibes skills remove --dir ~/.config/my-harness/skills`,
		Args: cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			return c.runSkills(harnesses, dir, false, false)
		},
	}
	cmd.Flags().StringSliceVar(&harnesses, "harness", nil,
		"remove from this harness; supported: "+strings.Join(skillHarnessNames(), ", "))
	cmd.Flags().StringVar(&dir, "dir", "", "remove from this skills folder instead of a harness folder")
	return cmd
}

// runSkills installs or removes every embedded skill's stub under each selected
// root.
func (c *command) runSkills(harnesses []string, dir string, force, install bool) error {
	roots, home, err := c.skillRoots(harnesses, dir)
	if err != nil {
		return err
	}
	for _, root := range roots {
		for _, skill := range templates.SkillNames() {
			legacy := filepath.Join(root, templates.LegacyStubName(skill), "SKILL.md")
			if err := removeLegacyStub(c.app.Stdout, legacy, displaySkillPath(home, legacy)); err != nil {
				return err
			}
			path := filepath.Join(root, templates.SkillName(skill), "SKILL.md")
			shown := displaySkillPath(home, path)
			if install {
				if err := installStub(c.app.Stdout, path, shown, skill, force); err != nil {
					return err
				}
				continue
			}
			if err := removeStub(c.app.Stdout, path, shown); err != nil {
				return err
			}
		}
	}
	return nil
}

// skillRoots resolves the skills folders to change. --dir wins alone; without
// it, the selected harnesses map to folders under home. No --harness means
// every harness whose user folder already exists. The returned home is empty
// for an explicit --dir, so output shows the path the person gave.
func (c *command) skillRoots(harnesses []string, dir string) ([]string, string, error) {
	if dir != "" && len(harnesses) > 0 {
		return nil, "", errors.New("pass either --harness or --dir, not both")
	}
	if dir != "" {
		root, err := c.absSkillsDir(dir)
		if err != nil {
			return nil, "", err
		}
		return []string{root}, "", nil
	}

	home, err := c.app.Home()
	if err != nil {
		return nil, "", err
	}
	names := harnesses
	if len(names) == 0 {
		for _, name := range skillHarnessNames() {
			info, err := os.Stat(filepath.Join(home, filepath.FromSlash(userSkillDirs[name])))
			if err == nil && info.IsDir() {
				names = append(names, name)
			}
		}
		if len(names) == 0 {
			return nil, "", fmt.Errorf(
				"no harness skill folders found under %s; pass --harness (%s) or --dir",
				home,
				strings.Join(skillHarnessNames(), ", "),
			)
		}
	}

	var roots []string
	seen := make(map[string]bool, len(names))
	for _, name := range names {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		rel, ok := userSkillDirs[name]
		if !ok {
			return nil, "", fmt.Errorf(
				"unknown harness %q; supported: %s",
				name,
				strings.Join(skillHarnessNames(), ", "),
			)
		}
		root := filepath.Join(home, filepath.FromSlash(rel))
		if seen[root] {
			continue
		}
		seen[root] = true
		roots = append(roots, root)
	}
	if len(roots) == 0 {
		return nil, "", errors.New("no harness selected")
	}
	return roots, home, nil
}

// absSkillsDir resolves --dir. "~" expands to home, and a relative path is
// relative to the working directory, not the project.
func (c *command) absSkillsDir(dir string) (string, error) {
	if dir == "~" || strings.HasPrefix(dir, "~/") {
		home, err := c.app.Home()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(home, strings.TrimPrefix(strings.TrimPrefix(dir, "~"), "/"))
	}
	if filepath.IsAbs(dir) {
		return filepath.Clean(dir), nil
	}
	wd, err := c.app.Getwd()
	if err != nil {
		return "", fmt.Errorf("find working directory: %w", err)
	}
	return filepath.Join(wd, dir), nil
}

// displaySkillPath shows a path under home with a leading "~", so output
// stays short. A path from an explicit --dir prints as its resolved absolute path.
func displaySkillPath(home, path string) string {
	if home == "" {
		return path
	}
	rel, err := filepath.Rel(home, path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return path
	}
	return filepath.Join("~", rel)
}

// skillHarnessNames lists the supported harnesses, sorted for stable output.
func skillHarnessNames() []string {
	names := make([]string, 0, len(userSkillDirs))
	for name := range userSkillDirs {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

// stubState says whether a stub file is absent, managed by good-vibes, or
// someone else's file.
type stubState int

const (
	stubMissing stubState = iota
	stubManaged
	stubForeign
)

// stubStateAt reads path and classifies it by the managed marker.
func stubStateAt(path string) (stubState, []byte, error) {
	content, err := os.ReadFile(path) //nolint:gosec // user skill file
	if errors.Is(err, fs.ErrNotExist) {
		return stubMissing, nil, nil
	}
	if err != nil {
		return stubMissing, nil, fmt.Errorf("read %s: %w", path, err)
	}
	if bytes.Contains(content, []byte(templates.StubMarker)) {
		return stubManaged, content, nil
	}
	return stubForeign, content, nil
}

// installStub writes one stub, refreshing it only when the existing file is
// ours or --force says to replace a foreign file.
func installStub(out io.Writer, path, shown, skill string, force bool) error {
	content, err := templates.StubSkill(skill)
	if err != nil {
		return err
	}
	state, existing, err := stubStateAt(path)
	if err != nil {
		return err
	}
	switch state {
	case stubMissing:
		if err := writeStub(path, content); err != nil {
			return err
		}
		writef(out, "created  %s\n", shown)
	case stubForeign:
		if !force {
			writef(out, "skipped  %s (not managed by good-vibes)\n", shown)
			return nil
		}
		if err := writeStub(path, content); err != nil {
			return err
		}
		writef(out, "replaced %s (not managed)\n", shown)
	case stubManaged:
		if bytes.Equal(existing, content) {
			writef(out, "unchanged %s\n", shown)
			return nil
		}
		if err := writeStub(path, content); err != nil {
			return err
		}
		writef(out, "updated  %s\n", shown)
	}
	return nil
}

// removeStub deletes a managed stub and prunes its folder when empty. A
// foreign file stays and is reported.
func removeStub(out io.Writer, path, shown string) error {
	state, _, err := stubStateAt(path)
	if err != nil {
		return err
	}
	switch state {
	case stubMissing:
		pruneEmptyDir(filepath.Dir(path))
		return nil
	case stubForeign:
		writef(out, "skipped  %s (not managed by good-vibes)\n", shown)
		return nil
	case stubManaged:
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("remove %s: %w", shown, err)
		}
		pruneEmptyDir(filepath.Dir(path))
		writef(out, "removed  %s\n", shown)
	}
	return nil
}

func writeStub(path string, content []byte) error {
	if err := fsx.WriteFile(path, content); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}

// pruneEmptyDir removes a stub folder only when it holds no files, so a person
// who added something of their own keeps it.
func pruneEmptyDir(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) > 0 {
		return
	}
	_ = os.Remove(dir)
}
