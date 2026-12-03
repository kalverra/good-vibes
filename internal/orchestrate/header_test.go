package orchestrate_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kalverra/good-vibes/internal/orchestrate"
)

func TestParseHeaderVocabulary(t *testing.T) {
	t.Parallel()
	types := []orchestrate.CommitType{
		orchestrate.CommitFeat,
		orchestrate.CommitFix,
		orchestrate.CommitPerf,
		orchestrate.CommitRefactor,
		orchestrate.CommitRevert,
		orchestrate.CommitBuild,
		orchestrate.CommitCI,
		orchestrate.CommitTest,
		orchestrate.CommitDocs,
		orchestrate.CommitChore,
	}
	for _, kind := range types {
		t.Run(string(kind), func(t *testing.T) {
			t.Parallel()
			header := orchestrate.ParseHeader(string(kind) + ": do the thing")
			assert.Equal(t, kind, header.Type)
			assert.Empty(t, header.Scope)
			assert.False(t, header.Breaking)
			assert.Equal(t, "do the thing", header.Description)
		})
	}
}

func TestParseHeader(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		subject string
		want    orchestrate.Header
	}{
		{
			name:    "lowercases the type and keeps description case",
			subject: "FEAT: Add the limiter",
			want: orchestrate.Header{
				Type:        orchestrate.CommitFeat,
				Description: "Add the limiter",
			},
		},
		{
			name:    "scope",
			subject: "fix(api): drop the stale cache",
			want: orchestrate.Header{
				Type:        orchestrate.CommitFix,
				Scope:       "api",
				Description: "drop the stale cache",
			},
		},
		{
			name:    "scope keeps its case",
			subject: "feat(RateLimiter): add the bucket",
			want: orchestrate.Header{
				Type:        orchestrate.CommitFeat,
				Scope:       "RateLimiter",
				Description: "add the bucket",
			},
		},
		{
			name:    "breaking marker",
			subject: "refactor(core)!: rename the option",
			want: orchestrate.Header{
				Type:        orchestrate.CommitRefactor,
				Scope:       "core",
				Breaking:    true,
				Description: "rename the option",
			},
		},
		{
			name:    "breaking marker without scope",
			subject: "build!: raise the minimum Go version",
			want: orchestrate.Header{
				Type:        orchestrate.CommitBuild,
				Breaking:    true,
				Description: "raise the minimum Go version",
			},
		},
		{
			name:    "scope with spaces stays prose",
			subject: "feat(two words): add the thing",
			want:    orchestrate.Header{Description: "feat(two words): add the thing"},
		},
		{
			name:    "nested scope stays prose",
			subject: "feat(api(inner)): add the thing",
			want:    orchestrate.Header{Description: "feat(api(inner)): add the thing"},
		},
		{
			name:    "unknown type stays prose",
			subject: "wip: add the thing",
			want:    orchestrate.Header{Description: "wip: add the thing"},
		},
		{
			name:    "missing space after colon stays prose",
			subject: "feat:add the thing",
			want:    orchestrate.Header{Description: "feat:add the thing"},
		},
		{
			name:    "empty description stays prose",
			subject: "feat:",
			want:    orchestrate.Header{Description: "feat:"},
		},
		{
			name:    "plain prose has no type",
			subject: "Add the limiter",
			want:    orchestrate.Header{Description: "Add the limiter"},
		},
		{
			name:    "trims surrounding whitespace",
			subject: "  feat(api): add the limiter  ",
			want: orchestrate.Header{
				Type:        orchestrate.CommitFeat,
				Scope:       "api",
				Description: "add the limiter",
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, orchestrate.ParseHeader(tc.subject))
		})
	}
}

func TestHeaderStringRoundTrips(t *testing.T) {
	t.Parallel()
	headers := []orchestrate.Header{
		{Type: orchestrate.CommitFeat, Description: "add the limiter"},
		{Type: orchestrate.CommitFix, Scope: "api", Description: "drop the stale cache"},
		{Type: orchestrate.CommitRefactor, Scope: "core", Breaking: true, Description: "rename the option"},
		{Type: orchestrate.CommitChore, Breaking: true, Description: "drop Go 1.20"},
		{Description: "Add the limiter"},
	}
	for _, header := range headers {
		t.Run(header.String(), func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, header, orchestrate.ParseHeader(header.String()))
		})
	}
}
