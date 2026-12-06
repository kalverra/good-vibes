// Package fix rewrites the mechanical drift good-vibes can name: ADR folders,
// ADR summaries and closed dates, Markdown layout, configured formatters,
// generated doc regions, and the docs index. It runs in a fixed order because
// later steps read what earlier steps wrote, and every step compares bytes
// before writing, so a second run changes nothing.
//
// check reports drift and stays read-only; fix is the one command that rewrites
// the files it owns or a configured formatter owns.
package fix

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/docs"
	"github.com/kalverra/good-vibes/internal/docs/generated"
	"github.com/kalverra/good-vibes/internal/gate"
	"github.com/kalverra/good-vibes/internal/gitx"
)

// Options configures one fix run.
type Options struct {
	// ProjectDir is the project root.
	ProjectDir string
	// Config is the merged configuration.
	Config config.Config
	// Fast skips generated regions, so a hook or a turn stays quick. The index
	// step still runs, because it is cheap and reads front matter.
	Fast bool
	// NoChecks skips the project's fix = true checks, for a caller that runs
	// them already, such as the gate.
	NoChecks bool
	// Changed scopes the Markdown and configured-check steps to repo-relative
	// slash paths. Nil means no filter: every Markdown file and every changed
	// path the gate would see.
	Changed []string
}

// Step records what one step did.
type Step struct {
	// Name is the step's fixed order name, such as "adr-folders" or "index".
	Name string
	// Wrote holds the repo-relative slash paths this step changed or removed.
	Wrote []string
	// Note says why a step did nothing worth a write, such as a skipped ADR
	// with no git history.
	Note string
}

// run carries one Run's state while it walks the steps.
type run struct {
	ctx   context.Context
	opts  Options
	steps []Step
	errs  []error
}

// Run executes the steps in a fixed order. Later steps read what earlier ones
// wrote: folders first so every later path is final, then summaries and dates,
// then Markdown and the configured fixers, then generated regions, then the
// index that reads the final front matter. A step that fails does not hide the
// steps after it; Run returns the first failure at the end.
func Run(ctx context.Context, opts Options) ([]Step, error) {
	r := &run{ctx: ctx, opts: opts}
	r.step("adr-folders", r.adrFolders)
	r.step("adr-summary", r.adrSummaries)
	r.step("adr-dates", r.adrDates)
	r.step("markdown", r.markdown)
	r.step("checks", r.checks)
	r.step("generated", r.generated)
	r.step("index", r.index)
	if len(r.errs) > 0 {
		return r.steps, r.errs[0]
	}
	return r.steps, nil
}

// step runs one step and records its result.
func (r *run) step(name string, fn func() (Step, error)) {
	step, err := fn()
	step.Name = name
	r.steps = append(r.steps, step)
	if err != nil {
		r.errs = append(r.errs, fmt.Errorf("%s: %w", name, err))
	}
}

// tree returns the docs tree for the project.
func (r *run) tree() *docs.Tree {
	return docs.NewTree(r.opts.ProjectDir, r.opts.Config.Docs)
}

// adrFolders files every ADR under its area folder and rewrites relative links
// so they follow it. It uses the same planner and relocator as `docs area
// sync`, so the move rules do not fork.
func (r *run) adrFolders() (Step, error) {
	var step Step
	decisions, ok := docs.DecisionsFor(r.opts.Config, r.opts.ProjectDir)
	if !ok {
		step.Note = "no decision doc type configured"
		return step, nil
	}
	if len(r.opts.Config.Docs.Areas) == 0 {
		step.Note = "no docs areas declared"
		return step, nil
	}
	scan, err := r.tree().Scan()
	if err != nil {
		return step, err
	}
	moves := scan.PlanMoves(decisions, nil)
	if len(moves) == 0 {
		return step, nil
	}
	sources, err := scan.RelocateSources(r.opts.Config.ChangesDir(r.opts.ProjectDir))
	if err != nil {
		return step, err
	}
	changed, err := docs.Relocate(r.opts.ProjectDir, sources, moves)
	step.Wrote = filesChanged(changed, moves, r.opts.ProjectDir)
	return step, err
}

// adrSummaries rewrites an ADR summary that is not one plain sentence. It calls
// the same fixer as `docs lint --fix`.
func (r *run) adrSummaries() (Step, error) {
	var step Step
	scan, err := r.tree().Scan()
	if err != nil {
		return step, err
	}
	var written []string
	written, err = scan.FixSummaries(r.opts.Config.Docs.Lint.SummaryMax)
	step.Wrote = written
	return step, err
}

// adrDates writes the closed date from git history on every ADR that has none.
// It calls the same planner and writer as `docs dates`, so an ADR with no git
// history stays skipped and is named in the note.
func (r *run) adrDates() (Step, error) {
	var step Step
	scan, err := r.tree().Scan()
	if err != nil {
		return step, err
	}
	plan, err := scan.PlanDates(gitx.New(r.opts.ProjectDir).FirstAddedDate)
	if err != nil {
		return step, err
	}
	var written []string
	written, err = scan.SetClosedDates(plan.Dates)
	step.Wrote = written
	if len(plan.Skipped) > 0 {
		step.Note = "skipped " + strings.Join(plan.Skipped, ", ") + ": no git history"
	}
	return step, err
}

// markdown reflows the Markdown this run touched with rumdl's fixer. It uses
// the same optional-tool gate as check.Markdown: a project without rumdl.toml,
// or a machine without rumdl, gets a note instead of a failure. Change
// documents always join the set, so a proposal or design an agent just wrote is
// reflowed even when the changed set does not list it.
func (r *run) markdown() (Step, error) {
	var step Step
	paths := r.markdownPaths()
	if len(paths) == 0 {
		step.Note = "no changed Markdown"
		return step, nil
	}
	if _, err := os.Stat(filepath.Join(r.opts.ProjectDir, "rumdl.toml")); err != nil {
		step.Note = "no rumdl.toml"
		return step, nil //nolint:nilerr // the Markdown config is optional
	}
	bin, err := exec.LookPath("rumdl")
	if err != nil {
		step.Note = "rumdl not installed"
		return step, nil //nolint:nilerr // the linter is optional
	}
	before := digestFiles(r.opts.ProjectDir, paths)
	args := append([]string{"check", "--fix", "--quiet"}, paths...)
	//nolint:gosec // rumdl comes from PATH and paths come from the project tree
	cmd := exec.CommandContext(r.ctx, bin, args...)
	cmd.Dir = r.opts.ProjectDir
	output, err := cmd.CombinedOutput()
	step.Wrote = digestChanges(before, digestFiles(r.opts.ProjectDir, paths))
	if err != nil {
		return step, fmt.Errorf("rumdl: %s", strings.TrimSpace(string(output)))
	}
	return step, nil
}

// markdownPaths lists the Markdown files the Markdown step owns. A nil Changed
// means no filter, so every Markdown file in the project is in the set; a
// filtered run takes the changed Markdown plus every change document. Ephemeral
// handoff files under a change's handoffs folder stay out, matching check and
// the shared rumdl config.
func (r *run) markdownPaths() []string {
	var paths []string
	if r.opts.Changed == nil {
		paths = walkMarkdown(r.opts.ProjectDir)
	} else {
		for _, rel := range r.opts.Changed {
			if strings.HasSuffix(rel, ".md") {
				paths = append(paths, rel)
			}
		}
		paths = append(paths, walkMarkdown(r.opts.Config.ChangesDir(r.opts.ProjectDir))...)
	}
	files := existingFiles(r.opts.ProjectDir, paths)
	changesRel := r.changesRelDir()
	filtered := files[:0]
	for _, rel := range files {
		if isChangeHandoff(rel, changesRel) {
			continue
		}
		filtered = append(filtered, rel)
	}
	return filtered
}

// changesRelDir returns the project-relative slash path to the configured
// changes folder, or "" when it sits outside the project root.
func (r *run) changesRelDir() string {
	rel, err := filepath.Rel(r.opts.ProjectDir, r.opts.Config.ChangesDir(r.opts.ProjectDir))
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return ""
	}
	return filepath.ToSlash(rel)
}

// isChangeHandoff reports whether a project-relative slash path sits under a
// change's handoffs folder (<changes>/<slug>/handoffs/...).
func isChangeHandoff(rel, changesRel string) bool {
	if changesRel == "" {
		return false
	}
	prefix := strings.Trim(changesRel, "/") + "/"
	if !strings.HasPrefix(rel, prefix) {
		return false
	}
	_, rest, ok := strings.Cut(strings.TrimPrefix(rel, prefix), "/")
	if !ok {
		return false
	}
	return strings.HasPrefix(rest, change.HandoffsDir+"/")
}

// walkMarkdown lists every Markdown file under root, skipping hidden folders so
// a worktree or a tool cache never joins the set. A missing root is empty.
func walkMarkdown(root string) []string {
	var paths []string
	_ = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return nil //nolint:nilerr // a missing or unreadable folder is empty
		}
		if entry.IsDir() {
			if path != root && strings.HasPrefix(entry.Name(), ".") {
				return fs.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(entry.Name(), ".md") {
			paths = append(paths, path)
		}
		return nil
	})
	return paths
}

// existingFiles turns filesystem paths into sorted, unique project-relative
// slash paths, dropping anything that no longer exists.
func existingFiles(dir string, paths []string) []string {
	seen := make(map[string]bool, len(paths))
	files := make([]string, 0, len(paths))
	for _, path := range paths {
		abs := path
		if !filepath.IsAbs(abs) {
			abs = filepath.Join(dir, filepath.FromSlash(path))
		}
		info, err := os.Stat(abs)
		if err != nil || info.IsDir() {
			continue
		}
		rel, err := filepath.Rel(dir, abs)
		if err != nil {
			continue
		}
		rel = filepath.ToSlash(rel)
		if seen[rel] {
			continue
		}
		seen[rel] = true
		files = append(files, rel)
	}
	sort.Strings(files)
	return files
}

// digestFiles hashes the given project-relative files, skipping ones that do
// not exist.
func digestFiles(dir string, paths []string) map[string]string {
	digests := make(map[string]string, len(paths))
	for _, rel := range paths {
		abs := filepath.Join(dir, filepath.FromSlash(rel))
		content, err := os.ReadFile(abs) //nolint:gosec // rel comes from the project tree
		if err != nil {
			continue
		}
		sum := sha256.Sum256(content)
		digests[rel] = hex.EncodeToString(sum[:])
	}
	return digests
}

// digestChanges returns the sorted paths whose digest differs.
func digestChanges(before, after map[string]string) []string {
	var changed []string
	for rel, digest := range after {
		if before[rel] != digest {
			changed = append(changed, rel)
		}
	}
	sort.Strings(changed)
	return changed
}

// checks runs the project's fix = true checks through the gate, in config
// order, with no store. The gate scopes them to the changed set and hands each
// fixer's writes to the next. A failure is returned after the step, so the
// generated and index steps still run and their writes are not hidden.
func (r *run) checks() (Step, error) {
	var step Step
	if r.opts.NoChecks {
		step.Note = "skipped by --no-checks"
		return step, nil
	}
	fixes := make([]config.CheckConfig, 0, len(r.opts.Config.Implement.Verify.Checks))
	for _, check := range r.opts.Config.Implement.Verify.Checks {
		if check.Fix {
			fixes = append(fixes, check)
		}
	}
	if len(fixes) == 0 {
		step.Note = "no fix = true checks"
		return step, nil
	}
	result := gate.Run(r.ctx, gate.Options{
		Dir:     r.opts.ProjectDir,
		Config:  config.VerifyConfig{Checks: fixes, Parallel: r.opts.Config.Implement.Verify.Parallel},
		Changed: r.opts.Changed,
	})
	for _, check := range result.Checks {
		step.Wrote = append(step.Wrote, check.Changed...)
	}
	sort.Strings(step.Wrote)
	step.Wrote = uniqueStrings(step.Wrote)
	if failed := result.FailedNames(); len(failed) > 0 {
		step.Note = "failed: " + strings.Join(failed, ", ")
		return step, fmt.Errorf("fix checks failed: %s", strings.Join(failed, ", "))
	}
	return step, nil
}

// uniqueStrings removes duplicates from a sorted list.
func uniqueStrings(sorted []string) []string {
	if len(sorted) == 0 {
		return sorted
	}
	unique := sorted[:1]
	for _, value := range sorted[1:] {
		if value != unique[len(unique)-1] {
			unique = append(unique, value)
		}
	}
	return unique
}

// generated rewrites every marked region whose body drifted. Rendering commands
// can compile code, so Fast skips the step. A region whose generator fails is
// reported as an error after the ones that rendered are written.
func (r *run) generated() (Step, error) {
	var step Step
	if r.opts.Fast {
		step.Note = "skipped by --fast"
		return step, nil
	}
	scan, err := r.tree().Scan()
	if err != nil {
		return step, err
	}
	regions, problems := generated.Find(scan, r.opts.Config.Docs.Generated)
	results, err := generated.Render(r.ctx, r.opts.ProjectDir, r.opts.Config.Docs.Generated, regions)
	if err != nil {
		return step, err
	}
	written, err := generated.Write(results)
	step.Wrote = written
	if len(problems) > 0 {
		step.Note = fmt.Sprintf("%d region marker problem(s); run `good-vibes check`", len(problems))
	}
	var failed []string
	for _, result := range results {
		if result.Err != nil {
			failed = append(failed, fmt.Sprintf("%s: %v", result.Region.Path, result.Err))
		}
	}
	if len(failed) > 0 {
		renderErr := fmt.Errorf("could not render %s", strings.Join(failed, "; "))
		if err == nil {
			err = renderErr
		}
	}
	return step, err
}

// index writes the docs index, type maps, and nav file, but only when the
// project already keeps one. It runs last because it reads front matter and
// dates the earlier steps wrote.
func (r *run) index() (Step, error) {
	var step Step
	tree := r.tree()
	if !tree.KeepsIndex(r.opts.Config.Docs.Nav) {
		step.Note = "no docs index"
		return step, nil
	}
	written, err := tree.WriteIndex(gitx.New(r.opts.ProjectDir).ProjectName(), r.opts.Config.Docs.Nav)
	step.Wrote = written
	return step, err
}

// filesChanged keeps the paths a Relocate run changed that are files: the move
// sources it removed and every file whose bytes it rewrote. Empty folders it
// pruned are not worth a wrote line.
func filesChanged(changed []string, moves []docs.Move, dir string) []string {
	removed := make(map[string]bool, len(moves))
	for _, move := range moves {
		removed[move.From] = true
	}
	files := make([]string, 0, len(changed))
	for _, rel := range changed {
		if removed[rel] {
			files = append(files, rel)
			continue
		}
		info, err := os.Stat(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil || info.IsDir() {
			continue
		}
		files = append(files, rel)
	}
	sort.Strings(files)
	return files
}
