// Package testkit holds helpers shared by tests across packages.
package testkit

import "testing"

// WholeRun marks a whole-run test. Under -short it skips.
//
// A whole-run test drives a whole orchestrated run, or a whole implement,
// ship, or pr flow, through a real repository. The task gate runs the suite
// with -short, and the scoped test-runs check runs these tests again when a
// change touches the run loop.
func WholeRun(tb testing.TB) {
	tb.Helper()
	if testing.Short() {
		tb.Skip("whole-run test: runs without -short and in the test-runs check")
	}
}
