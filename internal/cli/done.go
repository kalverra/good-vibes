package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/docs"
	"github.com/kalverra/good-vibes/internal/gitx"
	"github.com/kalverra/good-vibes/internal/markdown"
	"github.com/kalverra/good-vibes/internal/orchestrate"
)

func (c *command) doneCmd() *cobra.Command {
	var force bool
	cmd := &cobra.Command{
		Use:   "done <slug>...",
		Short: "Close changes and write their ADRs",
		Long: "Writes docs/decisions/<slug>.md from each change's proposal and close-out,\n" +
			"then deletes its folder. Refuses while tasks or reviews are unchecked, the\n" +
			"final gate is unapproved, or closeout.md is missing, unless --force is set.\n" +
			"With several slugs it checks every change before it writes anything, then\n" +
			"closes them in dependency order. If any change is not ready, it closes none\n" +
			"and names every problem by slug.",
		Example: `good-vibes done rate-limit-api
good-vibes done rate-limit-api audit-log --force`,
		Args: cobra.MinimumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			return c.done(args, force)
		},
	}
	cmd.Flags().
		BoolVar(&force, "force", false, "close without all tasks or close-out; replace an existing ADR")
	return cmd
}

// done plans every change first, then closes them in dependency order. A batch
// that has any problem writes nothing and names each problem by slug.
func (c *command) done(args []string, force bool) error {
	loaded, dir, err := c.load()
	if err != nil {
		return err
	}
	decisionsDir, ok := loaded.Config.DecisionsDir(dir)
	if !ok {
		return errors.New(`no "decision" doc type is configured; add [docs.types.decision] to good-vibes.toml`)
	}
	scan, err := docs.NewTree(dir, loaded.Config.Docs).Scan()
	if err != nil {
		return err
	}
	runStore := orchestrate.NewStore(dir)
	checks := c.doneChecks(decisionsDir, scan, runStore, force)

	store := c.store(loaded, dir)
	adrPath := func(slug string) string { return filepath.Join(decisionsDir, slug+".md") }
	plans := make(map[string]*change.DonePlan, len(args))
	problems := make([]doneProblem, 0, len(args))
	seen := make(map[string]bool, len(args))
	for _, slug := range args {
		if seen[slug] {
			problems = append(
				problems,
				doneProblem{slug: slug, reason: fmt.Sprintf("change %q is listed twice; close it once", slug)},
			)
			continue
		}
		seen[slug] = true
		plan, err := store.PlanDone(slug, change.DoneOptions{
			ADRPath:    adrPath(slug),
			Force:      force,
			Checks:     checks,
			Provenance: doneProvenance(dir, loaded.Config, runStore, scan, store, slug),
		})
		if err != nil {
			problems = append(problems, doneProblem{slug: slug, reason: err.Error()})
			continue
		}
		plans[slug] = plan
	}

	var order []string
	if len(problems) == 0 {
		order, err = change.OrderDone(store, args)
		if err != nil {
			// No order means no change in the batch can close, so every slug
			// carries the reason.
			for _, slug := range args {
				problems = append(problems, doneProblem{slug: slug, reason: err.Error()})
			}
		}
	}
	if len(problems) > 0 {
		if len(args) == 1 {
			return errors.New(problems[0].reason)
		}
		printDoneProblems(c.app.Stdout, problems, len(args))
		return ErrNothingClosed
	}

	closed := make([]string, 0, len(order))
	var cleanup []string
	if force {
		writef(c.app.Stdout, "forced: skipped %s\n", forcedSkips)
	}
	for i, slug := range order {
		result, err := plans[slug].Apply()
		if err != nil {
			return fmt.Errorf(
				"%w; closed: %s; not closed: %s",
				err,
				listOrNone(closed),
				listOrNone(order[i:]),
			)
		}
		writef(c.app.Stdout, "wrote    %s\n", relative(dir, result.ADRPath))
		writef(c.app.Stdout, "removed  %s\n", relative(dir, result.Removed))
		closed = append(closed, slug)
		if err := c.cleanupRun(dir, loaded.Config.Change.BranchPrefix, slug); err != nil {
			cleanup = append(cleanup, fmt.Sprintf("%s: %v", slug, err))
		}
	}
	if len(cleanup) > 0 {
		return fmt.Errorf(
			"closed %s, but cleanup failed:\n  %s",
			strings.Join(closed, ", "),
			strings.Join(cleanup, "\n  "),
		)
	}
	return nil
}

// forcedSkips names every check `--force` bypasses, so a forced close reports
// what did not run. The unfinished-run check and the ADR id clash still run.
const forcedSkips = "the unfinished-task, open-review, missing-close-out, " +
	"final-gate, and existing-ADR checks"

// doneChecks builds the checks that need config, the docs tree, or a run store,
// which `change` cannot import. PlanDone runs them before it renders an ADR, so
// a batch runs every check before its first write.
func (c *command) doneChecks(
	decisionsDir string,
	scan docs.Scan,
	runStore *orchestrate.Store,
	force bool,
) []change.DoneCheck {
	adrPath := func(slug string) string { return filepath.Join(decisionsDir, slug+".md") }
	return []change.DoneCheck{
		func(ch *change.Change) error {
			run, ok, err := runStore.Unfinished(ch.Slug)
			if err != nil {
				return err
			}
			if ok {
				return fmt.Errorf(
					"run %s is unfinished for %q; finish it before closing the change",
					run.ID,
					ch.Slug,
				)
			}
			return nil
		},
		func(ch *change.Change) error {
			if force {
				return nil
			}
			run, err := runStore.Latest(ch.Slug)
			switch {
			case errors.Is(err, orchestrate.ErrNoRun):
				return nil
			case err != nil:
				return err
			case run.Gate != nil && run.Gate.Stage != orchestrate.GateStageApproved:
				return fmt.Errorf(
					"run %s for %q has not passed the final gate (stage: %s); resume with `good-vibes implement %s --run %s` or use --force",
					run.ID,
					ch.Slug,
					run.Gate.Stage,
					ch.Slug,
					run.ID,
				)
			}
			return nil
		},
		func(ch *change.Change) error {
			id := change.ADRID(ch.Slug)
			for _, doc := range scan.Docs {
				if doc.Meta.ID == id && doc.Path != adrPath(ch.Slug) {
					return fmt.Errorf("doc id %q is already used by %s; rename that doc's id", id, doc.Rel)
				}
			}
			return nil
		},
	}
}

// doneProblem is one reason a `done` batch closed nothing.
type doneProblem struct {
	slug   string
	reason string
}

// printDoneProblems prints one block per slug, in the order the problems were
// found, then a summary line naming how many changes are not ready.
func printDoneProblems(w io.Writer, problems []doneProblem, total int) {
	order := make([]string, 0, len(problems))
	reasons := make(map[string][]string, len(problems))
	for _, problem := range problems {
		if _, ok := reasons[problem.slug]; !ok {
			order = append(order, problem.slug)
		}
		reasons[problem.slug] = append(reasons[problem.slug], problem.reason)
	}
	for _, slug := range order {
		writef(w, "%s:\n", slug)
		for _, reason := range reasons[slug] {
			writef(w, "  - %s\n", reason)
		}
	}
	writef(w, "%s\n", doneSummary(len(order), total))
}

// doneSummary reports a refused batch. The count is the changes that have a
// problem, not the problems.
func doneSummary(notReady, total int) string {
	noun := "changes"
	if total == 1 {
		noun = "change"
	}
	verb := "are"
	if notReady == 1 {
		verb = "is"
	}
	return fmt.Sprintf("nothing closed: %d of %d %s %s not ready", notReady, total, noun, verb)
}

// listOrNone renders a slug list for an error, or "none" when it is empty.
func listOrNone(slugs []string) string {
	if len(slugs) == 0 {
		return "none"
	}
	return strings.Join(slugs, ", ")
}

// cleanupRun removes a closed change's run worktree, leftover lane worktrees and
// branches, hidden checkpoint refs, and local run branch. A branch that is
// unmerged or currently checked out is left alone.
func (c *command) cleanupRun(dir, branchPrefix, slug string) error {
	repo := gitx.New(dir)
	if !repo.IsRepo() {
		return nil
	}
	worktreeDir := filepath.Join(dir, ".good-vibes", "worktrees", slug)
	branch := branchPrefix + slug
	if run, err := orchestrate.NewStore(dir).Latest(slug); err == nil {
		if run.Worktree != "" {
			worktreeDir = run.Worktree
		}
		if run.Branch != "" {
			branch = run.Branch
		}
	} else if !errors.Is(err, orchestrate.ErrNoRun) {
		return err
	}
	if _, err := os.Stat(worktreeDir); err == nil {
		if err := repo.RemoveWorktree(worktreeDir); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("check worktree %s: %w", worktreeDir, err)
	}
	if err := repo.RemoveLaneWorktrees(worktreeDir, branch); err != nil {
		return err
	}
	if _, err := repo.DeleteRefsWithPrefix("refs/good-vibes/" + slug + "/"); err != nil {
		return err
	}
	if _, err := repo.DeleteMergedBranch(branch); err != nil {
		return err
	}
	return nil
}

var handoffPhasePattern = regexp.MustCompile(`^phase-\d+\.md$`)

// doneProvenance gathers historical code directories and related living doc
// IDs for a closing change. Gathering is best-effort: missing git state or
// handoffs leave provenance empty without failing `done`.
func doneProvenance(
	dir string,
	cfg config.Config,
	runStore *orchestrate.Store,
	scan docs.Scan,
	store *change.Store,
	slug string,
) change.DoneProvenance {
	ch, err := store.Get(slug)
	if err != nil {
		ch = nil
	}
	changedPaths := gatherChangedPaths(dir, runStore, ch, slug)
	return change.DoneProvenance{
		Touched: collapseTouchedDirs(dir, cfg, slug, changedPaths),
		Related: collectRelatedDocIDs(scan, changedPaths, ch),
	}
}

// gatherChangedPaths returns project-relative paths changed by the change,
// preferring the latest run's diff from run.Base to its branch or HEAD and
// falling back to handoff Files touched bullets.
func gatherChangedPaths(
	dir string,
	runStore *orchestrate.Store,
	ch *change.Change,
	slug string,
) []string {
	if paths, ok := runDiffPaths(dir, runStore, slug); ok {
		return paths
	}
	if ch == nil {
		return nil
	}
	return handoffFilesTouched(ch.HandoffsDir())
}

// runDiffPaths returns the git diff paths for the latest run of slug when a
// run with a reachable Base exists.
func runDiffPaths(dir string, runStore *orchestrate.Store, slug string) ([]string, bool) {
	run, err := runStore.Latest(slug)
	if err != nil || run.Base == "" {
		return nil, false
	}
	repo := gitx.New(dir)
	if !repo.IsRepo() {
		return nil, false
	}
	if _, ok, err := repo.RefHash(run.Base); err != nil || !ok {
		return nil, false
	}
	head := "HEAD"
	if run.Branch != "" {
		branchRef := "refs/heads/" + strings.TrimPrefix(run.Branch, "refs/heads/")
		if _, ok, err := repo.RefHash(branchRef); err == nil && ok {
			head = branchRef
		}
	}
	paths, err := repo.ChangedBetween(run.Base, head)
	if err != nil {
		return nil, false
	}
	return paths, true
}

// handoffFilesTouched extracts project-relative paths from Files touched
// sections across phase-*.md handoffs.
func handoffFilesTouched(handoffsDir string) []string {
	entries, err := os.ReadDir(handoffsDir)
	if err != nil {
		return nil
	}
	var paths []string
	for _, entry := range entries {
		if entry.IsDir() || !handoffPhasePattern.MatchString(entry.Name()) {
			continue
		}
		//nolint:gosec // entry.Name() is a plain phase-<n>.md filename inside handoffsDir.
		content, err := os.ReadFile(filepath.Join(handoffsDir, entry.Name()))
		if err != nil {
			continue
		}
		section := filesTouchedSection(string(content))
		if section == "" {
			continue
		}
		paths = append(paths, extractBulletPaths(section)...)
	}
	return paths
}

// filesTouchedSection returns the body of a `## Files touched` or
// `**Files touched**` block in a handoff.
func filesTouchedSection(body string) string {
	if section, ok := markdown.SectionBody(body, "Files touched"); ok {
		return section
	}
	var lines []string
	inSection := false
	for line := range strings.SplitSeq(body, "\n") {
		trimmed := strings.TrimSpace(line)
		if !inSection {
			if strings.EqualFold(trimmed, "**Files touched**") {
				inSection = true
			}
			continue
		}
		if strings.HasPrefix(trimmed, "#") ||
			(strings.HasPrefix(trimmed, "**") && strings.HasSuffix(trimmed, "**") && len(trimmed) > 4) {
			break
		}
		lines = append(lines, line)
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

// collapseTouchedDirs excludes change metadata, .good-vibes, and docs paths,
// collapses each remaining file path to its parent directory (keeping
// top-level files as their filename), deduplicates, and sorts.
func collapseTouchedDirs(dir string, cfg config.Config, slug string, paths []string) []string {
	changesRel := relSlash(dir, cfg.ChangesDir(dir))
	changePrefix := path.Join(changesRel, slug)
	docsRel := relSlash(dir, cfg.DocsDir(dir))

	seen := map[string]bool{}
	for _, raw := range paths {
		p := cleanRelPath(raw)
		if p == "" {
			continue
		}
		if hasPathPrefix(p, changePrefix) || hasPathPrefix(p, ".good-vibes") {
			continue
		}
		if docsRel != "" && docsRel != "." && hasPathPrefix(p, docsRel) {
			continue
		}
		parent := path.Dir(p)
		if parent == "." {
			parent = p
		}
		seen[parent] = true
	}
	return sortedKeys(seen)
}

// collectRelatedDocIDs returns sorted, unique IDs of non-decision docs whose
// relative path appeared in changedPaths or in the run summary's Docs checked.
func collectRelatedDocIDs(scan docs.Scan, changedPaths []string, ch *change.Change) []string {
	docPaths := map[string]bool{}
	for _, raw := range changedPaths {
		if p := cleanRelPath(raw); p != "" {
			docPaths[p] = true
		}
	}
	if ch != nil {
		if content, err := os.ReadFile(ch.SummaryPath()); err == nil {
			if section, ok := markdown.SectionBody(string(content), change.SummaryDocsHeading); ok {
				for _, p := range extractBulletPaths(section) {
					docPaths[p] = true
				}
			}
		}
	}
	ids := map[string]bool{}
	for _, doc := range scan.Docs {
		if doc.Meta.Type == "decision" || doc.Meta.ID == "" {
			continue
		}
		if docPaths[doc.Rel] {
			ids[doc.Meta.ID] = true
		}
	}
	return sortedKeys(ids)
}

// extractBulletPaths parses markdown bullet lines for project-relative paths.
func extractBulletPaths(body string) []string {
	var paths []string
	for line := range strings.SplitSeq(body, "\n") {
		trimmed := strings.TrimSpace(line)
		var rest string
		switch {
		case strings.HasPrefix(trimmed, "- "):
			rest = strings.TrimSpace(trimmed[2:])
		case strings.HasPrefix(trimmed, "* "):
			rest = strings.TrimSpace(trimmed[2:])
		default:
			continue
		}
		if rest == "" {
			continue
		}
		var candidate string
		if strings.HasPrefix(rest, "`") {
			if end := strings.Index(rest[1:], "`"); end >= 0 {
				candidate = rest[1 : 1+end]
			}
		} else if fields := strings.Fields(rest); len(fields) > 0 {
			candidate = strings.TrimRight(fields[0], ",;:")
		}
		if strings.EqualFold(candidate, "none") || strings.EqualFold(candidate, "none.") {
			continue
		}
		if p := cleanRelPath(candidate); p != "" {
			paths = append(paths, p)
		}
	}
	return paths
}

// cleanRelPath normalizes a candidate project-relative slash path, returning ""
// for empty, rooted, escaping, or glob-like values.
func cleanRelPath(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	p := path.Clean(filepath.ToSlash(trimmed))
	if p == "" || p == "." || p == ".." || strings.HasPrefix(p, "../") ||
		strings.HasPrefix(p, "/") || strings.ContainsAny(p, "*?[") {
		return ""
	}
	return p
}

// hasPathPrefix reports whether p equals prefix or lies under prefix/.
func hasPathPrefix(p, prefix string) bool {
	return p == prefix || strings.HasPrefix(p, prefix+"/")
}

// relSlash returns target relative to base in slash form, or "" on error.
func relSlash(base, target string) string {
	rel, err := filepath.Rel(base, target)
	if err != nil {
		return ""
	}
	return path.Clean(filepath.ToSlash(rel))
}

// sortedKeys returns the sorted keys of a non-empty set, or nil when empty.
func sortedKeys(set map[string]bool) []string {
	if len(set) == 0 {
		return nil
	}
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
