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

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/templates"
)

// claudeHarness links skills into .claude/skills.
const claudeHarness = "claude"

// init owns only the block between these markers in AGENTS.md. Hand-written
// instructions outside it survive every run, including --force.
const (
	agentsFile       = "AGENTS.md"
	agentsBlockBegin = "<!-- good-vibes:begin -->"
	agentsBlockEnd   = "<!-- good-vibes:end -->"
	agentsNotice     = "<!-- Managed by `good-vibes init`. Edits inside this block are overwritten. -->"
)

// initWriter writes files while reporting what it created or skipped.
type initWriter struct {
	out   io.Writer
	dir   string
	force bool
}

func (c *command) initCmd() *cobra.Command {
	var harnesses []string
	var site string
	var force bool
	cmd := &cobra.Command{
		Use:   "init",
		Short: "Set up good-vibes in a repository",
		Long: "Writes good-vibes.toml, AGENTS.md, the agent skills, the high-level docs, and\n" +
			"the changes and docs folders. Existing files are skipped unless --force is set.\n" +
			"AGENTS.md is never overwritten: init only refreshes its managed block.",
		Example: `good-vibes init
good-vibes init --harness claude --site mkdocs
good-vibes init --force`,
		Args: cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			return c.runInit(harnesses, site, force)
		},
	}
	cmd.Flags().StringSliceVar(&harnesses, "harness", nil,
		"also link skills for this harness; supported: "+claudeHarness)
	cmd.Flags().StringVar(&site, "site", "",
		"also write a docs site starter; supported: "+strings.Join(templates.SiteNames(), ", "))
	cmd.Flags().
		BoolVar(&force, "force", false, "overwrite files that already exist; AGENTS.md keeps text outside its managed block")
	return cmd
}

func (c *command) updateCmd() *cobra.Command {
	var harnesses []string
	cmd := &cobra.Command{
		Use:   "update",
		Short: "Refresh the managed agent instructions and repo skills",
		Long: "Refreshes the managed block in AGENTS.md and replaces the repo skills under\n" +
			".agents/skills with the embedded versions. Missing skills are created and an\n" +
			"older bare skill folder is migrated first. Hand edits to repo skills are\n" +
			"overwritten; text outside the AGENTS.md managed block is kept.\n" +
			"Project-owned files are never touched: good-vibes.toml, rumdl.toml, the\n" +
			"high-level docs, site files, and folders all stay as they are. A hook file\n" +
			"that runs good-vibes check without good-vibes fix gets one notice, never an\n" +
			"edit.",
		Example: `good-vibes update
good-vibes update --harness claude`,
		Args: cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			return c.runUpdate(harnesses)
		},
	}
	cmd.Flags().StringSliceVar(&harnesses, "harness", nil,
		"also relink skills for this harness; supported: "+claudeHarness)
	return cmd
}

// runUpdate refreshes only the files update owns: the managed AGENTS.md block
// and the repo skills. Unlike init --force, it leaves project-owned files alone.
func (c *command) runUpdate(harnesses []string) error {
	if err := validateHarnesses(harnesses); err != nil {
		return err
	}
	_, dir, err := c.load()
	if err != nil {
		return err
	}
	if err := fsx.MkdirAll(dir); err != nil {
		return fmt.Errorf("create %s: %w", dir, err)
	}

	w := &initWriter{out: c.app.Stdout, dir: dir, force: true}
	if err := w.ensureAgents(); err != nil {
		return err
	}
	if err := w.migrateSkills(); err != nil {
		return err
	}
	if err := w.writeSkills(true); err != nil {
		return err
	}
	if len(harnesses) > 0 {
		if err := w.linkSkills(claudeHarness); err != nil {
			return err
		}
	}

	notices := hookNotices(dir)
	if len(notices) > 0 {
		writef(w.out, "\n")
		for _, notice := range notices {
			writef(w.out, "%s\n", notice)
		}
	}
	writef(w.out, "\ngood-vibes is up to date.\n")
	return nil
}

// runInit writes the starter project files.
func (c *command) runInit(harnesses []string, site string, force bool) error {
	if err := validateHarnesses(harnesses); err != nil {
		return err
	}
	starter, err := siteStarter(site)
	if err != nil {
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
	if err := w.writeFile(filepath.Join(dir, "rumdl.toml"), templates.TemplateRumdl); err != nil {
		return err
	}
	if err := w.writeHighLevelDocs(cfg); err != nil {
		return err
	}
	if err := w.ensureAgents(); err != nil {
		return err
	}
	if err := w.ensureGitignore(starter.Ignore); err != nil {
		return err
	}
	if err := w.migrateSkills(); err != nil {
		return err
	}
	if err := w.writeSkills(false); err != nil {
		return err
	}
	if len(harnesses) > 0 {
		if err := w.linkSkills(claudeHarness); err != nil {
			return err
		}
	}
	if err := w.writeSite(starter, filepath.Base(dir)); err != nil {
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
	writef(w.out, "Optional: good-vibes hooks print\n")
	return nil
}

// writeHighLevelDocs writes each configured high-level doc that has a path and
// a template. A missing file is created; an existing one is kept unless force
// is set, like every other init file.
func (w *initWriter) writeHighLevelDocs(cfg config.Config) error {
	for _, name := range cfg.Docs.HighLevelNames() {
		doc := cfg.Docs.HighLevel[name]
		if doc.Path == "" || doc.Template == "" {
			continue
		}
		path := filepath.Join(w.dir, filepath.FromSlash(doc.Path))
		if _, err := os.Lstat(path); err == nil && !w.force {
			writef(w.out, "skipped  %s (exists)\n", relative(w.dir, path))
			continue
		} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("check %s: %w", path, err)
		}
		content, err := templates.Render(doc.Template, templates.Data{
			ID:    name,
			Title: titleFromSlug(name),
			Type:  name,
		})
		if err != nil {
			return fmt.Errorf("render docs.high_level.%s template: %w", name, err)
		}
		if err := w.writeFileBytes(path, content); err != nil {
			return err
		}
	}
	return nil
}

// gitignoreSections are the paths good-vibes and its tools own and git must
// not see. A site starter adds its own build folders.
var gitignoreSections = []gitignoreSection{
	{header: "# good-vibes runtime state", entries: []string{".good-vibes/", "good-vibes.local.toml"}},
	{header: "# rumdl cache", entries: []string{".rumdl_cache/"}},
}

// gitignoreSection is one headed block of ignore entries.
type gitignoreSection struct {
	header  string
	entries []string
}

// ensureGitignore keeps runtime state out of commits. It creates the file when
// it is missing and appends only the entries the project does not have.
func (w *initWriter) ensureGitignore(extra []string) error {
	path := filepath.Join(w.dir, ".gitignore")
	content, err := os.ReadFile(path) //nolint:gosec // project file
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("read .gitignore: %w", err)
	}
	lines := strings.Split(string(content), "\n")
	have := make(map[string]bool, len(lines))
	for _, line := range lines {
		have[strings.TrimSpace(line)] = true
	}
	sections := slices.Clone(gitignoreSections)
	if len(extra) > 0 {
		sections = append(sections, gitignoreSection{header: "# build output", entries: extra})
	}
	var missing []gitignoreSection
	for _, section := range sections {
		var entries []string
		for _, entry := range section.entries {
			if !have[entry] {
				entries = append(entries, entry)
				have[entry] = true
			}
		}
		if len(entries) > 0 {
			missing = append(missing, gitignoreSection{header: section.header, entries: entries})
		}
	}
	if len(missing) == 0 {
		writef(w.out, "unchanged .gitignore (ignores run state)\n")
		return nil
	}

	var body strings.Builder
	body.Write(content)
	if len(content) > 0 && !strings.HasSuffix(string(content), "\n") {
		body.WriteString("\n")
	}
	if len(content) > 0 {
		body.WriteString("\n")
	}
	for i, section := range missing {
		if i > 0 {
			body.WriteString("\n")
		}
		body.WriteString(section.header)
		body.WriteString("\n")
		for _, entry := range section.entries {
			body.WriteString(entry)
			body.WriteString("\n")
		}
	}
	if err := fsx.WriteFile(path, []byte(body.String())); err != nil {
		return fmt.Errorf("write .gitignore: %w", err)
	}
	if len(content) == 0 {
		writef(w.out, "created  .gitignore\n")
	} else {
		writef(w.out, "updated  .gitignore\n")
	}
	return nil
}

// ensureAgents writes or refreshes the managed block in AGENTS.md. Text
// outside the block is never overwritten, even when force is set. A file with
// no block gets one appended; a file written by an older init has its copy of
// the template wrapped in place instead of duplicated.
func (w *initWriter) ensureAgents() error {
	path := filepath.Join(w.dir, agentsFile)
	body, err := templates.Render(templates.TemplateAgents, templates.Data{})
	if err != nil {
		return err
	}
	content, err := os.ReadFile(path) //nolint:gosec // project file
	if errors.Is(err, fs.ErrNotExist) {
		return w.writeFileBytes(path, []byte("# Agents\n\n"+agentsBlock(string(body))))
	}
	if err != nil {
		return fmt.Errorf("read %s: %w", agentsFile, err)
	}
	next, changed, err := mergeAgentsBlock(string(content), string(body))
	if err != nil {
		return err
	}
	if !changed {
		writef(w.out, "unchanged %s\n", agentsFile)
		return nil
	}
	if err := fsx.WriteFile(path, []byte(next)); err != nil {
		return fmt.Errorf("write %s: %w", agentsFile, err)
	}
	writef(w.out, "updated  %s\n", agentsFile)
	return nil
}

// agentsBlock wraps the rendered instructions in the markers init owns.
func agentsBlock(body string) string {
	return agentsBlockBegin + "\n" +
		agentsNotice + "\n\n" +
		strings.TrimSpace(body) + "\n" +
		agentsBlockEnd + "\n"
}

// mergeAgentsBlock replaces the managed block in content or appends one. It
// reports whether the result differs from what was there.
func mergeAgentsBlock(content, body string) (string, bool, error) {
	body = strings.TrimSpace(body)
	begin := strings.Index(content, agentsBlockBegin)
	end := strings.Index(content, agentsBlockEnd)
	switch {
	case begin >= 0 && end > begin:
		end += len(agentsBlockEnd)
		block := agentsBlock(body)
		merged := content[:begin] + strings.TrimRight(block, "\n") + content[end:]
		return merged, merged != content, nil
	case begin >= 0 || end >= 0:
		return "", false, fmt.Errorf(
			"%s has an incomplete good-vibes block: keep both %q and %q, or remove both",
			agentsFile, agentsBlockBegin, agentsBlockEnd,
		)
	}
	if body != "" && strings.Contains(content, body) {
		block := agentsBlock(body)
		wrapped := strings.Replace(content, body, strings.TrimRight(block, "\n"), 1)
		return ensureTrailingNewline(wrapped), true, nil
	}
	return appendAgentsBlock(content, agentsBlock(body)), true, nil
}

// appendAgentsBlock adds the block after the existing text with one blank line
// between them, preserving every byte that was already in the file.
func appendAgentsBlock(content, block string) string {
	if content == "" {
		return block
	}
	switch {
	case strings.HasSuffix(content, "\n\n"):
		return content + block
	case strings.HasSuffix(content, "\n"):
		return content + "\n" + block
	default:
		return content + "\n\n" + block
	}
}

// ensureTrailingNewline keeps the merged file shaped like a text file.
func ensureTrailingNewline(content string) string {
	if strings.HasSuffix(content, "\n") {
		return content
	}
	return content + "\n"
}

// validateHarnesses rejects harness names init cannot link skills for.
func validateHarnesses(harnesses []string) error {
	for _, name := range harnesses {
		if name != claudeHarness {
			return fmt.Errorf("unsupported harness %q for skill links; supported: %s", name, claudeHarness)
		}
	}
	return nil
}

// siteStarter resolves an optional --site value before init writes anything.
func siteStarter(name string) (templates.Site, error) {
	if name == "" {
		return templates.Site{}, nil
	}
	starter, ok := templates.LookupSite(name)
	if !ok {
		return templates.Site{}, fmt.Errorf(
			"unknown site %q; supported: %s",
			name,
			strings.Join(templates.SiteNames(), ", "),
		)
	}
	return starter, nil
}

// writeSite writes every file of a docs site starter. Existing files are
// skipped unless force is set.
func (w *initWriter) writeSite(starter templates.Site, project string) error {
	if starter.Name == "" {
		return nil
	}
	files, err := templates.SiteFiles(starter.Name)
	if err != nil {
		return err
	}
	for _, file := range files {
		content, err := templates.SiteContent(starter.Name, file, project)
		if err != nil {
			return err
		}
		path := filepath.Join(w.dir, filepath.FromSlash(file))
		if err := w.writeFileBytes(path, content); err != nil {
			return err
		}
	}
	return nil
}

// writeSkills writes every embedded skill under .agents/skills. A refresh
// replaces stale skill files; init keeps its create-or-skip behavior.
func (w *initWriter) writeSkills(refresh bool) error {
	for _, skill := range templates.SkillNames() {
		content, err := templates.Render(templates.SkillFile(skill), templates.Data{})
		if err != nil {
			return err
		}
		path := filepath.Join(w.dir, ".agents", "skills", templates.SkillName(skill), "SKILL.md")
		if refresh {
			err = w.refreshFileBytes(path, content)
		} else {
			err = w.writeFileBytes(path, content)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// linkSkills symlinks each skill folder into the harness folder, falling back
// to a copy where symlinks do not work. If the harness skills folder already
// resolves to .agents/skills (e.g. a directory-level symlink), linking is
// skipped so per-skill symlinks do not overwrite .agents/skills with loops.
func (w *initWriter) linkSkills(harness string) error {
	skillsRoot := filepath.Join(w.dir, ".agents", "skills")
	targetRoot := filepath.Join(w.dir, "."+harness, "skills")
	if sameResolvedDir(skillsRoot, targetRoot) {
		writef(w.out, "skipped  %s (links to %s)\n", relative(w.dir, targetRoot), relative(w.dir, skillsRoot))
		return nil
	}
	for _, skill := range templates.SkillNames() {
		name := templates.SkillName(skill)
		source := filepath.Join(skillsRoot, name)
		link := filepath.Join(targetRoot, name)
		if err := w.linkOrCopy(source, link, skill); err != nil {
			return err
		}
	}
	return nil
}

// sameResolvedDir reports whether both paths exist and resolve to the same
// directory after following symlinks.
func sameResolvedDir(a, b string) bool {
	resolvedA, err := filepath.EvalSymlinks(a)
	if err != nil {
		return false
	}
	resolvedB, err := filepath.EvalSymlinks(b)
	if err != nil {
		return false
	}
	return resolvedA == resolvedB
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

// refreshFileBytes writes the latest bytes, creating a missing file, leaving
// equal content alone, and replacing stale content. The reported state tells a
// replacement apart from a creation.
func (w *initWriter) refreshFileBytes(path string, content []byte) error {
	rel := relative(w.dir, path)
	existing, err := os.ReadFile(path) //nolint:gosec // project file
	if errors.Is(err, fs.ErrNotExist) {
		return w.writeFileBytes(path, content)
	}
	if err != nil {
		return fmt.Errorf("read %s: %w", rel, err)
	}
	if bytes.Equal(existing, content) {
		writef(w.out, "unchanged %s\n", rel)
		return nil
	}
	if err := fsx.MkdirAll(filepath.Dir(path)); err != nil {
		return fmt.Errorf("create %s: %w", filepath.Dir(path), err)
	}
	if err := fsx.WriteFile(path, content); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	writef(w.out, "updated  %s\n", rel)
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
