package cli

import (
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReferenceLongReachesEveryCommand(t *testing.T) {
	t.Parallel()
	root := New(App{})
	seen := make(map[string]bool, len(referenceLong))
	var walk func(cmd *cobra.Command, path []string)
	walk = func(cmd *cobra.Command, path []string) {
		name := cmd.Name()
		if cmd.Parent() != nil {
			path = append(path, cmd.Name())
			name = strings.Join(path, " ")
		}
		seen[name] = true
		if text, ok := referenceLong[name]; ok {
			assert.Contains(t, cmd.Long, text, "command %q does not carry its reference help", name)
		}
		for _, child := range cmd.Commands() {
			walk(child, path)
		}
	}
	walk(root, nil)

	for name := range referenceLong {
		require.True(t, seen[name], "referenceLong names %q, which is not a command", name)
	}
}
