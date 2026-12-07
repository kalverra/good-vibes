package orchestrate

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
)

func TestChecksSectionListsConfiguredChecks(t *testing.T) {
	t.Parallel()
	section := checksSection(
		[]config.CheckConfig{
			{
				Name:  "lint",
				Run:   "golangci-lint run ./... --fix",
				Quick: "golangci-lint run ./internal/tui/... --fix",
				Fix:   true,
			},
			{Name: "test", Run: "go test ./...", Quick: "go test ./internal/tui/"},
			{Name: "docs", Run: "good-vibes docs lint"},
		},
	)
	assert.Contains(t, section, "## Checks")
	assert.Contains(t, section,
		"- lint: `golangci-lint run ./... --fix` "+
			"(quick: `golangci-lint run ./internal/tui/... --fix`) (fixing)")
	assert.Contains(t, section, "- test: `go test ./...` (quick: `go test ./internal/tui/`)")
	assert.Contains(t, section, "- docs: `good-vibes docs lint`\n")
	assert.Contains(t, section,
		"Fixing checks run first, one at a time in config order, and may rewrite files.")
	assert.Contains(t, section,
		"Run a full check through the binary, never as the raw command. "+
			"A pass is recorded, and the gate reuses it:")
	assert.Contains(t, section, "- `good-vibes verify lint` runs `golangci-lint run ./... --fix`\n")
	assert.Contains(t, section, "- `good-vibes verify test` runs `go test ./...`\n")
	assert.Contains(t, section, "- `good-vibes verify docs` runs `good-vibes docs lint`\n")
	assert.Less(t,
		strings.Index(section, "verify lint"),
		strings.Index(section, "verify test"), "checks keep config order")
	assert.Less(t,
		strings.Index(section, "verify test"),
		strings.Index(section, "verify docs"), "checks keep config order")
	assert.Contains(t, section,
		"Run a narrower command the same way: "+
			"`good-vibes verify --exec -- golangci-lint run ./internal/tui/... --fix`.")
	assert.NotContains(t, section, "Before you end your turn")
}

func TestChecksSectionNoChecks(t *testing.T) {
	t.Parallel()
	section := checksSection(nil)
	assert.Contains(t, section, "This project configures no checks. Run the tests for what you touch.")
	assert.NotContains(t, section, "The binary runs these after your turn")
}

func TestChecksSectionDoesNotNameCommandsOutsideConfig(t *testing.T) {
	t.Parallel()
	section := checksSection([]config.CheckConfig{{Name: "test", Run: "npm test"}})
	assert.Contains(t, section, "- test: `npm test`")
	assert.Contains(t, section, "- `good-vibes verify test` runs `npm test`\n")
	assert.NotContains(t, section, "good-vibes verify --exec", "no quick form to show")
	assert.NotContains(t, section, "go test")
	assert.NotContains(t, section, "golangci")
}

func TestChecksSectionPointsAtQuickFormThroughExec(t *testing.T) {
	t.Parallel()
	section := checksSection([]config.CheckConfig{
		{Name: "lint", Run: "golangci-lint run ./..."},
		{Name: "test", Run: "go test ./...", Quick: "go test ./internal/gate/"},
	})
	assert.Contains(t, section, "- `good-vibes verify lint` runs `golangci-lint run ./...`\n")
	assert.Contains(t, section, "- `good-vibes verify test` runs `go test ./...`\n")
	assert.Contains(t, section,
		"Run a narrower command the same way: `good-vibes verify --exec -- go test ./internal/gate/`.")
}

func TestChecksSectionOmitsExecWithoutQuickForm(t *testing.T) {
	t.Parallel()
	section := checksSection([]config.CheckConfig{{Name: "docs", Run: "good-vibes docs lint"}})
	assert.Contains(t, section, "- `good-vibes verify docs` runs `good-vibes docs lint`\n")
	assert.NotContains(t, section, "good-vibes verify --exec")
}

func TestVerifyHintsListsEveryCheckWithoutQuickForm(t *testing.T) {
	t.Parallel()
	section := checksSection([]config.CheckConfig{
		{Name: "test", Run: "go test -short ./..."},
		{Name: "lint", Run: "golangci-lint run ./..."},
	})
	assert.Contains(t, section, "- `good-vibes verify test` runs `go test -short ./...`\n")
	assert.Contains(t, section, "- `good-vibes verify lint` runs `golangci-lint run ./...`\n")
	assert.NotContains(t, section, "good-vibes verify --exec", "no quick form to show")
}

func TestVerifyHintsCapsAtEightChecks(t *testing.T) {
	t.Parallel()
	var checks []config.CheckConfig
	for i := 1; i <= 10; i++ {
		checks = append(checks, config.CheckConfig{
			Name: fmt.Sprintf("check-%d", i),
			Run:  fmt.Sprintf("run-%d", i),
		})
	}
	section := checksSection(checks)
	assert.Contains(t, section, "- `good-vibes verify check-8` runs `run-8`\n")
	assert.NotContains(t, section, "verify check-9", "the list caps at eight")
	assert.NotContains(t, section, "verify check-10", "the list caps at eight")
}

func TestVerifyHintsSkipsCheckWithoutRun(t *testing.T) {
	t.Parallel()
	section := checksSection([]config.CheckConfig{
		{Name: "alpha", Run: "alpha run"},
		{Name: "empty"},
		{Name: "beta", Run: "beta run"},
	})
	assert.Contains(t, section, "- `good-vibes verify alpha` runs `alpha run`\n")
	assert.Contains(t, section, "- `good-vibes verify beta` runs `beta run`\n")
	assert.NotContains(t, section, "good-vibes verify empty")

	none := checksSection([]config.CheckConfig{{Name: "empty"}})
	assert.Contains(t, none, "- empty: ``")
	assert.NotContains(t, none, "good-vibes verify")
	assert.NotContains(t, none, "Run a full check through the binary")
}

func TestFinalChecksSectionKeepsOneExample(t *testing.T) {
	t.Parallel()
	section := finalChecksSection([]config.CheckConfig{
		{Name: "first", Run: "first run"},
		{Name: "second", Run: "second run", Quick: "second quick"},
		{Name: "third", Run: "third run"},
	})
	assert.Contains(t, section,
		"Run a check through the binary: `good-vibes verify --exec -- second quick`.")
	assert.NotContains(t, section, "good-vibes verify --exec -- third run")
	assert.NotContains(t, section, "good-vibes verify first")
}

func TestFinalChecksSectionPointsAtExec(t *testing.T) {
	t.Parallel()
	section := finalChecksSection(
		[]config.CheckConfig{{
			Name:  "race",
			Run:   "go test -race ./...",
			Quick: "go test -race ./internal/gate/",
			Fix:   true,
		}},
	)
	assert.Contains(t, section,
		"- race: `go test -race ./...` (quick: `go test -race ./internal/gate/`) (fixing)")
	assert.Contains(t, section,
		"Fixing checks run first, one at a time in config order, and may rewrite files.")
	assert.Contains(t, section,
		"Run a check through the binary: "+
			"`good-vibes verify --exec -- go test -race ./internal/gate/`.")
	assert.Contains(t, section,
		"The final gate runs each check fresh once, then trusts the cache this environment holds, "+
			"so a narrow run warms the same cache.")
	assert.NotContains(t, section, "good-vibes verify race")
	assert.NotContains(t, section, "Before you end your turn",
		"the re-run rule belongs in the feedback section")
}

func TestFinalChecksSectionUsesRunWithoutQuickForm(t *testing.T) {
	t.Parallel()
	section := finalChecksSection([]config.CheckConfig{{Name: "race", Run: "go test -race ./..."}})
	assert.Contains(t, section,
		"Run a check through the binary: `good-vibes verify --exec -- go test -race ./...`.")
}

func TestWorkerFeedbackOpensWithReRunRule(t *testing.T) {
	t.Parallel()
	prompt := renderWorker(workerPrompt{
		Slug:       "rate-limit-api",
		Todo:       []change.Phase{phaseOne()},
		Task:       taskOne(),
		Global:     1,
		Feedback:   "the last attempt failed",
		DesignPath: "changes/rate-limit-api/design.md",
		GateFailed: true,
	})
	_, feedback, ok := strings.Cut(prompt, "\n## Feedback from the last attempt\n\n")
	require.True(t, ok, prompt)
	assert.True(t, strings.HasPrefix(feedback,
		"Before you end your turn, re-run each failing check "+
			"with `good-vibes verify <name>` until it passes."), feedback)
	assert.Contains(t, feedback, "the last attempt failed")
}

func TestPhaseFixFeedbackOpensWithReRunRule(t *testing.T) {
	t.Parallel()
	prompt := renderPhaseFix(phaseFixPrompt{
		Slug:       "rate-limit-api",
		Phase:      phaseOne(),
		Feedback:   "handle the empty key",
		DesignPath: "changes/rate-limit-api/design.md",
		GateFailed: true,
	})
	_, feedback, ok := strings.Cut(prompt, "\n## Reviewer feedback\n\n")
	require.True(t, ok, prompt)
	assert.True(t, strings.HasPrefix(feedback,
		"Before you end your turn, re-run each failing check "+
			"with `good-vibes verify <name>` until it passes."), feedback)
	assert.Contains(t, feedback, "handle the empty key")
}

func TestReviewOnlyFeedbackOmitsReRunRule(t *testing.T) {
	t.Parallel()
	worker := renderWorker(workerPrompt{
		Slug:       "rate-limit-api",
		Todo:       []change.Phase{phaseOne()},
		Task:       taskOne(),
		Global:     1,
		Feedback:   "carry the earlier decisions",
		DesignPath: "changes/rate-limit-api/design.md",
	})
	assert.Contains(t, worker, "## Feedback from the last attempt")
	assert.NotContains(t, worker, "Before you end your turn",
		"a review-only finding has no failing check to re-run")

	fix := renderPhaseFix(phaseFixPrompt{
		Slug:       "rate-limit-api",
		Phase:      phaseOne(),
		Feedback:   "handle the empty key",
		DesignPath: "changes/rate-limit-api/design.md",
	})
	assert.Contains(t, fix, "## Reviewer feedback")
	assert.NotContains(t, fix, "Before you end your turn",
		"a review-only finding has no failing check to re-run")
}

func TestFinalWorkerFeedbackOpensWithReRunRule(t *testing.T) {
	t.Parallel()
	tmpl, _, err := loadPromptTemplate(finalWorkerTemplate, "", t.TempDir())
	require.NoError(t, err)
	failed, err := renderPrompt(tmpl, finalWorkerPrompt{
		Slug:       "rate-limit-api",
		Verify:     "test failed",
		DesignPath: "changes/rate-limit-api/design.md",
		Checks:     finalChecksSection(nil),
	})
	require.NoError(t, err)
	assert.Contains(t, failed,
		"Before you end your turn, re-run each failing check "+
			"with `good-vibes verify --exec -- <command>` until it")
	assert.Contains(t, failed, "passes.")

	passed, err := renderPrompt(tmpl, finalWorkerPrompt{
		Slug:       "rate-limit-api",
		DesignPath: "changes/rate-limit-api/design.md",
		Checks:     finalChecksSection(nil),
	})
	require.NoError(t, err)
	assert.NotContains(t, passed, "Before you end your turn")
}

func TestChecksSectionMarksFixingChecksOnly(t *testing.T) {
	t.Parallel()
	section := checksSection([]config.CheckConfig{
		{Name: "fmt", Run: "gofmt -w .", Fix: true},
		{Name: "test", Run: "go test ./..."},
	})
	assert.Contains(t, section, "- fmt: `gofmt -w .` (fixing)")
	assert.NotContains(t, section, "- test: `go test ./...` (fixing)")
	assert.Contains(t, section, "Fixing checks run first, one at a time in config order")

	plain := checksSection([]config.CheckConfig{{Name: "test", Run: "go test ./..."}})
	assert.NotContains(t, plain, "(fixing)")
	assert.NotContains(t, plain, "Fixing checks run first")
}

func TestRenderGateFixIsShort(t *testing.T) {
	t.Parallel()
	prompt := renderGateFix(gateFixPrompt{
		Global:   3,
		Task:     taskOne(),
		Feedback: "# Feedback for task 3\n\n## Verify failed\n\n### test failed: `go test ./...`\n",
		Checks: checksSection([]config.CheckConfig{
			{Name: "test", Run: "go test ./...", Quick: "go test ./internal/tui/"},
		}),
		DesignPath: "changes/rate-limit-api/design.md",
	})
	assert.Contains(t, prompt, "# Fix task 3: First task")
	assert.Contains(t, prompt, "- test: `go test ./...` (quick: `go test ./internal/tui/`)")
	assert.Contains(t, prompt, "- `good-vibes verify test` runs `go test ./...`\n")
	assert.Contains(t, prompt, "Before you end your turn, re-run each failing check")
	assert.Contains(t, prompt, "with `good-vibes verify <name>` until it passes.")
	assert.Contains(t, prompt, "## Feedback from the last attempt")
	assert.Contains(t, prompt, "changes/rate-limit-api/design.md")
	assert.NotContains(t, prompt, "## Phase")
	assert.NotContains(t, prompt, "## Proposal")
	assert.NotContains(t, prompt, "## Design")
	assert.NotContains(t, prompt, "## Latest handoff")
}

func TestGateFixPromptEligibleOnlyForLiveSessionAfterGateFailure(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		session string
		verify  string
		want    bool
	}{
		{name: "fresh session", verify: "failed: test", want: false},
		{name: "live session, gate passed", session: "worker-session", verify: "passed", want: false},
		{name: "live session, gate failed", session: "worker-session", verify: "failed: test", want: true},
		{name: "live session, no verify yet", session: "worker-session", verify: "", want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			l := &lane{}
			run := &Run{}
			run.Cursor = Cursor{
				Sessions: map[string]string{"worker": tt.session},
				Verify:   tt.verify,
			}
			r := &runner{run: run}
			l.r = r
			l.store = &runProgress{r: r}
			assert.Equal(t, tt.want, l.gateFixEligible())
		})
	}
}

func TestReviewerPromptCarriesVerifySummary(t *testing.T) {
	t.Parallel()
	tmpl, _, err := loadPromptTemplate(reviewerTemplate, "", t.TempDir())
	require.NoError(t, err)
	summary := "verify passed: lint 4.2s, test 11.8s; skipped: docs (no matching files)"
	reviewer, err := renderPrompt(tmpl, reviewerPrompt{
		Slug:        "rate-limit-api",
		Reviewer:    "claude:top",
		Number:      1,
		Task:        "First task",
		Diff:        testDiffView(),
		Verify:      summary,
		Scope:       reviewScopeTask,
		VerdictPath: "/tmp/review.md",
	})
	require.NoError(t, err)
	assert.Contains(t, reviewer, "## Verify\n\n"+summary)
	assert.NotContains(t, reviewer, "# Verify gate", "the raw log is gone")
}

func TestFinalReviewerPromptCarriesVerifySummary(t *testing.T) {
	t.Parallel()
	tmpl, _, err := loadPromptTemplate(finalReviewerTemplate, "", t.TempDir())
	require.NoError(t, err)
	summary := "verify passed: race 22.1s"
	reviewer, err := renderPrompt(tmpl, finalReviewerPrompt{
		Slug:        "rate-limit-api",
		Reviewer:    "claude:top",
		Number:      1,
		Verify:      summary,
		VerdictPath: "/tmp/final-review.md",
	})
	require.NoError(t, err)
	assert.Contains(t, reviewer, "## Final verify\n\n"+summary)
	assert.NotContains(t, reviewer, "# Verify gate")
	assert.Contains(t, reviewer, "Do not re-run test suites, linters, or\ncheck commands",
		"the final reviewer is told the verify already ran")

	skipped, err := renderPrompt(tmpl, finalReviewerPrompt{
		Slug:          "rate-limit-api",
		Reviewer:      "claude:top",
		Number:        1,
		VerifySkipped: true,
		VerdictPath:   "/tmp/final-review.md",
	})
	require.NoError(t, err)
	assert.Contains(t, skipped, "No final verify commands are configured for this project.")
}

func TestRenderNotePrompts(t *testing.T) {
	t.Parallel()
	note := renderNoteFix(noteFixPrompt{
		Global:   3,
		Task:     taskOne(),
		NotePath: "changes/rate-limit-api/handoffs/notes/task-3.md",
	})
	assert.Contains(t, note, "# Write the task note for task 3: First task")
	assert.Contains(t, note, "changes/rate-limit-api/handoffs/notes/task-3.md")
	assert.Contains(t, note, "- Done: what landed")
	assert.Contains(t, note, "- Next-phase notes")
	assert.Contains(t, note, "Do not change the code")

	worker := renderWorker(workerPrompt{
		Slug:       "rate-limit-api",
		Todo:       []change.Phase{phaseOne()},
		Task:       taskOne(),
		Global:     1,
		NotePath:   "changes/rate-limit-api/handoffs/notes/task-1.md",
		DesignPath: "changes/rate-limit-api/design.md",
	})
	assert.NotContains(t, worker, "Do not write the phase handoff")
	assert.Contains(t, worker, "## Task notes")
	assert.Contains(t, worker, "- Commit:")
	assert.Contains(t, worker, "Stop and say so only when a task is wrong or the design cannot work")
	assert.Contains(t, worker, "correct it as the Task notes section says")
	assert.Contains(t, worker, "## Current task")
	assert.Contains(t, worker, "changes/rate-limit-api/handoffs/notes/task-1.md")

	phaseFix := renderPhaseFix(phaseFixPrompt{
		Slug:       "rate-limit-api",
		Phase:      phaseOne(),
		NotePath:   "changes/rate-limit-api/handoffs/notes/phase-1-fix.md",
		DesignPath: "changes/rate-limit-api/design.md",
	})
	assert.NotContains(t, phaseFix, "Do not write the phase handoff")
	assert.Contains(t, phaseFix, "## Phase fix note")
	assert.Contains(t, phaseFix, "- Commit:")
	assert.Contains(t, phaseFix, "phase-1-fix.md")
	assert.Contains(t, phaseFix, "Describe the final state of the phase")
	assert.Contains(t, phaseFix, "## Current fix")
}

func TestChecksSectionIsUsedByEveryWorkerPrompt(t *testing.T) {
	t.Parallel()
	checks := checksSection([]config.CheckConfig{
		{Name: "npm", Run: "npm test", Quick: "npm test -- --watch=false"},
	})

	worker := renderWorker(workerPrompt{
		Slug:       "rate-limit-api",
		Todo:       []change.Phase{phaseOne()},
		Task:       taskOne(),
		Global:     1,
		Checks:     checks,
		DesignPath: "changes/rate-limit-api/design.md",
	})
	phaseFix := renderPhaseFix(phaseFixPrompt{
		Slug:       "rate-limit-api",
		Phase:      phaseOne(),
		Checks:     checks,
		DesignPath: "changes/rate-limit-api/design.md",
	})
	for name, prompt := range map[string]string{
		"worker":    worker,
		"phase fix": phaseFix,
	} {
		assert.Contains(t, prompt, "- npm: `npm test` (quick: `npm test -- --watch=false`)", name)
		assert.Contains(t, prompt, "- `good-vibes verify npm` runs `npm test`\n", name)
		assert.Contains(t, prompt,
			"Run a narrower command the same way: `good-vibes verify --exec -- npm test -- --watch=false`.", name)
		assert.NotContains(t, prompt, "go test", name)
	}
}

func TestWriteHandRunsNamesCostAndBinaryForm(t *testing.T) {
	t.Parallel()
	runs := []HandRun{
		{
			Command:    "go test -race ./internal/orchestrate/ -count=1",
			Check:      "race",
			Final:      true,
			Count:      2,
			DurationMS: 17 * 60 * 1000,
			Extra:      []string{"-count=1"},
		},
		{
			Command:    "go test -short ./...",
			Check:      "test",
			Count:      1,
			DurationMS: 5000,
		},
		{
			Command:    "go test -race ./...",
			Check:      "race",
			Final:      true,
			Count:      1,
			DurationMS: 95000,
			Exact:      true,
		},
	}
	var b strings.Builder
	writeHandRuns(&b, runs)
	section := b.String()

	assert.Contains(t, section, "## Checks you ran by hand")
	assert.Contains(t, section,
		"- `go test -race ./internal/orchestrate/ -count=1` ran 2 times, 17m0s.")
	assert.Contains(t, section,
		"Run a narrow form with `good-vibes verify --exec -- go test -race ./internal/orchestrate/`")
	assert.Contains(t, section, "Leave out `-count=1`: the run environment keeps the cache honest.")
	assert.Contains(t, section, "- `go test -short ./...` ran 1 time, 5s.")
	assert.Contains(t, section, "A pass it records is reused by the gate.")
	assert.Contains(t, section,
		"- `go test -race ./...` ran 1 time, 1m35s. It does the job of `race`, "+
			"which the final gate runs on the whole change. Run a package-scoped form through "+
			"`good-vibes verify --exec` so it shares the gate's environment and cache.")
	assert.NotContains(t, section, "good-vibes verify --exec -- go test -race ./...",
		"an exact full run is not echoed as its own narrow form")
}

func TestWriteHandRunsEmpty(t *testing.T) {
	t.Parallel()
	var b strings.Builder
	writeHandRuns(&b, nil)
	assert.Empty(t, b.String())
}

func TestRenderWorkerCarriesHandRunsOnce(t *testing.T) {
	t.Parallel()
	prompt := renderWorker(workerPrompt{
		Slug:     "rate-limit-api",
		HandRuns: []HandRun{{Command: "go test -short ./...", Check: "test", Count: 1, DurationMS: 5000}},
	})
	assert.Equal(t, 1, strings.Count(prompt, "## Checks you ran by hand"))
}

func TestRenderGateFixCarriesHandRuns(t *testing.T) {
	t.Parallel()
	prompt := renderGateFix(gateFixPrompt{
		Global:   1,
		Task:     change.Task{Text: "Add the thing"},
		HandRuns: []HandRun{{Command: "go test -short ./...", Check: "test", Count: 1, DurationMS: 5000}},
	})
	assert.Equal(t, 1, strings.Count(prompt, "## Checks you ran by hand"))
}

func TestRenderWorkerPutsHandRunsAfterTheWorkingSet(t *testing.T) {
	t.Parallel()
	prompt := renderWorker(workerPrompt{
		Slug:       "rate-limit-api",
		WorkingSet: "## Working set\n\n- internal/gate/gate.go\n",
		Feedback:   "the gate failed",
		HandRuns:   []HandRun{{Command: "go test -short ./...", Check: "test", Count: 1, DurationMS: 5000}},
	})
	workingSet := strings.Index(prompt, "## Working set")
	handRuns := strings.Index(prompt, "## Checks you ran by hand")
	feedback := strings.Index(prompt, "Feedback from the last attempt")
	require.NotEqual(t, -1, workingSet)
	require.NotEqual(t, -1, handRuns)
	require.NotEqual(t, -1, feedback)
	assert.Less(t, workingSet, handRuns, "the nudge follows the working set")
	assert.Less(t, handRuns, feedback, "the nudge stays beside the feedback")
}

func TestRenderPhaseFixCarriesHandRuns(t *testing.T) {
	t.Parallel()
	prompt := renderPhaseFix(phaseFixPrompt{
		Slug:     "rate-limit-api",
		Phase:    change.Phase{Number: 1, Name: "Phase 1: Storage"},
		HandRuns: []HandRun{{Command: "go test -short ./...", Check: "test", Count: 1, DurationMS: 5000}},
	})
	assert.Equal(t, 1, strings.Count(prompt, "## Checks you ran by hand"))
	assert.Contains(t, prompt, "A pass it records is reused by the gate.")
}
