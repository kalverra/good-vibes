package publish

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestPlan_OrderingAndRefusals(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	t.Run("3-branch stack sorted bottom to top", func(t *testing.T) {
		t.Parallel()
		repo := newFakeGitRepo()
		repo.refs["refs/heads/gv/a"] = "sha-a"
		repo.refs["refs/heads/gv/b"] = "sha-b"
		repo.refs["refs/heads/gv/c"] = "sha-c"

		plan, err := Plan(ctx, repo, nil, "", []Candidate{
			{Slug: "c", Branch: "gv/c", BaseBranch: "gv/b"},
			{Slug: "a", Branch: "gv/a", BaseBranch: "main"},
			{Slug: "b", Branch: "gv/b", BaseBranch: "gv/a"},
		}, PlanOptions{})
		if err != nil {
			t.Fatalf("Plan() error = %v", err)
		}
		if plan.Trunk != "main" {
			t.Fatalf("Trunk = %q, want main", plan.Trunk)
		}
		if len(plan.Items) != 3 {
			t.Fatalf("Items = %d, want 3", len(plan.Items))
		}
		got := []string{plan.Items[0].Slug, plan.Items[1].Slug, plan.Items[2].Slug}
		if got[0] != "a" || got[1] != "b" || got[2] != "c" {
			t.Fatalf("order = %v, want [a b c]", got)
		}
		if plan.Items[0].Stacked || !plan.Items[1].Stacked || !plan.Items[2].Stacked {
			t.Fatalf("Stacked flags = [%v %v %v], want [false true true]",
				plan.Items[0].Stacked, plan.Items[1].Stacked, plan.Items[2].Stacked)
		}
	})

	t.Run("depends_on ancestor resolves base when BaseBranch is empty", func(t *testing.T) {
		t.Parallel()
		repo := newFakeGitRepo()
		repo.refs["refs/heads/gv/a"] = "sha-a"
		repo.refs["refs/heads/gv/b"] = "sha-b"
		repo.ancestors["sha-a->sha-b"] = true

		plan, err := Plan(ctx, repo, nil, "", []Candidate{
			{Slug: "b", Branch: "gv/b", DependsOn: []string{"a"}},
			{Slug: "a", Branch: "gv/a"},
		}, PlanOptions{})
		if err != nil {
			t.Fatalf("Plan() error = %v", err)
		}
		if plan.Items[0].Slug != "a" || plan.Items[1].Slug != "b" {
			t.Fatalf("order = [%s %s], want [a b]", plan.Items[0].Slug, plan.Items[1].Slug)
		}
		if plan.Items[1].Base != "gv/a" {
			t.Fatalf("b.Base = %q, want gv/a", plan.Items[1].Base)
		}
	})

	t.Run("cycle refusal", func(t *testing.T) {
		t.Parallel()
		repo := newFakeGitRepo()
		_, err := Plan(ctx, repo, nil, "", []Candidate{
			{Slug: "a", Branch: "gv/a", BaseBranch: "gv/b"},
			{Slug: "b", Branch: "gv/b", BaseBranch: "gv/a"},
		}, PlanOptions{})
		if !errors.Is(err, ErrDependencyCycle) {
			t.Fatalf("Plan() error = %v, want ErrDependencyCycle", err)
		}
	})

	t.Run("unpushed external base refusal", func(t *testing.T) {
		t.Parallel()
		repo := newFakeGitRepo()
		repo.refs["refs/heads/gv/b"] = "sha-b"

		_, err := Plan(ctx, repo, nil, "", []Candidate{
			{Slug: "b", Branch: "gv/b", BaseBranch: "gv/a"},
		}, PlanOptions{})
		if err == nil || !strings.Contains(err.Error(), "is not pushed yet") {
			t.Fatalf("Plan() error = %v, want unpushed base error", err)
		}
	})
}

func TestPublish_Flows(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	render := func(_ context.Context, item PlannedItem) (string, string, error) {
		return "Title " + item.Slug, "Body " + item.Slug, nil
	}

	t.Run("draft default vs ready and idempotent update", func(t *testing.T) {
		t.Parallel()
		repo := newFakeGitRepo()
		repo.refs["refs/heads/gv/a"] = "sha-a1"
		prov := newFakeProvider()

		res, err := Publish(ctx, repo, prov, []Candidate{
			{Slug: "a", Branch: "gv/a"},
		}, Options{Draft: true, RenderPR: render})
		if err != nil {
			t.Fatalf("Publish(draft) error = %v", err)
		}
		if !res.Items[0].Created || !res.Items[0].PR.Draft {
			t.Fatalf("first publish = %+v, want created draft", res.Items[0])
		}

		// Re-run should update existing PR without passing Draft=true on UpdatePR.
		res2, err := Publish(ctx, repo, prov, []Candidate{
			{Slug: "a", Branch: "gv/a", PublishedHead: "sha-a1"},
		}, Options{Draft: false, RenderPR: render})
		if err != nil {
			t.Fatalf("Publish(update) error = %v", err)
		}
		if !res2.Items[0].Updated || res2.Items[0].Created {
			t.Fatalf("second publish = %+v, want updated", res2.Items[0])
		}
		if len(prov.created) != 1 || len(prov.updated) != 1 {
			t.Fatalf("created=%d updated=%d, want 1/1", len(prov.created), len(prov.updated))
		}
		// The provider gets the existing PR so it can leave an unchanged base
		// alone; GitHub rejects a baseRefName edit on a stacked PR.
		if got := prov.updated[0].current.Base; got != "main" {
			t.Fatalf("UpdatePR current.Base = %q, want main", got)
		}
		if got := prov.updated[0].req.Base; got != "main" {
			t.Fatalf("UpdatePR req.Base = %q, want main", got)
		}
	})

	t.Run("ready PR creation", func(t *testing.T) {
		t.Parallel()
		repo := newFakeGitRepo()
		repo.refs["refs/heads/gv/a"] = "sha-a1"
		prov := newFakeProvider()

		res, err := Publish(ctx, repo, prov, []Candidate{
			{Slug: "a", Branch: "gv/a"},
		}, Options{Draft: false, RenderPR: render})
		if err != nil {
			t.Fatalf("Publish(ready) error = %v", err)
		}
		if res.Items[0].PR.Draft {
			t.Fatalf("PR.Draft = true, want false")
		}
	})

	t.Run("3-branch stack linking and ErrStacksUnsupported graceful fallback", func(t *testing.T) {
		t.Parallel()
		repo := newFakeGitRepo()
		repo.refs["refs/heads/gv/a"] = "sha-a"
		repo.refs["refs/heads/gv/b"] = "sha-b"
		repo.refs["refs/heads/gv/c"] = "sha-c"
		prov := newFakeProvider()

		candidates := []Candidate{
			{Slug: "c", Branch: "gv/c", BaseBranch: "gv/b"},
			{Slug: "b", Branch: "gv/b", BaseBranch: "gv/a"},
			{Slug: "a", Branch: "gv/a"},
		}
		res, err := Publish(ctx, repo, prov, candidates, Options{Draft: true, RenderPR: render})
		if err != nil {
			t.Fatalf("Publish(stack) error = %v", err)
		}
		if !res.StackLinked {
			t.Fatalf("StackLinked = false, want true")
		}
		if len(prov.linkCalls) != 1 || prov.linkCalls[0].base != "main" || len(prov.linkCalls[0].prs) != 3 {
			t.Fatalf("linkCalls = %+v, want 1 call with base=main and 3 PRs", prov.linkCalls)
		}
		if prov.linkCalls[0].prs[0].Head != "gv/a" || prov.linkCalls[0].prs[2].Head != "gv/c" {
			t.Fatalf("linked PR order = %+v, want a..c", prov.linkCalls[0].prs)
		}

		prov.linkErr = ErrStacksUnsupported
		res2, err := Publish(ctx, repo, prov, candidates, Options{Draft: true, RenderPR: render})
		if err != nil {
			t.Fatalf("Publish(unsupported stack) error = %v", err)
		}
		if res2.StackLinked {
			t.Fatalf("StackLinked = true, want false on ErrStacksUnsupported")
		}
		if len(res2.Warnings) == 0 {
			t.Fatalf("Warnings empty, want fallback warning")
		}
	})
}

func TestPublish_IncrementalStack(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	render := func(_ context.Context, item PlannedItem) (string, string, error) {
		return "Title " + item.Slug, "Body " + item.Slug, nil
	}

	repo := newFakeGitRepo()
	repo.refs["refs/heads/gv/a"] = "sha-a"
	repo.refs["refs/heads/gv/b"] = "sha-b"
	repo.refs["refs/heads/gv/c"] = "sha-c"
	repo.remoteRefs["origin/gv/a"] = "sha-a"
	repo.remoteRefs["origin/gv/b"] = "sha-b"

	prov := newFakeProvider()
	prov.prsByHead["gv/a"] = PR{
		Number: 101,
		URL:    "https://github.com/org/repo/pull/101",
		Head:   "gv/a",
		Base:   "main",
		State:  "OPEN",
	}
	prov.prsByHead["gv/b"] = PR{
		Number: 102,
		URL:    "https://github.com/org/repo/pull/102",
		Head:   "gv/b",
		Base:   "gv/a",
		State:  "OPEN",
	}

	res, err := Publish(ctx, repo, prov, []Candidate{
		{Slug: "c", Branch: "gv/c", BaseBranch: "gv/b"},
	}, Options{Draft: true, RenderPR: render})
	if err != nil {
		t.Fatalf("Publish(incremental c) error = %v", err)
	}
	if !res.StackLinked {
		t.Fatalf("StackLinked = false, want true")
	}
	if len(prov.linkCalls) != 1 {
		t.Fatalf("linkCalls = %d, want 1", len(prov.linkCalls))
	}
	call := prov.linkCalls[0]
	if call.base != "main" {
		t.Fatalf("link base = %q, want main", call.base)
	}
	if len(call.prs) != 3 {
		t.Fatalf("linked PRs = %d, want 3", len(call.prs))
	}
	if call.prs[0].Head != "gv/a" || call.prs[1].Head != "gv/b" || call.prs[2].Head != "gv/c" {
		t.Fatalf("linked PR order = %+v, want [gv/a gv/b gv/c]", call.prs)
	}
}

func TestResolveBaseLocal(t *testing.T) {
	t.Parallel()
	repo := newFakeGitRepo()
	repo.defaultBranch = "" // would error if DefaultBranch were called
	repo.localDefaultBranch = "trunk"

	got, err := ResolveBaseLocal(repo, Candidate{Slug: "a", Branch: "gv/a"}, PlanOptions{}, "current")
	if err != nil {
		t.Fatalf("ResolveBaseLocal() error = %v", err)
	}
	if got != "trunk" {
		t.Fatalf("ResolveBaseLocal() = %q, want trunk", got)
	}

	repo.localDefaultBranch = ""
	gotFallback, err := ResolveBaseLocal(repo, Candidate{Slug: "a", Branch: "gv/a"}, PlanOptions{}, "develop")
	if err != nil {
		t.Fatalf("ResolveBaseLocal(fallback) error = %v", err)
	}
	if gotFallback != "develop" {
		t.Fatalf("ResolveBaseLocal(fallback) = %q, want develop", gotFallback)
	}
}

func TestSquashWarning(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		settings SquashSettings
		want     bool
	}{
		{
			name:     "squash disabled",
			settings: SquashSettings{AllowSquash: false, Title: "COMMIT_OR_PR_TITLE", Message: "COMMIT_MESSAGES"},
		},
		{
			name:     "recommended settings",
			settings: SquashSettings{AllowSquash: true, Title: "PR_TITLE", Message: "PR_BODY"},
		},
		{
			name:     "default title and message",
			settings: SquashSettings{AllowSquash: true, Title: "COMMIT_OR_PR_TITLE", Message: "COMMIT_MESSAGES"},
			want:     true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := SquashWarning(tt.settings)
			if tt.want {
				if !strings.Contains(got, SquashFixCommand) ||
					!strings.Contains(got, "can drop the change record") {
					t.Fatalf("SquashWarning() = %q, want the fix command and the risk", got)
				}
			} else if got != "" {
				t.Fatalf("SquashWarning() = %q, want no warning", got)
			}
		})
	}
}

func TestPublishWarnsOnceAboutSquashSettings(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := newFakeGitRepo()
	repo.refs["refs/heads/gv/a"] = "sha-a"
	prov := newFakeProvider()
	prov.squash = SquashSettings{AllowSquash: true, Title: "COMMIT_OR_PR_TITLE", Message: "COMMIT_MESSAGES"}
	prov.squashOK = true

	for range 2 {
		res, err := Publish(ctx, repo, prov, []Candidate{{Slug: "a", Branch: "gv/a"}}, Options{
			RenderPR: func(_ context.Context, item PlannedItem) (string, string, error) {
				return "Title " + item.Slug, "Body " + item.Slug, nil
			},
		})
		if err != nil {
			t.Fatalf("Publish() error = %v", err)
		}
		if len(res.Warnings) != 1 {
			t.Fatalf("Warnings = %v, want one warning per publish run", res.Warnings)
		}
	}
}
