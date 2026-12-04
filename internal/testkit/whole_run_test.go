package testkit_test

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/bmatcuk/doublestar/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/config"
)

// testRunsCheck is the scoped gate check that reruns the tests WholeRun
// marks.
const testRunsCheck = "test-runs"

// markerPackage defines WholeRun. A test there that calls it describes the
// marker, not a package the scoped check must run.
const markerPackage = "internal/testkit"

// TestWholeRunPackagesAreInTestRunsCheck keeps every package that marks a
// whole-run test inside the scoped check. Without it, a new whole-run package
// would skip under -short forever and only fail at the final gate.
func TestWholeRunPackagesAreInTestRunsCheck(t *testing.T) {
	t.Parallel()
	root := moduleRoot(t)
	calls, err := scanWholeRunCalls(root)
	require.NoError(t, err)

	var dirs []string
	for _, call := range calls {
		dirs = append(dirs, call.dir)
	}
	// A scan that found nothing would make the guard pass for the wrong
	// reason, so pin the packages known to mark whole-run tests today.
	assert.Contains(t, dirs, "internal/cli")
	assert.Contains(t, dirs, "internal/orchestrate")

	require.NoError(t, guardWholeRunPackages(root, testRunsConfig(t, root)))
}

func TestGuardWholeRunPackagesRejectsPackageMissingFromRun(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeWholeRunTest(t, root, "internal/foo/foo_test.go")

	err := guardWholeRunPackages(root, config.CheckConfig{
		Name:  testRunsCheck,
		Run:   "go test ./internal/bar/",
		Paths: []string{"internal/foo/**/*.go"},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "internal/foo/foo_test.go")
	assert.Contains(t, err.Error(), "does not run it")
}

func TestGuardWholeRunPackagesRejectsPackageMissingFromPaths(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeWholeRunTest(t, root, "internal/foo/foo_test.go")

	err := guardWholeRunPackages(root, config.CheckConfig{
		Name:  testRunsCheck,
		Run:   "go test ./internal/foo/",
		Paths: []string{"internal/bar/**/*.go"},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "internal/foo/foo_test.go")
	assert.Contains(t, err.Error(), "paths do not cover it")
}

func TestGuardWholeRunPackagesAcceptsCoveredPackage(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeWholeRunTest(t, root, "internal/foo/foo_test.go")

	err := guardWholeRunPackages(root, config.CheckConfig{
		Name:  testRunsCheck,
		Run:   "go test ./internal/foo/",
		Paths: []string{"internal/foo/**/*.go"},
	})
	require.NoError(t, err)
}

func TestGuardWholeRunPackagesIgnoresMarkerPackage(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeWholeRunTest(t, root, markerPackage+"/whole_run_test.go")

	err := guardWholeRunPackages(root, config.CheckConfig{Name: testRunsCheck})
	require.NoError(t, err)
}

// wholeRunCall is one _test.go file that calls testkit.WholeRun.
type wholeRunCall struct {
	dir  string
	file string
}

// scanWholeRunCalls finds every _test.go file under root that calls
// testkit.WholeRun. The marker package's own tests are not included.
func scanWholeRunCalls(root string) ([]wholeRunCall, error) {
	var calls []wholeRunCall
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if path != root && skipGuardDir(entry.Name()) {
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(entry.Name(), "_test.go") {
			return nil
		}
		data, err := os.ReadFile(path) //nolint:gosec // the test's own module tree
		if err != nil {
			return err
		}
		if !bytes.Contains(data, []byte("testkit.WholeRun(")) {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		dir := "."
		if i := strings.LastIndex(rel, "/"); i >= 0 {
			dir = rel[:i]
		}
		if dir == markerPackage {
			return nil
		}
		calls = append(calls, wholeRunCall{dir: dir, file: rel})
		return nil
	})
	if err != nil {
		return nil, err
	}
	return calls, nil
}

// guardWholeRunPackages reports each package that calls testkit.WholeRun but
// is missing from the check's run command, then each caller the check's paths
// leave out.
func guardWholeRunPackages(root string, check config.CheckConfig) error {
	calls, err := scanWholeRunCalls(root)
	if err != nil {
		return err
	}

	notRun := map[string]string{}
	notCovered := map[string]string{}
	for _, call := range calls {
		if !checkRunsPackage(check.Run, call.dir) {
			if _, ok := notRun[call.dir]; !ok {
				notRun[call.dir] = call.file
			}
		}
		if !matchesAnyPath(check.Paths, call.file) {
			if _, ok := notCovered[call.dir]; !ok {
				notCovered[call.dir] = call.file
			}
		}
	}

	var problems []string
	for _, dir := range sortedKeys(notRun) {
		problems = append(problems, fmt.Sprintf(
			"%s calls testkit.WholeRun but the %s check does not run it",
			notRun[dir], check.Name,
		))
	}
	for _, dir := range sortedKeys(notCovered) {
		problems = append(problems, fmt.Sprintf(
			"%s calls testkit.WholeRun but the %s check paths do not cover it",
			notCovered[dir], check.Name,
		))
	}
	if len(problems) > 0 {
		return fmt.Errorf("whole-run tests need the %s check: %s", check.Name, strings.Join(problems, "; "))
	}
	return nil
}

// checkRunsPackage reports whether the run command names dir as a package
// argument, with or without a leading "./" and a trailing slash.
func checkRunsPackage(run, dir string) bool {
	for field := range strings.FieldsSeq(run) {
		field = strings.TrimPrefix(field, "./")
		field = strings.TrimSuffix(field, "/")
		if field == dir {
			return true
		}
	}
	return false
}

func matchesAnyPath(patterns []string, path string) bool {
	for _, pattern := range patterns {
		if matched, err := doublestar.Match(pattern, path); err == nil && matched {
			return true
		}
	}
	return false
}

// skipGuardDir leaves out directories that hold no compiled package: version
// control and worktrees, dependencies, and fixture-only testdata.
func skipGuardDir(name string) bool {
	switch name {
	case "vendor", "node_modules", "testdata":
		return true
	}
	return strings.HasPrefix(name, ".")
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func writeWholeRunTest(t *testing.T, root, rel string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
	body := "package fixture\n\nimport \"testing\"\n\nfunc TestWholeRun(t *testing.T) {\n\ttestkit.WholeRun(t)\n}\n"
	require.NoError(t, os.WriteFile(path, []byte(body), 0o600))
}

func testRunsConfig(t *testing.T, root string) config.CheckConfig {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, config.ProjectFile)) //nolint:gosec // the module's own config
	require.NoError(t, err)
	cfg, err := config.LoadLayer(data, config.ProjectFile)
	require.NoError(t, err)
	for _, check := range cfg.Implement.Verify.Checks {
		if check.Name == testRunsCheck {
			return check
		}
	}
	require.FailNow(t, "good-vibes.toml is missing the "+testRunsCheck+" check")
	return config.CheckConfig{}
}

// moduleRoot walks up from the test's working directory to the module root.
func moduleRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	require.NoError(t, err)
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		require.NotEqual(t, dir, parent, "go.mod not found above %s", dir)
		dir = parent
	}
}
