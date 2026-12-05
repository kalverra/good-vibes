package orchestrate_test

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/harness"
	"github.com/kalverra/good-vibes/internal/orchestrate"
)

// probeHost stands in for a hosted runner's agents. A session token stays
// resumable while its agent is live, so the orchestrate lane sees the same
// signal roleAdapter.Resumes gives.
type probeHost struct {
	mu        sync.Mutex
	live      map[string]string
	roleToken map[string]string
	starts    map[string]int
	next      int
}

func newProbeHost() *probeHost {
	return &probeHost{
		live:      map[string]string{},
		roleToken: map[string]string{},
		starts:    map[string]int{},
	}
}

func (h *probeHost) Resumes(session string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	_, ok := h.live[session]
	return ok
}

// session returns the role's live token, or starts a new agent for it.
func (h *probeHost) session(role, requested string) string {
	h.mu.Lock()
	defer h.mu.Unlock()
	if requested != "" && h.live[requested] == role {
		return requested
	}
	if token := h.roleToken[role]; token != "" && h.live[token] == role {
		return token
	}
	h.next++
	token := fmt.Sprintf("%s-%d", role, h.next)
	h.live[token] = role
	h.roleToken[role] = token
	h.starts[role]++
	return token
}

// drop ends a role's agent, as a crashed pane would.
func (h *probeHost) drop(role string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if token := h.roleToken[role]; token != "" {
		delete(h.live, token)
		delete(h.roleToken, role)
	}
}

func (h *probeHost) startCount(role string) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.starts[role]
}

// probeHarness is a fake hosted adapter: every role gets its own adapter
// instance, and a saved token resumes only while the shared host still has the
// agent.
type probeHarness struct {
	*fakeHarness
	host *probeHost
}

func (p *probeHarness) Run(ctx context.Context, req harness.Request) (harness.Result, error) {
	token := p.host.session(req.Role, req.Session)
	result, err := p.fakeHarness.Run(ctx, req)
	result.Session = token
	return result, err
}

func (p *probeHarness) Resumes(session string) bool {
	return p.host.Resumes(session)
}

// startProbeRun is startRun with one probeHarness per resolved role.
func startProbeRun(
	t *testing.T,
	dir string,
	cfg config.Config,
	fake *fakeHarness,
	host *probeHost,
	resume bool,
) (*orchestrate.Run, string, error) {
	t.Helper()
	out := &syncBuffer{}
	var plan *orchestrate.ResumePlan
	if resume {
		plan = loadResumePlan(t, dir, cfg, "")
	}
	run, err := orchestrate.Start(context.Background(), orchestrate.Options{
		ProjectDir: dir,
		Config:     cfg,
		Slug:       runSlug,
		Mode:       "careful",
		Plan:       plan,
		Harness: func(string, harness.Options) (harness.Adapter, error) {
			return &probeHarness{fakeHarness: fake, host: host}, nil
		},
		Now:    func() time.Time { return fixedNow },
		Stdout: out,
		Stderr: out,
	})
	return run, out.String(), err
}

// writeProbeDocsVerdict approves the one impact doc the run touches.
func writeProbeDocsVerdict(path string) error {
	return fsx.WriteFile(path, []byte(`---
verdict: approve
reviewer: docs:fake
---
## Intent

Reviewing the docs.

## Good

- Keeps the seam.

## Docs checked

- docs/concepts/work.md — still true: the worker still writes work.txt.
`))
}

// probeFinalReview writes a changing verdict for rounds 1 and 2 and approves
// round 3. The docs pass always approves.
func probeFinalReview(dropRole func(round int)) func(*fakeHarness, string) error {
	return func(_ *fakeHarness, path string) error {
		switch {
		case strings.Contains(path, "final-docs-r"):
			return writeProbeDocsVerdict(path)
		case strings.Contains(path, "final-review-r"):
			round := finalReviewRound(path)
			if round < 3 {
				err := writeVerdict(path, "changes",
					"- [Correctness] work.txt:1 — the fix is incomplete. Fix: write it again.")
				if round == 1 && dropRole != nil {
					dropRole(round)
				}
				return err
			}
			return writeVerdict(path, "approve", "")
		}
		return nil
	}
}

// finalReviewRound reads the round number from a final review or docs path.
func finalReviewRound(path string) int {
	for _, marker := range []string{"final-review-r", "final-docs-r"} {
		if _, rest, ok := strings.Cut(path, marker); ok {
			round := 0
			for _, r := range rest {
				if r < '0' || r > '9' {
					break
				}
				round = round*10 + int(r-'0')
			}
			return round
		}
	}
	return 0
}

// finalPrompt returns the saved prompt for one final gate output file.
func finalPrompt(f *fakeHarness, suffix string) harness.Request {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, req := range f.reviewerRequests {
		if strings.HasSuffix(req.Step.Output, suffix) {
			return req
		}
	}
	return harness.Request{}
}

// TestRunFinalGateKeepsReviewerAndDocsAgents runs a three-round final gate with
// the docs pass on. Reviewer 1 and the docs pass each keep one agent, and only
// the first round sends the full reviewer prompt.
func TestRunFinalGateKeepsReviewerAndDocsAgents(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	commitWorkDoc(t, dir)
	require.NoError(t, fsx.WriteFile(
		filepath.Join(dir, "standards.md"),
		[]byte("# Universal rules\n\nName the rule in every finding.\n"),
	))
	cfg.Implement.ReviewContext = []string{"standards.md"}
	cfg.Implement.Final.Reviewers = []string{"fake"}
	cfg.Implement.Final.DocsPass = true
	cfg.Implement.Final.MaxRounds = 3

	fake := &fakeHarness{onReviewer: probeFinalReview(nil)}
	host := newProbeHost()

	run, output, err := startProbeRun(t, dir, cfg, fake, host, false)
	require.NoError(t, err, output)
	require.Equal(t, orchestrate.Done, run.Status)
	assert.Equal(t, 2, run.Gate.Round, "round 3 approved after two fix rounds")

	assert.Equal(t, 1, host.startCount("reviewer-1"), "reviewer 1 keeps one agent")
	assert.Equal(t, 1, host.startCount("docs"), "the docs pass keeps its own agent")

	first := finalPrompt(fake, "final-review-r1-1.md")
	second := finalPrompt(fake, "final-review-r2-1.md")
	third := finalPrompt(fake, "final-review-r3-1.md")
	require.NotEmpty(t, first.Prompt)
	require.NotEmpty(t, second.Prompt)
	require.NotEmpty(t, third.Prompt)
	assert.Contains(t, first.Prompt, "## Design", "round 1 sends the full reviewer prompt")
	assert.Contains(t, first.System, "Name the rule in every finding.")
	assert.NotEmpty(t, first.System)
	assert.Equal(t, first.System, second.System, "the system text is byte-identical in round 2")
	assert.Equal(t, first.System, third.System, "the system text is byte-identical in round 3")
	assert.NotContains(t, second.Prompt, "## Design", "round 2 sends the slim prompt")
	assert.NotContains(t, second.Prompt, "Name the rule in every finding.")
	assert.NotContains(t, third.Prompt, "## Design", "round 3 sends the slim prompt")
	assert.NotEmpty(t, second.Session)
	assert.Equal(t, second.Session, third.Session, "reviewer 1 resumes the same session")

	docsFirst := finalPrompt(fake, "final-docs-r1.md")
	docsSecond := finalPrompt(fake, "final-docs-r2.md")
	docsThird := finalPrompt(fake, "final-docs-r3.md")
	require.NotEmpty(t, docsFirst.Prompt)
	require.NotEmpty(t, docsSecond.Prompt)
	require.NotEmpty(t, docsThird.Prompt)
	assert.Empty(t, docsFirst.Session, "the first docs pass starts fresh")
	assert.NotEmpty(t, docsSecond.Session)
	assert.Equal(t, docsSecond.Session, docsThird.Session, "the docs pass resumes its own session")
	assert.NotEqual(t, second.Session, docsSecond.Session, "the docs pass does not share reviewer 1's agent")
	assert.Contains(t, docsFirst.System, "You are the docs pass")
	assert.Equal(t, docsFirst.System, docsSecond.System, "the docs system text is byte-identical in round 2")
	assert.Equal(t, docsFirst.System, docsThird.System, "the docs system text is byte-identical in round 3")
}

// TestRunFinalGateLostReviewerGetsFullPrompt drops reviewer 1's agent after
// round 1. Round 2 starts a new agent with the full prompt and saves its token,
// while the docs pass keeps the one it had.
func TestRunFinalGateLostReviewerGetsFullPrompt(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	commitWorkDoc(t, dir)
	require.NoError(t, fsx.WriteFile(
		filepath.Join(dir, "standards.md"),
		[]byte("# Universal rules\n\nName the rule in every finding.\n"),
	))
	cfg.Implement.ReviewContext = []string{"standards.md"}
	cfg.Implement.Final.Reviewers = []string{"fake"}
	cfg.Implement.Final.DocsPass = true
	cfg.Implement.Final.MaxRounds = 3

	host := newProbeHost()
	fake := &fakeHarness{onReviewer: probeFinalReview(func(int) {
		host.drop("reviewer-1")
	})}

	run, output, err := startProbeRun(t, dir, cfg, fake, host, false)
	require.NoError(t, err, output)
	require.Equal(t, orchestrate.Done, run.Status)

	assert.Equal(t, 2, host.startCount("reviewer-1"), "the lost reviewer starts again")
	assert.Equal(t, 1, host.startCount("docs"), "the docs pass never restarts")

	second := finalPrompt(fake, "final-review-r2-1.md")
	require.NotEmpty(t, second.Prompt)
	assert.Empty(t, second.Session, "a lost agent gets no session")
	assert.Contains(t, second.Prompt, "## Design", "a lost agent gets the full prompt")
	assert.Contains(t, second.Prompt, "## Proposal")
	assert.Contains(t, second.System, "Name the rule in every finding.", "a lost agent gets the standards again")
	assert.Equal(t, finalPrompt(fake, "final-review-r1-1.md").System, second.System,
		"the new agent reads the same system text")
	assert.NotEmpty(t, run.Sessions["reviewer-1-final"], "the new agent's token is saved")

	docsSecond := finalPrompt(fake, "final-docs-r2.md")
	require.NotEmpty(t, docsSecond.Prompt)
	assert.NotEmpty(t, docsSecond.Session, "the docs pass keeps resuming")
	assert.Equal(t, 1, host.startCount("docs"))
}
