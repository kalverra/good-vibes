// Package fix rewrites the mechanical drift good-vibes can name: ADR folders,
// ADR summaries and closed dates, generated doc regions, and the docs index. It
// runs in a fixed order because later steps read what earlier steps wrote, and
// every step compares bytes before writing, so a second run changes nothing.
//
// check reports drift and stays read-only; fix is the one command that rewrites
// the files it owns or a configured formatter owns.
package fix

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/docs"
	"github.com/kalverra/good-vibes/internal/docs/generated"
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
// then generated regions, then the index that reads the final front matter. A
// step that fails does not hide the steps after it; Run returns the first
// failure at the end.
func Run(ctx context.Context, opts Options) ([]Step, error) {
	r := &run{ctx: ctx, opts: opts}
	r.step("adr-folders", r.adrFolders)
	r.step("adr-summary", r.adrSummaries)
	r.step("adr-dates", r.adrDates)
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
