// Package check validates changes against the flow rules: proposal structure,
// acceptance, design structure, and the design TODO grammar. It also lints
// change docs with rumdl when the project has the tool and its config.
package check

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/docs"
	"github.com/kalverra/good-vibes/internal/docs/generated"
	"github.com/kalverra/good-vibes/internal/docshape"
	"github.com/kalverra/good-vibes/internal/frontmatter"
	"github.com/kalverra/good-vibes/internal/gitx"
	"github.com/kalverra/good-vibes/internal/lens"
	"github.com/kalverra/good-vibes/internal/managed"
	"github.com/kalverra/good-vibes/internal/markdown"
)

// Severity ranks a finding. Only errors make `good-vibes check` fail.
type Severity string

// Findings are errors or warnings.
const (
	Error Severity = "error"
	Warn  Severity = "warn"
)

// Finding is one rule violation.
type Finding struct {
	Path     string
	Rule     string
	Severity Severity
	Message  string
	// Fix is a command that clears the finding. It is empty when the rule has
	// no single command to run.
	Fix string
}

// String renders a finding for a terminal: path, rule, then message.
func (f Finding) String() string {
	return fmt.Sprintf("%s: %s: %s", f.Path, f.Rule, f.Message)
}

// Options configures the checks that span the project.
type Options struct {
	// ProjectDir is the project root.
	ProjectDir string
	// Config is the merged configuration.
	Config config.Config
	// Changed holds project-relative slash paths this change touched. It
	// selects the stricter lint level for changed docs.
	Changed map[string]bool
	// Store holds the active changes. The high-level guard reads amends from
	// it. Nil builds a store from Config.Change.Dir under ProjectDir.
	Store *change.Store
	// Fast skips the generated index and region checks, so a pre-commit hook
	// stays quick. Change structure and doc lint still run.
	Fast bool
	// Version is the running binary's version, used to judge the repo copies
	// good-vibes writes, such as skills and the AGENTS.md block.
	Version string
}

// All validates every active change and the docs tree.
func All(store *change.Store, opts Options) ([]Finding, error) {
	decisions, _ := docs.DecisionsFor(opts.Config, opts.ProjectDir)
	deps := change.NewDependencies(store, decisions)
	lenses, lensFindings := LoadLenses(opts.ProjectDir, opts.Config)
	findings, err := Changes(store, opts.Config, deps, lenses)
	if err != nil {
		return nil, err
	}
	findings = append(lensFindings, findings...)
	docOpts := opts
	docOpts.Store = store
	docFindings, err := Docs(docOpts)
	if err != nil {
		return nil, err
	}
	return append(findings, docFindings...), nil
}

// LoadLenses reads the configured lenses for one check run. A guidance file
// that fails to load is one finding on the config file, never one per change,
// because the problem belongs to the project and not to any change.
func LoadLenses(projectDir string, cfg config.Config) (lens.Set, []Finding) {
	lenses, err := lens.Load(projectDir, cfg)
	if err == nil {
		return lenses, nil
	}
	return lens.Set{}, []Finding{{
		Path:     filepath.Join(projectDir, config.ProjectFile),
		Rule:     "lens",
		Severity: Error,
		Message:  err.Error(),
	}}
}

// Changes validates every active change in the store.
func Changes(
	store *change.Store,
	cfg config.Config,
	deps change.Dependencies,
	lenses lens.Set,
) ([]Finding, error) {
	changes, err := store.List()
	if err != nil {
		return nil, err
	}
	var findings []Finding
	for _, c := range changes {
		findings = append(findings, Change(c, cfg, deps, lenses)...)
	}
	return findings, nil
}

// Docs validates the docs tree: front matter and section rules, the high-level
// guards, and the generated llms.txt map.
func Docs(opts Options) ([]Finding, error) {
	tree := docs.NewTree(opts.ProjectDir, opts.Config.Docs)
	scan, err := tree.Scan()
	if err != nil {
		return nil, err
	}
	store := opts.Store
	if store == nil {
		store = change.NewStore(opts.Config.ChangesDir(opts.ProjectDir))
	}
	findings := make([]Finding, 0)
	findings = append(findings, highLevelFindings(store, opts)...)
	decisions, _ := docs.DecisionsFor(opts.Config, opts.ProjectDir)
	lintOpts := docs.LintOptions{
		Changed:   opts.Changed,
		ChangeDir: opts.Config.Change.Dir,
		Decisions: decisions,
	}
	for _, finding := range scan.Lint(opts.Config.Docs, lintOpts) {
		findings = append(findings, docFinding(finding))
	}
	if opts.Fast {
		return findings, nil
	}
	for _, stale := range tree.StaleIndexes(scan, gitx.New(opts.ProjectDir).ProjectName(), opts.Config.Docs.Nav) {
		findings = append(findings, Finding{
			Path:     filepath.Join(opts.ProjectDir, filepath.FromSlash(stale)),
			Rule:     "index",
			Severity: Warn,
			Message:  stale + " is out of date; run `good-vibes docs index`",
			Fix:      "good-vibes docs index",
		})
	}
	genFindings, err := generatedDocFindings(scan, opts)
	if err != nil {
		return nil, err
	}
	findings = append(findings, genFindings...)
	for _, finding := range scan.LintVocab(context.Background(), opts.Config.Docs, lintOpts) {
		findings = append(findings, docFinding(finding))
	}
	for _, finding := range scan.CheckFences(context.Background(), opts.Config.Docs, lintOpts) {
		findings = append(findings, docFinding(finding))
	}
	return findings, nil
}

// Managed warns when the copies good-vibes writes into the project, the repo
// skills and the AGENTS.md block, are not the ones this binary would write. It
// prints one warning per state, never one per file, and an absent copy is
// quiet: a repo with no repo skills uses the guide stubs. The rule runs in fast
// mode too, because it reads only a few files.
func Managed(opts Options) ([]Finding, error) {
	report, err := managed.Inspect(opts.ProjectDir, opts.Version)
	if err != nil {
		return nil, err
	}
	states := []managed.State{
		managed.Missing,
		managed.Older,
		managed.Newer,
		managed.Differs,
		managed.Edited,
	}
	findings := make([]Finding, 0, len(states))
	for _, state := range states {
		results := report.WithState(state)
		if len(results) == 0 {
			continue
		}
		findings = append(findings, Finding{
			Path:     filepath.Join(opts.ProjectDir, filepath.FromSlash(results[0].Copy.Path)),
			Rule:     "managed-" + state.String(),
			Severity: Warn,
			Message:  managedMessage(report, state, results),
			Fix:      managedUpdateCommand(results),
		})
	}
	return findings, nil
}

// managedPathCap caps the other paths a managed warning lists. The remainder
// becomes a count, so one stale repo stays one readable line.
const managedPathCap = 5

// managedMessage describes one state for every copy in it. The subject and
// verb agree whether the state covers one skill, one block, or both.
func managedMessage(report managed.Report, state managed.State, results []managed.Result) string {
	subject, plural := managedSubject(results)
	verb, was, pronoun := "is", "was", "it"
	if plural {
		verb, was, pronoun = "are", "were", "them"
	}
	stamp := managedStamp(results)
	update := managedUpdateCommand(results)
	var message string
	switch state {
	case managed.Missing:
		message = fmt.Sprintf("%s %s missing; run %s", subject, verb, update)
	case managed.Older:
		message = fmt.Sprintf(
			"%s %s older than this binary (%s < %s); run %s",
			subject, verb, stamp, report.BinaryVersion, update)
	case managed.Newer:
		message = fmt.Sprintf(
			"%s %s newer than this binary (%s > %s); upgrade good-vibes",
			subject, verb, stamp, report.BinaryVersion)
	case managed.Differs:
		message = fmt.Sprintf(
			"%s %s not comparable with this binary (%s vs %s); "+
				"run %s if this binary is newer",
			subject, verb, stamp, report.BinaryVersion, update)
	case managed.Edited:
		message = fmt.Sprintf(
			"%s %s edited since this binary wrote %s; "+
				"run %s to overwrite",
			subject, was, pronoun, update)
	default:
		message = fmt.Sprintf("%s %s %s", subject, verb, state)
	}
	return message + managedOtherPaths(results)
}

// managedStamp reports the first version a copy in the state records. A state
// can hold only unstamped copies, so an empty stamp gets a readable label
// rather than a blank before the comparison.
func managedStamp(results []managed.Result) string {
	for _, result := range results {
		if result.Stamp != "" {
			return result.Stamp
		}
	}
	return "no stamp"
}

// managedUpdateCommand names the update that refreshes every copy in the
// state. Plain update leaves a copied harness skill alone, so a harness copy
// asks for the harness flag.
func managedUpdateCommand(results []managed.Result) string {
	for _, result := range results {
		if managed.IsHarnessPath(result.Copy.Path) {
			return "good-vibes update --harness claude"
		}
	}
	return "good-vibes update"
}

// managedSubject names the copies in one state, with a plural flag that picks
// the verb. Harness copies count as skills.
func managedSubject(results []managed.Result) (string, bool) {
	var skills, blocks int
	for _, result := range results {
		switch result.Copy.Kind {
		case managed.KindSkill:
			skills++
		case managed.KindAgentsBlock:
			blocks++
		}
	}
	skillText := managedSkillCount(skills)
	blockText := managedBlockCount(blocks)
	switch {
	case skills > 0 && blocks > 0:
		return skillText + " and " + blockText, true
	case blocks > 0:
		return blockText, blocks > 1
	default:
		return skillText, skills > 1
	}
}

// managedSkillCount names a number of skill copies.
func managedSkillCount(n int) string {
	if n == 1 {
		return "1 skill"
	}
	return fmt.Sprintf("%d skills", n)
}

// managedBlockCount names a number of AGENTS.md blocks.
func managedBlockCount(n int) string {
	if n == 1 {
		return "the AGENTS.md block"
	}
	return fmt.Sprintf("%d AGENTS.md blocks", n)
}

// managedOtherPaths lists the files after the first, capped with a count.
func managedOtherPaths(results []managed.Result) string {
	if len(results) <= 1 {
		return ""
	}
	other := results[1:]
	extra := 0
	if len(other) > managedPathCap {
		extra = len(other) - managedPathCap
		other = other[:managedPathCap]
	}
	paths := make([]string, 0, len(other))
	for _, result := range other {
		paths = append(paths, result.Copy.Path)
	}
	message := "; also " + strings.Join(paths, ", ")
	if extra > 0 {
		message += fmt.Sprintf(", and %d more", extra)
	}
	return message
}

// generatedDocFindings checks the marked regions whose body a generator
// produces. Out-of-date regions are errors: unlike prose, a generated region
// has one right answer. Marker problems are reported even when rendering stops
// early, so a broken region never passes silently.
func generatedDocFindings(scan docs.Scan, opts Options) ([]Finding, error) {
	regions, problems := generated.Find(scan, opts.Config.Docs.Generated)
	findings := make([]Finding, 0, len(problems))
	for _, problem := range problems {
		findings = append(findings, generatedFinding(problem))
	}
	results, err := generated.Render(
		context.Background(),
		opts.ProjectDir,
		opts.Config.Docs.Generated,
		regions,
	)
	if err != nil {
		return nil, err
	}
	for _, problem := range generated.Compare(results) {
		findings = append(findings, generatedFinding(problem))
	}
	return findings, nil
}

// generatedFinding carries a generated region problem into the check output.
func generatedFinding(problem generated.Problem) Finding {
	return Finding{
		Path:     problem.DisplayPath(),
		Rule:     "generated",
		Severity: Severity(problem.Severity),
		Message:  problem.Message,
	}
}

// highLevelFindings applies the guard to every high-level doc this change
// touches. It runs in fast mode too, because a pre-commit hook is where a
// session-style edit lands. A doc whose guard is off, and a change that only
// adds glossary terms, produce no finding.
func highLevelFindings(store *change.Store, opts Options) []Finding {
	if len(opts.Config.Docs.HighLevel) == 0 || len(opts.Changed) == 0 {
		return nil
	}
	allowed := amendedDocs(store)
	repo := gitx.New(opts.ProjectDir)
	if !repo.IsRepo() {
		return nil
	}
	var findings []Finding
	for _, name := range opts.Config.Docs.HighLevelNames() {
		cfg := opts.Config.Docs.HighLevel[name]
		if cfg.Path == "" {
			continue
		}
		rel := path.Clean(filepath.ToSlash(cfg.Path))
		if !opts.Changed[rel] {
			continue
		}
		before, err := repo.ShowHead(rel)
		if err != nil {
			findings = append(findings, highLevelError(rel, err))
			continue
		}
		abs := filepath.Join(opts.ProjectDir, filepath.FromSlash(rel))
		violation, blocked, err := docs.GuardOnDisk(name, cfg, before, abs, allowed[name])
		if err != nil {
			findings = append(findings, highLevelError(rel, err))
			continue
		}
		if blocked {
			findings = append(findings, Finding{
				Path:     rel,
				Rule:     "high-level",
				Severity: Error,
				Message:  violation.Message(),
			})
		}
	}
	return findings
}

// amendedDocs returns the high-level doc names that an active change with
// acceptable acceptance fields amends. The unlock rule lives on change.Meta so
// check and the final gate read the same one.
func amendedDocs(store *change.Store) map[string]bool {
	allowed := map[string]bool{}
	if store == nil {
		return allowed
	}
	changes, err := store.List()
	if err != nil {
		return allowed
	}
	for _, c := range changes {
		proposal, err := c.LoadProposal()
		if err != nil {
			continue
		}
		for _, name := range proposal.Meta.AmendedDocs() {
			allowed[name] = true
		}
	}
	return allowed
}

// highLevelError reports a guard that could not read one side of the
// comparison, so a broken read never silently passes. The path is the
// project-relative one; the printer adds it in front of the message.
func highLevelError(rel string, err error) Finding {
	return Finding{
		Path:     rel,
		Rule:     "high-level",
		Severity: Error,
		Message:  err.Error(),
	}
}

// docFinding carries a docs finding into the check output.
func docFinding(finding docs.Finding) Finding {
	return Finding{
		Path:     finding.Path,
		Rule:     finding.Rule,
		Severity: Severity(finding.Severity),
		Message:  finding.Message,
		Fix:      finding.Fix,
	}
}

// Change validates one change and returns every finding, most severe first by
// file order. It does not stop at the first problem.
func Change(c *change.Change, cfg config.Config, deps change.Dependencies, lenses lens.Set) []Finding {
	proposal, err := c.LoadProposal()
	if err != nil {
		return []Finding{{
			Path:     c.ProposalPath(),
			Rule:     "proposal",
			Severity: Error,
			Message:  err.Error(),
		}}
	}
	findings := proposalFindings(c, proposal, cfg)
	findings = append(findings, proposalLensFindings(c, proposal, lenses)...)
	findings = append(findings, ticketFindings(c, proposal.Meta, cfg)...)
	findings = append(findings, designFindings(c, proposal.Meta.Status, lenses)...)
	findings = append(findings, dependencyFindings(c, proposal.Meta, deps)...)
	findings = append(findings, replacesFindings(c, proposal.Meta, deps)...)
	return findings
}

// proposalLensFindings requires a filled section for each proposal-stage lens
// while the change is still proposed. A lens added after acceptance must not
// fail a change that has moved past the proposal.
func proposalLensFindings(c *change.Change, proposal *change.Proposal, lenses lens.Set) []Finding {
	if proposal.Meta.Status != change.StatusProposed {
		return nil
	}
	return lensSectionFindings(c.ProposalPath(), lenses.Unfilled(lens.StageProposal, proposal.Body))
}

// lensSectionFindings reports a gap with today's two messages. The rule that a
// section is missing or comment-only lives on lens.Set.Unfilled.
func lensSectionFindings(path string, gaps []lens.Gap) []Finding {
	var findings []Finding
	for _, gap := range gaps {
		if gap.Missing {
			findings = append(findings, Finding{
				Path:     path,
				Rule:     "lens",
				Severity: Error,
				Message:  fmt.Sprintf(`missing "## %s" section for lens %q`, gap.Lens.Title, gap.Lens.Name),
			})
			continue
		}
		findings = append(findings, Finding{
			Path:     path,
			Rule:     "lens",
			Severity: Error,
			Message: fmt.Sprintf(
				`"## %s" section for lens %q has no prose outside its guidance comment`,
				gap.Lens.Title,
				gap.Lens.Name,
			),
		})
	}
	return findings
}

// ticketFindings warns when a linked ticket names a system that cannot answer a
// fetch. A malformed reference is an error from TicketProblems, so it is
// skipped here. A missing table or an empty fetch leaves the link valid but
// unfetchable, which a skill finds out when it runs `ticket`. One warning per
// system is enough, however many tickets it holds.
func ticketFindings(c *change.Change, meta change.Meta, cfg config.Config) []Finding {
	var findings []Finding
	warned := make(map[string]bool, len(meta.Tickets))
	for _, entry := range meta.Tickets {
		ref, err := change.ParseTicketRef(entry)
		if err != nil || warned[ref.System] {
			continue
		}
		warned[ref.System] = true
		system, ok := cfg.Tickets[ref.System]
		switch {
		case !ok:
			findings = append(findings, Finding{
				Path:     c.ProposalPath(),
				Rule:     "tickets",
				Severity: Warn,
				Message: fmt.Sprintf(
					"ticket system %q is not configured; add [tickets.%s] with a fetch command",
					ref.System,
					ref.System,
				),
			})
		case len(system.Fetch) == 0:
			findings = append(findings, Finding{
				Path:     c.ProposalPath(),
				Rule:     "tickets",
				Severity: Warn,
				Message: fmt.Sprintf(
					"ticket system %q has no fetch command; set fetch in [tickets.%s]",
					ref.System,
					ref.System,
				),
			})
		}
	}
	return findings
}

// dependencyFindings turns broken depends_on entries into findings. Waiting on
// an open dependency is not a finding.
func dependencyFindings(c *change.Change, meta change.Meta, deps change.Dependencies) []Finding {
	problems, err := deps.Problems(c.Slug, meta)
	if err != nil {
		return []Finding{{
			Path:     c.ProposalPath(),
			Rule:     "depends",
			Severity: Error,
			Message:  err.Error(),
		}}
	}
	findings := make([]Finding, 0, len(problems))
	for _, problem := range problems {
		findings = append(findings, Finding{
			Path:     c.ProposalPath(),
			Rule:     "depends",
			Severity: Error,
			Message:  problem,
		})
	}
	return findings
}

// replacesFindings turns broken replaces entries into findings. Each entry
// names a closed change, so its ADR must already be in the decisions folder.
func replacesFindings(c *change.Change, meta change.Meta, deps change.Dependencies) []Finding {
	problems, err := deps.ReplacesProblems(c.Slug, meta)
	if err != nil {
		return []Finding{{
			Path:     c.ProposalPath(),
			Rule:     "replaces",
			Severity: Error,
			Message:  err.Error(),
		}}
	}
	findings := make([]Finding, 0, len(problems))
	for _, problem := range problems {
		findings = append(findings, Finding{
			Path:     c.ProposalPath(),
			Rule:     "replaces",
			Severity: Error,
			Message:  problem,
		})
	}
	return findings
}

// proposalFindings checks front matter and required sections.
func proposalFindings(c *change.Change, proposal *change.Proposal, cfg config.Config) []Finding {
	path := c.ProposalPath()
	var findings []Finding
	add := func(rule, message string) {
		findings = append(findings, Finding{Path: path, Rule: rule, Severity: Error, Message: message})
	}
	addWarn := func(rule, message string) {
		findings = append(findings, Finding{Path: path, Rule: rule, Severity: Warn, Message: message})
	}

	if proposal.Meta.Slug != c.Slug {
		add("proposal", fmt.Sprintf("front matter slug %q does not match the folder %q", proposal.Meta.Slug, c.Slug))
	}
	if !proposal.Meta.Status.Valid() {
		add("status", fmt.Sprintf(
			"status %q is not one of %s",
			proposal.Meta.Status,
			statusList(),
		))
	}
	if !docs.ValidDate(proposal.Meta.Created) {
		add("proposal", fmt.Sprintf("created %q is not a %s date", proposal.Meta.Created, docs.DateLayout))
	}
	if finding, ok := levelFinding(
		path,
		"complexity",
		proposal.Meta.Complexity,
		proposalKeyLine(path, "complexity:"),
	); ok {
		findings = append(findings, finding)
	}
	if finding, ok := levelFinding(path, "risk", proposal.Meta.Risk, proposalKeyLine(path, "risk:")); ok {
		findings = append(findings, finding)
	}
	for _, section := range docshape.ProposalSections() {
		found := false
		for _, heading := range docshape.Headings(section) {
			if markdown.HasSection(proposal.Body, heading) {
				found = true
				break
			}
		}
		if !found {
			add("proposal", fmt.Sprintf(`missing "## %s" section`, section))
		}
	}
	for _, section := range proposal.UnfilledSections() {
		add("unfilled", fmt.Sprintf(`"## %s" holds only its guidance comment`, section))
	}
	if problem := docs.AreaProblem(proposal.Meta.Area, cfg.Docs.AreaNames()); problem != "" {
		add("area", problem)
	}
	for _, name := range proposal.Meta.Amends {
		doc, ok := cfg.Docs.HighLevel[name]
		if !ok || doc.Path == "" {
			add("amends", fmt.Sprintf("amends %q names no configured high-level doc", name))
		}
	}
	if cfg.Flow.RequireAccept && proposal.Meta.Status.NeedsAcceptance() {
		for _, problem := range proposal.Meta.AcceptanceProblems() {
			add("acceptance", problem)
		}
	}
	for _, problem := range proposal.Meta.TicketProblems() {
		add("tickets", problem)
	}
	if summary := strings.TrimSpace(proposal.Meta.Summary); summary != "" {
		if problem := docs.SummaryProblem(summary, cfg.Docs.Lint.SummaryMax); problem != "" {
			add("summary", problem)
		} else if problem := docs.SummaryShortProblem(summary, cfg.Docs.Lint.SummaryMin); problem != "" {
			addWarn("summary-short", problem)
		}
	}
	if breaking := strings.TrimSpace(proposal.Meta.Breaking); breaking != "" {
		if problem := docs.SummaryProblem(breaking, cfg.Docs.Lint.SummaryMax); problem != "" {
			add("breaking", problem)
		}
	}
	return findings
}

// designFindings checks the design file when it exists, and requires it once a
// change reaches designed.
func designFindings(c *change.Change, status change.Status, lenses lens.Set) []Finding {
	path := c.DesignPath()
	design, err := c.LoadDesign()
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			if status.RequiresDesign() {
				return []Finding{{
					Path:     path,
					Rule:     "design",
					Severity: Error,
					Message:  fmt.Sprintf("%s is missing; run `good-vibes design %s`", change.DesignFile, c.Slug),
				}}
			}
			return nil
		}
		return []Finding{{Path: path, Rule: "design", Severity: Error, Message: err.Error()}}
	}

	var findings []Finding
	add := func(rule, message string) {
		findings = append(findings, Finding{Path: path, Rule: rule, Severity: Error, Message: message})
	}
	for _, section := range docshape.DesignSections() {
		if !markdown.HasSection(design.Body, section) {
			add("design", fmt.Sprintf(`missing "## %s" section`, section))
		}
	}
	for _, section := range design.UnfilledSections() {
		add("unfilled", fmt.Sprintf(`"## %s" holds only its guidance comment`, section))
	}
	if status == change.StatusAccepted || status == change.StatusDesigned {
		findings = append(findings, lensSectionFindings(path, lenses.Unfilled(lens.StageDesign, design.Body))...)
	}
	todo, err := design.Todo()
	if err != nil {
		add("todo", err.Error())
		return findings
	}
	if todo.StarterTodo() {
		add("unfilled", "TODO still holds the starter phase")
	}
	for _, line := range todo.DesignRatingLines {
		add("todo", fmt.Sprintf("line %d: design-level ratings are not allowed; rate each phase instead", line))
	}
	for _, phase := range todo.Phases {
		if finding, ok := levelFinding(path, "complexity", phase.Complexity, phase.ComplexityLine); ok {
			findings = append(findings, finding)
		}
		if finding, ok := levelFinding(path, "risk", phase.Risk, phase.RiskLine); ok {
			findings = append(findings, finding)
		}
	}
	for _, problem := range todo.Validate() {
		add("todo", problem)
	}
	reviews := design.Reviews()
	for _, problem := range reviews.Validate() {
		add("reviews", problem)
	}
	todoDone, todoTotal := todo.Counts()
	reviewsDone, reviewsTotal := reviews.Counts()
	if status == change.StatusDone {
		if todoDone < todoTotal {
			add("todo", fmt.Sprintf("status is %s with %d of %d tasks done", status, todoDone, todoTotal))
		}
		if reviewsDone < reviewsTotal {
			add("reviews", fmt.Sprintf("status is %s with %d of %d reviews passed", status, reviewsDone, reviewsTotal))
		}
	} else if todoTotal > 0 && todoDone == todoTotal && reviewsDone < reviewsTotal {
		findings = append(findings, Finding{
			Path:     path,
			Rule:     "reviews",
			Severity: Warn,
			Message:  fmt.Sprintf("%d of %d reviews still open", reviewsTotal-reviewsDone, reviewsTotal),
		})
	}
	return findings
}

// levelFinding reports an unknown complexity or risk rating. The line points at
// the rating line when the parser recorded one.
func levelFinding(path, axis string, level change.Level, line int) (Finding, bool) {
	if _, ok := change.ParseLevel(string(level)); ok {
		return Finding{}, false
	}
	message := fmt.Sprintf("%s %q is not low, medium, or high", axis, level)
	if line > 0 {
		message = fmt.Sprintf("line %d: %s", line, message)
	}
	return Finding{Path: path, Rule: axis, Severity: Error, Message: message}, true
}

// proposalKeyLine finds the front matter line of a key for an error message.
func proposalKeyLine(path, key string) int {
	content, err := os.ReadFile(path) //nolint:gosec // path is the change's proposal file
	if err != nil {
		return 0
	}
	header, _, ok := frontmatter.Split(content)
	if !ok {
		return 0
	}
	for i, line := range strings.Split(string(header), "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), key) {
			return i + 2 // header line zero follows the opening delimiter line
		}
	}
	return 0
}

// statusList lists the valid statuses for error messages.
func statusList() string {
	statuses := change.AllStatuses()
	names := make([]string, 0, len(statuses))
	for _, status := range statuses {
		names = append(names, string(status))
	}
	return strings.Join(names, ", ")
}
