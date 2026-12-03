package cli

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/gitx"
	"github.com/kalverra/good-vibes/internal/orchestrate"
	"github.com/kalverra/good-vibes/internal/publish"
	"github.com/kalverra/good-vibes/internal/ship"
)

type prFlags struct {
	all    bool
	draft  bool
	ready  bool
	base   string
	remote string
	dryRun bool
	// current publishes the checked-out branch instead of the run branch.
	current bool
}

func (c *command) prCmd() *cobra.Command {
	var flags prFlags

	cmd := &cobra.Command{
		Use:   "pr [slug...]",
		Short: "Push finished change branches and open or update pull requests",
		Long: "Pushes one or more finished run branches safely and opens or updates pull\n" +
			"requests with a rendered PR body. When changes depend on each other, publishes\n" +
			"them bottom-to-top and links the stack.",
		Example: `good-vibes pr rate-limit-api
good-vibes pr rate-limit-api --ready
good-vibes pr auth-core api-gateway --dry-run
good-vibes pr --all
good-vibes pr rate-limit-api --current`,
		Args: cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return c.runPR(cmd.Context(), args, flags)
		},
	}

	cmd.Flags().BoolVar(&flags.all, "all", false, "publish all finished runs with unmerged branches")
	cmd.Flags().BoolVar(&flags.draft, "draft", false, "open new pull requests as drafts")
	cmd.Flags().BoolVar(&flags.ready, "ready", false, "open new pull requests as ready for review")
	cmd.Flags().StringVar(&flags.base, "base", "", "base branch for the pull request (single change only)")
	cmd.Flags().StringVar(&flags.remote, "remote", "", "git remote to push branches to (default from config)")
	cmd.Flags().BoolVar(&flags.dryRun, "dry-run", false, "show what would be pushed and opened without mutating")
	cmd.Flags().BoolVar(&flags.current, "current", false,
		"publish the checked-out branch, for a run already merged into a feature branch (one change only)")
	cmd.MarkFlagsMutuallyExclusive("draft", "ready")
	cmd.MarkFlagsMutuallyExclusive("all", "base")
	cmd.MarkFlagsMutuallyExclusive("all", "current")
	cmd.MarkFlagsMutuallyExclusive("dry-run", "current")
	return cmd
}

func (c *command) runPR(ctx context.Context, args []string, flags prFlags) error {
	if flags.all && len(args) > 0 {
		return errors.New("cannot specify change slugs with --all")
	}
	if !flags.all && len(args) == 0 {
		return errors.New("pass one or more change slugs, or use --all")
	}

	loaded, dir, err := c.load()
	if err != nil {
		return err
	}

	repo := gitx.New(dir)
	if !repo.IsRepo() {
		return fmt.Errorf("not a git repository: %s", dir)
	}

	remote := resolvePublishRemote(loaded.Config.Publish, flags.remote)

	if flags.current {
		return c.runPRCurrent(ctx, dir, loaded.Config, repo, args, flags)
	}

	runs, err := c.selectRunsForPR(dir, loaded.Config, repo, remote, args, flags.all)
	if err != nil {
		return err
	}
	if len(runs) == 0 {
		writef(c.app.Stdout, "nothing to publish\n")
		return nil
	}

	if !flags.dryRun {
		for _, run := range runs {
			if len(run.Checkpoints) > 0 {
				if err := ship.Replay(run, c.shipOptions(dir, loaded.Config, run, false)); err != nil {
					return err
				}
			}
		}
	}

	draft := loaded.Config.Publish.Draft
	if flags.draft {
		draft = true
	} else if flags.ready {
		draft = false
	}

	_, err = c.publishRuns(ctx, dir, loaded.Config, repo, runs, remote, flags.base, draft, flags.dryRun)
	return err
}

// runPRCurrent publishes the checked-out branch for one change. It is the
// follow-up to merging a run into a feature branch.
func (c *command) runPRCurrent(
	ctx context.Context,
	dir string,
	cfg config.Config,
	repo *gitx.Repo,
	slugs []string,
	flags prFlags,
) error {
	if len(slugs) != 1 {
		return errors.New("--current takes exactly one change slug")
	}
	if err := change.ValidateSlug(slugs[0]); err != nil {
		return err
	}
	run, err := orchestrate.NewStore(dir).Latest(slugs[0])
	if err != nil {
		if errors.Is(err, orchestrate.ErrNoRun) {
			return fmt.Errorf("change %q has no run; run `good-vibes implement` first", slugs[0])
		}
		return err
	}
	branch, err := repo.CurrentBranch()
	if err != nil {
		return err
	}
	opts := currentBranchOptions{base: flags.base, remote: flags.remote}
	switch {
	case flags.draft:
		draft := true
		opts.draft = &draft
	case flags.ready:
		draft := false
		opts.draft = &draft
	}
	_, err = c.publishCurrentBranch(ctx, dir, cfg, run, branch, opts)
	return err
}

func resolvePublishRemote(cfg config.PublishConfig, override string) string {
	remote := strings.TrimSpace(override)
	if remote == "" {
		remote = strings.TrimSpace(cfg.Remote)
	}
	if remote == "" {
		return "origin"
	}
	return remote
}

func (c *command) publishSingleRun(
	ctx context.Context,
	dir string,
	cfg config.Config,
	run *orchestrate.Run,
) (*publish.Result, error) {
	if run == nil {
		return nil, errors.New("publish: no run")
	}
	repo := gitx.New(dir)
	if !repo.IsRepo() {
		return nil, fmt.Errorf("not a git repository: %s", dir)
	}
	remote := resolvePublishRemote(cfg.Publish, "")
	return c.publishRuns(ctx, dir, cfg, repo, []*orchestrate.Run{run}, remote, "", cfg.Publish.Draft, false)
}

// publishCurrentBranch pushes the checked-out branch and opens or updates its
// pull request against the default branch. It serves the landing flow: after
// the run branch merges into a feature branch, the feature branch is what
// ships. The run's own branch and PR state stay untouched, because the PR
// belongs to the feature branch.
func (c *command) publishCurrentBranch(
	ctx context.Context,
	dir string,
	cfg config.Config,
	run *orchestrate.Run,
	branch string,
	opts currentBranchOptions,
) (*publish.Result, error) {
	if run == nil {
		return nil, errors.New("publish: no run")
	}
	if strings.TrimSpace(branch) == "" {
		return nil, errors.New("publish: no branch is checked out; check out the feature branch first")
	}
	repo := gitx.New(dir)
	if !repo.IsRepo() {
		return nil, fmt.Errorf("not a git repository: %s", dir)
	}
	prov, err := c.resolvePublishProvider(cfg.Publish, false)
	if err != nil {
		return nil, err
	}
	remote := resolvePublishRemote(cfg.Publish, opts.remote)
	candidates, _ := buildPublishCandidates(change.NewStore(cfg.ChangesDir(dir)), []*orchestrate.Run{run})
	// The feature branch has no published head to protect and no stacked base:
	// the plan falls back to the default branch.
	candidates[0].Branch = branch
	candidates[0].BaseBranch = ""
	candidates[0].PublishedHead = ""

	planOpts := publish.PlanOptions{
		ExplicitBase:  opts.base,
		ConfigBase:    cfg.Publish.Base,
		Remote:        remote,
		BranchForSlug: branchForSlugLookup(dir),
	}
	// A PR from the base branch into itself is never what a person wants.
	base, err := publish.ResolveBaseLocal(repo, candidates[0], planOpts, "")
	if err != nil {
		return nil, err
	}
	if base == branch {
		return nil, fmt.Errorf(
			"%s is the base branch; check out the feature branch that holds %s first",
			branch, run.Slug,
		)
	}

	draft := cfg.Publish.Draft
	if opts.draft != nil {
		draft = *opts.draft
	}
	res, err := publish.Publish(ctx, repo, prov, candidates, publish.Options{
		PlanOptions: planOpts,
		Dir:         dir,
		Draft:       draft,
		RenderPR: func(ctx context.Context, item publish.PlannedItem) (string, string, error) {
			return renderPRForRevision(ctx, cfg, dir, item.Branch, remote, prov, item.Slug, run)
		},
	})
	if err != nil {
		return nil, err
	}
	c.printPublishResult(res, false, draft)
	return res, nil
}

// currentBranchOptions are the overrides a caller may pass to publishCurrentBranch.
type currentBranchOptions struct {
	base   string
	remote string
	// draft overrides publish.draft when set.
	draft *bool
}

func (c *command) publishRuns(
	ctx context.Context,
	dir string,
	cfg config.Config,
	repo *gitx.Repo,
	runs []*orchestrate.Run,
	remote string,
	explicitBase string,
	draft bool,
	dryRun bool,
) (*publish.Result, error) {
	prov, err := c.resolvePublishProvider(cfg.Publish, dryRun)
	if err != nil {
		return nil, err
	}
	// A dry run and a disabled provider both leave prov nil; links still
	// resolve so the rendered body matches a real publish.
	links := publish.Links(prov)
	if prov == nil {
		links = c.forgeLinks(cfg.Publish)
	}

	candidates, runBySlug := buildPublishCandidates(change.NewStore(cfg.ChangesDir(dir)), runs)
	runStore := orchestrate.NewStore(dir)

	res, err := publish.Publish(ctx, repo, prov, candidates, publish.Options{
		ExplicitBase:  explicitBase,
		ConfigBase:    cfg.Publish.Base,
		Remote:        remote,
		BranchForSlug: branchForSlugLookup(dir),
		Dir:           dir,
		Draft:         draft,
		DryRun:        dryRun,
		RenderPR: func(ctx context.Context, item publish.PlannedItem) (string, string, error) {
			return renderPRForRevision(ctx, cfg, dir, item.Branch, remote, links, item.Slug, runBySlug[item.Slug])
		},
		OnPublished: func(_ context.Context, item publish.PlannedItem, headSHA string, pr *publish.PR) error {
			run := runBySlug[item.Slug]
			if run != nil {
				run.PublishedHead = headSHA
				if pr != nil {
					run.PR = &orchestrate.PRState{
						Number: pr.Number,
						URL:    pr.URL,
						Base:   pr.Base,
						Draft:  pr.Draft,
					}
				}
				if err := runStore.Save(run); err != nil {
					return err
				}
			}
			if _, err := repo.DeleteRefsWithPrefix("refs/good-vibes/" + item.Slug + "/"); err != nil {
				return fmt.Errorf("delete checkpoint refs for %q: %w", item.Slug, err)
			}
			return nil
		},
	})
	if err != nil {
		return nil, err
	}

	c.printPublishResult(res, dryRun, draft)
	return res, nil
}

func (c *command) selectRunsForPR(
	dir string,
	cfg config.Config,
	repo *gitx.Repo,
	remote string,
	slugs []string,
	all bool,
) ([]*orchestrate.Run, error) {
	runStore := orchestrate.NewStore(dir)
	if !all {
		runs := make([]*orchestrate.Run, 0, len(slugs))
		for _, slug := range slugs {
			if err := change.ValidateSlug(slug); err != nil {
				return nil, err
			}
			run, err := runStore.Latest(slug)
			if err != nil {
				if errors.Is(err, orchestrate.ErrNoRun) {
					return nil, fmt.Errorf(
						"change %q has no run; run `good-vibes implement --style orchestrated` first",
						slug,
					)
				}
				return nil, err
			}
			if err := validateRunReadyForPR(run); err != nil {
				return nil, err
			}
			runs = append(runs, run)
		}
		return runs, nil
	}

	allRuns, err := runStore.List()
	if err != nil {
		return nil, err
	}
	latestOrder := make([]string, 0)
	latestBySlug := make(map[string]*orchestrate.Run)
	for _, run := range allRuns {
		if _, seen := latestBySlug[run.Slug]; !seen {
			latestOrder = append(latestOrder, run.Slug)
		}
		latestBySlug[run.Slug] = run
	}

	trunk := strings.TrimSpace(cfg.Publish.Base)
	if trunk == "" {
		var err error
		trunk, err = repo.DefaultBranch(remote)
		if err != nil {
			return nil, fmt.Errorf("detect default branch for %s: %w", remote, err)
		}
	}
	trunkSHA, hasTrunk, err := repo.RefHash("refs/heads/" + trunk)
	if err != nil {
		return nil, fmt.Errorf("resolve trunk %q: %w", trunk, err)
	}

	var selected []*orchestrate.Run
	for _, slug := range latestOrder {
		run := latestBySlug[slug]
		if run.Status != orchestrate.Done || run.Branch == "" || run.Branch == trunk {
			continue
		}
		branchSHA, ok, err := repo.RefHash("refs/heads/" + run.Branch)
		if err != nil {
			return nil, fmt.Errorf("resolve branch %q: %w", run.Branch, err)
		}
		if !ok {
			continue
		}
		if hasTrunk {
			merged, err := repo.IsAncestor(branchSHA, trunkSHA)
			if err == nil && merged {
				continue
			}
		}
		selected = append(selected, run)
	}
	return selected, nil
}

func branchForSlugLookup(dir string) func(string) (string, bool) {
	runStore := orchestrate.NewStore(dir)
	return func(slug string) (string, bool) {
		r, err := runStore.Latest(slug)
		if err != nil || r.Branch == "" {
			return "", false
		}
		return r.Branch, true
	}
}

func validateRunReadyForPR(run *orchestrate.Run) error {
	if run.Status == orchestrate.Running {
		return fmt.Errorf(
			"run %s for %q is still running; stop or finish it before publishing",
			run.ID, run.Slug,
		)
	}
	if run.Group != nil {
		return fmt.Errorf(
			"run %s for %q is inside parallel group %q (%s); resume it with `good-vibes implement %s --run %s`",
			run.ID, run.Slug, run.Group.Name, groupProgress(run.Group), run.Slug, run.ID,
		)
	}
	if run.Status != orchestrate.Done {
		return fmt.Errorf(
			"run %s for %q is %s; resume it with `good-vibes implement %s --resume` before publishing",
			run.ID, run.Slug, run.Status, run.Slug,
		)
	}
	if run.Branch == "" {
		return fmt.Errorf("run %s for %q has no branch", run.ID, run.Slug)
	}
	return nil
}

// forgeLinks returns the source of forge links for PR bodies. It keeps link
// lookup on when publishing is disabled, so an empty provider still resolves
// GitHub links.
func (c *command) forgeLinks(cfg config.PublishConfig) publish.Links {
	if c.app.PublishProvider != nil {
		prov, err := c.app.PublishProvider(cfg)
		if err != nil || prov == nil {
			return nil
		}
		return prov
	}
	switch cfg.Provider {
	case "", "github":
		return publish.NewGitHubProvider()
	default:
		return nil
	}
}

func (c *command) resolvePublishProvider(cfg config.PublishConfig, dryRun bool) (publish.Provider, error) {
	if c.app.PublishProvider != nil {
		return c.app.PublishProvider(cfg)
	}
	switch cfg.Provider {
	case "":
		if dryRun {
			return nil, nil
		}
		return nil, errors.New(`publish.provider is disabled in config; set publish.provider = "github" to enable`)
	case "github":
		return publish.NewGitHubProvider(), nil
	default:
		return nil, fmt.Errorf("unsupported publish provider %q", cfg.Provider)
	}
}

func buildPublishCandidates(
	changeStore *change.Store,
	runs []*orchestrate.Run,
) ([]publish.Candidate, map[string]*orchestrate.Run) {
	candidates := make([]publish.Candidate, 0, len(runs))
	runBySlug := make(map[string]*orchestrate.Run, len(runs))
	for _, run := range runs {
		runBySlug[run.Slug] = run
		var deps []string
		if ch, err := changeStore.Get(run.Slug); err == nil {
			if prop, err := ch.LoadProposal(); err == nil {
				deps = prop.Meta.DependsOn
			}
		}
		candidates = append(candidates, publish.Candidate{
			Slug:          run.Slug,
			Branch:        run.Branch,
			BaseBranch:    run.BaseBranch,
			PublishedHead: run.PublishedHead,
			DependsOn:     deps,
		})
	}
	return candidates, runBySlug
}

func renderPRForRevision(
	ctx context.Context,
	cfg config.Config,
	dir string,
	rev string,
	remote string,
	links publish.Links,
	slug string,
	run *orchestrate.Run,
) (title, body string, err error) {
	repo := gitx.New(dir)
	src := repo.FilesAt(rev)
	rec, err := change.ReadRecord(src, recordLayout(cfg, dir), slug)
	if err != nil {
		return "", "", err
	}
	bodyLinks := resolvePRBodyLinksAt(ctx, links, dir, remote, rev, rec.Paths, true)
	trailers, err := prBodyTrailers(src, rec, run)
	if err != nil {
		return "", "", err
	}
	body = change.RenderPRBody(rec, bodyLinks, trailers)
	fallback := ""
	header := change.PRHeader{}
	if run != nil {
		fallback = run.Title
		runHeader := orchestrate.RunHeader(run, repo.ChangedPaths)
		header = change.PRHeader{
			Type:     string(runHeader.Type),
			Scope:    runHeader.Scope,
			Breaking: runHeader.Breaking,
		}
	}
	title = change.PRTitleTyped(rec, fallback, header)
	return title, body, nil
}

func (c *command) printPublishResult(res *publish.Result, dryRun, draft bool) {
	if res == nil || len(res.Items) == 0 {
		writef(c.app.Stdout, "nothing to publish\n")
		return
	}
	mode := "ready"
	if draft {
		mode = "draft"
	}
	for _, item := range res.Items {
		if dryRun {
			writef(
				c.app.Stdout,
				"[dry-run] %s: %s -> %s (%s, %s)\n",
				item.Slug, item.Branch, item.Base, item.Push.Action, mode,
			)
			continue
		}
		if item.PR != nil {
			verb := "updated"
			if item.Created {
				verb = "opened"
			}
			writef(
				c.app.Stdout,
				"%s PR #%d for %s (%s -> %s): %s\n",
				verb, item.PR.Number, item.Slug, item.Branch, item.Base, item.PR.URL,
			)
		}
	}
	if res.StackLinked {
		writef(c.app.Stdout, "linked PR stack against %s\n", res.Trunk)
	}
	for _, w := range res.Warnings {
		writef(c.app.Stderr, "warning: %s\n", w)
	}
}
