package closing

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/docs"
	"github.com/kalverra/good-vibes/internal/gitx"
)

// Check names owned by closing. The change-level names are exported by change.
const (
	CheckUnfinishedRun = "unfinished-run"
	CheckFinalGate     = "final-gate"
	CheckDocIDClash    = "doc-id-clash"
)

// gateStageApproved mirrors orchestrate.GateStageApproved. closing cannot
// import orchestrate, because orchestrate imports closing.
const gateStageApproved = "approved"

// check is one entry in the close recipe.
type check struct {
	name string
	// force reports whether --force skips the check.
	force bool
	// forceLabel is what the forced line calls the check. It defaults to name.
	forceLabel string
}

// checks is every check a close runs, in order. The first five belong to
// change.PlanDone; the last three need run facts or the docs tree.
var checks = []check{
	{name: change.CheckRejected},
	{name: change.CheckArea, force: true},
	{name: change.CheckUnfinishedTasks, force: true},
	{name: change.CheckOpenReviews, force: true},
	{name: change.CheckCloseout, force: true, forceLabel: "missing close-out"},
	{name: change.CheckExistingADR, force: true},
	{name: CheckUnfinishedRun},
	{name: CheckFinalGate, force: true},
	{name: CheckDocIDClash},
}

// RunFacts are what the latest run says. A nil *RunFacts means the run itself
// is closing, so run checks do not apply.
type RunFacts struct {
	ID         string
	Unfinished bool   // a run is still active on this change
	GateStage  string // "" when the run has no final gate
	Base       string // diff base for provenance
	Branch     string // diff head for provenance; "" uses Tree.Worktree
}

// Request asks to close one change.
type Request struct {
	Slug  string
	Force bool
	Run   *RunFacts
}

// Record runs after the ADR, index, and folder removal are written. The run
// loop uses it to snapshot the close checkpoint and materialize.
type Record func(Result) error

// Result reports what a close wrote, moved, and removed.
type Result struct {
	ADRPath       string   // project-relative slash path
	Moved         []string // new project-relative slash paths of replaced ADRs
	Removed       string   // project-relative slash path of the change folder
	CommitSubject string
	CommitBody    string
}

// Plan is a change that passed every check, with its ADR rendered and ready to
// write. Apply writes it, files any replaced ADRs under replaced/, and deletes
// the change folder.
type Plan struct {
	tree      Tree
	slug      string
	done      *change.DonePlan
	adrRel    string
	changeRel string
	moves     []docs.Move
}

// Prepare runs every check a close needs and renders the ADR. It writes
// nothing and returns one error naming every reason the change is not ready.
func Prepare(tree Tree, req Request) (*Plan, error) {
	decisions, ok := docs.DecisionsFor(tree.Config, tree.Dir)
	if !ok {
		return nil, docs.ErrNoDecisionType
	}
	store := change.NewStore(tree.Config.ChangesDir(tree.Dir))
	c, err := store.Get(req.Slug)
	if err != nil {
		return nil, err
	}
	scan, err := docs.NewTree(tree.Dir, tree.Config.Docs).Scan()
	if err != nil {
		return nil, err
	}
	proposal, err := c.LoadProposal()
	if err != nil {
		return nil, err
	}

	adrPath := decisions.Place(req.Slug, proposal.Meta.Area, false)
	moves, err := replacedMoves(scan, decisions, proposal.Meta.Replaces)
	if err != nil {
		return nil, err
	}
	plan, planErr := store.PlanDone(req.Slug, change.DoneOptions{
		ADRPath:    adrPath,
		Skips:      skipsFor(req.Force),
		Provenance: provenance(tree, req.Run, scan, c),
		Areas:      tree.Config.Docs.AreaNames(),
		Now:        time.Now,
	})

	var problems []string
	if planErr != nil {
		problems = append(problems, planErr.Error())
	}
	problems = append(problems, runProblems(req)...)
	if problem := docIDProblem(scan, adrPath, req.Slug); problem != "" {
		problems = append(problems, problem)
	}
	if len(problems) > 0 {
		return nil, errors.New(strings.Join(problems, "; "))
	}
	return &Plan{
		tree:      tree,
		slug:      req.Slug,
		done:      plan,
		adrRel:    relSlash(tree.Dir, adrPath),
		changeRel: relSlash(tree.Dir, c.Dir),
		moves:     moves,
	}, nil
}

// Apply writes the ADR, refreshes an existing docs index, removes the change
// folder, then calls record (which may be nil). With Tree.Worktree set, any
// error resets the worktree to the tree it had before Apply.
func (p *Plan) Apply(record Record) (Result, error) {
	preTree := ""
	if p.tree.Worktree != nil {
		var err error
		preTree, err = p.tree.Worktree.Tree()
		if err != nil {
			return Result{}, fmt.Errorf("close pre-tree: %w", err)
		}
	}
	fail := func(err error) (Result, error) {
		if p.tree.Worktree != nil {
			if rollbackErr := rollbackToTree(p.tree.Worktree, preTree); rollbackErr != nil {
				return Result{}, fmt.Errorf("close rollback: %w (after: %w)", rollbackErr, err)
			}
		}
		return Result{}, err
	}

	if err := p.done.WriteADR(); err != nil {
		return fail(err)
	}
	moved, err := p.relocateReplaced()
	if err != nil {
		return fail(err)
	}
	if err := refreshIndexes(p.tree); err != nil {
		return fail(err)
	}
	if err := p.done.RemoveChange(); err != nil {
		return fail(err)
	}

	result := Result{
		ADRPath:       p.adrRel,
		Moved:         moved,
		Removed:       p.changeRel,
		CommitSubject: "Close " + p.slug + " into ADR",
		CommitBody:    CloseCommitBody(p.adrRel, p.changeRel, moved),
	}
	if record != nil {
		if err := record(result); err != nil {
			return fail(err)
		}
	}
	return result, nil
}

// relocateReplaced files every ADR this close supersedes under its own area's
// replaced folder. It rescans after the new ADR is written, so inbound links in
// the new doc and the rest of the tree follow the move.
func (p *Plan) relocateReplaced() ([]string, error) {
	if len(p.moves) == 0 {
		return nil, nil
	}
	tree := docs.NewTree(p.tree.Dir, p.tree.Config.Docs)
	scan, err := tree.Scan()
	if err != nil {
		return nil, err
	}
	sources, err := scan.RelocateSources(p.tree.Config.ChangesDir(p.tree.Dir))
	if err != nil {
		return nil, err
	}
	if _, err := docs.Relocate(p.tree.Dir, sources, p.moves); err != nil {
		return nil, err
	}
	moved := make([]string, 0, len(p.moves))
	for _, move := range p.moves {
		moved = append(moved, move.To)
	}
	sort.Strings(moved)
	return moved, nil
}

// replacedMoves plans a move into replaced/ for each closed change the new ADR
// names in replaces. A missing ADR is skipped: the close writes the record, and
// check already reports a replaces entry with no ADR.
func replacedMoves(scan docs.Scan, decisions docs.Decisions, replaces []string) ([]docs.Move, error) {
	seen := make(map[string]bool, len(replaces))
	moves := make([]docs.Move, 0, len(replaces))
	for _, raw := range replaces {
		slug := strings.TrimSpace(raw)
		if slug == "" || seen[slug] {
			continue
		}
		seen[slug] = true
		target, err := decisionByID(scan, change.ADRID(slug))
		if err != nil {
			return nil, err
		}
		if target == nil {
			continue
		}
		to := decisions.Place(slug, target.Meta.Area, true)
		toRel := relSlash(scan.ProjectDir, to)
		if toRel == "" || toRel == target.Rel {
			continue
		}
		moves = append(moves, docs.Move{ID: target.Meta.ID, From: target.Rel, To: toRel})
	}
	return moves, nil
}

// decisionByID returns the one ADR with this id, nil when none has it, and an
// error when more than one does.
func decisionByID(scan docs.Scan, id string) (*docs.Doc, error) {
	var found []*docs.Doc
	for _, doc := range scan.Docs {
		if docs.IsADR(doc) && doc.Meta.ID == id {
			found = append(found, doc)
		}
	}
	switch len(found) {
	case 0:
		return nil, nil
	case 1:
		return found[0], nil
	default:
		paths := make([]string, 0, len(found))
		for _, doc := range found {
			paths = append(paths, doc.Rel)
		}
		sort.Strings(paths)
		return nil, fmt.Errorf("ADR id %q is used by %s", id, strings.Join(paths, ", "))
	}
}

// ForcedSkips names the checks --force skips, in check order.
func ForcedSkips() []string {
	var out []string
	for _, c := range checks {
		if !c.force {
			continue
		}
		label := c.forceLabel
		if label == "" {
			label = c.name
		}
		out = append(out, label)
	}
	return out
}

// Order is change.OrderDone, re-exported so callers need one package.
func Order(store *change.Store, slugs []string) ([]string, error) {
	return change.OrderDone(store, slugs)
}

// skipsFor builds the skip set --force passes to change.PlanDone.
func skipsFor(force bool) map[string]bool {
	if !force {
		return nil
	}
	skips := make(map[string]bool)
	for _, c := range checks {
		if c.force {
			skips[c.name] = true
		}
	}
	return skips
}

// runProblems reports the checks that need run facts.
func runProblems(req Request) []string {
	if req.Run == nil {
		return nil
	}
	var problems []string
	if req.Run.Unfinished {
		problems = append(problems, fmt.Sprintf(
			"%s: run %s is unfinished for %q; finish it before closing the change",
			CheckUnfinishedRun,
			req.Run.ID,
			req.Slug,
		))
	}
	if !req.Force && req.Run.GateStage != "" && req.Run.GateStage != gateStageApproved {
		problems = append(problems, fmt.Sprintf(
			"%s: run %s for %q has not passed the final gate (stage: %s); resume with `good-vibes implement %s --run %s` or use --force",
			CheckFinalGate,
			req.Run.ID,
			req.Slug,
			req.Run.GateStage,
			req.Slug,
			req.Run.ID,
		))
	}
	return problems
}

// docIDProblem reports a doc that already owns the ADR id.
func docIDProblem(scan docs.Scan, adrPath, slug string) string {
	id := change.ADRID(slug)
	for _, doc := range scan.Docs {
		if doc.Meta.ID == id && doc.Path != adrPath {
			return fmt.Sprintf(
				"%s: doc id %q is already used by %s; rename that doc's id",
				CheckDocIDClash,
				id,
				doc.Rel,
			)
		}
	}
	return ""
}

// provenance gathers the changed paths and living docs the ADR records.
func provenance(tree Tree, run *RunFacts, scan docs.Scan, c *change.Change) change.DoneProvenance {
	changed, ok := changedPaths(tree, run)
	if !ok && c != nil {
		changed = change.HandoffFilesTouched(c.HandoffsDir())
	}
	return change.BuildDoneProvenance(
		relSlash(tree.Dir, tree.Config.ChangesDir(tree.Dir)),
		relSlash(tree.Dir, tree.Config.DocsDir(tree.Dir)),
		c.Slug,
		scan,
		changed,
		c,
	)
}

// changedPaths returns the paths the close records, and whether git could
// answer. A run without a reachable base reports false so the caller falls
// back to the handoffs' Files touched.
func changedPaths(tree Tree, run *RunFacts) ([]string, bool) {
	if run == nil || run.Base == "" {
		return nil, false
	}
	if tree.Worktree != nil && run.Branch == "" {
		paths, err := tree.Worktree.ChangedSince(run.Base)
		if err != nil {
			return nil, false
		}
		return paths, true
	}
	repo := gitx.New(tree.Dir)
	if !repo.IsRepo() {
		return nil, false
	}
	if _, ok, err := repo.RefHash(run.Base); err != nil || !ok {
		return nil, false
	}
	head := "HEAD"
	if run.Branch != "" {
		ref := "refs/heads/" + strings.TrimPrefix(run.Branch, "refs/heads/")
		// A deleted run branch still leaves its work in HEAD, so diff that.
		if _, ok, err := repo.RefHash(ref); err == nil && ok {
			head = ref
		}
	}
	paths, err := repo.ChangedBetween(run.Base, head)
	if err != nil {
		return nil, false
	}
	return paths, true
}

// refreshIndexes updates docs/llms.txt, type maps, and nav.json only when the
// repository already maintains them, matching docs.Tree.StaleIndexes.
func refreshIndexes(tree Tree) error {
	docsTree := docs.NewTree(tree.Dir, tree.Config.Docs)
	_, statErr := os.Stat(filepath.Join(docsTree.Root, docs.IndexFile))
	if statErr != nil && !errors.Is(statErr, fs.ErrNotExist) {
		return fmt.Errorf("stat docs index: %w", statErr)
	}
	hasIndex := statErr == nil
	if !hasIndex && tree.Config.Docs.Nav == "" {
		return nil
	}
	if _, err := docsTree.WriteIndex(gitx.New(tree.Dir).ProjectName(), tree.Config.Docs.Nav); err != nil {
		return fmt.Errorf("refresh docs index: %w", err)
	}
	return nil
}

// rollbackToTree stages new files so ResetToTree removes them, then restores
// the tree a failed close started from.
func rollbackToTree(w *gitx.Worktree, tree string) error {
	if _, err := w.Tree(); err != nil {
		return err
	}
	return w.ResetToTree(tree)
}

// relSlash returns target relative to base in slash form, or "" on error.
func relSlash(base, target string) string {
	rel, err := filepath.Rel(base, target)
	if err != nil {
		return ""
	}
	return path.Clean(filepath.ToSlash(rel))
}
