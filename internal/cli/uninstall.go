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
	"github.com/kalverra/good-vibes/internal/gitx"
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
	// Path is repo-relative and uses slashes, or a display path for a user
	// file. An ignore item holds the entry text, because that is the line
	// apply must find in .gitignore.
	Path string
	// Full is the absolute path of a user-level item outside the repo. Empty
	// means Path resolves under the project dir.
	Full   string
	Kind   string
	Action uninstallAction
	Reason string
}

// uninstallPlan is everything uninstall found, in apply order.
type uninstallPlan struct {
	Items []uninstallItem
}

func (c *command) uninstallCmd() *cobra.Command {
	var all bool
	var dryRun bool
	var yes bool
	cmd := &cobra.Command{
		Use:   "uninstall",
		Short: "Remove the files good-vibes wrote in this repo and for the user",
		Long: "Builds a plan of what good-vibes wrote in this repo and prints the paths it\n" +
			"will remove, ask about, or keep. It removes only files that match what init or\n" +
			"update writes, and asks before removing a file you edited. Pass --dry-run to\n" +
			"inspect the plan without changing anything, or --yes to remove the matched\n" +
			"files without a prompt. --all also removes .good-vibes/ after unregistering\n" +
			"its worktrees, the managed user skill stubs, and the user config and cache\n" +
			"folders, then prints the binary removal commands. Uninstall refuses while an\n" +
			"orchestrated run is running.",
		Example: `good-vibes uninstall
good-vibes uninstall --dry-run
good-vibes uninstall --yes
good-vibes uninstall --all`,
		Args: cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			return c.runUninstall(all, dryRun, yes)
		},
	}
	cmd.Flags().
		BoolVar(&all, "all", false, "also remove runtime state, user skill stubs, user config and cache, and print binary removal commands")
	cmd.Flags().
		BoolVar(&dryRun, "dry-run", false, "print the remove, ask, and keep lists without changing anything")
	cmd.Flags().
		BoolVar(&yes, "yes", false, "remove matched paths without a prompt; edited paths are kept")
	return cmd
}

// runUninstall guards an active run, builds the plan from the loaded config,
// prints it, confirms, and applies it. A dry run stops after the plan, and
// without a terminal --yes is the only way to apply it. --all adds the user
// state outside the repo and prints the binary removal commands.
func (c *command) runUninstall(all, dryRun, yes bool) error {
	loaded, dir, err := c.load()
	if err != nil {
		return err
	}
	if err := refuseActiveRuns(dir); err != nil {
		return err
	}
	repo := gitx.New(dir).IsRepo()
	var plan uninstallPlan
	if repo || !all {
		plan, err = c.planUninstall(dir, loaded.Config, all)
		if err != nil {
			return err
		}
	}
	if all {
		userPlan, err := c.planUserState()
		if err != nil {
			return err
		}
		plan.Items = append(plan.Items, userPlan.Items...)
	}
	printUninstallPlan(c.app.Stdout, plan)
	if dryRun {
		if !hasUninstallWork(plan) {
			writef(c.app.Stdout, "nothing to remove\n")
		}
		if all {
			writeBinaryRemovalHints(c.app.Stdout)
		}
		writef(c.app.Stdout, "dry run: nothing was changed\n")
		return nil
	}
	if !hasUninstallWork(plan) {
		writef(c.app.Stdout, "nothing to remove\n")
		if all {
			writeBinaryRemovalHints(c.app.Stdout)
		}
		return nil
	}
	if !yes {
		if !c.canAsk() {
			return errors.New("uninstall needs a terminal to confirm; pass --yes or --dry-run")
		}
		ok, err := c.ask(uninstallConfirmQuestion(plan))
		if err != nil {
			return err
		}
		if !ok {
			return errors.New("uninstall cancelled; nothing was changed")
		}
	}
	items, err := c.resolveUninstallAsks(plan.Items, yes)
	if err != nil {
		return err
	}
	if err := applyUninstall(c.app.Stdout, dir, items); err != nil {
		return err
	}
	if repo {
		writef(c.app.Stdout, "review the result with: git status\n")
	}
	if all {
		writeBinaryRemovalHints(c.app.Stdout)
	}
	return nil
}

// hasUninstallWork reports whether the plan holds a path this step can change.
// Keep items never count, and a repo with only keep entries is already clean.
func hasUninstallWork(plan uninstallPlan) bool {
	for _, item := range plan.Items {
		if item.Action == actionRemove || item.Action == actionAsk {
			return true
		}
	}
	return false
}

// uninstallConfirmQuestion asks once for the whole plan.
func uninstallConfirmQuestion(plan uninstallPlan) string {
	var count int
	for _, item := range plan.Items {
		if item.Action != actionKeep {
			count++
		}
	}
	return fmt.Sprintf("Remove %d good-vibes path(s)?", count)
}

// resolveUninstallAsks decides each edited item. --yes keeps every one, and an
// answer of no keeps it too, so an edit never disappears without a yes.
func (c *command) resolveUninstallAsks(
	items []uninstallItem,
	yes bool,
) ([]uninstallItem, error) {
	resolved := slices.Clone(items)
	for i := range resolved {
		if resolved[i].Action != actionAsk {
			continue
		}
		if yes {
			resolved[i].Action = actionKeep
			resolved[i].Reason += "; kept"
			continue
		}
		ok, err := c.ask(fmt.Sprintf(
			"Remove edited %s %s? (%s)",
			resolved[i].Kind, displayUninstallPath(resolved[i]), resolved[i].Reason,
		))
		if err != nil {
			return nil, err
		}
		if ok {
			resolved[i].Action = actionRemove
			continue
		}
		resolved[i].Action = actionKeep
		resolved[i].Reason += "; kept"
	}
	return resolved, nil
}

// applyUninstall removes the planned files and folders, strips managed blocks,
// and drops good-vibes ignore entries, then prunes folders left empty. It stops
// at the first error, so a rerun finishes the job.
func applyUninstall(out io.Writer, dir string, items []uninstallItem) error {
	var parents []string
	changed := 0
	for _, item := range items {
		if item.Action != actionRemove {
			continue
		}
		full := uninstallTarget(dir, item)
		switch item.Kind {
		case kindFile, kindLink:
			if err := os.Remove(full); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return fmt.Errorf("remove %s: %w", item.Path, err)
			}
			if item.Full != "" {
				pruneEmptyDir(filepath.Dir(full))
			}
		case kindDir:
			if item.Path == ".good-vibes" {
				if err := unregisterRepoWorktrees(out, dir); err != nil {
					return err
				}
			}
			if err := os.RemoveAll(full); err != nil {
				return fmt.Errorf("remove %s: %w", item.Path, err)
			}
		default:
			// Blocks and ignore entries are applied in the later passes.
			continue
		}
		changed++
		parents = append(parents, filepath.Dir(full))
		writef(out, "removed  %s\n", displayUninstallPath(item))
	}
	for _, item := range items {
		if item.Action != actionRemove || item.Kind != kindBlock {
			continue
		}
		did, err := applyManagedBlock(out, dir, item)
		if err != nil {
			return err
		}
		if did {
			changed++
		}
	}
	dropped, err := applyIgnoreEntries(out, dir, items)
	if err != nil {
		return err
	}
	changed += dropped
	pruneUninstallDirs(dir, parents)
	if changed == 0 {
		writef(out, "nothing to remove\n")
	}
	return nil
}

// uninstallTarget resolves one item to an absolute path. A user-level item
// carries its own absolute path.
func uninstallTarget(dir string, item uninstallItem) string {
	if item.Full != "" {
		return item.Full
	}
	return filepath.Join(dir, filepath.FromSlash(item.Path))
}

// unregisterRepoWorktrees removes every linked worktree under
// .good-vibes/worktrees/ before the folder is deleted, so git's worktree
// bookkeeping stays clean. A folder that is not a git repo, or has no
// worktrees folder, has nothing to unregister.
func unregisterRepoWorktrees(out io.Writer, dir string) error {
	repo := gitx.New(dir)
	if !repo.IsRepo() {
		return nil
	}
	root := filepath.Join(dir, ".good-vibes", "worktrees")
	entries, err := os.ReadDir(root)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read .good-vibes/worktrees: %w", err)
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		worktree := filepath.Join(root, entry.Name())
		if _, err := os.Lstat(filepath.Join(worktree, ".git")); err != nil {
			continue
		}
		if err := repo.RemoveWorktree(worktree); err != nil {
			return fmt.Errorf("unregister worktree %s: %w", entry.Name(), err)
		}
		writef(out, "unregistered %s\n", relSlash(dir, worktree))
	}
	return nil
}

// writeBinaryRemovalHints prints how to remove the binary itself. Uninstall
// never deletes a package manager's file, because that breaks its metadata.
func writeBinaryRemovalHints(out io.Writer) {
	writef(out, "\nto remove the good-vibes binary:\n")
	writef(out, "  Homebrew: brew uninstall good-vibes\n")
	writef(out, "  Go:       rm \"$(command -v good-vibes)\"\n")
	writef(out, "  mise:     mise uninstall good-vibes\n")
}

// userConfigDir returns the per-user config folder uninstall --all removes.
func (c *command) userConfigDir() (string, error) {
	if c.app.UserConfigDir != "" {
		return c.app.UserConfigDir, nil
	}
	path, err := config.DefaultUserPath()
	if err != nil {
		return "", fmt.Errorf("find user config dir: %w", err)
	}
	return filepath.Dir(path), nil
}

// userCacheDir returns the per-user cache folder uninstall --all removes.
func (c *command) userCacheDir() (string, error) {
	if c.app.UserCacheDir != "" {
		return c.app.UserCacheDir, nil
	}
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("find user cache dir: %w", err)
	}
	return filepath.Join(dir, "good-vibes"), nil
}

// applyManagedBlock strips the managed block from one file. It removes the file
// when nothing else is left and rewrites it when person text remains. It
// reports whether the file changed.
func applyManagedBlock(out io.Writer, dir string, item uninstallItem) (bool, error) {
	path := filepath.Join(dir, filepath.FromSlash(item.Path))
	content, err := os.ReadFile(path) //nolint:gosec // project file
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read %s: %w", item.Path, err)
	}
	heading := ""
	if item.Path == managed.AgentsFile {
		heading = "# Agents"
	}
	rest, empty, err := stripManagedBlock(string(content), heading)
	if err != nil {
		return false, fmt.Errorf("%s: %w", item.Path, err)
	}
	if empty {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return false, fmt.Errorf("remove %s: %w", item.Path, err)
		}
		writef(out, "removed  %s (managed block only)\n", item.Path)
		return true, nil
	}
	if rest == string(content) {
		return false, nil
	}
	if err := fsx.WriteFile(path, []byte(rest)); err != nil {
		return false, fmt.Errorf("write %s: %w", item.Path, err)
	}
	writef(out, "updated  %s (removed managed block)\n", item.Path)
	return true, nil
}

// applyIgnoreEntries drops the planned good-vibes ignore entries that no longer
// cover a path, along with a header whose entries are all gone. An empty
// .gitignore is removed. It returns how many files it changed.
func applyIgnoreEntries(out io.Writer, dir string, items []uninstallItem) (int, error) {
	drop, err := plannedIgnoreDrops(dir, items)
	if err != nil {
		return 0, err
	}
	if len(drop) == 0 {
		return 0, nil
	}
	path := filepath.Join(dir, ".gitignore")
	content, err := os.ReadFile(path) //nolint:gosec // project file
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("read .gitignore: %w", err)
	}
	known := knownIgnoreSections()
	lines := strings.Split(string(content), "\n")
	remove := markIgnoreEntries(lines, drop, known)
	dropEmptyIgnoreSections(lines, known, remove)
	var kept []string
	for i, line := range lines {
		if !remove[i] {
			kept = append(kept, line)
		}
	}
	next := strings.Join(kept, "\n")
	if next == string(content) {
		return 0, nil
	}
	if strings.TrimSpace(next) == "" {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return 0, fmt.Errorf("remove .gitignore: %w", err)
		}
		writef(out, "removed  .gitignore (no entries left)\n")
		return 1, nil
	}
	if err := fsx.WriteFile(path, []byte(next)); err != nil {
		return 0, fmt.Errorf("write .gitignore: %w", err)
	}
	suffix := "ies"
	if len(drop) == 1 {
		suffix = "y"
	}
	writef(out, "updated  .gitignore (dropped %d good-vibes entr%s)\n", len(drop), suffix)
	return 1, nil
}

// plannedIgnoreDrops returns the planned entries whose covered path is gone
// after apply. An entry that still covers something is left alone.
func plannedIgnoreDrops(dir string, items []uninstallItem) (map[string]bool, error) {
	drop := make(map[string]bool)
	for _, item := range items {
		if item.Action != actionRemove || item.Kind != kindIgnore {
			continue
		}
		covered := strings.TrimSuffix(item.Path, "/")
		_, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(covered)))
		if err == nil {
			continue
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("check ignored path %s: %w", covered, err)
		}
		drop[item.Path] = true
	}
	return drop, nil
}

// markIgnoreEntries marks the entry lines to drop. It only matches inside a
// known good-vibes section, so a person's identical line elsewhere stays.
func markIgnoreEntries(
	lines []string,
	drop map[string]bool,
	known map[string][]string,
) []bool {
	remove := make([]bool, len(lines))
	section := ""
	for i, raw := range lines {
		line := strings.TrimSpace(raw)
		if _, ok := known[line]; ok {
			section = line
			continue
		}
		if line == "" || strings.HasPrefix(line, "#") {
			section = ""
			continue
		}
		if section != "" && drop[line] {
			remove[i] = true
		}
	}
	return remove
}

// dropEmptyIgnoreSections marks a header whose entries are all removed, along
// with the blank line init put before it.
func dropEmptyIgnoreSections(
	lines []string,
	known map[string][]string,
	remove []bool,
) {
	for i, raw := range lines {
		line := strings.TrimSpace(raw)
		if _, ok := known[line]; !ok || remove[i] {
			continue
		}
		if ignoreSectionHasEntry(lines, known, remove, i+1) {
			continue
		}
		remove[i] = true
		if i > 0 && strings.TrimSpace(lines[i-1]) == "" {
			remove[i-1] = true
		}
	}
}

// ignoreSectionHasEntry reports whether any line under a header survives.
func ignoreSectionHasEntry(
	lines []string,
	known map[string][]string,
	remove []bool,
	start int,
) bool {
	for j := start; j < len(lines); j++ {
		next := strings.TrimSpace(lines[j])
		if next == "" {
			return false
		}
		if _, ok := known[next]; ok {
			return false
		}
		if !remove[j] {
			return true
		}
	}
	return false
}

// pruneUninstallDirs removes each candidate folder only when it is empty,
// deepest first, so nested skill and site folders fall away together.
func pruneUninstallDirs(dir string, candidates []string) {
	seen := map[string]bool{}
	var dirs []string
	add := func(candidate string) {
		if candidate == dir || !strings.HasPrefix(candidate, dir+string(filepath.Separator)) {
			return
		}
		if seen[candidate] {
			return
		}
		seen[candidate] = true
		dirs = append(dirs, candidate)
	}
	for _, candidate := range candidates {
		for candidate != dir && strings.HasPrefix(candidate, dir+string(filepath.Separator)) {
			add(candidate)
			candidate = filepath.Dir(candidate)
		}
	}
	for _, name := range []string{".agents/skills", ".agents", ".claude/skills", ".claude"} {
		full := filepath.Join(dir, filepath.FromSlash(name))
		if !seen[full] {
			seen[full] = true
			dirs = append(dirs, full)
		}
	}
	slices.SortFunc(dirs, func(a, b string) int {
		return strings.Count(b, string(filepath.Separator)) -
			strings.Count(a, string(filepath.Separator))
	})
	for _, folder := range dirs {
		pruneEmptyDir(folder)
	}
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
// all moves .good-vibes/ from keep to remove, so its ignore entry can go too.
func (c *command) planUninstall(
	dir string,
	cfg config.Config,
	all bool,
) (uninstallPlan, error) {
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
	if err := planKeptState(dir, cfg, all, &plan); err != nil {
		return uninstallPlan{}, err
	}
	if err := planIgnoreEntries(dir, &plan); err != nil {
		return uninstallPlan{}, err
	}
	return plan, nil
}

// planUserState classifies the state good-vibes keeps outside the repo: the
// managed skill stubs in each harness folder and the user config and cache
// folders. Files without the managed marker are kept and named.
func (c *command) planUserState() (uninstallPlan, error) {
	var plan uninstallPlan
	home, err := c.app.Home()
	if err != nil {
		return uninstallPlan{}, fmt.Errorf("find home directory: %w", err)
	}
	for _, harness := range skillHarnessNames() {
		root := filepath.Join(home, filepath.FromSlash(userSkillDirs[harness]))
		info, err := os.Stat(root)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return uninstallPlan{}, fmt.Errorf("check %s: %w", root, err)
		}
		if !info.IsDir() {
			continue
		}
		for _, skill := range templates.SkillNames() {
			planUserStub(home, filepath.Join(root, templates.SkillName(skill), "SKILL.md"), &plan)
			planUserStub(home, filepath.Join(root, templates.LegacyStubName(skill), "SKILL.md"), &plan)
		}
	}
	configDir, err := c.userConfigDir()
	if err != nil {
		return uninstallPlan{}, err
	}
	cacheDir, err := c.userCacheDir()
	if err != nil {
		return uninstallPlan{}, err
	}
	planUserFolder(home, configDir, "user config", &plan)
	planUserFolder(home, cacheDir, "user cache", &plan)
	return plan, nil
}

// planUserStub classifies one user-level stub file by the managed marker. A
// marker-less file belongs to the person and is reported, not removed.
func planUserStub(home, path string, plan *uninstallPlan) {
	state, _, err := stubStateAt(path)
	if err != nil {
		plan.Items = append(plan.Items, uninstallItem{
			Path: displaySkillPath(home, path), Full: path, Kind: kindFile,
			Action: actionKeep, Reason: err.Error(),
		})
		return
	}
	switch state {
	case stubMissing:
		return
	case stubManaged:
		plan.Items = append(plan.Items, uninstallItem{
			Path: displaySkillPath(home, path), Full: path, Kind: kindFile,
			Action: actionRemove, Reason: "managed skill stub",
		})
	case stubForeign:
		plan.Items = append(plan.Items, uninstallItem{
			Path: displaySkillPath(home, path), Full: path, Kind: kindFile,
			Action: actionKeep, Reason: "not managed by good-vibes",
		})
	}
}

// planUserFolder lists a user config or cache folder when it is present.
func planUserFolder(home, path, reason string, plan *uninstallPlan) {
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	if err != nil {
		plan.Items = append(plan.Items, uninstallItem{
			Path: displaySkillPath(home, path), Full: path, Kind: kindDir,
			Action: actionKeep, Reason: err.Error(),
		})
		return
	}
	if !info.IsDir() {
		return
	}
	plan.Items = append(plan.Items, uninstallItem{
		Path: displaySkillPath(home, path), Full: path, Kind: kindDir,
		Action: actionRemove, Reason: reason,
	})
}

// planConfigFiles classifies good-vibes.toml and rumdl.toml. An edited config is
// never removed without a yes, because it may serve the project on its own.
func planConfigFiles(dir string, plan *uninstallPlan) error {
	for _, spec := range []struct {
		path      string
		template  string
		reason    string
		normalize func([]byte) []byte
	}{
		{
			path: config.ProjectFile, template: templates.TemplateConfig,
			reason: "matches the embedded config", normalize: normalizeMinVersion,
		},
		{path: "rumdl.toml", template: templates.TemplateRumdl, reason: "matches the embedded rumdl config"},
		{path: "REVIEW.md", template: templates.TemplateReview, reason: "matches the embedded review starter"},
	} {
		want, err := templates.Render(spec.template, templates.Data{})
		if err != nil {
			return err
		}
		item, ok, err := managedFileItemWith(
			dir,
			spec.path,
			want,
			spec.normalize,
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
		want, err := templates.HighLevelStarter(name, doc.Template)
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
	known := knownIgnoreSections()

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
			if plannedForRemoval(plan, covered) {
				plan.Items = append(plan.Items, uninstallItem{
					Path: line, Kind: kindIgnore, Action: actionRemove,
					Reason: "path " + covered + " is removed by this plan",
				})
				continue
			}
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

// plannedForRemoval reports whether a path that still exists on disk is
// already slated for removal by another planned item.
func plannedForRemoval(plan *uninstallPlan, covered string) bool {
	for _, item := range plan.Items {
		if item.Action != actionRemove {
			continue
		}
		switch item.Kind {
		case kindFile, kindDir, kindLink:
		default:
			continue
		}
		if strings.TrimSuffix(item.Path, "/") == covered {
			return true
		}
	}
	return false
}

// knownIgnoreSections maps each good-vibes section header to the entries init
// can write under it, including every site starter's build output.
func knownIgnoreSections() map[string][]string {
	known := make(map[string][]string, len(gitignoreSections)+1)
	for _, section := range gitignoreSections {
		known[section.header] = append(known[section.header], section.entries...)
	}
	for _, starter := range templates.Sites() {
		if len(starter.Ignore) > 0 {
			known["# build output"] = append(known["# build output"], starter.Ignore...)
		}
	}
	return known
}

// planKeptState names the runtime state and person-owned folders uninstall
// leaves behind by default. all moves .good-vibes/ to the remove list.
func planKeptState(dir string, cfg config.Config, all bool, plan *uninstallPlan) error {
	if exists(dir, ".good-vibes") {
		action := actionKeep
		reason := "run history and worktrees; pass --all to remove"
		if all {
			action = actionRemove
			reason = "run history and worktrees; worktrees are unregistered first"
		}
		plan.Items = append(plan.Items, uninstallItem{
			Path: ".good-vibes", Kind: kindDir, Action: action, Reason: reason,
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
	return managedFileItemWith(dir, rel, want, nil, match, edit, matchReason, editReason)
}

// managedFileItemWith is managedFileItem with an optional normalize applied to
// both sides before comparing. Init's config template uses it for min_version.
func managedFileItemWith(
	dir, rel string,
	want []byte,
	normalize func([]byte) []byte,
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
	if normalize != nil {
		content = normalize(content)
		want = normalize(want)
	}
	if bytes.Equal(content, want) {
		return uninstallItem{Path: rel, Kind: kindFile, Action: match, Reason: matchReason}, true, nil
	}
	return uninstallItem{Path: rel, Kind: kindFile, Action: edit, Reason: editReason}, true, nil
}

// normalizeMinVersion blanks the min_version line so an untouched config
// matches whichever release wrote it, including a commented pre-floor example.
// A hand-raised floor alone does not make the config count as edited.
func normalizeMinVersion(content []byte) []byte {
	lines := bytes.Split(content, []byte("\n"))
	for i, line := range lines {
		trimmed := bytes.TrimSpace(line)
		if bytes.HasPrefix(trimmed, []byte("min_version =")) ||
			bytes.HasPrefix(trimmed, []byte("# min_version =")) {
			lines[i] = []byte(`min_version = "<floor>"`)
		}
	}
	return bytes.Join(lines, []byte("\n"))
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
