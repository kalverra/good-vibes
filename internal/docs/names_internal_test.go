package docs

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kalverra/good-vibes/internal/config"
)

func TestNameInVocab(t *testing.T) {
	t.Parallel()
	listed := []string{"--all", "docs lint", "docs", "tickets.<system>.fetch", "docs.types.<name>.dir"}
	tests := []struct {
		name  string
		vocab config.Vocab
		want  bool
	}{
		{name: "--all", vocab: config.Vocab{}, want: true},
		{name: "--nope", vocab: config.Vocab{}, want: false},
		{name: "docs lint", vocab: config.Vocab{}, want: true},
		{name: "docs lint --all", vocab: config.Vocab{Match: config.VocabMatchExact}, want: false},
		{name: "docs lint --all", vocab: config.Vocab{Match: config.VocabMatchPrefix}, want: true},
		{name: "docs nonsense", vocab: config.Vocab{Match: config.VocabMatchExact}, want: false},
		{name: "docs nonsense", vocab: config.Vocab{Match: config.VocabMatchPrefix}, want: true},
		{name: "docsx", vocab: config.Vocab{Match: config.VocabMatchPrefix}, want: false},
		{name: "tickets.jira.fetch", vocab: config.Vocab{}, want: true},
		{name: "tickets.jira.push", vocab: config.Vocab{}, want: false},
		{name: "docs.types.runbook.dir", vocab: config.Vocab{}, want: true},
		{name: "docs.types.runbook.file", vocab: config.Vocab{}, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, nameInVocab(tt.vocab, tt.name, listed))
		})
	}
}

func TestListNames(t *testing.T) {
	t.Parallel()
	assert.Equal(t,
		[]string{"--all", "docs lint", "config show"},
		listNames("  --all\n\ndocs lint\r\nconfig show\n"))
}
