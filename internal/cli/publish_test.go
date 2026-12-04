package cli_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/gitx"
	"github.com/kalverra/good-vibes/internal/orchestrate"
	"github.com/kalverra/good-vibes/internal/publish"
	"github.com/kalverra/good-vibes/internal/testkit"
)

type fakePublishProvider struct {
	prs          map[string]*publish.PR
	nextNumber   int
	created      []publish.PRRequest
	updated      []publish.PRRequest
	stackCalls   []stackLinkCall
	linkStackErr error
	// repoURL, when set, is the web URL RepoURL reports.
	repoURL string
	// repoURLCalls counts RepoURL questions, so a test can prove none ran.
	repoURLCalls int
	// squash and squashOK answer SquashSettings for the merge warning.
	squash   publish.SquashSettings
	squashOK bool
}

type stackLinkCall struct {
	base string
	prs  []publish.PR
}

func newFakePublishProvider() *fakePublishProvider {
	return &fakePublishProvider{
		prs:        make(map[string]*publish.PR),
		nextNumber: 10,
	}
}

func (f *fakePublishProvider) Name() string { return "fake" }

// RepoURL answers offline unless repoURL is set, so tests never touch gh or
// ssh through the fake.
func (f *fakePublishProvider) RepoURL(_ context.Context, _, _ string) (string, bool) {
	f.repoURLCalls++
	if f.repoURL == "" {
		return "", false
	}
	return f.repoURL, true
}

func (f *fakePublishProvider) Permalink(base, sha, relPath string) string {
	return base + "/blob/" + sha + "/" + relPath
}

func (f *fakePublishProvider) EnsureReady(context.Context, string) error { return nil }

func (f *fakePublishProvider) FindPR(_ context.Context, _, head string) (*publish.PR, error) {
	pr, ok := f.prs[head]
	if !ok {
		return nil, nil
	}
	cp := *pr
	return &cp, nil
}

func (f *fakePublishProvider) CreatePR(_ context.Context, _ string, req publish.PRRequest) (*publish.PR, error) {
	f.nextNumber++
	pr := &publish.PR{
		Number: f.nextNumber,
		URL:    fmt.Sprintf("https://github.com/acme/widget/pull/%d", f.nextNumber),
		Head:   req.Head,
		Base:   req.Base,
		Draft:  req.Draft,
		State:  "OPEN",
	}
	f.prs[req.Head] = pr
	f.created = append(f.created, req)
	cp := *pr
	return &cp, nil
}

func (f *fakePublishProvider) UpdatePR(
	_ context.Context,
	_ string,
	current publish.PR,
	req publish.PRRequest,
) (*publish.PR, error) {
	pr, ok := f.prs[req.Head]
	if !ok {
		return nil, fmt.Errorf("PR #%d not found", current.Number)
	}
	if req.Base != "" {
		pr.Base = req.Base
	}
	f.updated = append(f.updated, req)
	cp := *pr
	return &cp, nil
}

func (f *fakePublishProvider) SquashSettings(context.Context, string) (publish.SquashSettings, bool, error) {
	return f.squash, f.squashOK, nil
}

func (f *fakePublishProvider) LinkStack(_ context.Context, _, base string, prs []publish.PR) error {
	if f.linkStackErr != nil {
		return f.linkStackErr
	}
	cp := make([]publish.PR, len(prs))
	copy(cp, prs)
	f.stackCalls = append(f.stackCalls, stackLinkCall{base: base, prs: cp})
	return nil
}

func setupPublishRepo(t *testing.T) (*harness, string) {
	t.Helper()
	h := newHarness(t)
	h.mustRun("init")
	initTestGitRepo(t, h.dir)
	gitIn(t, h.dir, "branch", "-M", "main")

	bare := filepath.Join(t.TempDir(), "remote.git")
	gitIn(t, h.dir, "init", "--bare", bare)
	gitIn(t, h.dir, "remote", "add", "origin", bare)

	require.NoError(t, fsx.WriteFile(h.path("README.md"), []byte("# Widget\n")))
	gitIn(t, h.dir, "add", ".")
	gitIn(t, h.dir, "commit", "-m", "Initial commit")
	gitIn(t, h.dir, "push", "-u", "origin", "main")
	gitIn(t, bare, "symbolic-ref", "HEAD", "refs/heads/main")
	return h, bare
}

func createRunBranchWithADR(
	t *testing.T,
	h *harness,
	slug string,
	title string,
	baseBranch string,
	dependsOn []string,
) {
	t.Helper()
	branch := "gv/" + slug
	if baseBranch == "" {
		baseBranch = "main"
	}
	baseSHA := gitIn(t, h.dir, "rev-parse", baseBranch)

	gitIn(t, h.dir, "checkout", "-b", branch, baseBranch)
	var depsBlock string
	if len(dependsOn) > 0 {
		depsBlock = "depends_on:\n"
		var depsBlockSb135 strings.Builder
		for _, d := range dependsOn {
			depsBlockSb135.WriteString("  - " + d + "\n")
		}
		depsBlock += depsBlockSb135.String()
	}
	require.NoError(t, fsx.WriteFile(h.path("changes", slug, "proposal.md"), []byte(fmt.Sprintf(`---
slug: %s
%s---

# %s

## Context

Need %s.

## Decision

Implement %s cleanly.
`, slug, depsBlock, title, slug, slug))))
	require.NoError(t, fsx.WriteFile(h.path("changes", slug, "design.md"), []byte("# Design\n")))
	gitIn(t, h.dir, "add", "-A")
	gitIn(t, h.dir, "commit", "-m", "Add change "+slug)

	require.NoError(t, os.RemoveAll(h.path("changes", slug)))
	require.NoError(t, fsx.WriteFile(h.path("docs", "decisions", slug+".md"), []byte(fmt.Sprintf(`---
id: %s
title: %s
type: decision
summary: Ship %s.
---

# %s

## Context

Need %s.

## Decision

Implement %s cleanly.
`, slug, title, slug, title, slug, slug))))
	gitIn(t, h.dir, "add", "-A")
	gitIn(t, h.dir, "commit", "-m", "Close "+slug)
	gitIn(t, h.dir, "checkout", "main")

	store := orchestrate.NewStore(h.dir)
	run, err := store.New(slug, "", fixedNow)
	require.NoError(t, err)
	run.Title = title
	run.Branch = branch
	run.Base = baseSHA
	if baseBranch != "main" {
		run.BaseBranch = baseBranch
	}
	run.Status = orchestrate.Done
	require.NoError(t, store.Save(run))
}

// TestPRReplayPublishesCheckpoints covers the cli wire into ship's replay and
// the publish that follows: pr writes the branch from the run's checkpoints,
// pushes it, opens a PR with a revision-aware body, and cleans up.
func TestPRReplayPublishesCheckpoints(t *testing.T) {
	t.Parallel()
	testkit.WholeRun(t)

	h, bare := setupPublishRepo(t)
	prov := newFakePublishProvider()
	prov.repoURL = "https://github.com/acme/widget"
	h.publishProvider = func(config.PublishConfig) (publish.Provider, error) {
		return prov, nil
	}

	// Build a run with a linked worktree and checkpoints while main checkout stays on main.
	baseSHA := gitIn(t, h.dir, "rev-parse", "main")
	repo := gitx.New(h.dir)
	wtPath := h.path(".good-vibes", "worktrees", "rate-limit")
	wt, err := repo.EnsureWorktree(wtPath, "gv/rate-limit", baseSHA)
	require.NoError(t, err)

	require.NoError(t, fsx.WriteFile(filepath.Join(wt.Dir, "changes", "rate-limit", "proposal.md"), []byte(`---
slug: rate-limit
---

# Rate limit API

## Context

API endpoints lack throttling.

## Decision

Add token bucket middleware.
`)))
	require.NoError(t, fsx.WriteFile(filepath.Join(wt.Dir, "changes", "rate-limit", "design.md"), []byte("# Design\n")))
	cp1, err := wt.Snapshot("refs/good-vibes/rate-limit/task-1", "Add proposal")
	require.NoError(t, err)

	require.NoError(t, os.RemoveAll(filepath.Join(wt.Dir, "changes", "rate-limit")))
	require.NoError(t, fsx.WriteFile(filepath.Join(wt.Dir, "docs", "decisions", "rate-limit.md"), []byte(`---
id: rate-limit
title: Rate limit API
type: decision
summary: Add token bucket middleware.
---

# Rate limit API

## Context

API endpoints lack throttling.

## Decision

Add token bucket middleware.
`)))
	cp2, err := wt.Snapshot("refs/good-vibes/rate-limit/close", "Close rate-limit")
	require.NoError(t, err)

	store := orchestrate.NewStore(h.dir)
	run, err := store.New("rate-limit", "", fixedNow)
	require.NoError(t, err)
	run.Title = "Rate limit API"
	run.Branch = "gv/rate-limit"
	run.Base = baseSHA
	run.Worktree = wt.Dir
	run.Status = orchestrate.Done
	run.Checkpoints = []orchestrate.Checkpoint{
		{Name: "task-1", Ref: cp1.Ref, Commit: cp1.Commit, Tree: cp1.Tree, Message: "Add proposal", Task: 1, Phase: 1},
		{
			Name:    "close",
			Ref:     cp2.Ref,
			Commit:  cp2.Commit,
			Tree:    cp2.Tree,
			Message: "Close rate-limit",
			Task:    2,
			Phase:   1,
		},
	}
	require.NoError(t, store.Save(run))

	// The fixture covers a task checkpoint and a close checkpoint.
	require.Len(t, run.Checkpoints, 2)
	assert.Equal(t, baseSHA, run.Base)

	// Main checkout is still on main; ADR does not exist on disk.
	_, statErr := os.Stat(h.path("docs", "decisions", "rate-limit.md"))
	require.ErrorIs(t, statErr, os.ErrNotExist)

	// Dry-run does not push, create PR, replay, or delete checkpoint refs.
	dryOut := h.mustRun("pr", "rate-limit", "--dry-run")
	createdAfterDryRun := len(prov.created)
	checkpointRefsAfterDryRun := gitIn(t, h.dir, "for-each-ref", "refs/good-vibes/rate-limit/")

	// Real publish replays checkpoints, pushes branch, opens a draft PR with the
	// revision-aware ADR body, cleans up checkpoint refs, and keeps the local branch.
	out := h.mustRun("pr", "rate-limit")
	localSHA := gitIn(t, h.dir, "rev-parse", "refs/heads/gv/rate-limit")
	remoteSHA := gitIn(t, bare, "rev-parse", "refs/heads/gv/rate-limit")

	t.Run("TestPRReplaysCheckpointsBeforePublishing", func(t *testing.T) {
		t.Parallel()
		assert.Contains(t, out, "committed gv/rate-limit")
		assert.Contains(t, out, "opened PR #11 for rate-limit")
		assert.Less(
			t,
			strings.Index(out, "committed gv/rate-limit"),
			strings.Index(out, "opened PR #11"),
			"the replay writes the branch before the push",
		)
		require.Len(t, prov.created, 1)
		assert.Equal(t, "gv/rate-limit", prov.created[0].Head)
		assert.Equal(t, localSHA, remoteSHA, "the replayed branch reached the remote")
		assert.Len(
			t,
			strings.Fields(gitIn(t, h.dir, "rev-list", baseSHA+"..refs/heads/gv/rate-limit")),
			2,
			"the replay writes one commit per checkpoint",
		)
		assert.Contains(
			t,
			gitIn(t, h.dir, "show", cp1.Commit+":changes/rate-limit/design.md"),
			"# Design",
			"the task checkpoint's design file reached the branch",
		)
		assert.NoDirExists(t, wtPath)
	})

	t.Run("TestPRSinglePublishReplayCleanupAndRevisionAwareBody", func(t *testing.T) {
		t.Parallel()
		assert.Contains(t, dryOut, "[dry-run] rate-limit: gv/rate-limit -> main (fast-forward, draft)")
		assert.Zero(t, createdAfterDryRun)
		assert.NotEmpty(t, checkpointRefsAfterDryRun)

		assert.Contains(
			t,
			out,
			"opened PR #11 for rate-limit (gv/rate-limit -> main): https://github.com/acme/widget/pull/11",
		)
		require.Len(t, prov.created, 1)
		assert.True(t, prov.created[0].Draft)
		assert.Equal(t, "docs: Rate limit API", prov.created[0].Title,
			"the run's checkpoints only touch docs, so the title carries the docs type")
		assert.Contains(t, prov.created[0].Body, "API endpoints lack throttling.")
		assert.Contains(t, prov.created[0].Body, "Add token bucket middleware.")
		assert.NotContains(t, prov.created[0].Body, "(docs/decisions/rate-limit.md)")
		assert.Regexp(
			t,
			`https://github\.com/acme/widget/blob/[0-9a-f]{40}/changes/rate-limit/proposal\.md`,
			prov.created[0].Body,
		)
		assert.Regexp(
			t,
			`https://github\.com/acme/widget/blob/[0-9a-f]{40}/docs/decisions/rate-limit\.md`,
			prov.created[0].Body,
		)
		assert.Positive(t, prov.repoURLCalls, "the PR body links must come from the injected provider")

		// Checkpoint refs deleted; local and remote branches exist.
		assert.Empty(t, gitIn(t, h.dir, "for-each-ref", "refs/good-vibes/rate-limit/"))
		assert.Equal(t, localSHA, remoteSHA)

		// Run state updated with PublishedHead and PR.
		saved, err := store.Latest("rate-limit")
		require.NoError(t, err)
		assert.Equal(t, localSHA, saved.PublishedHead)
		assert.Equal(t, orchestrate.Done, saved.Status)
		require.NotNil(t, saved.PR)
		assert.Equal(t, 11, saved.PR.Number)
		assert.True(t, saved.PR.Draft)
	})
}

// TestPRCurrentUsesInjectedProviderLinks proves the current-branch flow hands
// its provider to the PR body renderer, so the Docs footer keeps absolute
// permalinks.
func TestPRCurrentUsesInjectedProviderLinks(t *testing.T) {
	t.Parallel()
	testkit.WholeRun(t)

	h, _ := setupPublishRepo(t)
	prov := newFakePublishProvider()
	prov.repoURL = "https://github.com/acme/widget"
	h.publishProvider = func(config.PublishConfig) (publish.Provider, error) {
		return prov, nil
	}

	createRunBranchWithADR(t, h, "rate-limit-api", "Rate limit API", "main", nil)
	gitIn(t, h.dir, "checkout", "gv/rate-limit-api")

	out := h.mustRun("pr", "rate-limit-api", "--current")
	assert.Contains(t, out, "opened PR #11 for rate-limit-api (gv/rate-limit-api -> main)")
	require.Len(t, prov.created, 1)
	assert.Equal(t, "gv/rate-limit-api", prov.created[0].Head)
	assert.Positive(t, prov.repoURLCalls, "the PR body links must come from the injected provider")
	assert.Regexp(
		t,
		`https://github\.com/acme/widget/blob/[0-9a-f]{40}/docs/decisions/rate-limit-api\.md`,
		prov.created[0].Body,
	)
}

func TestPRCurrentRefusesTheBaseBranch(t *testing.T) {
	t.Parallel()
	testkit.WholeRun(t)

	h, _ := setupPublishRepo(t)
	prov := newFakePublishProvider()
	h.publishProvider = func(config.PublishConfig) (publish.Provider, error) {
		return prov, nil
	}
	createRunBranchWithADR(t, h, "rate-limit-api", "Rate limit API", "main", nil)
	gitIn(t, h.dir, "checkout", "main")

	err := h.run("pr", "rate-limit-api", "--current")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "is the base branch")
	assert.Empty(t, prov.created)
}

func TestPRIdempotentAndReadyAndBaseFlags(t *testing.T) {
	t.Parallel()
	testkit.WholeRun(t)

	h, _ := setupPublishRepo(t)
	prov := newFakePublishProvider()
	h.publishProvider = func(config.PublishConfig) (publish.Provider, error) {
		return prov, nil
	}

	createRunBranchWithADR(t, h, "auth-core", "Auth core", "main", nil)
	gitIn(t, h.dir, "checkout", "-b", "release/v1", "main")
	gitIn(t, h.dir, "push", "-u", "origin", "release/v1")
	gitIn(t, h.dir, "checkout", "main")

	out := h.mustRun("pr", "auth-core", "--ready", "--base", "release/v1")
	assert.Contains(t, out, "opened PR #11 for auth-core (gv/auth-core -> release/v1)")
	require.Len(t, prov.created, 1)
	assert.False(t, prov.created[0].Draft)
	assert.Equal(t, "release/v1", prov.created[0].Base)

	// Re-running is idempotent and updates the existing PR.
	out2 := h.mustRun("pr", "auth-core", "--base", "release/v1")
	assert.Contains(t, out2, "updated PR #11 for auth-core (gv/auth-core -> release/v1)")
	assert.Len(t, prov.created, 1)
	require.Len(t, prov.updated, 1)
}

func TestPRBatchStackedAndAll(t *testing.T) {
	t.Parallel()
	testkit.WholeRun(t)

	h, _ := setupPublishRepo(t)
	prov := newFakePublishProvider()
	h.publishProvider = func(config.PublishConfig) (publish.Provider, error) {
		return prov, nil
	}

	createRunBranchWithADR(t, h, "feat-a", "Feature A", "main", nil)
	createRunBranchWithADR(t, h, "feat-b", "Feature B", "gv/feat-a", []string{"feat-a"})
	createRunBranchWithADR(t, h, "feat-c", "Feature C", "gv/feat-b", []string{"feat-b"})

	// Pass out of order; publish should topologically sort bottom-to-top and link the stack.
	out := h.mustRun("pr", "feat-c", "feat-a", "feat-b")
	assert.Contains(t, out, "linked PR stack against main")
	require.Len(t, prov.created, 3)
	assert.Equal(t, "gv/feat-a", prov.created[0].Head)
	assert.Equal(t, "main", prov.created[0].Base)
	assert.Equal(t, "gv/feat-b", prov.created[1].Head)
	assert.Equal(t, "gv/feat-a", prov.created[1].Base)
	assert.Equal(t, "gv/feat-c", prov.created[2].Head)
	assert.Equal(t, "gv/feat-b", prov.created[2].Base)

	require.Len(t, prov.stackCalls, 1)
	assert.Equal(t, "main", prov.stackCalls[0].base)
	require.Len(t, prov.stackCalls[0].prs, 3)
	assert.Equal(t, []string{"gv/feat-a", "gv/feat-b", "gv/feat-c"}, []string{
		prov.stackCalls[0].prs[0].Head,
		prov.stackCalls[0].prs[1].Head,
		prov.stackCalls[0].prs[2].Head,
	})

	// `--all` re-publishes unmerged runs and warns gracefully when stacks are unsupported.
	prov.linkStackErr = publish.ErrStacksUnsupported
	allOut := h.mustRun("pr", "--all")
	assert.Contains(t, allOut, "updated PR #11 for feat-a")
	assert.Contains(t, allOut, "updated PR #12 for feat-b")
	assert.Contains(t, allOut, "updated PR #13 for feat-c")
	assert.Contains(t, allOut, "warning: GitHub Stacks is unavailable on this repository")
	assert.NotContains(t, allOut, "linked PR stack")

	// Merging feat-a into main excludes it from `--all`.
	gitIn(t, h.dir, "merge", "--ff-only", "gv/feat-a")
	gitIn(t, h.dir, "push", "origin", "main")
	prov.updated = nil
	allOut2 := h.mustRun("pr", "--all")
	assert.NotContains(t, allOut2, "for feat-a")
	assert.True(t, strings.Contains(allOut2, "for feat-b") && strings.Contains(allOut2, "for feat-c"))
}

func TestPRRefusesStoppedRunWithoutPushingOrDeletingCheckpoints(t *testing.T) {
	t.Parallel()
	testkit.WholeRun(t)

	h, bare := setupPublishRepo(t)
	prov := newFakePublishProvider()
	h.publishProvider = func(config.PublishConfig) (publish.Provider, error) {
		return prov, nil
	}

	baseSHA := gitIn(t, h.dir, "rev-parse", "main")
	repo := gitx.New(h.dir)
	wtPath := h.path(".good-vibes", "worktrees", "stopped-change")
	wt, err := repo.EnsureWorktree(wtPath, "gv/stopped-change", baseSHA)
	require.NoError(t, err)

	require.NoError(t, fsx.WriteFile(filepath.Join(wt.Dir, "work.txt"), []byte("wip\n")))
	cp, err := wt.Snapshot("refs/good-vibes/stopped-change/task-1", "WIP")
	require.NoError(t, err)

	store := orchestrate.NewStore(h.dir)
	run, err := store.New("stopped-change", "", fixedNow)
	require.NoError(t, err)
	run.Title = "Stopped change"
	run.Branch = "gv/stopped-change"
	run.Base = baseSHA
	run.Worktree = wt.Dir
	run.Status = orchestrate.Stopped
	run.Checkpoints = []orchestrate.Checkpoint{
		{Name: "task-1", Ref: cp.Ref, Commit: cp.Commit, Tree: cp.Tree, Message: "WIP", Task: 1, Phase: 1},
	}
	require.NoError(t, store.Save(run))

	err = h.run("pr", "stopped-change")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "good-vibes implement stopped-change --resume")
	assert.Empty(t, prov.created)
	assert.NotEmpty(t, gitIn(t, h.dir, "for-each-ref", "refs/good-vibes/stopped-change/"))
	assert.Empty(t, gitIn(t, bare, "for-each-ref", "refs/heads/gv/stopped-change"))
}

// TestPRPublishesDoneRun publishes one finished run in the state a person
// ships it: the change is already merged, so the PR body links the live ADR,
// and the repository's squash settings add the one merge warning.
func TestPRPublishesDoneRun(t *testing.T) {
	t.Parallel()
	testkit.WholeRun(t)

	h, _ := setupPublishRepo(t)
	prov := newFakePublishProvider()
	prov.repoURL = "https://github.com/acme/widget"
	prov.squash = publish.SquashSettings{
		AllowSquash: true,
		Title:       "COMMIT_OR_PR_TITLE",
		Message:     "COMMIT_MESSAGES",
	}
	prov.squashOK = true
	h.publishProvider = func(config.PublishConfig) (publish.Provider, error) {
		return prov, nil
	}

	createRunBranchWithADR(t, h, "rate-limit-api", "Rate limit API", "main", nil)
	changeSHA := gitIn(t, h.dir, "rev-parse", "gv/rate-limit-api^")

	// Landing the closed change puts its ADR on the default branch, so a later
	// publish renders a live link to the newest copy.
	gitIn(t, h.dir, "merge", "--ff-only", "gv/rate-limit-api")
	gitIn(t, h.dir, "push", "origin", "main")
	setOriginsDefaultBranch(t, h.dir, "main")

	out := h.mustRun("pr", "rate-limit-api")

	t.Run("TestPRLiveADRLinkAfterClose", func(t *testing.T) {
		t.Parallel()
		require.Len(t, prov.created, 1)
		body := prov.created[0].Body
		assert.Contains(t, body,
			"[ADR](https://github.com/acme/widget/blob/main/docs/decisions/rate-limit-api.md)")
		assert.Contains(t, body,
			"[Proposal](https://github.com/acme/widget/blob/"+changeSHA+"/changes/rate-limit-api/proposal.md)")
		assert.Contains(t, body,
			"[Design](https://github.com/acme/widget/blob/"+changeSHA+"/changes/rate-limit-api/design.md)")
	})

	t.Run("TestPRWarnsWhenSquashDropsTheRecord", func(t *testing.T) {
		t.Parallel()
		assert.Contains(t, out, "warning: squash merges will not use the pull request title and body")
		assert.Contains(t, out, publish.SquashFixCommand)
		assert.Equal(t, 1, strings.Count(out, "warning: squash merges"))
	})
}
