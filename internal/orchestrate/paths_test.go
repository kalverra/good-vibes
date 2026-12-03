package orchestrate_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kalverra/good-vibes/internal/orchestrate"
)

func TestClassifyPaths(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		paths []string
		want  orchestrate.CommitType
	}{
		{name: "empty", paths: nil, want: ""},
		{name: "docs markdown", paths: []string{"README.md"}, want: orchestrate.CommitDocs},
		{name: "docs mdx", paths: []string{"guide/intro.mdx"}, want: orchestrate.CommitDocs},
		{name: "docs directory", paths: []string{"docs/reference/commands.md"}, want: orchestrate.CommitDocs},
		{name: "tests suffix", paths: []string{"internal/api/handler_test.go"}, want: orchestrate.CommitTest},
		{name: "tests dotted", paths: []string{"web/app.test.tsx"}, want: orchestrate.CommitTest},
		{name: "spec", paths: []string{"web/app.spec.ts"}, want: orchestrate.CommitTest},
		{name: "testdata", paths: []string{"internal/api/testdata/fixture.json"}, want: orchestrate.CommitTest},
		{
			name:  "nested tests directory",
			paths: []string{"internal/api/tests/end_to_end.go"},
			want:  orchestrate.CommitTest,
		},
		{name: "tests directory", paths: []string{"tests/end_to_end.py"}, want: orchestrate.CommitTest},
		{name: "ci workflow", paths: []string{".github/workflows/test.yml"}, want: orchestrate.CommitCI},
		{name: "gitlab ci", paths: []string{".gitlab-ci.yml"}, want: orchestrate.CommitCI},
		{name: "circleci", paths: []string{".circleci/config.yml"}, want: orchestrate.CommitCI},
		{name: "go module", paths: []string{"go.mod", "go.sum"}, want: orchestrate.CommitBuild},
		{name: "package manifest", paths: []string{"package.json"}, want: orchestrate.CommitBuild},
		{name: "lockfile", paths: []string{"pnpm-lock.yaml"}, want: orchestrate.CommitBuild},
		{name: "cargo", paths: []string{"Cargo.toml"}, want: orchestrate.CommitBuild},
		{name: "pyproject", paths: []string{"pyproject.toml"}, want: orchestrate.CommitBuild},
		{name: "requirements", paths: []string{"requirements-dev.txt"}, want: orchestrate.CommitBuild},
		{name: "leading dot slash", paths: []string{"./docs/guide.md"}, want: orchestrate.CommitDocs},
		{
			name:  "overlap counts for the more specific class",
			paths: []string{"docs/guide_test.go"},
			want:  orchestrate.CommitTest,
		},
		{
			name:  "mixed classes are untyped",
			paths: []string{"internal/api/handler.go", "README.md"},
			want:  "",
		},
		{
			name:  "one unclassified path is untyped",
			paths: []string{"internal/api/handler.go"},
			want:  "",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, orchestrate.ClassifyPaths(tc.paths))
		})
	}
}
