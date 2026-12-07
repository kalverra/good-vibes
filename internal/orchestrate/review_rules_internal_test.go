package orchestrate

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/gitx"
)

// TestReviewStackReloadsWhenTheBaseMoves pins the per-base cache: the final
// review reads the REVIEW.md text at the base the run synced to, not the text it
// started with.
func TestReviewStackReloadsWhenTheBaseMoves(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	git := func(args ...string) {
		//nolint:gosec // test helper with fixed arguments
		cmd := exec.CommandContext(t.Context(), "git", args...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, string(out))
	}
	git("init", "-q")
	git("config", "user.email", "test@example.com")
	git("config", "user.name", "Test")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "REVIEW.md"), []byte("First rule.\n"), 0o600))
	git("add", "-A")
	git("-c", "commit.gpgsign=false", "commit", "-q", "-m", "first")
	repo := gitx.New(dir)
	first, err := repo.Head()
	require.NoError(t, err)

	require.NoError(t, os.WriteFile(filepath.Join(dir, "REVIEW.md"), []byte("Second rule.\n"), 0o600))
	git("add", "-A")
	git("-c", "commit.gpgsign=false", "commit", "-q", "-m", "second")
	second, err := repo.Head()
	require.NoError(t, err)

	r := &runner{
		run:    &Run{Base: first},
		repo:   repo,
		policy: Policy{ReviewContext: []string{"@default"}},
		opts:   Options{ProjectDir: dir},
	}
	l := &lane{r: r}

	context, err := l.reviewContext()
	require.NoError(t, err)
	assert.Contains(t, context, "First rule.")

	r.run.Base = second
	context, err = l.reviewContext()
	require.NoError(t, err)
	assert.Contains(t, context, "Second rule.")
	assert.NotContains(t, context, "First rule.")
}
