package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/feed"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/implement"
	"github.com/kalverra/good-vibes/internal/markdown"
	"github.com/kalverra/good-vibes/internal/orchestrate"
	"github.com/kalverra/good-vibes/internal/templates"
)

func (c *command) proposeCmd() *cobra.Command {
	var title string
	var dependsOn []string
	cmd := &cobra.Command{
		Use:   "propose <slug>",
		Short: "Scaffold a proposal",
		Long: "Writes changes/<slug>/proposal.md. Fill in Why, Problem, and Decision\n" +
			"before asking for acceptance.",
		Example: `good-vibes propose rate-limit-api
good-vibes propose rate-limit-api --title "Rate limit the API"
good-vibes propose usage-rollup --depends-on rate-limit-api`,
		Args: cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			loaded, dir, err := c.load()
			if err != nil {
				return err
			}
			slug := strings.TrimSpace(args[0])
			if err := change.ValidateSlug(slug); err != nil {
				return err
			}
			if title == "" {
				title = titleFromSlug(slug)
			}
			dependencies, err := normalizeDependsOn(dependsOn)
			if err != nil {
				return err
			}
			content, err := templates.Render(templates.TemplateProposal, templates.Data{
				Slug:      slug,
				Title:     title,
				Date:      c.app.Now().Format(change.DateLayout),
				DependsOn: dependencies,
			})
			if err != nil {
				return err
			}
			created, err := c.store(loaded, dir).Create(slug, content)
			if err != nil {
				return err
			}
			writef(c.app.Stdout, "created %s\n", relative(dir, created.ProposalPath()))
			return nil
		},
	}
	cmd.Flags().StringVar(&title, "title", "", "human title (default: derived from the slug)")
	cmd.Flags().StringSliceVar(&dependsOn, "depends-on", nil,
		"change slugs this change waits on (comma-separated)")
	return cmd
}

// normalizeDependsOn trims the flag value and validates each slug. Existence is
// not required: a change may depend on one proposed later. `check` reports a
// missing dependency.
func normalizeDependsOn(values []string) ([]string, error) {
	var slugs []string
	for _, value := range values {
		slug := strings.TrimSpace(value)
		if slug == "" {
			continue
		}
		if err := change.ValidateSlug(slug); err != nil {
			return nil, fmt.Errorf("--depends-on: %w", err)
		}
		slugs = append(slugs, slug)
	}
	return slugs, nil
}

func (c *command) designCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "design <slug>",
		Short: "Scaffold or validate a design",
		Long: "With no design.md, writes the template. With a design.md, checks the TODO\n" +
			"grammar and moves the status to designed.",
		Example: `# Write design.md
good-vibes design rate-limit-api

# Validate the TODO and mark the change designed
good-vibes design rate-limit-api`,
		Args: cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			loaded, dir, err := c.load()
			if err != nil {
				return err
			}
			ch, err := c.change(loaded, dir, args[0])
			if err != nil {
				return err
			}
			if run, ok, err := orchestrate.NewStore(dir).Unfinished(ch.Slug); err != nil {
				return err
			} else if ok {
				return fmt.Errorf(
					"run %s is unfinished for %q; edit the design in %s",
					run.ID,
					ch.Slug,
					relative(dir, run.Worktree),
				)
			}
			proposal, err := ch.LoadProposal()
			if err != nil {
				return err
			}
			if loaded.Config.Flow.RequireAccept && proposal.Meta.Status != change.StatusRejected {
				if proposal.Meta.Status == change.StatusProposed {
					return fmt.Errorf(
						"change %q is not accepted; run `good-vibes accept %s --by <names> [--in <url>]` first",
						ch.Slug,
						ch.Slug,
					)
				}
				if problems := proposal.Meta.AcceptanceProblems(); len(problems) > 0 {
					return fmt.Errorf(
						"change %q has incomplete acceptance: %s",
						ch.Slug,
						strings.Join(problems, "; "),
					)
				}
			}
			return c.writeOrConfirmDesign(ch, proposal, dir)
		},
	}
	return cmd
}

// writeOrConfirmDesign scaffolds a missing design, or validates an existing one.
func (c *command) writeOrConfirmDesign(ch *change.Change, proposal *change.Proposal, dir string) error {
	path := ch.DesignPath()
	_, err := os.Stat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		title := markdown.Title(proposal.Body)
		if title == "" {
			title = titleFromSlug(ch.Slug)
		}
		content, err := templates.Render(templates.TemplateDesign, templates.Data{Slug: ch.Slug, Title: title})
		if err != nil {
			return err
		}
		if err := fsx.WriteFile(path, content); err != nil {
			return fmt.Errorf("write %s: %w", path, err)
		}
		writef(c.app.Stdout, "created %s\n", relative(dir, path))
		return nil
	case err != nil:
		return fmt.Errorf("check %s: %w", path, err)
	}

	design, err := change.LoadDesign(path)
	if err != nil {
		return err
	}
	todo, err := design.Todo()
	if err != nil {
		return fmt.Errorf("%s: %w", relative(dir, path), err)
	}
	if problems := todo.Validate(); len(problems) > 0 {
		var message strings.Builder
		writef(&message, "%s does not follow the TODO grammar:", relative(dir, path))
		for _, problem := range problems {
			writef(&message, "\n  - %s", problem)
		}
		return errors.New(message.String())
	}

	switch proposal.Meta.Status {
	case change.StatusProposed, change.StatusAccepted:
		proposal.Meta.Status = change.StatusDesigned
		if err := proposal.Save(); err != nil {
			return err
		}
		writef(c.app.Stdout, "%s is designed\n", ch.Slug)
	case change.StatusRejected:
		return fmt.Errorf("change %q is rejected and cannot be designed", ch.Slug)
	default:
		writef(c.app.Stdout, "%s is already %s\n", ch.Slug, proposal.Meta.Status)
	}
	return nil
}

func (c *command) acceptCmd() *cobra.Command {
	var by []string
	var in string
	cmd := &cobra.Command{
		Use:   "accept <slug> --by <names> [--in <url>]",
		Short: "Record proposal acceptance and the review",
		Long: "Sets the proposal to accepted and records who accepted it, when, and the\n" +
			"optional review URL.",
		Example: `good-vibes accept rate-limit-api --by adam,sam
good-vibes accept rate-limit-api --by adam \
  --in https://github.com/acme/api/pull/42`,
		Args: cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			if len(by) == 0 {
				return errors.New("--by is required: name at least one person")
			}
			loaded, dir, err := c.load()
			if err != nil {
				return err
			}
			ch, err := c.change(loaded, dir, args[0])
			if err != nil {
				return err
			}
			proposal, err := ch.LoadProposal()
			if err != nil {
				return err
			}
			if err := proposal.Accept(by, in, c.app.Now()); err != nil {
				return err
			}
			writef(c.app.Stdout, "accepted %s by %s", ch.Slug, strings.Join(proposal.Meta.AcceptedBy, ", "))
			if in != "" {
				writef(c.app.Stdout, " (%s)", in)
			}
			writef(c.app.Stdout, "\n")
			return nil
		},
	}
	cmd.Flags().StringSliceVar(&by, "by", nil, "people who accepted (comma-separated or repeated)")
	cmd.Flags().StringVar(&in, "in", "", "pull request or review doc URL (optional)")
	return cmd
}

func (c *command) statusCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:     "status [slug]",
		Short:   "Show active changes or one change",
		Example: "good-vibes status\ngood-vibes status rate-limit-api\ngood-vibes status --json",
		Args:    cobra.MaximumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			loaded, dir, err := c.load()
			if err != nil {
				return err
			}
			if asJSON {
				slug := ""
				if len(args) == 1 {
					slug = args[0]
				}
				document, err := feed.Build(loaded.Config, dir, slug)
				if err != nil {
					return err
				}
				encoder := json.NewEncoder(c.app.Stdout)
				encoder.SetIndent("", "  ")
				return encoder.Encode(document)
			}
			store := c.store(loaded, dir)
			if len(args) == 1 {
				ch, err := store.Get(args[0])
				if err != nil {
					return err
				}
				return c.printStatus(loaded.Config, ch, dir)
			}
			changes, err := store.List()
			if err != nil {
				return err
			}
			return c.printStatusTable(loaded.Config, dir, changes)
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the machine-readable feed")
	return cmd
}

// printStatusTable lists every active change.
func (c *command) printStatusTable(cfg config.Config, dir string, changes []*change.Change) error {
	if len(changes) == 0 {
		writef(c.app.Stdout, "no active changes\n")
		return nil
	}
	w := tabwriter.NewWriter(c.app.Stdout, 0, 0, 2, ' ', 0)
	writef(w, "SLUG\tSTATUS\tTASKS\tTITLE\n")
	dependencies := dependenciesIn(cfg, dir)
	for _, ch := range changes {
		display, run := c.changeForRun(cfg, dir, ch)
		status, title := "invalid", ""
		waiting := false
		proposal, err := display.LoadProposal()
		if err != nil {
			title = err.Error()
		} else {
			status = string(proposal.Meta.Status)
			title = markdown.Title(proposal.Body)
			unmet, err := dependencies.Unmet(proposal.Meta)
			if err != nil {
				return err
			}
			waiting = len(unmet) > 0
		}
		if run != nil {
			status += " (run)"
		}
		if waiting {
			status += " (waiting)"
		}
		writef(w, "%s\t%s\t%s\t%s\n", ch.Slug, status, taskProgress(display, run), title)
	}
	return w.Flush()
}

// dependenciesIn returns the resolver status uses. It always reads the main
// tree, so a dependency closed on main counts even while a run worktree still
// shows the change open.
func dependenciesIn(cfg config.Config, dir string) change.Dependencies {
	decisionsDir, _ := cfg.DecisionsDir(dir)
	return change.NewDependencies(change.NewStore(cfg.ChangesDir(dir)), decisionsDir)
}

// taskProgress returns "done/total" for a parsed design, else "-". A parallel
// group's unlanded lanes add the tasks they have already approved.
func taskProgress(ch *change.Change, run *orchestrate.Run) string {
	design, err := ch.LoadDesign()
	if err != nil {
		return "-"
	}
	todo, err := design.Todo()
	if err != nil {
		return "?"
	}
	done, total := todo.Counts()
	return fmt.Sprintf("%d/%d", done+laneTicks(run, todo), total)
}

// laneTicks counts tasks approved in a group's unlanded lanes. A landed lane
// already ticked the run worktree, and a task the run worktree already shows
// done is skipped, so a crash between ticking and saving the landing cannot
// count one task twice.
func laneTicks(run *orchestrate.Run, todo *change.Todo) int {
	if run == nil {
		return 0
	}
	done := doneTaskSet(todo)
	ticks := 0
	for task := range run.LaneApproved() {
		if !done[task] {
			ticks++
		}
	}
	return ticks
}

// doneTaskSet maps a design's 1-based global task numbers to whether they are
// already ticked.
func doneTaskSet(todo *change.Todo) map[int]bool {
	done := make(map[int]bool)
	if todo == nil {
		return done
	}
	global := 0
	for _, phase := range todo.Phases {
		for _, task := range phase.Tasks {
			global++
			if task.Done {
				done[global] = true
			}
		}
	}
	return done
}

// printStatus prints the detail of one change.
func (c *command) printStatus(cfg config.Config, ch *change.Change, dir string) error {
	display, run := c.changeForRun(cfg, dir, ch)
	proposal, err := display.LoadProposal()
	if err != nil {
		return err
	}
	out := c.app.Stdout
	writef(out, "%s: %s\n", ch.Slug, proposal.Meta.Status)
	if err := writeDependsOn(out, dependenciesIn(cfg, dir), proposal.Meta); err != nil {
		return err
	}
	if run != nil {
		writef(out, "run: %s %s phase %d task %d round %d\n",
			run.ID, run.Profile, run.Phase, run.Task, run.Round)
		if run.Roles != nil {
			writef(out, "worker: %s\n", run.Roles.Worker)
			for i, reviewer := range run.Roles.Reviewers {
				writef(out, "reviewer %d: %s\n", i+1, reviewer)
			}
		}
		writeSavedRoster(out, run.Roster)
		final, verify := savedFinalLineup(cfg, run)
		writeFinalPlan(out, final, verify)
		if run.Gate != nil {
			writef(out, "gate: %s\n", run.Gate.Stage)
		}
		summaryPath, ok := runSummaryPath(dir, run, display)
		if !ok && run.Gate != nil {
			summaryPath, ok = plannedSummaryPath(dir, run, display), true
		}
		if ok {
			writef(out, "summary: %s\n", relative(dir, summaryPath))
		}
		if run.StopReason != "" {
			writef(out, "stopped: %s\n", run.StopReason)
		}
		if run.Status == orchestrate.Done {
			writef(out, "land: good-vibes commit %s --merge\n", ch.Slug)
		}
		if run.Status == orchestrate.Stopped {
			writef(out, "resume: good-vibes implement %s --run %s\n", ch.Slug, run.ID)
		}
		writef(out, "worktree: %s\n", relative(dir, run.Worktree))
	}
	if title := markdown.Title(proposal.Body); title != "" {
		writef(out, "title: %s\n", title)
	}
	writef(out, "created: %s\n", proposal.Meta.Created)
	if len(proposal.Meta.AcceptedBy) > 0 {
		writef(out, "accepted by: %s\n", strings.Join(proposal.Meta.AcceptedBy, ", "))
	}
	if proposal.Meta.AcceptedIn != "" {
		writef(out, "accepted in: %s\n", proposal.Meta.AcceptedIn)
	}

	design, err := display.LoadDesign()
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			writef(out, "design: none (%s)\n", relative(dir, display.DesignPath()))
			return nil
		}
		return err
	}
	todo, err := design.Todo()
	if err != nil {
		// A broken TODO is reported, not treated as a status failure.
		writef(out, "design: %s\n", relative(dir, design.Path))
		return nil //nolint:nilerr // the problem is shown in the status line above
	}
	done, total := todo.Counts()
	done += laneTicks(run, todo)
	writef(out, "design: %d phases, %d/%d tasks done\n", len(todo.Phases), done, total)
	if run != nil && run.Group != nil {
		writeGroupLanes(out, run, todo)
	}
	if phase, task, ok := todo.Next(); ok {
		writef(out, "next: %s - %s\n", phase.Name, task.Text)
	}
	return nil
}

// writeDependsOn prints one line per declared dependency, in list order. A
// dependency closed with `done` reads done, and one with no folder or ADR
// reads not found.
func writeDependsOn(out io.Writer, dependencies change.Dependencies, meta change.Meta) error {
	resolved, err := dependencies.Resolve(meta)
	if err != nil {
		return err
	}
	for _, dep := range resolved {
		writef(out, "depends on: %s (%s)\n", dep.Slug, implement.DependencyState(dep))
	}
	return nil
}

// writeGroupLanes lists a parallel group's lanes and each lane's position.
func writeGroupLanes(out io.Writer, run *orchestrate.Run, todo *change.Todo) {
	group := run.Group
	writef(out, "group: %s, %d/%d lanes landed\n", group.Name, group.Landed, len(group.Lanes))
	maxRounds := 0
	if run.Roles != nil {
		maxRounds = run.Roles.MaxRounds
	}
	for i, lane := range group.Lanes {
		phaseName, tasksTotal := "", 0
		for _, phase := range todo.Phases {
			if phase.Number == lane.Phase {
				phaseName = phase.Name
				tasksTotal = len(phase.Tasks)
				break
			}
		}
		position := fmt.Sprintf("phase %d", lane.Phase)
		if phaseName != "" {
			position = phaseName
		}
		task := fmt.Sprintf("task %d", lane.Task)
		if tasksTotal > 0 {
			task = fmt.Sprintf("task %d/%d", lane.Task, tasksTotal)
		}
		status := lane.Status
		if status == "" {
			status = orchestrate.LanePending
		}
		writef(out, "lane %d: %s  %s  %s", i+1, status, position, task)
		if lane.Round > 0 {
			writef(out, "  round %d/%d", lane.Round, maxRounds)
		}
		writef(out, "\n")
	}
}

// titleFromSlug turns "rate-limit-api" into "Rate Limit Api".
func titleFromSlug(slug string) string {
	words := strings.Split(slug, "-")
	for i, word := range words {
		if word == "" {
			continue
		}
		words[i] = strings.ToUpper(word[:1]) + word[1:]
	}
	return strings.Join(words, " ")
}
