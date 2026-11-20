package publish

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// ErrDependencyCycle reports a cycle among base branches in a publish batch.
var ErrDependencyCycle = errors.New("dependency cycle detected")

// Candidate describes one change eligible for publishing.
type Candidate struct {
	Slug          string
	Branch        string
	BaseBranch    string
	PublishedHead string
	DependsOn     []string
}

// PlanOptions configures base resolution and stack ordering.
type PlanOptions struct {
	ExplicitBase  string
	ConfigBase    string
	Remote        string
	BranchForSlug func(slug string) (string, bool)
}

// PlannedItem is a Candidate with its resolved base branch and stack metadata.
type PlannedItem struct {
	Candidate
	Base        string
	Stacked     bool
	AncestorPRs []PR // open ancestor PRs outside this batch, ordered bottom-to-top
}

// StackPlan holds the resolved trunk and bottom-to-top ordered items.
type StackPlan struct {
	Trunk string
	Items []PlannedItem
}

// Plan resolves trunk and each candidate's base branch, orders candidates
// bottom-to-top, rejects cycles, and verifies that any stacked base outside the
// batch is already pushed to the remote.
func Plan(
	ctx context.Context,
	repo GitRepo,
	prov Provider,
	dir string,
	candidates []Candidate,
	opts PlanOptions,
) (*StackPlan, error) {
	if len(candidates) == 0 {
		trunk, err := resolveTrunk(repo, opts)
		if err != nil {
			return nil, err
		}
		return &StackPlan{Trunk: trunk}, nil
	}
	if opts.ExplicitBase != "" && len(candidates) > 1 {
		return nil, errors.New("--base can only be used when publishing a single change")
	}

	remote := opts.Remote
	if remote == "" {
		remote = "origin"
	}

	trunk, err := resolveTrunk(repo, opts)
	if err != nil {
		return nil, err
	}

	bySlug := make(map[string]Candidate, len(candidates))
	byBranch := make(map[string]int, len(candidates))
	for i, c := range candidates {
		if c.Slug == "" {
			return nil, fmt.Errorf("candidate at index %d has empty slug", i)
		}
		if c.Branch == "" {
			return nil, fmt.Errorf("change %q has no branch", c.Slug)
		}
		if _, dup := bySlug[c.Slug]; dup {
			return nil, fmt.Errorf("duplicate change %q in publish batch", c.Slug)
		}
		if _, dup := byBranch[c.Branch]; dup {
			return nil, fmt.Errorf("duplicate branch %q in publish batch", c.Branch)
		}
		bySlug[c.Slug] = c
		byBranch[c.Branch] = i
	}

	branchLookup := func(slug string) (string, bool) {
		if c, ok := bySlug[slug]; ok {
			return c.Branch, true
		}
		if opts.BranchForSlug != nil {
			return opts.BranchForSlug(slug)
		}
		return "", false
	}

	items := make([]PlannedItem, len(candidates))
	for i, c := range candidates {
		base, err := resolveBase(repo, c, trunk, opts, branchLookup)
		if err != nil {
			return nil, fmt.Errorf("resolve base for %q: %w", c.Slug, err)
		}
		if base == c.Branch {
			return nil, fmt.Errorf(
				"%w: change %q cannot target its own branch %q",
				ErrDependencyCycle,
				c.Slug,
				c.Branch,
			)
		}
		items[i] = PlannedItem{
			Candidate: c,
			Base:      base,
			Stacked:   base != trunk,
		}
	}

	sorted, err := topoSortItems(items, byBranch)
	if err != nil {
		return nil, err
	}

	for i := range sorted {
		item := &sorted[i]
		if !item.Stacked {
			continue
		}
		if _, inBatch := byBranch[item.Base]; inBatch {
			continue
		}
		_, pushed, err := repo.RemoteBranchSHA(remote, item.Base)
		if err != nil {
			return nil, fmt.Errorf("check remote base branch %q: %w", item.Base, err)
		}
		if !pushed {
			return nil, fmt.Errorf(
				"base branch %q is not pushed yet; publish it first or pass --base %s",
				item.Base, trunk,
			)
		}
		if prov != nil {
			ancestors, err := walkAncestorPRs(ctx, prov, dir, item.Branch, item.Base, trunk)
			if err != nil {
				return nil, err
			}
			item.AncestorPRs = ancestors
		}
	}

	return &StackPlan{
		Trunk: trunk,
		Items: sorted,
	}, nil
}

func walkAncestorPRs(
	ctx context.Context,
	prov Provider,
	dir string,
	itemBranch string,
	startBase string,
	trunk string,
) ([]PR, error) {
	visited := map[string]bool{itemBranch: true}
	var rev []PR
	cur := startBase
	for cur != "" && cur != trunk {
		if visited[cur] {
			return nil, fmt.Errorf("%w: cycle in open PR bases at %q", ErrDependencyCycle, cur)
		}
		visited[cur] = true
		pr, err := prov.FindPR(ctx, dir, cur)
		if err != nil {
			return nil, fmt.Errorf("lookup PR for base branch %q: %w", cur, err)
		}
		if pr == nil {
			break
		}
		rev = append(rev, *pr)
		if pr.Base == "" || pr.Base == trunk {
			break
		}
		cur = pr.Base
	}
	if len(rev) == 0 {
		return nil, nil
	}
	ancestors := make([]PR, len(rev))
	for i := range rev {
		ancestors[i] = rev[len(rev)-1-i]
	}
	return ancestors, nil
}

// ResolveBaseLocal resolves a candidate's base branch using only local git
// state (no network calls): ExplicitBase, Candidate.BaseBranch, depends_on
// ancestor, ConfigBase, local refs/remotes/<remote>/HEAD, and finally
// fallbackBranch (or "main" if empty).
func ResolveBaseLocal(
	repo GitRepo,
	c Candidate,
	opts PlanOptions,
	fallbackBranch string,
) (string, error) {
	if base, ok, err := resolveBasePrefix(repo, c, opts, opts.BranchForSlug); err != nil {
		return "", err
	} else if ok {
		return base, nil
	}
	remote := opts.Remote
	if remote == "" {
		remote = "origin"
	}
	if base, ok, err := repo.LocalDefaultBranch(remote); err == nil && ok && base != "" {
		return base, nil
	}
	if b := strings.TrimSpace(fallbackBranch); b != "" {
		return b, nil
	}
	return "main", nil
}

func resolveTrunk(repo GitRepo, opts PlanOptions) (string, error) {
	if strings.TrimSpace(opts.ConfigBase) != "" {
		return strings.TrimSpace(opts.ConfigBase), nil
	}
	remote := opts.Remote
	if remote == "" {
		remote = "origin"
	}
	trunk, err := repo.DefaultBranch(remote)
	if err != nil {
		return "", fmt.Errorf("detect default branch for %s: %w", remote, err)
	}
	return trunk, nil
}

func resolveBasePrefix(
	repo GitRepo,
	c Candidate,
	opts PlanOptions,
	branchLookup func(slug string) (string, bool),
) (string, bool, error) {
	if b := strings.TrimSpace(opts.ExplicitBase); b != "" {
		return b, true, nil
	}
	if b := strings.TrimSpace(c.BaseBranch); b != "" && b != c.Branch {
		return b, true, nil
	}
	if depBase, ok, err := resolveDepAncestorBase(repo, c, branchLookup); err != nil {
		return "", false, err
	} else if ok {
		return depBase, true, nil
	}
	if b := strings.TrimSpace(opts.ConfigBase); b != "" {
		return b, true, nil
	}
	return "", false, nil
}

func resolveBase(
	repo GitRepo,
	c Candidate,
	trunk string,
	opts PlanOptions,
	branchLookup func(slug string) (string, bool),
) (string, error) {
	if base, ok, err := resolveBasePrefix(repo, c, opts, branchLookup); err != nil {
		return "", err
	} else if ok {
		return base, nil
	}
	return trunk, nil
}

func resolveDepAncestorBase(
	repo GitRepo,
	c Candidate,
	branchLookup func(slug string) (string, bool),
) (string, bool, error) {
	if len(c.DependsOn) == 0 {
		return "", false, nil
	}
	localSHA, ok, err := repo.RefHash("refs/heads/" + c.Branch)
	if err != nil {
		return "", false, fmt.Errorf("resolve branch %q: %w", c.Branch, err)
	}
	if !ok {
		return "", false, nil
	}

	var matches []struct {
		branch string
		sha    string
	}
	for _, depSlug := range c.DependsOn {
		depBranch, found := branchLookup(depSlug)
		if !found || depBranch == "" || depBranch == c.Branch {
			continue
		}
		depSHA, depOK, err := repo.RefHash("refs/heads/" + depBranch)
		if err != nil {
			return "", false, fmt.Errorf("resolve dependency branch %q: %w", depBranch, err)
		}
		if !depOK {
			continue
		}
		anc, err := repo.IsAncestor(depSHA, localSHA)
		if err != nil {
			continue
		}
		if anc {
			matches = append(matches, struct {
				branch string
				sha    string
			}{branch: depBranch, sha: depSHA})
		}
	}
	if len(matches) == 0 {
		return "", false, nil
	}
	// Pick the deepest matching ancestor when multiple dependencies are in the history.
	best := matches[0]
	for _, m := range matches[1:] {
		anc, err := repo.IsAncestor(best.sha, m.sha)
		if err == nil && anc {
			best = m
		}
	}
	return best.branch, true, nil
}

func topoSortItems(items []PlannedItem, byBranch map[string]int) ([]PlannedItem, error) {
	n := len(items)
	inDegree := make([]int, n)
	children := make([][]int, n)
	for i, item := range items {
		if parentIdx, ok := byBranch[item.Base]; ok {
			inDegree[i] = 1
			children[parentIdx] = append(children[parentIdx], i)
		}
	}

	queue := make([]int, 0, n)
	for i := range n {
		if inDegree[i] == 0 {
			queue = append(queue, i)
		}
	}

	sorted := make([]PlannedItem, 0, n)
	for len(queue) > 0 {
		u := queue[0]
		queue = queue[1:]
		sorted = append(sorted, items[u])
		for _, v := range children[u] {
			inDegree[v]--
			if inDegree[v] == 0 {
				queue = append(queue, v)
			}
		}
	}

	if len(sorted) < n {
		var cycleBranches []string
		for i, deg := range inDegree {
			if deg > 0 {
				cycleBranches = append(cycleBranches, items[i].Branch)
			}
		}
		return nil, fmt.Errorf("%w: %s", ErrDependencyCycle, strings.Join(cycleBranches, " -> "))
	}
	return sorted, nil
}
