package orchestrate_test

import (
	"os"
	"testing"
)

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
	os.Exit(m.Run())
}
