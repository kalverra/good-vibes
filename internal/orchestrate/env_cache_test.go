package orchestrate_test

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/orchestrate"
)

// TestGoTestCacheHitsWithSiblingTemp proves the run temp folder sits outside
// the module root. Go's test cache re-checks every file a test opened under the
// module, so a TMPDIR inside it would leave a file that no longer exists on the
// next run and miss. With the sibling folder, the second run is a cache hit.
func TestGoTestCacheHitsWithSiblingTemp(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("the cache test runs go test twice")
	}
	goBin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go is not on PATH")
	}

	module := t.TempDir()
	require.NoError(t, fsx.WriteFile(filepath.Join(module, "go.mod"), []byte("module fixture\n\ngo 1.21\n")))
	require.NoError(t, fsx.WriteFile(filepath.Join(module, "fixture.go"), []byte("package fixture\n")))
	// The nonce keeps the first run from matching a cache entry another run of
	// this test left behind.
	nonce := time.Now().UnixNano()
	require.NoError(t, fsx.WriteFile(filepath.Join(module, "fixture_test.go"), []byte(fmt.Sprintf(`package fixture

import (
	"os"
	"path/filepath"
	"testing"
)

// nonce %d
func TestWritesTempFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "marker")
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
}
`, nonce))))

	// Pin GOFLAGS empty so a caller's -count=1 cannot turn the second run into
	// a fresh one; the profile's own inputs are what this test measures.
	profile, err := orchestrate.EnsureEnvProfile(module, nil, map[string]string{"GOFLAGS": ""})
	require.NoError(t, err)
	env := orchestrate.CommandEnv(profile, nil)
	first := runGoTest(t, goBin, module, env)
	assert.NotContains(t, first, "(cached)", "the nonce makes the first run cold")

	second := runGoTest(t, goBin, module, env)
	assert.Contains(t, second, "(cached)", "the sibling temp folder keeps test inputs outside the module root")
}

// runGoTest runs the module's tests in the profile's environment and returns
// their combined output, failing the test when the run does not pass.
func runGoTest(t *testing.T, goBin, dir string, env []string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), goBin, "test", "./...")
	cmd.Dir = dir
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
	return string(out)
}
