package orchestrate

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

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
		false,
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
		"Run a check through the binary: `good-vibes verify lint`. "+
			"A pass is recorded, and the gate reuses it if nothing changes.")
	assert.Contains(t, section,
		"Run a narrower command the same way: "+
			"`good-vibes verify --exec -- golangci-lint run ./internal/tui/... --fix`.")
	assert.NotContains(t, section, "Before you end your turn")
}

func TestChecksSectionNoChecks(t *testing.T) {
	t.Parallel()
	section := checksSection(nil, false)
	assert.Contains(t, section, "This project configures no checks. Run the tests for what you touch.")
	assert.NotContains(t, section, "The binary runs these after your turn")
}

func TestChecksSectionDoesNotNameCommandsOutsideConfig(t *testing.T) {
	t.Parallel()
	section := checksSection([]config.CheckConfig{{Name: "test", Run: "npm test"}}, false)
	assert.Contains(t, section, "- test: `npm test`")
	assert.Contains(t, section, "Run a check through the binary: `good-vibes verify test`.")
	assert.NotContains(t, section, "good-vibes verify --exec", "no quick form to show")
	assert.NotContains(t, section, "go test")
	assert.NotContains(t, section, "golangci")
}

func TestChecksSectionPointsAtQuickFormThroughExec(t *testing.T) {
	t.Parallel()
	section := checksSection([]config.CheckConfig{
		{Name: "lint", Run: "golangci-lint run ./..."},
		{Name: "test", Run: "go test ./...", Quick: "go test ./internal/gate/"},
	}, false)
	assert.Contains(t, section, "Run a check through the binary: `good-vibes verify test`.")
	assert.Contains(t, section,
		"Run a narrower command the same way: `good-vibes verify --exec -- go test ./internal/gate/`.")
}

func TestChecksSectionOmitsExecWithoutQuickForm(t *testing.T) {
	t.Parallel()
	section := checksSection([]config.CheckConfig{{Name: "docs", Run: "good-vibes docs lint"}}, false)
	assert.Contains(t, section, "Run a check through the binary: `good-vibes verify docs`.")
	assert.NotContains(t, section, "good-vibes verify --exec")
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
		true,
	)
	assert.Contains(t, section,
		"- race: `go test -race ./...` (quick: `go test -race ./internal/gate/`) (fixing)")
	assert.Contains(t, section,
		"Fixing checks run first, one at a time in config order, and may rewrite files.")
	assert.Contains(t, section,
		"Run a check through the binary: "+
			"`good-vibes verify --exec -- go test -race ./internal/gate/`.")
	assert.Contains(t, section,
		"The final gate always runs fresh, so this shares the environment without recording a pass.")
	assert.NotContains(t, section, "good-vibes verify race")
	assert.Contains(t, section,
		"Before you end your turn, re-run each failing check "+
			"with `good-vibes verify --exec -- <command>` until it passes.")
}

func TestFinalChecksSectionUsesRunWithoutQuickForm(t *testing.T) {
	t.Parallel()
	section := finalChecksSection([]config.CheckConfig{{Name: "race", Run: "go test -race ./..."}}, false)
	assert.Contains(t, section,
		"Run a check through the binary: `good-vibes verify --exec -- go test -race ./...`.")
}

func TestChecksSectionReRunRuleOnlyAfterGateFailure(t *testing.T) {
	t.Parallel()
	checks := []config.CheckConfig{{Name: "test", Run: "go test ./..."}}
	passed := checksSection(checks, false)
	failed := checksSection(checks, true)
	assert.NotContains(t, passed, "Before you end your turn")
	assert.Contains(t, failed, "Before you end your turn, re-run each failing check")
	assert.Contains(t, failed, "with `good-vibes verify <name>` until it passes.")
}

func TestChecksSectionMarksFixingChecksOnly(t *testing.T) {
	t.Parallel()
	section := checksSection([]config.CheckConfig{
		{Name: "fmt", Run: "gofmt -w .", Fix: true},
		{Name: "test", Run: "go test ./..."},
	}, false)
	assert.Contains(t, section, "- fmt: `gofmt -w .` (fixing)")
	assert.NotContains(t, section, "- test: `go test ./...` (fixing)")
	assert.Contains(t, section, "Fixing checks run first, one at a time in config order")

	plain := checksSection([]config.CheckConfig{{Name: "test", Run: "go test ./..."}}, false)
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
		}, true),
		DesignPath: "changes/rate-limit-api/design.md",
	})
	assert.Contains(t, prompt, "# Fix task 3: First task")
	assert.Contains(t, prompt, "- test: `go test ./...` (quick: `go test ./internal/tui/`)")
	assert.Contains(t, prompt, "Run a check through the binary: `good-vibes verify test`.")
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
		Phase:      phaseOne(),
		Task:       taskOne(),
		TaskIndex:  1,
		Global:     1,
		NotePath:   "changes/rate-limit-api/handoffs/notes/task-1.md",
		DesignPath: "changes/rate-limit-api/design.md",
	})
	assert.NotContains(t, worker, "Do not write the phase handoff")
	assert.Contains(t, worker, "## Task notes")
	assert.Contains(t, worker, "- Commit:")
	assert.Contains(t, worker, "Stop and say so only when a task is wrong or the design cannot work")
	assert.Contains(t, worker, "correct it as the Task notes section says")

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
	assert.Contains(t, phaseFix, "Describe the final state of phase 1")
}

func TestChecksSectionIsUsedByEveryWorkerPrompt(t *testing.T) {
	t.Parallel()
	checks := checksSection([]config.CheckConfig{
		{Name: "npm", Run: "npm test", Quick: "npm test -- --watch=false"},
	}, false)

	worker := renderWorker(workerPrompt{
		Slug:       "rate-limit-api",
		Phase:      phaseOne(),
		Task:       taskOne(),
		TaskIndex:  1,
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
		assert.Contains(t, prompt, "Run a check through the binary: `good-vibes verify npm`.", name)
		assert.Contains(t, prompt,
			"Run a narrower command the same way: `good-vibes verify --exec -- npm test -- --watch=false`.", name)
		assert.NotContains(t, prompt, "go test", name)
	}
}
