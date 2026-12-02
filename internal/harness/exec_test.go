package harness

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestRunPassesEnv checks that the headless path adds the invocation's
// variables on top of the inherited environment, and inherits alone when it
// has none.
func TestRunPassesEnv(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fake harness is a shell script")
	}
	dir := t.TempDir()
	script := filepath.Join(dir, "showenv")
	require.NoError(t, os.WriteFile( //nolint:gosec // the fake harness must be executable
		script,
		[]byte("#!/bin/sh\nprintf '%s:%s' \"$GOOD_VIBES_EXTRA\" \"$GOOD_VIBES_INHERITED\""),
		0o755,
	))
	t.Setenv("GOOD_VIBES_INHERITED", "inherited")

	for _, test := range []struct { //nolint:paralleltest // uses the process environment
		name string
		env  []string
		want string
	}{
		{name: "adds", env: []string{"GOOD_VIBES_EXTRA=extra"}, want: "extra:inherited"},
		{name: "inherits alone", want: ":inherited"},
	} {
		t.Run(test.name, func(t *testing.T) {
			var out strings.Builder
			_, err := run(context.Background(), invocation{
				bin: script,
				env: test.env,
			}, Request{Dir: dir, Stdout: &out})
			require.NoError(t, err)
			assert.Equal(t, test.want, out.String())
		})
	}
}
