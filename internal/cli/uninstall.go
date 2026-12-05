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
	"github.com/kalverra/good-vibes/internal/managed"
	"github.com/kalverra/good-vibes/internal/orchestrate"
	"github.com/kalverra/good-vibes/internal/templates"
)

// uninstallAction says what uninstall does with one path. A remove action
// matches what init or update wrote, an ask action holds good-vibes text a
// person may have edited, and a keep action holds someone else's work.
type uninstallAction int

const (
	actionRemove uninstallAction = iota
	actionAsk
	actionKeep
)

// Item kinds in the plan. A block is a managed marker range inside a file, and
// an ignore entry is one line from a good-vibes section of .gitignore.
const (
	kindFile   = "file"
	kindDir    = "dir"
	kindLink   = "link"
	kindBlock  = "block"
	kindIgnore = "ignore"
)

// managedBlockFiles are the files uninstall scans for the managed block. A
// sibling change can point CLAUDE.md at the same block init writes in
// AGENTS.md, so both files use the same markers.
var managedBlockFiles = []string{managed.AgentsFile, "CLAUDE.md"}

// uninstallItem is one path in the uninstall plan.
type uninstallItem struct {
	// Path is repo-relative and uses slashes. An ignore item holds the entry
	// text, because that is the line apply must find in .gitignore.
	Path   string
	Kind   string
	Action uninstallAction
	Reason string
}

// uninstallPlan is everything uninstall found, in apply order.
type uninstallPlan struct {
	Items []uninstallItem
}

func (c *command) uninstallCmd() *cobra.Command {
	var dryRun bool
	cmd := &cobra.Command{
		Use:   "uninstall",
		Short: "Show what good-vibes wrote so you can remove it",
		Long: "Builds a plan of what good-vibes wrote in this repo and prints the paths it\n" +
			"would remove, ask about, or keep. Pass --dry-run to inspect the plan without\n" +
			"changing anything. Uninstall refuses while an orchestrated run is running.",
		Example: `good-vibes uninstall --dry-run`,
		Args:    cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			return c.runUninstall(dryRun)
		},
	}
	cmd.Flags().
		BoolVar(&dryRun, "dry-run", false, "print the remove, ask, and keep lists without changing anything")
	return cmd
}

// runUninstall guards an active run, builds the plan from the loaded config, and
// prints it. This step only plans, so it requires --dry-run.
func (c *command) runUninstall(dryRun bool) error {
	if !dryRun {
		return errors.New("uninstall needs --dry-run: this step only lists the plan and removes nothing")
	}
	loaded, dir, err := c.load()
	if err != nil {
		return err
	}
	if err := refuseActiveRuns(dir); err != nil {
		return err
	}
	plan, err := planUninstall(dir, loaded.Config)
	if err != nil {
		return err
	}
	printUninstallPlan(c.app.Stdout, plan)
	writef(c.app.Stdout, "dry run: nothing was changed\n")
	return nil
}

// refuseActiveRuns stops uninstall while any run is running. A stopped run
// does not block, because its worktree sits inside the kept .good-vibes/.
func refuseActiveRuns(dir string) error {
	runs, err := orchestrate.NewStore(dir).List()
	if err != nil {
		return err
	}
	var active []string
	for _, run := range runs {
		if run.Status != orchestrate.Running {
			continue
		}
		active = append(active, fmt.Sprintf(
			"%s (run %s): stop it with good-vibes status %s",
			run.Slug, run.ID, run.Slug,
		))
	}
	if len(active) == 0 {
		return nil
	}
	return fmt.Errorf("cannot uninstall while a run is active: %s", strings.Join(active, "; "))
}

// planUninstall classifies every path init or update can write. It reads the
// repo and writes nothing, so a dry run leaves every file and mtime unchanged.
func planUninstall(dir string, cfg config.Config) (uninstallPlan, error) {
	var plan uninstallPlan

	if err := planConfigFiles(dir, &plan); err != nil {
		return uninstallPlan{}, err
	}
	if err := planHighLevelDocs(dir, cfg, &plan); err != nil {
		return uninstallPlan{}, err
	}
	if err := planRepoSkills(dir, &plan); err != nil {
		return uninstallPlan{}, err
	}
	if err := planSkillLinks(dir, &plan); err != nil {
		return uninstallPlan{}, err
	}
	if err := planSiteFiles(dir, &plan); err != nil {
		return uninstallPlan{}, err
	}
	if err := planKeepDirs(dir, cfg, &plan); err != nil {
		return uninstallPlan{}, err
	}
	if err := planManagedBlocks(dir, &plan); err != nil {
		return uninstallPlan{}, err
	}
	if err := planIgnoreEntries(dir, &plan); err != nil {
		return uninstallPlan{}, err
	}
	if err := planKeptState(dir, cfg, &plan); err != nil {
		return uninstallPlan{}, err
	}
	return plan, nil
}

// planConfigFiles classifies good-vibes.toml and rumdl.toml. An edited config is
// never removed without a yes, because it may serve the project on its own.
func planConfigFiles(dir string, plan *uninstallPlan) error {
	for _, spec := range []struct {
		path     string
		template string
		reason   string
	}{
		{path: config.ProjectFile, template: templates.TemplateConfig, reason: "matches the embedded config"},
		{path: "rumdl.toml", template: templates.TemplateRumdl, reason: "matches the embedded rumdl config"},
	} {
		want, err := templates.Render(spec.template, templates.Data{})
		if err != nil {
			return err
		}
		item, ok, err := managedFileItem(
			dir,
			spec.path,
			want,
			actionRemove,
			actionAsk,
			spec.reason,
			"edited; kept unless you say yes",
		)
		if err != nil {
			return err
		}
		if ok {
			plan.Items = append(plan.Items, item)
		}
	}
	return nil
}

// planHighLevelDocs classifies each configured high-level doc. A filled-in doc
// belongs to the repo and is kept and named.
func planHighLevelDocs(dir string, cfg config.Config, plan *uninstallPlan) error {
	for _, name := range cfg.Docs.HighLevelNames() {
		doc := cfg.Docs.HighLevel[name]
		if doc.Path == "" || doc.Template == "" {
			continue
		}
		want, err := templates.Render(doc.Template, templates.Data{
			ID:    name,
			Title: titleFromSlug(name),
			Type:  name,
		})
		if err != nil {
			return fmt.Errorf("render docs.high_level.%s template: %w", name, err)
		}
		rel := relSlash(dir, filepath.Join(dir, filepath.FromSlash(doc.Path)))
		item, ok, err := managedFileItem(
			dir,
			rel,
			want,
			actionRemove,
			actionKeep,
			"matches the embedded starter",
			"has person text",
		)
		if err != nil {
			return err
		}
		if ok {
			plan.Items = append(plan.Items, item)
		}
	}
	return nil
}

// planRepoSkills classifies .agents/skills/gv-<name> and a bare legacy skill
// folder. A matching skill whose folder holds only SKILL.md is removed; an
// edited copy or one with extra files is asked about.
func planRepoSkills(dir string, plan *uninstallPlan) error {
	skillsRoot := filepath.Join(dir, ".agents", "skills")
	for _, skill := range templates.SkillNames() {
		want, err := templates.Render(templates.SkillFile(skill), templates.Data{})
		if err != nil {
			return err
		}
		name := templates.SkillName(skill)
		full := filepath.Join(skillsRoot, name)
		rel := relSlash(dir, full)
		info, err := os.Lstat(full)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("check %s: %w", rel, err)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			plan.Items = append(plan.Items, uninstallItem{
				Path: rel, Kind: kindDir, Action: actionAsk,
				Reason: "skill folder is a link good-vibes did not write",
			})
			continue
		}
		if !info.IsDir() {
			continue
		}
		only, err := onlySkillFile(full)
		if err != nil {
			return err
		}
		if !only {
			plan.Items = append(plan.Items, uninstallItem{
				Path: rel, Kind: kindDir, Action: actionAsk,
				Reason: "holds files besides SKILL.md",
			})
			continue
		}
		content, err := os.ReadFile(filepath.Join(full, "SKILL.md")) //nolint:gosec // project file
		if err != nil {
			return fmt.Errorf("read %s/SKILL.md: %w", rel, err)
		}
		if bytes.Equal(managed.Body(content, managed.KindSkill), want) {
			plan.Items = append(plan.Items, uninstallItem{
				Path: rel, Kind: kindDir, Action: actionRemove,
				Reason: "matches the embedded skill",
			})
			continue
		}
		plan.Items = append(plan.Items, uninstallItem{
			Path: rel, Kind: kindDir, Action: actionAsk,
			Reason: "edited or from another release",
		})
	}
	return planLegacySkills(dir, plan)
}

// planLegacySkills asks about a bare .agents/skills/<step> whose front matter
// names that step, the layout an older init wrote.
func planLegacySkills(dir string, plan *uninstallPlan) error {
	for _, step := range templates.SkillNames() {
		full := filepath.Join(dir, ".agents", "skills", step)
		rel := relSlash(dir, full)
		info, err := os.Lstat(full)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("check %s: %w", rel, err)
		}
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			continue
		}
		content, err := os.ReadFile(filepath.Join(full, "SKILL.md")) //nolint:gosec // project file
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("read %s/SKILL.md: %w", rel, err)
		}
		if name, ok := skillFrontMatterName(content); ok && name == step {
			plan.Items = append(plan.Items, uninstallItem{
				Path: rel, Kind: kindDir, Action: actionAsk,
				Reason: "legacy skill folder; check that good-vibes wrote it",
			})
		}
	}
	return nil
}

// onlySkillFile reports whether a skill folder holds exactly one regular
// SKILL.md file. Extra files mean a person added something of their own.
func onlySkillFile(dir string) (bool, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false, fmt.Errorf("read %s: %w", dir, err)
	}
	if len(entries) != 1 || entries[0].Name() != "SKILL.md" {
		return false, nil
	}
	return entries[0].Type().IsRegular(), nil
}

// planSkillLinks classifies .claude/skills/gv-<name>. A symlink to the repo
// skill is ours even when the target is already gone; a copied folder is ours
// when its SKILL.md matches. A directory-level link is kept and named.
func planSkillLinks(dir string, plan *uninstallPlan) error {
	root := filepath.Join(dir, ".claude", "skills")
	rootRel := relSlash(dir, root)
	info, err := os.Lstat(root)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("check %s: %w", rootRel, err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		plan.Items = append(plan.Items, uninstallItem{
			Path: rootRel, Kind: kindLink, Action: actionKeep,
			Reason: "directory-level symlink a person made",
		})
		return nil
	}
	if !info.IsDir() {
		return nil
	}
	for _, skill := range templates.SkillNames() {
		want, err := templates.Render(templates.SkillFile(skill), templates.Data{})
		if err != nil {
			return err
		}
		name := templates.SkillName(skill)
		full := filepath.Join(root, name)
		rel := relSlash(dir, full)
		info, err := os.Lstat(full)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("check %s: %w", rel, err)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			target, err := os.Readlink(full)
			if err != nil {
				return fmt.Errorf("read link %s: %w", rel, err)
			}
			resolved := filepath.Clean(filepath.Join(filepath.Dir(full), target))
			source := filepath.Clean(filepath.Join(dir, ".agents", "skills", name))
			if resolved == source {
				plan.Items = append(plan.Items, uninstallItem{
					Path: rel, Kind: kindLink, Action: actionRemove,
					Reason: "links to " + relSlash(dir, source),
				})
				continue
			}
			plan.Items = append(plan.Items, uninstallItem{
				Path: rel, Kind: kindLink, Action: actionKeep,
				Reason: "symlink points somewhere else",
			})
			continue
		}
		if !info.IsDir() {
			continue
		}
		only, err := onlySkillFile(full)
		if err != nil {
			return err
		}
		if !only {
			plan.Items = append(plan.Items, uninstallItem{
				Path: rel, Kind: kindDir, Action: actionAsk,
				Reason: "copied skill holds files besides SKILL.md",
			})
			continue
		}
		content, err := os.ReadFile(filepath.Join(full, "SKILL.md")) //nolint:gosec // project file
		if err != nil {
			return fmt.Errorf("read %s/SKILL.md: %w", rel, err)
		}
		if bytes.Equal(managed.Body(content, managed.KindSkill), want) {
			plan.Items = append(plan.Items, uninstallItem{
				Path: rel, Kind: kindDir, Action: actionRemove,
				Reason: "copied skill matches the embedded skill",
			})
			continue
		}
		plan.Items = append(plan.Items, uninstallItem{
			Path: rel, Kind: kindDir, Action: actionAsk,
			Reason: "copied skill is edited or from another release",
		})
	}
	return nil
}

// planSiteFiles checks every supported starter, so a repo that ran
// init --site is cleaned even if the site name is no longer in its config. A
// file two starters share, such as the Pages workflow, is listed once and
// removed when either starter's bytes match it.
func planSiteFiles(dir string, plan *uninstallPlan) error {
	project := filepath.Base(dir)
	var paths []string
	seen := map[string]bool{}
	for _, starter := range templates.Sites() {
		files, err := templates.SiteFiles(starter.Name)
		if err != nil {
			return err
		}
		for _, file := range files {
			if !seen[file] {
				seen[file] = true
				paths = append(paths, file)
			}
		}
	}
	slices.Sort(paths)
	for _, file := range paths {
		content, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(file))) //nolint:gosec // project file
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("read %s: %w", file, err)
		}
		matched := ""
		for _, starter := range templates.Sites() {
			files, err := templates.SiteFiles(starter.Name)
			if err != nil {
				return err
			}
			if !slices.Contains(files, file) {
				continue
			}
			want, err := templates.SiteContent(starter.Name, file, project)
			if err != nil {
				return err
			}
			if bytes.Equal(content, want) {
				matched = starter.Name
				break
			}
		}
		if matched != "" {
			plan.Items = append(plan.Items, uninstallItem{
				Path: file, Kind: kindFile, Action: actionRemove,
				Reason: "matches the " + matched + " starter",
			})
			continue
		}
		plan.Items = append(plan.Items, uninstallItem{
			Path: file, Kind: kindFile, Action: actionKeep,
			Reason: "site file with person text",
		})
	}
	return nil
}

// planKeepDirs classifies the .gitkeep init writes in the changes folder and
// each docs folder. A .gitkeep holding one newline is ours; an edited one is
// kept.
func planKeepDirs(dir string, cfg config.Config, plan *uninstallPlan) error {
	dirs := []string{cfg.ChangesDir(dir), cfg.DocsDir(dir)}
	for _, name := range cfg.DocTypeNames() {
		dirs = append(dirs, filepath.Join(cfg.DocsDir(dir), cfg.Docs.Types[name].Dir))
	}
	seen := make(map[string]bool, len(dirs))
	for _, folder := range dirs {
		full := filepath.Join(folder, ".gitkeep")
		rel := relSlash(dir, full)
		if seen[rel] {
			continue
		}
		seen[rel] = true
		item, ok, err := managedFileItem(
			dir,
			rel,
			[]byte("\n"),
			actionRemove,
			actionKeep,
			"empty folder marker",
			"edited .gitkeep",
		)
		if err != nil {
			return err
		}
		if ok {
			plan.Items = append(plan.Items, item)
		}
	}
	return nil
}

// planManagedBlocks looks for the managed block by marker, not by file name. A
// file with one marker is kept and reported with the same rule init uses.
func planManagedBlocks(dir string, plan *uninstallPlan) error {
	for _, name := range managedBlockFiles {
		content, err := os.ReadFile(filepath.Join(dir, name)) //nolint:gosec // project file
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("read %s: %w", name, err)
		}
		begin := bytes.Index(content, []byte(managed.AgentsBlockBegin))
		end := bytes.Index(content, []byte(managed.AgentsBlockEnd))
		switch {
		case begin >= 0 && end > begin:
			plan.Items = append(plan.Items, uninstallItem{
				Path: name, Kind: kindBlock, Action: actionRemove,
				Reason: "managed block; text outside it is preserved",
			})
		case begin >= 0 || end >= 0:
			plan.Items = append(plan.Items, uninstallItem{
				Path: name, Kind: kindBlock, Action: actionKeep,
				Reason: fmt.Sprintf(
					"incomplete good-vibes block: keep both %q and %q, or remove both",
					managed.AgentsBlockBegin, managed.AgentsBlockEnd,
				),
			})
		}
	}
	return nil
}

// planIgnoreEntries classifies the entries init added to its .gitignore
// sections. An entry stays while the path it covers exists, so kept runtime
// state never turns into untracked noise.
func planIgnoreEntries(dir string, plan *uninstallPlan) error {
	content, err := os.ReadFile(filepath.Join(dir, ".gitignore")) //nolint:gosec // project file
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read .gitignore: %w", err)
	}
	known := make(map[string][]string, len(gitignoreSections)+1)
	for _, section := range gitignoreSections {
		known[section.header] = append(known[section.header], section.entries...)
	}
	for _, starter := range templates.Sites() {
		if len(starter.Ignore) > 0 {
			known["# build output"] = append(known["# build output"], starter.Ignore...)
		}
	}

	section := ""
	for raw := range strings.SplitSeq(string(content), "\n") {
		line := strings.TrimSpace(raw)
		if _, ok := known[line]; ok {
			section = line
			continue
		}
		if line == "" || strings.HasPrefix(line, "#") {
			section = ""
			continue
		}
		if section == "" || !slices.Contains(known[section], line) {
			continue
		}
		covered := strings.TrimSuffix(line, "/")
		ignored := filepath.Join(dir, filepath.FromSlash(covered))
		_, statErr := os.Lstat(ignored)
		if statErr == nil {
			plan.Items = append(plan.Items, uninstallItem{
				Path: line, Kind: kindIgnore, Action: actionKeep,
				Reason: "still covers " + covered,
			})
			continue
		} else if !errors.Is(statErr, fs.ErrNotExist) {
			return fmt.Errorf("check ignored path %s: %w", covered, statErr)
		}
		plan.Items = append(plan.Items, uninstallItem{
			Path: line, Kind: kindIgnore, Action: actionRemove,
			Reason: "path " + covered + " is gone",
		})
	}
	return nil
}

// planKeptState names the runtime state and person-owned folders uninstall
// leaves behind by default.
func planKeptState(dir string, cfg config.Config, plan *uninstallPlan) error {
	if exists(dir, ".good-vibes") {
		plan.Items = append(plan.Items, uninstallItem{
			Path: ".good-vibes", Kind: kindDir, Action: actionKeep,
			Reason: "run history and worktrees; pass --all to remove",
		})
	}
	if exists(dir, "good-vibes.local.toml") {
		plan.Items = append(plan.Items, uninstallItem{
			Path: "good-vibes.local.toml", Kind: kindFile, Action: actionKeep,
			Reason: "private local config",
		})
	}
	changes, err := countDirs(cfg.ChangesDir(dir))
	if err != nil {
		return err
	}
	if changes > 0 {
		plan.Items = append(plan.Items, uninstallItem{
			Path: relSlash(dir, cfg.ChangesDir(dir)), Kind: kindDir, Action: actionKeep,
			Reason: fmt.Sprintf("holds %d active change(s)", changes),
		})
	}
	docs, err := countFiles(cfg.DocsDir(dir))
	if err != nil {
		return err
	}
	if docs > 0 {
		plan.Items = append(plan.Items, uninstallItem{
			Path: relSlash(dir, cfg.DocsDir(dir)), Kind: kindDir, Action: actionKeep,
			Reason: fmt.Sprintf("holds %d doc(s)", docs),
		})
	}
	return nil
}

// managedFileItem compares one file with the bytes init would write. ok is
// false when the file is absent.
func managedFileItem(
	dir, rel string,
	want []byte,
	match, edit uninstallAction,
	matchReason, editReason string,
) (uninstallItem, bool, error) {
	content, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel))) //nolint:gosec // project file
	if errors.Is(err, fs.ErrNotExist) {
		return uninstallItem{}, false, nil
	}
	if err != nil {
		return uninstallItem{}, false, fmt.Errorf("read %s: %w", rel, err)
	}
	if bytes.Equal(content, want) {
		return uninstallItem{Path: rel, Kind: kindFile, Action: match, Reason: matchReason}, true, nil
	}
	return uninstallItem{Path: rel, Kind: kindFile, Action: edit, Reason: editReason}, true, nil
}

// exists reports whether a repo-relative path is present.
func exists(dir, rel string) bool {
	_, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(rel)))
	return err == nil
}

// countDirs counts the folders directly under root. A missing folder counts as
// zero.
func countDirs(root string) (int, error) {
	entries, err := os.ReadDir(root)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("read %s: %w", root, err)
	}
	count := 0
	for _, entry := range entries {
		if entry.IsDir() {
			count++
		}
	}
	return count, nil
}

// countFiles counts regular files under root, ignoring .gitkeep. It is the
// "has content" test for a docs folder.
func countFiles(root string) (int, error) {
	count := 0
	err := filepath.WalkDir(root, func(_ string, entry fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if entry.IsDir() || entry.Name() == ".gitkeep" {
			return nil
		}
		if entry.Type().IsRegular() {
			count++
		}
		return nil
	})
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("read %s: %w", root, err)
	}
	return count, nil
}

// printUninstallPlan prints the three lists. Empty groups are omitted.
func printUninstallPlan(out io.Writer, plan uninstallPlan) {
	if len(plan.Items) == 0 {
		writef(out, "nothing to remove\n")
		return
	}
	for _, group := range []struct {
		action uninstallAction
		title  string
	}{
		{action: actionRemove, title: "remove"},
		{action: actionAsk, title: "ask"},
		{action: actionKeep, title: "keep"},
	} {
		var items []uninstallItem
		for _, item := range plan.Items {
			if item.Action == group.action {
				items = append(items, item)
			}
		}
		if len(items) == 0 {
			continue
		}
		writef(out, "%s:\n", group.title)
		for _, item := range items {
			writef(out, "  %-6s %s (%s)\n", item.Kind, displayUninstallPath(item), item.Reason)
		}
		writef(out, "\n")
	}
}

// displayUninstallPath adds a trailing slash to a folder so the list reads as a
// path and not a file.
func displayUninstallPath(item uninstallItem) string {
	if item.Kind == kindDir && !strings.HasSuffix(item.Path, "/") {
		return item.Path + "/"
	}
	return item.Path
}
