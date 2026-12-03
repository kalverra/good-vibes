package orchestrate_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/fix"
)

// fixHelperEnv makes the test binary act as a `gv-fix` check. A test that wants
// the gate's real derived-file regeneration points its check at the test binary
// with this set, so the step runs the production fix.Derived.
const fixHelperEnv = "GOOD_VIBES_FIX_HELPER"

// TestMain makes git hermetic and cheaper for every test in the package. The
// user's global and system config is ignored, optional locks are off, and
// commits use a fixed identity so helper calls need no per-call -c flags.
func TestMain(m *testing.M) {
	for key, value := range map[string]string{
		"GIT_CONFIG_GLOBAL":   "/dev/null",
		"GIT_CONFIG_NOSYSTEM": "1",
		"GIT_OPTIONAL_LOCKS":  "0",
		"GIT_AUTHOR_NAME":     "Test",
		"GIT_AUTHOR_EMAIL":    "test@example.com",
		"GIT_COMMITTER_NAME":  "Test",
		"GIT_COMMITTER_EMAIL": "test@example.com",
	} {
		if err := os.Setenv(key, value); err != nil {
			os.Exit(1)
		}
	}
	if os.Getenv(fixHelperEnv) == "1" {
		if err := runDerivedFix(); err != nil {
			_, _ = fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// runDerivedFix regenerates the docs index in the current directory, which the
// gate sets to the run worktree.
func runDerivedFix() error {
	loaded, err := config.Load(config.Options{
		Dir:            ".",
		UserConfigPath: filepath.Join(".", "absent.toml"),
		Environ:        []string{},
	})
	if err != nil {
		return err
	}
	_, err = fix.Derived(context.Background(), ".", loaded.Config)
	return err
}
