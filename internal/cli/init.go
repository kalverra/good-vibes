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
	"github.com/kalverra/good-vibes/internal/docs"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/managed"
	"github.com/kalverra/good-vibes/internal/templates"
)

// claudeHarness links skills into .claude/skills.
const claudeHarness = "claude"

// initWriter writes files while reporting what it created or skipped.
type initWriter struct {
	out     io.Writer
	dir     string
	version string
	force   bool
}

func (c *command) initCmd() *cobra.Command {
	var harnesses []string
	var site string
	var force bool
	cmd := &cobra.Command{
		Use:   "init",
		Short: "Set up good-vibes in a repository",
		Long: "Writes good-vibes.toml, rumdl.toml, a starter REVIEW.md, AGENTS.md, the agent\n" +
			"skills, the high-level docs, and the changes and docs folders. Existing files\n" +
			"are skipped unless --force is set.\n" +
			"AGENTS.md is never overwritten: init only refreshes its managed block. With\n" +
			"--harness claude, init also writes a managed block in CLAUDE.md holding only\n" +
			"@AGENTS.md, so Claude Code imports the same instructions.",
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
	var allowDowngrade bool
	cmd := &cobra.Command{
		Use:   "update",
		Short: "Refresh the managed agent instructions and repo skills",
		Long: "Refreshes the managed block in AGENTS.md and replaces the repo skills under\n" +
			".agents/skills with the embedded versions. Missing skills are created and an\n" +
			"older bare skill folder is migrated first. Hand edits to repo skills are\n" +
			"overwritten; text outside the AGENTS.md managed block is kept. With --harness\n" +
			"claude, the CLAUDE.md block is refreshed the same way. Copies stamped by a\n" +
			"newer release refuse the downgrade until --allow-downgrade is passed.\n" +
			"Project-owned files are never touched: good-vibes.toml, rumdl.toml,\n" +
			"REVIEW.md, the high-level docs, site files, and folders all stay as they\n" +
			"are. A hook file\n" +
			"that runs good-vibes check without good-vibes fix gets one notice, never an\n" +
			"edit.",
		Example: `good-vibes update
good-vibes update --harness claude
good-vibes update --allow-downgrade`,
		Args: cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			return c.runUpdate(harnesses, allowDowngrade)
		},
	}
	cmd.Flags().StringSliceVar(&harnesses, "harness", nil,
		"also relink skills for this harness; supported: "+claudeHarness)
	cmd.Flags().BoolVar(&allowDowngrade, "allow-downgrade", false,
		"replace repo copies written by a newer release")
	return cmd
}

// runUpdate refreshes only the files update owns: the managed AGENTS.md block
// and the repo skills. Unlike init --force, it leaves project-owned files alone.
func (c *command) runUpdate(harnesses []string, allowDowngrade bool) error {
	if err := validateHarnesses(harnesses); err != nil {
		return err
	}
	_, dir, err := c.load()
	if err != nil {
		return err
	}
	report, err := managed.Inspect(dir, c.app.Version)
	if err != nil {
		return err
	}
	if newer := report.WithState(managed.Newer); len(newer) > 0 && !allowDowngrade {
		return fmt.Errorf(
			"repo copies were written by %s, newer than this binary (%s); "+
				"upgrade good-vibes, or pass --allow-downgrade",
			newer[0].Stamp, report.BinaryVersion)
	}
	if err := fsx.MkdirAll(dir); err != nil {
		return fmt.Errorf("create %s: %w", dir, err)
	}

	w := &initWriter{out: c.app.Stdout, dir: dir, version: c.app.Version, force: true}
	if err := w.ensureAgents(); err != nil {
		return err
	}
	if slices.Contains(harnesses, claudeHarness) {
		if err := w.ensureClaude(); err != nil {
			return err
		}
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
	dir, err := c.initDir()
	if err != nil {
		return err
	}
	loaded, err := c.loadFrom(dir, "", nil)
	if err != nil {
		return err
	}
	if err := fsx.MkdirAll(dir); err != nil {
		return fmt.Errorf("create %s: %w", dir, err)
	}

	w := &initWriter{out: c.app.Stdout, dir: dir, version: c.app.Version, force: force}
	cfg := loaded.Config
	minVersion, _ := config.ReleaseFloor(c.app.Version)
	configData := templates.Data{MinVersion: minVersion}
	if err := w.writeFile(filepath.Join(dir, config.ProjectFile), templates.TemplateConfig, configData); err != nil {
		return err
	}
	if err := w.writeFile(filepath.Join(dir, "rumdl.toml"), templates.TemplateRumdl, templates.Data{}); err != nil {
		return err
	}
	if err := w.writeFile(filepath.Join(dir, "REVIEW.md"), templates.TemplateReview, templates.Data{}); err != nil {
		return err
	}
	if err := w.writeHighLevelDocs(cfg); err != nil {
		return err
	}
	if err := w.ensureAgents(); err != nil {
		return err
	}
	if slices.Contains(harnesses, claudeHarness) {
		if err := w.ensureClaude(); err != nil {
			return err
		}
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
	if err := w.reportAdoptable(cfg.Docs); err != nil {
		return err
	}

	writef(w.out, "\ngood-vibes is set up. Next: good-vibes propose <slug>\n")
	writef(w.out, "Optional: good-vibes hooks print\n")
	return nil
}

// reportAdoptable counts docs that still have no front matter, so init in an
// existing repo points at the command that fixes them.
func (w *initWriter) reportAdoptable(cfg config.DocsConfig) error {
	tree := docs.NewTree(w.dir, cfg)
	scan, err := tree.Scan()
	if err != nil {
		return err
	}
	missing := 0
	for _, broken := range scan.Broken {
		if errors.Is(broken.Err, docs.ErrNoFrontMatter) {
			missing++
		}
	}
	if missing > 0 {
		writef(w.out, "found %d docs without front matter: good-vibes docs adopt\n", missing)
	}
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
		content, err := templates.HighLevelStarter(name, doc.Template)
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
	copies, err := managed.Copies()
	if err != nil {
		return err
	}
	block, ok := agentsCopy(copies)
	if !ok {
		return errors.New("managed copies have no AGENTS.md block")
	}
	stamped := managed.Stamp(block.Want, w.version)
	path := filepath.Join(w.dir, managed.AgentsFile)
	content, err := os.ReadFile(path) //nolint:gosec // project file
	if errors.Is(err, fs.ErrNotExist) {
		return w.writeFileBytes(path, []byte("# Agents\n\n"+agentsBlock(string(stamped))))
	}
	if err != nil {
		return fmt.Errorf("read %s: %w", managed.AgentsFile, err)
	}
	next, changed, err := mergeAgentsBlock(managed.AgentsFile, string(content), string(block.Want), string(stamped))
	if err != nil {
		return err
	}
	if !changed {
		writef(w.out, "unchanged %s\n", managed.AgentsFile)
		return nil
	}
	if err := fsx.WriteFile(path, []byte(next)); err != nil {
		return fmt.Errorf("write %s: %w", managed.AgentsFile, err)
	}
	writef(w.out, "updated  %s\n", managed.AgentsFile)
	return nil
}

// agentsCopy finds the managed AGENTS.md block in the copy list.
func agentsCopy(copies []managed.Copy) (managed.Copy, bool) {
	for _, entry := range copies {
		if entry.Kind == managed.KindAgentsBlock {
			return entry, true
		}
	}
	return managed.Copy{}, false
}

// ensureClaude writes or refreshes the managed block in CLAUDE.md. The block
// holds only Claude Code's @AGENTS.md import, so Claude reads the same
// instructions without a second copy. Text outside the block is never
// overwritten, even when force is set.
func (w *initWriter) ensureClaude() error {
	path := filepath.Join(w.dir, managed.ClaudeFile)
	if sameFile(path, filepath.Join(w.dir, managed.AgentsFile)) {
		writef(w.out, "skipped  %s (same file as %s)\n", managed.ClaudeFile, managed.AgentsFile)
		return nil
	}
	body := "@" + managed.AgentsFile
	stamped := string(managed.Stamp([]byte(body), w.version))
	content, err := os.ReadFile(path) //nolint:gosec // project file
	if errors.Is(err, fs.ErrNotExist) {
		return w.writeFileBytes(path, []byte(agentsBlock(stamped)))
	}
	if err != nil {
		return fmt.Errorf("read %s: %w", managed.ClaudeFile, err)
	}
	text := string(content)
	hasBegin := strings.Contains(text, managed.AgentsBlockBegin)
	hasEnd := strings.Contains(text, managed.AgentsBlockEnd)
	if !hasBegin && !hasEnd && hasLine(text, body) {
		writef(w.out, "unchanged %s\n", managed.ClaudeFile)
		return nil
	}
	next, changed, err := mergeAgentsBlock(managed.ClaudeFile, text, body, stamped)
	if err != nil {
		return err
	}
	if !changed {
		writef(w.out, "unchanged %s\n", managed.ClaudeFile)
		return nil
	}
	if err := fsx.WriteFile(path, []byte(next)); err != nil {
		return fmt.Errorf("write %s: %w", managed.ClaudeFile, err)
	}
	writef(w.out, "updated  %s\n", managed.ClaudeFile)
	return nil
}

// sameFile reports whether two existing paths resolve to the same file, so a
// CLAUDE.md symlink to AGENTS.md is not rewritten in place.
func sameFile(a, b string) bool {
	infoA, err := os.Stat(a)
	if err != nil {
		return false
	}
	infoB, err := os.Stat(b)
	if err != nil {
		return false
	}
	return os.SameFile(infoA, infoB)
}

// hasLine reports whether content holds want as one whole line.
func hasLine(content, want string) bool {
	for line := range strings.SplitSeq(content, "\n") {
		if strings.TrimSpace(line) == want {
			return true
		}
	}
	return false
}

// agentsBlock wraps the stamped notice and instructions in the markers init
// owns.
func agentsBlock(stamped string) string {
	return string(managed.WrapBlock([]byte(stamped)))
}

// mergeAgentsBlock replaces the managed block in content or appends one. It
// reports whether the result differs from what was there. file names the target
// in errors. body is the instructions without a stamp, and stamped is this
// binary's notice plus the same instructions. An equal body keeps its existing
// stamp; only a differing body, or an unstamped one, rewrites the block. Only
// AGENTS.md wraps a bare copy of body in place; CLAUDE.md holds a single
// import line a person may have written themselves.
func mergeAgentsBlock(file, content, body, stamped string) (string, bool, error) {
	body = strings.TrimSpace(body)
	begin := strings.Index(content, managed.AgentsBlockBegin)
	end := strings.Index(content, managed.AgentsBlockEnd)
	switch {
	case begin >= 0 && end > begin:
		existing := content[begin+len(managed.AgentsBlockBegin) : end]
		entry := managed.Copy{
			Path: file,
			Kind: managed.KindAgentsBlock,
			Want: []byte(body),
		}
		if !managed.NeedsWrite([]byte(existing), entry) {
			return content, false, nil
		}
		end += len(managed.AgentsBlockEnd)
		block := strings.TrimRight(agentsBlock(stamped), "\n")
		merged := content[:begin] + block + content[end:]
		return merged, merged != content, nil
	case begin >= 0 || end >= 0:
		return "", false, fmt.Errorf(
			"%s has an incomplete good-vibes block: keep both %q and %q, or remove both",
			file, managed.AgentsBlockBegin, managed.AgentsBlockEnd,
		)
	}
	if file == managed.AgentsFile && body != "" && strings.Contains(content, body) {
		block := strings.TrimRight(agentsBlock(stamped), "\n")
		wrapped := strings.Replace(content, body, block, 1)
		return ensureTrailingNewline(wrapped), true, nil
	}
	return appendAgentsBlock(content, agentsBlock(stamped)), true, nil
}

// stripManagedBlock removes the block between the markers and the blank line
// init put before it. It reports whether the rest of the file is empty or only
// the heading init wrote, so the caller can remove the file. Content outside
// the block is returned unchanged.
func stripManagedBlock(content, heading string) (string, bool, error) {
	begin := strings.Index(content, managed.AgentsBlockBegin)
	end := strings.Index(content, managed.AgentsBlockEnd)
	if begin < 0 && end < 0 {
		return content, false, nil
	}
	if begin < 0 || end < begin {
		return "", false, fmt.Errorf(
			"incomplete good-vibes block: keep both %q and %q, or remove both",
			managed.AgentsBlockBegin, managed.AgentsBlockEnd,
		)
	}
	end += len(managed.AgentsBlockEnd)
	if end < len(content) && content[end] == '\n' {
		end++
	}
	prefix := content[:begin]
	if strings.HasSuffix(prefix, "\n\n") {
		prefix = prefix[:len(prefix)-1]
	}
	rest := prefix + content[end:]
	empty := strings.TrimSpace(rest) == ""
	if heading != "" && strings.TrimSpace(rest) == strings.TrimSpace(heading) {
		empty = true
	}
	return rest, empty, nil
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
// replaces stale skill files; init keeps its create-or-skip behavior. A copy
// whose body already matches keeps its existing stamp, so an update does not
// touch a file only to record a new version.
func (w *initWriter) writeSkills(refresh bool) error {
	copies, err := managed.Copies()
	if err != nil {
		return err
	}
	for _, entry := range copies {
		if entry.Kind != managed.KindSkill {
			continue
		}
		if refresh {
			err = w.refreshManaged(entry)
		} else {
			path := filepath.Join(w.dir, filepath.FromSlash(entry.Path))
			err = w.writeFileBytes(path, managed.Stamp(entry.Want, w.version))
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
	if err := fsx.WriteFile(filepath.Join(link, "SKILL.md"), managed.Stamp(content, w.version)); err != nil {
		return fmt.Errorf("write %s: %w", link, err)
	}
	writef(w.out, "copied   %s (symlink failed)\n", rel)
	return nil
}

// writeFile renders and writes one template.
func (w *initWriter) writeFile(path, templateName string, data templates.Data) error {
	content, err := templates.Render(templateName, data)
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

// refreshManaged writes one skill copy, creating a missing file, leaving a
// matching body alone, and replacing stale content with a fresh stamp. The
// reported state tells a replacement apart from a creation.
func (w *initWriter) refreshManaged(entry managed.Copy) error {
	path := filepath.Join(w.dir, filepath.FromSlash(entry.Path))
	rel := relative(w.dir, path)
	existing, err := os.ReadFile(path) //nolint:gosec // project file
	if errors.Is(err, fs.ErrNotExist) {
		return w.writeFileBytes(path, managed.Stamp(entry.Want, w.version))
	}
	if err != nil {
		return fmt.Errorf("read %s: %w", rel, err)
	}
	if !managed.NeedsWrite(existing, entry) {
		writef(w.out, "unchanged %s\n", rel)
		return nil
	}
	if err := fsx.MkdirAll(filepath.Dir(path)); err != nil {
		return fmt.Errorf("create %s: %w", filepath.Dir(path), err)
	}
	if err := fsx.WriteFile(path, managed.Stamp(entry.Want, w.version)); err != nil {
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
