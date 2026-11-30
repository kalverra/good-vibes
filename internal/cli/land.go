package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/closing"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/gitx"
	"github.com/kalverra/good-vibes/internal/orchestrate"
	"github.com/kalverra/good-vibes/internal/publish"
	"github.com/kalverra/good-vibes/internal/ship"
	"github.com/kalverra/good-vibes/internal/tui"
)

// Landing modes. A run lands by merging its branch into the current checkout
// or by checking the branch out.
const (
	landMerge    = config.LandMerge
	landCheckout = config.LandCheckout
)

// shipOptions builds the landing options for one run. The screen is set only
// when the caller can show one, and the forge only when a provider can open a
// pull request.
func (c *command) shipOptions(
	dir string,
	cfg config.Config,
	run *orchestrate.Run,
	interactive bool,
) ship.Options {
	o := ship.Options{
		Dir:    dir,
		Config: cfg,
		Repo:   ship.NewGitRepo(dir, run),
		Now:    c.app.Now,
		Out:    c.app.Stdout,
		Err:    c.app.Stderr,
	}
	if c.canLandScreen(interactive) {
		o.Screen = cliScreen{c: c}
	}
	if c.canOpenPR(cfg, run) {
		o.Forge = newCLIForge(c, dir, cfg, run)
	}
	return o
}

// landRun lands a run through ship and renders what it did. commit --merge and
// --checkout use it.
func (c *command) landRun(
	dir string,
	cfg config.Config,
	run *orchestrate.Run,
	mode string,
	signed, interactive bool,
) error {
	outcome, err := ship.Land(
		context.Background(), run, mode, signed, c.shipOptions(dir, cfg, run, interactive),
	)
	if err != nil {
		return err
	}
	c.renderShipOutcome(dir, cfg, run, outcome)
	return nil
}

// cliScreen shows the landing screen through the injected hook or Bubble Tea.
type cliScreen struct {
	c *command
}

// Open shows the landing screen.
func (s cliScreen) Open(ctx context.Context, opts ship.ScreenOptions) (*ship.ScreenResult, error) {
	return s.c.openLand(ctx, opts)
}

// cliForge pushes a branch and opens or updates its pull request through the
// cli publish flow.
type cliForge struct {
	c    *command
	dir  string
	cfg  config.Config
	run  *orchestrate.Run
	repo *gitx.Repo
}

func newCLIForge(c *command, dir string, cfg config.Config, run *orchestrate.Run) *cliForge {
	return &cliForge{c: c, dir: dir, cfg: cfg, run: run, repo: gitx.New(dir)}
}

// RunPRLabel formats the Open PR row label for the ready view.
func (f *cliForge) RunPRLabel(current string) string {
	if f.run.PR != nil && f.run.PR.Number > 0 {
		return fmt.Sprintf("Update PR #%d", f.run.PR.Number)
	}
	base := f.prBaseLabel(current)
	if f.cfg.Publish.Draft {
		return "Open draft PR against " + base
	}
	return "Open PR against " + base
}

// prBaseLabel resolves the display base branch for the Open PR label without
// making network calls.
func (f *cliForge) prBaseLabel(current string) string {
	candidates, _ := buildPublishCandidates(
		change.NewStore(f.cfg.ChangesDir(f.dir)),
		[]*orchestrate.Run{f.run},
	)
	base, err := publish.ResolveBaseLocal(
		f.repo,
		candidates[0],
		publish.PlanOptions{
			ConfigBase:    f.cfg.Publish.Base,
			Remote:        resolvePublishRemote(f.cfg.Publish, ""),
			BranchForSlug: branchForSlugLookup(f.dir),
		},
		current,
	)
	if err != nil {
		if current != "" {
			return current
		}
		return "main"
	}
	return base
}

// BranchPRLabel formats the post-merge Open PR row: the branch the merge
// landed on, and the branch its PR targets.
func (f *cliForge) BranchPRLabel(current string) string {
	candidates, _ := buildPublishCandidates(
		change.NewStore(f.cfg.ChangesDir(f.dir)),
		[]*orchestrate.Run{f.run},
	)
	candidates[0].Branch = current
	candidates[0].BaseBranch = ""
	base, err := publish.ResolveBaseLocal(
		f.repo,
		candidates[0],
		publish.PlanOptions{
			ConfigBase:    f.cfg.Publish.Base,
			Remote:        resolvePublishRemote(f.cfg.Publish, ""),
			BranchForSlug: branchForSlugLookup(f.dir),
		},
		"",
	)
	if err != nil || base == "" {
		base = "main"
	}
	verb := "Open PR"
	if f.cfg.Publish.Draft {
		verb = "Open draft PR"
	}
	return fmt.Sprintf("%s for %s against %s", verb, current, base)
}

// OpenRunPR pushes the run branch and opens or updates its pull request.
func (f *cliForge) OpenRunPR(ctx context.Context) (*ship.PRResult, error) {
	res, err := f.c.publishSingleRun(ctx, f.dir, f.cfg, f.run)
	if err != nil {
		return nil, err
	}
	return publishedPR(res), nil
}

// OpenBranchPR pushes the branch the merge landed on and opens or updates its
// pull request.
func (f *cliForge) OpenBranchPR(ctx context.Context) (*ship.PRResult, error) {
	branch, err := f.repo.CurrentBranch()
	if err != nil {
		return nil, err
	}
	res, err := f.c.publishCurrentBranch(
		ctx, f.dir, f.cfg, f.run, branch, currentBranchOptions{},
	)
	if err != nil {
		return nil, err
	}
	return publishedPR(res), nil
}

// publishedPR reports the pull request a publish result opened or updated.
func publishedPR(res *publish.Result) *ship.PRResult {
	if res != nil && len(res.Items) > 0 && res.Items[0].PR != nil {
		pr := res.Items[0].PR
		return &ship.PRResult{Number: pr.Number, URL: pr.URL, Base: pr.Base}
	}
	return nil
}

// printBranchPRHint names the follow-up after a merge: open a pull request for
// the branch the run landed on.
func (c *command) printBranchPRHint(run *orchestrate.Run) {
	tui.RenderNextSteps(c.app.Stdout, tui.NextStep{
		Label:   "pr",
		Command: "good-vibes pr " + run.Slug + " --current",
		Note:    "push this branch and open a PR",
	})
}

// ship finishes a done run with the recipe its policy asks for. It never ships
// a stopped run: a person resumes or commits that one. Each step runs in order
// through ship. The first step that needs a person opens the landing screen
// there; without a terminal the run stops, keeps its branch, and prints the
// commands that finish the recipe.
func (c *command) ship(dir string, cfg config.Config, run *orchestrate.Run, interactive bool) error {
	if run == nil || run.Status != orchestrate.Done {
		return nil
	}
	// The base may have moved after the final gate. Sync once before the
	// recipe, and retry once if it moved again while the sync ran. A second
	// move falls back to the landing screen so a person decides.
	stillMoving, err := c.resyncForShip(dir, cfg, run)
	if err != nil {
		return err
	}
	var outcome ship.Outcome
	var shipErr error
	if stillMoving {
		outcome, shipErr = c.askShip(dir, cfg, run, interactive)
	} else if replayErr := c.replayForLanding(dir, cfg, run); replayErr != nil {
		return replayErr
	} else {
		outcome, shipErr = c.shipRecipe(dir, cfg, run, interactive)
	}
	if shipErr == nil {
		c.renderShipOutcome(dir, cfg, run, outcome)
	}
	c.recordShip(dir, cfg, run, outcome)
	return shipErr
}

// shipRecipe runs the ordered recipe a run's policy asks for. An empty recipe
// keeps the branch; ask opens the landing screen. The outcome records what
// happened so the report can name it.
func (c *command) shipRecipe(
	dir string,
	cfg config.Config,
	run *orchestrate.Run,
	interactive bool,
) (ship.Outcome, error) {
	recipe := orchestrate.PolicyFor(run, cfg).Ship
	if len(recipe) == 1 && recipe[0] == config.ShipAsk {
		return c.askShip(dir, cfg, run, interactive)
	}
	signed := cfg.Implement.Commit == config.CommitSign
	return ship.RunRecipe(
		context.Background(), run, recipe, signed, c.shipOptions(dir, cfg, run, interactive),
	)
}

// recordShip saves what the recipe did and refreshes the run summary with it.
// The report reads the saved outcome after ship returns.
func (c *command) recordShip(
	dir string,
	cfg config.Config,
	run *orchestrate.Run,
	outcome ship.Outcome,
) {
	if run == nil || run.Status != orchestrate.Done {
		return
	}
	now := time.Now
	if c.app.Now != nil {
		now = c.app.Now
	}
	state := &orchestrate.ShipState{
		Steps:        slices.Clone(orchestrate.PolicyFor(run, cfg).Ship),
		At:           now().UTC().Format(time.RFC3339),
		Signed:       outcome.Signed,
		Merged:       outcome.MergedHead,
		MergedBranch: outcome.MergedBranch,
		CheckedOut:   outcome.CheckedOut,
		Pushed:       outcome.Pushed,
		Kept:         outcome.Kept || (!outcome.Landed && !outcome.PROpened),
	}
	if len(outcome.RanSteps) > 0 {
		state.Steps = slices.Clone(outcome.RanSteps)
	}
	per := run.CommitPer
	if per == "" {
		per = orchestrate.PerTask
	}
	if plans, err := orchestrate.CommitPlans(run, per); err == nil {
		state.Commits = len(plans)
	}
	run.Ship = state
	if err := orchestrate.NewStore(dir).Save(run); err != nil {
		writef(c.app.Stderr, "warning: save ship outcome: %v\n", err)
	}
	if err := orchestrate.RefreshRunSummary(dir, run); err != nil {
		writef(c.app.Stderr, "warning: update run summary: %v\n", err)
	}
}

// resyncForShip syncs a finished run with its base branch when the base moved.
// It retries once, so a sync that lets the base move again still ships from the
// latest tip. A second move reports that the caller should fall back to the
// landing screen.
func (c *command) resyncForShip(
	dir string,
	cfg config.Config,
	run *orchestrate.Run,
) (bool, error) {
	if run == nil || run.Status != orchestrate.Done {
		return false, nil
	}
	for range 2 {
		next, synced, err := orchestrate.Resync(context.Background(), orchestrate.ResyncOptions{
			ProjectDir: dir,
			Config:     cfg,
			Run:        run,
			Harness:    c.app.Harnesses,
			Now:        c.app.Now,
			Stdout:     c.app.Stdout,
			Stderr:     c.app.Stderr,
			Environ:    c.app.Environ,
		})
		if next != nil {
			*run = *next
		}
		if err != nil {
			return false, err
		}
		if !synced {
			return false, nil
		}
	}
	return true, nil
}

// askShip opens the landing screen, or asks on a terminal without a screen.
// Without a terminal it prints the commands that land the branch later.
func (c *command) askShip(
	dir string,
	cfg config.Config,
	run *orchestrate.Run,
	interactive bool,
) (ship.Outcome, error) {
	signed := cfg.Implement.Commit == config.CommitSign
	if c.canLandScreen(interactive) {
		return ship.Land(
			context.Background(), run, "", signed, c.shipOptions(dir, cfg, run, interactive),
		)
	}
	if !interactive {
		return ship.RunRecipe(
			context.Background(), run, nil, signed, c.shipOptions(dir, cfg, run, interactive),
		)
	}
	choice, err := c.askLand(run.Branch)
	if err != nil {
		return ship.Outcome{}, err
	}
	switch choice {
	case "m":
		return ship.Land(
			context.Background(), run, landMerge, signed,
			c.shipOptions(dir, cfg, run, interactive),
		)
	case "c":
		return ship.Land(
			context.Background(), run, landCheckout, signed,
			c.shipOptions(dir, cfg, run, interactive),
		)
	default:
		return ship.RunRecipe(
			context.Background(), run, nil, signed, c.shipOptions(dir, cfg, run, interactive),
		)
	}
}

// canLandScreen reports whether the interactive landing screen has somewhere
// to go. Tests inject Land; otherwise both streams must be terminals.
func (c *command) canLandScreen(interactive bool) bool {
	if c.app.Land != nil {
		return true
	}
	return interactive && isTerminalReader(c.app.Stdin) && isTerminal(c.app.Stdout)
}

// canOpenPR reports whether a forge can push the run branch and open a PR.
func (c *command) canOpenPR(cfg config.Config, run *orchestrate.Run) bool {
	if run == nil || strings.TrimSpace(run.Branch) == "" {
		return false
	}
	return cfg.Publish.Provider != "" || c.app.PublishProvider != nil
}

// openLand shows the landing screen through the injected hook or Bubble Tea.
func (c *command) openLand(ctx context.Context, opts ship.ScreenOptions) (*ship.ScreenResult, error) {
	opts.Stdin = c.app.Stdin
	opts.Stdout = c.app.Stdout
	if c.app.Land != nil {
		return c.app.Land(ctx, opts)
	}
	return tui.Land(ctx, opts)
}

// renderShipOutcome prints what ship did: the recipe commands still to run, the
// land-later pair, the close step after a landing, and the PR hint.
func (c *command) renderShipOutcome(
	dir string,
	cfg config.Config,
	run *orchestrate.Run,
	outcome ship.Outcome,
) {
	if run == nil {
		return
	}
	if len(outcome.Next) > 0 {
		c.printRecipeCommands(run, cfg, outcome.Signed, outcome.Next)
		return
	}
	if !outcome.Landed {
		if outcome.Kept {
			c.printLandCommand(run)
		}
		return
	}
	if run.Close.Closed() {
		c.finishAutoClosedLanding(dir, cfg, run)
	} else {
		writef(c.app.Stdout, "%s\n", closing.NextStep(
			closing.Tree{Dir: dir, Config: cfg}, run.Slug, run.Close,
		))
	}
	if outcome.PRHint {
		c.printBranchPRHint(run)
	}
}

// printRecipeCommands names the commands that finish a stopped recipe.
func (c *command) printRecipeCommands(
	run *orchestrate.Run,
	cfg config.Config,
	signed bool,
	steps []string,
) {
	commands := make([]tui.NextStep, 0, len(steps))
	for _, step := range steps {
		switch step {
		case config.ShipSign:
			commands = append(commands, tui.NextStep{
				Label:   "sign",
				Command: "good-vibes sign " + run.Slug,
				Note:    "sign the branch's commits",
			})
		case config.ShipMerge:
			command := fmt.Sprintf("good-vibes commit %s --merge", run.Slug)
			if signed {
				command = fmt.Sprintf("good-vibes commit %s --sign --merge", run.Slug)
			}
			commands = append(commands, tui.NextStep{
				Label:   "merge",
				Command: command,
				Note:    "merge the branch into this checkout",
			})
		case config.ShipCheckout:
			command := fmt.Sprintf("good-vibes commit %s --checkout", run.Slug)
			if signed {
				command = fmt.Sprintf("good-vibes commit %s --sign --checkout", run.Slug)
			}
			commands = append(commands, tui.NextStep{
				Label:   "checkout",
				Command: command,
				Note:    "check out the branch in the main workspace",
			})
		case config.ShipPush:
			branch := strings.TrimSpace(run.BaseBranch)
			if branch == "" {
				branch = "main"
			}
			commands = append(commands, tui.NextStep{
				Label:   "push",
				Command: fmt.Sprintf("git push -u %s %s", resolvePublishRemote(cfg.Publish, ""), branch),
				Note:    "push the base branch",
			})
		case config.ShipPR:
			note := "push the branch and open a PR"
			if run.PR != nil {
				note = fmt.Sprintf("push new commits and update PR #%d", run.PR.Number)
			}
			commands = append(commands, tui.NextStep{
				Label:   "pr",
				Command: "good-vibes pr " + run.Slug,
				Note:    note,
			})
		}
	}
	if len(commands) == 0 {
		c.printLandCommand(run)
		return
	}
	tui.RenderNextSteps(c.app.Stdout, commands...)
}

// finishAutoClosedLanding cleans up run refs and branches after an auto-closed
// run lands and prints the ADR it wrote.
func (c *command) finishAutoClosedLanding(dir string, cfg config.Config, run *orchestrate.Run) {
	if !run.Close.Closed() {
		return
	}
	if err := c.cleanupRun(dir, cfg.Change.BranchPrefix, run.Slug); err != nil {
		writef(c.app.Stderr, "warning: clean up %s: %v\n", run.Slug, err)
	}
	writef(c.app.Stdout, "%s\n", closing.NextStep(
		closing.Tree{Dir: dir, Config: cfg}, run.Slug, run.Close,
	))
}

// replayForLanding writes the run branch from its checkpoints. A run that
// already wrote real commits, or whose worktree is gone, has nothing to replay.
func (c *command) replayForLanding(dir string, cfg config.Config, run *orchestrate.Run) error {
	if run == nil || run.Status != orchestrate.Done {
		return nil
	}
	commitMode := cfg.Implement.Commit
	if commitMode == config.CommitUnsigned || commitMode == config.CommitSign {
		return nil
	}
	if !isDir(run.Worktree) {
		return nil
	}
	repo := gitx.New(dir)
	if !repo.IsRepo() {
		return fmt.Errorf("not a git repository: %s", dir)
	}
	result, err := orchestrate.NewStore(dir).Materialize(
		repo,
		run,
		orchestrate.MaterializeOptions{RemoveWorktree: true},
	)
	if err != nil {
		return err
	}
	writef(
		c.app.Stdout,
		"committed %s at %s (%d %s commit(s), unsigned)\n",
		run.Branch,
		shortHash(result.Head),
		result.Commits,
		result.Per,
	)
	return nil
}

// printLandCommand tells a person how to land the run later, or publish it as
// a pull request. The pr command opens the pull request, or pushes new commits
// and refreshes the description of the one already open.
func (c *command) printLandCommand(run *orchestrate.Run) {
	prNote := "push the branch and open a PR"
	if run.PR != nil {
		prNote = fmt.Sprintf("push new commits and update the description of PR #%d", run.PR.Number)
	}
	tui.RenderNextSteps(c.app.Stdout,
		tui.NextStep{
			Label:   "land",
			Command: fmt.Sprintf("good-vibes commit %s --merge", run.Slug),
			Note:    "merge the branch into this checkout",
		},
		tui.NextStep{
			Label:   "pr",
			Command: "good-vibes pr " + run.Slug,
			Note:    prNote,
		},
	)
}

// askLand prompts for a merge, checkout, or later on a terminal. EOF and an
// empty answer both mean later.
func (c *command) askLand(branch string) (string, error) {
	reader := bufio.NewReader(c.app.Stdin)
	for {
		writef(c.app.Stdout, "Land %s? [m]erge / [c]heckout / [l]ater ", branch)
		line, err := reader.ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return "", fmt.Errorf("read landing choice: %w", err)
		}
		switch strings.ToLower(strings.TrimSpace(line)) {
		case "m", "merge":
			return "m", nil
		case "c", "checkout":
			return "c", nil
		case "l", "later", "":
			return "l", nil
		}
		writef(c.app.Stdout, "enter m, c, or l\n")
		if errors.Is(err, io.EOF) {
			return "l", nil
		}
	}
}
