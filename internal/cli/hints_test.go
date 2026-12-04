package cli_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/fsx"
)

// TestProposeHintWithoutRepoSkill checks the next-step hint appears when the
// repo has no propose skill of its own.
func TestProposeHintWithoutRepoSkill(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	out := h.mustRun("propose", "rate-limit-api")

	assert.Contains(t, out, "Next: fill it in (good-vibes guide propose), then good-vibes check rate-limit-api")
}

// TestProposeHintSilencedByRepoSkill checks a repo that ran init sees no extra
// line, because its own skill carries the rules.
func TestProposeHintSilencedByRepoSkill(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	require.NoError(t, fsx.WriteFile(h.path(".agents/skills/gv-propose/SKILL.md"), []byte("# Our propose\n")))

	out := h.mustRun("propose", "rate-limit-api")

	assert.Contains(t, out, "created changes/rate-limit-api/proposal.md")
	assert.NotContains(t, out, "Next:")
}

// TestProposeHintIgnoresLegacyRepoSkill checks a bare skill folder from an old
// install no longer silences the hint, because nothing loads it.
func TestProposeHintIgnoresLegacyRepoSkill(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	require.NoError(t, fsx.WriteFile(h.path(".agents/skills/propose/SKILL.md"), []byte("# Our propose\n")))

	out := h.mustRun("propose", "rate-limit-api")

	assert.Contains(t, out, "Next: fill it in (good-vibes guide propose)")
}

// TestDesignHintsWithoutRepoSkill covers both hints: one after scaffolding and
// one after the design is confirmed.
func TestDesignHintsWithoutRepoSkill(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("propose", "rate-limit-api")

	out := h.mustRun("design", "rate-limit-api")
	assert.Contains(t, out, "Next: fill it in (good-vibes guide design), then run design again")

	fillChange(t, h, "rate-limit-api")
	out = h.mustRun("design", "rate-limit-api")
	assert.Contains(t, out, "rate-limit-api is designed")
	assert.Contains(t, out, "Next: after review, good-vibes guide implement")

	out = h.mustRun("design", "rate-limit-api")
	assert.Contains(t, out, "already designed")
	assert.Contains(t, out, "Next: after review, good-vibes guide implement",
		"a confirmed design still points at the next step")
}

// TestDesignHintsSilencedByRepoSkill checks the repo skill turns both hints off.
func TestDesignHintsSilencedByRepoSkill(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.mustRun("propose", "rate-limit-api")
	require.NoError(t, fsx.WriteFile(h.path(".agents/skills/gv-design/SKILL.md"), []byte("# Our design\n")))

	out := h.mustRun("design", "rate-limit-api")
	assert.Contains(t, out, "created changes/rate-limit-api/design.md")
	assert.NotContains(t, out, "Next:")

	fillChange(t, h, "rate-limit-api")
	out = h.mustRun("design", "rate-limit-api")
	assert.Contains(t, out, "rate-limit-api is designed")
	assert.NotContains(t, out, "Next:")
}
