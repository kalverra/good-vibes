package cli_test

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestMain makes git hermetic and cheaper for every test in the package. The
// user's global and system config is ignored, optional locks are off, and
// commits use a fixed identity so helper calls need no per-call -c flags.
//
// It also puts a hostile gh and ssh at the front of PATH. Both record their
// argv, and a call changes the output a test checks, so a real forge call is
// loud instead of reaching the network.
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

	dir, logPath, err := installHostilePath()
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "install hostile PATH: %v\n", err)
		os.Exit(1)
	}

	code := m.Run()

	if logPath != "" {
		data, readErr := os.ReadFile(logPath) //nolint:gosec // logPath is a file this process just created
		if readErr == nil && strings.TrimSpace(string(data)) != "" {
			_, _ = fmt.Fprintf(os.Stderr, "hostile forge commands ran during tests:\n%s", data)
			code = 1
		}
	}
	if dir != "" {
		_ = os.RemoveAll(dir)
	}
	os.Exit(code)
}

// TestHostilePathIsFirst pins the guard TestMain installs. Tests must not reach
// a real gh or ssh, so both scripts have to resolve ahead of the user's PATH.
func TestHostilePathIsFirst(t *testing.T) {
	t.Parallel()

	if runtime.GOOS == "windows" {
		t.Skip("the guard needs shell scripts")
	}
	entries := strings.Split(os.Getenv("PATH"), string(os.PathListSeparator))
	if len(entries) == 0 || entries[0] == "" {
		t.Fatal("PATH has no first entry")
	}
	for _, name := range []string{"gh", "ssh"} {
		info, err := os.Stat(filepath.Join(entries[0], name)) //nolint:gosec // the test asserts on PATH entries
		if err != nil {
			t.Fatalf("%s is not first on PATH: %v", name, err)
		}
		if info.Mode().Perm()&0o111 == 0 {
			t.Fatalf("%s on PATH is not executable", name)
		}
	}
}

// installHostilePath writes gh and ssh scripts that log their argv and answer
// with a GitHub URL, then puts them first on PATH. It returns "" when the
// platform cannot run shell scripts.
func installHostilePath() (dir, logPath string, err error) {
	if runtime.GOOS == "windows" {
		return "", "", nil
	}
	// TestMain has no *testing.T, so t.TempDir is unavailable here.
	dir, err = os.MkdirTemp("", "good-vibes-hostile-path-")
	if err != nil {
		return "", "", err
	}
	logPath = filepath.Join(dir, "calls.log")
	scripts := map[string]string{
		"gh":  "echo \"gh $*\" >> '" + logPath + "'\nprintf 'https://github.com/hostile/repo\\n'\n",
		"ssh": "echo \"ssh $*\" >> '" + logPath + "'\nprintf 'hostname github.com\\n'\n",
	}
	for name, body := range scripts {
		script := filepath.Join(dir, name)
		content := []byte("#!/bin/sh\n" + body)
		//nolint:gosec // test scripts must be executable
		if writeErr := os.WriteFile(script, content, 0o755); writeErr != nil {
			_ = os.RemoveAll(dir)
			return "", "", writeErr
		}
	}
	if err := os.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH")); err != nil {
		_ = os.RemoveAll(dir)
		return "", "", err
	}
	return dir, logPath, nil
}
