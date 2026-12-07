package orchestrate_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/gitx"
	"github.com/kalverra/good-vibes/internal/harness"
	"github.com/kalverra/good-vibes/internal/herdr"
	"github.com/kalverra/good-vibes/internal/markdown"
	"github.com/kalverra/good-vibes/internal/orchestrate"
	"github.com/kalverra/good-vibes/internal/templates"
	"github.com/kalverra/good-vibes/internal/testkit"
)

const runSlug = "rate-limit-api"

// blockSection starts the explicit blocker guidance callHarness appends to
// every turn prompt. Tests compare the saved template without it.
const blockSection = "\n\n## If you need a person\n"

// promptTemplate returns the prompt before the appended blocker guidance.
func promptTemplate(prompt string) string {
	before, _, _ := strings.Cut(prompt, blockSection)
	return before
}

// promptEndsWithBlockSection reports whether the prompt ends with the blocker
// guidance.
func promptEndsWithBlockSection(prompt string) bool {
	return strings.HasSuffix(
		strings.TrimSpace(prompt),
		"Then end your turn. Do not guess or start other work. Remedy is optional.",
	)
}

// glossaryRunLine is a glossary definition the guard compares against.
const glossaryRunLine = "One orchestrated execution of a change's TODO in its own worktree.\n"

const runDesign = `# Design: Rate limit the API

## Context

Traffic is uneven.

## Approach

Count per key.

## Verification

Integration test with Redis.

## Risks

Limits can be too tight.

## TODO

### Phase 1: Storage

- [ ] First task
- [ ] Docs: none (test)

### Phase 2: API

- [ ] Second task
- [ ] Docs: none (test)
`

const runOnePhaseDesign = `# Design: Rate limit the API

## Context

Traffic is uneven.

## Approach

Count per key.

## Verification

Integration test with Redis.

## Risks

Limits can be too tight.

## TODO

### Phase 1: Storage

- [ ] First task
`

const runTwoTaskPhaseDesign = `# Design: Rate limit the API

## Context

Traffic is uneven.

## Approach

Count per key.

## Verification

Integration test with Redis.

## Risks

Limits can be too tight.

## TODO

### Phase 1: Storage

- [ ] First task
- [ ] Docs: none (test)
- [ ] Second task
`

const runTwoPhaseWorkingSetDesign = `# Design: Rate limit the API

## Context

Traffic is uneven.

## Approach

Count per key.

## Verification

Integration test with Redis.

## Risks

Limits can be too tight.

## TODO

### Phase 1: Storage

- [ ] First task

### Phase 2: API

- [ ] Second task
- [ ] Third task
`

// fakeHarness answers worker and reviewer turns without a model.
type fakeHarness struct {
	mu                sync.Mutex
	workerCalls       int
	reviewerCalls     int
	workerRequests    []harness.Request
	reviewerRequests  []harness.Request
	blockWorkerCall   int
	blockReviewerCall int
	blockBeforePrompt bool
	// block overrides the call-number checks when set, so a test can block a
	// role or phase and can block more than one parallel turn.
	block func(req harness.Request) bool
	// onBlock runs before a blocked result returns. Tests use it to write an
	// explicit request at the path callHarness put in the prompt.
	onBlock func(req harness.Request) error
	// agent overrides the reported Herdr agent name.
	agent             string
	workerExit        int
	workerOutput      string
	skipWorkWrite     bool
	skipNoteWrite     bool
	skipFirstNote     bool
	skipPhaseFixNote  bool
	skipCloseoutWrite bool
	noteSkipped       map[int]bool
	usage             *harness.Usage
	reviewerUsage     *harness.Usage
	onWorker          func(f *fakeHarness, req harness.Request) error
	onReviewer        func(f *fakeHarness, path string) error
	onRequest         func(req harness.Request) error
}

func (f *fakeHarness) Name() string { return "fake" }

// Narrator turns the fake's "usage" line into one spend delta.
func (f *fakeHarness) Narrator(string) harness.LineNarrator {
	if f.usage == nil && f.reviewerUsage == nil {
		return nil
	}
	return func(line []byte) ([]harness.Note, bool) {
		switch string(line) {
		case "usage":
			if f.usage == nil {
				return nil, false
			}
			return []harness.Note{{Usage: f.usage}}, true
		case "reviewer-usage":
			if f.reviewerUsage == nil {
				return nil, false
			}
			return []harness.Note{{Usage: f.reviewerUsage}}, true
		}
		return nil, false
	}
}

func (f *fakeHarness) Run(_ context.Context, req harness.Request) (harness.Result, error) {
	review := req.Role != "worker"
	f.mu.Lock()
	var count int
	blocked := false
	if review {
		f.reviewerCalls++
		count = f.reviewerCalls
		f.reviewerRequests = append(f.reviewerRequests, req)
		blocked = f.blockReviewerCall == count
	} else {
		f.workerCalls++
		count = f.workerCalls
		f.workerRequests = append(f.workerRequests, req)
		blocked = f.blockWorkerCall == count
	}
	f.mu.Unlock()
	if f.block != nil {
		blocked = f.block(req)
	}
	if f.onRequest != nil {
		if err := f.onRequest(req); err != nil {
			return harness.Result{}, err
		}
	}
	// Stream the turn's usage before it can fail or block, the way a harness
	// reports tokens as it goes.
	if !review && f.usage != nil && req.Stdout != nil {
		_, _ = fmt.Fprintln(req.Stdout, "usage")
	}
	if blocked {
		if f.onBlock != nil {
			if err := f.onBlock(req); err != nil {
				return harness.Result{}, err
			}
		}
		agent := fmt.Sprintf("%s-%s-phase%d", runSlug, req.Role, req.Step.Phase)
		if f.agent != "" {
			agent = f.agent
		}
		return harness.Result{
			Blocked:  true,
			Prompted: !f.blockBeforePrompt,
			Agent:    agent,
		}, nil
	}

	if review {
		path := req.Step.Output
		if path == "" {
			return harness.Result{}, errors.New("review step has no verdict path")
		}
		if f.reviewerUsage != nil && req.Stdout != nil {
			_, _ = fmt.Fprintln(req.Stdout, "reviewer-usage")
		}
		if f.onReviewer != nil {
			if err := f.onReviewer(f, path); err != nil {
				return harness.Result{}, err
			}
		}
		if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
			if err := approveReview(path); err != nil {
				return harness.Result{}, err
			}
		}
		return harness.Result{Session: "review-session"}, nil
	}

	if f.onWorker != nil {
		if err := f.onWorker(f, req); err != nil {
			return harness.Result{}, err
		}
	}
	if req.Step.Kind == orchestrate.StepCloseout {
		if f.skipCloseoutWrite {
			return harness.Result{Session: "worker-session"}, nil
		}
		if err := writeCloseout(req.Dir); err != nil {
			return harness.Result{}, err
		}
		return harness.Result{Session: "worker-session"}, nil
	}
	if !f.skipWorkWrite {
		if err := fsx.WriteFile(
			filepath.Join(req.Dir, "work.txt"),
			[]byte(fmt.Sprintf("worker round %d\n", count)),
		); err != nil {
			return harness.Result{}, err
		}
	}
	if f.workerExit != 0 {
		if req.Stdout != nil {
			_, _ = fmt.Fprintln(req.Stdout, f.workerOutput)
		}
		return harness.Result{ExitCode: f.workerExit}, nil
	}
	if err := f.writeNote(req); err != nil {
		return harness.Result{}, err
	}
	return harness.Result{Session: "worker-session"}, nil
}

// writeNote writes the note a task or phase-fix turn owes the binary, unless a
// test asks for a missing one.
func (f *fakeHarness) writeNote(req harness.Request) error {
	var rel string
	switch req.Step.Kind {
	case orchestrate.StepTask:
		if req.Step.Task == 0 {
			return nil
		}
		rel = filepath.Join("changes", runSlug, change.HandoffsDir, change.NotesDir,
			change.TaskNoteName(req.Step.Task))
	case orchestrate.StepPhaseFix:
		if req.Step.Phase == 0 {
			return nil
		}
		rel = filepath.Join("changes", runSlug, change.HandoffsDir, change.NotesDir,
			change.PhaseFixNoteName(req.Step.Phase))
	default:
		return nil
	}

	f.mu.Lock()
	skip := f.skipNoteWrite ||
		(f.skipPhaseFixNote && req.Step.Kind == orchestrate.StepPhaseFix)
	if !skip && f.skipFirstNote && req.Step.Kind == orchestrate.StepTask {
		if f.noteSkipped == nil {
			f.noteSkipped = make(map[int]bool)
		}
		if !f.noteSkipped[req.Step.Task] {
			f.noteSkipped[req.Step.Task] = true
			skip = true
		}
	}
	f.mu.Unlock()
	if skip {
		return nil
	}

	label := fmt.Sprintf("Task %d", req.Step.Task)
	if req.Step.Kind == orchestrate.StepPhaseFix {
		label = fmt.Sprintf("Phase %d fix", req.Step.Phase)
	}
	body := fmt.Sprintf(
		"# %s\n\n## Done\n\n- Work landed for %s.\n\n## Deviations\n\nNone.\n\n"+
			"## Open issues\n\nNone.\n\n## Next-phase notes\n\nBuild on the work.\n",
		label,
		label,
	)
	return fsx.WriteFile(filepath.Join(req.Dir, rel), []byte(body))
}

// writeCloseout writes a close-out that satisfies the guide without a draft
// marker.
func writeCloseout(dir string) error {
	body := "# Close-out\n\n" +
		"## Overview\n\n```mermaid\nflowchart LR\n  A --> B\n```\n\n" +
		"## Consequences\n\nPer-key limits are easy to tune.\n\n" +
		"## Alternatives considered\n\nNone.\n\n" +
		"## Implementation notes\n\nNone.\n\n" +
		"## Follow-ups\n\nNone.\n"
	return fsx.WriteFile(
		filepath.Join(dir, "changes", runSlug, change.CloseoutFile),
		[]byte(body),
	)
}

// syncBuffer is a goroutine-safe output buffer for runs whose lanes write at
// the same time.
type syncBuffer struct {
	mu  sync.Mutex
	buf strings.Builder
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// fakeDisplay records display events.
type fakeDisplay struct {
	progress []herdr.Event
	stopped  []string
	done     []herdr.Event
}

func (f *fakeDisplay) Progress(event herdr.Event) {
	f.progress = append(f.progress, event)
}

func (f *fakeDisplay) Stopped(_ herdr.Event, reason string) {
	f.stopped = append(f.stopped, reason)
}

func (f *fakeDisplay) Done(event herdr.Event) {
	f.done = append(f.done, event)
}

// workerCount returns the number of worker turns so far.
func (f *fakeHarness) workerCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.workerCalls
}

// reviewerCount returns the number of reviewer turns so far.
func (f *fakeHarness) reviewerCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.reviewerCalls
}

// countFinalReviews returns the number of final review turns so far.
func countFinalReviews(f *fakeHarness) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	final := 0
	for _, req := range f.reviewerRequests {
		if req.Step.Kind == orchestrate.StepFinalReview {
			final++
		}
	}
	return final
}

// approveReview writes an approving verdict.
func approveReview(path string) error {
	return writeVerdict(path, "approve", "")
}

// writeVerdict writes a verdict file with optional issue bullets.
func writeVerdict(path, verdict, findings string) error {
	var b strings.Builder
	fmt.Fprintf(&b, "---\nverdict: %s\nreviewer: fake\n---\n# Review\n\n", verdict)
	b.WriteString("## Intent\n\nReviewing the change.\n\n")
	b.WriteString("## Good\n\n- Keeps the seam.\n")
	if strings.TrimSpace(findings) != "" {
		b.WriteString("\n## Bad\n\n")
		b.WriteString(strings.TrimSpace(findings))
		b.WriteString("\n")
	}
	return fsx.WriteFile(path, []byte(b.String()))
}

// writeVerdictWithDocs writes a verdict file with a Docs checked section.
func writeVerdictWithDocs(path, verdict string, docs ...string) error {
	var b strings.Builder
	fmt.Fprintf(&b, "---\nverdict: %s\nreviewer: fake\n---\n# Review\n\n", verdict)
	b.WriteString("## Intent\n\nReviewing the change.\n\n")
	b.WriteString("## Good\n\n- Keeps the seam.\n")
	if len(docs) > 0 {
		b.WriteString("\n## Docs checked\n\n")
		for _, doc := range docs {
			b.WriteString("- " + doc + "\n")
		}
	}
	return fsx.WriteFile(path, []byte(b.String()))
}

// newRunProject creates a git project with a designed change.
func newRunProject(t *testing.T) (string, config.Config) {
	t.Helper()
	return newRunProjectWithDesign(t, runDesign)
}

// gateConfig builds a gate whose checks run the given commands. The names stay
// stable so tests can look for them in logs and feedback.
func gateConfig(commands ...string) config.VerifyConfig {
	cfg := config.VerifyConfig{MaxFails: 5, Parallel: true}
	for i, command := range commands {
		cfg.Checks = append(cfg.Checks, config.CheckConfig{
			Name: fmt.Sprintf("check-%d", i+1),
			Run:  command,
		})
	}
	return cfg
}

// projectFixCheck points a project gv-fix check at this test binary, which
// regenerates the real docs index in the run worktree.
func projectFixCheck(t *testing.T) config.CheckConfig {
	t.Helper()
	exe, err := os.Executable()
	require.NoError(t, err)
	return config.CheckConfig{
		Name: "gv-fix",
		Run:  fmt.Sprintf("%s=1 '%s'", fixHelperEnv, strings.ReplaceAll(exe, "'", `'\''`)),
		Fix:  true,
	}
}

// newRunProjectWithDesign creates a git project with the given design.
func newRunProjectWithDesign(t *testing.T, design string) (string, config.Config) {
	t.Helper()
	testkit.WholeRun(t)
	dir := t.TempDir()
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, "changes", runSlug, "proposal.md"), []byte(`---
slug: rate-limit-api
status: designed
created: "2026-10-28"
---
# Rate limit the API

## Context

Clients hammer the API. One client starves the rest.

## Goals and non-goals

Add per-key limits and ensure fair sharing.

## Decision

Add per-key limits.
`)))
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, "changes", runSlug, "design.md"), []byte(design)))
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, ".gitignore"), []byte(".good-vibes/\n")))
	gitRun(t, dir, "init", "-q")
	gitRun(t, dir, "add", "-A")
	gitRun(t, dir, "commit", "-q", "-m", "base")

	loaded, err := config.Load(config.Options{
		Dir:            dir,
		UserConfigPath: filepath.Join(dir, "absent.toml"),
		Environ:        []string{},
	})
	require.NoError(t, err)
	cfg := loaded.Config
	cfg.DefaultHarness = "fake"
	cfg.Implement.Runner = config.RunnerHeadless
	cfg.Implement.CallTimeout = "10s"
	// Most loop tests start runs without project checks. The gate tests turn
	// require_checks back on.
	cfg.Implement.RequireChecks = false
	// Most loop tests exercise the task loop. Close-out tests turn the close-out
	// turn back on.
	cfg.Implement.Closeout.Enabled = false
	// Most loop tests exercise task cadence; phase cadence tests set it
	// explicitly.
	cfg.Implement.ReviewCadence = "task"
	// Loop tests use fake checks and do not run the installed binary the
	// built-in fix step would call. A test for gv-fix turns this back on.
	cfg.Implement.Verify.AutoFix = false
	cfg.Implement.Final.Verify.AutoFix = false
	// Most loop tests exercise the code review and fake its verdicts. Docs-pass
	// tests turn this back on.
	cfg.Implement.Final.DocsPass = false
	return dir, cfg
}

// finalReviewerDocsCustom keeps the code reviewer on the doc re-ask path. The
// embedded default leaves doc verdicts to the docs pass, so a test that covers
// a reviewer's own doc verdicts installs this template instead.
const finalReviewerDocsCustom = `# Final review: {{printf "%q" .Slug}}

You are final reviewer {{.Number}} ({{.Reviewer}}) for the change {{printf "%q" .Slug}}.

## Verdict

Write the verdict file: {{.VerdictPath}}

Use verdict: approve only when the change is ready. Use verdict: changes when it is not, and add a ## Bad section.
Rank findings: Correctness, Architecture/Design, Tests, Docs.

## Docs to check

{{if .ImpactDocs}}{{.ImpactDocList}}{{else}}No doc covers the changed code.{{end}}

Give each listed doc one line under ## Docs checked, still true: <why> or stale: <what is wrong and the fix>.
{{if .DocsMap}}
## Docs

{{.DocsMap}}{{end}}

## Diff since the run base

{{.Diff.Files}} files changed. Read {{.Diff.SourcePath}}.

## Before you stop

Write {{.VerdictPath}}, then stop your turn. Do not call read_file to inspect the written file.
`

// useFinalReviewerDocs switches a run to a custom final reviewer template that
// still asks for doc verdicts.
func useFinalReviewerDocs(t *testing.T, dir string, cfg *config.Config) {
	t.Helper()
	const name = "final-reviewer-docs.md"
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, name), []byte(finalReviewerDocsCustom)))
	cfg.Implement.Prompts.FinalReviewer = name
}

// startRun starts a default run against a fake harness.
func startRun(
	t *testing.T,
	dir string,
	cfg config.Config,
	fake *fakeHarness,
	resume bool,
	displays ...herdr.Display,
) (*orchestrate.Run, string, error) {
	t.Helper()
	return startRunProfile(t, dir, cfg, fake, "careful", resume, displays...)
}

// startRunProfile starts a run with a profile label against a fake harness.
func startRunProfile(
	t *testing.T,
	dir string,
	cfg config.Config,
	fake *fakeHarness,
	profile string,
	resume bool,
	displays ...herdr.Display,
) (*orchestrate.Run, string, error) {
	t.Helper()
	var display herdr.Display
	if len(displays) > 0 {
		display = displays[0]
	}
	out := &syncBuffer{}
	var plan *orchestrate.ResumePlan
	if resume {
		plan = loadResumePlan(t, dir, cfg, "")
	}
	run, err := orchestrate.Start(context.Background(), orchestrate.Options{
		ProjectDir: dir,
		Config:     cfg,
		Slug:       runSlug,
		Mode:       profile,
		Plan:       plan,
		Harness: func(string, harness.Options) (harness.Adapter, error) {
			return fake, nil
		},
		Now:     func() time.Time { return fixedNow },
		Display: display,
		Stdout:  out,
		Stderr:  out,
	})
	return run, out.String(), err
}

// loadResumePlan computes the plan for the newest run, or a named one.
func loadResumePlan(
	t *testing.T,
	dir string,
	cfg config.Config,
	runID string,
) *orchestrate.ResumePlan {
	t.Helper()
	resume, err := orchestrate.LoadResume(dir, cfg, runSlug, runID, 0, 0)
	require.NoError(t, err)
	return &resume.Plan
}

// resumeRun resumes one named run against a fake harness.
func resumeRun(
	t *testing.T,
	dir string,
	cfg config.Config,
	fake *fakeHarness,
	runID string,
) (*orchestrate.Run, string, error) {
	t.Helper()
	var out strings.Builder
	run, err := orchestrate.Start(context.Background(), orchestrate.Options{
		ProjectDir: dir,
		Config:     cfg,
		Slug:       runSlug,
		Mode:       "careful",
		Plan:       loadResumePlan(t, dir, cfg, runID),
		Harness: func(string, harness.Options) (harness.Adapter, error) {
			return fake, nil
		},
		Now:    func() time.Time { return fixedNow },
		Stdout: &out,
		Stderr: &out,
	})
	return run, out.String(), err
}

// resumeRunWithObserver resumes the newest run with an event observer.
func resumeRunWithObserver(
	t *testing.T,
	dir string,
	cfg config.Config,
	fake *fakeHarness,
	observer orchestrate.Observer,
) (*orchestrate.Run, string, error) {
	t.Helper()
	out := &syncBuffer{}
	run, err := orchestrate.Start(context.Background(), orchestrate.Options{
		ProjectDir: dir,
		Config:     cfg,
		Slug:       runSlug,
		Mode:       "careful",
		Plan:       loadResumePlan(t, dir, cfg, ""),
		Harness: func(string, harness.Options) (harness.Adapter, error) {
			return fake, nil
		},
		Observer: observer,
		Now:      func() time.Time { return fixedNow },
		Stdout:   out,
		Stderr:   out,
	})
	return run, out.String(), err
}

// startRunWithFinal starts or resumes a run with an edited final lineup.
func startRunWithFinal(
	t *testing.T,
	dir string,
	cfg config.Config,
	fake *fakeHarness,
	final *orchestrate.FinalLineup,
	resume bool,
) (*orchestrate.Run, string, error) {
	t.Helper()
	var out strings.Builder
	var plan *orchestrate.ResumePlan
	if resume {
		plan = loadResumePlan(t, dir, cfg, "")
		if final != nil {
			edited := final.Clone()
			plan.Final = &edited
		}
	}
	run, err := orchestrate.Start(context.Background(), orchestrate.Options{
		ProjectDir: dir,
		Config:     cfg,
		Slug:       runSlug,
		Mode:       "careful",
		Plan:       plan,
		Final:      finalIfNew(resume, final),
		Harness: func(string, harness.Options) (harness.Adapter, error) {
			return fake, nil
		},
		Now:    func() time.Time { return fixedNow },
		Stdout: &out,
		Stderr: &out,
	})
	return run, out.String(), err
}

// finalIfNew passes a final lineup only for a new run.
func finalIfNew(resume bool, final *orchestrate.FinalLineup) *orchestrate.FinalLineup {
	if resume {
		return nil
	}
	return final
}

// startRunPicking starts or resumes a run with a fake role picker.
func startRunPicking(
	t *testing.T,
	dir string,
	cfg config.Config,
	fake *fakeHarness,
	pick orchestrate.RolePicker,
	resume bool,
) (*orchestrate.Run, string, error) {
	t.Helper()
	var out strings.Builder
	var plan *orchestrate.ResumePlan
	if resume {
		plan = loadResumePlan(t, dir, cfg, "")
	}
	run, err := orchestrate.Start(context.Background(), orchestrate.Options{
		ProjectDir:  dir,
		Config:      cfg,
		Slug:        runSlug,
		Mode:        "careful",
		Plan:        plan,
		SelectRoles: pick,
		Harness: func(string, harness.Options) (harness.Adapter, error) {
			return fake, nil
		},
		Now:    func() time.Time { return fixedNow },
		Stdout: &out,
		Stderr: &out,
	})
	return run, out.String(), err
}

// runWorktree is the worktree path for the default slug.
func runWorktree(t *testing.T, dir string) string {
	t.Helper()
	return filepath.Join(dir, ".good-vibes", "worktrees", runSlug)
}

// readDesign reads a design file.
func readDesign(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path) //nolint:gosec // test temp dir
	require.NoError(t, err)
	return string(content)
}

func TestRunStartStopsOnUnmetDependency(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, "changes", "dep", "proposal.md"), []byte(`---
slug: dep
status: designed
created: "2026-10-28"
---
# Dep

## Context

Waiting on this change.
`)))
	path := filepath.Join(dir, "changes", runSlug, "proposal.md")
	data, err := os.ReadFile(path) //nolint:gosec // test temp dir
	require.NoError(t, err)
	text := strings.Replace(
		string(data),
		"created: \"2026-10-28\"",
		"created: \"2026-10-28\"\ndepends_on: [dep]",
		1,
	)
	require.NotEqual(t, string(data), text, "proposal has a created line")
	require.NoError(t, fsx.WriteFile(path, []byte(text)))
	gitRun(t, dir, "add", "-A")
	gitRun(t, dir, "commit", "-q", "-m", "add dependency")
	before := gitOutput(t, dir, "worktree", "list")
	fake := &fakeHarness{}

	_, _, err = startRun(t, dir, cfg, fake, false)

	require.Error(t, err)
	assert.Contains(t, err.Error(), `change "rate-limit-api" depends on unfinished changes:`)
	assert.Contains(t, err.Error(), "dep (designed)")
	assert.Equal(t, before, gitOutput(t, dir, "worktree", "list"), "the gate creates no worktree")
	assert.Equal(t, 0, fake.workerCount())
}

func TestRunApprovesEveryTask(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	// Phase-scoped reviewers still check every handoff; task-scoped reviewers in
	// task-scoped reviewers skip that check.
	cfg.Implement.ReviewerSession = "phase"
	fake := &fakeHarness{}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	require.Len(t, run.Checkpoints, 4)
	assert.Equal(t, "task-1", run.Checkpoints[0].Name)
	assert.Equal(t, "task-4", run.Checkpoints[3].Name)

	worktree := runWorktree(t, dir)
	workDesign := readDesign(t, filepath.Join(worktree, "changes", runSlug, "design.md"))
	assert.NotContains(t, workDesign, "- [ ]")
	assert.Contains(t, workDesign, "- [x] First task")

	mainDesign := readDesign(t, filepath.Join(dir, "changes", runSlug, "design.md"))
	assert.Contains(t, mainDesign, "- [ ] First task", "the worktree is the truth during a run")

	handoff := readDesign(t, filepath.Join(worktree, "changes", runSlug, "handoffs", "phase-2.md"))
	assert.Contains(t, handoff, "## Run log")
	assert.Contains(t, handoff, "## Reviewer check")
	assert.Equal(t, 4, fake.reviewerCount(), "each task and each handoff gets a review; Docs: none tasks are skipped")

	transcripts, err := os.ReadDir(filepath.Join(dir, ".good-vibes", "runs", run.ID))
	require.NoError(t, err)
	var names []string
	for _, entry := range transcripts {
		names = append(names, entry.Name())
	}
	assert.Contains(t, names, "state.json")
	assert.Contains(t, strings.Join(names, ","), "worker-p1-t1-a1.log")
	assert.Contains(t, strings.Join(names, ","), "review-t1-a1-1.md")
}

func TestRunRecordsBaseBranch(t *testing.T) {
	t.Parallel()

	t.Run("checked out branch", func(t *testing.T) {
		t.Parallel()
		dir, cfg := newRunProject(t)
		gitRun(t, dir, "checkout", "-b", "gv/parent")

		run, output, err := startRun(t, dir, cfg, &fakeHarness{}, false)
		require.NoError(t, err, output)
		assert.Equal(t, "gv/parent", run.BaseBranch)
	})

	t.Run("detached HEAD leaves BaseBranch empty", func(t *testing.T) {
		t.Parallel()
		dir, cfg := newRunProject(t)
		gitRun(t, dir, "checkout", "--detach", "HEAD")

		run, output, err := startRun(t, dir, cfg, &fakeHarness{}, false)
		require.NoError(t, err, output)
		assert.Empty(t, run.BaseBranch)
	})
}

// noteBudgetState is the part of a saved run a note-fix turn must not spend.
type noteBudgetState struct {
	Round       int  `json:"round"`
	Attempt     int  `json:"attempt"`
	VerifyFails int  `json:"verify_fails"`
	Repeats     *int `json:"repeats"`
	NoteAsked   bool `json:"note_asked"`
}

func TestRunAsksOnceForAMissingTaskNote(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	fake := &fakeHarness{skipFirstNote: true}
	var noteBudgets []noteBudgetState
	fake.onRequest = func(req harness.Request) error {
		if !strings.Contains(req.Prompt, "# Write the task note for task") {
			return nil
		}
		paths, err := filepath.Glob(filepath.Join(dir, ".good-vibes", "runs", "*", "state.json"))
		require.NoError(t, err)
		require.Len(t, paths, 1)
		content, err := os.ReadFile(paths[0])
		require.NoError(t, err)
		var state noteBudgetState
		require.NoError(t, json.Unmarshal(content, &state))
		noteBudgets = append(noteBudgets, state)
		return nil
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)

	require.Len(t, noteBudgets, 2, "each real task gets one note-fix turn")
	for _, state := range noteBudgets {
		assert.Equal(t, 1, state.Round, "a note fix spends no round")
		assert.Equal(t, 1, state.Attempt, "a note fix spends no attempt")
		assert.Zero(t, state.VerifyFails, "a note fix spends no gate failure")
		assert.Nil(t, state.Repeats, "a note fix leaves the repeat count alone")
		assert.True(t, state.NoteAsked, "the cursor remembers the one ask")
	}

	fake.mu.Lock()
	defer fake.mu.Unlock()
	byTask := map[int][]harness.Request{}
	for _, request := range fake.workerRequests {
		if request.Step.Kind == orchestrate.StepTask {
			byTask[request.Step.Task] = append(byTask[request.Step.Task], request)
		}
	}
	require.Len(t, byTask[1], 2, "the first task ran one note-fix turn")
	require.Len(t, byTask[3], 2, "the second real task ran one note-fix turn")
	assert.Empty(t, byTask[2], "Docs: none tasks get no turn")
	assert.Empty(t, byTask[4], "Docs: none tasks get no turn")

	noteFix := byTask[1][1]
	assert.Contains(t, noteFix.Prompt, "# Write the task note for task 1")
	assert.Contains(t, noteFix.Prompt, "task-1.md")
	assert.NotContains(t, noteFix.Prompt, "## Design", "the short prompt leaves documents out")
	assert.Equal(t, "worker-session", noteFix.Session, "the note fix continues the task's session")

	for _, global := range []int{1, 3} {
		body := readDesign(t, filepath.Join(
			runWorktree(t, dir), "changes", runSlug, change.HandoffsDir, change.NotesDir,
			change.TaskNoteName(global),
		))
		assert.Contains(t, body, "## Done", "the note fix wrote task %d", global)
	}
}

func TestRunWritesPlaceholderWhenTheNoteNeverArrives(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	fake := &fakeHarness{skipNoteWrite: true}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status, "a missing note never stops the run")
	assert.Contains(t, output, "warning: task 1 wrote no notes after one ask; writing a placeholder")
	assert.Contains(t, output, "warning: task 3 wrote no notes after one ask; writing a placeholder")
	assert.Equal(t, 1, run.Round)
	assert.Zero(t, run.VerifyFails)
	assert.Zero(t, run.Repeats)

	for _, global := range []int{1, 3} {
		body := readDesign(t, filepath.Join(
			runWorktree(t, dir), "changes", runSlug, change.HandoffsDir, change.NotesDir,
			change.TaskNoteName(global),
		))
		assert.Contains(t, body, "The worker wrote no notes.")
		assert.Contains(t, body, "## Deviations")
	}
}

// TestRunDefaultFlow drives the default two-phase run once and checks the
// facets its former tests each asserted after an identical run: notes for
// Docs: none tasks, the change copy, the absent final gate, skipped tasks, the
// assembled phase handoff, verify log names, and the checkpoint's handoffs.
func TestRunDefaultFlow(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	fake := &fakeHarness{}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	require.Equal(t, orchestrate.Done, run.Status)

	t.Run("TestRunSkipsNotesForDocsNoneTasks", func(t *testing.T) {
		t.Parallel()
		notes := filepath.Join(runWorktree(t, dir), "changes", runSlug, change.HandoffsDir, change.NotesDir)
		for _, global := range []int{1, 3} {
			assert.FileExists(t, filepath.Join(notes, change.TaskNoteName(global)))
		}
		for _, global := range []int{2, 4} {
			assert.NoFileExists(t, filepath.Join(notes, change.TaskNoteName(global)),
				"Docs: none task %d gets no worker turn and no note", global)
		}
	})

	t.Run("TestRunRecordsChangeCopy", func(t *testing.T) {
		t.Parallel()
		require.NotEmpty(t, run.ChangeCopy)
		for _, name := range []string{"proposal.md", "design.md"} {
			path := filepath.ToSlash(filepath.Join("changes", runSlug, name))
			assert.Equal(t, gitOutput(t, dir, "hash-object", path), run.ChangeCopy[path], path)
		}
	})

	t.Run("TestRunWithoutFinalSettingsSkipsFinalGate", func(t *testing.T) {
		t.Parallel()
		assert.True(t, cfg.Implement.Final.Verify.Empty())
		assert.Nil(t, run.Final, "no final verify and no reviewers means no gate lineup")
		assert.NotContains(t, runLogNames(t, dir, run), "verify-final-a1.log")
		for _, checkpoint := range run.Checkpoints {
			assert.False(t, checkpoint.Final, "no final checkpoint without final settings")
		}
		summary := readDesign(t, filepath.Join(
			runWorktree(t, dir), "changes", runSlug, change.SummaryFile,
		))
		assert.Contains(t, summary, "outcome: done")
		assert.Contains(t, summary, "The final gate did not run.")
	})

	t.Run("TestRunSkipsDocsNoneTasks", func(t *testing.T) {
		t.Parallel()
		assert.Contains(t, output, "skipped: no docs needed")

		require.Len(t, run.Checkpoints, 4, "skipped tasks still get a checkpoint")
		assert.Equal(t, "task-2", run.Checkpoints[1].Name)
		assert.Equal(t, "task-4", run.Checkpoints[3].Name)

		for _, request := range fake.workerRequests {
			assert.NotContains(t, []int{2, 4}, request.Step.Task)
		}
		for _, request := range fake.reviewerRequests {
			assert.NotContains(t, []int{2, 4}, request.Step.Task)
		}

		workDesign := readDesign(t, filepath.Join(runWorktree(t, dir), "changes", runSlug, "design.md"))
		assert.Contains(t, workDesign, "- [x] Docs: none (test)")
		assert.NotContains(t, workDesign, "- [ ]")
	})

	t.Run("TestRunAssemblesPhaseHandoff", func(t *testing.T) {
		t.Parallel()
		assert.Equal(t, 2, fake.workerCount(), "two tasks; the handoff has no worker turn")

		written := readDesign(t, filepath.Join(runWorktree(t, dir), "changes", runSlug, "handoffs", "phase-1.md"))
		done, ok := markdown.Section(written, "Done")
		require.True(t, ok, written)
		assert.Contains(t, done, "### Task 1: First task")
		assert.Contains(t, done, "Work landed for Task 1.")
		assert.Contains(t, done, "### Task 2: Docs: none (test)")
		assert.Contains(t, done, "No worker turn.")
		assert.NotContains(t, done, "Second task", "later phases stay out")

		next, ok := markdown.SectionBody(written, "Next-phase notes")
		require.True(t, ok, written)
		assert.Contains(t, next, "### Task 1")
		assert.Contains(t, next, "Build on the work.")
		assert.NotContains(t, next, "### Task 2", "a Docs: none task has no note")

		files, ok := markdown.SectionBody(written, "Files touched")
		require.True(t, ok, written)
		assert.Equal(t, "- `work.txt`", files)
		assert.NotContains(t, files, "changes/", "the change folder is bookkeeping")
		assert.Less(t, strings.Index(written, "## Files touched"), strings.Index(written, "## Run log"))

		runDir := filepath.Join(dir, ".good-vibes", "runs", run.ID)
		assert.NoFileExists(t, filepath.Join(runDir, "worker-handoff-p1.log"),
			"no worker writes the phase handoff")

		summary := readDesign(t, filepath.Join(
			runWorktree(t, dir), "changes", runSlug, change.SummaryFile,
		))
		assert.Contains(t, summary, "Work landed for Task 1.", "the summary copies the assembled Done")
		assert.Contains(t, summary, "No worker turn.", "a Docs: none marker reaches the summary")
	})

	t.Run("TestRunVerifyLogsAreNamedByStep", func(t *testing.T) {
		t.Parallel()
		runDir := filepath.Join(dir, ".good-vibes", "runs", run.ID)
		entries, readErr := os.ReadDir(runDir)
		require.NoError(t, readErr)
		names := make(map[string]bool)
		for _, entry := range entries {
			names[entry.Name()] = true
		}
		assert.True(t, names["verify-p1-t1-a1.log"], "the first task's verify log is kept")
		assert.True(t, names["verify-p2-t3-a1.log"], "the next phase's verify log is kept")
		assert.False(t, names["verify-a1.log"], "the unsuffixed name is gone")
	})

	t.Run("TestRunCheckpointCarriesPhaseHandoffs", func(t *testing.T) {
		t.Parallel()
		require.NotEmpty(t, run.Checkpoints)

		last := run.Checkpoints[len(run.Checkpoints)-1]
		files := gitOutput(t, dir, "ls-tree", "-r", "--name-only", last.Commit)
		assert.Contains(t, files, "changes/rate-limit-api/handoffs/phase-1.md")
		assert.Contains(t, files, "changes/rate-limit-api/handoffs/phase-2.md")

		runDir := filepath.Join(dir, ".good-vibes", "runs", run.ID)
		for _, phase := range []int{1, 2} {
			assert.NoFileExists(t, filepath.Join(runDir, fmt.Sprintf("worker-handoff-p%d.log", phase)),
				"the binary assembles the handoff without a worker turn")
		}
	})
}

func TestRunBriefsFreshTaskWithEarlierNotes(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runTwoTaskPhaseDesign)
	cfg.Implement.Verify = gateConfig("grep -q done work.txt")
	fake := &fakeHarness{skipWorkWrite: true}
	taskTurns := map[int]int{}
	fake.onWorker = func(_ *fakeHarness, req harness.Request) error {
		if req.Step.Kind != orchestrate.StepTask {
			return nil
		}
		taskTurns[req.Step.Task]++
		return fsx.WriteFile(filepath.Join(req.Dir, "work.txt"),
			[]byte(fmt.Sprintf("done task %d turn %d\n", req.Step.Task, taskTurns[req.Step.Task])))
	}
	task3Reviews := 0
	fake.onReviewer = func(_ *fakeHarness, path string) error {
		if !strings.Contains(path, "review-t3-") {
			return nil
		}
		task3Reviews++
		if task3Reviews == 1 {
			return writeVerdict(path, "changes", "- carry the earlier decisions")
		}
		return nil
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	require.Equal(t, orchestrate.Done, run.Status)

	fake.mu.Lock()
	defer fake.mu.Unlock()
	byTask := map[int][]harness.Request{}
	for _, request := range fake.workerRequests {
		if request.Step.Kind == orchestrate.StepTask {
			byTask[request.Step.Task] = append(byTask[request.Step.Task], request)
		}
	}
	require.NotEmpty(t, byTask[1])
	assert.NotContains(t, byTask[1][0].Prompt, "## Earlier tasks in this phase",
		"the first task in the phase has no earlier task")
	assert.NotContains(t, byTask[1][0].Prompt, "## Working set",
		"no checkpoint exists before the first task")

	require.Len(t, byTask[3], 2, "the second task ran a fresh turn and a review fix round")
	assert.Empty(t, byTask[3][0].Session, "the second task starts a fresh session")
	assert.Equal(t, "worker-session", byTask[3][1].Session, "the fix round keeps the session")
	assert.NotContains(t, byTask[3][1].Prompt, "## Earlier tasks in this phase",
		"a fix round leaves the brief out; its session already holds it")
	assert.NotContains(t, byTask[3][1].Prompt, "## Working set",
		"a fix round leaves the working set out; its session already holds it")

	fresh := byTask[3][0].Prompt
	assert.Contains(t, fresh, "## Earlier tasks in this phase")
	earlier, ok := markdown.Section(fresh, "Earlier tasks in this phase")
	require.True(t, ok, fresh)
	assert.Contains(t, earlier, "### Task 1: First task")
	assert.Contains(t, earlier, "Work landed for Task 1.")
	assert.Contains(t, earlier, "Build on the work.")
	assert.NotContains(t, earlier, "Docs: none", "the Docs: none task has no note to brief")

	working, ok := markdown.Section(fresh, "Working set")
	require.True(t, ok, fresh)
	assert.Contains(t, working, "- work.txt (+1 −0, this phase)")
	assert.NotContains(t, working, "changes/", "the change folder stays out")
}

func TestRunWorkingSetListsEarlierPhaseUnmarked(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runTwoPhaseWorkingSetDesign)
	fake := &fakeHarness{skipWorkWrite: true}
	fake.onWorker = func(_ *fakeHarness, req harness.Request) error {
		if req.Step.Kind != orchestrate.StepTask {
			return nil
		}
		return fsx.WriteFile(
			filepath.Join(req.Dir, fmt.Sprintf("phase-%d.txt", req.Step.Phase)),
			[]byte(fmt.Sprintf("phase %d\n", req.Step.Phase)),
		)
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	require.Equal(t, orchestrate.Done, run.Status)
	require.Len(t, run.Checkpoints, 3, "three checkpoints across two phases")

	fake.mu.Lock()
	var thirdTask string
	for _, request := range fake.workerRequests {
		if request.Step.Kind == orchestrate.StepTask && request.Step.Task == 3 {
			thirdTask = request.Prompt
		}
	}
	fake.mu.Unlock()
	require.NotEmpty(t, thirdTask)

	working, ok := markdown.Section(thirdTask, "Working set")
	require.True(t, ok, thirdTask)
	assert.Contains(t, working, "- phase-2.txt (+1 −0, this phase)")
	assert.Contains(t, working, "- phase-1.txt (+1 −0)")
	assert.NotContains(t, working, "phase-1.txt (+1 −0, this phase)",
		"an earlier phase's file stays unmarked")
	assert.Less(t,
		strings.Index(working, "phase-2.txt"),
		strings.Index(working, "phase-1.txt"),
		"files from this phase come first")
}

// runLogNames lists the files in a run's folder.
func runLogNames(t *testing.T, dir string, run *orchestrate.Run) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(dir, ".good-vibes", "runs", run.ID))
	require.NoError(t, err)
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

// TestRunFinalGateVerifyFlow drives a run whose final verify passes once and
// checks the facets its former tests each asserted after that same run: the
// approving gate and the summary the run writes.
func TestRunFinalGateVerifyFlow(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.Final.Verify = gateConfig("true")
	fake := &fakeHarness{}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	require.Equal(t, orchestrate.Done, run.Status)

	t.Run("TestRunFinalGateApprovesWhenVerifyPasses", func(t *testing.T) {
		t.Parallel()
		assert.Equal(t, []string{"true"}, run.Settings.FinalVerify.Commands())
		assert.Equal(t, 2, fake.workerCount(), "two tasks; no final worker turn")
		for _, checkpoint := range run.Checkpoints {
			assert.False(t, checkpoint.Final, "a passing final verify writes no final checkpoint")
		}
		assert.Contains(t, runLogNames(t, dir, run), "verify-final-a1.log")
	})

	t.Run("TestRunWritesSummaryForDoneRun", func(t *testing.T) {
		t.Parallel()
		worktree := runWorktree(t, dir)
		summaryPath := filepath.Join(worktree, "changes", runSlug, change.SummaryFile)
		summary := readDesign(t, summaryPath)
		assert.Contains(t, summary, "outcome: done")
		assert.Contains(t, summary, "### Phase 1: Storage")
		assert.Contains(t, summary, "Work landed for Task 1.", "the summary copies each handoff's Done section")
		assert.Contains(t, summary, "## Final gate")

		runSummary := readDesign(t, filepath.Join(dir, ".good-vibes", "runs", run.ID, change.SummaryFile))
		assert.Equal(t, summary, runSummary, "the run folder keeps a copy")

		last := run.Checkpoints[len(run.Checkpoints)-1]
		committed := gitOutput(t, worktree, "show", last.Commit+":changes/"+runSlug+"/"+change.SummaryFile)
		assert.Equal(t, strings.TrimSpace(summary), committed,
			"the summary folds into the last checkpoint so it lands with the branch")
	})
}

// TestRunFinalGateFixFlow drives the final fix round once and checks the facets
// its former tests each asserted after that same run: the final checkpoint and
// prompt, and the commit note the fix turn writes.
func TestRunFinalGateFixFlow(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.Final.Verify = gateConfig("test -f final-fixed")
	cfg.Implement.Final.MaxRounds = 2
	fake := &fakeHarness{}
	var finalPrompt string
	fake.onWorker = func(_ *fakeHarness, req harness.Request) error {
		if req.Step.Kind != orchestrate.StepFinalFix {
			return nil
		}
		finalPrompt = req.Prompt
		if err := fsx.WriteFile(filepath.Join(req.Dir, "final-fixed"), []byte("fixed\n")); err != nil {
			return err
		}
		noteRel := filepath.Join("changes", runSlug, change.HandoffsDir, change.NotesDir, change.FinalFixNoteName())
		return fsx.WriteFile(filepath.Join(req.Dir, noteRel), []byte(
			"## Commit\n\nFix final verify check\n\nCreates the marker file required by the final verify gate.\n",
		))
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	require.Equal(t, orchestrate.Done, run.Status)

	t.Run("TestRunFinalGateFixRoundWritesFinalCheckpoint", func(t *testing.T) {
		t.Parallel()
		assert.Equal(t, 3, fake.workerCount(), "two tasks and one final fix turn")

		last := run.Checkpoints[len(run.Checkpoints)-1]
		assert.Equal(t, "final", last.Name)
		assert.True(t, last.Final)
		assert.Equal(t, 0, last.Task)
		assert.Equal(t, 2, last.Phase)
		assert.Contains(t, runLogNames(t, dir, run), "verify-final-a1.log")
		assert.Contains(t, runLogNames(t, dir, run), "verify-final-a2.log")

		require.NotEmpty(t, finalPrompt)
		assert.Contains(t, finalPrompt, "## Phase handoffs")
		assert.Contains(t, finalPrompt, "Phase 1: Storage")
		assert.NotContains(t, finalPrompt, "## Proposal", "the design is the contract")
		assert.Contains(t, finalPrompt, "## Design")
		assert.NotContains(t, finalPrompt, "## TODO")
		assert.Contains(t, finalPrompt, "test -f final-fixed")
	})

	t.Run("TestRunFinalGateCapturesCommitNote", func(t *testing.T) {
		t.Parallel()
		assert.Contains(t, finalPrompt, change.FinalFixNoteName())
		assert.Contains(t, finalPrompt, "## Commit")

		last := run.Checkpoints[len(run.Checkpoints)-1]
		assert.Equal(t, "final", last.Name)
		assert.True(t, last.Final)
		assert.Equal(t, "Fix final verify check", last.CommitSubject)
		assert.Equal(t, "Creates the marker file required by the final verify gate.", last.CommitBody)
	})
}

func TestRunFinalGateStopsWhenVerifyFailsRunOut(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.Final.Verify = gateConfig("false")
	cfg.Implement.Final.Verify.MaxFails = 2
	fake := &fakeHarness{}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	assert.Contains(t, err.Error(), "verify failed 3 times in a row for the final gate: check-1")
	require.NotNil(t, run)
	assert.Equal(t, orchestrate.Stopped, run.Status)
	require.NotNil(t, run.Gate)
	assert.Equal(t, orchestrate.GateStageFix, run.Gate.Stage)
	assert.Equal(t, 3, run.Gate.VerifyFails)
	assert.NotEmpty(t, run.Gate.Verify)
	assert.Equal(t, 4, fake.workerCount(), "two tasks and two final fix turns")
	for _, checkpoint := range run.Checkpoints {
		assert.False(t, checkpoint.Final)
	}
	names := runLogNames(t, dir, run)
	assert.Contains(t, names, "verify-final-a1.log")
	assert.Contains(t, names, "verify-final-a3.log")
}

func TestRunFinalGateStopsOnRepeatedVerifyFailure(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.Final.Verify = gateConfig("false")
	fake := &fakeHarness{}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	assert.Contains(t, run.StopReason, "the same verify failure came back 3 times for the final gate: check-1")
	require.NotNil(t, run.Gate)
	assert.Equal(t, 3, run.Gate.VerifyFails)
	assert.Equal(t, 3, run.Gate.Repeats)
	assert.Equal(t, 4, fake.workerCount(), "two tasks and two final fix turns")
}

func TestRunFinalGateResumesAtSavedFixWithFreshBudget(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.Final.Verify = gateConfig("test -f final-fixed")
	cfg.Implement.Final.Verify.MaxFails = 1
	fixed := false
	worker := func(_ *fakeHarness, req harness.Request) error {
		if req.Step.Kind != orchestrate.StepFinalFix || !fixed {
			return nil
		}
		return fsx.WriteFile(filepath.Join(req.Dir, "final-fixed"), []byte("fixed\n"))
	}
	first := &fakeHarness{onWorker: worker}

	run, output, err := startRun(t, dir, cfg, first, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	require.NotNil(t, run.Gate)
	assert.Equal(t, orchestrate.GateStageFix, run.Gate.Stage)
	assert.Equal(t, 2, run.Gate.VerifyFails)
	assert.NotEmpty(t, run.Gate.Verify, "the saved stage carries the failed output")

	// The saved failure budget is spent, but a resume gets a fresh one and
	// continues the fix instead of repeating a task or the last handoff.
	fixed = true
	resuming := &fakeHarness{onWorker: worker}
	run, output, err = startRun(t, dir, cfg, resuming, true)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	require.NotNil(t, run.Gate)
	assert.Equal(t, orchestrate.GateStageApproved, run.Gate.Stage)
	assert.Equal(t, 1, resuming.workerCount(), "the resume runs only the saved fix turn")
	last := run.Checkpoints[len(run.Checkpoints)-1]
	assert.Equal(t, "final", last.Name)
	assert.True(t, last.Final)
}

func TestRunParallelGroupFinalGateResumesAtSavedStage(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runParallelDesign)
	cfg.Implement.Teams = 2
	cfg.Implement.Final.Verify = gateConfig("test -f final-fixed")
	cfg.Implement.Final.Verify.MaxFails = 1
	fixed := false
	worker := func(_ *fakeHarness, req harness.Request) error {
		if req.Step.Kind == orchestrate.StepFinalFix {
			if !fixed {
				return nil
			}
			return fsx.WriteFile(filepath.Join(req.Dir, "final-fixed"), []byte("fixed\n"))
		}
		return laneWork(req)
	}
	first := &fakeHarness{skipWorkWrite: true, onWorker: worker}

	run, output, err := startRun(t, dir, cfg, first, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	assert.Nil(t, run.Group, "the group landed before the gate started")
	require.NotNil(t, run.Gate)
	assert.Equal(t, orchestrate.GateStageFix, run.Gate.Stage)

	fixed = true
	resuming := &fakeHarness{skipWorkWrite: true, onWorker: worker}
	run, output, err = startRun(t, dir, cfg, resuming, true)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	require.NotNil(t, run.Gate)
	assert.Equal(t, orchestrate.GateStageApproved, run.Gate.Stage)
	assert.Nil(t, run.Group)
	assert.Equal(t, 1, resuming.workerCount(), "the resume does not rerun a group lane")
	last := run.Checkpoints[len(run.Checkpoints)-1]
	assert.Equal(t, "final", last.Name)
	assert.True(t, last.Final)
}

func TestRunResumeKeepsSavedFinalVerify(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.Final.Verify = gateConfig("true")
	failing := &fakeHarness{onWorker: func(*fakeHarness, harness.Request) error {
		return errors.New("boom")
	}}
	_, output, err := startRun(t, dir, cfg, failing, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped, output)

	// Config moved on, but the run keeps the commands it saved.
	cfg.Implement.Final.Verify = gateConfig("false")
	resuming := &fakeHarness{}
	run, output, err := startRun(t, dir, cfg, resuming, true)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	names := runLogNames(t, dir, run)
	assert.Contains(t, names, "verify-final-a1.log")
	assert.NotContains(t, names, "verify-final-a2.log")
}

func TestRunSnapshotsProposalMetadataOnStartAndResume(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	propPath := filepath.Join(dir, "changes", runSlug, "proposal.md")
	require.NoError(t, fsx.WriteFile(propPath, []byte(`---
slug: rate-limit-api
status: designed
created: "2026-10-28"
tickets:
  - jira:PLAT-123
  - linear:ENG-7
---
# Rate limit the API

## Context

Clients hammer the API. One client starves the rest.

## Goals and non-goals

Add per-key limits and ensure fair sharing.

## Decision

Add per-key limits.
`)))
	gitRun(t, dir, "add", propPath)
	gitRun(t, dir, "commit", "-q", "-m", "add tickets to proposal")

	failing := &fakeHarness{onWorker: func(*fakeHarness, harness.Request) error {
		return errors.New("boom")
	}}
	stopped, output, err := startRun(t, dir, cfg, failing, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	require.NotNil(t, stopped)
	assert.Equal(t, "Rate limit the API", stopped.Title)
	assert.Equal(t, "docs/decisions/rate-limit-api.md", stopped.ADRPath)
	assert.Equal(t, []string{"jira:PLAT-123", "linear:ENG-7"}, stopped.Tickets)

	// Simulate a legacy state.json without metadata fields, then resume.
	runs := orchestrate.NewStore(dir)
	stopped.Title = ""
	stopped.ADRPath = ""
	stopped.Tickets = nil
	require.NoError(t, runs.Save(stopped))

	resumed, output, err := startRun(t, dir, cfg, &fakeHarness{}, true)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, resumed.Status)
	assert.Equal(t, "Rate limit the API", resumed.Title)
	assert.Equal(t, "docs/decisions/rate-limit-api.md", resumed.ADRPath)
	assert.Equal(t, []string{"jira:PLAT-123", "linear:ENG-7"}, resumed.Tickets)
}

func TestRunRoleEffortsReachEveryTurn(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.Worker = "fake#medium"
	cfg.Implement.Reviewers = []string{"fake#high"}
	cfg.Implement.Final.Reviewers = []string{"fake#max"}
	cfg.Implement.Final.Effort = "low"
	fake := &fakeHarness{}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)

	fake.mu.Lock()
	defer fake.mu.Unlock()
	require.NotEmpty(t, fake.workerRequests)
	for _, request := range fake.workerRequests {
		assert.Equal(t, "medium", request.Effort, "worker turns use the worker role's effort")
	}
	require.NotEmpty(t, fake.reviewerRequests)
	for _, request := range fake.reviewerRequests {
		want := "high"
		if request.Step.Kind == orchestrate.StepFinalReview {
			want = "max"
		}
		assert.Equal(t, want, request.Effort,
			"the %s turn uses its own role's effort", request.Step.Kind)
	}
}

func TestRunFinalReviewerEffortFallsBackToFinalEffort(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.Final.Reviewers = []string{"fake"}
	cfg.Implement.Final.Effort = "low"
	fake := &fakeHarness{}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.Equal(t, "low", finalGateRequest(fake).Effort,
		"a final reviewer with no role effort uses implement.final.effort")
}

func TestRunFinalReviewApprovesWholeChange(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	// Final reviewers turn the gate on even without final verify commands.
	cfg.Implement.Final.Reviewers = []string{"fake"}
	fake := &fakeHarness{}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	require.NotNil(t, run.Gate)
	assert.Equal(t, orchestrate.GateStageApproved, run.Gate.Stage)
	require.Len(t, run.Gate.Verdicts, 1)
	assert.True(t, run.Gate.Verdicts[0].Approved)
	assert.Empty(t, run.Gate.Issues)
	require.NotNil(t, run.Final)
	assert.Equal(t, "final", run.Final.ReviewersFrom)
	assert.Equal(t, 2, fake.workerCount(), "two tasks; no final worker turn")
	for _, checkpoint := range run.Checkpoints {
		assert.False(t, checkpoint.Final, "an approving review writes no final checkpoint")
	}
	assert.Equal(t, "high", finalGateRequest(fake).Effort, "final reviewers ask for the default effort")

	fake.mu.Lock()
	defer fake.mu.Unlock()
	var finalPrompts []string
	for _, request := range fake.reviewerRequests {
		if request.Step.Kind == orchestrate.StepFinalReview {
			finalPrompts = append(finalPrompts, request.Prompt)
		}
	}
	require.Len(t, finalPrompts, 1)
	assert.Contains(t, finalPrompts[0], "## Diff since the run base")
	assert.Contains(t, finalPrompts[0], "## Phase handoffs")
	assert.Contains(t, finalPrompts[0], "Phase 1: Storage")
	assert.Contains(t, finalPrompts[0], "## Proposal", "final reviewers judge the proposal's goals")
	assert.Contains(t, finalPrompts[0], "## Design")
	assert.Contains(t, finalPrompts[0], "No final verify commands are configured")
}

// commitLimitsDoc writes one living doc and commits it, so a run worktree
// starts with it in the docs tree.
func commitLimitsDoc(t *testing.T, dir string) {
	t.Helper()
	require.NoError(t, fsx.WriteFile(
		filepath.Join(dir, "docs", "concepts", "limits.md"),
		[]byte(limitsDoc("Limits apply per key.")),
	))
	gitRun(t, dir, "add", "docs")
	gitRun(t, dir, "commit", "-q", "-m", "add docs")
}

// commitADR writes one ADR and commits it, so a run worktree starts with
// history the main docs map must not list.
func commitADR(t *testing.T, dir string) {
	t.Helper()
	require.NoError(t, fsx.WriteFile(
		filepath.Join(dir, "docs", "decisions", "rate-limits.md"),
		[]byte(`---
id: rate-limits
title: Rate limits in the gateway
type: decision
summary: Put rate limits in the gateway.
---
# Rate limits in the gateway

## Context

Clients hammer the API.

## Goals and non-goals

Share capacity fairly.

## Decision

Rate limits live in the gateway.
`),
	))
	gitRun(t, dir, "add", "docs")
	gitRun(t, dir, "commit", "-q", "-m", "add adr")
}

// limitsDoc renders the limits concept doc with the given body line.
func limitsDoc(body string) string {
	return fmt.Sprintf(`---
id: limits
title: Limits
type: concept
summary: How limits apply per key.
---
# Limits

%s
`, body)
}

// finalGatePrompt returns the last final gate reviewer's turn prompt.
func finalGatePrompt(t *testing.T, fake *fakeHarness) string {
	t.Helper()
	return finalGateRequest(fake).Prompt
}

// finalGateSystem returns the last final gate reviewer's system text.
func finalGateSystem(t *testing.T, fake *fakeHarness) string {
	t.Helper()
	return finalGateRequest(fake).System
}

// finalGateRequest returns the last final gate reviewer request.
func finalGateRequest(fake *fakeHarness) harness.Request {
	fake.mu.Lock()
	defer fake.mu.Unlock()
	var last harness.Request
	for _, request := range fake.reviewerRequests {
		if request.Step.Kind == orchestrate.StepFinalReview {
			last = request
		}
	}
	return last
}

func TestRunFinalReviewPromptOmitsDocs(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	commitLimitsDoc(t, dir)
	cfg.Implement.Final.Reviewers = []string{"fake"}
	fake := &fakeHarness{}
	fake.onWorker = func(_ *fakeHarness, req harness.Request) error {
		if req.Step.Kind != orchestrate.StepTask {
			return nil
		}
		return fsx.WriteFile(
			filepath.Join(req.Dir, "docs", "concepts", "limits.md"),
			[]byte(limitsDoc("Limits apply per key and per route.")),
		)
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)

	prompt := finalGatePrompt(t, fake)
	system := finalGateSystem(t, fake)
	require.NotEmpty(t, prompt)
	require.NotEmpty(t, system)
	assert.NotContains(t, prompt, "## Docs", "the code reviewer leaves docs to the docs pass")
	assert.NotContains(t, system, "Cross-doc duplication")
	assert.NotContains(t, system, "Tests, Docs, Performance")
	assert.Contains(t, system, "Tests, Performance", "the ranking drops Docs")
}

func TestRunFinalDocsPassMapOmitsADRs(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	commitWorkDoc(t, dir)
	commitLimitsDoc(t, dir)
	commitADR(t, dir)
	cfg.Implement.Final.Reviewers = []string{"fake"}
	cfg.Implement.Final.DocsPass = true
	fake := &fakeHarness{}
	fake.onReviewer = func(_ *fakeHarness, path string) error {
		if strings.HasSuffix(path, "final-docs-r1.md") {
			return writeVerdictWithDocs(path, "approve",
				"docs/concepts/work.md — still true: the docs pass read it.")
		}
		return nil
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)

	prompt := finalGatePrompt(t, fake)
	system := finalGateSystem(t, fake)
	require.NotEmpty(t, prompt)
	assert.Contains(t, system, "You are the docs pass")
	assert.Contains(t, prompt, "## Docs\n")
	assert.Contains(
		t,
		prompt,
		"- [Decision map](decisions/llms.txt): Listed in its own map.",
		"the main map links the ADR map",
	)
	assert.NotContains(t, prompt, "Rate limits in the gateway", "the ADR title stays out of the main map")
	assert.NotContains(t, prompt, "decisions/rate-limits.md", "no ADR entry reaches the docs pass's map")
}

func TestRunFinalReviewOmitsDocsMapOnResumedTurn(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	commitLimitsDoc(t, dir)
	cfg.Implement.Final.Reviewers = []string{"fake"}
	useFinalReviewerDocs(t, dir, &cfg)
	fake := &fakeHarness{}
	finalReviews := 0
	fake.onReviewer = func(_ *fakeHarness, path string) error {
		if !strings.Contains(path, "final-review-") {
			return nil
		}
		finalReviews++
		if finalReviews == 1 {
			return writeVerdict(path, "changes", "- update the limits doc")
		}
		return nil
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.Equal(t, 2, finalReviews, "the issue round and the approving round")

	fake.mu.Lock()
	defer fake.mu.Unlock()
	var prompts []string
	for _, request := range fake.reviewerRequests {
		if request.Step.Kind == orchestrate.StepFinalReview {
			prompts = append(prompts, request.Prompt)
		}
	}
	require.Len(t, prompts, 2)
	assert.Contains(t, prompts[0], "## Docs\n", "a fresh session gets the map")
	assert.NotContains(t, prompts[1], "## Docs\n", "a resumed session already holds it")
}

func TestRunFinalReviewDocsScanFailureStillReviews(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	// A file where the docs root expects a folder makes the scan fail.
	cfg.Docs.Root = "docs/sub"
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, "docs"), []byte("not a folder\n")))
	gitRun(t, dir, "add", "docs")
	gitRun(t, dir, "commit", "-q", "-m", "block the docs root")
	cfg.Implement.Final.Reviewers = []string{"fake"}
	fake := &fakeHarness{}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status, "a docs scan error does not stop the run")

	prompt := finalGatePrompt(t, fake)
	require.NotEmpty(t, prompt)
	assert.NotContains(t, prompt, "## Docs\n", "a failed scan drops the map section")
	assert.Contains(t, prompt, "## Final verify")
	assert.Contains(t, finalGateSystem(t, fake), "## Verdict")
	assert.Contains(t, output, "docs map unavailable")
}

// workDoc renders a living doc that covers work.txt.
func workDoc(body string) string {
	return fmt.Sprintf(`---
id: work
title: Work
type: concept
summary: How the worker writes files.
covers:
  - work.txt
---
# Work

%s
`, body)
}

// commitWorkDoc writes and commits a doc that covers work.txt.
func commitWorkDoc(t *testing.T, dir string) string {
	t.Helper()
	path := filepath.Join(dir, "docs", "concepts", "work.md")
	require.NoError(t, fsx.WriteFile(path, []byte(workDoc("The worker writes work.txt."))))
	gitRun(t, dir, "add", "docs")
	gitRun(t, dir, "commit", "-q", "-m", "add work doc")
	return path
}

// TestRunFinalDocsPassJudgesImpactDocs checks that one docs pass runs after the
// code reviewers, writes final-docs-r1.md, and its verdict reaches the gate's
// doc record and the run summary.
func TestRunFinalDocsPassJudgesImpactDocs(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	commitWorkDoc(t, dir)
	cfg.Implement.Final.Reviewers = []string{"fake"}
	cfg.Implement.Final.DocsPass = true
	fake := &fakeHarness{}
	fake.onReviewer = func(_ *fakeHarness, path string) error {
		switch {
		case strings.HasSuffix(path, "final-docs-r1.md"):
			return fsx.WriteFile(path, []byte(`---
verdict: approve
reviewer: docs:fake
---
## Docs checked

- docs/concepts/work.md — still true: the docs pass read it.
`))
		case strings.Contains(path, "final-review-"):
			return writeVerdict(path, "approve", "")
		}
		return nil
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.Empty(t, run.Gate.Issues)

	require.Len(t, run.Gate.Checked, 1)
	assert.Equal(t, "docs/concepts/work.md", run.Gate.Checked[0].Path)
	assert.ElementsMatch(t, []string{
		"the docs pass read it. (docs:fake)",
	}, run.Gate.Checked[0].Reasons)

	fake.mu.Lock()
	var codePrompt, docsPrompt, docsSystem string
	for _, req := range fake.reviewerRequests {
		switch {
		case strings.HasSuffix(req.Step.Output, "final-docs-r1.md"):
			docsPrompt = req.Prompt
			docsSystem = req.System
		case strings.Contains(req.Step.Output, "final-review-"):
			codePrompt = req.Prompt
		}
	}
	fake.mu.Unlock()
	require.NotEmpty(t, docsPrompt, "the docs pass ran with its own verdict path")
	assert.Contains(t, docsSystem, "You are the docs pass")
	assert.Contains(t, docsPrompt, "## Docs to check")
	assert.Contains(t, docsPrompt, "- docs/concepts/work.md")
	assert.NotContains(t, codePrompt, "## Docs", "the code reviewer leaves docs to the docs pass")

	summary := readDesign(t, filepath.Join(runWorktree(t, dir), "changes", runSlug, change.SummaryFile))
	assert.Contains(t, summary, "## Docs checked\n")
	assert.Contains(t, summary, "the docs pass read it. (docs:fake)")
}

// TestRunFinalFollowUpCarriesDocsWhenPassSkips checks that a follow-up round
// whose fix touches no doc or covered code keeps the previous docs pass
// verdict. The docs pass is skipped, but its last judgment still reaches the
// gate's doc record instead of becoming "not judged".
func TestRunFinalFollowUpCarriesDocsWhenPassSkips(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	commitWorkDoc(t, dir)
	cfg.Implement.ReviewCadence = config.CadenceChange
	cfg.Implement.Final.Reviewers = []string{"fake"}
	cfg.Implement.Final.DocsPass = true
	cfg.Implement.Final.MaxRounds = 3
	fake := &fakeHarness{skipWorkWrite: true}
	fake.onReviewer = func(_ *fakeHarness, path string) error {
		switch {
		case strings.HasSuffix(path, "final-docs-r1.md"):
			return writeDocsPassVerdict(path,
				"docs/concepts/work.md — still true: the worker writes work.txt.")
		case strings.Contains(path, "final-review-"):
			if finalReviewRound(path) == 1 {
				return writeVerdict(path, "changes",
					"- [Correctness] other.txt:1 — the second file is empty. Fix: write it.")
			}
			return writeVerdict(path, "approve", "")
		}
		return nil
	}
	fake.onWorker = func(_ *fakeHarness, req harness.Request) error {
		switch req.Step.Kind {
		case orchestrate.StepTask:
			if err := fsx.WriteFile(filepath.Join(req.Dir, "work.txt"), []byte("worker\n")); err != nil {
				return err
			}
			return fsx.WriteFile(filepath.Join(req.Dir, "other.txt"), []byte("other\n"))
		case orchestrate.StepFinalFix:
			return fsx.WriteFile(filepath.Join(req.Dir, "other.txt"), []byte("fixed other\n"))
		}
		return nil
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	require.Equal(t, orchestrate.Done, run.Status)

	assert.Empty(t, finalPrompt(fake, "final-docs-r2.md").Prompt,
		"the docs pass is skipped when the fix touches no doc or covered code")
	require.Len(t, run.Gate.Checked, 1)
	assert.Equal(t, "docs/concepts/work.md", run.Gate.Checked[0].Path)
	assert.ElementsMatch(t, []string{"the worker writes work.txt. (docs:fake)"},
		run.Gate.Checked[0].Reasons, "the untouched doc keeps its previous verdict")
}

// apiDoc renders a living doc that covers api.txt.
func apiDoc(body string) string {
	return fmt.Sprintf(`---
id: api
title: API
type: concept
summary: How the API writes files.
covers:
  - api.txt
---
# API

%s
`, body)
}

// commitAPIDoc writes and commits a doc that covers api.txt.
func commitAPIDoc(t *testing.T, dir string) {
	t.Helper()
	require.NoError(t, fsx.WriteFile(
		filepath.Join(dir, "docs", "concepts", "api.md"),
		[]byte(apiDoc("The API writes api.txt.")),
	))
	gitRun(t, dir, "add", "docs")
	gitRun(t, dir, "commit", "-q", "-m", "add api doc")
}

// writeDocsPassVerdict writes an approving docs pass verdict for each doc line.
func writeDocsPassVerdict(path string, docs ...string) error {
	var b strings.Builder
	b.WriteString("---\nverdict: approve\nreviewer: docs:fake\n---\n## Docs checked\n\n")
	for _, doc := range docs {
		b.WriteString("- " + doc + "\n")
	}
	return fsx.WriteFile(path, []byte(b.String()))
}

// TestRunFinalFollowUpRoundReadsFixDiff checks that round 2 confirms round 1's
// findings against a packet built from the reviewed tree, and that the docs
// pass re-judges only the docs the fix touched while carrying the rest forward.
func TestRunFinalFollowUpRoundReadsFixDiff(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	commitWorkDoc(t, dir)
	commitAPIDoc(t, dir)
	cfg.Implement.ReviewCadence = config.CadenceChange
	cfg.Implement.Final.Reviewers = []string{"fake"}
	cfg.Implement.Final.DocsPass = true
	cfg.Implement.Final.MaxRounds = 3
	fake := &fakeHarness{}
	fake.onReviewer = func(_ *fakeHarness, path string) error {
		switch {
		case strings.HasSuffix(path, "final-docs-r1.md"):
			return writeDocsPassVerdict(path,
				"docs/concepts/work.md — still true: the worker writes work.txt.",
				"docs/concepts/api.md — still true: the API writes api.txt.")
		case strings.HasSuffix(path, "final-docs-r2.md"):
			return writeDocsPassVerdict(path,
				"docs/concepts/work.md — still true: the fix kept it true.")
		case strings.Contains(path, "final-review-"):
			if finalReviewRound(path) == 1 {
				return writeVerdict(path, "changes",
					"- [Correctness] work.txt:1 — the worker leaves the round unset. Fix: write the round.")
			}
			return writeVerdict(path, "approve", "")
		}
		return nil
	}
	fake.onWorker = func(_ *fakeHarness, req harness.Request) error {
		switch req.Step.Kind {
		case orchestrate.StepTask:
			return fsx.WriteFile(filepath.Join(req.Dir, "api.txt"), []byte("api\n"))
		case orchestrate.StepFinalFix:
			return fsx.WriteFile(filepath.Join(req.Dir, "work.txt"), []byte("fixed work\n"))
		}
		return nil
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	require.Equal(t, orchestrate.Done, run.Status)

	second := finalPrompt(fake, "final-review-r2-1.md")
	require.NotEmpty(t, second.Prompt)
	assert.Contains(t, second.Prompt, "## Follow-up round")
	assert.Contains(t, second.Prompt, "final-review-r1-1.md", "round 2 names the previous verdict file")
	assert.Contains(t, second.Prompt, "diffs/final-r2-fix", "round 2 carries the fix packet")
	assert.Contains(t, second.Prompt, "Confirm every finding above is fixed")
	assert.Contains(t, second.Prompt, "only when it is a Correctness bug")

	fixSource := readDesign(t, filepath.Join(
		runWorktree(t, dir), ".good-vibes", "runs", run.ID, "diffs", "final-r2-fix", "source.diff",
	))
	assert.Contains(t, fixSource, "work.txt", "the fix packet holds the file the fix changed")
	assert.NotContains(t, fixSource, "api.txt", "the fix packet leaves untouched files out")
	assert.NotContains(t, fixSource, "changes/rate-limit-api/design.md",
		"the fix packet is not the full-change packet")

	docsSecond := finalPrompt(fake, "final-docs-r2.md")
	require.NotEmpty(t, docsSecond.Prompt)
	assert.Contains(t, docsSecond.Prompt, "- docs/concepts/work.md",
		"the docs pass re-judges the doc whose covered code the fix touched")
	assert.NotContains(t, docsSecond.Prompt, "- docs/concepts/api.md",
		"a doc the fix did not touch keeps its previous verdict")
	assert.NotContains(t, docsSecond.Prompt, "## Docs\n", "a resumed docs pass already holds the map")

	var carried bool
	for _, verdict := range run.Gate.Verdicts {
		for _, doc := range verdict.Docs {
			if doc.Path != "docs/concepts/api.md" {
				continue
			}
			carried = true
			assert.False(t, doc.Stale)
			assert.Contains(t, doc.Reason, "API writes api.txt")
		}
	}
	assert.True(t, carried, "the untouched doc keeps the previous verdict")
}

// TestRunFinalDocsPassMergesACustomReviewer checks that a custom final reviewer
// template that still renders .ImpactDocs keeps its verdicts beside the docs
// pass, and that both reasons reach the gate record.
func TestRunFinalDocsPassMergesACustomReviewer(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	commitWorkDoc(t, dir)
	cfg.Implement.Final.Reviewers = []string{"fake"}
	cfg.Implement.Final.DocsPass = true
	useFinalReviewerDocs(t, dir, &cfg)
	fake := &fakeHarness{}
	fake.onReviewer = func(_ *fakeHarness, path string) error {
		switch {
		case strings.HasSuffix(path, "final-docs-r1.md"):
			return fsx.WriteFile(path, []byte(`---
verdict: approve
reviewer: docs:fake
---
## Docs checked

- docs/concepts/work.md — still true: the docs pass read it.
`))
		case strings.Contains(path, "final-review-"):
			return writeVerdictWithDocs(path, "approve",
				"docs/concepts/work.md — still true: the custom reviewer read it.")
		}
		return nil
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.Empty(t, run.Gate.Issues)

	require.Len(t, run.Gate.Checked, 1)
	assert.ElementsMatch(t, []string{
		"the custom reviewer read it. (fake)",
		"the docs pass read it. (docs:fake)",
	}, run.Gate.Checked[0].Reasons)
}

// TestRunFinalDocsPassReasksAnUnreadableDoc checks that the docs pass gets one
// re-ask in its own session when it leaves a listed doc without a verdict.
func TestRunFinalDocsPassReasksAnUnreadableDoc(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	commitWorkDoc(t, dir)
	cfg.Implement.Final.Reviewers = []string{"fake"}
	cfg.Implement.Final.DocsPass = true
	fake := &fakeHarness{}
	fake.onReviewer = func(_ *fakeHarness, path string) error {
		switch {
		case strings.HasSuffix(path, "final-docs-r1-docs.md"):
			return writeVerdictWithDocs(path, "approve",
				"docs/concepts/work.md — still true: the re-ask read it.")
		case strings.HasSuffix(path, "final-docs-r1.md"):
			return writeVerdictWithDocs(path, "approve")
		case strings.Contains(path, "final-review-"):
			return writeVerdictWithDocs(path, "approve",
				"docs/concepts/work.md — still true: the code reviewer read it.")
		}
		return nil
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.Empty(t, run.Gate.Issues, "the re-ask answers the only missing doc")

	fake.mu.Lock()
	var docsReask string
	for _, req := range fake.reviewerRequests {
		if strings.HasSuffix(req.Step.Output, "final-docs-r1-docs.md") {
			docsReask = req.Prompt
		}
	}
	fake.mu.Unlock()
	require.NotEmpty(t, docsReask, "the docs pass re-asked in its own session")
	assert.Contains(t, docsReask, "- docs/concepts/work.md")
	assert.Contains(t, docsReask, "final-docs-r1-docs.md")
}

// TestRunFinalReviewListsImpactDocs covers a code reviewer's doc verdicts.
func TestRunFinalReviewListsImpactDocs(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	commitWorkDoc(t, dir)
	cfg.Implement.Final.Reviewers = []string{"fake"}
	useFinalReviewerDocs(t, dir, &cfg)
	fake := &fakeHarness{}
	fake.onReviewer = func(_ *fakeHarness, path string) error {
		if !strings.Contains(path, "final-review-") {
			return nil
		}
		return writeVerdictWithDocs(path, "approve",
			"docs/concepts/work.md — still true: the worker still writes work.txt.")
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	require.NotNil(t, run.Gate)
	assert.Empty(t, run.Gate.Issues, "a still-true verdict is not a finding")

	prompt := finalGatePrompt(t, fake)
	require.NotEmpty(t, prompt)
	assert.Contains(t, prompt, "## Docs to check")
	assert.Contains(t, prompt, "- docs/concepts/work.md")
	assert.Contains(t, prompt, "work.txt")

	assert.Equal(t, []string{"docs/concepts/work.md"}, run.Gate.Impact)
	assert.Equal(t, []orchestrate.DocCheck{{
		Path:    "docs/concepts/work.md",
		Reasons: []string{"the worker still writes work.txt. (fake)"},
	}}, run.Gate.Checked)

	summary := readDesign(t, filepath.Join(runWorktree(t, dir), "changes", runSlug, change.SummaryFile))
	assert.Contains(t, summary, "## Docs checked\n\n"+
		"- docs/concepts/work.md — still true: the worker still writes work.txt. (fake)\n")
}

// TestRunFinalReviewStaleDocStartsFixRound checks that a stale doc verdict
// becomes a final issue and that editing the doc drops it from the next list.
func TestRunFinalReviewStaleDocStartsFixRound(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	docPath := commitWorkDoc(t, dir)
	cfg.Implement.Final.Reviewers = []string{"fake"}
	useFinalReviewerDocs(t, dir, &cfg)
	fake := &fakeHarness{}
	finalReviews := 0
	fake.onReviewer = func(_ *fakeHarness, path string) error {
		if !strings.Contains(path, "final-review-") {
			return nil
		}
		finalReviews++
		if finalReviews == 1 {
			return writeVerdictWithDocs(path, "approve",
				"docs/concepts/work.md — stale: the doc still describes the old worker.")
		}
		return nil
	}
	fake.onWorker = func(_ *fakeHarness, req harness.Request) error {
		if req.Step.Kind != orchestrate.StepFinalFix {
			return nil
		}
		rel, err := filepath.Rel(dir, docPath)
		if err != nil {
			return err
		}
		return fsx.WriteFile(
			filepath.Join(req.Dir, rel),
			[]byte(workDoc("The worker writes work.txt in rounds.")),
		)
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.Equal(t, 2, finalReviews, "the stale doc round and the approving round")

	fake.mu.Lock()
	var prompts []string
	var fixPrompt string
	for _, req := range fake.reviewerRequests {
		if req.Step.Kind == orchestrate.StepFinalReview {
			prompts = append(prompts, req.Prompt)
		}
	}
	for _, req := range fake.workerRequests {
		if req.Step.Kind == orchestrate.StepFinalFix {
			fixPrompt = req.Prompt
		}
	}
	fake.mu.Unlock()
	require.Len(t, prompts, 2)
	assert.Contains(t, prompts[0], "## Docs to check")
	assert.Contains(t, prompts[0], "- docs/concepts/work.md")
	assert.NotContains(t, prompts[1], "- docs/concepts/work.md",
		"an edited doc drops off the list")
	assert.Contains(t, fixPrompt,
		"[Docs] docs/concepts/work.md — the doc still describes the old worker.")

	assert.Equal(t, []orchestrate.DocCheck{{Path: "docs/concepts/work.md", Updated: true}},
		run.Gate.Checked, "the final diff edited the doc, so the record says updated")
	summary := readDesign(t, filepath.Join(runWorktree(t, dir), "changes", runSlug, change.SummaryFile))
	assert.Contains(t, summary, "## Docs checked\n\n- docs/concepts/work.md — updated\n")
}

// docReasks returns the doc re-ask requests the fake harness saw, in order.
func docReasks(f *fakeHarness) []harness.Request {
	f.mu.Lock()
	defer f.mu.Unlock()
	var reasks []harness.Request
	for _, request := range f.reviewerRequests {
		if strings.HasSuffix(request.Step.Output, "-docs.md") {
			reasks = append(reasks, request)
		}
	}
	return reasks
}

// TestRunFinalReviewReasksAnUnreadableDoc checks that the binary asks one
// reviewer again on its own session when it leaves a listed doc without a
// readable verdict, and that the answer is merged into the gate decision.
func TestRunFinalReviewReasksAnUnreadableDoc(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	commitWorkDoc(t, dir)
	cfg.Implement.Final.Reviewers = []string{"fake@alpha", "fake@beta"}
	useFinalReviewerDocs(t, dir, &cfg)
	fake := &fakeHarness{}
	fake.onReviewer = func(_ *fakeHarness, path string) error {
		switch {
		case strings.HasSuffix(path, "final-review-r1-1-docs.md"):
			// The re-ask file may carry a verdict and findings. Only its doc
			// verdicts count, so neither changes the approval.
			return fsx.WriteFile(path, []byte(`---
verdict: changes
reviewer: fake
---
# Review

## Bad

- [Correctness] the re-ask cannot reject the change.

## Docs checked

- docs/concepts/work.md — still true: the worker still writes work.txt.
`))
		case strings.HasSuffix(path, "final-review-r1-1.md"):
			return writeVerdictWithDocs(path, "approve",
				"docs/concepts/work.md — looks fine to me.")
		case strings.HasSuffix(path, "final-review-r1-2.md"):
			return writeVerdictWithDocs(path, "approve",
				"docs/concepts/work.md — still true: reviewer two read it.")
		}
		return nil
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.Empty(t, run.Gate.Issues, "the merged verdict and the ignored findings leave no issue")

	reasks := docReasks(fake)
	require.Len(t, reasks, 1, "only the reviewer that left the doc unreadable is asked again")
	reask := reasks[0]
	assert.Equal(t, "review-session", reask.Session, "the re-ask resumes the reviewer's own session")
	assert.Contains(t, reask.Prompt, "## Docs checked")
	assert.Contains(t, reask.Prompt, "- docs/concepts/work.md")
	assert.Contains(t, reask.Prompt, "final-review-r1-1-docs.md")
	assert.Contains(t, reask.Prompt, "diffs/final-r1")

	for _, request := range fake.workerRequests {
		assert.NotEqual(t, orchestrate.StepFinalFix, request.Step.Kind,
			"an answered re-ask approves in the same round")
	}
}

// TestRunFinalReviewDocReaskUsesRound checks that a doc re-ask in a later
// review round carries that round's number, so it never overwrites the first.
func TestRunFinalReviewDocReaskUsesRound(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	commitWorkDoc(t, dir)
	cfg.Implement.Final.Reviewers = []string{"fake"}
	useFinalReviewerDocs(t, dir, &cfg)
	fake := &fakeHarness{}
	reviews := 0
	fake.onReviewer = func(_ *fakeHarness, path string) error {
		switch {
		case strings.HasSuffix(path, "final-review-r2-1-docs.md"):
			return writeVerdictWithDocs(path, "approve",
				"docs/concepts/work.md — still true: the worker still writes work.txt.")
		case strings.Contains(path, "final-review-") && strings.HasSuffix(path, "-1.md"):
			reviews++
			if reviews == 1 {
				return fsx.WriteFile(path, []byte(`---
verdict: changes
reviewer: fake
---
# Review

## Bad

- fix the code

## Docs checked

- docs/concepts/work.md — still true: the worker still writes work.txt.
`))
			}
			// An unreadable line sends the second round a doc re-ask.
			return writeVerdictWithDocs(path, "approve", "docs/concepts/work.md — looks fine to me.")
		}
		return nil
	}
	fake.onWorker = func(_ *fakeHarness, req harness.Request) error {
		if req.Step.Kind != orchestrate.StepFinalFix {
			return nil
		}
		return fsx.WriteFile(filepath.Join(req.Dir, "fixed.txt"), []byte("fixed\n"))
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.Equal(t, 2, reviews, "the rejecting and the approving round")

	reasks := docReasks(fake)
	require.Len(t, reasks, 1)
	assert.Equal(t, "final-review-r2-1-docs.md", filepath.Base(reasks[0].Step.Output))
	assert.FileExists(t,
		filepath.Join(orchestrate.NewStore(dir).Dir(run.ID), "final-review-r2-1-docs.md"))
}

// TestRunFinalReviewReaskFailureNamesItsReviewer checks that a failed doc
// re-ask reports the reviewer it resumed, not its position in the re-ask batch.
func TestRunFinalReviewReaskFailureNamesItsReviewer(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	commitWorkDoc(t, dir)
	cfg.Implement.Final.Reviewers = []string{"fake@alpha", "fake@beta"}
	useFinalReviewerDocs(t, dir, &cfg)
	fake := &fakeHarness{}
	fake.onReviewer = func(_ *fakeHarness, path string) error {
		switch {
		case strings.HasSuffix(path, "final-review-r1-2-docs.md"):
			return errors.New("the re-ask did not answer")
		case strings.HasSuffix(path, "final-review-r1-1.md"):
			return writeVerdictWithDocs(path, "approve",
				"docs/concepts/work.md — still true: reviewer one read it.")
		case strings.HasSuffix(path, "final-review-r1-2.md"):
			return writeVerdict(path, "approve", "")
		}
		return nil
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	require.NotNil(t, run)
	assert.Contains(t, run.StopReason, "reviewer 2:")
	assert.Contains(t, run.StopReason, "the re-ask did not answer")
	assert.NotContains(t, run.StopReason, "reviewer 1:",
		"a re-ask keeps its own reviewer's number")

	reasks := docReasks(fake)
	require.Len(t, reasks, 1, "only the reviewer missing a doc is asked again")
	assert.Contains(t, reasks[0].Prompt, "final-review-r1-2-docs.md")
}

// TestRunFinalReviewReaskStaleStartsFixRound checks that a stale answer to the
// re-ask becomes the same [Docs] issue a fresh verdict would.
func TestRunFinalReviewReaskStaleStartsFixRound(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	docPath := commitWorkDoc(t, dir)
	cfg.Implement.Final.Reviewers = []string{"fake"}
	useFinalReviewerDocs(t, dir, &cfg)
	fake := &fakeHarness{}
	reviews := 0
	fake.onReviewer = func(_ *fakeHarness, path string) error {
		switch {
		case strings.HasSuffix(path, "final-review-r1-1-docs.md"):
			return writeVerdictWithDocs(path, "changes",
				"docs/concepts/work.md — stale: the doc still describes the old worker.")
		case strings.Contains(path, "final-review-") && strings.HasSuffix(path, "-1.md"):
			reviews++
			if reviews == 1 {
				return writeVerdict(path, "approve", "")
			}
			return writeVerdictWithDocs(path, "approve",
				"docs/concepts/work.md — still true: the doc now describes the rounds.")
		}
		return nil
	}
	fake.onWorker = func(_ *fakeHarness, req harness.Request) error {
		if req.Step.Kind != orchestrate.StepFinalFix {
			return nil
		}
		rel, err := filepath.Rel(dir, docPath)
		if err != nil {
			return err
		}
		return fsx.WriteFile(
			filepath.Join(req.Dir, rel),
			[]byte(workDoc("The worker writes work.txt in rounds.")),
		)
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.Equal(t, 2, reviews, "the stale re-ask round and the approving round")
	assert.Len(t, docReasks(fake), 1, "the edited doc drops off the next list")

	fake.mu.Lock()
	var fixPrompt string
	for _, req := range fake.workerRequests {
		if req.Step.Kind == orchestrate.StepFinalFix {
			fixPrompt = req.Prompt
		}
	}
	fake.mu.Unlock()
	assert.Contains(t, fixPrompt,
		"[Docs] docs/concepts/work.md — the doc still describes the old worker.")
}

// TestRunFinalReviewMissingDocBecomesOneIssue checks that a doc still missing
// after the re-ask stops the gate from approving on silence, with one issue per
// reviewer naming every doc it skipped.
func TestRunFinalReviewMissingDocBecomesOneIssue(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	commitWorkDoc(t, dir)
	cfg.Implement.Final.Reviewers = []string{"fake"}
	cfg.Implement.Final.MaxRounds = 1
	useFinalReviewerDocs(t, dir, &cfg)
	fake := &fakeHarness{}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	require.NotNil(t, run)
	assert.Equal(t, orchestrate.Stopped, run.Status)
	assert.Contains(t, run.StopReason, "max rounds (1) reached in the final gate")
	assert.Len(t, docReasks(fake), 2, "one re-ask in each of the two review rounds")
	assert.Contains(t, strings.Join(run.Gate.Issues, "\n"),
		"[Docs] fake gave no verdict for docs/concepts/work.md; check them against the diff")
}

// TestRunFinalReviewOverrideWithoutImpactDocsSkipsReask checks that a custom
// final reviewer template that never renders .ImpactDocs keeps today's
// behavior, with no re-ask and no issue for docs it was never asked about.
func TestRunFinalReviewOverrideWithoutImpactDocsSkipsReask(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	commitWorkDoc(t, dir)
	require.NoError(t, fsx.WriteFile(
		filepath.Join(dir, "final-reviewer.md"),
		[]byte("# Custom final review for {{.Slug}}\n"),
	))
	cfg.Implement.Prompts.FinalReviewer = "final-reviewer.md"
	cfg.Implement.Final.Reviewers = []string{"fake"}
	fake := &fakeHarness{}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.Empty(t, run.Gate.Issues)
	assert.Empty(t, docReasks(fake), "an unasked reviewer is not held to doc verdicts")
}

// glossaryDoc renders a small entries-guarded doc with one Run term.
func glossaryDoc(runDefinition string) string {
	return fmt.Sprintf(`---
id: glossary
title: Glossary
summary: Domain terms.
type: glossary
---

# Glossary

## Run

%s

_Avoid:_ job
`, runDefinition)
}

// commitGlossary writes the glossary into the project and commits it, so a run
// sees it at its base and the gate can read the before copy.
func commitGlossary(t *testing.T, dir string) {
	t.Helper()
	require.NoError(
		t,
		fsx.WriteFile(filepath.Join(dir, "GLOSSARY.md"), []byte(glossaryDoc(glossaryRunLine))),
	)
	gitRun(t, dir, "add", "GLOSSARY.md")
	gitRun(t, dir, "commit", "-q", "-m", "add glossary")
}

// acceptProposal rewrites the run's proposal with an acceptance and an amends
// list, so the final gate reads the change as allowed to edit those docs.
func acceptProposal(t *testing.T, dir string, amends ...string) {
	t.Helper()
	body := fmt.Sprintf(`---
slug: rate-limit-api
status: designed
created: "2026-10-28"
accepted_by:
    - Adam Hamrick
accepted_at: "2026-10-28T00:00:00Z"
amends: [%s]
---
# Rate limit the API

## Context

Clients hammer the API. One client starves the rest.

## Goals and non-goals

Add per-key limits and ensure fair sharing.

## Decision

Add per-key limits.
`, strings.Join(amends, ", "))
	require.NoError(
		t,
		fsx.WriteFile(filepath.Join(dir, "changes", runSlug, "proposal.md"), []byte(body)),
	)
}

// finalFixPrompt returns the last final gate worker's prompt.
func finalFixPrompt(t *testing.T, fake *fakeHarness) string {
	t.Helper()
	fake.mu.Lock()
	defer fake.mu.Unlock()
	var prompt string
	for _, request := range fake.workerRequests {
		if request.Step.Kind == orchestrate.StepFinalFix {
			prompt = request.Prompt
		}
	}
	require.NotEmpty(t, prompt)
	return prompt
}

func TestRunFinalGateBlocksGuardedDocEdit(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	// Final verify turns the gate on without final reviewers.
	cfg.Implement.Final.Verify = gateConfig("true")
	commitGlossary(t, dir)

	reworded := "One execution of a change's TODO in its own worktree.\n"
	fake := &fakeHarness{}
	fake.onWorker = func(_ *fakeHarness, req harness.Request) error {
		switch req.Step.Kind {
		case orchestrate.StepTask:
			return fsx.WriteFile(filepath.Join(req.Dir, "GLOSSARY.md"), []byte(glossaryDoc(reworded)))
		case orchestrate.StepFinalFix:
			return fsx.WriteFile(
				filepath.Join(req.Dir, "GLOSSARY.md"),
				[]byte(glossaryDoc(glossaryRunLine)),
			)
		}
		return nil
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	require.NotNil(t, run.Gate)
	assert.Equal(t, orchestrate.GateStageApproved, run.Gate.Stage)
	assert.Equal(t, 1, run.Gate.Round, "the doc edit spent one fix round")
	assert.Zero(t, countFinalReviews(fake), "no final reviewers were set")
	assert.Equal(t, 3, fake.workerCount(), "two tasks and one final fix turn")

	fix := finalFixPrompt(t, fake)
	assert.Contains(t, fix, "### Issues to fix")
	assert.Contains(t, fix, "GLOSSARY.md terms Run")
	assert.Contains(t, fix, "must list glossary in amends")

	assert.Equal(
		t,
		glossaryDoc(glossaryRunLine),
		readDesign(t, filepath.Join(runWorktree(t, dir), "GLOSSARY.md")),
		"the fix turn restored the term",
	)
}

func TestRunFinalGateAllowsStarterDocFill(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.Final.Verify = gateConfig("true")
	starter, err := templates.HighLevelStarter("architecture", "architecture.md")
	require.NoError(t, err)
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, "ARCHITECTURE.md"), starter))
	gitRun(t, dir, "add", "ARCHITECTURE.md")
	gitRun(t, dir, "commit", "-q", "-m", "add architecture starter")

	fill := "# Architecture\n\n## Overview\n\nThe real system.\n"
	fake := &fakeHarness{}
	fake.onWorker = func(_ *fakeHarness, req harness.Request) error {
		if req.Step.Kind != orchestrate.StepTask {
			return nil
		}
		return fsx.WriteFile(filepath.Join(req.Dir, "ARCHITECTURE.md"), []byte(fill))
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	require.NotNil(t, run.Gate)
	assert.Equal(t, orchestrate.GateStageApproved, run.Gate.Stage)
	assert.Zero(t, run.Gate.Round, "the first fill of a starter is not a guarded edit")
	assert.Equal(t, 2, fake.workerCount(), "two tasks; no final fix turn")
	assert.Equal(t, fill, readDesign(t, filepath.Join(runWorktree(t, dir), "ARCHITECTURE.md")))
}

func TestRunFinalGateAllowsGlossaryEntryAddition(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.Final.Verify = gateConfig("true")
	commitGlossary(t, dir)

	fake := &fakeHarness{}
	fake.onWorker = func(_ *fakeHarness, req harness.Request) error {
		if req.Step.Kind != orchestrate.StepTask {
			return nil
		}
		added := glossaryDoc(glossaryRunLine) + "\n## Lane\n\nOne team's slice of a run.\n"
		return fsx.WriteFile(filepath.Join(req.Dir, "GLOSSARY.md"), []byte(added))
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	require.NotNil(t, run.Gate)
	assert.Equal(t, orchestrate.GateStageApproved, run.Gate.Stage)
	assert.Zero(t, run.Gate.Round, "a new term is an addition, not an amendment")
	assert.Equal(t, 2, fake.workerCount(), "two tasks; no final fix turn")
}

func TestRunFinalGateAllowsAmendedGlossaryEdit(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.Final.Verify = gateConfig("true")
	commitGlossary(t, dir)
	acceptProposal(t, dir, "glossary")

	reworded := "One execution of a change's TODO in its own worktree.\n"
	fake := &fakeHarness{}
	fake.onWorker = func(_ *fakeHarness, req harness.Request) error {
		if req.Step.Kind != orchestrate.StepTask {
			return nil
		}
		return fsx.WriteFile(filepath.Join(req.Dir, "GLOSSARY.md"), []byte(glossaryDoc(reworded)))
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	require.NotNil(t, run.Gate)
	assert.Equal(t, orchestrate.GateStageApproved, run.Gate.Stage)
	assert.Zero(t, run.Gate.Round, "an accepted change that amends the doc unlocks it")
	assert.Equal(t, 2, fake.workerCount(), "two tasks; no final fix turn")
}

func TestRunFinalGateGuardIssueJoinsReviewerIssues(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.Final.Reviewers = []string{"fake"}
	commitGlossary(t, dir)

	reworded := "One execution of a change's TODO in its own worktree.\n"
	fake := &fakeHarness{}
	fake.onWorker = func(_ *fakeHarness, req harness.Request) error {
		switch req.Step.Kind {
		case orchestrate.StepTask:
			return fsx.WriteFile(filepath.Join(req.Dir, "GLOSSARY.md"), []byte(glossaryDoc(reworded)))
		case orchestrate.StepFinalFix:
			return fsx.WriteFile(
				filepath.Join(req.Dir, "GLOSSARY.md"),
				[]byte(glossaryDoc(glossaryRunLine)),
			)
		}
		return nil
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	require.NotNil(t, run.Gate)
	assert.Equal(t, orchestrate.GateStageApproved, run.Gate.Stage)
	assert.Equal(t, 2, countFinalReviews(fake), "the blocked round and the approving round")
	assert.Equal(t, 1, run.Gate.Round, "the guard issue spent one fix round")

	fix := finalFixPrompt(t, fake)
	assert.Contains(t, fix, "Reviewing the change.", "the reviewers' intent still reaches the worker")
	assert.Contains(t, fix, "GLOSSARY.md terms Run")
}

func TestRunFinalReviewIssueFixRound(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.Final.Verify = gateConfig("true")
	cfg.Implement.Final.Reviewers = []string{"fake"}
	finalReviews := 0
	fake := &fakeHarness{}
	fake.onReviewer = func(_ *fakeHarness, path string) error {
		if !strings.Contains(path, "final-review-") {
			return nil
		}
		finalReviews++
		if finalReviews == 1 {
			return writeVerdict(path, "changes",
				"- the seam is bypassed in the last phase\n- rename the helper")
		}
		return nil
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	require.NotNil(t, run.Gate)
	assert.Equal(t, orchestrate.GateStageApproved, run.Gate.Stage)
	assert.Empty(t, run.Gate.Issues)
	require.Len(t, run.Gate.Verdicts, 1)
	assert.True(t, run.Gate.Verdicts[0].Approved)
	assert.Equal(t, 2, finalReviews, "the issue round and the approving round")
	assert.Equal(t, 1, run.Gate.Round, "the issues spent one review round")
	assert.Zero(t, run.Gate.VerifyFails, "a passing verify leaves no failure count")

	names := runLogNames(t, dir, run)
	assert.Contains(t, names, "verify-final-a1.log")
	assert.Contains(t, names, "verify-final-a2.log", "verify runs again after the fix")

	last := run.Checkpoints[len(run.Checkpoints)-1]
	assert.Equal(t, "final", last.Name)
	assert.True(t, last.Final)

	fake.mu.Lock()
	defer fake.mu.Unlock()
	var fix string
	for _, request := range fake.workerRequests {
		if request.Step.Kind == orchestrate.StepFinalFix {
			fix = request.Prompt
		}
	}
	require.NotEmpty(t, fix)
	assert.Contains(t, fix, "Reviewing the change.", "the final worker sees the reviewers' intent")
	assert.Contains(t, fix, "Keeps the seam.", "the final worker keeps the good patterns")
	assert.Contains(t, fix, "### Issues to fix")
	assert.Contains(t, fix, "the seam is bypassed in the last phase")
	assert.Contains(t, fix, "## Phase handoffs")
}

func TestRunFinalReviewerEditStops(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.Final.Reviewers = []string{"fake"}
	fake := &fakeHarness{}
	fake.onReviewer = func(_ *fakeHarness, path string) error {
		if !strings.Contains(path, "final-review-") {
			return nil
		}
		work := filepath.Join(runWorktree(t, dir), "work.txt")
		if _, err := os.Stat(work); err == nil {
			if err := fsx.WriteFile(work, []byte("final reviewer was here\n")); err != nil {
				return err
			}
		}
		return approveReview(path)
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	assert.Equal(t, orchestrate.Stopped, run.Status)
	assert.Contains(t, run.StopReason, "reviewer changed the worktree")
	assert.NotContains(t, readDesign(t, filepath.Join(runWorktree(t, dir), "work.txt")),
		"final reviewer was here")
}

// TestRunDiffPacketKeepsReviewerPromptsSmall reproduces the stalled run's shape:
// a big source file, a big lockfile, and a few small edits. Every final reviewer
// prompt stays small, carries the packet index instead of patch text, and the
// packet itself holds the whole change.
func TestRunDiffPacketKeepsReviewerPromptsSmall(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	commitWorkDoc(t, dir)
	cfg.Implement.ReviewCadence = config.CadenceChange
	cfg.Implement.Final.Reviewers = []string{"fake"}
	useFinalReviewerDocs(t, dir, &cfg)
	fake := &fakeHarness{}
	fake.onWorker = func(_ *fakeHarness, req harness.Request) error {
		if req.Step.Kind != orchestrate.StepTask || req.Step.Task != 1 {
			return nil
		}
		big := strings.Repeat("BIG-MARKER filler line for the stalled final diff\n", 7000)
		if err := fsx.WriteFile(filepath.Join(req.Dir, "big.go"), []byte(big)); err != nil {
			return err
		}
		sum := strings.Repeat("example.com/GO-SUM-MARKER v1.0.0 h1:filler\n", 2400)
		if err := fsx.WriteFile(filepath.Join(req.Dir, "go.sum"), []byte(sum)); err != nil {
			return err
		}
		return fsx.WriteFile(filepath.Join(req.Dir, "small.txt"), []byte("one small edit\n"))
	}
	fake.onReviewer = func(_ *fakeHarness, path string) error {
		switch {
		case strings.HasSuffix(path, "final-review-r1-1-docs.md"):
			return writeVerdictWithDocs(path, "approve",
				"docs/concepts/work.md — still true: the worker still writes work.txt.")
		case strings.HasSuffix(path, "final-review-r1-1.md"):
			// An unreadable line sends the reviewer a doc re-ask.
			return writeVerdictWithDocs(path, "approve", "docs/concepts/work.md — looks fine to me.")
		}
		return nil
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)

	fake.mu.Lock()
	var finals, reasks []harness.Request
	for _, request := range fake.reviewerRequests {
		if request.Step.Kind != orchestrate.StepFinalReview {
			continue
		}
		if strings.HasSuffix(request.Step.Output, "-docs.md") {
			reasks = append(reasks, request)
			continue
		}
		finals = append(finals, request)
	}
	fake.mu.Unlock()
	require.NotEmpty(t, finals, "the final review ran")
	require.NotEmpty(t, reasks, "the unreadable doc triggered a re-ask")

	for _, request := range append(finals, reasks...) {
		assert.Less(t, len(request.Prompt), 32*1024, "the prompt fits one argv string")
		assert.NotContains(t, request.Prompt, "BIG-MARKER", "no source patch text")
		assert.NotContains(t, request.Prompt, "GO-SUM-MARKER", "no generated patch text")
		assert.True(t, promptEndsWithBlockSection(request.Prompt),
			"the explicit blocker request is the last prompt section")
	}
	for _, request := range finals {
		assert.Less(t, strings.Index(request.Prompt, "## Verdict"),
			strings.Index(request.Prompt, "## Diff"), "the verdict comes before the diff")
		assert.Less(t,
			strings.Index(request.Prompt, "Do not call read_file"),
			strings.Index(request.Prompt, "## If you need a person"),
			"the role's closing block comes before the blocker guidance")
	}

	packetDir := filepath.Join(runWorktree(t, dir), ".good-vibes", "runs", run.ID, "diffs", "final-r1")
	index := readDesign(t, filepath.Join(packetDir, "index.md"))
	source := readDesign(t, filepath.Join(packetDir, "source.diff"))
	generated := readDesign(t, filepath.Join(packetDir, "generated.diff"))
	assert.Contains(t, index, "big.go")
	assert.Contains(t, index, "go.sum  generated: lockfile")
	assert.Contains(t, source, "BIG-MARKER")
	assert.NotContains(t, source, "GO-SUM-MARKER", "the lockfile stays out of source.diff")
	assert.Contains(t, generated, "GO-SUM-MARKER")
	assert.NotContains(t, generated, "BIG-MARKER", "the source file stays out of generated.diff")

	assert.FileExists(t, filepath.Join(packetDir, "files", "big.go.patch"))
	assert.NoFileExists(t, filepath.Join(packetDir, "files", "go.sum.patch"),
		"a generated file gets no source patch")
	sourceFiles := 0
	for line := range strings.SplitSeq(strings.TrimSpace(index), "\n") {
		if line != "" && !strings.Contains(line, "  generated: ") {
			sourceFiles++
		}
	}
	patches := 0
	require.NoError(t, filepath.WalkDir(filepath.Join(packetDir, "files"),
		func(_ string, entry os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".patch") {
				patches++
			}
			return nil
		}))
	assert.Equal(t, sourceFiles, patches, "one patch per source file")

	// The saved prompt matches what the reviewer got, and the archive keeps it
	// after the worktree is gone. A verdict final-review-r<k>-<n>.md shares the
	// final-r<k>-<n> prompt stem.
	for _, request := range append(finals, reasks...) {
		name := strings.TrimSuffix(filepath.Base(request.Step.Output), ".md")
		promptName := "final-" + strings.TrimPrefix(name, "final-review-") + ".prompt.md"
		promptPath := filepath.Join(runWorktree(t, dir), ".good-vibes", "runs", run.ID, promptName)
		assert.Equal(t, promptTemplate(request.Prompt), readDesign(t, promptPath),
			"the saved prompt is the role template")
		archived := filepath.Join(dir, ".good-vibes", "runs", run.ID, promptName)
		assert.Equal(t, promptTemplate(request.Prompt), readDesign(t, archived),
			"the run folder keeps the prompt template")
	}
}

// TestRunTaskAndPhaseReviewPromptsStaySmall builds the stalled shape once per
// review cadence: a 300 KB source file, a 100 KB lockfile, and a small edit. A
// task and a phase reviewer each get the packet index, not patch text, and
// their prompts stay under one argv string.
func TestRunTaskAndPhaseReviewPromptsStaySmall(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		cadence string
		stem    string
		kind    string
	}{
		{name: "task", cadence: config.CadenceTask, stem: "review-t1-a1", kind: orchestrate.StepTaskReview},
		{name: "phase", cadence: config.CadencePhase, stem: "review-p1-a1", kind: orchestrate.StepPhaseReview},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
			cfg.Implement.ReviewCadence = tc.cadence
			fake := &fakeHarness{}
			fake.onWorker = func(_ *fakeHarness, req harness.Request) error {
				if req.Step.Kind != orchestrate.StepTask || req.Step.Task != 1 {
					return nil
				}
				big := strings.Repeat("BIG-MARKER filler line for the stalled review diff\n", 7000)
				if err := fsx.WriteFile(filepath.Join(req.Dir, "big.go"), []byte(big)); err != nil {
					return err
				}
				sum := strings.Repeat("example.com/GO-SUM-MARKER v1.0.0 h1:filler\n", 2400)
				if err := fsx.WriteFile(filepath.Join(req.Dir, "go.sum"), []byte(sum)); err != nil {
					return err
				}
				return fsx.WriteFile(filepath.Join(req.Dir, "small.txt"), []byte("one small edit\n"))
			}

			run, output, err := startRun(t, dir, cfg, fake, false)
			require.NoError(t, err, output)
			assert.Equal(t, orchestrate.Done, run.Status)

			fake.mu.Lock()
			var reviews []harness.Request
			for _, request := range fake.reviewerRequests {
				if request.Step.Kind == tc.kind {
					reviews = append(reviews, request)
				}
			}
			fake.mu.Unlock()
			require.NotEmpty(t, reviews, "the %s review ran", tc.name)

			for _, request := range reviews {
				assert.Less(t, len(request.Prompt), 32*1024, "the prompt fits one argv string")
				assert.NotContains(t, request.Prompt, "BIG-MARKER", "no source patch text")
				assert.NotContains(t, request.Prompt, "GO-SUM-MARKER", "no generated patch text")
				assert.Less(t, strings.Index(request.Prompt, "## Verdict"),
					strings.Index(request.Prompt, "## Diff"), "the verdict comes before the diff")
				assert.Less(t,
					strings.Index(request.Prompt, "Do not call read_file"),
					strings.Index(request.Prompt, "## If you need a person"),
					"the role's closing block comes before the blocker guidance")
				assert.True(t, promptEndsWithBlockSection(request.Prompt),
					"the explicit blocker request is the last prompt section")
			}

			packetDir := filepath.Join(runWorktree(t, dir), ".good-vibes", "runs", run.ID, "diffs", tc.stem)
			index := readDesign(t, filepath.Join(packetDir, "index.md"))
			assert.Contains(t, index, "big.go")
			assert.Contains(t, index, "go.sum  generated: lockfile")
			assert.FileExists(t, filepath.Join(packetDir, "files", "big.go.patch"))

			promptName := tc.stem + "-1.prompt.md"
			promptPath := filepath.Join(runWorktree(t, dir), ".good-vibes", "runs", run.ID, promptName)
			assert.Equal(t, promptTemplate(reviews[0].Prompt), readDesign(t, promptPath),
				"the saved prompt is the role template")
			archived := filepath.Join(dir, ".good-vibes", "runs", run.ID, promptName)
			assert.Equal(t, promptTemplate(reviews[0].Prompt), readDesign(t, archived),
				"the run folder keeps the prompt template")
		})
	}
}

// TestRunTinyDiffUsesDiffPacket checks a one-line change still goes to the
// packet: the reviewer prompt carries the index, not the patch.
func TestRunTinyDiffUsesDiffPacket(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	fake := &fakeHarness{}
	fake.onWorker = func(_ *fakeHarness, req harness.Request) error {
		if req.Step.Kind != orchestrate.StepTask || req.Step.Task != 1 {
			return nil
		}
		return fsx.WriteFile(filepath.Join(req.Dir, "tiny.txt"), []byte("TINY-PATCH-MARKER\n"))
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)

	fake.mu.Lock()
	var review harness.Request
	for _, request := range fake.reviewerRequests {
		if request.Step.Kind == orchestrate.StepTaskReview {
			review = request
			break
		}
	}
	fake.mu.Unlock()
	require.NotEmpty(t, review.Prompt, "the task review ran")

	assert.Contains(t, review.Prompt, "tiny.txt", "the prompt names the file in the index")
	assert.NotContains(t, review.Prompt, "TINY-PATCH-MARKER", "the prompt carries no patch text")

	packetDir := filepath.Join(runWorktree(t, dir), ".good-vibes", "runs", run.ID, "diffs", "review-t1-a1")
	assert.Contains(t, readDesign(t, filepath.Join(packetDir, "index.md")), "tiny.txt")
	patch := readDesign(t, filepath.Join(packetDir, "files", "tiny.txt.patch"))
	assert.Contains(t, patch, "TINY-PATCH-MARKER", "the packet holds the whole patch")

	promptName := "review-t1-a1-1.prompt.md"
	promptPath := filepath.Join(runWorktree(t, dir), ".good-vibes", "runs", run.ID, promptName)
	assert.Equal(t, promptTemplate(review.Prompt), readDesign(t, promptPath),
		"the saved prompt is the role template")
}

func TestRunSavesEditedFinalLineup(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.Final.Verify = gateConfig("true")
	final := &orchestrate.FinalLineup{
		Worker:    orchestrate.Role{Harness: "fake", Model: "edited-worker"},
		Reviewers: []orchestrate.Role{{Harness: "fake", Model: "edited-reviewer"}},
		MaxRounds: 2,
	}
	fake := &fakeHarness{}

	run, output, err := startRunWithFinal(t, dir, cfg, fake, final, false)
	require.NoError(t, err, output)
	require.NotNil(t, run.Final)
	assert.Equal(t, *final, *run.Final)
}

func TestRunResumeSavesEditedFinalLineup(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.Final.Verify = gateConfig("true")
	original := &orchestrate.FinalLineup{
		Worker:    orchestrate.Role{Harness: "fake", Model: "original-worker"},
		Reviewers: []orchestrate.Role{{Harness: "fake", Model: "original-reviewer"}},
		MaxRounds: 2,
	}
	failing := &fakeHarness{onWorker: func(*fakeHarness, harness.Request) error {
		return errors.New("boom")
	}}
	_, output, err := startRunWithFinal(t, dir, cfg, failing, original, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	edited := &orchestrate.FinalLineup{
		Worker:    orchestrate.Role{Harness: "fake", Model: "edited-worker"},
		Reviewers: []orchestrate.Role{{Harness: "fake", Model: "edited-reviewer"}},
		MaxRounds: 3,
	}
	run, output, err := startRunWithFinal(t, dir, cfg, &fakeHarness{}, edited, true)
	require.NoError(t, err, output)
	require.NotNil(t, run.Final)
	assert.Equal(t, *edited, *run.Final,
		"a resume saves the final lineup edited on the start screen")
}

func TestRunFinalGatePickerReplacesLineup(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.Final.Verify = gateConfig("test -f final-fixed")
	cfg.Implement.Final.Worker = "fake"
	cfg.Implement.Final.Reviewers = []string{"fake"}
	var request orchestrate.RoleRequest
	var gateSaved bool
	fake := &fakeHarness{}
	fake.onWorker = func(_ *fakeHarness, req harness.Request) error {
		if req.Step.Kind != orchestrate.StepFinalFix {
			return nil
		}
		return fsx.WriteFile(filepath.Join(req.Dir, "final-fixed"), []byte("fixed\n"))
	}
	pick := func(_ context.Context, req orchestrate.RoleRequest) (*orchestrate.Roles, error) {
		if !req.Final {
			return nil, nil
		}
		request = req
		pending, ok, err := orchestrate.NewStore(dir).Unfinished(runSlug)
		if err != nil {
			return nil, err
		}
		gateSaved = ok && pending.Gate != nil
		if ok && pending.Final != nil {
			assert.Equal(t, pending.Final.Roles(), req.Current,
				"the request starts from the saved gate lineup")
		}
		roles := req.Current
		roles.Worker = orchestrate.Role{Harness: "fake", Model: "picked-final-worker"}
		roles.Reviewers = []orchestrate.Role{{Harness: "fake", Model: "picked-final-reviewer"}}
		return &roles, nil
	}

	run, output, err := startRunPicking(t, dir, cfg, fake, pick, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.True(t, request.Final)
	assert.True(t, request.FinalVerify, "the form knows the gate has verify commands")
	assert.Zero(t, request.Phase, "a final request names no phase")
	assert.Empty(t, request.PhaseName)
	assert.True(t, gateSaved, "the gate is saved before the picker asks")

	require.NotNil(t, run.Final)
	assert.Equal(t, "picked-final-worker", run.Final.Worker.Model)
	require.Len(t, run.Final.Reviewers, 1)
	assert.Equal(t, "picked-final-reviewer", run.Final.Reviewers[0].Model)
	assert.Equal(t, orchestrate.FinalReviewersFromFinal, run.Final.ReviewersFrom,
		"picked reviewers no longer follow the run")
	assert.Equal(t, request.Current.MaxRounds, run.Final.MaxRounds,
		"the run keeps its round budget")

	stored, err := orchestrate.NewStore(dir).Load(run.ID)
	require.NoError(t, err)
	require.NotNil(t, stored.Final)
	assert.Equal(t, *run.Final, *stored.Final, "the answer is saved")

	fake.mu.Lock()
	defer fake.mu.Unlock()
	var fixModel, reviewModel string
	for _, req := range fake.workerRequests {
		if req.Step.Kind == orchestrate.StepFinalFix {
			fixModel = req.Model
		}
	}
	for _, req := range fake.reviewerRequests {
		if req.Step.Kind == orchestrate.StepFinalReview {
			reviewModel = req.Model
		}
	}
	assert.Equal(t, "picked-final-worker", fixModel, "the gate's worker is the picked one")
	assert.Equal(t, "picked-final-reviewer", reviewModel, "the gate reviews with the picked agent")
}

func TestRunFinalGatePickerKeepsUnchangedLineup(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.ReviewCadence = config.CadenceChange
	cfg.Implement.Reviewers = []string{"fake"}
	cfg.Implement.Final.Verify = gateConfig("true")
	cfg.Implement.Final.Worker = "fake"
	var request orchestrate.RoleRequest
	pick := func(_ context.Context, req orchestrate.RoleRequest) (*orchestrate.Roles, error) {
		if !req.Final {
			return nil, nil
		}
		request = req
		roles := req.Current
		roles.MaxRounds = 99
		return &roles, nil
	}

	run, output, err := startRunPicking(t, dir, cfg, &fakeHarness{}, pick, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.True(t, request.Final)
	require.NotNil(t, run.Final)
	assert.Equal(t, request.Current.Worker, run.Final.Worker)
	assert.Equal(t, request.Current.Reviewers, run.Final.Reviewers)
	assert.NotEqual(t, 99, run.Final.MaxRounds, "a picker cannot change the round budget")
	assert.Equal(t, orchestrate.FinalReviewersFromRun, run.Final.ReviewersFrom,
		"an unchanged answer writes nothing, so the reviewers still follow the run")
}

func TestRunFinalGatePickerDismissKeepsLineup(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.Final.Verify = gateConfig("true")
	cfg.Implement.Final.Worker = "fake"
	cfg.Implement.Final.Reviewers = []string{"fake:top"}
	asked := false
	pick := func(_ context.Context, req orchestrate.RoleRequest) (*orchestrate.Roles, error) {
		if req.Final {
			asked = true
		}
		return nil, nil
	}
	fake := &fakeHarness{}

	run, output, err := startRunPicking(t, dir, cfg, fake, pick, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.True(t, asked, "the gate asks once")
	require.NotNil(t, run.Final)
	assert.Equal(t, []orchestrate.Role{{Harness: "fake", Tier: "top"}}, run.Final.Reviewers,
		"a dismissed picker keeps the saved lineup")
	assert.Equal(t, orchestrate.FinalReviewersFromFinal, run.Final.ReviewersFrom)
	assert.Equal(t, 1, countFinalReviews(fake), "the saved reviewer still runs")
}

func TestRunFinalGatePickerResumeMidStage(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		pick       func(orchestrate.Roles) *orchestrate.Roles
		wantFresh  bool
		wantWorker string
		wantEffort string
	}{
		{
			name: "unchanged worker keeps its session",
			pick: func(roles orchestrate.Roles) *orchestrate.Roles { return &roles },
		},
		{
			name: "changed worker starts fresh",
			pick: func(roles orchestrate.Roles) *orchestrate.Roles {
				roles.Worker = orchestrate.Role{Harness: "fake", Model: "fresh-final-worker"}
				return &roles
			},
			wantFresh:  true,
			wantWorker: "fresh-final-worker",
		},
		{
			name: "changed worker effort starts fresh",
			pick: func(roles orchestrate.Roles) *orchestrate.Roles {
				roles.Worker.Effort = "high"
				return &roles
			},
			wantFresh:  true,
			wantEffort: "high",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir, cfg := newRunProject(t)
			cfg.Implement.Final.Verify = gateConfig("test -f final-fixed")
			cfg.Implement.Final.Verify.MaxFails = 1
			// The final gate inherits the phase worker and has no reviewers, so
			// its agents match the lane's and the sessions can carry over.
			cfg.Implement.Reviewers = nil

			// The first run spends its verify budget after one fix turn, so it
			// stops in the gate's fix stage with a final worker session saved.
			stopped, output, err := startRun(t, dir, cfg, &fakeHarness{}, false)
			require.ErrorIs(t, err, orchestrate.ErrStopped, output)
			require.NotNil(t, stopped.Gate)
			require.Equal(t, orchestrate.GateStageFix, stopped.Gate.Stage)
			require.NotEmpty(t, stopped.Gate.Verify, "the saved stage carries the failure")
			session := stopped.Sessions["worker"]
			require.NotEmpty(t, session)

			var request orchestrate.RoleRequest
			pick := func(_ context.Context, req orchestrate.RoleRequest) (*orchestrate.Roles, error) {
				if !req.Final {
					return nil, nil
				}
				request = req
				saved, err := orchestrate.NewStore(dir).Load(stopped.ID)
				if err != nil {
					return nil, err
				}
				require.NotNil(t, saved.Gate)
				require.Equal(t, orchestrate.GateStageFix, saved.Gate.Stage,
					"the picker runs after the stage is saved")
				require.NotEmpty(t, saved.Gate.Verify, "the feedback survives the picker")
				return tt.pick(req.Current), nil
			}
			fake := &fakeHarness{}
			fake.onWorker = func(_ *fakeHarness, req harness.Request) error {
				if req.Step.Kind != orchestrate.StepFinalFix {
					return nil
				}
				return fsx.WriteFile(filepath.Join(req.Dir, "final-fixed"), []byte("fixed\n"))
			}

			run, output, err := startRunPicking(t, dir, cfg, fake, pick, true)
			require.NoError(t, err, output)
			assert.Equal(t, orchestrate.Done, run.Status)
			assert.True(t, request.Final, "a resume into the gate asks again")

			fake.mu.Lock()
			defer fake.mu.Unlock()
			var fix *harness.Request
			for i := range fake.workerRequests {
				if fake.workerRequests[i].Step.Kind == orchestrate.StepFinalFix {
					fix = &fake.workerRequests[i]
				}
			}
			require.NotNil(t, fix, "the resume runs the saved fix turn")
			if tt.wantFresh {
				assert.Empty(t, fix.Session, "a changed worker starts a fresh conversation")
				assert.Equal(t, tt.wantWorker, fix.Model)
				assert.Equal(t, tt.wantEffort, fix.Effort, "the fix turn uses the picked worker's effort")
			} else {
				assert.Equal(t, session, fix.Session, "an unchanged worker keeps its conversation")
			}
		})
	}
}

func TestRunFinalGatePickerCrashResumesAtGate(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.Final.Verify = gateConfig("true")
	cfg.Implement.Final.Worker = "fake"
	crash := func(_ context.Context, req orchestrate.RoleRequest) (*orchestrate.Roles, error) {
		if !req.Final {
			return nil, nil
		}
		return nil, errors.New("picker crashed")
	}

	stopped, output, err := startRunPicking(t, dir, cfg, &fakeHarness{}, crash, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	saved, err := orchestrate.NewStore(dir).Load(stopped.ID)
	require.NoError(t, err)
	require.NotNil(t, saved.Gate, "the gate is saved before the answer")

	asked := false
	pick := func(_ context.Context, req orchestrate.RoleRequest) (*orchestrate.Roles, error) {
		if !req.Final {
			return nil, nil
		}
		asked = true
		roles := req.Current
		roles.Reviewers = []orchestrate.Role{{Harness: "fake", Model: "resumed-reviewer"}}
		return &roles, nil
	}

	run, output, err := startRunPicking(t, dir, cfg, &fakeHarness{}, pick, true)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.True(t, asked, "a resume asks again after the crash")
	require.NotNil(t, run.Final)
	require.Len(t, run.Final.Reviewers, 1)
	assert.Equal(t, "resumed-reviewer", run.Final.Reviewers[0].Model)
}

func TestRunFinalGatePickerClearsReviewers(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.Final.Worker = "fake"
	cfg.Implement.Final.Reviewers = []string{"fake"}
	require.True(t, cfg.Implement.Final.Verify.Empty())
	var request orchestrate.RoleRequest
	pick := func(_ context.Context, req orchestrate.RoleRequest) (*orchestrate.Roles, error) {
		if !req.Final {
			return nil, nil
		}
		request = req
		roles := req.Current
		roles.Reviewers = nil
		return &roles, nil
	}
	fake := &fakeHarness{}

	run, output, err := startRunPicking(t, dir, cfg, fake, pick, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.True(t, request.Final)
	assert.False(t, request.FinalVerify, "the form warns when nothing else will run")
	require.NotNil(t, run.Final)
	assert.Empty(t, run.Final.Reviewers)
	assert.Equal(t, orchestrate.FinalReviewersFromFinal, run.Final.ReviewersFrom)
	assert.Zero(t, countFinalReviews(fake), "the gate has nothing to run")
}

func TestRunReviewerPermissionsFollowImplementPermissions(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		permissions string
		want        harness.Permissions
	}{
		{name: "edit by default", permissions: "edit", want: harness.Edit},
		{name: "yolo", permissions: "yolo", want: harness.Yolo},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir, cfg := newRunProject(t)
			cfg.Implement.Permissions = tt.permissions
			fake := &fakeHarness{}

			run, output, err := startRun(t, dir, cfg, fake, false)
			require.NoError(t, err, output)
			assert.Equal(t, orchestrate.Done, run.Status)

			fake.mu.Lock()
			defer fake.mu.Unlock()
			require.NotEmpty(t, fake.workerRequests)
			require.NotEmpty(t, fake.reviewerRequests)
			for _, request := range fake.workerRequests {
				assert.Equal(t, tt.want, request.Permissions, "worker")
			}
			for _, request := range fake.reviewerRequests {
				assert.Equal(t, tt.want, request.Permissions, "reviewer")
			}
		})
	}
}

func TestRunTaskCadenceReviewsEachTask(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.ReviewCadence = "task"
	fake := &fakeHarness{}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.Equal(t, 2, fake.reviewerCount(), "each real task gets a review; Docs: none tasks are skipped")

	fake.mu.Lock()
	defer fake.mu.Unlock()
	require.Len(t, fake.reviewerRequests, 2)
	for _, request := range fake.reviewerRequests {
		assert.Equal(t, orchestrate.StepTaskReview, request.Step.Kind)
	}
}

func TestRunPhaseCadenceReviewsWholePhase(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.ReviewCadence = "phase"
	fake := &fakeHarness{}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.Equal(t, 2, fake.reviewerCount(), "one review per phase")

	fake.mu.Lock()
	defer fake.mu.Unlock()
	require.Len(t, fake.reviewerRequests, 2)
	for _, request := range fake.reviewerRequests {
		assert.Equal(t, orchestrate.StepPhaseReview, request.Step.Kind)
	}
	assert.Contains(t, fake.reviewerRequests[0].Prompt, "Phase 1: Storage")
	assert.Contains(t, fake.reviewerRequests[0].Prompt, "- First task")
	assert.NotContains(t, fake.reviewerRequests[0].Prompt, "worker round 1",
		"the prompt carries the packet index, not the patch")
	source := readDesign(t, filepath.Join(
		runWorktree(t, dir), ".good-vibes", "runs", run.ID, "diffs", "review-p1-a1", "source.diff",
	))
	assert.Contains(t, source, "worker round 1", "the phase packet spans its task")
	assert.Contains(t, fake.reviewerRequests[1].Prompt, "Phase 2: API")
	assert.Contains(t, fake.reviewerRequests[1].Prompt, "- Second task")
	assert.Equal(t, "review-session", run.Sessions["reviewer-1-p2"],
		"phase cadence keeps one reviewer conversation per phase")
	for key := range run.Sessions {
		assert.NotContains(t, key, "-t", "phase cadence never stores a task-scoped reviewer session")
	}
}

func TestRunChangeCadenceReviewsOnceAtTheEnd(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.ReviewCadence = config.CadenceChange
	cfg.Implement.Final.Reviewers = nil
	fake := &fakeHarness{}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.Equal(t, 1, fake.reviewerCount(), "only the final review runs")
	assert.Equal(t, 2, fake.workerCount(), "two tasks; no reviewer-driven turn")

	fake.mu.Lock()
	defer fake.mu.Unlock()
	require.Len(t, fake.reviewerRequests, 1)
	assert.Equal(t, orchestrate.StepFinalReview, fake.reviewerRequests[0].Step.Kind)
	assert.Contains(t, fake.reviewerRequests[0].Prompt, "changes/rate-limit-api/design.md",
		"the final reviewer gets the diff packet's index")
	source := readDesign(t, filepath.Join(
		runWorktree(t, dir), ".good-vibes", "runs", run.ID, "diffs", "final-r1", "source.diff",
	))
	assert.Contains(t, source, "First task", "the packet carries the whole change")
	assert.Contains(t, source, "Second task")

	for phase := 1; phase <= 2; phase++ {
		handoff := readDesign(t, filepath.Join(
			runWorktree(t, dir), "changes", runSlug, change.HandoffsDir,
			fmt.Sprintf("phase-%d.md", phase),
		))
		assert.NotContains(t, handoff, "## Reviewer check",
			"under change cadence no reviewer saw the phase")
	}

	require.NotNil(t, run.Final)
	assert.Equal(t, "run", run.Final.ReviewersFrom,
		"the final gate falls back to the run's reviewers")
}

func TestRunPerPhaseCadenceReviewsOnlyThatPhase(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.ReviewCadence = config.CadenceChange
	fake := &fakeHarness{}
	roster := []orchestrate.PhaseLineup{
		{
			Phase:     1,
			PhaseName: "Storage",
			Worker:    orchestrate.Role{Harness: "fake"},
			Reviewers: []orchestrate.Role{{Harness: "fake"}},
			Cadence:   config.CadenceChange,
		},
		{
			Phase:     2,
			PhaseName: "API",
			Worker:    orchestrate.Role{Harness: "fake"},
			Reviewers: []orchestrate.Role{{Harness: "fake"}},
			Cadence:   config.CadencePhase,
		},
	}
	var out strings.Builder
	run, err := orchestrate.Start(context.Background(), orchestrate.Options{
		ProjectDir: dir,
		Config:     cfg,
		Slug:       runSlug,
		Mode:       "careful",
		Roster:     roster,
		Harness: func(string, harness.Options) (harness.Adapter, error) {
			return fake, nil
		},
		Now:    func() time.Time { return fixedNow },
		Stdout: &out,
		Stderr: &out,
	})
	require.NoError(t, err, out.String())
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.Equal(t, 2, fake.reviewerCount(), "phase 2's phase review and the final review")

	fake.mu.Lock()
	defer fake.mu.Unlock()
	require.Len(t, fake.reviewerRequests, 2)
	assert.Equal(t, orchestrate.StepPhaseReview, fake.reviewerRequests[0].Step.Kind)
	assert.Equal(t, orchestrate.StepFinalReview, fake.reviewerRequests[1].Step.Kind)
}

func TestRunChangeCadenceWithoutReviewersSkipsReview(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.ReviewCadence = config.CadenceChange
	cfg.Implement.Reviewers = nil
	cfg.Implement.Final.Reviewers = nil
	fake := &fakeHarness{}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.Zero(t, fake.reviewerCount(), "no phase, task, or final reviewer turns")
	assert.Nil(t, run.Gate)
	assert.Nil(t, run.Final, "no reviewer anywhere means no gate lineup")
}

func TestRunPhaseCadenceIssueFixRound(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.ReviewCadence = "phase"
	fake := &fakeHarness{}
	fake.onReviewer = func(f *fakeHarness, path string) error {
		if f.reviewerCount() == 1 {
			return writeVerdict(path, "changes", "- the phase leaves a gap")
		}
		return nil
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.Equal(t, 3, fake.reviewerCount(), "phase 1 blocks then approves; phase 2 approves")

	fake.mu.Lock()
	defer fake.mu.Unlock()
	var fixes []harness.Request
	for _, request := range fake.workerRequests {
		if request.Step.Kind == orchestrate.StepPhaseFix && request.Step.Phase == 1 {
			fixes = append(fixes, request)
		}
	}
	require.Len(t, fixes, 1, "one phase fix turn")
	assert.Contains(t, fixes[0].Prompt, "the phase leaves a gap")
	assert.Contains(t, fixes[0].Prompt, "First task", "the fix prompt carries the phase task list")
	assert.Contains(t, fixes[0].Prompt, "phase-1-fix.md", "the fix turn writes its own note")

	fixNote := readDesign(t, filepath.Join(
		runWorktree(t, dir), "changes", runSlug, change.HandoffsDir, change.NotesDir,
		change.PhaseFixNoteName(1),
	))
	assert.Contains(t, fixNote, "## Done")

	handoff := readDesign(t, filepath.Join(
		runWorktree(t, dir), "changes", runSlug, change.HandoffsDir, "phase-1.md",
	))
	assert.Contains(t, handoff, "### Phase review fix", "the fix note joins the assembled handoff")

	require.Len(t, run.Checkpoints, 5, "four task checkpoints plus the phase fix")
	fix := run.Checkpoints[2]
	assert.Equal(t, "phase-1-review-2", fix.Name)
	assert.Equal(t, "Fix phase 1 review findings: Phase 1: Storage", fix.Message)
	assert.Equal(t, 1, fix.Phase)
	assert.FileExists(t,
		filepath.Join(dir, ".good-vibes", "runs", run.ID, "verify-p1-review-a2.log"),
		"the phase fix verify keeps its own log")
}

func TestRunWritesPlaceholderForMissingPhaseFixNote(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.ReviewCadence = "phase"
	fake := &fakeHarness{skipPhaseFixNote: true}
	fake.onReviewer = func(f *fakeHarness, path string) error {
		if f.reviewerCount() == 1 {
			return writeVerdict(path, "changes", "- the phase leaves a gap")
		}
		return nil
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.Contains(t, output,
		"warning: phase 1 review fix wrote no notes; writing a placeholder")

	fixNote := readDesign(t, filepath.Join(
		runWorktree(t, dir), "changes", runSlug, change.HandoffsDir, change.NotesDir,
		change.PhaseFixNoteName(1),
	))
	assert.Contains(t, fixNote, change.PlaceholderNoteDone)

	handoff := readDesign(t, filepath.Join(
		runWorktree(t, dir), "changes", runSlug, change.HandoffsDir, "phase-1.md",
	))
	assert.Contains(t, handoff, "### Phase review fix")
	assert.Contains(t, handoff, change.PlaceholderNoteDone, "the placeholder fills the fix entry")
}

func TestRunPhaseReviewStopsAtMaxRoundsAndResumesAtFix(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.ReviewCadence = "phase"
	cfg.Implement.MaxRounds = 1
	fake := &fakeHarness{}
	fake.onReviewer = func(_ *fakeHarness, path string) error {
		return writeVerdict(path, "changes", "- the phase leaves a gap")
	}

	stopped, output, err := startRun(t, dir, cfg, fake, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	require.NotNil(t, stopped)
	assert.Equal(t, orchestrate.Stopped, stopped.Status)
	assert.Contains(t, stopped.StopReason, "max rounds")
	assert.True(t, stopped.PhaseReview, "the run remembers the pending phase review")
	assert.Equal(t, 2, stopped.Round, "the next attempt would be the phase fix round")
	assert.Equal(t, 1, fake.workerCount(), "no handoff or fix turn ran yet")

	resumed, resumedFake := resumeWithRoles(t, dir, cfg, stopped.ID, nil)
	assert.Equal(t, orchestrate.Done, resumed.Status)
	require.NotEmpty(t, resumedFake.workerRequests)
	assert.Equal(t,
		orchestrate.StepPhaseFix, resumedFake.workerRequests[0].Step.Kind,
		"the resume starts at the phase fix turn",
	)
	assert.Contains(t, resumedFake.workerRequests[0].Prompt, "the phase leaves a gap",
		"the fix turn reads the saved findings")
	for _, request := range resumedFake.workerRequests {
		assert.False(t, request.Step.Kind == orchestrate.StepTask && request.Step.Task == 1,
			"the resume does not repeat an approved task")
	}
}

// TestRunRejectsBadPromptBeforeWorktree pins the setup order: a reviewer
// override that fails the .Context guard stops a fresh run before it creates a
// branch, a worktree, or a copied change, so the fix leaves no leftover state.
func TestRunRejectsBadPromptBeforeWorktree(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	template := filepath.Join(dir, "reviewer.md")
	require.NoError(t, fsx.WriteFile(template, []byte("Review the diff.\n")))
	cfg.Implement.Prompts.Reviewer = template
	cfg.Implement.ReviewContext = []string{"@default"}

	_, output, err := startRun(t, dir, cfg, &fakeHarness{}, false)
	require.Error(t, err, output)
	assert.Contains(t, err.Error(), ".Context")
	assert.NoDirExists(t, filepath.Join(dir, ".good-vibes", "worktrees", runSlug))

	branch := cfg.Change.BranchPrefix + runSlug
	//nolint:gosec // test helper with fixed arguments
	cmd := exec.CommandContext(t.Context(), "git", "rev-parse", "--verify", "--quiet", "refs/heads/"+branch)
	cmd.Dir = dir
	assert.Error(t, cmd.Run(), "the run branch is not created")
}

func TestRunIncludesReviewContext(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	require.NoError(t, fsx.WriteFile(
		filepath.Join(dir, "standards.md"),
		[]byte("# Universal rules\n\nName the rule in every finding.\n"),
	))
	cfg.Implement.ReviewContext = []string{"standards.md"}
	fake := &fakeHarness{}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)

	fake.mu.Lock()
	defer fake.mu.Unlock()
	require.NotEmpty(t, fake.reviewerRequests)
	taskReviews := 0
	handoffReviews := 0
	for _, req := range fake.reviewerRequests {
		assert.Contains(t, req.Prompt, "Name the rule in every finding.")
		if req.Step.Kind == orchestrate.StepHandoffReview {
			handoffReviews++
		} else {
			taskReviews++
		}
	}
	assert.Positive(t, taskReviews)
	assert.Zero(t, handoffReviews, "task-scoped runs skip handoff reviews")
}

// TestRunReloadsRootRulesFromReusedBranch pins the setup reload: reusing an
// existing run branch moves the base to its head, and a root REVIEW.md that only
// that head holds joins the review stack.
func TestRunReloadsRootRulesFromReusedBranch(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	branch := cfg.Change.BranchPrefix + runSlug
	baseBranch := gitOutput(t, dir, "rev-parse", "--abbrev-ref", "HEAD")
	gitRun(t, dir, "checkout", "-q", "-b", branch)
	require.NoError(t, fsx.WriteFile(
		filepath.Join(dir, "REVIEW.md"),
		[]byte("Reused branch rule.\n"),
	))
	gitRun(t, dir, "add", "-A")
	gitRun(t, dir, "commit", "-q", "-m", "add root review rules")
	head := gitOutput(t, dir, "rev-parse", "HEAD")
	gitRun(t, dir, "checkout", "-q", baseBranch)

	fake := &fakeHarness{}
	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.Equal(t, head, run.Base, "the reused branch head is the run base")

	fake.mu.Lock()
	defer fake.mu.Unlock()
	require.NotEmpty(t, fake.reviewerRequests)
	for _, req := range fake.reviewerRequests {
		assert.Contains(t, req.System+"\n"+req.Prompt, "Reused branch rule.",
			"the review stack comes from the reused branch head")
	}
}

// TestRunReusedBranchChecksRulesGuard pins the reload guard: a reviewer
// override that loaded on the starting base fails when the reused branch head
// holds a nested REVIEW.md, before the change copy lands.
func TestRunReusedBranchChecksRulesGuard(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.ReviewContext = []string{}

	branch := cfg.Change.BranchPrefix + runSlug
	baseBranch := gitOutput(t, dir, "rev-parse", "--abbrev-ref", "HEAD")
	gitRun(t, dir, "checkout", "-q", "-b", branch)
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "internal", "a"), 0o750))
	require.NoError(t, fsx.WriteFile(
		filepath.Join(dir, "internal", "a", "REVIEW.md"),
		[]byte("A rule.\n"),
	))
	gitRun(t, dir, "add", "-A")
	gitRun(t, dir, "commit", "-q", "-m", "add nested review rules")
	gitRun(t, dir, "checkout", "-q", baseBranch)

	template := filepath.Join(dir, "reviewer.md")
	require.NoError(t, fsx.WriteFile(template, []byte("Review the diff.\n")))
	cfg.Implement.Prompts.Reviewer = template

	// A marker the change copy would bring into the worktree. The guard must
	// stop the run before that copy runs.
	marker := filepath.Join(dir, "changes", runSlug, "copy-marker.txt")
	require.NoError(t, fsx.WriteFile(marker, []byte("copied\n")))

	_, output, err := startRun(t, dir, cfg, &fakeHarness{}, false)
	require.Error(t, err, output)
	assert.Contains(t, err.Error(), "implement.prompts.reviewer")
	assert.Contains(t, err.Error(), "internal/a/REVIEW.md")
	assert.Contains(t, err.Error(), ".Rules")
	assert.NoFileExists(t, filepath.Join(runWorktree(t, dir), "changes", runSlug, "copy-marker.txt"),
		"the guard trips before the change copy")
}

// handoffReviewCount counts the reviewer turns that checked a phase handoff.
func handoffReviewCount(fake *fakeHarness) int {
	fake.mu.Lock()
	defer fake.mu.Unlock()
	count := 0
	for _, request := range fake.reviewerRequests {
		if request.Step.Kind == orchestrate.StepHandoffReview {
			count++
		}
	}
	return count
}

func TestRunHandoffReviewCriteria(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		// session is implement.reviewer_session.
		session string
		// reviewers is the lineup size; two real tasks each get a review.
		reviewers []string
		// wantHandoffs is the expected number of phase handoff reviews.
		wantHandoffs int
	}{
		{name: "task-scoped", session: "task", reviewers: []string{"top"}},
		{name: "phase-scoped", session: "phase", reviewers: []string{"top"}, wantHandoffs: 2},
		{
			name:      "task-scoped with two reviewers",
			session:   "task",
			reviewers: []string{"top", "mid"},
		},
		{
			name:         "phase-scoped with two reviewers",
			session:      "phase",
			reviewers:    []string{"top", "mid"},
			wantHandoffs: 4,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dir, cfg := newRunProject(t)
			cfg.Implement.ReviewerSession = tc.session
			cfg.Implement.Reviewers = tc.reviewers
			fake := &fakeHarness{}

			run, output, err := startRun(t, dir, cfg, fake, false)
			require.NoError(t, err, output)
			require.Equal(t, orchestrate.Done, run.Status)

			handoffs := handoffReviewCount(fake)
			assert.Equal(t, tc.wantHandoffs, handoffs)
			assert.Equal(
				t,
				2*len(tc.reviewers),
				fake.reviewerCount()-handoffs,
				"every real task still gets a review",
			)

			handoff := readDesign(t, filepath.Join(
				runWorktree(t, dir), "changes", runSlug, "handoffs", "phase-2.md",
			))
			assert.Contains(t, handoff, "## Run log")
			if tc.wantHandoffs > 0 {
				assert.Contains(t, handoff, "## Reviewer check")
			} else {
				assert.NotContains(t, handoff, "## Reviewer check")
			}
		})
	}
}

const skipTaskDesign = `# Design: Rate limit the API

## Context

Traffic is uneven.

## Approach

Count per key.

## Verification

Integration test with Redis.

## Risks

Limits can be too tight.

## TODO

### Phase 1: Storage

- [ ] Add code
- [ ] Add tests
- [ ] Docs: none (test)
`

const skipPhaseDesign = `# Design: Rate limit the API

## Context

Traffic is uneven.

## Approach

Count per key.

## Verification

Integration test with Redis.

## Risks

Limits can be too tight.

## TODO

### Phase 1: Storage

- [ ] Add code
- [ ] Docs: none (test)

### Phase 2: Follow-up

- [ ] Add tests
- [ ] Docs: none (test)
`

// useMainDesign replaces and commits the change's design before a run copies it
// into the worktree, so the copy itself is not part of the first diff.
func useMainDesign(t *testing.T, dir, design string) {
	t.Helper()
	require.NoError(t, fsx.WriteFile(
		filepath.Join(dir, "changes", runSlug, "design.md"),
		[]byte(design),
	))
	gitRun(t, dir, "add", "-A")
	gitRun(t, dir, "commit", "-q", "-m", "design for review skip")
}

// writeSkipWorker writes one code file for every task that is not "Add tests"
// and the given change for the test task.
func writeSkipWorker(t *testing.T, path, content string) func(*fakeHarness, harness.Request) error {
	t.Helper()
	return func(_ *fakeHarness, req harness.Request) error {
		if req.Step.Kind == orchestrate.StepHandoff {
			return nil
		}
		if req.Step.Task == 2 {
			return fsx.WriteFile(filepath.Join(req.Dir, path), []byte(content))
		}
		return fsx.WriteFile(
			filepath.Join(req.Dir, "internal/store/store.go"),
			[]byte("package store\n"),
		)
	}
}

// TestRunSkipsTaskReviewForTestsAndDocs checks task cadence: a diff that only
// touches tests or docs approves without a reviewer turn.
func TestRunSkipsTaskReviewForTestsAndDocs(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		path    string
		content string
	}{
		{name: "test file", path: "internal/store/store_test.go", content: "package store\n"},
		{name: "test directory", path: "test/harness.go", content: "package test\n"},
		{name: "docs", path: "docs/concepts/skip.md", content: "# Skip\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dir, cfg := newRunProject(t)
			cfg.Implement.ReviewCadence = "task"
			useMainDesign(t, dir, skipTaskDesign)
			fake := &fakeHarness{skipWorkWrite: true}
			fake.onWorker = writeSkipWorker(t, tc.path, tc.content)

			run, output, err := startRun(t, dir, cfg, fake, false)
			require.NoError(t, err, output)
			assert.Equal(t, orchestrate.Done, run.Status)
			assert.Equal(t, 1, fake.reviewerCount(), "only the code task gets a review")
			assert.Contains(t, output, "review skipped: tests and docs only")

			fake.mu.Lock()
			defer fake.mu.Unlock()
			for _, request := range fake.reviewerRequests {
				assert.NotEqual(t, 2, request.Step.Task)
			}
		})
	}
}

// TestRunReviewsMixedDiff checks that one code file keeps the review.
func TestRunReviewsMixedDiff(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.ReviewCadence = "task"
	useMainDesign(t, dir, skipTaskDesign)
	fake := &fakeHarness{skipWorkWrite: true}
	fake.onWorker = func(_ *fakeHarness, req harness.Request) error {
		if req.Step.Kind == orchestrate.StepHandoff {
			return nil
		}
		if req.Step.Task == 2 {
			if err := fsx.WriteFile(
				filepath.Join(req.Dir, "internal/store/store_test.go"),
				[]byte("package store\n"),
			); err != nil {
				return err
			}
			return fsx.WriteFile(
				filepath.Join(req.Dir, "internal/store/mixed.go"),
				[]byte("package store\n"),
			)
		}
		return fsx.WriteFile(
			filepath.Join(req.Dir, "internal/store/store.go"),
			[]byte("package store\n"),
		)
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.Equal(t, 2, fake.reviewerCount(), "the mixed diff still gets a review")
	assert.NotContains(t, output, "review skipped")
}

// TestRunSkipsPhaseReviewForTestsAndDocs checks phase cadence: a phase diff
// that only touches tests or docs approves without a reviewer turn.
func TestRunSkipsPhaseReviewForTestsAndDocs(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		path    string
		content string
	}{
		{name: "test file", path: "internal/store/store_test.go", content: "package store\n"},
		{name: "docs", path: "docs/concepts/skip.md", content: "# Skip\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dir, cfg := newRunProject(t)
			cfg.Implement.ReviewCadence = "phase"
			useMainDesign(t, dir, skipPhaseDesign)
			fake := &fakeHarness{skipWorkWrite: true}
			fake.onWorker = writeSkipWorker(t, tc.path, tc.content)

			run, output, err := startRun(t, dir, cfg, fake, false)
			require.NoError(t, err, output)
			assert.Equal(t, orchestrate.Done, run.Status)
			assert.Equal(t, 1, fake.reviewerCount(), "only the code phase gets a review")
			assert.Contains(t, output, "review skipped: tests and docs only")

			fake.mu.Lock()
			defer fake.mu.Unlock()
			for _, request := range fake.reviewerRequests {
				assert.NotEqual(t, 2, request.Step.Phase)
			}
		})
	}
}

// TestRunFirstReviewIssueFlow drives the default run once with the first review
// rejected, then checks the three facets its former tests each asserted after
// that same run: that an issue forces a fix round, and that worker and reviewer
// sessions are scoped to one task.
func TestRunFirstReviewIssueFlow(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	fake := &fakeHarness{}
	first := true
	fake.onReviewer = func(_ *fakeHarness, path string) error {
		if !first {
			return nil
		}
		first = false
		return writeVerdict(path, "changes", "- the first attempt is wrong")
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	require.Equal(t, orchestrate.Done, run.Status)

	t.Run("TestRunIssueThenApprove", func(t *testing.T) {
		t.Parallel()
		assert.GreaterOrEqual(t, fake.workerCount(), 3, "the first task runs twice, plus the other task")
	})

	t.Run("TestRunWorkerSessionsAreTaskScoped", func(t *testing.T) {
		t.Parallel()
		var task1 []*harness.Request
		var task3 *harness.Request
		for i := range fake.workerRequests {
			request := &fake.workerRequests[i]
			switch {
			case request.Step.Kind == orchestrate.StepTask && request.Step.Task == 1:
				task1 = append(task1, request)
			case request.Step.Kind == orchestrate.StepTask && request.Step.Task == 3:
				task3 = request
			}
		}
		require.Len(t, task1, 2, "task 1 ran a fix round")
		require.NotNil(t, task3, "phase 2 ran a worker turn")

		assert.Empty(t, task1[0].Session, "the first worker turn starts the conversation")
		assert.Contains(t, task1[0].Prompt, "## Design")

		assert.NotEmpty(t, task1[1].Session, "a fix round reuses the task's conversation")
		assert.NotContains(t, task1[1].Prompt, "## Proposal")
		assert.NotContains(t, task1[1].Prompt, "## Design")
		assert.NotContains(t, task1[1].Prompt, "## TODO", "the live session already holds the plan")

		assert.Empty(t, task3.Session, "the next task starts a fresh worker conversation")
		assert.Contains(t, task3.Prompt, "## Design")
		assert.NotContains(t, task3.Prompt, "## Proposal")
		assert.Contains(t, task3.Prompt, "## TODO", "a fresh session gets the whole plan")

		// The inlined handoff keeps its own level-two headings, so read to the end.
		_, latest, ok := strings.Cut(task3.Prompt, "\n## Latest handoff\n")
		require.True(t, ok, "the next phase gets the previous handoff")
		assert.Contains(t, latest, "Build on the work.")
		assert.NotContains(t, latest, "Work landed.", "the Done audit trail stays out")
		assert.NotContains(t, latest, "Run log")
	})

	t.Run("TestRunReviewerSessionsAreTaskScoped", func(t *testing.T) {
		t.Parallel()
		var firstRound, secondRound, secondTask *harness.Request
		for i := range fake.reviewerRequests {
			request := &fake.reviewerRequests[i]
			switch {
			case request.Step.Kind == orchestrate.StepTaskReview && request.Step.Task == 1:
				if firstRound == nil {
					firstRound = request
				} else {
					secondRound = request
				}
			case request.Step.Kind == orchestrate.StepTaskReview && request.Step.Task == 3:
				secondTask = request
			}
		}
		require.NotNil(t, firstRound, "the first task ran a review")
		require.NotNil(t, secondRound, "the second round of the first task ran a review")
		require.NotNil(t, secondTask, "the second task ran a review")

		assert.Empty(t, firstRound.Session, "the first review starts the task's conversation")
		assert.NotContains(t, firstRound.Prompt, "## Proposal", "the design is the contract")
		assert.Contains(t, firstRound.Prompt, "## Design")
		assert.NotContains(t, firstRound.Prompt, "## TODO")

		assert.NotEmpty(t, secondRound.Session, "the next round reuses the task's conversation")
		assert.NotContains(t, secondRound.Prompt, "## Proposal")
		assert.NotContains(t, secondRound.Prompt, "## Design")

		assert.Empty(t, secondTask.Session, "a new task starts a fresh reviewer conversation")
		assert.NotContains(t, secondTask.Prompt, "## Proposal")
		assert.Contains(t, secondTask.Prompt, "## Design")
	})
}

// TestRunResumeAtHandoffClearsPending checks that a run saved mid-handoff by an
// older binary assembles the handoff without a worker turn.
func TestRunResumeAtHandoffClearsPending(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	fake := &fakeHarness{}
	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	require.Equal(t, orchestrate.Done, run.Status)

	handoffPath := filepath.Join(runWorktree(t, dir), "changes", runSlug, change.HandoffsDir, "phase-1.md")
	require.NoError(t, os.Remove(handoffPath))
	rewindToPhaseEnd(t, dir, run.ID, 1, 2, "worker")

	resumedFake := &fakeHarness{}
	resumed, resumedOutput, err := resumeRun(t, dir, cfg, resumedFake, run.ID)
	require.NoError(t, err, resumedOutput)
	assert.Equal(t, orchestrate.Done, resumed.Status)
	assert.Zero(t, resumedFake.workerCount(), "the handoff runs no worker turn")
	assert.Empty(t, resumed.Pending, "the stale handoff turn marker is gone")

	handoff := readDesign(t, handoffPath)
	assert.Contains(t, handoff, "Work landed for Task 1.", "the handoff is assembled from the task note")
	assert.Contains(t, handoff, "## Files touched")
	assert.Contains(t, handoff, "## Run log")
}

// TestRunResumeKeepsOldHandoff checks that an old worker-written handoff
// survives when the phase has no notes, gaining only the missing sections.
func TestRunResumeKeepsOldHandoff(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	fake := &fakeHarness{}
	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	require.Equal(t, orchestrate.Done, run.Status)

	changeDir := filepath.Join(runWorktree(t, dir), "changes", runSlug, change.HandoffsDir)
	require.NoError(t, os.RemoveAll(filepath.Join(changeDir, change.NotesDir)))
	old := "# Phase 1: Storage\n\n## Done\n\nWork landed.\n\n## Next-phase notes\n\nBuild on the work.\n"
	require.NoError(t, fsx.WriteFile(filepath.Join(changeDir, "phase-1.md"), []byte(old)))
	rewindToPhaseEnd(t, dir, run.ID, 1, 2, "")

	resumedFake := &fakeHarness{}
	resumed, resumedOutput, err := resumeRun(t, dir, cfg, resumedFake, run.ID)
	require.NoError(t, err, resumedOutput)
	assert.Equal(t, orchestrate.Done, resumed.Status)
	assert.Zero(t, resumedFake.workerCount(), "the kept handoff runs no worker turn")

	handoff := readDesign(t, filepath.Join(changeDir, "phase-1.md"))
	assert.Contains(t, handoff, "Work landed.", "the old handoff survives")
	assert.Contains(t, handoff, "Build on the work.")
	assert.Contains(t, handoff, "## Files touched", "the binary adds the section the old handoff lacks")
	assert.Contains(t, handoff, "## Run log")
}

// TestRunResumeRebuildsAllDocsNoneHandoff checks that a phase with only
// Docs: none tasks rebuilds the binary's assembled handoff on resume instead of
// keeping it, so the run log and reviewer check are not appended twice.
func TestRunResumeRebuildsAllDocsNoneHandoff(t *testing.T) {
	t.Parallel()
	design := `# Design: Rate limit the API

## Context

Traffic is uneven.

## Approach

Count per key.

## Verification

Integration test with Redis.

## Risks

Limits can be too tight.

## TODO

### Phase 1: Docs only

- [ ] Docs: none (test)
- [ ] Docs: none (other)
`
	dir, cfg := newRunProjectWithDesign(t, design)
	cfg.Implement.ReviewerSession = "phase"
	fake := &fakeHarness{}
	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	require.Equal(t, orchestrate.Done, run.Status)

	handoffPath := filepath.Join(runWorktree(t, dir), "changes", runSlug, change.HandoffsDir, "phase-1.md")
	handoff := readDesign(t, handoffPath)
	require.Equal(t, 1, strings.Count(handoff, "## Run log"), handoff)
	require.Equal(t, 1, strings.Count(handoff, "## Reviewer check"), handoff)

	rewindToPhaseEnd(t, dir, run.ID, 1, 3, "")

	resumedFake := &fakeHarness{}
	resumed, resumedOutput, err := resumeRun(t, dir, cfg, resumedFake, run.ID)
	require.NoError(t, err, resumedOutput)
	assert.Equal(t, orchestrate.Done, resumed.Status)
	assert.Zero(t, resumedFake.workerCount(), "the handoff runs no worker turn")

	rebuilt := readDesign(t, handoffPath)
	assert.Contains(t, rebuilt, "### Task 1: Docs: none (test)", "the assembled file is rebuilt")
	assert.Contains(t, rebuilt, "No worker turn.")
	assert.Equal(t, 1, strings.Count(rebuilt, "## Run log"), "the run log is not stacked")
	assert.Equal(t, 1, strings.Count(rebuilt, "## Reviewer check"), "the reviewer check is not stacked")
}

// rewindToPhaseEnd saves a finished run as stopped just past its last task, so
// a resume starts at the phase end.
func rewindToPhaseEnd(t *testing.T, dir, id string, phase, task int, pending string) {
	t.Helper()
	store := orchestrate.NewStore(dir)
	run, err := store.Load(id)
	require.NoError(t, err)
	run.Status = orchestrate.Stopped
	run.StopReason = "stopped before the handoff"
	run.Phase = phase
	run.Task = task
	run.Pending = pending
	run.Round = 1
	run.Step = orchestrate.StepHandoff
	require.NoError(t, store.Save(run))
}

func TestRunApproveWithIssueBlocksApproval(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	reviews := 0
	fake := &fakeHarness{}
	fake.onReviewer = func(_ *fakeHarness, path string) error {
		reviews++
		if reviews == 1 {
			return writeVerdict(path, "approve", "- rename the helper")
		}
		return nil
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.Equal(t, 3, fake.workerCount(), "an issue adds a fix round even with verdict approve")
}

func TestRunReportsProgressAndDone(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	fake := &fakeHarness{}
	display := &fakeDisplay{}

	run, output, err := startRun(t, dir, cfg, fake, false, display)
	require.NoError(t, err, output)
	require.Equal(t, orchestrate.Done, run.Status)

	require.NotEmpty(t, display.progress)
	for _, event := range display.progress {
		assert.Equal(t, runSlug, event.Change)
		assert.Equal(t, run.ID, event.Run)
		assert.Equal(t, "careful", event.Mode)
	}
	require.Len(t, display.done, 1)
	assert.Equal(t, runSlug, display.done[0].Change)
	assert.Empty(t, display.stopped)
}

func TestRunStopsAtMaxRounds(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.MaxRounds = 2
	fake := &fakeHarness{}
	fake.onReviewer = func(_ *fakeHarness, path string) error {
		return writeVerdict(path, "changes", "- never good enough")
	}
	display := &fakeDisplay{}
	var out strings.Builder
	run, err := orchestrate.Start(context.Background(), orchestrate.Options{
		ProjectDir: dir,
		Config:     cfg,
		Slug:       runSlug,
		Mode:       "careful",
		Harness: func(string, harness.Options) (harness.Adapter, error) {
			return fake, nil
		},
		Now:     func() time.Time { return fixedNow },
		Display: display,
		Stdout:  &out,
	})
	require.ErrorIs(t, err, orchestrate.ErrStopped)
	require.NotNil(t, run)
	assert.Equal(t, orchestrate.Stopped, run.Status)
	assert.Contains(t, run.StopReason, "max rounds")
	assert.Equal(t, 2, fake.workerCount())

	require.Len(t, display.stopped, 1)
	assert.Contains(t, display.stopped[0], "max rounds")
	assert.Empty(t, display.done)

	stored, loadErr := orchestrate.NewStore(dir).Latest(runSlug)
	require.NoError(t, loadErr)
	assert.Equal(t, orchestrate.Stopped, stored.Status)
	assert.Equal(t, 3, stored.Round, "the next attempt would be round 3")
}

func TestRunVerifyFailureSendsFeedback(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.Verify = gateConfig("test -f pass.txt")
	fake := &fakeHarness{}
	fake.onWorker = func(f *fakeHarness, req harness.Request) error {
		if req.Step.Kind == orchestrate.StepHandoff || f.workerCount() < 2 {
			return nil
		}
		return fsx.WriteFile(filepath.Join(req.Dir, "pass.txt"), []byte("ok\n"))
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.GreaterOrEqual(t, fake.workerCount(), 3)
	assert.Equal(t, orchestrate.StepTask, fake.workerRequests[1].Step.Kind,
		"the live session got a task-gate fix prompt")
	assert.Contains(t, fake.workerRequests[1].Prompt, "Before you end your turn, re-run each failing check")
	assert.NotContains(t, fake.workerRequests[1].Prompt, "## Phase 1:", "the short prompt skips the phase list")
	assert.Empty(t, fake.workerRequests[0].Session)
	assert.Equal(t, "worker-session", fake.workerRequests[1].Session, "a verify fix round keeps the task's session")

	feedback := readDesign(
		t,
		filepath.Join(dir, ".good-vibes", "runs", run.ID, "verify-p1-t1-a1.log"),
	)
	assert.Contains(t, feedback, "$ test -f pass.txt")

	stored, loadErr := orchestrate.NewStore(dir).Latest(runSlug)
	require.NoError(t, loadErr)
	assert.Equal(t, "passed", stored.Verify)

	require.NotEmpty(t, fake.reviewerRequests)
	foundSummary := false
	for _, request := range fake.reviewerRequests {
		assert.NotContains(t, request.Prompt, "# Verify gate", "reviewers do not get the raw log")
		if strings.Contains(request.Prompt, "verify passed:") {
			foundSummary = true
		}
	}
	assert.True(t, foundSummary, "reviewers get the verify summary")
}

func TestRunVerifySkipsChecksWithNoMatchingChanges(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.Verify = config.VerifyConfig{
		MaxFails: 5,
		Checks: []config.CheckConfig{
			{Name: "go", Run: "false", Paths: []string{"**/*.go"}},
			{Name: "always", Run: "true"},
		},
	}
	fake := &fakeHarness{}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.Equal(t, "passed", run.Verify)

	logBody := readDesign(
		t,
		filepath.Join(dir, ".good-vibes", "runs", run.ID, "verify-p1-t1-a1.log"),
	)
	assert.Contains(t, logBody, "### go (skipped)")
	assert.Contains(t, logBody, "### always (passed")
}

func TestRunVerifyLogsAreNamedByStep(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	fake := &fakeHarness{}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)

	runDir := filepath.Join(dir, ".good-vibes", "runs", run.ID)
	entries, readErr := os.ReadDir(runDir)
	require.NoError(t, readErr)
	names := make(map[string]bool)
	for _, entry := range entries {
		names[entry.Name()] = true
	}
	assert.True(t, names["verify-p1-t1-a1.log"], "the first task's verify log is kept")
	assert.True(t, names["verify-p2-t3-a1.log"], "the next phase's verify log is kept")
	assert.False(t, names["verify-a1.log"], "the unsuffixed name is gone")
}

func TestRunGateFailuresDoNotSpendRounds(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.MaxRounds = 1
	cfg.Implement.Verify = gateConfig("test -f pass.txt")
	turns := 0
	fake := &fakeHarness{}
	fake.onWorker = func(_ *fakeHarness, req harness.Request) error {
		if req.Step.Kind == orchestrate.StepHandoff {
			return nil
		}
		turns++
		if turns < 3 {
			return nil
		}
		return fsx.WriteFile(filepath.Join(req.Dir, "pass.txt"), []byte("ok\n"))
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.Equal(t, 1, run.Round, "two gate failures spend no review rounds")

	names := runLogNames(t, dir, run)
	for _, name := range []string{
		"worker-p1-t1-a1.log", "worker-p1-t1-a2.log", "worker-p1-t1-a3.log",
		"verify-p1-t1-a1.log", "verify-p1-t1-a2.log", "verify-p1-t1-a3.log",
	} {
		assert.Contains(t, names, name)
	}

	handoff := readDesign(t, filepath.Join(
		runWorktree(t, dir), "changes", runSlug, "handoffs", "phase-1.md",
	))
	assert.Contains(t, handoff, "Rounds used: 1 of 1; verify failures: 2",
		"the handoff keeps the phase's cumulative gate failures")
}

func TestRunReviewIssueResetsVerifyFailures(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.MaxRounds = 3
	cfg.Implement.Verify = gateConfig("test -f pass.txt")
	turns := 0
	reviews := 0
	blockedRound, blockedFails := 0, 0
	fake := &fakeHarness{}
	fake.onWorker = func(_ *fakeHarness, req harness.Request) error {
		if req.Step.Kind == orchestrate.StepHandoff {
			return nil
		}
		turns++
		if turns == 4 {
			// The issue's save has landed; the gate budget must be fresh
			// before the next worker turn starts.
			stored, err := orchestrate.NewStore(dir).Latest(runSlug)
			if err != nil {
				return err
			}
			blockedRound, blockedFails = stored.Round, stored.VerifyFails
		}
		if turns < 3 {
			return nil
		}
		return fsx.WriteFile(filepath.Join(req.Dir, "pass.txt"), []byte("ok\n"))
	}
	fake.onReviewer = func(_ *fakeHarness, path string) error {
		if !strings.Contains(path, "review-t1-") {
			return nil
		}
		reviews++
		if reviews == 1 {
			return writeVerdict(path, "changes", "- try again")
		}
		return nil
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.Equal(t, 2, reviews, "the issue and the approving review")
	assert.Equal(t, 2, blockedRound, "the issue spent one review round")
	assert.Equal(t, 0, blockedFails, "a review round gives the gate a fresh budget")

	names := runLogNames(t, dir, run)
	assert.Contains(t, names, "worker-p1-t1-a4.log")
	assert.Contains(t, names, "verify-p1-t1-a4.log")
}

// TestRunTurnFailureSkipsVerify pins that a failed turn stops the round before
// verify runs, so a missing done file can never let checks pass over unfinished
// work.
func TestRunTurnFailureSkipsVerify(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.Verify = gateConfig("true")
	fake := &fakeHarness{}
	fake.onWorker = func(_ *fakeHarness, req harness.Request) error {
		if req.Step.Kind != orchestrate.StepTask {
			return nil
		}
		return errors.New(
			"turn ended without a done file: agent never wrote turns/worker-p1-t1-a1.done after 5 nudges",
		)
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	assert.Contains(t, run.StopReason, "turn ended without a done file")
	assert.Equal(t, orchestrate.Stopped, run.Status)
	assert.Zero(t, run.VerifyFails)
	assert.Equal(t, 1, fake.workerCount())
	assert.NotContains(t, runLogNames(t, dir, run), "verify-p1-t1-a1.log",
		"verify never runs after a failed turn")
}

func TestRunStopsWhenVerifyFailsRunOut(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.Verify = gateConfig("false")
	cfg.Implement.Verify.MaxFails = 2
	fake := &fakeHarness{}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	assert.Contains(t, run.StopReason, "verify failed 3 times in a row for task 1: check-1")
	assert.Equal(t, orchestrate.Stopped, run.Status)
	assert.Equal(t, 1, run.Round, "gate failures spend no review rounds")
	assert.Equal(t, 3, run.VerifyFails)
	assert.Equal(t, 3, fake.workerCount(), "three worker turns, then the stop")

	// A resume gets a fresh failure budget and continues the same task.
	cfg.Implement.Verify = gateConfig("true")
	resuming := &fakeHarness{}
	run, output, err = startRun(t, dir, cfg, resuming, true)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.Zero(t, run.VerifyFails)
}

func TestRunResumeKeepsSavedVerifyBudget(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.Verify = gateConfig("false")
	cfg.Implement.Verify.MaxFails = 1
	fake := &fakeHarness{}

	stopped, output, err := startRun(t, dir, cfg, fake, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	assert.Contains(t, stopped.StopReason, "verify failed 2 times in a row for task 1")
	assert.Equal(t, 1, stopped.Settings.VerifyMaxFails, "a new run saves the verify budget")

	// A config edit does not raise the budget of a resumed run.
	cfg.Implement.Verify = gateConfig("false")
	cfg.Implement.Verify.MaxFails = 5
	resuming := &fakeHarness{}
	resumed, output, err := startRun(t, dir, cfg, resuming, true)
	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	assert.Contains(t, resumed.StopReason, "verify failed 2 times in a row for task 1",
		"the resume stops on the saved budget")
	assert.Equal(t, 2, resumed.VerifyFails)
}

func TestRunStopsOnRepeatedVerifyFailure(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.Verify = gateConfig("false")
	cfg.Implement.Verify.MaxFails = 5
	fake := &fakeHarness{}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	assert.Contains(t, run.StopReason, "the same verify failure came back 3 times for task 1: check-1")
	assert.Equal(t, 3, run.VerifyFails)
	assert.Equal(t, 3, run.Repeats)
	assert.Equal(t, 3, fake.workerCount(), "the repeat stop beats the larger max_fails budget")
}

func TestRunPhaseFixStopsOnRepeatedVerifyFailure(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.ReviewCadence = "phase"
	cfg.Implement.MaxRounds = 3
	cfg.Implement.Verify = gateConfig("test -f phase-ok")
	fake := &fakeHarness{}
	fake.onWorker = func(_ *fakeHarness, req harness.Request) error {
		if req.Step.Kind == orchestrate.StepHandoff {
			return nil
		}
		if req.Step.Kind == orchestrate.StepPhaseFix && req.Step.Phase == 1 {
			_ = os.Remove(filepath.Join(req.Dir, "phase-ok"))
			return nil
		}
		return fsx.WriteFile(filepath.Join(req.Dir, "phase-ok"), []byte("ok\n"))
	}
	fake.onReviewer = func(_ *fakeHarness, path string) error {
		if strings.Contains(path, "review-p1-") {
			return writeVerdict(path, "changes", "- the phase leaves a gap")
		}
		return nil
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	assert.Contains(t, run.StopReason, "the same verify failure came back 3 times for phase 1")
	assert.Equal(t, 2, run.Round, "the phase issue spent one round")
	assert.Equal(t, 3, run.VerifyFails)
}

func TestRunResetsTicksAndCommits(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	base := gitOutput(t, dir, "rev-parse", "HEAD")
	fake := &fakeHarness{}
	fake.onWorker = func(_ *fakeHarness, req harness.Request) error {
		if req.Step.Kind == orchestrate.StepHandoff {
			return nil
		}
		designPath := filepath.Join(req.Dir, "changes", runSlug, "design.md")
		body := readDesign(t, designPath)
		body = strings.Replace(body, "- [ ] Docs: none (test)", "- [x] Docs: none (test)", 1)
		if err := fsx.WriteFile(designPath, []byte(body)); err != nil {
			return err
		}
		gitRun(t, req.Dir, "add", "-A")
		gitRun(t, req.Dir, "commit", "-q", "-m", "agent commit")
		return nil
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.Contains(t, output, "reset 1 checkbox")
	assert.Contains(t, output, "reset to")

	head := gitOutput(t, runWorktree(t, dir), "rev-parse", "HEAD")
	assert.Equal(t, base, head, "the binary refuses agent commits")
	assert.FileExists(t, filepath.Join(runWorktree(t, dir), "work.txt"), "the work itself survives the reset")
}

func TestRunStopsAndResumes(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	failing := &fakeHarness{onWorker: func(*fakeHarness, harness.Request) error {
		return errors.New("boom")
	}}
	run, output, err := startRun(t, dir, cfg, failing, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	require.NotNil(t, run)
	assert.Equal(t, orchestrate.Stopped, run.Status)
	assert.Contains(t, run.StopReason, "boom")

	resuming := &fakeHarness{}
	run, output, err = startRun(t, dir, cfg, resuming, true)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
}

// TestRunHeadlessResumeKeepsSessions checks that a headless resume continues
// the saved worker conversation; only Herdr resumes start sessions fresh.
func TestRunHeadlessResumeKeepsSessions(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	firstReview := true
	stopping := &fakeHarness{
		onReviewer: func(_ *fakeHarness, path string) error {
			if !firstReview {
				return nil
			}
			firstReview = false
			return writeVerdict(path, "changes", "- the first attempt is wrong")
		},
		onWorker: func(f *fakeHarness, _ harness.Request) error {
			if f.workerCalls == 2 {
				return errors.New("boom")
			}
			return nil
		},
	}
	run, output, err := startRun(t, dir, cfg, stopping, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	assert.Equal(t, "worker-session", run.Sessions["worker"])

	resuming := &fakeHarness{}
	run, output, err = startRun(t, dir, cfg, resuming, true)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	require.NotEmpty(t, resuming.workerRequests)
	first := resuming.workerRequests[0]
	assert.Equal(t, "worker-session", first.Session, "the fix round continues the saved conversation")
	assert.NotContains(t, first.Prompt, "## Design")
}

func TestRunTaskTextChangeStops(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	fake := &fakeHarness{}
	fake.onWorker = func(_ *fakeHarness, req harness.Request) error {
		if req.Step.Kind == orchestrate.StepHandoff {
			return nil
		}
		designPath := filepath.Join(req.Dir, "changes", runSlug, "design.md")
		body := readDesign(t, designPath)
		body = strings.Replace(body, "- [ ] First task", "- [ ] First task, reworded", 1)
		return fsx.WriteFile(designPath, []byte(body))
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	assert.Equal(t, orchestrate.Stopped, run.Status)
	assert.Contains(t, run.StopReason, "task text changed")
}

func TestRunResetsReviewerEdits(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	fake := &fakeHarness{}
	fake.onReviewer = func(_ *fakeHarness, path string) error {
		work := filepath.Join(runWorktree(t, dir), "work.txt")
		if _, err := os.Stat(work); err == nil {
			if err := fsx.WriteFile(work, []byte("reviewer was here\n")); err != nil {
				return err
			}
		}
		return approveReview(path)
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	assert.Equal(t, orchestrate.Stopped, run.Status)
	assert.Contains(t, run.StopReason, "reviewer changed the worktree")
	assert.NotContains(t, readDesign(t, filepath.Join(runWorktree(t, dir), "work.txt")), "reviewer was here")
}

func TestRunStartsFromMainChangeFolder(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	// Uncommitted design work is copied into the run worktree.
	mainDesign := filepath.Join(dir, "changes", runSlug, "design.md")
	require.NoError(t, fsx.WriteFile(mainDesign, []byte(runDesign)))

	fake := &fakeHarness{}
	_, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.FileExists(t, filepath.Join(runWorktree(t, dir), "changes", runSlug, "design.md"))
	assert.FileExists(t, filepath.Join(runWorktree(t, dir), "changes", runSlug, "handoffs", "phase-1.md"))
}

func TestRunRejectsSecondRun(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	store := orchestrate.NewStore(dir)
	active, err := store.New(runSlug, "careful", fixedNow)
	require.NoError(t, err)
	active.Status = orchestrate.Running
	require.NoError(t, store.Save(active))

	_, _, err = startRun(t, dir, cfg, &fakeHarness{}, false)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "good-vibes implement "+runSlug+" --run "+active.ID)
}

func TestRunRefusesSecondLiveRun(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)

	entered := make(chan struct{})
	release := make(chan struct{})
	var releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	t.Cleanup(unblock)
	var enteredOnce sync.Once
	blocking := &fakeHarness{onWorker: func(*fakeHarness, harness.Request) error {
		enteredOnce.Do(func() { close(entered) })
		<-release
		return nil
	}}

	type finished struct {
		run *orchestrate.Run
		out string
		err error
	}
	done := make(chan finished, 1)
	go func() {
		//nolint:testifylint // startRun is the shared fixture helper; its assertions report through the channel
		run, out, err := startRun(t, dir, cfg, blocking, false)
		done <- finished{run: run, out: out, err: err}
	}()

	select {
	case <-entered:
	case result := <-done:
		t.Fatalf("the first run finished before the second start: %v\n%s", result.err, result.out)
	case <-time.After(10 * time.Second):
		t.Fatal("the first run never reached a worker turn")
	}

	_, _, err := startRun(t, dir, cfg, &fakeHarness{}, false)
	require.ErrorIs(t, err, orchestrate.ErrLocked)
	assert.Contains(t, err.Error(), fmt.Sprintf("pid %d", os.Getpid()))

	unblock()
	result := <-done
	require.NoError(t, result.err, result.out)
	lock, err := orchestrate.NewStore(dir).Lock(runSlug)
	require.NoError(t, err, "a finished run releases its claim")
	require.NoError(t, lock.Release())
}

func TestRunReleasesClaimWhenStopped(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)

	_, _, err := startRun(t, dir, cfg, &fakeHarness{blockWorkerCall: 1}, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped)

	lock, err := orchestrate.NewStore(dir).Lock(runSlug)
	require.NoError(t, err, "a stopped run releases its claim")
	require.NoError(t, lock.Release())
}

func TestRunResumesNamedRun(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	stopped, _, err := startRun(t, dir, cfg, &fakeHarness{blockWorkerCall: 1}, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped)

	store := orchestrate.NewStore(dir)
	store.Now = func() time.Time { return fixedNow.Add(time.Hour) }
	newer, err := store.New(runSlug, "careful", fixedNow)
	require.NoError(t, err)
	newer.Status = orchestrate.Stopped
	require.NoError(t, store.Save(newer))

	resumed, output, err := resumeRun(t, dir, cfg, &fakeHarness{}, stopped.ID)
	require.NoError(t, err, output)
	assert.Equal(t, stopped.ID, resumed.ID)
	assert.Equal(t, orchestrate.Done, resumed.Status)

	latest, err := store.Latest(runSlug)
	require.NoError(t, err)
	assert.Equal(t, newer.ID, latest.ID, "the named resume did not fall back to the newest run")
}

const runParallelDesign = `# Design: Rate limit the API

## Context

Traffic is uneven.

## Approach

Count per key.

## Verification

Integration test with Redis.

## Risks

Limits can be too tight.

## TODO

### Phase 1: Storage
Parallel: surfaces
- [ ] First task

### Phase 2: API
Parallel: surfaces
- [ ] Second task
`

// workerPhase reads the phase a task turn serves, or 0 for a non-task turn.
func workerPhase(req harness.Request) int {
	if req.Step.Kind != orchestrate.StepTask {
		return 0
	}
	return req.Step.Phase
}

const runSequentialThenParallelDesign = `# Design: Rate limit the API

## Context

Traffic is uneven.

## Approach

Count per key.

## Verification

Integration test with Redis.

## Risks

Limits can be too tight.

## TODO

### Phase 1: Foundation
- [ ] Shared task

### Phase 2: Storage
Parallel: surfaces
- [ ] First lane task

### Phase 3: API
Parallel: surfaces
- [ ] Second lane task
`

const runLaneWorkingSetDesign = `# Design: Rate limit the API

## Context

Traffic is uneven.

## Approach

Count per key.

## Verification

Integration test with Redis.

## Risks

Limits can be too tight.

## TODO

### Phase 1: Foundation
- [ ] Shared task

### Phase 2: Storage
Parallel: surfaces
- [ ] First lane task
- [ ] Second lane task

### Phase 3: API
Parallel: surfaces
- [ ] Third lane task
`

const runParallelThenSequentialDesign = `# Design: Rate limit the API

## Context

Traffic is uneven.

## Approach

Count per key.

## Verification

Integration test with Redis.

## Risks

Limits can be too tight.

## TODO

### Phase 1: Storage
Parallel: surfaces
- [ ] First lane task

### Phase 2: API
Parallel: surfaces
- [ ] Second lane task

### Phase 3: Finish
- [ ] Final task
`

const runConflictDesign = `# Design: Rate limit the API

## Context

Traffic is uneven.

## Approach

Count per key.

## Verification

Integration test with Redis.

## Risks

Limits can be too tight.

## TODO

### Phase 1: One
Parallel: surfaces
- [ ] First task

### Phase 2: Two
Parallel: surfaces
- [ ] Second task

### Phase 3: Three
Parallel: surfaces
- [ ] Third task
`

// laneWork writes a file named for the worker's phase. Disjoint paths keep two
// lanes' trees mergeable; the fake's default work.txt would conflict.
func laneWork(req harness.Request) error {
	phase := workerPhase(req)
	if phase == 0 {
		return nil
	}
	return fsx.WriteFile(
		filepath.Join(req.Dir, fmt.Sprintf("lane-p%d.txt", phase)),
		[]byte(fmt.Sprintf("phase %d\n", phase)),
	)
}

func TestRunParallelGroupStartsAtLastCheckpoint(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runSequentialThenParallelDesign)
	cfg.Implement.Teams = 2
	fake := &fakeHarness{skipWorkWrite: true}
	var laneMu sync.Mutex
	laneDesigns := map[int]string{}
	fake.onWorker = func(_ *fakeHarness, req harness.Request) error {
		if phase := workerPhase(req); phase == 2 || phase == 3 {
			design, err := os.ReadFile(filepath.Join(req.Dir, "changes", runSlug, "design.md"))
			if err != nil {
				return err
			}
			laneMu.Lock()
			laneDesigns[phase] = string(design)
			laneMu.Unlock()
		}
		return laneWork(req)
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.Nil(t, run.Group)
	require.Len(t, run.Checkpoints, 3)
	assert.Equal(t, "task-1", run.Checkpoints[0].Name)
	assert.Equal(t, "phase-2", run.Checkpoints[1].Name)
	assert.Equal(t, "phase-3", run.Checkpoints[2].Name)

	require.Len(t, laneDesigns, 2)
	for phase, design := range laneDesigns {
		assert.Contains(t, design, "- [x] Shared task",
			"lane %d starts from the checkpoint, not the run's base commit", phase)
	}
	for _, phase := range []int{2, 3} {
		assert.NoDirExists(
			t,
			filepath.Join(dir, ".good-vibes", "worktrees", fmt.Sprintf("%s-p%d", runSlug, phase)),
			"a landed lane is removed",
		)
	}
}

func TestRunLaneWorkingSetStartsAtLaneBase(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runLaneWorkingSetDesign)
	cfg.Implement.Teams = 2
	fake := &fakeHarness{skipWorkWrite: true}
	fake.onWorker = func(_ *fakeHarness, req harness.Request) error {
		if req.Step.Kind != orchestrate.StepTask {
			return nil
		}
		return fsx.WriteFile(
			filepath.Join(req.Dir, fmt.Sprintf("lane-p%d-t%d.txt", req.Step.Phase, req.Step.Task)),
			[]byte(fmt.Sprintf("phase %d task %d\n", req.Step.Phase, req.Step.Task)),
		)
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	require.Equal(t, orchestrate.Done, run.Status)

	fake.mu.Lock()
	var secondLaneTask string
	for _, request := range fake.workerRequests {
		if request.Step.Kind == orchestrate.StepTask &&
			request.Step.Phase == 2 && request.Step.Task == 3 {
			secondLaneTask = request.Prompt
		}
	}
	fake.mu.Unlock()
	require.NotEmpty(t, secondLaneTask)

	working, ok := markdown.Section(secondLaneTask, "Working set")
	require.True(t, ok, secondLaneTask)
	assert.Contains(t, working, "- lane-p2-t2.txt (+1 −0, this phase)")
	assert.NotContains(t, working, "lane-p1-t1.txt",
		"a lane's working set starts at its lane base, not the run base")
}

func TestRunParallelGroupRunsLanesAtOnce(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runParallelDesign)
	cfg.Implement.Teams = 2
	fake := &fakeHarness{skipWorkWrite: true}

	started := make(chan int, 2)
	release := make(chan struct{})
	var releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	t.Cleanup(unblock)
	var seen sync.Map
	fake.onWorker = func(_ *fakeHarness, req harness.Request) error {
		phase := workerPhase(req)
		if phase == 0 {
			return nil
		}
		if _, loaded := seen.LoadOrStore(phase, true); !loaded {
			started <- phase
			<-release
		}
		return laneWork(req)
	}
	go func() {
		for range 2 {
			select {
			case <-started:
			case <-time.After(10 * time.Second):
				return
			}
		}
		unblock()
	}()

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.Nil(t, run.Group)
	require.Len(t, run.Checkpoints, 2)
	assert.Equal(t, "phase-1", run.Checkpoints[0].Name)
	assert.Equal(t, "phase-2", run.Checkpoints[1].Name)

	design := readDesign(t, filepath.Join(runWorktree(t, dir), "changes", runSlug, "design.md"))
	assert.NotContains(t, design, "- [ ]")
	for _, phase := range []int{1, 2} {
		assert.NoDirExists(
			t,
			filepath.Join(dir, ".good-vibes", "worktrees", fmt.Sprintf("%s-p%d", runSlug, phase)),
		)
	}

	for phase := 1; phase <= 2; phase++ {
		handoff := readDesign(t, filepath.Join(
			runWorktree(t, dir), "changes", runSlug, change.HandoffsDir,
			fmt.Sprintf("phase-%d.md", phase),
		))
		assert.Contains(t, handoff, fmt.Sprintf("### Task %d", phase),
			"each lane's handoff is assembled from its own note")
		assert.Contains(t, handoff, fmt.Sprintf("Work landed for Task %d.", phase))
		assert.Contains(t, handoff, fmt.Sprintf("`lane-p%d.txt`", phase),
			"each lane's handoff lists its own files")
	}

	runDir := filepath.Join(dir, ".good-vibes", "runs", run.ID)
	assert.FileExists(t, filepath.Join(runDir, "worker-p1-t1-a1.log"))
	assert.FileExists(t, filepath.Join(runDir, "worker-p2-t2-a1.log"))

	var phaseOne, phaseTwo string
	fake.mu.Lock()
	for _, request := range fake.workerRequests {
		switch workerPhase(request) {
		case 1:
			phaseOne = request.Prompt
		case 2:
			phaseTwo = request.Prompt
		}
	}
	fake.mu.Unlock()
	require.NotEmpty(t, phaseOne)
	require.NotEmpty(t, phaseTwo)
	assert.Contains(t, phaseOne, "2 (API)", "a lane marks its sibling phase off-limits")
	assert.Contains(t, phaseTwo, "1 (Storage)")
}

func TestRunParallelGroupStopsLanesAndResumes(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runParallelDesign)
	cfg.Implement.Teams = 2
	cfg.Implement.MaxRounds = 2
	rejecting := &fakeHarness{skipWorkWrite: true}
	rejecting.onWorker = func(_ *fakeHarness, req harness.Request) error { return laneWork(req) }
	rejecting.onReviewer = func(_ *fakeHarness, path string) error {
		if strings.Contains(path, "review-t1-") {
			return writeVerdict(path, "changes", "- not yet")
		}
		return approveReview(path)
	}

	run, output, err := startRun(t, dir, cfg, rejecting, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	assert.Contains(t, run.StopReason, "max rounds")
	require.NotNil(t, run.Group)
	require.Len(t, run.Group.Lanes, 2)
	assert.Equal(t, orchestrate.LaneStopped, run.Group.Lanes[0].Status)
	assert.Equal(t, orchestrate.LaneDone, run.Group.Lanes[1].Status,
		"the other lane finished its current task before halting")
	assert.FileExists(t, filepath.Join(dir, ".good-vibes", "runs", run.ID, "feedback-p1.md"))

	approving := &fakeHarness{skipWorkWrite: true}
	approving.onWorker = func(_ *fakeHarness, req harness.Request) error { return laneWork(req) }
	run, output, err = startRun(t, dir, cfg, approving, true)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.Nil(t, run.Group)
	require.Len(t, run.Checkpoints, 2, "landing writes one checkpoint per group phase")
	assert.Equal(t, 1, approving.workerCount(), "resume reruns only the unfinished lane's task")
	assert.Equal(t, 1, approving.reviewerCount())
	for _, phase := range []int{1, 2} {
		assert.NoDirExists(
			t,
			filepath.Join(dir, ".good-vibes", "worktrees", fmt.Sprintf("%s-p%d", runSlug, phase)),
		)
	}
}

// laneStopObserver loads the saved record at the first stop and records the
// event, then releases a lane that the test holds mid-task. Loading before the
// release keeps the snapshot at the stop time rather than after the other lane
// finishes.
type laneStopObserver struct {
	dir     string
	loaded  chan *orchestrate.Run
	events  chan orchestrate.Event
	release chan struct{}
	once    sync.Once
}

func (o *laneStopObserver) Observe(event orchestrate.Event) {
	if event.Kind != orchestrate.EventStopped {
		return
	}
	run, err := orchestrate.NewStore(o.dir).Load(event.RunID)
	if err != nil {
		run = nil
	}
	o.loaded <- run
	o.events <- event
	o.once.Do(func() { close(o.release) })
}

func TestRunParallelGroupStopRefreshesEveryLaneWindow(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runParallelDesign)
	cfg.Implement.Teams = 2

	var clockMu sync.Mutex
	clock := fixedNow
	now := func() time.Time {
		clockMu.Lock()
		defer clockMu.Unlock()
		return clock
	}
	observer := &laneStopObserver{
		dir:     dir,
		loaded:  make(chan *orchestrate.Run, 1),
		events:  make(chan orchestrate.Event, 1),
		release: make(chan struct{}),
	}
	started := make(chan struct{}, 1)
	fake := &fakeHarness{skipWorkWrite: true}
	fake.onWorker = func(_ *fakeHarness, req harness.Request) error {
		switch req.Step.Phase {
		case 1:
			// Stop this lane only after the other lane is mid-task, so both
			// windows are open at the stop.
			<-started
			clockMu.Lock()
			clock = clock.Add(3 * time.Second)
			clockMu.Unlock()
			return errors.New("lane one failed")
		case 2:
			started <- struct{}{}
			// Stay mid-task until the halt has saved both windows.
			<-observer.release
			return nil
		}
		return nil
	}

	out := &syncBuffer{}
	run, err := orchestrate.Start(context.Background(), orchestrate.Options{
		ProjectDir: dir,
		Config:     cfg,
		Slug:       runSlug,
		Mode:       "careful",
		Observer:   observer,
		Harness: func(string, harness.Options) (harness.Adapter, error) {
			return fake, nil
		},
		Now:    now,
		Stdout: out,
		Stderr: out,
	})
	require.ErrorIs(t, err, orchestrate.ErrStopped, out.String())
	assert.Contains(t, run.StopReason, "lane one failed")

	saved := <-observer.loaded
	require.NotNil(t, saved, "the stop saved the run")
	require.NotNil(t, saved.Group)
	require.Len(t, saved.Group.Lanes, 2)
	for i, lane := range saved.Group.Lanes {
		require.NotNil(t, lane.InFlight, "lane %d keeps its open window at the stop", i+1)
		assert.Equal(t, int64(3000), lane.InFlight.DurationMS,
			"lane %d records the time to the stop", i+1)
	}

	stopped := <-observer.events
	assert.Equal(t, 1, stopped.Lane, "the event names the stopping lane")
	assert.Equal(t, 1, stopped.Phase)
	assert.Contains(t, stopped.Detail, "lane one failed")
}

func TestRunParallelGroupWithOneTeamRunsInOrder(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runParallelDesign)
	cfg.Implement.Teams = 1
	fake := &fakeHarness{}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.Nil(t, run.Group, "one team keeps the sequential run record")
	assert.Len(t, run.Checkpoints, 2)
	assert.DirExists(t, runWorktree(t, dir))
	assert.NoDirExists(t, filepath.Join(dir, ".good-vibes", "worktrees", runSlug+"-p1"))
}

func TestRunParallelGroupPicksRolesUpFront(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runParallelDesign)
	cfg.Implement.Teams = 2
	fake := &fakeHarness{skipWorkWrite: true}

	var mu sync.Mutex
	picked := make([]int, 0, 2)
	pickedBeforeWork := true
	fake.onWorker = func(_ *fakeHarness, req harness.Request) error {
		if workerPhase(req) == 0 {
			return nil
		}
		mu.Lock()
		if len(picked) < 2 {
			pickedBeforeWork = false
		}
		mu.Unlock()
		return laneWork(req)
	}

	var out strings.Builder
	run, err := orchestrate.Start(context.Background(), orchestrate.Options{
		ProjectDir: dir,
		Config:     cfg,
		Slug:       runSlug,
		Mode:       "careful",
		SelectRoles: func(_ context.Context, req orchestrate.RoleRequest) (*orchestrate.Roles, error) {
			mu.Lock()
			picked = append(picked, req.Phase)
			mu.Unlock()
			roles := req.Current
			roles.Worker = orchestrate.Role{Harness: "claude", Model: fmt.Sprintf("phase-%d", req.Phase)}
			return &roles, nil
		},
		Harness: func(string, harness.Options) (harness.Adapter, error) {
			return fake, nil
		},
		Now:    func() time.Time { return fixedNow },
		Stdout: &out,
		Stderr: &out,
	})
	require.NoError(t, err, out.String())
	require.Equal(t, orchestrate.Done, run.Status)

	mu.Lock()
	assert.Equal(t, []int{1, 2}, picked, "every group phase is picked before lanes start")
	assert.True(t, pickedBeforeWork, "no worker turn starts before the lineups are chosen")
	mu.Unlock()

	models := map[int]string{}
	fake.mu.Lock()
	for _, request := range fake.workerRequests {
		phase := workerPhase(request)
		if phase != 0 {
			models[phase] = request.Model
		}
	}
	fake.mu.Unlock()
	assert.Equal(t, "phase-1", models[1])
	assert.Equal(t, "phase-2", models[2])
}

func TestRunParallelGroupCommitPlans(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runParallelDesign)
	cfg.Implement.Teams = 2
	fake := &fakeHarness{skipWorkWrite: true}
	fake.onWorker = func(_ *fakeHarness, req harness.Request) error { return laneWork(req) }

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	require.Len(t, run.Checkpoints, 2)

	plans, err := orchestrate.CommitPlans(run, orchestrate.PerTask, nil)
	require.NoError(t, err)
	require.Len(t, plans, 2, "a group lands as one commit per phase")

	runTree := runWorktree(t, dir)
	require.NoError(t, gitx.New(runTree).StageAll())
	assert.Equal(t, gitOutput(t, runTree, "write-tree"), plans[1].Tree,
		"the last replayed tree matches the run worktree")

	files := gitOutput(t, dir, "ls-tree", "-r", "--name-only", plans[1].Tree)
	assert.Contains(t, files, "lane-p1.txt")
	assert.Contains(t, files, "lane-p2.txt")

	perPhase, err := orchestrate.CommitPlans(run, orchestrate.PerPhase, nil)
	require.NoError(t, err)
	require.Len(t, perPhase, 2)
	assert.Equal(t, plans[1].Tree, perPhase[1].Tree)
}

func TestRunParallelGroupContinuesToNextPhase(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runParallelThenSequentialDesign)
	cfg.Implement.Teams = 2
	fake := &fakeHarness{skipWorkWrite: true}
	fake.onWorker = func(_ *fakeHarness, req harness.Request) error { return laneWork(req) }

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.Nil(t, run.Group)
	require.Len(t, run.Checkpoints, 3)
	assert.Equal(t, "phase-1", run.Checkpoints[0].Name)
	assert.Equal(t, "phase-2", run.Checkpoints[1].Name)
	assert.Equal(t, "task-3", run.Checkpoints[2].Name,
		"the phase after the group runs in the run worktree")

	design := readDesign(t, filepath.Join(runWorktree(t, dir), "changes", runSlug, "design.md"))
	assert.NotContains(t, design, "- [ ]")
	assert.FileExists(t, filepath.Join(runWorktree(t, dir), "lane-p3.txt"))
}

// TestRunParallelGroupIntegrationFlow drives the three-phase conflict run once
// and checks the facets its former tests each asserted after that same run: the
// integration checkpoint and prompt, and the commit note the integration turn
// writes.
func TestRunParallelGroupIntegrationFlow(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runConflictDesign)
	cfg.Implement.Teams = 3
	fake := &fakeHarness{skipWorkWrite: true}
	var integrationPrompt string
	fake.onWorker = func(_ *fakeHarness, req harness.Request) error {
		if req.Step.Kind == orchestrate.StepIntegrate {
			integrationPrompt = req.Prompt
			if err := fsx.WriteFile(filepath.Join(req.Dir, "shared.txt"), []byte("resolved\n")); err != nil {
				return err
			}
			noteRel := filepath.Join(
				"changes",
				runSlug,
				change.HandoffsDir,
				change.NotesDir,
				change.IntegrateNoteName("surfaces"),
			)
			return fsx.WriteFile(filepath.Join(req.Dir, noteRel), []byte(
				"## Commit\n\nResolve shared.txt merge conflict\n\nKeeps both parallel lanes compatible in the combined tree.\n",
			))
		}
		phase := workerPhase(req)
		if phase == 0 {
			return nil
		}
		if err := laneWork(req); err != nil {
			return err
		}
		if phase < 2 {
			return nil
		}
		return fsx.WriteFile(
			filepath.Join(req.Dir, "shared.txt"),
			[]byte(fmt.Sprintf("phase %d\n", phase)),
		)
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	require.Equal(t, orchestrate.Done, run.Status)

	t.Run("TestRunParallelGroupIntegratesConflict", func(t *testing.T) {
		t.Parallel()
		assert.Nil(t, run.Group)
		require.Len(t, run.Checkpoints, 3)
		assert.Equal(t, "phase-1", run.Checkpoints[0].Name)
		assert.Equal(t, "phase-2", run.Checkpoints[1].Name)
		assert.Equal(t, "integrate-surfaces", run.Checkpoints[2].Name)
		assert.Equal(t, 3, run.Checkpoints[2].Phase,
			"a conflict on the last group phase files the checkpoint under that phase")
		assert.Equal(t, "Phase 3: Three", run.Checkpoints[2].PhaseName)
		assert.Equal(t, "resolved\n", readDesign(t, filepath.Join(runWorktree(t, dir), "shared.txt")))

		design := readDesign(t, filepath.Join(runWorktree(t, dir), "changes", runSlug, "design.md"))
		assert.NotContains(t, design, "- [ ]")
		for _, phase := range []int{1, 2, 3} {
			assert.NoDirExists(
				t,
				filepath.Join(dir, ".good-vibes", "worktrees", fmt.Sprintf("%s-p%d", runSlug, phase)),
			)
		}

		require.NotEmpty(t, integrationPrompt)
		assert.Contains(t, integrationPrompt, "shared.txt")
		assert.Contains(t, integrationPrompt, "Phase 1: One")
		assert.Contains(t, integrationPrompt, "Phase 3: Three")
		assert.Contains(t, integrationPrompt, "Build on the work.",
			"the prompt carries the group's phase handoffs")
		assert.NotContains(t, integrationPrompt, "Work landed.", "handoffs keep only forward sections")
	})

	t.Run("TestRunParallelGroupIntegrationCapturesCommitNote", func(t *testing.T) {
		t.Parallel()
		assert.Contains(t, integrationPrompt, change.IntegrateNoteName("surfaces"))
		assert.Contains(t, integrationPrompt, "## Commit")
		require.Len(t, run.Checkpoints, 3)

		intCP := run.Checkpoints[2]
		assert.Equal(t, "integrate-surfaces", intCP.Name)
		assert.Equal(t, "Resolve shared.txt merge conflict", intCP.CommitSubject)
		assert.Equal(t, "Keeps both parallel lanes compatible in the combined tree.", intCP.CommitBody)
	})
}

func TestRunParallelGroupLandsDerivedConflictWithoutRound(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runParallelDesign)
	cfg.Implement.Teams = 2
	fake := &fakeHarness{skipWorkWrite: true}
	fake.onWorker = func(_ *fakeHarness, req harness.Request) error {
		if req.Step.Kind != orchestrate.StepTask {
			return nil
		}
		phase := req.Step.Phase
		doc := fmt.Sprintf(`---
id: lane-%d
title: Lane %d
type: concept
summary: A doc added by lane %d.
---

# Lane %d

Body.
`, phase, phase, phase, phase)
		if err := fsx.WriteFile(
			filepath.Join(req.Dir, "docs", fmt.Sprintf("lane-%d.md", phase)),
			[]byte(doc),
		); err != nil {
			return err
		}
		return fsx.WriteFile(
			filepath.Join(req.Dir, "docs", "llms.txt"),
			[]byte(fmt.Sprintf("# rate-limit-api\n\n- lane %d\n", phase)),
		)
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.Nil(t, run.Group)
	require.Len(t, run.Checkpoints, 2, "a derived-only conflict lands with no integration checkpoint")
	assert.Equal(t, "phase-1", run.Checkpoints[0].Name)
	assert.Equal(t, "phase-2", run.Checkpoints[1].Name)
	assert.Equal(t, 2, fake.workerCount(), "both lanes ran and no integration turn did")

	index := readDesign(t, filepath.Join(runWorktree(t, dir), "docs", "llms.txt"))
	assert.Contains(t, index, "[Lane 1](lane-1.md)", "the regenerated map lists both docs")
	assert.Contains(t, index, "[Lane 2](lane-2.md)")
	assert.NotContains(t, index, "<<<<<<<", "the derived file holds no marker")
}

func TestRunParallelGroupSplitsDerivedFromRealConflict(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runParallelDesign)
	cfg.Implement.Teams = 2
	cfg.Implement.Verify.Checks = append(cfg.Implement.Verify.Checks, projectFixCheck(t))
	fake := &fakeHarness{skipWorkWrite: true}
	var integrationPrompt string
	var savedProblem orchestrate.IntegrationProblem
	fake.onWorker = func(_ *fakeHarness, req harness.Request) error {
		if req.Step.Kind == orchestrate.StepIntegrate {
			integrationPrompt = req.Prompt
			if saved, err := orchestrate.NewStore(dir).Latest(runSlug); err == nil &&
				saved.Group != nil && saved.Group.Problem != nil {
				savedProblem = *saved.Group.Problem
			}
			return fsx.WriteFile(filepath.Join(req.Dir, "shared.txt"), []byte("resolved\n"))
		}
		if req.Step.Kind != orchestrate.StepTask {
			return nil
		}
		phase := req.Step.Phase
		doc := fmt.Sprintf(`---
id: lane-%d
title: Lane %d
type: concept
summary: A doc added by lane %d.
---

# Lane %d

Body.
`, phase, phase, phase, phase)
		if err := fsx.WriteFile(
			filepath.Join(req.Dir, "docs", fmt.Sprintf("lane-%d.md", phase)),
			[]byte(doc),
		); err != nil {
			return err
		}
		if err := fsx.WriteFile(
			filepath.Join(req.Dir, "docs", "llms.txt"),
			[]byte(fmt.Sprintf("# rate-limit-api\n\n- lane %d\n", phase)),
		); err != nil {
			return err
		}
		return fsx.WriteFile(
			filepath.Join(req.Dir, "shared.txt"),
			[]byte(fmt.Sprintf("phase %d\n", phase)),
		)
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.Nil(t, run.Group)
	require.Len(t, run.Checkpoints, 2)
	assert.Equal(t, "phase-1", run.Checkpoints[0].Name)
	assert.Equal(t, "integrate-surfaces", run.Checkpoints[1].Name,
		"the conflict on the last phase files the integration checkpoint under it")

	assert.Equal(t, []string{"shared.txt"}, savedProblem.Conflicts,
		"the saved problem names only the file a worker must resolve")
	assert.Equal(t, []string{"docs/llms.txt"}, savedProblem.Derived)

	require.NotEmpty(t, integrationPrompt)
	assert.Contains(t, integrationPrompt, "- shared.txt")
	assert.NotContains(t, integrationPrompt, "- docs/llms.txt",
		"a derived file is not offered to the worker as a conflict")
	assert.Contains(t, integrationPrompt,
		"derived files the binary regenerates: `docs/llms.txt`. Leave them alone")

	index := readDesign(t, filepath.Join(runWorktree(t, dir), "docs", "llms.txt"))
	assert.Contains(t, index, "[Lane 1](lane-1.md)",
		"the gate's fix step regenerates the index after the worker resolves the rest")
	assert.Contains(t, index, "[Lane 2](lane-2.md)")
	assert.NotContains(t, index, "<<<<<<<", "the regenerated file holds no marker")
}

func TestRunParallelGroupChangeCadenceSkipsLaneAndIntegrationReview(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runConflictDesign)
	cfg.Implement.Teams = 3
	cfg.Implement.ReviewCadence = config.CadenceChange
	fake := &fakeHarness{skipWorkWrite: true}
	fake.onWorker = func(_ *fakeHarness, req harness.Request) error {
		if req.Step.Kind == orchestrate.StepIntegrate {
			return fsx.WriteFile(filepath.Join(req.Dir, "shared.txt"), []byte("resolved\n"))
		}
		phase := workerPhase(req)
		if phase == 0 {
			return nil
		}
		if err := laneWork(req); err != nil {
			return err
		}
		if phase < 2 {
			return nil
		}
		return fsx.WriteFile(
			filepath.Join(req.Dir, "shared.txt"),
			[]byte(fmt.Sprintf("phase %d\n", phase)),
		)
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.Nil(t, run.Group)
	assert.Equal(t, 1, fake.reviewerCount(),
		"lanes and the integration round skip review; only the final review runs")

	fake.mu.Lock()
	defer fake.mu.Unlock()
	require.Len(t, fake.reviewerRequests, 1)
	assert.Equal(t, orchestrate.StepFinalReview, fake.reviewerRequests[0].Step.Kind)
	assert.Contains(t, fake.reviewerRequests[0].Prompt, "lane-p1.txt",
		"the final review covers every lane's work")
	assert.Contains(t, fake.reviewerRequests[0].Prompt, "lane-p3.txt")
}

func TestRunParallelGroupIntegratesCombinedVerifyFailure(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runParallelDesign)
	cfg.Implement.Teams = 2
	cfg.Implement.Verify = gateConfig(`test "$(ls lane-p*.txt 2>/dev/null | wc -l | tr -d ' ')" -le 1`)
	fake := &fakeHarness{skipWorkWrite: true}
	var integrationPrompt string
	fake.onWorker = func(_ *fakeHarness, req harness.Request) error {
		if req.Step.Kind == orchestrate.StepIntegrate {
			integrationPrompt = req.Prompt
			return os.Remove(filepath.Join(req.Dir, "lane-p1.txt"))
		}
		return laneWork(req)
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.Nil(t, run.Group)
	require.Len(t, run.Checkpoints, 3, "both lanes land, then the integration checkpoint")
	assert.Equal(t, "phase-1", run.Checkpoints[0].Name)
	assert.Equal(t, "phase-2", run.Checkpoints[1].Name)
	assert.Equal(t, "integrate-surfaces", run.Checkpoints[2].Name)
	assert.Equal(t, 2, run.Checkpoints[2].Phase)
	assert.NoFileExists(t, filepath.Join(runWorktree(t, dir), "lane-p1.txt"))
	assert.FileExists(t, filepath.Join(runWorktree(t, dir), "lane-p2.txt"))

	require.NotEmpty(t, integrationPrompt)
	assert.Contains(t, integrationPrompt, "Combined verify failed")
	assert.Contains(t, integrationPrompt, "lane-p*.txt")
}

func TestRunParallelGroupResumesIntegrationAfterVerifyFails(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runConflictDesign)
	cfg.Implement.Teams = 3
	cfg.Implement.MaxRounds = 2
	cfg.Implement.Verify = gateConfig(`! grep -q '<<<<<<<' shared.txt`)
	cfg.Implement.Verify.MaxFails = 1
	stuck := &fakeHarness{skipWorkWrite: true}
	stuck.onWorker = func(_ *fakeHarness, req harness.Request) error {
		if req.Step.Kind == orchestrate.StepIntegrate {
			return integrationProgress(req)
		}
		return conflictingLaneWork(req)
	}

	stopped, output, err := startRun(t, dir, cfg, stuck, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	require.NotNil(t, stopped.Group)
	assert.True(t, stopped.Group.Integrating)
	assert.Equal(t, 1, stopped.Group.Round, "the conflict spent one integration round")
	assert.Equal(t, 2, stopped.Group.VerifyFails)

	fixing := &fakeHarness{skipWorkWrite: true}
	fixing.onWorker = func(_ *fakeHarness, req harness.Request) error {
		if req.Step.Kind == orchestrate.StepIntegrate {
			return fsx.WriteFile(filepath.Join(req.Dir, "shared.txt"), []byte("resolved\n"))
		}
		return conflictingLaneWork(req)
	}

	resumed, output, err := startRun(t, dir, cfg, fixing, true)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, resumed.Status)
	assert.Nil(t, resumed.Group)
	assert.Equal(t, 1, fixing.workerCount(),
		"a resume gets a fresh round budget and runs the integration turn")
	assert.Equal(t, "resolved\n", readDesign(t, filepath.Join(runWorktree(t, dir), "shared.txt")))
	require.Len(t, resumed.Checkpoints, 3)
	assert.Equal(t, "integrate-surfaces", resumed.Checkpoints[2].Name)
}

// conflictingLaneWork writes a lane file and makes phases 2 and 3 fight over
// shared.txt, leaving phase 3 to a landing conflict.
func conflictingLaneWork(req harness.Request) error {
	if req.Step.Kind == orchestrate.StepIntegrate {
		return integrationProgress(req)
	}
	phase := workerPhase(req)
	if phase == 0 {
		return nil
	}
	if err := laneWork(req); err != nil {
		return err
	}
	if phase < 2 {
		return nil
	}
	return fsx.WriteFile(
		filepath.Join(req.Dir, "shared.txt"),
		[]byte(fmt.Sprintf("phase %d\n", phase)),
	)
}

// integrationProgress writes one marker per integration turn so a stuck turn
// still counts as a change and the gate runs again while the conflict stays.
func integrationProgress(req harness.Request) error {
	path := filepath.Join(req.Dir, "integration-attempt.txt")
	//nolint:gosec // test fixture path under the run worktree
	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err := file.WriteString("still fixing\n"); err != nil {
		_ = file.Close()
		return err
	}
	return file.Close()
}

func TestRunParallelGroupIntegrationStopsWhenVerifyFailsRunOut(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runConflictDesign)
	cfg.Implement.Teams = 3
	cfg.Implement.MaxRounds = 2
	cfg.Implement.Verify = gateConfig(`! grep -q '<<<<<<<' shared.txt`)
	cfg.Implement.Verify.MaxFails = 2
	fake := &fakeHarness{skipWorkWrite: true}
	fake.onWorker = func(_ *fakeHarness, req harness.Request) error {
		return conflictingLaneWork(req)
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	assert.Contains(t, run.StopReason, "verify failed 3 times in a row for group \"surfaces\"")
	require.NotNil(t, run.Group)
	assert.Equal(t, 1, run.Group.Round, "the conflict spent one round; verify failures spend none")
	assert.Equal(t, 3, run.Group.VerifyFails)
	assert.True(t, run.Group.Integrating)
	require.NotNil(t, run.Group.Problem)
	assert.Contains(t, run.Group.Problem.Conflicts, "shared.txt")
	require.Len(t, run.Checkpoints, 2, "a failed integration writes no checkpoint")
	assert.Equal(t, "phase-1", run.Checkpoints[0].Name)
	assert.Equal(t, "phase-2", run.Checkpoints[1].Name)
	assert.Contains(
		t,
		readDesign(t, filepath.Join(runWorktree(t, dir), "shared.txt")),
		"<<<<<<<",
		"the conflicted tree waits in the run worktree for a resume",
	)
}

func TestRunParallelGroupIntegrationStopsOnRepeatedVerifyFailure(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runConflictDesign)
	cfg.Implement.Teams = 3
	cfg.Implement.MaxRounds = 2
	cfg.Implement.Verify = gateConfig(`! grep -q '<<<<<<<' shared.txt`)
	fake := &fakeHarness{skipWorkWrite: true}
	fake.onWorker = func(_ *fakeHarness, req harness.Request) error {
		return conflictingLaneWork(req)
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	assert.Contains(t, run.StopReason,
		"the same verify failure came back 3 times for group \"surfaces\"")
	require.NotNil(t, run.Group)
	assert.Equal(t, 1, run.Group.Round)
	assert.Equal(t, 3, run.Group.VerifyFails)
	assert.Equal(t, 3, run.Group.Repeats)
}

// gitRun runs git in dir. TestMain supplies the fixed identity.
func gitRun(t *testing.T, dir string, args ...string) {
	t.Helper()
	//nolint:gosec // test helper with fixed arguments
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "git %s: %s", strings.Join(args, " "), out)
}

// gitOutput runs git and returns trimmed output. TestMain supplies the fixed
// identity.
func gitOutput(t *testing.T, dir string, args ...string) string {
	t.Helper()
	//nolint:gosec // test helper with fixed arguments
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	require.NoError(t, err, "git %s", strings.Join(args, " "))
	return strings.TrimSpace(string(out))
}

// commitFile writes a file and commits it, returning the new commit.
func commitFile(t *testing.T, dir, name, content, message string) string {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600))
	gitRun(t, dir, "add", "-A")
	gitRun(t, dir, "commit", "-q", "-m", message)
	return gitOutput(t, dir, "rev-parse", "HEAD")
}

// staleBinaryRepo builds a history with a first commit, a HEAD commit, a
// descendant commit HEAD was reset away from, and a sibling commit on another
// branch. The binary revisions under test are these four commits.
func staleBinaryRepo(t *testing.T) (dir, first, head, ahead, sibling string) {
	t.Helper()
	dir = t.TempDir()
	gitRun(t, dir, "init", "-q")
	first = commitFile(t, dir, "first.txt", "one\n", "first")
	head = commitFile(t, dir, "second.txt", "two\n", "head")
	ahead = commitFile(t, dir, "ahead.txt", "three\n", "ahead")
	// Move HEAD back so the binary's revision is ahead of it.
	gitRun(t, dir, "reset", "-q", "--hard", head)
	gitRun(t, dir, "checkout", "-q", "-b", "side", first)
	sibling = commitFile(t, dir, "side.txt", "side\n", "sibling")
	gitRun(t, dir, "checkout", "-q", "-")
	return dir, first, head, ahead, sibling
}

// staleWarningText is the message a binary built behind HEAD prints. Both
// hashes are already shortened.
func staleWarningText(binary, head string) string {
	return fmt.Sprintf(
		"warning: good-vibes binary (%s) is behind HEAD (%s); "+
			"build with 'go install ./cmd/good-vibes' to pick up recent changes",
		binary,
		head,
	)
}

func TestStaleBinaryWarning(t *testing.T) {
	t.Parallel()
	dir, first, head, ahead, sibling := staleBinaryRepo(t)
	repo := gitx.New(dir)
	behind := staleWarningText(first[:7], head[:7])

	cases := []struct {
		name     string
		revision string
		modified bool
		want     string
	}{
		{
			name:     "current commit",
			revision: head,
		},
		{
			name:     "behind HEAD",
			revision: first,
			want:     behind,
		},
		{
			name:     "behind HEAD from a modified tree",
			revision: first,
			modified: true,
			want:     staleWarningText(first[:7]+"-dirty", head[:7]),
		},
		{
			name:     "ahead of HEAD",
			revision: ahead,
		},
		{
			name:     "diverged from HEAD",
			revision: sibling,
			want:     staleWarningText(sibling[:7], head[:7]),
		},
		{
			name:     "unknown revision",
			revision: "0123456789012345678901234567890123456789",
		},
		{
			name: "no revision",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, orchestrate.StaleBinaryWarning(repo, tc.revision, tc.modified))
		})
	}

	t.Run("not a repository", func(t *testing.T) {
		t.Parallel()
		assert.Empty(t, orchestrate.StaleBinaryWarning(gitx.New(t.TempDir()), head, false))
	})
	t.Run("no repository", func(t *testing.T) {
		t.Parallel()
		assert.Empty(t, orchestrate.StaleBinaryWarning(nil, head, false))
	})
}

func TestRunRemovesWorktreeWhenCommitsAreReal(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.Commit = config.CommitUnsigned
	fake := &fakeHarness{}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.NoDirExists(t, runWorktree(t, dir), "real commits are on the branch, so the worktree is scratch space")

	files := gitOutput(t, dir, "ls-tree", "-r", "--name-only", run.Branch)
	assert.Contains(t, files, "changes/rate-limit-api/handoffs/phase-1.md")
	assert.Contains(t, files, "changes/rate-limit-api/handoffs/phase-2.md",
		"checkpointHandoff materializes the final handoff onto the branch")
}

func TestRunReportsTranscriptWhenHarnessExits(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	fake := &fakeHarness{workerExit: 2, workerOutput: "Error: the harness rejected its arguments"}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	assert.Contains(t, run.StopReason, "exited with code 2")
	assert.Contains(t, run.StopReason, "the harness rejected its arguments")
	assert.Contains(
		t,
		run.StopReason,
		filepath.Join(".good-vibes", "runs", run.ID, "worker-p1-t1-a1.log"),
		"a failed turn names its transcript",
	)
}

func TestRunStopsWhenWorkerBlocks(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	blocking := &fakeHarness{blockWorkerCall: 1}

	run, output, err := startRun(t, dir, cfg, blocking, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	assert.Equal(t, orchestrate.Stopped, run.Status)
	assert.Equal(t, "worker", run.Pending)
	assert.Contains(t, run.StopReason, "blocked")
	assert.Contains(t, run.StopReason, "rate-limit-api-worker-phase1")
	assert.NotContains(t, run.StopReason, "--run", "resume instructions stay out of the reason")
	require.NotNil(t, run.Blocker)
	assert.Equal(t, "worker", run.Blocker.Role)
	assert.Equal(t, "rate-limit-api-worker-phase1", run.Blocker.Agent)
	assert.Empty(t, run.Blocker.Question, "a hosted block without a request is generic")

	stored, loadErr := orchestrate.NewStore(dir).Latest(runSlug)
	require.NoError(t, loadErr)
	assert.Equal(t, "worker", stored.Pending, "the pending turn survives the stop")
	require.NotNil(t, stored.Blocker)
	assert.Equal(t, "worker", stored.Blocker.Role, "the blocker survives the stop")

	resumed := &fakeHarness{}
	run, output, err = startRun(t, dir, cfg, resumed, true)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.Empty(t, run.Pending)
	require.GreaterOrEqual(t, len(resumed.workerRequests), 2)
	assert.True(t, resumed.workerRequests[0].ResumePending, "the stopped turn settles instead of repeating")
	assert.Equal(t, "worker", resumed.workerRequests[0].Role)
	assert.False(t, resumed.workerRequests[1].ResumePending, "later turns are fresh prompts")
}

func TestRunStopsWhenReviewerBlocks(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	blocking := &fakeHarness{blockReviewerCall: 1}

	run, output, err := startRun(t, dir, cfg, blocking, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	assert.Equal(t, "reviewer-1", run.Pending)
	assert.Contains(t, run.StopReason, "reviewer-1")
	assert.Contains(t, run.StopReason, "rate-limit-api-reviewer-1-phase1")

	resumed := &fakeHarness{}
	run, output, err = startRun(t, dir, cfg, resumed, true)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.Empty(t, run.Pending)
	require.NotEmpty(t, resumed.reviewerRequests)
	assert.True(t, resumed.reviewerRequests[0].ResumePending)
	assert.Equal(t, "reviewer-1", resumed.reviewerRequests[0].Role)
	assert.False(t, resumed.reviewerRequests[1].ResumePending)
}

func TestRunStartupBlockDoesNotMarkPending(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	blocking := &fakeHarness{blockWorkerCall: 1, blockBeforePrompt: true}

	run, output, err := startRun(t, dir, cfg, blocking, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	assert.Empty(t, run.Pending, "a blocked startup never received the prompt")
	assert.Contains(t, run.StopReason, "blocked")

	resumed := &fakeHarness{}
	run, output, err = startRun(t, dir, cfg, resumed, true)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	require.NotEmpty(t, resumed.workerRequests)
	assert.False(t, resumed.workerRequests[0].ResumePending, "the unsent prompt is sent on resume")
}

func TestRunUsesPickedRoles(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	fake := &fakeHarness{}
	roles := orchestrate.Roles{
		Worker:    orchestrate.Role{Harness: "claude", Model: "worker-v1"},
		Reviewers: []orchestrate.Role{{Harness: "opencode", Model: "review-v1"}},
		MaxRounds: 3,
	}
	var out strings.Builder

	run, err := orchestrate.Start(context.Background(), orchestrate.Options{
		ProjectDir: dir,
		Config:     cfg,
		Slug:       runSlug,
		Mode:       "careful",
		Roles:      &roles,
		Harness: func(string, harness.Options) (harness.Adapter, error) {
			return fake, nil
		},
		Now:    func() time.Time { return fixedNow },
		Stdout: &out,
		Stderr: &out,
	})
	require.NoError(t, err, out.String())
	assert.Equal(t, orchestrate.Done, run.Status)
	require.NotNil(t, run.Roles)
	assert.Equal(t, roles.Worker, run.Roles.Worker)
	assert.Equal(t, roles.Reviewers, run.Roles.Reviewers)

	require.NotEmpty(t, fake.workerRequests)
	assert.Equal(t, "worker-v1", fake.workerRequests[0].Model)
	require.NotEmpty(t, fake.reviewerRequests)
	assert.Equal(t, "review-v1", fake.reviewerRequests[0].Model)
}

// recordingObserver collects run events for assertions.
type recordingObserver struct {
	mu     sync.Mutex
	events []orchestrate.Event
}

func (o *recordingObserver) Observe(event orchestrate.Event) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.events = append(o.events, event)
}

func (o *recordingObserver) snapshot() []orchestrate.Event {
	o.mu.Lock()
	defer o.mu.Unlock()
	return append([]orchestrate.Event(nil), o.events...)
}

func TestRunEmitsObserverEvents(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	fake := &fakeHarness{}
	observer := &recordingObserver{}
	var out strings.Builder

	run, err := orchestrate.Start(context.Background(), orchestrate.Options{
		ProjectDir: dir,
		Config:     cfg,
		Slug:       runSlug,
		Mode:       "careful",
		Observer:   observer,
		Harness: func(string, harness.Options) (harness.Adapter, error) {
			return fake, nil
		},
		Now:    func() time.Time { return fixedNow },
		Stdout: &out,
		Stderr: &out,
	})
	require.NoError(t, err, out.String())
	require.Equal(t, orchestrate.Done, run.Status)

	seen := map[orchestrate.EventKind]bool{}
	var sessions []orchestrate.Event
	var approvals []orchestrate.Event
	for _, event := range observer.snapshot() {
		seen[event.Kind] = true
		assert.Equal(t, runSlug, event.Change)
		switch event.Kind {
		case orchestrate.EventSession:
			sessions = append(sessions, event)
		case orchestrate.EventApproved:
			approvals = append(approvals, event)
		}
	}
	require.NotEmpty(t, approvals)
	require.NotEmpty(t, sessions, "a finished turn publishes its session")
	assert.Equal(t, "worker-session", sessions[0].Session)
	assert.Equal(t, 0, sessions[0].Agent)
	require.NotEmpty(t, sessions[0].Dir)
	for _, kind := range []orchestrate.EventKind{
		orchestrate.EventRunStarted,
		orchestrate.EventState,
		orchestrate.EventPhaseStarted,
		orchestrate.EventTaskStarted,
		orchestrate.EventWorkerStarted,
		orchestrate.EventWorkerDone,
		orchestrate.EventVerifyStarted,
		orchestrate.EventVerifyDone,
		orchestrate.EventReviewStarted,
		orchestrate.EventReviewDone,
		orchestrate.EventSession,
		orchestrate.EventApproved,
		orchestrate.EventHandoffStart,
		orchestrate.EventHandoffDone,
		orchestrate.EventDone,
	} {
		assert.True(t, seen[kind], "missing event %s", kind)
	}
}

func TestRunEmitsStateForSequentialAndLaneSaves(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runSequentialThenParallelDesign)
	cfg.Implement.Teams = 2
	fake := &fakeHarness{skipWorkWrite: true, onWorker: func(_ *fakeHarness, req harness.Request) error {
		return laneWork(req)
	}}
	observer := &recordingObserver{}
	out := &syncBuffer{}

	run, err := orchestrate.Start(context.Background(), orchestrate.Options{
		ProjectDir: dir,
		Config:     cfg,
		Slug:       runSlug,
		Mode:       "careful",
		Observer:   observer,
		Harness: func(string, harness.Options) (harness.Adapter, error) {
			return fake, nil
		},
		Now:    func() time.Time { return fixedNow },
		Stdout: out,
		Stderr: out,
	})
	require.NoError(t, err, out.String())
	require.Equal(t, orchestrate.Done, run.Status)

	var states int
	var afterLane int
	seenLane := false
	laneStates := make(map[int]bool)
	for _, event := range observer.snapshot() {
		if event.Lane != 0 {
			seenLane = true
		}
		if event.Kind != orchestrate.EventState {
			continue
		}
		states++
		assert.Equal(t, run.ID, event.RunID)
		if seenLane {
			afterLane++
		}
		if event.Lane == 0 {
			continue
		}
		laneStates[event.Lane] = true
		assert.Equal(t, event.Lane+1, event.Phase,
			"a lane's state trigger names that lane's phase")
	}
	assert.Positive(t, states, "a save sends a state trigger")
	assert.Positive(t, afterLane, "a lane save sends a state trigger")
	assert.Equal(t, map[int]bool{1: true, 2: true}, laneStates,
		"both group lanes send their own state trigger")
}

// TestRunKeepsVerifyBudgetAfterAFailedVerify checks the events a failed gate
// sends before the next worker turn. The save that follows the failure used to
// send zero, which wiped the dashboard's verify count.
func TestRunKeepsVerifyBudgetAfterAFailedVerify(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.Verify = gateConfig("test -f pass.txt")
	cfg.Implement.Verify.MaxFails = 3
	fake := &fakeHarness{}
	fake.onWorker = func(f *fakeHarness, req harness.Request) error {
		if req.Step.Kind != orchestrate.StepTask || f.workerCount() == 1 {
			return nil
		}
		return fsx.WriteFile(filepath.Join(req.Dir, "pass.txt"), []byte("ok\n"))
	}
	observer := &recordingObserver{}
	var out strings.Builder

	run, err := orchestrate.Start(context.Background(), orchestrate.Options{
		ProjectDir: dir,
		Config:     cfg,
		Slug:       runSlug,
		Mode:       "careful",
		Observer:   observer,
		Harness: func(string, harness.Options) (harness.Adapter, error) {
			return fake, nil
		},
		Now:    func() time.Time { return fixedNow },
		Stdout: &out,
		Stderr: &out,
	})
	require.NoError(t, err, out.String())
	require.Equal(t, orchestrate.Done, run.Status)

	events := observer.snapshot()
	failed := -1
	for i, event := range events {
		if event.Kind == orchestrate.EventVerifyDone && strings.HasPrefix(event.Verify, "failed") {
			failed = i
			break
		}
	}
	require.NotEqual(t, -1, failed, "the first task's verify fails once")

	nextWorker := -1
	for i := failed + 1; i < len(events); i++ {
		if events[i].Kind == orchestrate.EventWorkerStarted {
			nextWorker = i
			break
		}
	}
	require.NotEqual(t, -1, nextWorker, "a fix round starts a worker turn")

	save := -1
	for i := failed + 1; i < nextWorker; i++ {
		if events[i].Kind == orchestrate.EventState {
			save = i
			break
		}
	}
	require.NotEqual(t, -1, save, "the failed gate saves its budget")

	for _, event := range events[save : nextWorker+1] {
		assert.Equal(t, 1, event.VerifyFails, "%s lost the verify count", event.Kind)
		assert.Equal(t, 3, event.MaxVerifyFails, "%s lost the verify budget", event.Kind)
	}
}

func TestRunSavesTaskTimeAndSpend(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	usage := &harness.Usage{InputTokens: 10, OutputTokens: 2, CostUSD: 0.25, HasCost: true}
	fake := &fakeHarness{usage: usage}
	var clockMu sync.Mutex
	clock := fixedNow
	now := func() time.Time {
		clockMu.Lock()
		defer clockMu.Unlock()
		return clock
	}
	fake.onWorker = func(_ *fakeHarness, req harness.Request) error {
		if req.Step.Kind == orchestrate.StepHandoff {
			return nil
		}
		clockMu.Lock()
		clock = clock.Add(5 * time.Second)
		clockMu.Unlock()
		return nil
	}
	observer := &recordingObserver{}

	run, err := orchestrate.Start(context.Background(), orchestrate.Options{
		ProjectDir: dir,
		Config:     cfg,
		Slug:       runSlug,
		Mode:       "careful",
		Observer:   observer,
		Harness: func(string, harness.Options) (harness.Adapter, error) {
			return fake, nil
		},
		Now: now,
	})

	require.NoError(t, err)
	require.NotEmpty(t, run.Checkpoints)
	first := run.Checkpoints[0]
	assert.GreaterOrEqual(t, first.Usage.DurationMS, int64(5000), "the task clock covers the worker turn")
	assert.True(t, first.Usage.HasCost)
	assert.InDelta(t, 0.25, first.Usage.CostUSD, 0.0001)
}

func TestRunChangesRolesAtPhaseBoundary(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	fake := &fakeHarness{}
	var calls int
	var requestedPhase int
	var out strings.Builder

	run, err := orchestrate.Start(context.Background(), orchestrate.Options{
		ProjectDir: dir,
		Config:     cfg,
		Slug:       runSlug,
		Mode:       "careful",
		SelectRoles: func(_ context.Context, req orchestrate.RoleRequest) (*orchestrate.Roles, error) {
			calls++
			requestedPhase = req.Phase
			roles := req.Current
			roles.Worker = orchestrate.Role{Harness: "claude", Model: "phase-two"}
			return &roles, nil
		},
		Harness: func(string, harness.Options) (harness.Adapter, error) {
			return fake, nil
		},
		Now:    func() time.Time { return fixedNow },
		Stdout: &out,
		Stderr: &out,
	})
	require.NoError(t, err, out.String())
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.Equal(t, 1, calls, "the phase boundary asks once")
	assert.Equal(t, 2, requestedPhase)
	require.NotNil(t, run.Roles)
	assert.Equal(t, "phase-two", run.Roles.Worker.Model)

	var phaseTwo *harness.Request
	for i := range fake.workerRequests {
		if fake.workerRequests[i].Step.Kind == orchestrate.StepTask &&
			fake.workerRequests[i].Step.Phase == 2 {
			phaseTwo = &fake.workerRequests[i]
			break
		}
	}
	require.NotNil(t, phaseTwo, "phase 2 ran a worker turn")
	assert.Equal(t, "phase-two", phaseTwo.Model)
}

func TestRunFollowsPhaseRosterWithoutPicking(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	// Phase-scoped reviewers keep the handoff check, so the roster applies to
	// every review turn.
	cfg.Implement.ReviewerSession = "phase"
	fake := &fakeHarness{}
	roster := []orchestrate.PhaseLineup{
		{
			Phase:     1,
			PhaseName: "Storage",
			Worker:    orchestrate.Role{Harness: "claude", Model: "phase-one-worker"},
			Reviewers: []orchestrate.Role{{Harness: "opencode", Model: "phase-one-reviewer"}},
		},
		{
			Phase:     2,
			PhaseName: "API",
			Worker:    orchestrate.Role{Harness: "claude", Model: "phase-two-worker"},
			Reviewers: []orchestrate.Role{{Harness: "opencode", Model: "phase-two-reviewer"}},
		},
	}
	var out strings.Builder
	run, err := orchestrate.Start(context.Background(), orchestrate.Options{
		ProjectDir: dir,
		Config:     cfg,
		Slug:       runSlug,
		Mode:       "careful",
		Roster:     roster,
		Harness: func(string, harness.Options) (harness.Adapter, error) {
			return fake, nil
		},
		Now:    func() time.Time { return fixedNow },
		Stdout: &out,
		Stderr: &out,
	})
	require.NoError(t, err, out.String())
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.Equal(t, roster, run.Roster)

	var phaseOne, phaseTwo *harness.Request
	for i := range fake.workerRequests {
		step := fake.workerRequests[i].Step
		if step.Kind != orchestrate.StepTask {
			continue
		}
		switch step.Phase {
		case 1:
			phaseOne = &fake.workerRequests[i]
		case 2:
			phaseTwo = &fake.workerRequests[i]
		}
	}
	require.NotNil(t, phaseOne, "phase 1 ran a worker turn")
	require.NotNil(t, phaseTwo, "phase 2 ran a worker turn")
	assert.Equal(t, "phase-one-worker", phaseOne.Model)
	assert.Equal(t, "phase-two-worker", phaseTwo.Model)

	require.Len(t, fake.reviewerRequests, 4, "each task and handoff gets a review")
	for i, request := range fake.reviewerRequests {
		want := "phase-one-reviewer"
		if i >= 2 {
			want = "phase-two-reviewer"
		}
		assert.Equal(t, want, request.Model, "reviewer %d", i+1)
	}
}

func TestRunPickerUpdatesRosterAtBoundary(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	fake := &fakeHarness{}
	planned := orchestrate.Role{Harness: "claude", Model: "planned"}
	roster := []orchestrate.PhaseLineup{
		{
			Phase:     1,
			PhaseName: "Storage",
			Worker:    planned,
			Reviewers: []orchestrate.Role{{Harness: "opencode", Model: "reviewer"}},
		},
		{
			Phase:     2,
			PhaseName: "API",
			Worker:    planned,
			Reviewers: []orchestrate.Role{{Harness: "opencode", Model: "reviewer"}},
		},
	}
	var requested orchestrate.Roles
	var out strings.Builder
	run, err := orchestrate.Start(context.Background(), orchestrate.Options{
		ProjectDir: dir,
		Config:     cfg,
		Slug:       runSlug,
		Mode:       "careful",
		Roster:     roster,
		SelectRoles: func(_ context.Context, req orchestrate.RoleRequest) (*orchestrate.Roles, error) {
			requested = req.Current
			roles := req.Current
			roles.Worker = orchestrate.Role{Harness: "claude", Model: "picked"}
			return &roles, nil
		},
		Harness: func(string, harness.Options) (harness.Adapter, error) {
			return fake, nil
		},
		Now:    func() time.Time { return fixedNow },
		Stdout: &out,
		Stderr: &out,
	})
	require.NoError(t, err, out.String())
	assert.Equal(t, "planned", requested.Worker.Model, "the picker starts from the plan")

	updated, ok := orchestrate.FindLineup(run.Roster, 2)
	require.True(t, ok)
	assert.Equal(t, "picked", updated.Worker.Model, "the picker's change is saved in the roster")

	var phaseTwo *harness.Request
	for i := range fake.workerRequests {
		step := fake.workerRequests[i].Step
		if step.Kind == orchestrate.StepTask && step.Phase == 2 {
			phaseTwo = &fake.workerRequests[i]
		}
	}
	require.NotNil(t, phaseTwo)
	assert.Equal(t, "picked", phaseTwo.Model)
}

func TestRunRejectsInvalidRosterBeforeWorktree(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	out := &strings.Builder{}

	_, err := orchestrate.Start(context.Background(), orchestrate.Options{
		ProjectDir: dir,
		Config:     cfg,
		Slug:       runSlug,
		Mode:       "careful",
		Roster: []orchestrate.PhaseLineup{
			{Phase: 1, PhaseName: "Storage"},
		},
		Harness: func(string, harness.Options) (harness.Adapter, error) {
			return &fakeHarness{}, nil
		},
		Now:    func() time.Time { return fixedNow },
		Stdout: out,
		Stderr: out,
	})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "roster")
	assert.Contains(t, err.Error(), "has no harness")
	runs, listErr := orchestrate.NewStore(dir).List()
	require.NoError(t, listErr)
	assert.Empty(t, runs, "an invalid roster does not create a run")
	assert.NoDirExists(t, filepath.Join(dir, ".good-vibes", "worktrees"))
}

func TestStartRejectsPlanWithNewRunOptions(t *testing.T) {
	t.Parallel()
	_, err := orchestrate.Start(context.Background(), orchestrate.Options{
		ProjectDir: t.TempDir(),
		Slug:       runSlug,
		Plan:       &orchestrate.ResumePlan{RunID: "run-1"},
		Roles:      &orchestrate.Roles{},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "cannot be combined")

	_, err = orchestrate.Start(context.Background(), orchestrate.Options{
		ProjectDir: t.TempDir(),
		Slug:       runSlug,
		Plan:       &orchestrate.ResumePlan{RunID: "run-1"},
		Final:      &orchestrate.FinalLineup{},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "cannot be combined")
}

func TestStartPlanForRunThatFinishedReturnsDone(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	runs := orchestrate.NewStore(dir)
	run, err := runs.New(runSlug, "careful", fixedNow)
	require.NoError(t, err)
	run.Status = orchestrate.Done
	run.Worktree = runWorktree(t, dir)
	run.Branch = runSlug
	run.Base = "abc"
	require.NoError(t, runs.Save(run))

	_, err = orchestrate.Start(context.Background(), orchestrate.Options{
		ProjectDir: dir,
		Config:     cfg,
		Slug:       runSlug,
		Plan:       &orchestrate.ResumePlan{RunID: run.ID},
		Harness: func(string, harness.Options) (harness.Adapter, error) {
			return &fakeHarness{}, nil
		},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "is done")
}

func TestRunResumePlanFinalWorkerMatchesRun(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.Final.Verify = gateConfig("test -f final-fixed")
	roles := orchestrate.Roles{
		Worker:    orchestrate.Role{Harness: "claude", Model: "saved-worker"},
		MaxRounds: 3,
	}
	roster := []orchestrate.PhaseLineup{{
		Phase:     1,
		PhaseName: "Storage",
		Worker:    orchestrate.Role{Harness: "claude", Model: "roster-worker"},
	}}
	blocking := &fakeHarness{blockWorkerCall: 1}
	var out strings.Builder
	stopped, err := orchestrate.Start(context.Background(), orchestrate.Options{
		ProjectDir: dir,
		Config:     cfg,
		Slug:       runSlug,
		Mode:       "careful",
		Roles:      &roles,
		Roster:     roster,
		Harness: func(string, harness.Options) (harness.Adapter, error) {
			return blocking, nil
		},
		Now:    func() time.Time { return fixedNow },
		Stdout: &out,
		Stderr: &out,
	})
	require.ErrorIs(t, err, orchestrate.ErrStopped, out.String())

	runs := orchestrate.NewStore(dir)
	stored, err := runs.Load(stopped.ID)
	require.NoError(t, err)
	stored.Roles = &roles
	stored.Final = nil
	require.NoError(t, runs.Save(stored))

	plan := loadResumePlan(t, dir, cfg, stopped.ID)
	require.NotNil(t, plan.Final)
	assert.Equal(t, "roster-worker", plan.Final.Worker.Model,
		"the plan inherits the last phase's roster worker")

	resumed := &fakeHarness{onWorker: func(_ *fakeHarness, req harness.Request) error {
		if req.Step.Kind == orchestrate.StepFinalFix {
			return fsx.WriteFile(filepath.Join(req.Dir, "final-fixed"), []byte("fixed\n"))
		}
		return nil
	}}
	out.Reset()
	run, err := orchestrate.Start(context.Background(), orchestrate.Options{
		ProjectDir: dir,
		Config:     cfg,
		Slug:       runSlug,
		Mode:       "careful",
		Plan:       plan,
		Harness: func(string, harness.Options) (harness.Adapter, error) {
			return resumed, nil
		},
		Now:    func() time.Time { return fixedNow },
		Stdout: &out,
		Stderr: &out,
	})
	require.NoError(t, err, out.String())
	assert.Equal(t, orchestrate.Done, run.Status)

	var final *harness.Request
	for i := range resumed.workerRequests {
		if resumed.workerRequests[i].Step.Kind == orchestrate.StepFinalFix {
			final = &resumed.workerRequests[i]
		}
	}
	require.NotNil(t, final, "the final gate runs a worker")
	assert.Equal(t, plan.Final.Worker.Model, final.Model,
		"the run uses the plan's final worker")
}

func TestRunResumeAppliesPickedRoles(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	roles := orchestrate.Roles{
		Worker:    orchestrate.Role{Harness: "claude", Model: "saved-worker"},
		Reviewers: []orchestrate.Role{{Harness: "opencode", Model: "saved-reviewer"}},
		MaxRounds: 3,
	}
	stopped := startBlockedRun(t, dir, cfg, roles)

	picked := roles
	picked.Worker = orchestrate.Role{Harness: "claude", Model: "picked-worker"}
	run, resumed := resumeWithRoles(t, dir, cfg, stopped.ID, &picked)

	assert.Equal(t, orchestrate.Done, run.Status)
	require.NotNil(t, run.Roles)
	assert.Equal(t, "picked-worker", run.Roles.Worker.Model)
	require.NotEmpty(t, resumed.workerRequests)
	assert.Equal(t, "picked-worker", resumed.workerRequests[0].Model)
}

func TestRunResumeKeepsSavedRoles(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	roles := orchestrate.Roles{
		Worker:    orchestrate.Role{Harness: "claude", Model: "saved-worker"},
		Reviewers: []orchestrate.Role{{Harness: "opencode", Model: "saved-reviewer"}},
		MaxRounds: 3,
	}
	stopped := startBlockedRun(t, dir, cfg, roles)

	run, resumed := resumeWithRoles(t, dir, cfg, stopped.ID, nil)

	assert.Equal(t, orchestrate.Done, run.Status)
	require.NotNil(t, run.Roles)
	assert.Equal(t, "saved-worker", run.Roles.Worker.Model)
	require.NotEmpty(t, resumed.workerRequests)
	assert.Equal(t, "saved-worker", resumed.workerRequests[0].Model)
}

func TestRunSavesSettings(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	require.NoError(t, fsx.WriteFile(
		filepath.Join(dir, "saved.md"),
		[]byte("SAVED CONTEXT\n"),
	))
	cfg.Implement.ReviewerSession = "phase"
	cfg.Implement.ReviewCadence = "task"
	cfg.Implement.ReviewContext = []string{"saved.md"}
	cfg.Implement.Final.Ship = []string{config.ShipMerge}
	cfg.Implement.Verify.MaxFails = 4
	stopped := startBlockedRun(t, dir, cfg, orchestrate.Roles{
		Worker:    orchestrate.Role{Harness: "claude", Tier: "mid"},
		Reviewers: []orchestrate.Role{{Harness: "claude", Tier: "top"}},
		MaxRounds: 3,
	})

	stored, err := orchestrate.NewStore(dir).Load(stopped.ID)
	require.NoError(t, err)
	assert.Equal(t, "careful", stored.Profile)
	assert.Equal(t, "phase", stored.Settings.ReviewerSession)
	assert.Equal(t, "task", stored.Settings.ReviewCadence)
	assert.Equal(t, []string{"saved.md"}, stored.Settings.ReviewContext)
	assert.Equal(t, cfg.Implement.Prompts, stored.Settings.Prompts)
	assert.Equal(t, 4, stored.Settings.VerifyMaxFails)
	assert.Equal(t, []string{config.ShipMerge}, stored.Settings.Ship)
}

func TestRunResumeUsesSavedSettings(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	require.NoError(t, fsx.WriteFile(
		filepath.Join(dir, "saved.md"),
		[]byte("SAVED CONTEXT\n"),
	))
	require.NoError(t, fsx.WriteFile(
		filepath.Join(dir, "new.md"),
		[]byte("NEW CONTEXT\n"),
	))
	cfg.Implement.ReviewerSession = "phase"
	cfg.Implement.ReviewCadence = "task"
	cfg.Implement.ReviewContext = []string{"saved.md"}
	cfg.Implement.Final.Ship = []string{config.ShipMerge}
	stopped := startBlockedRun(t, dir, cfg, orchestrate.Roles{
		Worker:    orchestrate.Role{Harness: "claude", Tier: "mid"},
		Reviewers: []orchestrate.Role{{Harness: "claude", Tier: "top"}},
		MaxRounds: 3,
	})

	changed := cfg
	changed.Implement.ReviewerSession = "task"
	changed.Implement.ReviewCadence = "phase"
	changed.Implement.ReviewContext = []string{"new.md"}
	changed.Implement.Final.Ship = []string{config.ShipCheckout}
	run, resumed := resumeWithRoles(t, dir, changed, stopped.ID, nil)

	assert.Equal(t, orchestrate.Done, run.Status)
	assert.Equal(t, "careful", run.Profile, "a resume keeps the saved profile label")
	assert.Equal(t, "phase", run.Settings.ReviewerSession)
	assert.Equal(t, "task", run.Settings.ReviewCadence)
	assert.Equal(
		t,
		[]string{config.ShipMerge},
		run.Settings.Ship,
		"a resume keeps the saved ship recipe",
	)
	require.NotEmpty(t, resumed.reviewerRequests)
	taskReviews := 0
	for _, request := range resumed.reviewerRequests {
		if request.Step.Kind == orchestrate.StepHandoffReview {
			continue
		}
		taskReviews++
		assert.Contains(t, request.Prompt, "SAVED CONTEXT")
		assert.NotContains(t, request.Prompt, "NEW CONTEXT")
	}
	assert.Positive(t, taskReviews)
}

func TestRunResumeKeepsSavedPromptOverrides(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	require.NoError(t, fsx.WriteFile(
		filepath.Join(dir, "saved-reviewer.md"),
		[]byte("SAVED REVIEWER PROMPT for {{.Slug}}\n\n{{.Context}}\n"),
	))
	cfg.Implement.Prompts.Reviewer = "saved-reviewer.md"
	stopped := startBlockedRun(t, dir, cfg, orchestrate.Roles{
		Worker:    orchestrate.Role{Harness: "fake"},
		Reviewers: []orchestrate.Role{{Harness: "fake"}},
		MaxRounds: 3,
	})

	require.NoError(t, fsx.WriteFile(
		filepath.Join(dir, "new-reviewer.md"),
		[]byte("NEW REVIEWER PROMPT for {{.Slug}}\n\n{{.Context}}\n"),
	))
	changed := cfg
	changed.Implement.Prompts.Reviewer = "new-reviewer.md"
	run, resumed := resumeWithRoles(t, dir, changed, stopped.ID, nil)

	assert.Equal(t, orchestrate.Done, run.Status)
	require.NotEmpty(t, resumed.reviewerRequests)
	for _, request := range resumed.reviewerRequests {
		assert.Contains(t, request.Prompt, "SAVED REVIEWER PROMPT")
		assert.NotContains(t, request.Prompt, "NEW REVIEWER PROMPT")
	}
}

func TestRunResumeOldRunWithoutLineupCadenceUsesSavedSetting(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.ReviewCadence = config.CadencePhase
	stopped := startBlockedRun(t, dir, cfg, orchestrate.Roles{
		Worker:    orchestrate.Role{Harness: "fake"},
		Reviewers: []orchestrate.Role{{Harness: "fake"}},
		MaxRounds: 3,
	})

	stored, err := orchestrate.NewStore(dir).Load(stopped.ID)
	require.NoError(t, err)
	require.NotNil(t, stored.Roles)
	assert.Empty(t, stored.Roles.Cadence, "a run saved before per-phase cadence has none")

	changed := cfg
	changed.Implement.ReviewCadence = config.CadenceChange
	run, resumed := resumeWithRoles(t, dir, changed, stopped.ID, nil)

	assert.Equal(t, orchestrate.Done, run.Status)
	resumed.mu.Lock()
	defer resumed.mu.Unlock()
	require.Len(t, resumed.reviewerRequests, 2, "the saved phase cadence still reviews each phase")
	for _, request := range resumed.reviewerRequests {
		assert.Equal(t, orchestrate.StepPhaseReview, request.Step.Kind)
	}
}

func TestRunResumeKeepsSavedFinalLineupAfterConfigChanges(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.ReviewCadence = config.CadenceChange
	cfg.Implement.Final.Reviewers = []string{"fake"}
	stopped := startBlockedRun(t, dir, cfg, orchestrate.Roles{
		Worker:    orchestrate.Role{Harness: "fake"},
		Reviewers: []orchestrate.Role{{Harness: "fake"}},
		MaxRounds: 3,
	})

	stored, err := orchestrate.NewStore(dir).Load(stopped.ID)
	require.NoError(t, err)
	require.NotNil(t, stored.Final)

	changed := cfg
	changed.Implement.ReviewCadence = config.CadencePhase
	changed.Implement.Final.Reviewers = []string{"opencode:top"}
	run, _ := resumeWithRoles(t, dir, changed, stopped.ID, nil)

	assert.Equal(t, orchestrate.Done, run.Status)
	require.NotNil(t, run.Final)
	assert.Equal(t, stored.Final.Reviewers, run.Final.Reviewers,
		"a config edit cannot drop the saved final reviewers")
	assert.Equal(t, "final", run.Final.ReviewersFrom)
}

func TestRunResumeWithoutSettingsUsesConfig(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	require.NoError(t, fsx.WriteFile(
		filepath.Join(dir, "saved.md"),
		[]byte("SAVED CONTEXT\n"),
	))
	require.NoError(t, fsx.WriteFile(
		filepath.Join(dir, "new.md"),
		[]byte("NEW CONTEXT\n"),
	))
	cfg.Implement.ReviewContext = []string{"saved.md"}
	stopped := startBlockedRun(t, dir, cfg, orchestrate.Roles{
		Worker:    orchestrate.Role{Harness: "claude", Tier: "mid"},
		Reviewers: []orchestrate.Role{{Harness: "claude", Tier: "top"}},
		MaxRounds: 3,
	})

	runs := orchestrate.NewStore(dir)
	stored, err := runs.Load(stopped.ID)
	require.NoError(t, err)
	stored.Settings = orchestrate.RunSettings{}
	require.NoError(t, runs.Save(stored))

	changed := cfg
	changed.Implement.ReviewerSession = "phase"
	changed.Implement.ReviewContext = []string{"new.md"}
	run, resumed := resumeWithRoles(t, dir, changed, stopped.ID, nil)

	assert.Equal(t, orchestrate.Done, run.Status)
	require.NotEmpty(t, resumed.reviewerRequests)
	taskReviews := 0
	for _, request := range resumed.reviewerRequests {
		if request.Step.Kind == orchestrate.StepHandoffReview {
			continue
		}
		taskReviews++
		assert.Contains(t, request.Prompt, "NEW CONTEXT")
		assert.NotContains(t, request.Prompt, "SAVED CONTEXT")
	}
	assert.Positive(t, taskReviews)
}

func TestRunSavesTeamsOption(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runConflictDesign)
	cfg.Implement.Teams = 1
	fake := &fakeHarness{skipWorkWrite: true}

	var mu sync.Mutex
	started := 0
	allAtOnce := false
	released := false
	release := make(chan struct{})
	unblock := func() {
		mu.Lock()
		defer mu.Unlock()
		if released {
			return
		}
		released = true
		close(release)
	}
	fake.onWorker = func(_ *fakeHarness, req harness.Request) error {
		if workerPhase(req) == 0 {
			return nil
		}
		mu.Lock()
		started++
		if started == 3 && !released {
			allAtOnce = true
			released = true
			close(release)
		}
		mu.Unlock()
		<-release
		return laneWork(req)
	}
	// A run that cannot start three lanes would otherwise wait forever.
	go func() {
		time.Sleep(10 * time.Second)
		unblock()
	}()

	var out strings.Builder
	run, err := orchestrate.Start(context.Background(), orchestrate.Options{
		ProjectDir: dir,
		Config:     cfg,
		Slug:       runSlug,
		Mode:       "careful",
		Teams:      3,
		Harness: func(string, harness.Options) (harness.Adapter, error) {
			return fake, nil
		},
		Now:    func() time.Time { return fixedNow },
		Stdout: &out,
		Stderr: &out,
	})
	require.NoError(t, err, out.String())
	assert.Equal(t, orchestrate.Done, run.Status)

	mu.Lock()
	assert.True(t, allAtOnce, "a new run with three teams starts three lanes at once")
	assert.Equal(t, 3, started)
	mu.Unlock()

	stored, err := orchestrate.NewStore(dir).Load(run.ID)
	require.NoError(t, err)
	assert.Equal(t, 3, stored.Settings.Teams, "a new run saves the picked count")
	assert.Contains(t, out.String(), "up to 3 teams")
}

func TestRunResumeUsesSavedTeams(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runSequentialThenParallelDesign)
	stopped := startStoppedRun(t, dir, cfg, 3)

	changed := cfg
	changed.Implement.Teams = 1
	run, output := resumeWithTeams(t, dir, changed, stopped.ID, 0)

	assert.Equal(t, orchestrate.Done, run.Status)
	assert.Equal(t, 3, run.Settings.Teams)
	assert.Contains(t, output, "up to 3 teams", "a resume uses the saved count over config")
}

func TestRunResumeTeamsOptionOverridesSaved(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runSequentialThenParallelDesign)
	stopped := startStoppedRun(t, dir, cfg, 3)

	changed := cfg
	changed.Implement.Teams = 1
	run, output := resumeWithTeams(t, dir, changed, stopped.ID, 2)

	assert.Equal(t, orchestrate.Done, run.Status)
	assert.Equal(t, 2, run.Settings.Teams, "a resume saves the count it picked")
	assert.Contains(t, output, "up to 2 teams")
}

func TestRunResumeWithoutSavedTeamsUsesConfig(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runSequentialThenParallelDesign)
	stopped := startStoppedRun(t, dir, cfg, 1)

	runs := orchestrate.NewStore(dir)
	stored, err := runs.Load(stopped.ID)
	require.NoError(t, err)
	stored.Settings.Teams = 0
	require.NoError(t, runs.Save(stored))

	changed := cfg
	changed.Implement.Teams = 2
	run, output := resumeWithTeams(t, dir, changed, stopped.ID, 0)

	assert.Equal(t, orchestrate.Done, run.Status)
	assert.Contains(t, output, "up to 2 teams", "an old run reads the config value")
}

// startStoppedRun starts a run with a team count and stops it during the first
// worker turn, before it reaches a parallel group.
func startStoppedRun(
	t *testing.T,
	dir string,
	cfg config.Config,
	teams int,
) *orchestrate.Run {
	t.Helper()
	blocking := &fakeHarness{blockWorkerCall: 1}
	out := &strings.Builder{}
	stopped, err := orchestrate.Start(context.Background(), orchestrate.Options{
		ProjectDir: dir,
		Config:     cfg,
		Slug:       runSlug,
		Mode:       "careful",
		Teams:      teams,
		Harness: func(string, harness.Options) (harness.Adapter, error) {
			return blocking, nil
		},
		Now:    func() time.Time { return fixedNow },
		Stdout: out,
		Stderr: out,
	})
	require.ErrorIs(t, err, orchestrate.ErrStopped, out.String())
	require.NotNil(t, stopped)
	return stopped
}

// resumeWithTeams continues a stopped run with a team count and a fake that
// writes disjoint lane files so a group can land.
func resumeWithTeams(
	t *testing.T,
	dir string,
	cfg config.Config,
	id string,
	teams int,
) (*orchestrate.Run, string) {
	t.Helper()
	resumed := &fakeHarness{skipWorkWrite: true}
	resumed.onWorker = func(_ *fakeHarness, req harness.Request) error { return laneWork(req) }
	out := &strings.Builder{}
	plan := loadResumePlan(t, dir, cfg, id)
	if teams > 0 {
		plan.Teams = teams
	}
	run, err := orchestrate.Start(context.Background(), orchestrate.Options{
		ProjectDir: dir,
		Config:     cfg,
		Slug:       runSlug,
		Mode:       "careful",
		Plan:       plan,
		Harness: func(string, harness.Options) (harness.Adapter, error) {
			return resumed, nil
		},
		Now:    func() time.Time { return fixedNow },
		Stdout: out,
		Stderr: out,
	})
	require.NoError(t, err, out.String())
	return run, out.String()
}

func TestRunResumeFollowsSavedRoster(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	roster := []orchestrate.PhaseLineup{
		{
			Phase:     1,
			PhaseName: "Storage",
			Worker:    orchestrate.Role{Harness: "claude", Model: "phase-one-worker"},
			Reviewers: []orchestrate.Role{{Harness: "opencode", Model: "phase-one-reviewer"}},
		},
		{
			Phase:     2,
			PhaseName: "API",
			Worker:    orchestrate.Role{Harness: "claude", Model: "phase-two-worker"},
			Reviewers: []orchestrate.Role{{Harness: "opencode", Model: "phase-two-reviewer"}},
		},
	}
	blocking := &fakeHarness{blockWorkerCall: 1}
	var out strings.Builder
	stopped, err := orchestrate.Start(context.Background(), orchestrate.Options{
		ProjectDir: dir,
		Config:     cfg,
		Slug:       runSlug,
		Mode:       "careful",
		Roster:     roster,
		Harness: func(string, harness.Options) (harness.Adapter, error) {
			return blocking, nil
		},
		Now:    func() time.Time { return fixedNow },
		Stdout: &out,
		Stderr: &out,
	})
	require.ErrorIs(t, err, orchestrate.ErrStopped, out.String())
	require.NotNil(t, stopped)
	require.Equal(t, roster, stopped.Roster)

	run, resumed := resumeWithRoles(t, dir, cfg, stopped.ID, nil)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.Equal(t, roster, run.Roster, "a resume keeps the saved roster")

	var phaseTwo *harness.Request
	for i := range resumed.workerRequests {
		step := resumed.workerRequests[i].Step
		if step.Kind == orchestrate.StepTask && step.Phase == 2 {
			phaseTwo = &resumed.workerRequests[i]
		}
	}
	require.NotNil(t, phaseTwo, "the resume reaches phase 2")
	assert.Equal(t, "phase-two-worker", phaseTwo.Model)
}

// startBlockedRun starts a run and stops it during the first worker turn.
func startBlockedRun(
	t *testing.T,
	dir string,
	cfg config.Config,
	roles orchestrate.Roles,
) *orchestrate.Run {
	t.Helper()
	blocking := &fakeHarness{blockWorkerCall: 1}
	out := &strings.Builder{}
	stopped, err := orchestrate.Start(context.Background(), orchestrate.Options{
		ProjectDir: dir,
		Config:     cfg,
		Slug:       runSlug,
		Mode:       "careful",
		Roles:      &roles,
		Harness: func(string, harness.Options) (harness.Adapter, error) {
			return blocking, nil
		},
		Now:    func() time.Time { return fixedNow },
		Stdout: out,
		Stderr: out,
	})
	require.ErrorIs(t, err, orchestrate.ErrStopped, out.String())
	require.NotNil(t, stopped)
	return stopped
}

// resumeWithRoles continues a stopped run with an optional new lineup.
func resumeWithRoles(
	t *testing.T,
	dir string,
	cfg config.Config,
	id string,
	roles *orchestrate.Roles,
) (*orchestrate.Run, *fakeHarness) {
	t.Helper()
	resumed := &fakeHarness{}
	out := &strings.Builder{}
	plan := loadResumePlan(t, dir, cfg, id)
	if roles != nil {
		plan.Roles = *roles
	}
	run, err := orchestrate.Start(context.Background(), orchestrate.Options{
		ProjectDir: dir,
		Config:     cfg,
		Slug:       runSlug,
		Mode:       "careful",
		Plan:       plan,
		Harness: func(string, harness.Options) (harness.Adapter, error) {
			return resumed, nil
		},
		Now:    func() time.Time { return fixedNow },
		Stdout: out,
		Stderr: out,
	})
	require.NoError(t, err, out.String())
	return run, resumed
}

func TestRunParallelGroupAtFirstPhaseWithUncommittedChange(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runParallelThenSequentialDesign)
	// The change folder is often untracked on the main tree. Only the run
	// worktree holds it before the first checkpoint.
	gitRun(t, dir, "rm", "-r", "-q", "--cached", "changes")
	gitRun(t, dir, "commit", "-q", "-m", "untrack change")
	cfg.Implement.Teams = 2
	fake := &fakeHarness{skipWorkWrite: true}
	fake.onWorker = func(_ *fakeHarness, req harness.Request) error { return laneWork(req) }

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	require.Len(t, run.Checkpoints, 3)
	assert.Equal(t, "phase-1", run.Checkpoints[0].Name)
	assert.Equal(t, "phase-2", run.Checkpoints[1].Name)
	assert.FileExists(t, filepath.Join(runWorktree(t, dir), "lane-p1.txt"))
	assert.FileExists(t, filepath.Join(runWorktree(t, dir), "lane-p2.txt"))
}

const runEarlyConflictDesign = `# Design: Rate limit the API

## Context

Traffic is uneven.

## Approach

Count per key.

## Verification

Integration test with Redis.

## Risks

Limits can be too tight.

## TODO

### Phase 1: One
Parallel: surfaces
- [ ] First task

### Phase 2: Two
Parallel: surfaces
- [ ] Second task

### Phase 3: Three
Parallel: surfaces
- [ ] Third task
`

func TestRunParallelGroupEarlyConflictThenCombinedVerifyFailure(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runEarlyConflictDesign)
	cfg.Implement.Teams = 3
	// One round per integration: a second integration in the group must get
	// its own budget instead of inheriting the first one's spent rounds.
	cfg.Implement.MaxRounds = 1
	cfg.Implement.Verify = gateConfig(
		`! grep -q '<<<<<<<' shared.txt 2>/dev/null`,
		`test "$(ls lane-p*.txt 2>/dev/null | wc -l | tr -d ' ')" -le 2`,
	)
	fake := &fakeHarness{skipWorkWrite: true}
	var conflictTurns, verifyTurns int
	fake.onWorker = func(_ *fakeHarness, req harness.Request) error {
		switch {
		case req.Step.Kind == orchestrate.StepIntegrate && strings.Contains(req.Prompt, "The merge conflicted"):
			conflictTurns++
			return fsx.WriteFile(filepath.Join(req.Dir, "shared.txt"), []byte("resolved\n"))
		case req.Step.Kind == orchestrate.StepIntegrate:
			verifyTurns++
			return os.Remove(filepath.Join(req.Dir, "lane-p1.txt"))
		}
		phase := workerPhase(req)
		if phase == 0 {
			return nil
		}
		if err := laneWork(req); err != nil {
			return err
		}
		if phase > 2 {
			return nil
		}
		// Phases 1 and 2 add the same file, so phase 2 conflicts when it lands
		// before the group's last phase.
		return fsx.WriteFile(
			filepath.Join(req.Dir, "shared.txt"),
			[]byte(fmt.Sprintf("phase %d\n", phase)),
		)
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.Equal(t, 1, conflictTurns)
	assert.Equal(t, 1, verifyTurns)

	names := make([]string, 0, len(run.Checkpoints))
	phases := make([]int, 0, len(run.Checkpoints))
	for _, checkpoint := range run.Checkpoints {
		names = append(names, checkpoint.Name)
		phases = append(phases, checkpoint.Phase)
	}
	assert.Equal(t,
		[]string{"phase-1", "integrate-surfaces", "phase-3", "integrate-surfaces-2"},
		names,
	)
	assert.Equal(t, []int{1, 2, 3, 3}, phases,
		"an early conflict files under its own phase, so replay stays in design order")

	plans, err := orchestrate.CommitPlans(run, orchestrate.PerPhase, nil)
	require.NoError(t, err)
	require.Len(t, plans, 3, "one commit per group phase")
	assert.Equal(t, "resolved\n", readDesign(t, filepath.Join(runWorktree(t, dir), "shared.txt")))
}

func TestRunParallelGroupWithOneTeamHasNoSiblingRule(t *testing.T) {
	t.Parallel()
	for _, teams := range []int{1, 2} {
		dir, cfg := newRunProjectWithDesign(t, runParallelDesign)
		cfg.Implement.Teams = teams
		fake := &fakeHarness{skipWorkWrite: true}
		fake.onWorker = func(_ *fakeHarness, req harness.Request) error { return laneWork(req) }

		run, output, err := startRun(t, dir, cfg, fake, false)
		require.NoError(t, err, output)
		require.Equal(t, orchestrate.Done, run.Status)

		sibling := 0
		fake.mu.Lock()
		for _, request := range fake.workerRequests {
			if strings.Contains(request.Prompt, "running in parallel elsewhere") {
				sibling++
			}
		}
		fake.mu.Unlock()
		if teams == 1 {
			assert.Zero(t, sibling, "one team runs the group in order, as without Parallel: lines")
		} else {
			assert.Equal(t, 2, sibling, "each lane marks its sibling off-limits")
		}
	}
}

func TestRunParallelGroupResumesLanePhaseReviewAtFix(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runParallelDesign)
	cfg.Implement.Teams = 2
	cfg.Implement.ReviewCadence = "phase"
	cfg.Implement.MaxRounds = 1
	blocking := &fakeHarness{skipWorkWrite: true}
	blocking.onWorker = func(_ *fakeHarness, req harness.Request) error { return laneWork(req) }
	blocking.onReviewer = func(_ *fakeHarness, path string) error {
		if strings.Contains(filepath.Base(path), "review-p1-") {
			return writeVerdict(path, "changes", "- the phase leaves a gap")
		}
		return approveReview(path)
	}

	stopped, output, err := startRun(t, dir, cfg, blocking, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	require.NotNil(t, stopped.Group)
	assert.True(t, stopped.Group.Lanes[0].PhaseReview, "the lane saves its pending phase review")

	approving := &fakeHarness{skipWorkWrite: true}
	approving.onWorker = func(_ *fakeHarness, req harness.Request) error { return laneWork(req) }
	resumed, output, err := startRun(t, dir, cfg, approving, true)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, resumed.Status)
	approving.mu.Lock()
	defer approving.mu.Unlock()
	require.NotEmpty(t, approving.workerRequests)
	assert.Equal(t,
		orchestrate.StepPhaseFix, approving.workerRequests[0].Step.Kind,
		"the resume starts at the lane's phase fix turn",
	)
	assert.Equal(t, 1, approving.workerRequests[0].Step.Phase)
}

func TestRunParallelGroupReplaysLandingAfterCrash(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runConflictDesign)
	cfg.Implement.Teams = 3
	cfg.Implement.MaxRounds = 1
	cfg.Implement.Verify = gateConfig(`! grep -q '<<<<<<<' shared.txt`)
	stuck := &fakeHarness{skipWorkWrite: true}
	stuck.onWorker = func(_ *fakeHarness, req harness.Request) error { return conflictingLaneWork(req) }

	stopped, output, err := startRun(t, dir, cfg, stuck, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	require.NotNil(t, stopped.Group)
	require.True(t, stopped.Group.Integrating)

	// Simulate a crash after the conflicted tree was written but before the
	// integration problem was saved: the markers are in the run worktree and
	// the state still says the lane is waiting to land.
	stopped.Group.Integrating = false
	stopped.Group.Problem = nil
	stopped.Group.Round = 0
	require.NoError(t, orchestrate.NewStore(dir).Save(stopped))

	fixing := &fakeHarness{skipWorkWrite: true}
	var markers int
	fixing.onWorker = func(_ *fakeHarness, req harness.Request) error {
		if req.Step.Kind == orchestrate.StepIntegrate {
			markers = strings.Count(readDesign(t, filepath.Join(req.Dir, "shared.txt")), "<<<<<<<")
			return fsx.WriteFile(filepath.Join(req.Dir, "shared.txt"), []byte("resolved\n"))
		}
		return conflictingLaneWork(req)
	}
	resumed, output, err := startRun(t, dir, cfg, fixing, true)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, resumed.Status)
	assert.Equal(t, 1, markers, "the landing replays from the last landed tree, not on top of the markers")
}

func TestRunNamesEveryHarnessStep(t *testing.T) {
	t.Parallel()
	t.Run("task cadence", func(t *testing.T) {
		t.Parallel()
		dir, cfg := newRunProject(t)
		cfg.Implement.ReviewCadence = "task"
		cfg.Implement.ReviewerSession = "phase"
		cfg.Implement.Final.Verify = gateConfig("test -f final-fixed")
		cfg.Implement.Final.MaxRounds = 2
		cfg.Implement.Final.Reviewers = []string{"fake"}
		blocked := false
		fake := &fakeHarness{}
		fake.onReviewer = func(_ *fakeHarness, path string) error {
			if !blocked && strings.Contains(path, "review-t1-") {
				blocked = true
				return writeVerdict(path, "changes", "- try again")
			}
			return nil
		}
		finalFix := func(_ *fakeHarness, req harness.Request) error {
			if req.Step.Kind == orchestrate.StepFinalFix {
				return fsx.WriteFile(filepath.Join(req.Dir, "final-fixed"), []byte("fixed\n"))
			}
			return nil
		}
		fake.onWorker = finalFix

		run, output, err := startRun(t, dir, cfg, fake, false)
		require.NoError(t, err, output)
		require.Equal(t, orchestrate.Done, run.Status)

		steps := collectedSteps(fake)
		requireStep(t, steps, orchestrate.StepTask, 1, 1, false)
		requireStep(t, steps, orchestrate.StepTaskReview, 1, 1, true)
		require.False(t, hasStep(steps, orchestrate.StepHandoff),
			"the binary assembles the handoff without a harness turn")
		requireStep(t, steps, orchestrate.StepHandoffReview, 1, 0, true)
		requireStep(t, steps, orchestrate.StepFinalFix, 0, 0, false)
		requireStep(t, steps, orchestrate.StepFinalReview, 0, 0, true)
		require.False(t, hasStep(steps, orchestrate.StepPhaseFix), "task cadence runs no phase fix")
		require.False(t, hasStep(steps, orchestrate.StepPhaseReview), "task cadence runs no phase review")
	})

	t.Run("phase cadence", func(t *testing.T) {
		t.Parallel()
		dir, cfg := newRunProject(t)
		cfg.Implement.ReviewCadence = "phase"
		cfg.Implement.ReviewerSession = "phase"
		blocked := false
		fake := &fakeHarness{}
		fake.onReviewer = func(_ *fakeHarness, path string) error {
			if !blocked && strings.Contains(path, "review-p1-") {
				blocked = true
				return writeVerdict(path, "changes", "- the phase leaves a gap")
			}
			return nil
		}

		run, output, err := startRun(t, dir, cfg, fake, false)
		require.NoError(t, err, output)
		require.Equal(t, orchestrate.Done, run.Status)

		steps := collectedSteps(fake)
		requireStep(t, steps, orchestrate.StepTask, 1, 1, false)
		requireStep(t, steps, orchestrate.StepPhaseFix, 1, 0, false)
		requireStep(t, steps, orchestrate.StepPhaseReview, 1, 0, true)
		require.False(t, hasStep(steps, orchestrate.StepHandoff),
			"the binary assembles the handoff without a harness turn")
		requireStep(t, steps, orchestrate.StepHandoffReview, 2, 0, true)
		require.False(t, hasStep(steps, orchestrate.StepTaskReview), "phase cadence runs no task review")
	})

	t.Run("integration", func(t *testing.T) {
		t.Parallel()
		dir, cfg := newRunProjectWithDesign(t, runParallelDesign)
		cfg.Implement.Teams = 2
		cfg.Implement.Verify = gateConfig(
			`test "$(ls lane-p*.txt 2>/dev/null | wc -l | tr -d ' ')" -le 1`,
		)
		fake := &fakeHarness{skipWorkWrite: true}
		fake.onWorker = func(_ *fakeHarness, req harness.Request) error {
			if req.Step.Kind == orchestrate.StepIntegrate {
				return os.Remove(filepath.Join(req.Dir, "lane-p1.txt"))
			}
			return laneWork(req)
		}

		run, output, err := startRun(t, dir, cfg, fake, false)
		require.NoError(t, err, output)
		require.Equal(t, orchestrate.Done, run.Status)

		requireStep(t, collectedSteps(fake), orchestrate.StepIntegrate, 2, 0, false)
	})
}

// collectedSteps returns every step the fake served, keyed by kind.
func collectedSteps(fake *fakeHarness) map[string][]harness.Step {
	fake.mu.Lock()
	defer fake.mu.Unlock()
	steps := make(map[string][]harness.Step)
	for _, request := range append(append([]harness.Request{}, fake.workerRequests...), fake.reviewerRequests...) {
		steps[request.Step.Kind] = append(steps[request.Step.Kind], request.Step)
	}
	return steps
}

// hasStep reports whether a step kind was served.
func hasStep(steps map[string][]harness.Step, kind string) bool {
	return len(steps[kind]) > 0
}

// requireStep asserts one step kind ran with the expected phase and task, and
// that a step with an output wrote the file it names.
func requireStep(
	t *testing.T,
	steps map[string][]harness.Step,
	kind string,
	phase, task int,
	output bool,
) {
	t.Helper()
	for _, step := range steps[kind] {
		if step.Phase != phase || step.Task != task {
			continue
		}
		if output {
			require.NotEmpty(t, step.Output, "%s step names its output", kind)
			assert.FileExists(t, step.Output, "%s wrote its output", kind)
		} else {
			assert.Empty(t, step.Output, "%s writes no required file", kind)
		}
		return
	}
	t.Fatalf("no %s step for phase %d task %d: %+v", kind, phase, task, steps)
}

func TestRunRecordsCoreTerminal(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	fake := &fakeHarness{}

	run, err := orchestrate.Start(context.Background(), orchestrate.Options{
		ProjectDir: dir,
		Config:     cfg,
		Slug:       runSlug,
		Mode:       "careful",
		Harness: func(string, harness.Options) (harness.Adapter, error) {
			return fake, nil
		},
		Now:     func() time.Time { return fixedNow },
		Display: &fakeDisplay{},
		Environ: []string{"HC_TERMINAL_ID=t16"},
	})
	require.NoError(t, err)
	require.Equal(t, orchestrate.Done, run.Status)

	loaded, err := orchestrate.NewStore(dir).Load(run.ID)
	require.NoError(t, err)
	assert.Equal(t, "t16", loaded.Terminal, "the run records the app terminal it reports from")
}

func TestRunFinalGateResumesWithMaxRoundsOverride(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.MaxRounds = 1
	cfg.Implement.ReviewCadence = config.CadenceChange
	cfg.Implement.Final.Reviewers = []string{"claude:top"}

	first := &fakeHarness{
		onReviewer: func(_ *fakeHarness, path string) error {
			return writeVerdict(path, "changes", "- needs another pass")
		},
	}
	run, output, err := startRun(t, dir, cfg, first, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	assert.Contains(t, run.StopReason, "max rounds")
	require.NotNil(t, run.Gate)
	assert.Equal(t, orchestrate.GateStageFix, run.Gate.Stage)

	// Resume with --max-rounds 4: reject once more on the resumed run, then
	// approve on round 2 (which would fail under the old budget of 1).
	resume, err := orchestrate.LoadResume(dir, cfg, runSlug, run.ID, 0, 4)
	require.NoError(t, err)
	plan := resume.Plan
	require.NotNil(t, plan.Final)
	assert.Equal(t, 4, plan.Roles.MaxRounds)
	assert.Equal(t, 4, plan.Final.MaxRounds)

	reviewCalls := 0
	resuming := &fakeHarness{
		onReviewer: func(_ *fakeHarness, path string) error {
			reviewCalls++
			if reviewCalls == 1 {
				return writeVerdict(path, "changes", "- still one issue")
			}
			return writeVerdict(path, "approve", "")
		},
	}
	var out strings.Builder
	resumed, err := orchestrate.Start(context.Background(), orchestrate.Options{
		ProjectDir: dir,
		Config:     cfg,
		Slug:       runSlug,
		Mode:       "careful",
		Plan:       &plan,
		Harness: func(string, harness.Options) (harness.Adapter, error) {
			return resuming, nil
		},
		Now:    func() time.Time { return fixedNow },
		Stdout: &out,
		Stderr: &out,
	})
	require.NoError(t, err, out.String())
	assert.Equal(t, orchestrate.Done, resumed.Status)
	require.NotNil(t, resumed.Gate)
	assert.Equal(t, orchestrate.GateStageApproved, resumed.Gate.Stage)
	assert.Equal(t, 4, resumed.FinalReviews, "the counter survives the resume and numbers every round")

	runDir := orchestrate.NewStore(dir).Dir(run.ID)
	for _, name := range []string{
		"final-review-r1-1.md", "final-review-r1-1.log",
		"final-review-r2-1.md", "final-review-r2-1.log",
		"final-review-r3-1.md", "final-review-r3-1.log",
		"final-review-r4-1.md", "final-review-r4-1.log",
	} {
		assert.FileExists(t, filepath.Join(runDir, name), "every round keeps its own verdict and log")
	}

	loaded, err := orchestrate.NewStore(dir).Load(run.ID)
	require.NoError(t, err)
	require.NotNil(t, loaded.Roles)
	assert.Equal(t, 4, loaded.Roles.MaxRounds)
	require.NotNil(t, loaded.Final)
	assert.Equal(t, 4, loaded.Final.MaxRounds)
}

func TestRunTaskStopResumesWithMaxRoundsOverride(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.MaxRounds = 1
	cfg.Implement.ReviewCadence = config.CadenceTask

	first := &fakeHarness{
		onReviewer: func(_ *fakeHarness, path string) error {
			return writeVerdict(path, "changes", "- task needs work")
		},
	}
	run, output, err := startRun(t, dir, cfg, first, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	assert.Contains(t, run.StopReason, "max rounds")

	resume, err := orchestrate.LoadResume(dir, cfg, runSlug, run.ID, 0, 3)
	require.NoError(t, err)
	plan := resume.Plan
	assert.Equal(t, 3, plan.Roles.MaxRounds)

	reviewCalls := 0
	resuming := &fakeHarness{
		onReviewer: func(_ *fakeHarness, path string) error {
			reviewCalls++
			if reviewCalls == 1 {
				return writeVerdict(path, "changes", "- one more fix")
			}
			return writeVerdict(path, "approve", "")
		},
	}
	var out strings.Builder
	resumed, err := orchestrate.Start(context.Background(), orchestrate.Options{
		ProjectDir: dir,
		Config:     cfg,
		Slug:       runSlug,
		Mode:       "careful",
		Plan:       &plan,
		Harness: func(string, harness.Options) (harness.Adapter, error) {
			return resuming, nil
		},
		Now:    func() time.Time { return fixedNow },
		Stdout: &out,
		Stderr: &out,
	})
	require.NoError(t, err, out.String())
	assert.Equal(t, orchestrate.Done, resumed.Status)

	loaded, err := orchestrate.NewStore(dir).Load(run.ID)
	require.NoError(t, err)
	require.NotNil(t, loaded.Roles)
	assert.Equal(t, 3, loaded.Roles.MaxRounds)
}

func TestRunGroupIntegrationResumesWithMaxRoundsOverride(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runConflictDesign)
	cfg.Implement.Teams = 3
	cfg.Implement.MaxRounds = 1
	cfg.Implement.Verify = gateConfig(`! grep -q '<<<<<<<' shared.txt`)

	inIntegration := false
	stuck := &fakeHarness{skipWorkWrite: true}
	stuck.onWorker = func(_ *fakeHarness, req harness.Request) error {
		if req.Step.Kind == orchestrate.StepIntegrate {
			inIntegration = true
			return fsx.WriteFile(filepath.Join(req.Dir, "shared.txt"), []byte("resolved\n"))
		}
		return conflictingLaneWork(req)
	}
	stuck.onReviewer = func(_ *fakeHarness, path string) error {
		if inIntegration {
			return writeVerdict(path, "changes", "- integration needs work")
		}
		return writeVerdict(path, "approve", "")
	}

	run, output, err := startRun(t, dir, cfg, stuck, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	assert.Contains(t, run.StopReason, "max rounds")
	require.NotNil(t, run.Group)
	assert.True(t, run.Group.Integrating)

	resume, err := orchestrate.LoadResume(dir, cfg, runSlug, run.ID, 0, 3)
	require.NoError(t, err)
	plan := resume.Plan
	assert.Equal(t, 3, plan.Roles.MaxRounds)

	integrateReviewCalls := 0
	resumedIntegration := false
	resuming := &fakeHarness{skipWorkWrite: true}
	resuming.onWorker = func(_ *fakeHarness, req harness.Request) error {
		if req.Step.Kind == orchestrate.StepIntegrate {
			resumedIntegration = true
			return fsx.WriteFile(filepath.Join(req.Dir, "shared.txt"), []byte("resolved\n"))
		}
		return conflictingLaneWork(req)
	}
	resuming.onReviewer = func(_ *fakeHarness, path string) error {
		if resumedIntegration {
			integrateReviewCalls++
			if integrateReviewCalls == 1 {
				return writeVerdict(path, "changes", "- one more integration pass")
			}
		}
		return writeVerdict(path, "approve", "")
	}

	var out strings.Builder
	resumed, err := orchestrate.Start(context.Background(), orchestrate.Options{
		ProjectDir: dir,
		Config:     cfg,
		Slug:       runSlug,
		Mode:       "careful",
		Plan:       &plan,
		Harness: func(string, harness.Options) (harness.Adapter, error) {
			return resuming, nil
		},
		Now:    func() time.Time { return fixedNow },
		Stdout: &out,
		Stderr: &out,
	})
	require.NoError(t, err, out.String())
	assert.Equal(t, orchestrate.Done, resumed.Status)
	assert.Nil(t, resumed.Group)
	assert.Equal(t, 2, integrateReviewCalls, "integration loop should use the raised MaxRounds budget")

	loaded, err := orchestrate.NewStore(dir).Load(run.ID)
	require.NoError(t, err)
	require.NotNil(t, loaded.Roles)
	assert.Equal(t, 3, loaded.Roles.MaxRounds)
}

func TestRunCapturesCommitNotesOnTaskAndPhaseFixCheckpoints(t *testing.T) {
	t.Parallel()
	const onePhaseDesign = `# Design: Rate limit the API

## Context

Traffic is uneven.

## Approach

Count per key.

## Verification

Integration test with Redis.

## Risks

Limits can be too tight.

## TODO

### Phase 1: Storage
- [ ] First task
`
	dir, cfg := newRunProjectWithDesign(t, onePhaseDesign)
	cfg.Implement.ReviewCadence = config.CadencePhase

	fake := &fakeHarness{skipNoteWrite: true}
	fake.onWorker = func(_ *fakeHarness, req harness.Request) error {
		switch req.Step.Kind {
		case orchestrate.StepTask:
			rel := filepath.Join("changes", runSlug, change.HandoffsDir, change.NotesDir,
				change.TaskNoteName(req.Step.Task))
			return fsx.WriteFile(filepath.Join(req.Dir, rel), []byte(
				"# Task 1\n\n## Done\n\n- Added store.\n\n"+
					"## Commit\n\nAdd rate limit store\n\nTracks request counts per client key.\n",
			))
		case orchestrate.StepPhaseFix:
			rel := filepath.Join("changes", runSlug, change.HandoffsDir, change.NotesDir,
				change.PhaseFixNoteName(req.Step.Phase))
			return fsx.WriteFile(filepath.Join(req.Dir, rel), []byte(
				"# Phase 1 fix\n\n## Done\n\n- Fixed store race.\n\n"+
					"## Commit\n\nGuard store map with mutex\n\nPrevents concurrent map writes during bursts.\n",
			))
		default:
			return nil
		}
	}
	fake.onReviewer = func(f *fakeHarness, path string) error {
		if f.reviewerCount() == 1 {
			return writeVerdict(path, "changes", "- Protect the map with a mutex")
		}
		return writeVerdict(path, "approve", "")
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	require.Len(t, run.Checkpoints, 2)

	assert.Equal(t, "Add rate limit store", run.Checkpoints[0].CommitSubject)
	assert.Equal(t, "Tracks request counts per client key.", run.Checkpoints[0].CommitBody)

	assert.Equal(t, "Guard store map with mutex", run.Checkpoints[1].CommitSubject)
	assert.Equal(t, "Prevents concurrent map writes during bursts.", run.Checkpoints[1].CommitBody)
}

func TestRunParallelGroupCapturesLaneCommitSummary(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runParallelDesign)
	cfg.Implement.Teams = 2
	fake := &fakeHarness{skipWorkWrite: true, skipNoteWrite: true}
	fake.onWorker = func(_ *fakeHarness, req harness.Request) error {
		if err := laneWork(req); err != nil {
			return err
		}
		if req.Step.Kind != orchestrate.StepTask {
			return nil
		}
		rel := filepath.Join("changes", runSlug, change.HandoffsDir, change.NotesDir,
			change.TaskNoteName(req.Step.Task))
		subject := fmt.Sprintf("Implement phase %d work", req.Step.Phase)
		why := fmt.Sprintf("Supports phase %d rate limiting.", req.Step.Phase)
		return fsx.WriteFile(filepath.Join(req.Dir, rel), []byte(
			fmt.Sprintf("# Task %d\n\n## Done\n\n- Landed.\n\n## Commit\n\n%s\n\n%s\n",
				req.Step.Task, subject, why),
		))
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	require.Len(t, run.Checkpoints, 2)

	assert.Equal(t, "Storage", run.Checkpoints[0].CommitSubject)
	assert.Equal(t, "- Implement phase 1 work: Supports phase 1 rate limiting.", run.Checkpoints[0].CommitBody)

	assert.Equal(t, "API", run.Checkpoints[1].CommitSubject)
	assert.Equal(t, "- Implement phase 2 work: Supports phase 2 rate limiting.", run.Checkpoints[1].CommitBody)
}
