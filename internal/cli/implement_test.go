package cli_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/fsx"
	agent "github.com/kalverra/good-vibes/internal/harness"
	"github.com/kalverra/good-vibes/internal/orchestrate"
	"github.com/kalverra/good-vibes/internal/testkit"
	"github.com/kalverra/good-vibes/internal/tui"
)

const implementDesign = `# Design: rate limit the API

## Context

Traffic is uneven.

## Approach

Count per key.

## Risks

Limits can be too tight.

## TODO

### Phase 1: Storage

- [ ] Add the rate_limits table
- [ ] Docs: none (internal only)
`

const implementGroupDesign = `# Design: rate limit the API

## Context

Traffic is uneven.

## Approach

Count per key.

## Risks

Limits can be too tight.

## TODO

### Phase 1: Base first
Parallel: base
- [ ] Add the first base task

### Phase 2: Base second
Parallel: base
- [ ] Add the second base task

### Phase 3: Panel first
Parallel: panel
- [ ] Add the first panel task

### Phase 4: Panel second
Parallel: panel
- [ ] Add the second panel task
`

// fakeAdapter records the request and returns a fixed result.
type fakeAdapter struct {
	req    agent.Request
	result agent.Result
	err    error
	onRun  func(agent.Request) (agent.Result, error)
}

func (f *fakeAdapter) Name() string { return "fake" }

func (f *fakeAdapter) Run(_ context.Context, req agent.Request) (agent.Result, error) {
	f.req = req
	if req.Step.Kind == orchestrate.StepCloseout {
		// A completed run writes its close-out by default. The fixture change
		// is always rate-limit-api.
		body := "# Close-out\n\n" +
			"## Overview\n\n```mermaid\nflowchart LR\n  A --> B\n```\n\n" +
			"## Consequences\n\nNone.\n\n## Alternatives considered\n\nNone.\n\n" +
			"## Implementation notes\n\nNone.\n\n## Follow-ups\n\nNone.\n"
		return agent.Result{}, fsx.WriteFile(
			filepath.Join(req.Dir, "changes", "rate-limit-api", change.CloseoutFile),
			[]byte(body),
		)
	}
	if f.onRun != nil {
		return f.onRun(req)
	}
	return f.result, f.err
}

// designedChange creates a change whose design is confirmed.
func (h *harness) designedChange() {
	h.t.Helper()
	h.designedChangeNamed("rate-limit-api")
}

// designedChangeNamed creates a named change whose design is confirmed.
func (h *harness) designedChangeNamed(slug string, proposeArgs ...string) {
	h.t.Helper()
	args := append([]string{"propose", slug}, proposeArgs...)
	h.mustRun(args...)
	fillChange(h.t, h, slug)
	h.mustRun("design", slug)
	require.NoError(h.t, fsx.WriteFile(h.path("changes", slug, "design.md"), []byte(implementDesign)))
	h.mustRun("design", slug)
}

func TestImplementPrint(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()

	out := h.mustRun("implement", "rate-limit-api", "--print")

	assert.Contains(t, out, "Implement phase 1 of the change")
	assert.Contains(t, out, "Add the rate_limits table")
	assert.Contains(t, out, "Traffic is uneven.")
	assert.Contains(t, out, "good-vibes check rate-limit-api")

	proposal, err := change.LoadProposal(h.path("changes/rate-limit-api/proposal.md"))
	require.NoError(t, err)
	assert.Equal(t, change.StatusDesigned, proposal.Meta.Status, "--print must not change the status")
}

func TestImplementPrintNotesStaleManagedCopies(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()
	h.version = "0.2.0"
	writeStaleManaged(t, h.dir, "0.1.0")

	out := h.mustRun("implement", "rate-limit-api", "--print")

	assert.Contains(t, out, "note: managed-older:")
	assert.Contains(t, out, "run good-vibes update")
	assert.Contains(t, out, "Implement phase 1 of the change", "the note must not replace the plan")
}

func TestImplementPrintRefusesEmptiedDesign(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()
	scaffolded := "# Design: rate limit the API\n\n" +
		"## Context\n\n<!-- Codebase context. -->\n\n" +
		"## Approach\n\n<!-- How it works. -->\n\n" +
		"## Verification\n\n<!-- How it is proven. -->\n\n" +
		"## Risks\n\n<!-- What could break. -->\n\n" +
		"## TODO\n\n### Phase 1: Name the first phase\n\n- [ ] Describe the first task\n"
	require.NoError(t, fsx.WriteFile(h.path("changes/rate-limit-api/design.md"), []byte(scaffolded)))

	err := h.run("implement", "rate-limit-api", "--print")
	require.Error(t, err)
	assert.Equal(t,
		"changes/rate-limit-api/design.md is not filled in: "+
			"Context, Approach, Verification, Risks; TODO still holds the starter phase",
		err.Error())
}

// setDependsOn adds relies on to a proposal's front matter.
func setDependsOn(t *testing.T, h *harness, slug string, deps ...string) {
	t.Helper()
	path := h.path("changes", slug, "proposal.md")
	data, err := os.ReadFile(path) //nolint:gosec // test temp dir
	require.NoError(t, err)
	text := string(data)
	end := strings.Index(text, "\n---\n")
	require.GreaterOrEqual(t, end, 0, "proposal has front matter")
	line := "\ndepends_on: [" + strings.Join(deps, ", ") + "]"
	require.NoError(t, fsx.WriteFile(path, []byte(text[:end]+line+text[end:])))
}

func TestImplementStopsOnUnmetDependency(t *testing.T) {
	t.Parallel()
	for _, style := range []string{"session", "orchestrated"} {
		t.Run(style, func(t *testing.T) {
			t.Parallel()
			h := newHarness(t)
			h.mustRun("init")
			h.designedChangeNamed("a")
			h.designedChangeNamed("b", "--depends-on", "a")
			fake := &fakeAdapter{}
			h.adapter = fake

			err := h.run("implement", "b", "--style", style, "--no-pick")

			require.Error(t, err)
			assert.Contains(t, err.Error(), `change "b" depends on unfinished changes:`)
			assert.Contains(t, err.Error(), "a (designed)")
			assert.Empty(t, fake.req.Prompt, "the gate stops before a harness starts")
		})
	}
}

func TestImplementStopsBeforeStartScreen(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChangeNamed("a")
	h.designedChangeNamed("b", "--depends-on", "a")
	h.preview = func(context.Context, tui.PickOptions) (*tui.Selection, error) {
		t.Fatal("the gate must stop before the start screen")
		return nil, nil
	}

	err := h.run("implement", "b", "--style", "orchestrated")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "a (designed)")
}

func TestImplementStartsWhenDependencyClosed(t *testing.T) {
	t.Parallel()
	testkit.WholeRun(t)
	h := newHarness(t)
	h.mustRun("init")
	h.designedChangeNamed("a")
	h.designedChangeNamed("b", "--depends-on", "a")
	h.git("init", "-q", "-b", "main")
	h.git("add", "-A")
	h.git("commit", "-q", "-m", "base")
	h.mustRun("done", "a", "--force")
	fake := &fakeAdapter{}
	h.adapter = fake

	// The run may stop later without ticking a task; the gate must let it
	// reach the harness.
	_ = h.run("implement", "b", "--style", "orchestrated", "--no-pick")

	assert.NotEmpty(t, fake.req.Prompt, "the closed dependency does not block the run")
}

func TestImplementPrintShowsWaitsOn(t *testing.T) {
	t.Parallel()
	for _, style := range []string{"session", "orchestrated"} {
		t.Run(style, func(t *testing.T) {
			t.Parallel()
			h := newHarness(t)
			h.mustRun("init")
			h.designedChangeNamed("a")
			h.designedChangeNamed("b", "--depends-on", "a")

			out := h.mustRun("implement", "b", "--style", style, "--print")

			assert.Contains(t, out, "waits on: a (designed)")
			if style == "session" {
				assert.Contains(t, out, "Implement phase 1 of the change")
			} else {
				assert.Contains(t, out, "style orchestrated")
			}
			assert.NoDirExists(t, h.path(".good-vibes", "runs"))

			proposal, err := change.LoadProposal(h.path("changes/b/proposal.md"))
			require.NoError(t, err)
			assert.Equal(t, change.StatusDesigned, proposal.Meta.Status)
		})
	}
}

func TestImplementLaunchesHarness(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()
	fake := &fakeAdapter{}
	h.adapter = fake

	out := h.mustRun("implement", "rate-limit-api")

	assert.Contains(t, out, "implementing rate-limit-api: Phase 1: Storage with claude")
	assert.Equal(t, h.dir, fake.req.Dir)
	assert.Contains(t, fake.req.Prompt, "Add the rate_limits table")

	proposal, err := change.LoadProposal(h.path("changes/rate-limit-api/proposal.md"))
	require.NoError(t, err)
	assert.Equal(t, change.StatusImplementing, proposal.Meta.Status)

	// A second run keeps the status and the phase.
	h.mustRun("implement", "rate-limit-api")
	assert.Equal(t, change.StatusImplementing, proposal.Meta.Status)
}

func TestImplementSingleEffortFlagReachesSession(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()
	fake := &fakeAdapter{}
	h.adapter = fake

	h.mustRun("implement", "rate-limit-api", "--effort", "max")

	assert.Equal(t, "max", fake.req.Effort)
}

func TestImplementSingleUsesRoleEffort(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()
	h.preview = func(context.Context, tui.PickOptions) (*tui.Selection, error) {
		return &tui.Selection{
			Style: tui.StyleSingle,
			Roles: orchestrate.Roles{
				Worker:    orchestrate.Role{Harness: "claude", Effort: "medium"},
				MaxRounds: 1,
			},
		}, nil
	}
	fake := &fakeAdapter{}
	h.adapter = fake

	h.mustRun("implement", "rate-limit-api")

	assert.Equal(t, "medium", fake.req.Effort, "the worker role's effort reaches a single session")
}

func TestImplementEffortFlagWinsOverRoleEffort(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()
	h.preview = func(context.Context, tui.PickOptions) (*tui.Selection, error) {
		return &tui.Selection{
			Style: tui.StyleSingle,
			Roles: orchestrate.Roles{
				Worker:    orchestrate.Role{Harness: "claude", Effort: "medium"},
				MaxRounds: 1,
			},
		}, nil
	}
	fake := &fakeAdapter{}
	h.adapter = fake

	h.mustRun("implement", "rate-limit-api", "--effort", "high")

	assert.Equal(t, "high", fake.req.Effort)
}

func TestImplementEffortFlagRejectedForRun(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()

	err := h.run("implement", "rate-limit-api", "--style", "orchestrated", "--effort", "high", "--print")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "put #<effort> on --worker and --reviewer")
}

func TestImplementEffortValidatesLevel(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()

	err := h.run("implement", "rate-limit-api", "--effort", "extreme")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "--effort must be low, medium, high, xhigh, or max")
}

func TestImplementPreCheckFailureLeavesChangeDesigned(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()
	require.NoError(t, fsx.WriteFile(h.path("good-vibes.toml"), []byte(`
[implement.pre_checks.focus]
run = "echo focus gate denied this change; exit 1"
remedy = "Clear the focus gate or allow this change, then rerun implement."
`)))
	fake := &fakeAdapter{}
	h.adapter = fake

	err := h.run("implement", "rate-limit-api")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "pre-checks failed:")
	assert.Contains(t, err.Error(), "focus: exit status 1")
	assert.Contains(t, err.Error(), "focus gate denied this change")
	assert.Contains(t, err.Error(), "next: Clear the focus gate")
	assert.Empty(t, fake.req.Prompt, "a failed check must not resolve or run a harness")
	proposal, loadErr := change.LoadProposal(h.path("changes/rate-limit-api/proposal.md"))
	require.NoError(t, loadErr)
	assert.Equal(t, change.StatusDesigned, proposal.Meta.Status)
}

func TestImplementPreCheckPassStartsSession(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()
	require.NoError(t, fsx.WriteFile(h.path("good-vibes.toml"), []byte(`
[implement.pre_checks.focus]
run = "true"
remedy = "Nothing to fix."
`)))
	fake := &fakeAdapter{}
	h.adapter = fake

	out := h.mustRun("implement", "rate-limit-api")

	assert.Contains(t, out, "implementing rate-limit-api: Phase 1: Storage with claude")
	assert.Contains(t, fake.req.Prompt, "Add the rate_limits table")
	proposal, err := change.LoadProposal(h.path("changes/rate-limit-api/proposal.md"))
	require.NoError(t, err)
	assert.Equal(t, change.StatusImplementing, proposal.Meta.Status)
}

func TestImplementPrintSkipsPreChecks(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()
	require.NoError(t, fsx.WriteFile(h.path("good-vibes.toml"), []byte(`
[implement.pre_checks.focus]
run = "exit 1"
remedy = "This must not run for --print."
`)))

	out := h.mustRun("implement", "rate-limit-api", "--print")

	assert.Contains(t, out, "Add the rate_limits table")
	proposal, err := change.LoadProposal(h.path("changes/rate-limit-api/proposal.md"))
	require.NoError(t, err)
	assert.Equal(t, change.StatusDesigned, proposal.Meta.Status)
}

func TestImplementOrchestratedPrintSkipsPreChecks(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()
	marker := h.path("precheck-ran")
	require.NoError(t, fsx.WriteFile(h.path("good-vibes.toml"), []byte(
		"[implement.pre_checks.focus]\n"+
			"run = \"touch "+marker+"\"\n"+
			"remedy = \"This must not run for --print.\"\n",
	)))

	out := h.mustRun("implement", "rate-limit-api", "--style", "orchestrated", "--print")

	assert.Contains(t, out, "style orchestrated")
	assert.NoFileExists(t, marker, "an orchestrated --print runs no pre-check")
	assert.NoDirExists(t, h.path(".good-vibes", "runs"))
}

func TestImplementResumePrintSkipsPreChecks(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()
	run := stoppedRun(t, h, orchestrate.Roles{
		Worker:    orchestrate.Role{Harness: "claude", Tier: "mid"},
		MaxRounds: 3,
	})
	marker := h.path("precheck-ran")
	require.NoError(t, fsx.WriteFile(h.path("good-vibes.toml"), []byte(
		"[implement.pre_checks.focus]\n"+
			"run = \"touch "+marker+"\"\n"+
			"remedy = \"This must not run for --print.\"\n",
	)))

	out := h.mustRun("implement", "rate-limit-api", "--run", run.ID, "--print")

	assert.Contains(t, out, "resume "+run.ID)
	assert.NoFileExists(t, marker, "a resume --print runs no pre-check")
}

func TestImplementPreviewChoosesSingleHarness(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()
	require.NoError(t, fsx.WriteFile(h.path("good-vibes.toml"), []byte(`
[harness.opencode.tiers]
mid = "gpt-5"
`)))
	fake := &fakeAdapter{}
	h.adapter = fake
	var seen tui.PickOptions
	h.preview = func(_ context.Context, opts tui.PickOptions) (*tui.Selection, error) {
		seen = opts
		return &tui.Selection{
			Style: tui.StyleSingle,
			Roles: orchestrate.Roles{
				Worker:    orchestrate.Role{Harness: "opencode", Tier: "mid"},
				MaxRounds: 1,
			},
		}, nil
	}

	out := h.mustRun("implement", "rate-limit-api")

	assert.Contains(t, out, "with opencode")
	assert.Equal(t, "gpt-5", fake.req.Model)
	assert.Contains(t, fake.req.Prompt, "Add the rate_limits table")
	assert.Equal(t, "gpt-5", h.opts.Tiers["mid"])
	require.NotNil(t, seen.Brief)
	assert.Equal(t, "Phase 1: Storage", seen.Brief.Phase.Name)
	require.NotNil(t, seen.Start)
	assert.Equal(t, tui.StyleSingle, seen.Start.Default().Style)
	assert.GreaterOrEqual(t, len(seen.Start.Choices), 2, "single plus orchestrated")
}

func TestImplementPreviewChoosesOrchestrated(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()
	fake := &fakeAdapter{}
	h.adapter = fake
	h.preview = func(context.Context, tui.PickOptions) (*tui.Selection, error) {
		return &tui.Selection{
			Style: tui.StyleOrchestrated,
			Roles: orchestrate.Roles{
				Worker:    orchestrate.Role{Harness: "claude", Tier: "mid"},
				Reviewers: []orchestrate.Role{{Harness: "claude", Tier: "top"}},
				MaxRounds: 3,
			},
		}, nil
	}

	err := h.run("implement", "rate-limit-api")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "not a git repository")
	assert.Empty(t, fake.req.Prompt, "the single-session adapter must not run")
}

func TestImplementPreviewCancel(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()
	fake := &fakeAdapter{}
	h.adapter = fake
	h.preview = func(context.Context, tui.PickOptions) (*tui.Selection, error) {
		return nil, tui.ErrCanceled
	}

	out := h.mustRun("implement", "rate-limit-api")

	assert.Contains(t, out, "canceled")
	assert.Empty(t, fake.req.Prompt)
	proposal, err := change.LoadProposal(h.path("changes/rate-limit-api/proposal.md"))
	require.NoError(t, err)
	assert.Equal(t, change.StatusDesigned, proposal.Meta.Status)
}

// stoppedRun writes a stopped orchestrated run for the fixture change.
func stoppedRun(t *testing.T, h *harness, roles orchestrate.Roles) *orchestrate.Run {
	t.Helper()
	store := orchestrate.NewStore(h.dir)
	run, err := store.New("rate-limit-api", "careful", fixedNow)
	require.NoError(t, err)
	run.Status = orchestrate.Stopped
	run.StopReason = "max rounds (3) reached"
	run.Worktree = h.path(".good-vibes", "worktrees", "rate-limit-api")
	run.Phase = 1
	run.Task = 1
	run.Round = 2
	run.Roles = &roles
	require.NoError(t, store.Save(run))
	return run
}

func TestImplementResumePreview(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()
	roles := orchestrate.Roles{
		Worker:    orchestrate.Role{Harness: "claude", Tier: "mid"},
		Reviewers: []orchestrate.Role{{Harness: "claude", Tier: "top"}},
		MaxRounds: 3,
	}
	run := stoppedRun(t, h, roles)
	var seen tui.PickOptions
	h.preview = func(_ context.Context, opts tui.PickOptions) (*tui.Selection, error) {
		seen = opts
		return &tui.Selection{Style: tui.StyleOrchestrated, Roles: roles, Plan: opts.Plan}, nil
	}

	err := h.run("implement", "rate-limit-api", "--resume")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "not a git repository")
	require.NotNil(t, seen.Resume)
	assert.Equal(t, run.ID, seen.Resume.ID)
	assert.Equal(t, 1, seen.Resume.Phase)
	assert.Equal(t, 1, seen.Resume.Task)
	assert.Equal(t, 2, seen.Resume.Round)
	assert.Equal(t, "max rounds (3) reached", seen.Resume.StopReason)
	require.NotNil(t, seen.Resume.View, "the resume preview loads the run for progress stats")
	require.NotNil(t, seen.Resume.View.Run)
	assert.Equal(t, run.ID, seen.Resume.View.Run.ID)
	require.NotEmpty(t, seen.Resume.View.Phases, "the loaded view carries the design's phases")
	assert.Equal(t, "Phase 1: Storage", seen.Resume.View.Phases[0].Name)
	assert.Equal(t, 2, seen.Resume.View.Phases[0].TasksTotal)
	require.NotNil(t, seen.Start)
	assert.Equal(t, tui.StyleOrchestrated, seen.Start.Default().Style)
	assert.Equal(t, "careful", seen.Start.Default().Profile)
	require.Len(t, seen.Start.Choices, 1, "a resume fixes the run's lineup")
	assert.Equal(t, tui.StyleOrchestrated, seen.Start.Choices[0].Style)
	assert.Equal(t, "careful", seen.Start.Choices[0].Label)
	assert.Equal(t, "careful", seen.Start.Choices[0].Profile)
	require.NotNil(t, seen.Brief)
	assert.Equal(t, "Phase 1: Storage", seen.Brief.Phase.Name)
	require.NotNil(t, seen.Plan)
	assert.Equal(t, roles, seen.Plan.Roles)
	assert.Equal(t, run.ID, seen.Plan.RunID)
	assert.Equal(t, 1, seen.Plan.Teams)
}

func TestImplementResumePreviewFallsBackFromWorkerWithoutHarness(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()
	stoppedRun(t, h, orchestrate.Roles{
		Reviewers: []orchestrate.Role{{Harness: "claude", Tier: "top"}},
		MaxRounds: 3,
	})
	var seen tui.PickOptions
	h.preview = func(_ context.Context, opts tui.PickOptions) (*tui.Selection, error) {
		seen = opts
		return &tui.Selection{Style: tui.StyleOrchestrated, Plan: opts.Plan}, nil
	}

	err := h.run("implement", "rate-limit-api", "--resume")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "not a git repository")
	require.NotNil(t, seen.Plan)
	assert.Equal(t, "claude", seen.Plan.Roles.Worker.Harness,
		"a saved worker with no harness falls back to config")
	assert.Equal(t, 3, seen.Plan.Roles.MaxRounds, "the config budget replaces the unusable saved lineup")
}

func TestImplementResumePreviewInheritsLastPhaseWorker(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.mustRun("propose", "rate-limit-api")
	h.mustRun("design", "rate-limit-api")
	require.NoError(t, fsx.WriteFile(h.path("changes/rate-limit-api/design.md"), []byte(`# Design: rate limit the API

## Context

Traffic is uneven.

## Approach

Count per key.

## Risks

Limits can be too tight.

## TODO

### Phase 1: Storage

- [ ] Add the rate_limits table

### Phase 2: API

- [ ] Add the rate limit middleware
`)))
	fillChange(t, h, "rate-limit-api")
	h.mustRun("design", "rate-limit-api")
	require.NoError(t, fsx.WriteFile(h.path("good-vibes.toml"), []byte(`
[implement.final]
reviewers = ["claude:top"]
`)))
	run := stoppedRun(t, h, orchestrate.Roles{
		Worker:    orchestrate.Role{Harness: "claude", Model: "stopped-worker"},
		MaxRounds: 3,
	})
	run.Roster = []orchestrate.PhaseLineup{
		{Phase: 1, PhaseName: "Storage", Worker: orchestrate.Role{Harness: "claude", Model: "phase-one"}},
		{Phase: 2, PhaseName: "API", Worker: orchestrate.Role{Harness: "opencode", Model: "phase-two"}},
	}
	require.NoError(t, orchestrate.NewStore(h.dir).Save(run))
	var seen tui.PickOptions
	h.preview = func(_ context.Context, opts tui.PickOptions) (*tui.Selection, error) {
		seen = opts
		return &tui.Selection{Style: tui.StyleOrchestrated, Plan: opts.Plan}, nil
	}

	err := h.run("implement", "rate-limit-api", "--resume")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "not a git repository")
	require.NotNil(t, seen.Plan)
	require.NotNil(t, seen.Plan.Final)
	assert.Equal(t, "phase-two", seen.Plan.Final.Worker.Model,
		"an older run inherits the last phase's roster worker")
}

func TestImplementResumePreviewCancel(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()
	run := stoppedRun(t, h, orchestrate.Roles{
		Worker:    orchestrate.Role{Harness: "claude", Tier: "mid"},
		MaxRounds: 3,
	})
	h.preview = func(context.Context, tui.PickOptions) (*tui.Selection, error) {
		return nil, tui.ErrCanceled
	}

	out := h.mustRun("implement", "rate-limit-api", "--resume")

	assert.Contains(t, out, "canceled")
	loaded, err := orchestrate.NewStore(h.dir).Find("rate-limit-api", run.ID)
	require.NoError(t, err)
	assert.Equal(t, orchestrate.Stopped, loaded.Status)
}

func TestImplementResumeNoPickSkipsPreview(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()
	stoppedRun(t, h, orchestrate.Roles{
		Worker:    orchestrate.Role{Harness: "claude", Tier: "mid"},
		MaxRounds: 3,
	})
	h.preview = func(context.Context, tui.PickOptions) (*tui.Selection, error) {
		t.Fatal("the preview must not open with --no-pick")
		return nil, nil
	}

	err := h.run("implement", "rate-limit-api", "--resume", "--no-pick")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "not a git repository")
}

func TestImplementResumeNeedsARun(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()

	err := h.run("implement", "rate-limit-api", "--resume")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "has no run to resume")
}

func TestImplementResumeChecksMainTreeDependencies(t *testing.T) {
	t.Parallel()
	testkit.WholeRun(t)
	h := newHarness(t)
	h.mustRun("init")
	h.designedChangeNamed("a")
	h.designedChangeNamed("b")
	h.git("init", "-q", "-b", "main")
	h.git("add", "-A")
	h.git("commit", "-q", "-m", "base")
	fake := &fakeAdapter{err: errors.New("stop the first run")}
	h.adapter = fake

	// Start b with no dependencies so the run worktree holds a's folder. The
	// adapter's error stops the run before it can finish the change.
	_ = h.run("implement", "b", "--style", "orchestrated", "--no-pick")
	run, err := orchestrate.NewStore(h.dir).Latest("b")
	require.NoError(t, err)
	require.NotEmpty(t, run.Worktree)
	require.DirExists(t, filepath.Join(run.Worktree, "changes", "a"))

	setDependsOn(t, h, "b", "a")
	fake.req = agent.Request{}
	err = h.run("implement", "b", "--resume", "--no-pick")
	require.Error(t, err)
	assert.Contains(t, err.Error(), `change "b" depends on unfinished changes:`)
	assert.Contains(t, err.Error(), "a (designed)")
	assert.Empty(t, fake.req.Prompt, "the resume gate stops before the harness")

	// Close a on main only. The run worktree still shows a's folder, so a gate
	// that reads the worktree would keep blocking.
	h.mustRun("done", "a", "--force")
	require.DirExists(t, filepath.Join(run.Worktree, "changes", "a"))

	resumed := &fakeAdapter{}
	h.adapter = resumed
	_ = h.run("implement", "b", "--resume", "--no-pick")
	assert.NotEmpty(t, resumed.req.Prompt, "the main tree's closed dependency lets the resume proceed")
}

func TestImplementNoPickSkipsPreview(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()
	fake := &fakeAdapter{}
	h.adapter = fake
	h.preview = func(context.Context, tui.PickOptions) (*tui.Selection, error) {
		t.Fatal("the preview must not open with --no-pick")
		return nil, nil
	}

	h.mustRun("implement", "rate-limit-api", "--no-pick")

	assert.Contains(t, fake.req.Prompt, "Add the rate_limits table")
}

func TestImplementPrintSkipsPreview(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()
	h.preview = func(context.Context, tui.PickOptions) (*tui.Selection, error) {
		t.Fatal("the preview must not open with --print")
		return nil, nil
	}

	out := h.mustRun("implement", "rate-limit-api", "--print")

	assert.Contains(t, out, "Implement phase 1 of the change")
}

func TestImplementReportsHarnessExit(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()
	h.adapter = &fakeAdapter{result: agent.Result{ExitCode: 2}}

	err := h.run("implement", "rate-limit-api")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "exited with code 2")
}

func TestImplementRejectsUnknownHarness(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()

	err := h.run("implement", "rate-limit-api", "--harness", "codex", "--print")
	require.Error(t, err)
	assert.ErrorIs(t, err, agent.ErrUnsupported)
}

func TestImplementPassesHarnessOptions(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()
	require.NoError(t, fsx.WriteFile(h.path("good-vibes.toml"), []byte(`
[harness.claude.tiers]
top = "claude-opus-4-1"
`)))
	fake := &fakeAdapter{}
	h.adapter = fake

	h.mustRun("implement", "rate-limit-api")

	assert.Equal(t, "claude-opus-4-1", h.opts.Tiers["top"])
	assert.Contains(t, fake.req.Prompt, "Implement phase 1")
	assert.Equal(t, agent.Interactive, fake.req.Mode)
	assert.Equal(t, agent.Edit, fake.req.Permissions)
}

func TestImplementPrintPair(t *testing.T) {
	t.Parallel()

	t.Run("flag names the pair and its source", func(t *testing.T) {
		t.Parallel()
		h := newHarness(t)
		h.mustRun("init")
		h.designedChange()
		require.NoError(t, fsx.WriteFile(h.path("good-vibes.toml"), []byte(`
[implement.pairs.deep]
worker = "claude@pair-worker"
reviewers = ["opencode@pair-reviewer"]
`)))

		out := h.mustRun("implement", "rate-limit-api", "--pair", "deep", "--print")

		assert.Contains(t, out, "pair deep (from flag)")
		assert.Contains(t, out, "worker claude@pair-worker")
		assert.Contains(t, out, "reviewer 1 opencode@pair-reviewer")
		assert.NoDirExists(t, h.path(".good-vibes", "runs"), "--print creates no run")
	})

	t.Run("profile pair reports the profile source", func(t *testing.T) {
		t.Parallel()
		h := newHarness(t)
		h.mustRun("init")
		h.designedChange()
		require.NoError(t, fsx.WriteFile(h.path("good-vibes.toml"), []byte(`
[implement.pairs.deep]
worker = "claude@pair-worker"
reviewers = ["opencode@pair-reviewer"]

[implement.profiles.careful]
pair = "deep"
`)))

		out := h.mustRun("implement", "rate-limit-api", "--profile", "careful", "--print")

		assert.Contains(t, out, "pair deep (from profile)")
		assert.Contains(t, out, "worker claude@pair-worker")
	})

	t.Run("warnings follow the pair", func(t *testing.T) {
		t.Parallel()
		h := newHarness(t)
		h.mustRun("init")
		h.designedChange()
		require.NoError(t, fsx.WriteFile(h.path("good-vibes.toml"), []byte(`
[implement.pairs.twin]
worker = "claude@same-model"
reviewers = ["claude@same-model"]

[implement.verify]
auto_fix = false
`)))

		out := h.mustRun("implement", "rate-limit-api", "--pair", "twin", "--print")

		assert.Contains(t, out, "pair twin (from flag)")
		assert.Contains(t, out,
			"warning: the worker reviews its own work; it shares the same blind spots")
	})

	t.Run("pair and explicit roles conflict", func(t *testing.T) {
		t.Parallel()
		h := newHarness(t)
		h.mustRun("init")
		h.designedChange()
		require.NoError(t, fsx.WriteFile(h.path("good-vibes.toml"), []byte(`
[implement.pairs.deep]
worker = "claude@pair-worker"
`)))

		err := h.run("implement", "rate-limit-api", "--pair", "deep", "--worker", "claude:mid", "--print")

		require.Error(t, err)
		assert.Contains(t, err.Error(), "--pair sets the worker and reviewers")
	})
}

func TestImplementWarnsAboutAPairWithoutATerminal(t *testing.T) {
	t.Parallel()
	testkit.WholeRun(t)
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()
	require.NoError(t, fsx.WriteFile(h.path("good-vibes.toml"), []byte(`
default_harness = "claude"

[implement]
style = "orchestrated"

[implement.pairs.twin]
worker = "claude@same-model"
reviewers = ["claude@same-model"]

[implement.verify]
auto_fix = false
`)))
	h.git("init", "-q", "-b", "main")
	h.git("add", "-A")
	h.git("commit", "-q", "-m", "base")
	h.adapter = &fakeAdapter{
		onRun: func(req agent.Request) (agent.Result, error) {
			if req.Step.Kind == orchestrate.StepFinalReview {
				require.NoError(t, fsx.WriteFile(
					req.Step.Output,
					[]byte("---\nverdict: approve\n---\n"),
				))
				return agent.Result{}, nil
			}
			if req.Step.Output != "" {
				require.NoError(t, fsx.WriteFile(req.Step.Output, []byte("done\n")))
			}
			require.NoError(t, fsx.WriteFile(
				filepath.Join(req.Dir, "changes/rate-limit-api/design.md"),
				[]byte(strings.ReplaceAll(implementDesign, "- [ ]", "- [x]")),
			))
			return agent.Result{}, nil
		},
	}

	out := h.mustRun("implement", "rate-limit-api", "--pair", "twin")

	assert.Contains(t, out,
		"warning: the worker reviews its own work; it shares the same blind spots",
		"a run without a terminal prints its pair warnings before starting")
}

func TestStatusPrintsPair(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		pair *orchestrate.PairRecord
		want string
	}{
		{
			name: "configured pair names its source",
			pair: &orchestrate.PairRecord{
				Name:      "deep",
				Worker:    orchestrate.Role{Harness: "claude", Model: "pair-worker"},
				Reviewers: []orchestrate.Role{{Harness: "codex", Model: "pair-reviewer"}},
				Rating:    "high",
				Source:    orchestrate.PairSourceConfig,
			},
			want: "pair: deep (from config)",
		},
		{
			name: "edited pair reads as edited",
			pair: &orchestrate.PairRecord{
				Worker:    orchestrate.Role{Harness: "claude", Model: "edited-worker"},
				Reviewers: []orchestrate.Role{{Harness: "codex", Model: "edited-reviewer"}},
				Source:    orchestrate.PairSourceEdited,
			},
			want: "pair: edited",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			h := newHarness(t)
			h.mustRun("init")
			h.designedChange()
			run := stoppedRun(t, h, orchestrate.Roles{
				Worker:    orchestrate.Role{Harness: "claude", Tier: "mid"},
				MaxRounds: 3,
			})
			run.Pair = test.pair
			require.NoError(t, orchestrate.NewStore(h.dir).Save(run))

			out := h.mustRun("status", "rate-limit-api")

			assert.Contains(t, out, test.want)
		})
	}
}

func TestImplementPrintOrchestrated(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()

	out := h.mustRun("implement", "rate-limit-api", "--style", "orchestrated", "--print")

	assert.Contains(t, out, "style orchestrated")
	assert.Contains(t, out, "worker claude:mid")
	assert.Contains(t, out, "reviewer 1 claude:top")
	assert.Contains(t, out, "roster 1")
	assert.Contains(t, out, "Phase 1: Storage · worker claude:mid; final review")
	assert.Contains(t, out, "final gate · worker claude:mid; reviewers claude:top (from run)")
	assert.Contains(t, out, "max rounds 3")
	assert.Contains(t, out, "tasks 0/2")
	assert.Contains(t, out, "next Phase 1: Storage: Add the rate_limits table")
	assert.NoDirExists(t, h.path(".good-vibes", "runs"))

	proposal, err := change.LoadProposal(h.path("changes/rate-limit-api/proposal.md"))
	require.NoError(t, err)
	assert.Equal(t, change.StatusDesigned, proposal.Meta.Status, "--print must not change anything")
}

func TestImplementPrintCadence(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()
	require.NoError(t, fsx.WriteFile(h.path("good-vibes.toml"), []byte(`
[implement]
review_cadence = "phase"
`)))

	out := h.mustRun("implement", "rate-limit-api", "--style", "orchestrated", "--print")

	assert.Contains(t, out,
		"Phase 1: Storage · worker claude:mid; reviewers claude:top; review per phase")
	assert.NotContains(t, out, "final gate", "phase cadence with no final config needs no gate")
}

const suggestedCadenceDesign = `# Design: rate limit the API

## Context

Traffic is uneven.

## Approach

Count per key.

## Risks

Limits can be too tight.

## TODO

### Phase 1: Storage
Complexity: high (the store is new)
Risk: high (data loss)

- [ ] Add the rate_limits table

### Phase 2: API
Complexity: high (the middleware touches every route)
Risk: high (live traffic)

- [ ] Add the limit middleware

### Phase 3: Docs
Complexity: medium (one page)
Risk: medium (misleading examples)

- [ ] Update the docs

### Phase 4: Rollout
Complexity: medium (one flag)
Risk: medium (a bad default)

- [ ] Add the rollout flag
`

func TestImplementPrintSuggestedCadence(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()
	require.NoError(t, fsx.WriteFile(
		h.path("changes", "rate-limit-api", change.DesignFile),
		[]byte(suggestedCadenceDesign),
	))

	out := h.mustRun("implement", "rate-limit-api", "--style", "orchestrated", "--print")

	assert.Contains(
		t,
		out,
		"Phase 1: Storage · [c:high r:high] · worker claude:mid; reviewers claude:top; review per task; suggested · risk high, complexity high",
	)
	assert.Contains(
		t,
		out,
		"Phase 2: API · [c:high r:high] · worker claude:mid; reviewers claude:top; review per task; suggested · risk high, complexity high",
	)
	assert.Contains(
		t,
		out,
		"Phase 3: Docs · [c:med r:med] · worker claude:mid; reviewers claude:top; review per phase; suggested · risk medium, complexity medium",
	)
	assert.Contains(
		t,
		out,
		"Phase 4: Rollout · [c:med r:med] · worker claude:mid; reviewers claude:top; review per phase; suggested · risk medium, complexity medium",
	)
}

func TestImplementPrintNoReviewersSaysNone(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()

	out := h.mustRun("implement", "rate-limit-api", "--no-reviewers", "--print")

	assert.Contains(t, out, "no review")
	assert.NotContains(t, out, "final review")
	assert.NotContains(t, out, "final gate")
}

func TestImplementPrintEmptyReviewersSaysNone(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()
	require.NoError(t, fsx.WriteFile(h.path("good-vibes.toml"), []byte(`
[implement]
reviewers = []
`)))

	out := h.mustRun("implement", "rate-limit-api", "--style", "orchestrated", "--print")

	assert.Contains(t, out, "Phase 1: Storage · worker claude:mid; no review")
	assert.NotContains(t, out, "final review")
	assert.NotContains(t, out, "final gate")
}

func TestImplementPrintEmptyReviewersUsesFinalGate(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()
	require.NoError(t, fsx.WriteFile(h.path("good-vibes.toml"), []byte(`
[implement]
reviewers = []

[implement.final]
reviewers = ["claude:top"]
`)))

	out := h.mustRun("implement", "rate-limit-api", "--style", "orchestrated", "--print")

	assert.Contains(t, out, "Phase 1: Storage · worker claude:mid; final review")
	assert.NotContains(t, out, "no review",
		"the final gate still reviews, so the run has a reviewer")
	assert.Contains(t, out, "final gate · worker claude:mid; reviewers claude:top")
}

func TestImplementPrintFinalGate(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()
	require.NoError(t, fsx.WriteFile(h.path("good-vibes.toml"), []byte(`
[implement.final]
reviewers = ["claude:top"]
ship = ["merge"]

[[implement.final.verify.checks]]
name = "race"
run = "go test -race ./..."

[[implement.final.verify.checks]]
name = "vet"
run = "go vet ./..."
`)))

	out := h.mustRun("implement", "rate-limit-api", "--style", "orchestrated", "--print")

	assert.Contains(t, out, "final gate · worker claude:mid; reviewers claude:top")
	assert.Contains(t, out, "final verify go test -race ./...; go vet ./...")
	assert.Contains(t, out, "ship merge")
}

func TestImplementPrintRiskFinalOverlay(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()
	require.NoError(t, fsx.WriteFile(h.path("changes/rate-limit-api/design.md"), []byte(`# Design

## TODO

### Phase 1: Storage
Complexity: low (small table)
Risk: high (auth migration)
- [ ] Add the rate_limits table
- [ ] Docs: update docs/reference/schema.md
`)))
	require.NoError(t, fsx.WriteFile(h.path("good-vibes.toml"), []byte(`
[implement]
style = "orchestrated"

[implement.final]
reviewers = ["claude:top"]
ship = ["checkout"]

[[implement.final.verify.checks]]
name = "base"
run = "go test ./..."

[implement.pairs.deep]
worker = "claude:mid"

[implement.rating_pairs]
high = "deep"

[implement.risk.high.final]
ship = ["merge"]

[[implement.risk.high.final.verify.checks]]
name = "race"
run = "go test -race ./..."
`)))

	out := h.mustRun("implement", "rate-limit-api", "--print")

	assert.Contains(t, out, "final verify go test -race ./...")
	assert.NotContains(t, out, "final verify go test ./...")
	assert.Contains(t, out, "ship merge")
}

func TestImplementStartRiskFinalOverlay(t *testing.T) {
	t.Parallel()
	testkit.WholeRun(t)
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()
	const highRiskDesign = `# Design

## TODO

### Phase 1: Storage
Complexity: low (small table)
Risk: high (auth migration)
- [ ] Add the rate_limits table
- [ ] Docs: none (test)
`
	require.NoError(t, fsx.WriteFile(h.path("changes/rate-limit-api/design.md"), []byte(highRiskDesign)))
	require.NoError(t, fsx.WriteFile(h.path("good-vibes.toml"), []byte(`
default_harness = "claude"

[implement]
style = "orchestrated"
review_cadence = "change"

[implement.final]
reviewers = ["claude:top"]
ship = ["checkout"]

[[implement.final.verify.checks]]
name = "base"
run = "false"

[implement.pairs.deep]
worker = "claude:mid"

[implement.rating_pairs]
high = "deep"

[implement.risk.high.final]
ship = ["merge"]

[[implement.risk.high.final.verify.checks]]
name = "risk-check"
run = "touch risk-verified.txt"

[implement.verify]
auto_fix = false
`)))
	h.git("init", "-q", "-b", "main")
	h.git("add", "-A")
	h.git("commit", "-q", "-m", "base")

	h.adapter = &fakeAdapter{
		onRun: func(req agent.Request) (agent.Result, error) {
			if req.Step.Kind == orchestrate.StepFinalReview {
				require.NoError(t, fsx.WriteFile(
					req.Step.Output,
					[]byte("---\nverdict: approve\n---\n"),
				))
				return agent.Result{}, nil
			}
			if req.Step.Output != "" {
				require.NoError(t, fsx.WriteFile(req.Step.Output, []byte("done\n")))
			}
			require.NoError(t, fsx.WriteFile(
				filepath.Join(req.Dir, "changes/rate-limit-api/design.md"),
				[]byte(strings.ReplaceAll(highRiskDesign, "- [ ]", "- [x]")),
			))
			return agent.Result{}, nil
		},
	}

	h.mustRun("implement", "rate-limit-api", "--no-pick")

	run, err := orchestrate.NewStore(h.dir).Latest("rate-limit-api")
	require.NoError(t, err)
	assert.Equal(t, orchestrate.Done, run.Status)
	require.NotNil(t, run.Gate)
	require.Len(t, run.Gate.Checks, 1)
	assert.Equal(t, "risk-check", run.Gate.Checks[0].Name)
	assert.Equal(t, "passed", run.Gate.Checks[0].State)
	assert.Equal(t, []string{"touch risk-verified.txt"}, run.Settings.FinalVerify.Commands())
	assert.Equal(t, []string{config.ShipMerge}, run.Settings.Ship)
	_, err = os.Stat(h.path("risk-verified.txt"))
	assert.NoError(t, err, "risk-overlaid merge ship step merged the verified change into main")
}

func TestImplementPrintResumeFinalGate(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()
	run := stoppedRun(t, h, orchestrate.Roles{
		Worker:    orchestrate.Role{Harness: "claude", Tier: "mid"},
		MaxRounds: 3,
	})
	run.Final = &orchestrate.FinalLineup{
		Worker:    orchestrate.Role{Harness: "claude", Model: "saved-final"},
		Reviewers: []orchestrate.Role{{Harness: "opencode", Tier: "top"}},
		MaxRounds: 2,
	}
	run.Settings.FinalVerify = config.VerifyConfig{Checks: []config.CheckConfig{{Name: "test", Run: "go test ./..."}}}
	run.Settings.ReviewerSession = "task"
	run.Settings.Ship = []string{config.ShipCheckout}
	require.NoError(t, orchestrate.NewStore(h.dir).Save(run))

	out := h.mustRun("implement", "rate-limit-api", "--run", run.ID, "--print")

	assert.Contains(t, out, "final gate · worker claude@saved-final; reviewers opencode:top")
	assert.Contains(t, out, "final verify go test ./...")
	assert.Contains(t, out, "ship checkout")
}

func TestStatusPrintsFinalGate(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()
	run := stoppedRun(t, h, orchestrate.Roles{
		Worker:    orchestrate.Role{Harness: "claude", Tier: "mid"},
		MaxRounds: 3,
	})
	run.Final = &orchestrate.FinalLineup{
		Worker:    orchestrate.Role{Harness: "claude", Model: "status-final"},
		Reviewers: []orchestrate.Role{{Harness: "opencode", Tier: "mid"}},
		MaxRounds: 2,
	}
	run.Settings.FinalVerify = config.VerifyConfig{Checks: []config.CheckConfig{{Name: "test", Run: "go test ./..."}}}
	run.Settings.ReviewerSession = "task"
	run.Gate = &orchestrate.GateState{Stage: orchestrate.GateStageFix, Round: 2}
	store := orchestrate.NewStore(h.dir)
	require.NoError(t, store.Save(run))
	summary := "---\nslug: rate-limit-api\nrun: " + run.ID + "\noutcome: stopped\n---\n\n# Run summary\n"
	require.NoError(t, fsx.WriteFile(
		filepath.Join(store.Dir(run.ID), change.SummaryFile),
		[]byte(summary),
	))

	out := h.mustRun("status", "rate-limit-api")

	assert.Contains(t, out, "final gate · worker claude@status-final; reviewers opencode:mid")
	assert.Contains(t, out, "final verify go test ./...")
	assert.Contains(t, out, "gate: fix")
	assert.Contains(t, out, "summary: "+filepath.Join(".good-vibes", "runs", run.ID, change.SummaryFile))
}

func TestStatusPrintsCadence(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()
	run := stoppedRun(t, h, orchestrate.Roles{
		Worker:    orchestrate.Role{Harness: "claude", Tier: "mid"},
		Reviewers: []orchestrate.Role{{Harness: "claude", Tier: "top"}},
		MaxRounds: 3,
	})
	run.Roster = []orchestrate.PhaseLineup{{
		Phase:     1,
		PhaseName: "Phase 1: Storage",
		Worker:    orchestrate.Role{Harness: "claude", Tier: "mid"},
		Reviewers: []orchestrate.Role{{Harness: "claude", Tier: "top"}},
		Cadence:   config.CadenceChange,
	}}
	require.NoError(t, orchestrate.NewStore(h.dir).Save(run))

	out := h.mustRun("status", "rate-limit-api")

	assert.Contains(t, out, "Phase 1: Storage · worker claude:mid; final review")
	assert.Contains(t, out, "final gate · worker claude:mid; reviewers claude:top (from run)")
}

func TestStatusPrintsSuggestedCadence(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()
	worker := orchestrate.Role{Harness: "claude", Tier: "mid"}
	reviewers := []orchestrate.Role{{Harness: "claude", Tier: "top"}}
	run := stoppedRun(t, h, orchestrate.Roles{
		Worker:    worker,
		Reviewers: reviewers,
		MaxRounds: 3,
	})
	run.Roster = []orchestrate.PhaseLineup{
		{
			Phase:         1,
			PhaseName:     "Phase 1: Storage",
			Worker:        worker,
			Reviewers:     reviewers,
			Cadence:       config.CadenceTask,
			CadenceSource: "suggested",
			CadenceReason: "risk high, complexity high",
		},
		{
			Phase:         2,
			PhaseName:     "Phase 2: API",
			Worker:        worker,
			Reviewers:     reviewers,
			Cadence:       config.CadencePhase,
			CadenceSource: "suggested",
			CadenceReason: "risk medium, complexity medium",
		},
	}
	require.NoError(t, orchestrate.NewStore(h.dir).Save(run))

	out := h.mustRun("status", "rate-limit-api")

	assert.Contains(
		t,
		out,
		"Phase 1: Storage · worker claude:mid; reviewers claude:top; review per task; suggested · risk high, complexity high",
	)
	assert.Contains(
		t,
		out,
		"Phase 2: API · worker claude:mid; reviewers claude:top; review per phase; suggested · risk medium, complexity medium",
	)
}

func TestImplementPrintProfile(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()
	require.NoError(t, fsx.WriteFile(h.path("good-vibes.toml"), []byte(`
[implement.profiles.careful]
worker = "claude:top"
reviewers = ["claude:mid", "opencode:fast"]
max_rounds = 5
`)))

	out := h.mustRun("implement", "rate-limit-api", "--profile", "careful", "--print")

	assert.Contains(t, out, "profile careful (from --profile)")
	assert.Contains(t, out, "worker claude:top")
	assert.Contains(t, out, "reviewer 1 claude:mid")
	assert.Contains(t, out, "reviewer 2 opencode:fast")
	assert.Contains(t, out, "max rounds 5")
}

func TestImplementPrintProfileFromEffort(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()
	require.NoError(t, fsx.WriteFile(h.path("changes/rate-limit-api/design.md"), []byte(`# Design

## TODO

### Phase 1: Storage
Complexity: high (schema migration)
Risk: high (data loss risk)
- [ ] Add the rate_limits table
- [ ] Docs: update docs/reference/schema.md
`)))
	require.NoError(t, fsx.WriteFile(h.path("good-vibes.toml"), []byte(`
[implement.pairs.deep]
worker = "claude@rating-worker"
reviewers = ["claude@rating-reviewer"]

[implement.rating_pairs]
high = "deep"

[implement.complexity.high]
max_rounds = 5

[implement.risk.high]
review_cadence = "phase"
`)))

	out := h.mustRun("implement", "rate-limit-api", "--style", "orchestrated", "--print")

	assert.Contains(t, out, "complexity high, risk high\n")
	assert.Contains(
		t,
		out,
		"Phase 1: Storage · [c:high r:high] · worker claude@rating-worker; reviewers claude@rating-reviewer; review per phase",
	)
	assert.Contains(t, out, "max rounds 5\n")
}

func TestImplementPrintProfileFromProposalEffort(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()
	require.NoError(t, fsx.WriteFile(h.path("changes/rate-limit-api/proposal.md"), []byte(`---
status: designed
created: 2026-10-28
complexity: high
risk: high
---

# Proposal
`)))
	require.NoError(t, fsx.WriteFile(h.path("good-vibes.toml"), []byte(`
[implement.pairs.deep]
worker = "claude@pair-worker"

[implement.rating_pairs]
high = "deep"

[implement.complexity.high]
max_rounds = 6

[implement.final]
reviewers = ["claude@proposal-reviewer"]
`)))
	var seen tui.PickOptions
	h.preview = func(_ context.Context, opts tui.PickOptions) (*tui.Selection, error) {
		seen = opts
		return nil, tui.ErrCanceled
	}

	h.mustRun("implement", "rate-limit-api", "--style", "orchestrated")

	require.NotNil(t, seen.Start)
	def := seen.Start.Default()
	assert.Equal(t, "Pair · deep · config", def.Label)
	assert.Equal(t, 6, def.Roles.MaxRounds)
	require.NotNil(t, def.Final)
	assert.Equal(t, []orchestrate.Role{{Harness: "claude", Model: "proposal-reviewer"}}, def.Final.Reviewers)
}

func TestImplementPrintProfileFromEffortBeatsConfiguredProfile(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()
	require.NoError(t, fsx.WriteFile(h.path("changes/rate-limit-api/design.md"), []byte(`# Design

## TODO

### Phase 1: Storage
Complexity: high (complex)
Risk: high (risky)
- [ ] Add the rate_limits table
- [ ] Docs: update docs/reference/schema.md
`)))
	require.NoError(t, fsx.WriteFile(h.path("good-vibes.toml"), []byte(`
[implement]
profile = "steady"

[implement.pairs.deep]
worker = "claude@careful-worker"

[implement.rating_pairs]
high = "deep"

[implement.profiles.steady]
worker = "claude@steady-worker"
`)))

	out := h.mustRun("implement", "rate-limit-api", "--style", "orchestrated", "--print")

	assert.Contains(t, out, "complexity high, risk high\n")
	assert.Contains(t, out, "Phase 1: Storage · [c:high r:high] · worker claude@careful-worker")
}

func TestImplementPrintProfileFlagBeatsRating(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()
	require.NoError(t, fsx.WriteFile(h.path("changes/rate-limit-api/design.md"), []byte(`# Design

## TODO

### Phase 1: Storage
Complexity: high (the API rewrite touches every handler)
- [ ] Add the rate_limits table
- [ ] Docs: none (internal only)
`)))
	require.NoError(t, fsx.WriteFile(h.path("good-vibes.toml"), []byte(`
[implement.pairs.deep]
worker = "claude@careful-worker"

[implement.rating_pairs]
high = "deep"

[implement.profiles.steady]
worker = "claude@steady-worker"
`)))

	out := h.mustRun(
		"implement", "rate-limit-api",
		"--style", "orchestrated",
		"--profile", "steady",
		"--print",
	)

	assert.Contains(t, out, "profile steady (from --profile)")
	assert.Contains(t, out, "worker claude@steady-worker")
}

func TestImplementPrintEffortRoster(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()
	require.NoError(t, fsx.WriteFile(h.path("changes/rate-limit-api/design.md"), []byte(`# Design

## TODO

### Phase 1: Storage
Complexity: low (simple table)
Risk: low (additive)
- [ ] Add the rate_limits table

### Phase 2: API
Complexity: high (auth middleware)
Risk: high (security boundary)
- [ ] Add the limit middleware

### Phase 3: Docs
- [ ] Docs: update docs/reference/schema.md
`)))
	require.NoError(t, fsx.WriteFile(h.path("good-vibes.toml"), []byte(`
[implement]
style = "orchestrated"
worker = "claude:mid"
reviewers = ["claude:top"]
review_cadence = "change"

[implement.pairs.deep]
worker = "claude@careful-worker"
reviewers = ["claude@careful-reviewer"]

[implement.rating_pairs]
low = "deep"
high = "deep"

[implement.complexity.high]
max_rounds = 5

[implement.risk.low]
review_cadence = "change"

[implement.risk.high]
review_cadence = "phase"
`)))

	out := h.mustRun("implement", "rate-limit-api", "--print")

	assert.Contains(t, out, "complexity high, risk high\n")
	assert.Contains(t, out, "Phase 1: Storage · [c:low r:low] · worker claude@careful-worker; final review\n")
	assert.Contains(
		t,
		out,
		"Phase 2: API · [c:high r:high] · worker claude@careful-worker; reviewers claude@careful-reviewer; review per phase\n",
	)
	assert.Contains(t, out, "Phase 3: Docs · worker claude@careful-worker; final review\n")
	assert.Contains(t, out, "max rounds 5\n")
}

func TestImplementNoPickUsesEffortRoster(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()
	require.NoError(t, fsx.WriteFile(h.path("changes/rate-limit-api/design.md"), []byte(`# Design

## TODO

### Phase 1: Storage
Complexity: low (simple)
Risk: low (safe)
- [ ] Add the rate_limits table

### Phase 2: API
Complexity: high (complex)
Risk: high (risky)
- [ ] Add the limit middleware

### Phase 3: Docs
- [ ] Docs: update docs/reference/schema.md
`)))
	require.NoError(t, fsx.WriteFile(h.path("good-vibes.toml"), []byte(`
[implement]
style = "orchestrated"
worker = "claude@base-worker"
reviewers = ["claude:top"]
review_cadence = "change"

[implement.pairs.deep]
worker = "claude@careful-worker"
reviewers = ["claude@careful-reviewer"]

[implement.rating_pairs]
low = "deep"
high = "deep"

[implement.risk.low]
review_cadence = "change"

[implement.risk.high]
review_cadence = "phase"
`)))
	h.git("init", "-q", "-b", "main")
	h.git("add", "-A")
	h.git("commit", "-q", "-m", "base")
	h.adapter = &fakeAdapter{err: errors.New("stop")}

	err := h.run("implement", "rate-limit-api", "--no-pick")
	require.Error(t, err)
	run, err := orchestrate.NewStore(h.dir).Latest("rate-limit-api")
	require.NoError(t, err)
	require.Len(t, run.Roster, 3)

	first, ok := orchestrate.FindLineup(run.Roster, 1)
	require.True(t, ok)
	assert.Equal(t, "careful-worker", first.Worker.Model)
	assert.Equal(t, "careful-reviewer", first.Reviewers[0].Model)
	assert.Equal(t, config.CadenceChange, first.Cadence)

	second, ok := orchestrate.FindLineup(run.Roster, 2)
	require.True(t, ok)
	assert.Equal(t, "careful-worker", second.Worker.Model)
	assert.Equal(t, "careful-reviewer", second.Reviewers[0].Model)
	assert.Equal(t, config.CadencePhase, second.Cadence)

	third, ok := orchestrate.FindLineup(run.Roster, 3)
	require.True(t, ok)
	assert.Equal(t, "careful-worker", third.Worker.Model)
	assert.Equal(t, "careful-reviewer", third.Reviewers[0].Model)
	assert.Equal(t, config.CadenceChange, third.Cadence)
}

func TestStatusShowsRatings(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()
	require.NoError(t, fsx.WriteFile(h.path("changes/rate-limit-api/design.md"), []byte(`# Design: rate limit the API

## Context

Traffic is uneven.

## Approach

Count per key.

## Risks

Limits can be too tight.

## TODO

### Phase 1: Storage

Complexity: low (simple table)
Risk: medium (migration)

- [ ] Add the rate_limits table

### Phase 2: API

Complexity: high (rewrite handlers)

- [ ] Add the limit middleware
`)))
	h.mustRun("design", "rate-limit-api")
	require.NoError(t, fsx.WriteFile(h.path("good-vibes.toml"), []byte(`
[implement]
style = "orchestrated"

[implement.pairs.mid]
worker = "claude@mid-worker"

[implement.rating_pairs]
low = "mid"
high = "mid"
`)))
	h.git("init", "-q", "-b", "main")
	h.git("add", "-A")
	h.git("commit", "-q", "-m", "base")
	h.adapter = &fakeAdapter{err: errors.New("stop")}
	require.Error(t, h.run("implement", "rate-limit-api", "--no-pick"))

	table := h.mustRun("status")
	assert.Contains(t, table, "SLUG")
	assert.Contains(t, table, "COMPLEXITY")
	assert.Contains(t, table, "RISK")
	assert.NotContains(t, table, "EFFORT")
	assert.Contains(t, table, "rate-limit-api")
	assert.Contains(t, table, "high")
	assert.Contains(t, table, "med")

	out := h.mustRun("status", "rate-limit-api")
	assert.Contains(t, out, "complexity high, risk medium")
	assert.Contains(t, out, "Phase 1: Storage · [c:low r:med]")
	assert.Contains(t, out, "Phase 2: API · [c:high]")
}

func TestImplementStartPreviewOffersEffortRoster(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()
	require.NoError(t, fsx.WriteFile(h.path("changes/rate-limit-api/design.md"), []byte(`# Design

## TODO

### Phase 1: Storage
Complexity: low (simple)
Risk: low (safe)
- [ ] Add the rate_limits table

### Phase 2: API
Complexity: high (complex)
Risk: high (risky)
- [ ] Add the limit middleware

### Phase 3: Docs
- [ ] Docs: update docs/reference/schema.md
`)))
	require.NoError(t, fsx.WriteFile(h.path("good-vibes.toml"), []byte(`
[implement]
style = "orchestrated"
worker = "claude:mid"
reviewers = ["claude:top"]

[implement.pairs.deep]
worker = "claude@careful-worker"

[implement.rating_pairs]
low = "deep"
high = "deep"
`)))
	var seen tui.PickOptions
	h.preview = func(_ context.Context, opts tui.PickOptions) (*tui.Selection, error) {
		seen = opts
		return nil, tui.ErrCanceled
	}

	h.mustRun("implement", "rate-limit-api")

	require.NotNil(t, seen.Start)
	def := seen.Start.Default()
	assert.Equal(t, "Pair · deep · config", def.Label)
	assert.Empty(t, def.Profile, "a pair choice is not a named profile entry")
	require.Len(t, def.Roster, 3)
	first, ok := orchestrate.FindLineup(def.Roster, 1)
	require.True(t, ok)
	assert.Equal(t, "careful-worker", first.Worker.Model)
	second, ok := orchestrate.FindLineup(def.Roster, 2)
	require.True(t, ok)
	assert.Equal(t, "careful-worker", second.Worker.Model)

	found := false
	for _, style := range seen.Start.Choices {
		if style.Label != "Pair · deep · config" {
			continue
		}
		found = true
		assert.Equal(t, def.Roster, style.Roster)
		assert.Equal(t, def.Roles, style.Roles)
	}
	assert.True(t, found, "the start screen offers the pair choice")
}

func TestImplementWorkerFlagOverridesEffortRoster(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()
	require.NoError(t, fsx.WriteFile(h.path("changes/rate-limit-api/design.md"), []byte(`# Design

## TODO

### Phase 1: Storage
Complexity: low (simple)
Risk: low (safe)
- [ ] Add the rate_limits table

### Phase 2: API
Complexity: high (complex)
Risk: high (risky)
- [ ] Add the limit middleware

### Phase 3: Docs
- [ ] Docs: update docs/reference/schema.md
`)))
	require.NoError(t, fsx.WriteFile(h.path("good-vibes.toml"), []byte(`
[implement]
style = "orchestrated"

[implement.pairs.deep]
worker = "claude@careful-worker"

[implement.rating_pairs]
low = "deep"
high = "deep"
`)))

	out := h.mustRun("implement", "rate-limit-api", "--worker", "claude@override", "--print")

	assert.Contains(t, out, "complexity high, risk high\n")
	assert.Contains(t, out, "worker claude@override")
	assert.Contains(t, out, "Phase 2: API · [c:high r:high] · worker claude@override; final review\n",
		"--worker fills every phase")
	assert.NotContains(t, out, "quick-worker")
	assert.NotContains(t, out, "careful-worker")
}

func TestImplementResumeKeepsRatingProfileAndRoster(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()
	require.NoError(t, fsx.WriteFile(h.path("changes/rate-limit-api/design.md"), []byte(`# Design

## TODO

### Phase 1: Storage
Complexity: high (complex migration)
Risk: high (data loss risk)
- [ ] Add the rate_limits table
- [ ] Docs: update docs/reference/schema.md
`)))
	require.NoError(t, fsx.WriteFile(h.path("good-vibes.toml"), []byte(`
[implement.profiles.careful]
worker = "claude@rating-worker"
reviewers = ["claude@rating-reviewer"]
max_rounds = 4
`)))
	h.git("init", "-q", "-b", "main")
	h.git("add", "-A")
	h.git("commit", "-q", "-m", "base")
	h.adapter = &fakeAdapter{err: errors.New("stop")}

	err := h.run("implement", "rate-limit-api", "--style", "orchestrated", "--profile", "careful", "--no-pick")
	require.Error(t, err)
	store := orchestrate.NewStore(h.dir)
	run, err := store.Latest("rate-limit-api")
	require.NoError(t, err)
	require.Equal(t, "careful", run.Profile, "the run saved the selected profile")

	run.Roles = &orchestrate.Roles{
		Worker:    orchestrate.Role{Harness: "claude", Model: "saved-worker"},
		MaxRounds: 4,
	}
	run.Roster = []orchestrate.PhaseLineup{{
		Phase:     1,
		PhaseName: "Phase 1: Storage",
		Worker:    orchestrate.Role{Harness: "claude", Model: "saved-roster-worker"},
		Reviewers: []orchestrate.Role{{Harness: "claude", Model: "saved-roster-reviewer"}},
		Cadence:   config.CadencePhase,
	}}
	require.NoError(t, store.Save(run))

	// Later edits change the config. A resume keeps the profile and roster the run saved.
	require.NoError(t, fsx.WriteFile(h.path("good-vibes.toml"), []byte(`
[implement.pairs.changed]
worker = "claude@changed-worker"

[implement.rating_pairs]
high = "changed"

[implement.complexity.high]
max_rounds = 5

[implement.profiles.careful]
worker = "claude@changed-profile-worker"
max_rounds = 5
`)))

	out := h.mustRun("implement", "rate-limit-api", "--run", run.ID, "--print")

	assert.Contains(t, out, "resume "+run.ID+": careful")
	assert.Contains(t, out, "worker claude@saved-roster-worker")
	assert.Contains(t, out, "complexity high, risk high")
	wantRoster := "Phase 1: Storage · [c:high r:high] · worker claude@saved-roster-worker; " +
		"reviewers claude@saved-roster-reviewer; review per phase"
	assert.Contains(t, out, wantRoster)
	assert.NotContains(t, out, "changed-worker")
	assert.NotContains(t, out, "changed-profile-worker")
}

func TestImplementMaxRoundsFlag(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()

	out := h.mustRun("implement", "rate-limit-api", "--max-rounds", "7", "--print")

	assert.Contains(t, out, "style orchestrated")
	assert.Contains(t, out, "max rounds 7")
}

func TestImplementMaxRoundsFlagBeatsComplexityBudget(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()
	require.NoError(t, fsx.WriteFile(h.path("changes/rate-limit-api/design.md"), []byte(`# Design

## TODO

### Phase 1: Storage
Complexity: high (complex migration)
- [ ] Add the rate_limits table
- [ ] Docs: update docs/reference/schema.md
`)))
	require.NoError(t, fsx.WriteFile(h.path("good-vibes.toml"), []byte(`
[implement]
style = "orchestrated"
worker = "claude:mid"
max_rounds = 2

[implement.pairs.deep]
worker = "claude@careful-worker"

[implement.rating_pairs]
high = "deep"

[implement.complexity.high]
max_rounds = 5
`)))

	out := h.mustRun("implement", "rate-limit-api", "--print")
	assert.Contains(t, out, "complexity high\n")
	assert.NotContains(t, out, "risk ")
	assert.Contains(t, out, "Phase 1: Storage · [c:high] · worker claude@careful-worker")
	assert.Contains(t, out, "max rounds 5\n")

	out = h.mustRun("implement", "rate-limit-api", "--max-rounds", "7", "--print")
	assert.Contains(t, out, "max rounds 7\n")

	var seen tui.PickOptions
	h.preview = func(_ context.Context, opts tui.PickOptions) (*tui.Selection, error) {
		seen = opts
		return nil, tui.ErrCanceled
	}
	h.mustRun("implement", "rate-limit-api", "--max-rounds", "7")
	require.NotNil(t, seen.Start)
	assert.Equal(t, 7, seen.Start.Default().Roles.MaxRounds)
}

func TestImplementPrintTeamsWithGroups(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.mustRun("propose", "rate-limit-api")
	h.mustRun("design", "rate-limit-api")
	require.NoError(t, fsx.WriteFile(
		h.path("changes/rate-limit-api/design.md"),
		[]byte(implementGroupDesign),
	))
	fillChange(t, h, "rate-limit-api")
	h.mustRun("design", "rate-limit-api")

	out := h.mustRun("implement", "rate-limit-api", "--style", "orchestrated", "--teams", "3", "--print")

	assert.Contains(t, out, "teams: 3 (groups: base, panel)")
}

func TestImplementPrintTeamsWithoutGroup(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()

	out := h.mustRun("implement", "rate-limit-api", "--teams", "3", "--print")

	assert.NotContains(t, out, "teams:", "a design without a group shows no team count")
}

func TestImplementRejectsZeroTeams(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()

	err := h.run("implement", "rate-limit-api", "--teams", "0", "--print")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "--teams must be at least 1")
}

func TestImplementTeamsFlagWithSessionStyle(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()

	err := h.run("implement", "rate-limit-api", "--style", "session", "--teams", "3", "--print")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "--teams need an orchestrated run")
}

func TestImplementPrintResumeTeams(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()
	run := stoppedRun(t, h, orchestrate.Roles{
		Worker:    orchestrate.Role{Harness: "claude", Tier: "mid"},
		MaxRounds: 3,
	})
	// A pre-settings run can still save a team count.
	run.Settings.Teams = 3
	require.NoError(t, orchestrate.NewStore(h.dir).Save(run))

	out := h.mustRun("implement", "rate-limit-api", "--run", run.ID, "--print")

	assert.Contains(t, out, "teams 3", "a resume plan prints the saved count")
}

func TestImplementPrintResumeTeamsFlagWins(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()
	run := stoppedRun(t, h, orchestrate.Roles{
		Worker:    orchestrate.Role{Harness: "claude", Tier: "mid"},
		MaxRounds: 3,
	})
	run.Settings.Teams = 3
	require.NoError(t, orchestrate.NewStore(h.dir).Save(run))

	out := h.mustRun("implement", "rate-limit-api", "--run", run.ID, "--print", "--teams", "2")

	assert.Contains(t, out, "teams 2", "--print honors the flag over the saved count")
	assert.NotContains(t, out, "teams 3")
}

func TestImplementResumeTeamsReachesOptions(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()
	h.git("init", "-q", "-b", "main")
	h.git("add", "-A")
	h.git("commit", "-q", "-m", "base")
	run := stoppedRun(t, h, orchestrate.Roles{
		Worker:    orchestrate.Role{Harness: "claude", Tier: "mid"},
		MaxRounds: 3,
	})
	run.Settings.ReviewerSession = "task"
	run.Settings.Teams = 1
	store := orchestrate.NewStore(h.dir)
	require.NoError(t, store.Save(run))

	// The run has no branch or base, so setup stops after the resume applies
	// the flag and saves it. That leaves the saved count to inspect.
	err := h.run("implement", "rate-limit-api", "--resume", "--teams", "3", "--no-pick")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "cannot resume")

	loaded, err := store.Find("rate-limit-api", run.ID)
	require.NoError(t, err)
	assert.Equal(t, 3, loaded.Settings.Teams, "--teams reaches Options.Teams on a resume")
}

func TestImplementResumePreviewFinalWorkerMatchesRun(t *testing.T) {
	t.Parallel()
	testkit.WholeRun(t)
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()
	h.git("init", "-q", "-b", "main")
	h.git("add", "-A")
	h.git("commit", "-q", "-m", "base")
	h.adapter = &fakeAdapter{err: errors.New("stop")}
	_ = h.run("implement", "rate-limit-api", "--style", "orchestrated", "--no-pick")

	store := orchestrate.NewStore(h.dir)
	run, err := store.Latest("rate-limit-api")
	require.NoError(t, err)
	require.NotEmpty(t, run.Worktree)
	require.DirExists(t, run.Worktree)
	run.Roles = &orchestrate.Roles{
		Worker:    orchestrate.Role{Harness: "claude", Model: "saved-worker"},
		MaxRounds: 3,
	}
	run.Roster = []orchestrate.PhaseLineup{{
		Phase:     run.Phase,
		PhaseName: "Storage",
		Worker:    orchestrate.Role{Harness: "claude", Model: "roster-worker"},
	}}
	run.Final = nil
	// Zero settings make the plan read the current config, as an older run does.
	run.Settings = orchestrate.RunSettings{}
	require.NoError(t, store.Save(run))
	require.NoError(t, fsx.WriteFile(h.path("good-vibes.toml"), []byte(`
[implement.final.verify]
max_fails = 1

[[implement.final.verify.checks]]
name = "fail"
run = "false"
`)))

	var seen tui.PickOptions
	h.preview = func(_ context.Context, opts tui.PickOptions) (*tui.Selection, error) {
		seen = opts
		return &tui.Selection{Style: tui.StyleOrchestrated, Plan: opts.Plan}, nil
	}
	fake := &fakeAdapter{}
	h.adapter = fake
	_ = h.run("implement", "rate-limit-api", "--resume")

	require.NotNil(t, seen.Plan)
	require.NotNil(t, seen.Plan.Final)
	assert.Equal(t, "roster-worker", seen.Plan.Final.Worker.Model,
		"the preview inherits the roster's last phase worker")
	assert.Equal(t, seen.Plan.Final.Worker.Model, fake.req.Model,
		"the run's final worker is the one the preview showed")
}

func TestImplementResumeNoPickUsesPreviewPlan(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()
	h.git("init", "-q", "-b", "main")
	h.git("add", "-A")
	h.git("commit", "-q", "-m", "base")
	run := stoppedRun(t, h, orchestrate.Roles{
		Worker:    orchestrate.Role{Harness: "claude", Model: "saved-worker"},
		MaxRounds: 3,
	})
	run.Roster = []orchestrate.PhaseLineup{{
		Phase:     1,
		PhaseName: "Storage",
		Worker:    orchestrate.Role{Harness: "claude", Model: "roster-worker"},
	}}
	run.Final = &orchestrate.FinalLineup{
		Worker:    orchestrate.Role{Harness: "claude", Model: "saved-final"},
		Reviewers: []orchestrate.Role{{Harness: "opencode", Tier: "top"}},
		MaxRounds: 2,
	}
	run.Settings.Teams = 2
	store := orchestrate.NewStore(h.dir)
	require.NoError(t, store.Save(run))

	var seen tui.PickOptions
	h.preview = func(_ context.Context, opts tui.PickOptions) (*tui.Selection, error) {
		seen = opts
		return &tui.Selection{Style: tui.StyleOrchestrated, Plan: opts.Plan}, nil
	}
	err := h.run("implement", "rate-limit-api", "--resume")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "cannot resume")
	require.NotNil(t, seen.Plan)

	h.preview = func(context.Context, tui.PickOptions) (*tui.Selection, error) {
		t.Fatal("--no-pick must skip the preview")
		return nil, nil
	}
	err = h.run("implement", "rate-limit-api", "--resume", "--no-pick")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "cannot resume")

	loaded, err := store.Find("rate-limit-api", run.ID)
	require.NoError(t, err)
	assert.Equal(t, seen.Plan.Teams, loaded.Settings.Teams, "--no-pick saves the preview's team count")
	assert.Equal(t, seen.Plan.Roster, loaded.Roster, "--no-pick copies the preview's roster")
	require.NotNil(t, loaded.Final)
	require.NotNil(t, seen.Plan.Final)
	assert.Equal(t, *seen.Plan.Final, *loaded.Final, "--no-pick copies the preview's final lineup")
}

func TestImplementStartPreviewSeedsTeams(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()
	var seen tui.PickOptions
	h.preview = func(_ context.Context, opts tui.PickOptions) (*tui.Selection, error) {
		seen = opts
		return &tui.Selection{
			Style: tui.StyleOrchestrated,
			Roles: orchestrate.Roles{
				Worker:    orchestrate.Role{Harness: "claude", Tier: "mid"},
				MaxRounds: 3,
			},
		}, nil
	}

	err := h.run("implement", "rate-limit-api", "--teams", "3")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "not a git repository")
	require.NotNil(t, seen.Start)
	assert.Equal(t, 3, seen.Start.Default().Teams, "--teams seeds the start screen")
	require.NotEmpty(t, seen.Start.Choices)
	for _, style := range seen.Start.Choices {
		assert.Equal(t, 3, style.Teams, "every style starts from the flag layer")
	}
}

func TestImplementResumePreviewTeamsReachesOptions(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()
	h.git("init", "-q", "-b", "main")
	h.git("add", "-A")
	h.git("commit", "-q", "-m", "base")
	roles := orchestrate.Roles{
		Worker:    orchestrate.Role{Harness: "claude", Tier: "mid"},
		MaxRounds: 3,
	}
	run := stoppedRun(t, h, roles)
	run.Settings.Teams = 1
	store := orchestrate.NewStore(h.dir)
	require.NoError(t, store.Save(run))
	var seen tui.PickOptions
	h.preview = func(_ context.Context, opts tui.PickOptions) (*tui.Selection, error) {
		seen = opts
		plan := *opts.Plan
		plan.Teams = 2
		return &tui.Selection{
			Style:  tui.StyleOrchestrated,
			Roles:  roles,
			Roster: orchestrate.CloneLineups(opts.Plan.Roster),
			Teams:  2,
			Plan:   &plan,
		}, nil
	}

	// The run has no branch or base, so setup stops after the resume applies
	// the selection and saves it.
	err := h.run("implement", "rate-limit-api", "--resume")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "cannot resume")
	require.NotNil(t, seen.Plan)
	assert.Equal(t, 1, seen.Plan.Teams, "the saved count seeds the resume preview")
	require.NotNil(t, seen.Start)
	require.NotEmpty(t, seen.Start.Choices)
	assert.Equal(t, 1, seen.Start.Choices[0].Teams)

	loaded, err := store.Find("rate-limit-api", run.ID)
	require.NoError(t, err)
	assert.Equal(t, 2, loaded.Settings.Teams, "the preview's count reaches the plan Start runs")
}

func TestImplementStartPreviewSeedsFinalGate(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()
	require.NoError(t, fsx.WriteFile(h.path("good-vibes.toml"), []byte(`
[implement.final]
reviewers = ["claude:top"]

[[implement.final.verify.checks]]
name = "race"
run = "go test -race ./..."
`)))
	var seen tui.PickOptions
	h.preview = func(_ context.Context, opts tui.PickOptions) (*tui.Selection, error) {
		seen = opts
		return &tui.Selection{
			Style: tui.StyleOrchestrated,
			Roles: orchestrate.Roles{
				Worker:    orchestrate.Role{Harness: "claude", Tier: "mid"},
				MaxRounds: 3,
			},
		}, nil
	}

	err := h.run("implement", "rate-limit-api", "--style", "orchestrated")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "not a git repository")
	require.NotNil(t, seen.Start)
	final := seen.Start.Default().Final
	require.NotNil(t, final)
	assert.Equal(t, orchestrate.Role{Harness: "claude", Tier: "mid"}, final.Worker)
	assert.Equal(t, []orchestrate.Role{{Harness: "claude", Tier: "top"}}, final.Reviewers)
}

func TestImplementResumePreviewSeedsSavedFinalGate(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()
	run := stoppedRun(t, h, orchestrate.Roles{
		Worker:    orchestrate.Role{Harness: "claude", Tier: "mid"},
		MaxRounds: 3,
	})
	run.Final = &orchestrate.FinalLineup{
		Worker:    orchestrate.Role{Harness: "claude", Model: "saved-final"},
		Reviewers: []orchestrate.Role{{Harness: "opencode", Tier: "top"}},
		MaxRounds: 2,
	}
	run.Settings.FinalVerify = config.VerifyConfig{Checks: []config.CheckConfig{{Name: "test", Run: "go test ./..."}}}
	require.NoError(t, orchestrate.NewStore(h.dir).Save(run))
	var seen tui.PickOptions
	h.preview = func(_ context.Context, opts tui.PickOptions) (*tui.Selection, error) {
		seen = opts
		return &tui.Selection{
			Style: tui.StyleOrchestrated,
			Roles: orchestrate.Roles{
				Worker:    orchestrate.Role{Harness: "claude", Tier: "mid"},
				MaxRounds: 3,
			},
			Plan: opts.Plan,
		}, nil
	}

	err := h.run("implement", "rate-limit-api", "--resume")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "not a git repository")
	require.NotNil(t, seen.Plan)
	require.NotNil(t, seen.Plan.Final)
	assert.Equal(t, "saved-final", seen.Plan.Final.Worker.Model)
	assert.Equal(t, 2, seen.Plan.Final.MaxRounds)
}

func TestImplementStyleSessionRejectsRunFlags(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()

	err := h.run(
		"implement", "rate-limit-api",
		"--style", "session",
		"--reviewer", "claude:top",
		"--print",
	)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "orchestrated")
}

func TestImplementHarnessFlagFeedsRoles(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()

	out := h.mustRun(
		"implement", "rate-limit-api",
		"--harness", "opencode",
		"--max-rounds", "2",
		"--print",
	)

	assert.Contains(t, out, "worker opencode:mid")
	assert.Contains(t, out, "reviewer 1 opencode:top")
	assert.Contains(t, out, "max rounds 2")
}

func TestImplementPrintNamedRun(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()

	store := orchestrate.NewStore(h.dir)
	older, err := store.New("rate-limit-api", "fast", fixedNow)
	require.NoError(t, err)
	newer, err := store.New("rate-limit-api", "careful", fixedNow.Add(time.Minute))
	require.NoError(t, err)
	older.Status = orchestrate.Stopped
	older.Worktree = h.path(".good-vibes", "worktrees", "rate-limit-api")
	require.NoError(t, store.Save(older))

	out := h.mustRun("implement", "rate-limit-api", "--run", older.ID, "--print")
	assert.Contains(t, out, "resume "+older.ID+": fast")
	assert.NotContains(t, out, newer.ID)

	err = h.run("implement", "rate-limit-api", "--run", "20260101-000000-gone", "--print")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "runs:")
	assert.Contains(t, err.Error(), older.ID)
}

func TestImplementPrintNamedRunUsesThatRunsEffort(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()

	store := orchestrate.NewStore(h.dir)
	older, err := store.New("rate-limit-api", "quick", fixedNow)
	require.NoError(t, err)
	older.Status = orchestrate.Stopped
	older.Worktree = h.path(".good-vibes", "worktrees", "rate-limit-easy")
	older.Phase, older.Task, older.Round = 1, 1, 1
	older.Roles = &orchestrate.Roles{
		Worker:    orchestrate.Role{Harness: "claude", Model: "easy-worker"},
		MaxRounds: 2,
	}
	older.Roster = []orchestrate.PhaseLineup{{
		Phase:     1,
		PhaseName: "Phase 1: Storage",
		Worker:    orchestrate.Role{Harness: "claude", Model: "easy-worker"},
		Cadence:   config.CadenceChange,
	}}
	writeRunChangeCopy(t, h, older.Worktree, designPhaseRated("low (a small storage change)", "low (additive)"))
	require.NoError(t, store.Save(older))

	newer, err := store.New("rate-limit-api", "careful", fixedNow.Add(time.Minute))
	require.NoError(t, err)
	newer.Status = orchestrate.Stopped
	newer.Worktree = h.path(".good-vibes", "worktrees", "rate-limit-hard")
	newer.Phase, newer.Task, newer.Round = 1, 1, 1
	newer.Roles = &orchestrate.Roles{
		Worker:    orchestrate.Role{Harness: "claude", Model: "hard-worker"},
		MaxRounds: 5,
	}
	newer.Roster = []orchestrate.PhaseLineup{{
		Phase:     1,
		PhaseName: "Phase 1: Storage",
		Worker:    orchestrate.Role{Harness: "claude", Model: "hard-worker"},
		Cadence:   config.CadencePhase,
	}}
	writeRunChangeCopy(t, h, newer.Worktree, designPhaseRated("high (every handler changes)", "high (breaking)"))
	require.NoError(t, store.Save(newer))

	out := h.mustRun("implement", "rate-limit-api", "--run", older.ID, "--print")

	assert.Contains(t, out, "resume "+older.ID+": quick")
	assert.Contains(t, out, "complexity low, risk low",
		"the named run's ratings, not the newest run's")
	assert.Contains(t, out, "Phase 1: Storage · [c:low r:low] · worker claude@easy-worker",
		"the roster badge comes from the named run")
	assert.NotContains(t, out, "complexity high")
	assert.NotContains(t, out, "[c:high")
}

// designPhaseRated inserts Complexity and Risk lines under Phase 1.
func designPhaseRated(complexity, risk string) string {
	return strings.Replace(
		implementDesign,
		"### Phase 1: Storage\n",
		"### Phase 1: Storage\nComplexity: "+complexity+"\nRisk: "+risk+"\n",
		1,
	)
}

// writeRunChangeCopy writes the fixture change into a run's worktree with a
// given design.
func writeRunChangeCopy(t *testing.T, h *harness, worktree, design string) {
	t.Helper()
	proposal, err := os.ReadFile(h.path("changes", "rate-limit-api", "proposal.md"))
	require.NoError(t, err)
	dir := filepath.Join(worktree, "changes", "rate-limit-api")
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, "proposal.md"), proposal))
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, "design.md"), []byte(design)))
}

func TestImplementPrintResumeRoster(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()
	run := stoppedRun(t, h, orchestrate.Roles{
		Worker:    orchestrate.Role{Harness: "claude", Tier: "mid"},
		Reviewers: []orchestrate.Role{{Harness: "claude", Tier: "top"}},
		MaxRounds: 3,
	})
	run.Roster = []orchestrate.PhaseLineup{
		{
			Phase:     1,
			PhaseName: "Phase 1: Storage",
			Worker:    orchestrate.Role{Harness: "claude", Tier: "mid"},
			Reviewers: []orchestrate.Role{{Harness: "opencode", Tier: "top"}},
		},
		{
			Phase:     2,
			PhaseName: "Phase 2: API",
			Worker:    orchestrate.Role{Harness: "opencode", Model: "gpt-5"},
		},
	}
	require.NoError(t, orchestrate.NewStore(h.dir).Save(run))

	out := h.mustRun("implement", "rate-limit-api", "--run", run.ID, "--print")

	assert.Contains(t, out, "roster 2")
	assert.Contains(t, out, "Phase 1: Storage · worker claude:mid; reviewers opencode:top")
	assert.Contains(t, out, "Phase 2: API · worker opencode@gpt-5; reviewers none")
}

func TestImplementPickPhasesNeedsRun(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()

	err := h.run("implement", "rate-limit-api", "--pick-phases")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "need an orchestrated run")
}

func TestImplementPickPhasesAcceptsRun(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()

	err := h.run("implement", "rate-limit-api", "--style", "orchestrated", "--pick-phases")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not a git repository")
	assert.NotContains(t, err.Error(), "need an orchestrated run")
}

func TestImplementRunRefusesStyleAndDone(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()

	err := h.run("implement", "rate-limit-api", "--style", "orchestrated", "--run", "any", "--print")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "leave --style")

	store := orchestrate.NewStore(h.dir)
	done, err := store.New("rate-limit-api", "careful", fixedNow)
	require.NoError(t, err)
	done.Status = orchestrate.Done
	require.NoError(t, store.Save(done))

	err = h.run("implement", "rate-limit-api", "--run", done.ID, "--print")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "is done")
}

func TestStatusPrintsResumeCommand(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()

	store := orchestrate.NewStore(h.dir)
	run, err := store.New("rate-limit-api", "careful", fixedNow)
	require.NoError(t, err)
	run.Status = orchestrate.Stopped
	run.StopReason = "max rounds (3) reached"
	run.Worktree = h.path(".good-vibes", "worktrees", "rate-limit-api")
	run.Roles = &orchestrate.Roles{
		Worker:    orchestrate.Role{Harness: "claude", Model: "opus"},
		Reviewers: []orchestrate.Role{{Harness: "opencode", Tier: "mid"}},
		MaxRounds: 3,
	}
	run.Roster = []orchestrate.PhaseLineup{
		{
			Phase:     1,
			PhaseName: "Phase 1: Storage",
			Worker:    orchestrate.Role{Harness: "claude", Model: "opus"},
			Reviewers: []orchestrate.Role{{Harness: "opencode", Tier: "mid"}},
		},
		{
			Phase:     2,
			PhaseName: "Phase 2: API",
			Worker:    orchestrate.Role{Harness: "claude", Model: "sonnet"},
		},
	}
	require.NoError(t, store.Save(run))

	out := h.mustRun("status", "rate-limit-api")
	assert.Contains(t, out, "resume: good-vibes implement rate-limit-api --run "+run.ID)
	assert.Contains(t, out, "worker: claude@opus")
	assert.Contains(t, out, "reviewer 1: opencode:mid")
	assert.Contains(t, out, "roster 2")
	assert.Contains(t, out, "Phase 2: API · worker claude@sonnet; reviewers none")
}

func TestImplementPrintUsesConfigRoles(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()
	require.NoError(t, fsx.WriteFile(h.path("good-vibes.toml"), []byte(`
[implement]
worker = "top"
reviewers = ["mid"]
max_rounds = 5
`)))

	out := h.mustRun("implement", "rate-limit-api", "--style", "orchestrated", "--print")

	assert.Contains(t, out, "style orchestrated")
	assert.Contains(t, out, "worker claude:top")
	assert.Contains(t, out, "reviewer 1 claude:mid")
	assert.Contains(t, out, "max rounds 5")
}

func TestOrchestratedRunGuardsMainTree(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()
	store := orchestrate.NewStore(h.dir)
	store.Now = func() time.Time { return fixedNow }
	run, err := store.New("rate-limit-api", "careful", fixedNow)
	require.NoError(t, err)
	run.Status = orchestrate.Running
	run.Worktree = h.path(".good-vibes", "worktrees", "rate-limit-api")
	run.Branch = "rate-limit-api"
	run.Base = "abc"
	require.NoError(t, store.Save(run))

	err = h.run("design", "rate-limit-api")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "run")
	assert.Contains(t, err.Error(), "is unfinished")

	err = h.run("done", "rate-limit-api")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "is unfinished")

	err = h.run("implement", "rate-limit-api")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "good-vibes implement rate-limit-api --run "+run.ID)

	out := h.mustRun("status", "rate-limit-api")
	assert.Contains(t, out, "run: "+run.ID+" careful")
	assert.Contains(t, out, "worktree: .good-vibes/worktrees/rate-limit-api")
}

func TestImplementRequiresDesign(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.mustRun("propose", "rate-limit-api")

	err := h.run("implement", "rate-limit-api", "--print")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "run `good-vibes design rate-limit-api`")
}

func TestImplementPrintPickedRoles(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()

	out := h.mustRun(
		"implement", "rate-limit-api",
		"--style", "orchestrated",
		"--worker", "claude@claude-opus-4-1",
		"--reviewer", "opencode@anthropic/claude-sonnet-4.5",
		"--print",
	)

	assert.Contains(t, out, "worker claude@claude-opus-4-1")
	assert.Contains(t, out, "reviewer 1 opencode@anthropic/claude-sonnet-4.5")
	assert.Contains(t, out, "ui plain")
	assert.Contains(t, out, "max rounds 3")
}

func TestImplementPrintWithoutReviewers(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()

	out := h.mustRun("implement", "rate-limit-api", "--no-reviewers", "--print")

	assert.Contains(t, out, "worker claude:mid")
	assert.NotContains(t, out, "reviewer 1")
}

func TestImplementWorkerFlagImpliesOrchestrated(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()

	out := h.mustRun("implement", "rate-limit-api", "--worker", "claude@opus", "--print")

	assert.Contains(t, out, "style orchestrated")
	assert.Contains(t, out, "worker claude@opus")
}

func TestImplementResumeRejectsRoleFlags(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()

	store := orchestrate.NewStore(h.dir)
	run, err := store.New("rate-limit-api", "careful", fixedNow)
	require.NoError(t, err)
	run.Status = orchestrate.Stopped
	require.NoError(t, store.Save(run))

	err = h.run("implement", "rate-limit-api", "--run", run.ID, "--worker", "claude@opus")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "phase prompt")
}

func TestImplementRejectsBadReviewer(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()

	err := h.run("implement", "rate-limit-api", "--reviewer", "claude@", "--print")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no model")
}

func TestImplementResumePreviewFinalGate(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()
	require.NoError(t, fsx.WriteFile(
		h.path("changes/rate-limit-api/design.md"),
		[]byte(strings.ReplaceAll(implementDesign, "- [ ]", "- [x]")),
	))
	roles := orchestrate.Roles{
		Worker:    orchestrate.Role{Harness: "claude", Tier: "mid"},
		Reviewers: []orchestrate.Role{{Harness: "claude", Tier: "top"}},
		MaxRounds: 3,
	}
	run := stoppedRun(t, h, roles)
	run.Gate = &orchestrate.GateState{Stage: orchestrate.GateStageFix, Round: 3}
	run.Final = &orchestrate.FinalLineup{
		Worker:    roles.Worker,
		Reviewers: roles.Reviewers,
		MaxRounds: 3,
	}
	require.NoError(t, orchestrate.NewStore(h.dir).Save(run))

	var seen tui.PickOptions
	h.preview = func(_ context.Context, opts tui.PickOptions) (*tui.Selection, error) {
		seen = opts
		return &tui.Selection{Style: tui.StyleOrchestrated, Roles: roles, Plan: opts.Plan}, nil
	}

	err := h.run("implement", "rate-limit-api", "--run", run.ID)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "not a git repository")
	require.NotNil(t, seen.Resume)
	assert.Equal(t, tui.StageFinalGate, seen.Resume.Stage)
	assert.Equal(t, 3, seen.Resume.Round)
	require.NotNil(t, seen.Brief)
	assert.Equal(t, seen.Brief.Total, seen.Brief.Done)
	assert.Empty(t, seen.Brief.Next.Text)
	assert.NotEmpty(t, seen.Brief.Phases)
}

func TestImplementResumePreviewIntegration(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()
	roles := orchestrate.Roles{
		Worker:    orchestrate.Role{Harness: "claude", Tier: "mid"},
		Reviewers: []orchestrate.Role{{Harness: "claude", Tier: "top"}},
		MaxRounds: 3,
	}
	run := stoppedRun(t, h, roles)
	run.Group = &orchestrate.GroupState{Name: "api", Integrating: true, Round: 2}
	require.NoError(t, orchestrate.NewStore(h.dir).Save(run))

	var seen tui.PickOptions
	h.preview = func(_ context.Context, opts tui.PickOptions) (*tui.Selection, error) {
		seen = opts
		return &tui.Selection{Style: tui.StyleOrchestrated, Roles: roles, Plan: opts.Plan}, nil
	}

	err := h.run("implement", "rate-limit-api", "--run", run.ID)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "not a git repository")
	require.NotNil(t, seen.Resume)
	assert.Equal(t, tui.StageIntegration, seen.Resume.Stage)
	assert.Equal(t, 2, seen.Resume.Round)
}

func TestImplementPrintResumeStages(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()
	roles := orchestrate.Roles{
		Worker:    orchestrate.Role{Harness: "claude", Tier: "mid"},
		Reviewers: []orchestrate.Role{{Harness: "claude", Tier: "top"}},
		MaxRounds: 3,
	}
	store := orchestrate.NewStore(h.dir)

	gateRun := stoppedRun(t, h, roles)
	gateRun.Gate = &orchestrate.GateState{Stage: orchestrate.GateStageFix, Round: 3}
	require.NoError(t, store.Save(gateRun))

	out := h.mustRun("implement", "rate-limit-api", "--run", gateRun.ID, "--print")
	assert.Contains(t, out, "resume "+gateRun.ID+": careful")
	assert.Contains(t, out, "final gate (fix) round 3")

	groupRun, err := store.New("rate-limit-api", "careful", fixedNow.Add(time.Minute))
	require.NoError(t, err)
	groupRun.Status = orchestrate.Stopped
	groupRun.Worktree = h.path(".good-vibes", "worktrees", "rate-limit-api")
	groupRun.Roles = &roles
	groupRun.Group = &orchestrate.GroupState{Name: "api", Integrating: true, Round: 2}
	require.NoError(t, store.Save(groupRun))

	out = h.mustRun("implement", "rate-limit-api", "--run", groupRun.ID, "--print")
	assert.Contains(t, out, "resume "+groupRun.ID+": careful")
	assert.Contains(t, out, "integration (api) round 2")
}

func TestImplementResumeMaxRoundsValidationAndPrint(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()
	roles := orchestrate.Roles{
		Worker:    orchestrate.Role{Harness: "claude", Tier: "mid"},
		Reviewers: []orchestrate.Role{{Harness: "claude", Tier: "top"}},
		MaxRounds: 1,
	}
	run := stoppedRun(t, h, roles)
	run.Gate = &orchestrate.GateState{Stage: orchestrate.GateStageReview, Round: 1}
	run.Final = &orchestrate.FinalLineup{
		Worker:    roles.Worker,
		Reviewers: roles.Reviewers,
		MaxRounds: 1,
	}
	require.NoError(t, orchestrate.NewStore(h.dir).Save(run))

	err := h.run("implement", "rate-limit-api", "--run", run.ID, "--max-rounds", "0")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "--max-rounds must be at least 1")

	out := h.mustRun("implement", "rate-limit-api", "--run", run.ID, "--max-rounds", "4", "--print")
	assert.Contains(t, out, "final gate (review) round 1")
	assert.Contains(t, out, "max rounds 4")
}

func TestImplementResumeFinalGateWithMaxRoundsNoPick(t *testing.T) {
	t.Parallel()
	testkit.WholeRun(t)
	h := newHarness(t)
	h.mustRun("init")
	h.designedChange()
	require.NoError(t, fsx.WriteFile(
		h.path("good-vibes.toml"),
		[]byte("default_harness = \"claude\"\n\n"+
			"[implement]\nstyle = \"orchestrated\"\nmax_rounds = 1\nreview_cadence = \"change\"\n\n"+
			"[implement.final]\nreviewers = [\"claude:top\"]\n"+
			"\n[implement.verify]\nauto_fix = false\n"),
	))
	h.git("init", "-q", "-b", "main")
	h.git("add", "-A")
	h.git("commit", "-q", "-m", "base")

	// First run stops at the final gate because max_rounds = 1 and the
	// reviewer asks for changes.
	h.adapter = &fakeAdapter{
		onRun: func(req agent.Request) (agent.Result, error) {
			if req.Step.Kind == orchestrate.StepFinalReview {
				require.NoError(t, fsx.WriteFile(
					req.Step.Output,
					[]byte("---\nverdict: changes\n---\n\n## Bad\n\n- needs another round\n"),
				))
				return agent.Result{}, nil
			}
			// Tick the task on the first worker turn and write a handoff if
			// asked.
			if req.Step.Output != "" {
				require.NoError(t, fsx.WriteFile(req.Step.Output, []byte("done\n")))
			}
			require.NoError(t, fsx.WriteFile(
				filepath.Join(req.Dir, "changes/rate-limit-api/design.md"),
				[]byte(strings.ReplaceAll(implementDesign, "- [ ]", "- [x]")),
			))
			return agent.Result{}, nil
		},
	}
	err := h.run("implement", "rate-limit-api", "--no-pick")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "stopped")

	stopped, err := orchestrate.NewStore(h.dir).Latest("rate-limit-api")
	require.NoError(t, err)
	require.NotNil(t, stopped.Gate)
	assert.Contains(t, stopped.StopReason, "max rounds")

	// Resume via CLI with --max-rounds 4 --no-pick; reject once more, then
	// approve on round 2.
	finalReviewCalls := 0
	h.adapter = &fakeAdapter{
		onRun: func(req agent.Request) (agent.Result, error) {
			if req.Step.Kind == orchestrate.StepFinalReview {
				finalReviewCalls++
				if finalReviewCalls == 1 {
					require.NoError(t, fsx.WriteFile(
						req.Step.Output,
						[]byte("---\nverdict: changes\n---\n\n## Bad\n\n- one more fix\n"),
					))
					return agent.Result{}, nil
				}
				require.NoError(t, fsx.WriteFile(
					req.Step.Output,
					[]byte("---\nverdict: approve\n---\n"),
				))
				return agent.Result{}, nil
			}
			return agent.Result{}, nil
		},
	}
	h.mustRun("implement", "rate-limit-api", "--run", stopped.ID, "--max-rounds", "4", "--no-pick")

	resumed, err := orchestrate.NewStore(h.dir).Load(stopped.ID)
	require.NoError(t, err)
	assert.Equal(t, orchestrate.Done, resumed.Status)
	require.NotNil(t, resumed.Roles)
	assert.Equal(t, 4, resumed.Roles.MaxRounds)
	require.NotNil(t, resumed.Final)
	assert.Equal(t, 4, resumed.Final.MaxRounds)
}
