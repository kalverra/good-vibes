package cli

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/managed"
)

// TestStripManagedBlock pins the edge cases uninstall depends on: the blank
// line before the block, a block without a trailing newline, the markers out of
// order, and a file with a heading but no other text.
func TestStripManagedBlock(t *testing.T) {
	t.Parallel()
	block := string(managed.WrapBlock([]byte("block body")))
	tests := []struct {
		name    string
		content string
		heading string
		want    string
		empty   bool
		wantErr bool
	}{
		{
			name:    "person file with trailing blank line",
			content: "# My agents\n\nKeep this rule.\n\n" + block,
			heading: "# Agents",
			want:    "# My agents\n\nKeep this rule.\n",
		},
		{
			name:    "block without trailing newline",
			content: strings.TrimSuffix(block, "\n"),
			want:    "",
			empty:   true,
		},
		{
			name:    "block with trailing newline",
			content: block,
			want:    "",
			empty:   true,
		},
		{
			name:    "end marker before begin marker",
			content: managed.AgentsBlockEnd + "\n" + managed.AgentsBlockBegin + "\n",
			wantErr: true,
		},
		{
			name:    "claude empty heading",
			content: "# \n\n" + block,
			want:    "# \n",
		},
		{
			name:    "init heading only",
			content: "# Agents\n\n" + block,
			heading: "# Agents",
			want:    "# Agents\n",
			empty:   true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			rest, empty, err := stripManagedBlock(tt.content, tt.heading)
			if tt.wantErr {
				require.Error(t, err)
				assert.Contains(t, err.Error(), "incomplete good-vibes block")
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, rest)
			assert.Equal(t, tt.empty, empty)
		})
	}
}
