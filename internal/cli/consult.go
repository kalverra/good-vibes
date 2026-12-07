package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/consult"
	"github.com/kalverra/good-vibes/internal/docs"
	"github.com/kalverra/good-vibes/internal/docshape"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/harness"
	"github.com/kalverra/good-vibes/internal/markdown"
	"github.com/kalverra/good-vibes/internal/orchestrate"
)

func (c *command) consultCmd() *cobra.Command {
	var critique bool
	var roleName string
	var effort string
	var paths []string
	var printOnly bool
	cmd := &cobra.Command{
		Use:   "consult <slug> [question]",
		Short: "Ask a strong model one question about a change",
		Long: "On a terminal, opens an interactive session with the change's advisor and writes\n" +
			"the answer under changes/<slug>/consults/. --critique asks the critic to list gaps\n" +
			"as questions instead. --print writes the brief to stdout and changes nothing. A\n" +
			"missing question opens a one-line prompt on a terminal and is an error otherwise.",
		Example: `good-vibes consult rate-limit-api "Should limits be per client or per key?"
good-vibes consult rate-limit-api "What is missing?" --critique
good-vibes consult rate-limit-api "Which storage?" --path internal/api --path internal/store
good-vibes consult rate-limit-api "Which storage?" --print`,
		Args: cobra.RangeArgs(1, 2),
		RunE: func(cmdCobra *cobra.Command, args []string) error {
			loaded, dir, err := c.load()
			if err != nil {
				return err
			}
			ch, err := c.change(loaded, dir, args[0])
			if err != nil {
				return err
			}
			question, err := c.consultQuestion(args)
			if err != nil {
				return err
			}
			_, err = c.runConsult(cmdCobra.Context(), loaded.Config, dir, ch, consultOptions{
				question: question,
				critique: critique,
				role:     roleName,
				effort:   effort,
				paths:    paths,
				print:    printOnly,
			})
			return err
		},
	}
	cmd.Flags().BoolVar(&critique, "critique", false, "list gaps as questions instead of advising")
	cmd.Flags().StringVar(
		&roleName,
		"role",
		"",
		"agent role: harness, harness:tier, or harness@model (default: plan.advisor or plan.critic)",
	)
	cmd.Flags().StringVar(&effort, "effort", "", "reasoning level: low, medium, high, xhigh, or max")
	cmd.Flags().StringArrayVar(&paths, "path", nil, "code path whose docs the brief includes (repeatable)")
	cmd.Flags().BoolVar(&printOnly, "print", false, "print the brief instead of starting a session")
	return cmd
}

// consultOptions are the flags one consult run reads.
type consultOptions struct {
	question string
	critique bool
	role     string
	effort   string
	paths    []string
	print    bool
}

// consultQuestion returns the question argument, or asks for one line on a
// terminal.
func (c *command) consultQuestion(args []string) (string, error) {
	if len(args) == 2 {
		return strings.TrimSpace(args[1]), nil
	}
	if !isTerminalReader(c.app.Stdin) || !isTerminal(c.app.Stdout) {
		return "", errors.New("consult needs a question; pass it as an argument or use --print")
	}
	writef(c.app.Stdout, "Question for the consultant: ")
	line, err := bufio.NewReader(c.app.Stdin).ReadString('\n')
	if err != nil && !errors.Is(err, fs.ErrClosed) && strings.TrimSpace(line) == "" {
		return "", fmt.Errorf("read question: %w", err)
	}
	question := strings.TrimSpace(line)
	if question == "" {
		return "", errors.New("no question given")
	}
	return question, nil
}

// runConsult builds the brief and either prints it or starts one interactive
// session, then reports edits made outside the notes file. It returns the
// project-relative notes path so a guided flow can show where the answer went.
func (c *command) runConsult(
	ctx context.Context,
	cfg config.Config,
	dir string,
	ch *change.Change,
	opts consultOptions,
) (string, error) {
	role, effort, err := consultRole(cfg, opts)
	if err != nil {
		return "", err
	}
	notesPath, err := consult.NextNotesPath(ch.Dir, opts.question)
	if err != nil {
		return "", err
	}
	notesRel := relSlash(dir, notesPath)
	brief, err := c.buildConsultBrief(cfg, dir, ch, opts, notesRel)
	if err != nil {
		return "", err
	}
	if opts.print {
		writef(c.app.Stdout, "%s", brief.Text)
		return notesRel, nil
	}
	if err := fsx.MkdirAll(filepath.Dir(notesPath)); err != nil {
		return "", fmt.Errorf("create %s: %w", filepath.Dir(notesPath), err)
	}
	allowed := []string{notesRel}
	if opts.critique {
		allowed = append(allowed, relSlash(dir, ch.ProposalPath()))
	}
	guard, err := consult.Begin(dir, allowed)
	if err != nil {
		return "", err
	}
	adapter, err := c.app.Harnesses(role.Harness, harnessOptions(cfg, role.Harness))
	if err != nil {
		return "", err
	}
	writef(c.app.Stdout, "consulting %s with %s; notes: %s\n", ch.Slug, role, notesRel)
	result, err := adapter.Run(ctx, harness.Request{
		Dir:         dir,
		Prompt:      brief.Text,
		Mode:        harness.Interactive,
		Permissions: harness.Edit,
		Model:       role.ModelFor(harnessOptions(cfg, role.Harness).Tiers),
		Effort:      effort,
		Role:        "consult",
		Stdin:       c.app.Stdin,
		Stdout:      c.app.Stdout,
		Stderr:      c.app.Stderr,
	})
	if err != nil {
		return "", err
	}
	if result.ExitCode != 0 {
		return "", fmt.Errorf("%s exited with code %d", role.Harness, result.ExitCode)
	}
	if _, statErr := os.Stat(notesPath); errors.Is(statErr, fs.ErrNotExist) {
		writef(c.app.Stdout, "warning: no notes file at %s\n", notesRel)
	}
	stray, err := guard.Stray()
	if err != nil {
		return "", err
	}
	expected := strings.Join(allowed, " and ")
	verb := "was"
	if len(allowed) > 1 {
		verb = "were"
	}
	for _, file := range stray {
		writef(c.app.Stdout,
			"warning: consult changed %s; only %s %s expected\n", file, expected, verb)
	}
	return notesRel, nil
}

// consultRole resolves the configured role and effort. The --effort flag wins,
// then the role's own #<effort>, then plan.advisor_effort for the advisor.
func consultRole(cfg config.Config, opts consultOptions) (orchestrate.Role, string, error) {
	raw, key := cfg.Plan.Advisor, "plan.advisor"
	effort := cfg.Plan.AdvisorEffort
	if opts.critique {
		raw, key = cfg.Plan.Critic, "plan.critic"
		effort = ""
	}
	if strings.TrimSpace(opts.role) != "" {
		raw, key = opts.role, "--role"
	}
	if strings.TrimSpace(raw) == "" {
		return orchestrate.Role{}, "", fmt.Errorf("%s is empty; set it or pass --role", key)
	}
	role, err := orchestrate.ParseRole(raw, cfg.DefaultHarness, orchestrate.KnownHarnesses(cfg))
	if err != nil {
		return orchestrate.Role{}, "", fmt.Errorf("%s: %w", key, err)
	}
	if role.Effort != "" {
		effort = role.Effort
	}
	if strings.TrimSpace(opts.effort) != "" {
		effort = strings.TrimSpace(opts.effort)
	}
	if err := config.ValidateEffort("--effort", effort); err != nil {
		return orchestrate.Role{}, "", err
	}
	return role, effort, nil
}

// buildConsultBrief gathers the stable context blocks and renders the brief.
func (c *command) buildConsultBrief(
	cfg config.Config,
	dir string,
	ch *change.Change,
	opts consultOptions,
	notesRel string,
) (consult.Brief, error) {
	proposal, err := ch.LoadProposal()
	if err != nil {
		return consult.Brief{}, err
	}
	keyDecisions, err := keyDecisionsBody(ch)
	if err != nil {
		return consult.Brief{}, err
	}
	tree := docs.NewTree(dir, cfg.Docs)
	scan, err := tree.Scan()
	if err != nil {
		return consult.Brief{}, err
	}
	for _, broken := range scan.Broken {
		writef(c.app.Stderr, "warning: %s: %v\n", broken.Rel, broken.Err)
	}
	paths, err := resolveProjectPaths(dir, opts.paths)
	if err != nil {
		return consult.Brief{}, err
	}
	input := consult.Input{
		Slug:         ch.Slug,
		Critique:     opts.critique,
		HighLevel:    highLevelDocs(cfg),
		Decisions:    areaDecisions(scan, proposal.Meta.Area),
		DocsFor:      docsFor(scan, paths),
		Proposal:     proposal.Body,
		KeyDecisions: keyDecisions,
		Question:     opts.question,
		NotesPath:    notesRel,
	}
	return input.Render(), nil
}

// keyDecisionsBody returns the design's Key decisions section with the hints
// still in place. Render strips them, so the brief and a hand-read file agree.
func keyDecisionsBody(ch *change.Change) (string, error) {
	design, err := ch.LoadDesign()
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", nil
		}
		return "", err
	}
	body, ok := markdown.SectionBody(design.Body, docshape.KeyDecisions)
	if !ok {
		return "", nil
	}
	return body, nil
}

// highLevelDocs lists the configured high-level docs by name and path.
func highLevelDocs(cfg config.Config) []consult.Doc {
	names := cfg.Docs.HighLevelNames()
	out := make([]consult.Doc, 0, len(names))
	for _, name := range names {
		doc := cfg.Docs.HighLevel[name]
		if strings.TrimSpace(doc.Path) == "" {
			continue
		}
		out = append(out, consult.Doc{Title: titleCase(name), Path: doc.Path})
	}
	return out
}

// areaDecisions lists the ADRs in the change's area by title and path.
func areaDecisions(scan docs.Scan, area string) []consult.Doc {
	area = strings.TrimSpace(area)
	var out []consult.Doc
	for _, doc := range scan.ADRs() {
		if strings.TrimSpace(doc.Meta.Area) != area {
			continue
		}
		out = append(out, consult.Doc{Title: doc.Meta.Title, Path: doc.Rel})
	}
	return out
}

// docsFor groups the docs-for matches for each requested path.
func docsFor(scan docs.Scan, paths []string) []consult.PathDocs {
	out := make([]consult.PathDocs, 0, len(paths))
	for _, query := range paths {
		result := scan.ForPaths([]string{query})
		out = append(out, consult.PathDocs{
			Path:      query,
			Living:    lookupDocs(result.Living),
			Decisions: lookupDocs(result.Decisions),
		})
	}
	return out
}

// lookupDocs maps lookup matches onto the brief's document shape.
func lookupDocs(matches []docs.LookupMatch) []consult.Doc {
	out := make([]consult.Doc, 0, len(matches))
	for _, match := range matches {
		out = append(out, consult.Doc{
			Title:   match.Doc.Meta.Title,
			Path:    match.Doc.Rel,
			Summary: match.Doc.Meta.Summary,
		})
	}
	return out
}

// titleCase turns a config name such as "architecture" into "Architecture".
func titleCase(name string) string {
	if name == "" {
		return name
	}
	return strings.ToUpper(name[:1]) + name[1:]
}
