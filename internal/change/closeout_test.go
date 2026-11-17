package change_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kalverra/good-vibes/internal/change"
)

func TestCloseoutIsDraft(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		content string
		want    bool
	}{
		{
			name:    "draft marker",
			content: "---\ndraft: true\n---\n\n# Close-out\n",
			want:    true,
		},
		{
			name:    "marker without front matter",
			content: "# Close-out\n\n## Consequences\n\nNone.\n",
			want:    false,
		},
		{
			name:    "draft false",
			content: "---\ndraft: false\n---\n\n# Close-out\n",
			want:    false,
		},
		{
			name:    "other front matter",
			content: "---\nslug: rate-limit-api\n---\n\n# Close-out\n",
			want:    false,
		},
		{
			name:    "unreadable front matter",
			content: "---\ndraft: [\n---\n\n# Close-out\n",
			want:    false,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, test.want, change.CloseoutIsDraft([]byte(test.content)))
		})
	}
}
