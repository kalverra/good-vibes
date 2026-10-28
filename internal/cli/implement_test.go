package cli_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/fsx"
	agent "github.com/kalverra/good-vibes/internal/harness"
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

// fakeAdapter records the request and returns a fixed result.
type fakeAdapter struct {
	req    agent.Request
	result agent.Result
	err    error
}

func (f *fakeAdapter) Name() string { return "fake" }

func (f *fakeAdapter) Run(_ context.Context, req agent.Request) (agent.Result, error) {
	f.req = req
	return f.result, f.err
}

// designedChange creates a change whose design is confirmed.
func (h *harness) designedChange() {
	h.t.Helper()
	h.mustRun("propose", "rate-limit-api")
	h.mustRun("design", "rate-limit-api")
	require.NoError(h.t, fsx.WriteFile(h.path("changes/rate-limit-api/design.md"), []byte(implementDesign)))
	h.mustRun("design", "rate-limit-api")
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

func TestImplementRequiresDesign(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("init")
	h.mustRun("propose", "rate-limit-api")

	err := h.run("implement", "rate-limit-api", "--print")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "run `good-vibes design rate-limit-api`")
}
