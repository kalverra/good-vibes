package frontmatter_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kalverra/good-vibes/internal/frontmatter"
)

func TestSplit(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		in     string
		header string
		body   string
		ok     bool
	}{
		{
			name:   "with front matter",
			in:     "---\nslug: demo\nstatus: proposed\n---\n# Demo\n",
			header: "slug: demo\nstatus: proposed\n",
			body:   "# Demo\n",
			ok:     true,
		},
		{
			name:   "blank line after front matter",
			in:     "---\nslug: demo\n---\n\n# Demo\n",
			header: "slug: demo\n",
			body:   "# Demo\n",
			ok:     true,
		},
		{
			name:   "crlf blank line after front matter",
			in:     "---\r\nslug: demo\r\n---\r\n\r\n# Demo\r\n",
			header: "slug: demo\r\n",
			body:   "# Demo\r\n",
			ok:     true,
		},
		{
			name:   "empty header",
			in:     "---\n---\nbody\n",
			header: "",
			body:   "body\n",
			ok:     true,
		},
		{
			name: "no front matter",
			in:   "# Demo\n---\ntext\n",
			body: "# Demo\n---\ntext\n",
		},
		{
			name: "unclosed front matter",
			in:   "---\nslug: demo\n# Demo\n",
			body: "---\nslug: demo\n# Demo\n",
		},
		{
			name:   "closing delimiter on last line",
			in:     "---\nslug: demo\n---",
			header: "slug: demo\n",
			ok:     true,
		},
		{
			name:   "crlf",
			in:     "---\r\nslug: demo\r\n---\r\nbody\r\n",
			header: "slug: demo\r\n",
			body:   "body\r\n",
			ok:     true,
		},
		{
			name:   "utf-8 bom",
			in:     "\uFEFF---\nslug: demo\n---\n\n# Demo\n",
			header: "slug: demo\n",
			body:   "# Demo\n",
			ok:     true,
		},
		{
			name: "utf-8 bom without front matter",
			in:   "\uFEFF# Demo\n",
			body: "# Demo\n",
			ok:   false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			header, body, ok := frontmatter.Split([]byte(tt.in))
			assert.Equal(t, tt.ok, ok)
			assert.Equal(t, tt.header, string(header))
			assert.Equal(t, tt.body, string(body))
		})
	}
}

func TestOpens(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		in   string
		want bool
	}{
		{name: "closed block", in: "---\nslug: demo\n---\n", want: true},
		{name: "unclosed block", in: "---\nslug: demo\n", want: true},
		{name: "bare delimiter", in: "---", want: true},
		{name: "crlf opener", in: "---\r\nslug: demo\r\n", want: true},
		{name: "utf-8 bom", in: "\uFEFF---\nslug: demo\n---\n", want: true},
		{name: "no front matter", in: "# Demo\n---\n", want: false},
		{name: "four dashes", in: "----\n", want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, frontmatter.Opens([]byte(tt.in)))
		})
	}
}

func TestJoinRoundTrip(t *testing.T) {
	t.Parallel()
	in := "---\nslug: demo\n---\n\n# Demo\n\nBody.\n"

	header, body, ok := frontmatter.Split([]byte(in))
	assert.True(t, ok)
	assert.Equal(t, in, string(frontmatter.Join(header, body)))
}

func TestJoinAddsNewline(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "---\nslug: demo\n---\n\nbody", string(frontmatter.Join([]byte("slug: demo"), []byte("body"))))
}
