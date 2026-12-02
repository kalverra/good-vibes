package publish

import (
	"context"
	"errors"
	"fmt"
	"slices"
)

// Options configures a Publish run across one or more changes.
type Options struct {
	PlanOptions
	Dir         string
	Draft       bool
	DryRun      bool
	RenderPR    func(ctx context.Context, item PlannedItem) (title, body string, err error)
	OnPublished func(ctx context.Context, item PlannedItem, headSHA string, pr *PR) error
}

// PublishedItem records the outcome for one planned change.
type PublishedItem struct {
	PlannedItem
	Push    PushPlan
	PR      *PR
	Created bool
	Updated bool
}

// Result summarizes a Publish run.
type Result struct {
	Trunk       string
	Items       []PublishedItem
	StackLinked bool
	Warnings    []string
}

// Publish plans, safely pushes, opens or updates PRs, and links any stacked PRs.
func Publish(
	ctx context.Context,
	repo GitRepo,
	prov Provider,
	candidates []Candidate,
	opts Options,
) (*Result, error) {
	if !opts.DryRun {
		if prov == nil {
			return nil, errors.New("publish provider is required")
		}
		if opts.RenderPR == nil {
			return nil, errors.New("RenderPR callback is required")
		}
		if err := prov.EnsureReady(ctx, opts.Dir); err != nil {
			return nil, err
		}
	}

	plan, err := Plan(ctx, repo, prov, opts.Dir, candidates, opts.PlanOptions)
	if err != nil {
		return nil, err
	}

	remote := opts.Remote
	if remote == "" {
		remote = "origin"
	}

	res := &Result{
		Trunk: plan.Trunk,
		Items: make([]PublishedItem, 0, len(plan.Items)),
	}
	if prov != nil && !opts.DryRun {
		if settings, ok, err := prov.SquashSettings(ctx, opts.Dir); err == nil && ok {
			if warning := SquashWarning(settings); warning != "" {
				res.Warnings = append(res.Warnings, warning)
			}
		}
	}

	if opts.DryRun {
		for _, item := range plan.Items {
			pushPlan, err := PlanPush(repo, remote, item.Branch, item.PublishedHead)
			if err != nil {
				return nil, err
			}
			res.Items = append(res.Items, PublishedItem{
				PlannedItem: item,
				Push:        pushPlan,
			})
		}
		return res, nil
	}

	for _, item := range plan.Items {
		pushPlan, err := SafePush(repo, remote, item.Branch, item.PublishedHead)
		if err != nil {
			return res, err
		}

		title, body, err := opts.RenderPR(ctx, item)
		if err != nil {
			return res, fmt.Errorf("render PR for %q: %w", item.Slug, err)
		}

		existing, err := prov.FindPR(ctx, opts.Dir, item.Branch)
		if err != nil {
			return res, fmt.Errorf("find PR for %q: %w", item.Slug, err)
		}

		var (
			pr      *PR
			created bool
			updated bool
		)
		if existing == nil {
			pr, err = prov.CreatePR(ctx, opts.Dir, PRRequest{
				Head:  item.Branch,
				Base:  item.Base,
				Title: title,
				Body:  body,
				Draft: opts.Draft,
			})
			if err != nil {
				return res, fmt.Errorf("create PR for %q: %w", item.Slug, err)
			}
			created = true
		} else {
			pr, err = prov.UpdatePR(ctx, opts.Dir, *existing, PRRequest{
				Head:  item.Branch,
				Base:  item.Base,
				Title: title,
				Body:  body,
			})
			if err != nil {
				return res, fmt.Errorf("update PR #%d for %q: %w", existing.Number, item.Slug, err)
			}
			updated = true
		}

		if opts.OnPublished != nil {
			if err := opts.OnPublished(ctx, item, pushPlan.LocalSHA, pr); err != nil {
				return res, err
			}
		}

		res.Items = append(res.Items, PublishedItem{
			PlannedItem: item,
			Push:        pushPlan,
			PR:          pr,
			Created:     created,
			Updated:     updated,
		})
	}

	if err := linkStacks(ctx, prov, opts.Dir, res); err != nil {
		return res, err
	}
	return res, nil
}

func linkStacks(
	ctx context.Context,
	prov Provider,
	dir string,
	res *Result,
) error {
	chains := buildStackChains(res.Items)
	for _, chain := range chains {
		err := prov.LinkStack(ctx, dir, chain.base, chain.prs)
		if errors.Is(err, ErrStacksUnsupported) {
			res.Warnings = append(
				res.Warnings,
				"GitHub Stacks is unavailable on this repository; PRs were opened with chained bases instead",
			)
			return nil
		}
		if err != nil {
			return fmt.Errorf("link PR stack: %w", err)
		}
		res.StackLinked = true
	}
	return nil
}

type stackChain struct {
	base string
	prs  []PR
}

func buildStackChains(items []PublishedItem) []stackChain {
	// Identify branches that serve as a parent for a stacked item in this batch.
	hasChild := make(map[string]bool)
	itemByBranch := make(map[string]PublishedItem, len(items))
	for _, it := range items {
		itemByBranch[it.Branch] = it
		if it.Stacked {
			hasChild[it.Base] = true
		}
	}

	var chains []stackChain
	for _, it := range items {
		if !it.Stacked || hasChild[it.Branch] {
			continue
		}
		// Walk up from this leaf of the stack to its root.
		var rev []PR
		cur := it
		var rootBase string
		for {
			if cur.PR != nil {
				rev = append(rev, *cur.PR)
			}
			if !cur.Stacked {
				rootBase = cur.Base
				break
			}
			if parent, ok := itemByBranch[cur.Base]; ok {
				cur = parent
				continue
			}
			if len(cur.AncestorPRs) > 0 {
				// AncestorPRs is ordered bottom-to-top; append in reverse so rev stays top-to-bottom.
				for _, v := range slices.Backward(cur.AncestorPRs) {
					rev = append(rev, v)
				}
				if cur.AncestorPRs[0].Base != "" {
					rootBase = cur.AncestorPRs[0].Base
				} else {
					rootBase = cur.Base
				}
			} else {
				rootBase = cur.Base
			}
			break
		}
		if len(rev) < 2 {
			continue
		}
		prs := make([]PR, len(rev))
		for i := range rev {
			prs[i] = rev[len(rev)-1-i]
		}
		chains = append(chains, stackChain{base: rootBase, prs: prs})
	}
	return chains
}
